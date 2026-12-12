package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// DELETE / MOVE of a folder, COPY / MOVE onto one: a lock on a file inside it, held by someone else, makes the
// request fail (RFC 4918 9.6.1); x/net/webdav only checked the folder itself and removed the locked file.
func TestDeepLocks(t *testing.T) {
	s, root := etagServer(t)
	ok := func(c int) bool { return c == 201 || c == 204 }
	locked := func(c int) bool { return c == 423 || c == 412 }
	mk := func(p string) {
		full := filepath.Join(root, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte("x"), 0o644)
	}
	exists := func(p string) bool {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(p)))
		return err == nil
	}
	mk("ws/t/sub/in.txt")
	mk("ws/t/other.txt")
	tok := lockFile(t, s, "/ws/t/sub/in.txt")
	inTag := "<http://example.com/ws/t/sub/in.txt> (<" + tok + ">)"
	for _, c := range []struct {
		m, p, dest, ifh string
	}{
		{"DELETE", "/ws/t/", "", ""},
		{"DELETE", "/ws/t", "", ""},
		{"DELETE", "/ws/t/sub/", "", ""},
		{"DELETE", "/ws/", "", ""},
		{"MOVE", "/ws/t/", "/ws/t2/", ""},
		{"MOVE", "/ws/t/sub/", "/ws/s2/", ""},
		{"COPY", "/ws/dir/", "/ws/t/", ""},
		{"MOVE", "/ws/dir/", "/ws/t/", ""},
		{"COPY", "/ws/f.txt", "/ws/t", ""},
		// with an If header: a token of another lock, a wrong token, an ETag only
		{"DELETE", "/ws/t/", "", "(Not <DAV:no-lock>)"},
		{"DELETE", "/ws/t/", "", "<http://example.com/ws/t/sub/in.txt> (<" + tok + "x>)"},
		{"DELETE", "/ws/t/", "", "<http://example.com/ws/t/sub/in.txt> (Not [\"0\"])"},
		{"MOVE", "/ws/t/", "/ws/t2/", "<http://example.com/ws/t2/> (Not [\"0\"])"},
		{"COPY", "/ws/dir/", "/ws/t/", "<http://example.com/ws/dir/> (Not [\"0\"])"},
	} {
		hdr := map[string]string{}
		if c.dest != "" {
			hdr["Destination"] = "http://example.com" + c.dest
		}
		if c.ifh != "" {
			hdr["If"] = c.ifh
		}
		if code := do(s, c.m, c.p, hdr, "").Code; !locked(code) {
			t.Fatalf("%s %s -> %s If %q with a locked file inside: %d", c.m, c.p, c.dest, c.ifh, code)
		}
		if !exists("ws/t/sub/in.txt") || !exists("ws/t/other.txt") {
			t.Fatalf("%s %s: the locked tree changed", c.m, c.p)
		}
	}
	// the rest of the folder can still be written
	if code := do(s, "PUT", "/ws/t/other.txt", nil, "y").Code; !ok(code) {
		t.Fatalf("PUT next to a locked file: %d", code)
	}
	if code := do(s, "DELETE", "/ws/t/other.txt", nil, "").Code; !ok(code) {
		t.Fatalf("DELETE next to a locked file: %d", code)
	}
	mk("ws/t/other.txt")
	// the lock's owner names it (a tagged list, as RFC 4918 9.6.1; or in any list): the folder goes
	if code := do(s, "MOVE", "/ws/t/", map[string]string{"Destination": "http://example.com/ws/t2/", "If": inTag}, "").Code; !ok(code) {
		t.Fatalf("MOVE with the locked file's token: %d", code)
	}
	if exists("ws/t") || !exists("ws/t2/sub/in.txt") {
		t.Fatal("MOVE did not move")
	}
	mk("ws/u/in.txt")
	tokU := lockFile(t, s, "/ws/u/in.txt")
	tokDir := lockDepth(t, s, "/ws/u/", "0")
	h := "<http://example.com/ws/u/> (<" + tokDir + ">) <http://example.com/ws/u/in.txt> (<" + tokU + ">)" // tagged and untagged lists do not mix
	if code := do(s, "DELETE", "/ws/u/", map[string]string{"If": "(<" + tokDir + ">)"}, "").Code; !locked(code) {
		t.Fatalf("DELETE with the folder's token only: %d", code)
	}
	if code := do(s, "DELETE", "/ws/u/", map[string]string{"If": h}, "").Code; !ok(code) || exists("ws/u") {
		t.Fatalf("DELETE with both tokens: %d", code)
	}
	// a depth infinity lock on the folder itself covers it all
	mk("ws/v/a/b.txt")
	tokV := lockDepth(t, s, "/ws/v/", "infinity")
	if code := do(s, "DELETE", "/ws/v/", nil, "").Code; !locked(code) {
		t.Fatalf("DELETE a locked folder without its token: %d", code)
	}
	if code := do(s, "DELETE", "/ws/v/", map[string]string{"If": "(<" + tokV + ">)"}, "").Code; !ok(code) || exists("ws/v") {
		t.Fatalf("DELETE a depth infinity locked folder with its token: %d", code)
	}
	// unlocked, expired and released locks do not count
	mk("ws/w/a.txt")
	tokW := lockFile(t, s, "/ws/w/a.txt")
	if w := do(s, "UNLOCK", "/ws/w/a.txt", map[string]string{"Lock-Token": "<" + tokW + ">"}, ""); w.Code != 204 {
		t.Fatalf("UNLOCK: %d", w.Code)
	}
	mk("ws/w/b.txt")
	body := `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockinfo>`
	if w := do(s, "LOCK", "/ws/w/b.txt", map[string]string{"Depth": "0", "Timeout": "Second-1"}, body); w.Code != 200 {
		t.Fatalf("LOCK 1 s: %d", w.Code)
	}
	if n := len(s.locks.under(time.Now(), "/ws/w")); n != 1 {
		t.Fatalf("locks under /ws/w: %d, want 1", n)
	}
	time.Sleep(1100 * time.Millisecond)
	if code := do(s, "DELETE", "/ws/w/", nil, "").Code; !ok(code) || exists("ws/w") {
		t.Fatalf("DELETE after unlock / expiry: %d", code)
	}
	// the temporary locks of the checks are gone
	// (the clients' own locks stay, also on paths removed since: as x/net/webdav's memLS)
	left := s.locks.under(time.Now(), "/")
	slices.Sort(left)
	want := []string{tok, tokU, tokDir, tokV}
	slices.Sort(want)
	if !slices.Equal(left, want) {
		t.Fatalf("locks left: %v, want %v", left, want)
	}
	// ETag conditions on a file inside a removed tree are about that file; a link out of the share has none
	outside := filepath.Join(filepath.Dir(root), filepath.Base(root)+"-out2")
	os.MkdirAll(outside, 0o755)
	t.Cleanup(func() { os.RemoveAll(outside) })
	os.WriteFile(filepath.Join(outside, "secret"), []byte("s"), 0o644)
	mk("ws/x/keep.txt")
	os.Symlink(outside, filepath.Join(root, "ws", "x", "esc"))
	sfi, _ := os.Stat(filepath.Join(outside, "secret"))
	kfi, _ := os.Stat(filepath.Join(root, "ws", "x", "keep.txt"))
	if code := do(s, "DELETE", "/ws/x/", map[string]string{"If": "<http://example.com/ws/x/esc/secret> ([" + fileETag(sfi) + "])"}, "").Code; code != 412 {
		t.Fatalf("DELETE naming a file outside the share by its ETag: %d, want 412", code)
	}
	if code := do(s, "DELETE", "/ws/x/", map[string]string{"If": "<http://example.com/ws/x/keep.txt> ([" + fileETag(kfi) + "])"}, "").Code; !ok(code) {
		t.Fatalf("DELETE naming a file inside by its ETag: %d", code)
	}

}

// Which tags a request on a tree may name, and which locks belong to a tree.
func TestDeepLockTags(t *testing.T) {
	s, root := etagServer(t)
	ok := func(c int) bool { return c == 201 || c == 204 }
	mk := func(p string) {
		full := filepath.Join(root, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte("x"), 0o644)
	}
	notZero := " (Not [\"0\"])" // a condition that holds for any path
	// tags inside a tree only for the trees the request removes: not the source of a COPY, not a look-alike
	// folder ("/ws/a" is not inside "/ws/a2")
	mk("ws/a/x.txt")
	mk("ws/a2/x.txt")
	for _, c := range []struct{ m, p, dest, tag string }{
		{"COPY", "/ws/a/", "/ws/c/", "/ws/a/x.txt"},
		{"DELETE", "/ws/a/", "", "/ws/a2/x.txt"},
		{"DELETE", "/ws/a", "", "/ws/a2"},
		{"MOVE", "/ws/a/", "/ws/m/", "/ws/m2/x"},
	} {
		hdr := map[string]string{"If": "<http://example.com" + c.tag + ">" + notZero}
		if c.dest != "" {
			hdr["Destination"] = "http://example.com" + c.dest
		}
		if code := do(s, c.m, c.p, hdr, "").Code; code != 412 {
			t.Fatalf("%s %s naming %s: %d, want 412", c.m, c.p, c.tag, code)
		}
	}
	// a lock in a look-alike folder is not inside the tree
	tokA2 := lockFile(t, s, "/ws/a2/x.txt")
	if code := do(s, "COPY", "/ws/f.txt", map[string]string{"Destination": "http://example.com/ws/a/x.txt",
		"If": "<http://example.com/ws/a/x.txt>" + notZero}, "").Code; !ok(code) {
		t.Fatalf("COPY onto a file in a folder next to a locked one: %d", code)
	}
	if code := do(s, "DELETE", "/ws/a/", map[string]string{"If": "<http://example.com/ws/a/x.txt>" + notZero}, "").Code; !ok(code) {
		t.Fatalf("DELETE a folder next to a locked one: %d", code)
	}
	// COPY / MOVE onto a folder with a locked file: the lock's owner names the file in the destination
	mk("ws/d/in.txt")
	tokD := lockFile(t, s, "/ws/d/in.txt")
	if code := do(s, "COPY", "/ws/dir/", map[string]string{"Destination": "http://example.com/ws/d/",
		"If": "<http://example.com/ws/d/in.txt> (<" + tokD + ">)"}, "").Code; !ok(code) {
		t.Fatalf("COPY onto a folder with a locked file, its token named: %d", code)
	}
	// a destination's folder above it may be named: the client's depth infinity lock on it
	os.MkdirAll(filepath.Join(root, "ws", "dd"), 0o755)
	tokDD := lockDepth(t, s, "/ws/dd/", "infinity")
	if code := do(s, "COPY", "/ws/f.txt", map[string]string{"Destination": "http://example.com/ws/dd/g.txt",
		"If": "<http://example.com/ws/dd/> (<" + tokDD + ">)"}, "").Code; !ok(code) {
		t.Fatalf("COPY into a locked folder with its tag + token: %d", code)
	}
	// a refreshed lock keeps counting after its first timeout
	mk("ws/r/x.txt")
	body := `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockinfo>`
	w := do(s, "LOCK", "/ws/r/x.txt", map[string]string{"Depth": "0", "Timeout": "Second-1"}, body)
	tokR := strings.Trim(w.Header().Get("Lock-Token"), "<>")
	if w.Code != 200 || tokR == "" {
		t.Fatalf("LOCK: %d", w.Code)
	}
	if w := do(s, "LOCK", "/ws/r/x.txt", map[string]string{"If": "(<" + tokR + ">)", "Timeout": "Second-100"}, ""); w.Code != 200 {
		t.Fatalf("refresh: %d", w.Code)
	}
	time.Sleep(1100 * time.Millisecond)
	if code := do(s, "DELETE", "/ws/r/", map[string]string{"If": "<http://example.com/ws/r/>" + notZero}, "").Code; code != 412 {
		t.Fatalf("DELETE a folder with a refreshed lock inside: %d, want 412", code)
	}
	_ = tokA2
}
