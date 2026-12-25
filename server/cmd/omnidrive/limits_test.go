package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/webdav"
)

func limitsAPI(t *testing.T) *apiServer {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "www"), 0o755)
	cfg := filepath.Join(dir, "options.json")
	os.WriteFile(cfg, []byte(`{"users":[{"username":"bob","role":"admin","password":"first-pw"},{"username":"bob","role":"user","password":"second-pw"}]}`), 0o600)
	a, err := newAPIServer(apiConfig{Root: filepath.Join(dir, "www"), DataDir: filepath.Join(dir, "data"), ConfigPath: cfg, RunAsRoot: true})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAuditRotate(t *testing.T) {
	defer func(n int64) { auditMax = n }(auditMax)
	auditMax = 3600
	a := limitsAPI(t)
	// like the web server: one descriptor, kept open
	web, err := os.OpenFile(a.auditFile(), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o640)
	if err != nil {
		t.Fatal(err)
	}
	defer web.Close()
	line := func(i int) string { return fmt.Sprintf(`{"path":"/web/%04d","method":"PUT"}`+"\n", i) }
	for i := range 100 { // 3500 bytes, just under
		web.WriteString(line(i))
	}
	a.audit("x", "ONE", "/", 200, "")
	a.audit("x", "TWO", "/", 200, "")
	a.audit("x", "THREE", "/", 200, "")
	a.audit("x", "FOUR", "/", 200, "")
	web.WriteString(line(9999))
	cur, _ := os.ReadFile(a.auditFile())
	old, _ := os.ReadFile(a.auditFile() + ".1")
	if len(old) < 3600 || len(cur) > 1000 || bytes.IndexByte(cur, 0) >= 0 || !strings.HasSuffix(string(cur), line(9999)) {
		t.Fatalf("after rotation: old %d, current %d bytes", len(old), len(cur))
	}
	all, err := a.auditTail()
	if err != nil || strings.Count(string(all), "\n") != 105 || !strings.HasPrefix(string(all), line(0)) || !bytes.Equal(all, append(old, cur...)) {
		t.Fatalf("tail: %v, %d lines", err, strings.Count(string(all), "\n"))
	}
	if err := a.auditClear(); err != nil {
		t.Fatal(err)
	}
	if all, _ = a.auditTail(); len(all) != 0 {
		t.Fatalf("after clear: %q", all)
	}
}

func TestFileTail(t *testing.T) {
	f := filepath.Join(t.TempDir(), "f")
	os.WriteFile(f, []byte("aaa\nbbb\nccc\n"), 0o600)
	for n, want := range map[int64]string{100: "aaa\nbbb\nccc\n", 12: "aaa\nbbb\nccc\n", 11: "bbb\nccc\n", 8: "bbb\nccc\n", 7: "ccc\n", 4: "ccc\n", 3: ""} {
		if got, cut, err := fileTail(f, n); err != nil || string(got) != want || cut != (n < 12) {
			t.Errorf("tail %d: %q %v %v", n, got, cut, err)
		}
	}
}

func TestSessionCap(t *testing.T) {
	a := limitsAPI(t)
	keep := a.createSession("other", 3600, "", "", "homeos")
	first := a.createSession("bob", 3600, "", "", "homeos")
	second := a.createSession("bob", 3600, "", "", "homeos")
	for _, s := range a.sess.m {
		s.LastSeen -= 100
	}
	a.sess.m[strings.SplitN(first, ".", 2)[0]].LastSeen += 50 // used after the second one
	for range maxSessions - 1 {
		a.createSession("bob", 3600, "", "", "homeos")
	}
	if n := len(a.listSessions("", "bob")); n != maxSessions {
		t.Fatalf("%d sessions", n)
	}
	if u, _ := a.verifySession(second, ""); u != "" {
		t.Error("the one not seen for the longest time was kept")
	}
	if u, _ := a.verifySession(first, ""); u != "bob" {
		t.Error("a more recent one was dropped")
	}
	if len(a.listSessions("", "other")) != 1 || keep == "" {
		t.Error("another user's session was dropped")
	}
}

func TestDuplicateUser(t *testing.T) {
	a := limitsAPI(t) // the role (admin) is the first entry's, so the password must be too
	if !a.verifyCredentials("bob", "first-pw") || a.verifyCredentials("bob", "second-pw") {
		t.Error("the password of the second entry signs in with the role of the first")
	}
}

func patchProp(ps *propStore, p, name string, size int, remove bool) int {
	n := xml.Name{Space: "x:", Local: name}
	st, _ := ps.patch(p, []webdav.Proppatch{{Remove: remove, Props: []webdav.Property{{XMLName: n, InnerXML: bytes.Repeat([]byte("a"), size)}}}})
	return st[0].Status
}

func TestPropLimits(t *testing.T) {
	defer func(n int) { maxStoreBytes = n }(maxStoreBytes)
	root := t.TempDir()
	for _, f := range []string{"a", "b", "c", "gone"} {
		os.WriteFile(filepath.Join(root, f), nil, 0o600)
	}
	ps := newPropStore("", root)
	for i := range maxPathProps {
		if c := patchProp(ps, "/a", fmt.Sprint("p", i), 1, false); c != 200 {
			t.Fatalf("property %d: %d", i, c)
		}
	}
	if c := patchProp(ps, "/a", "more", 1, false); c != 507 || len(ps.get("/a")) != maxPathProps {
		t.Fatalf("too many properties: %d, %d kept", c, len(ps.get("/a")))
	}
	if patchProp(ps, "/a", "p0", 0, true) != 200 || patchProp(ps, "/a", "more", 1, false) != 200 {
		t.Fatal("removing one does not make room")
	}
	for i := range 3 {
		patchProp(ps, "/b", fmt.Sprint(i), 60<<10, false)
	}
	if patchProp(ps, "/b", "4", 60<<10, false) != 200 || patchProp(ps, "/b", "5", 60<<10, false) != 507 {
		t.Fatal("limit of one file")
	}
	patchProp(ps, "/gone", "1", 60<<10, false)
	maxStoreBytes = ps.total() + 10
	os.Remove(filepath.Join(root, "gone")) // removed over SMB: its place is used again
	if patchProp(ps, "/c", "1", 50<<10, false) != 200 || len(ps.get("/gone")) != 0 {
		t.Fatal("store full: removed files not dropped")
	}
	if patchProp(ps, "/c", "2", 50<<10, false) != 507 || len(ps.get("/c")) != 1 {
		t.Fatal("store limit")
	}
	if patchProp(ps, "/c", "1", 10, false) != 200 {
		t.Fatal("a smaller value was refused")
	}
}

func TestZip(t *testing.T) {
	a := limitsAPI(t)
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "f"), make([]byte, 100_000), 0o600)
	for i := range 9 {
		os.Link(filepath.Join(d, "f"), filepath.Join(d, fmt.Sprint("h", i)))
	}
	sp, _ := os.Create(filepath.Join(d, "sparse"))
	sp.Truncate(5_000_000)
	sp.Close()
	os.Symlink("/", filepath.Join(d, "link"))
	if n, ok := zipBytes(d, 1<<40); !ok || n != 6_000_000 {
		t.Errorf("hard links and sparse files: %d %v", n, ok)
	}
	if n, ok := zipBytes(d, 150_000); !ok || n <= 150_000 {
		t.Errorf("over the limit: %d %v", n, ok)
	}
	if _, err := exec.LookPath("zip"); err != nil {
		t.Skip("no zip")
	}
	args := []string{"@ZIP@", "."}
	dir, z, err := a.makeZip(d, args, time.Minute)
	if err != nil || !isFile(z) {
		t.Fatalf("zip: %v", err)
	}
	os.RemoveAll(dir)
	if _, _, err := a.makeZip(t.TempDir(), args, time.Minute); err != errZipEmpty {
		t.Errorf("empty folder: %v", err)
	}
	if dir, _, err := a.makeZip(d, args, time.Nanosecond); err != errZipTime || dir != "" {
		t.Errorf("timeout: %v", err)
	}
	if _, _, err := a.makeZip(filepath.Join(d, "none"), args, time.Minute); err != errZip {
		t.Errorf("missing folder: %v", err)
	}
	if len(a.zipSem) != 0 {
		t.Error("slot kept")
	}
}

func TestTerminalOutputCap(t *testing.T) {
	a := limitsAPI(t)
	out, code, _, err := a.runShell("head -c 5000000 /dev/zero | tr '\\0' x; echo done >&2; exit 3", "/")
	if err != nil || code != 3 || len(out) < maxTermOutput || len(out) > maxTermOutput+200 || !strings.Contains(out[maxTermOutput:], "cut at 1 MB") {
		t.Fatalf("%d bytes, code %d, %v", len(out), code, err)
	}
	if out, _, _, _ := a.runShell("echo hi; echo err >&2", "/"); out != "hi\nerr\n" {
		t.Fatalf("%q", out)
	}
}

func TestDuplicateUserAtStart(t *testing.T) {
	const opts = `{"users": [{"username": "admin", "password": "first-pass1", "role": "admin"}, {"username": "admin", "password": "second-pass2", "role": "user"}, {"username": "Admin", "password": "third-pass3", "role": "user"}]}`
	for _, ha := range []bool{false, true} {
		dir := t.TempDir()
		stubCommands(t, dir)
		os.WriteFile(filepath.Join(dir, "passwd"), []byte("root:x:0:0::/root:/bin/sh\n"), 0o644)
		u := newUsersRun(dir)
		os.WriteFile(u.cfg, []byte(opts), 0o600)
		r, w, _ := os.Pipe()
		old := os.Stdout
		os.Stdout = w
		rc := 0
		if ha {
			rc = u.runHA(filepath.Join(dir, "users.json"), filepath.Join(dir, "clear.json"))
		} else {
			rc = u.run()
		}
		w.Close()
		os.Stdout = old
		b := make([]byte, 1<<16)
		n, _ := r.Read(b)
		out := string(b[:n])
		if rc != 0 || !strings.Contains(out, "'admin' is listed more than once") || !strings.Contains(out, "differ only in upper / lower case") {
			t.Errorf("ha=%v rc %d:\n%s", ha, rc, out)
		}
		if got := readFile(t, u.allFile); got != "admin Admin\n" {
			t.Errorf("ha=%v accounts %q", ha, got)
		}
		if got := readFile(t, u.adminFile); got != "admin\n" {
			t.Errorf("ha=%v admins %q", ha, got)
		}
	}
}
