package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/webdav"
)

const lockBody = `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype><D:owner>%s</D:owner></D:lockinfo>`

var reTimeout = regexp.MustCompile(`<D:timeout>Second-(-?\d+)</D:timeout>`)

// takeLock: LOCK p; the token, the seconds the answer gives, the status.
func takeLock(s *server, p, depth, timeout string) (string, int, int) {
	h := map[string]string{"Depth": depth}
	if timeout != "" {
		h["Timeout"] = timeout
	}
	w := do(s, "LOCK", p, h, fmt.Sprintf(lockBody, "me"))
	sec := -99
	if m := reTimeout.FindStringSubmatch(w.Body.String()); m != nil {
		sec, _ = strconv.Atoi(m[1])
	}
	return strings.Trim(w.Header().Get("Lock-Token"), "<>"), sec, w.Code
}

func ifTok(tok string) map[string]string { return map[string]string{"If": "(<" + tok + ">)"} }

func okCode(c int) bool { return c == 200 || c == 201 || c == 204 }

// The token of a lock cannot be worked out from another one: memLS counts up, writes included.
func TestLockTokenGuess(t *testing.T) {
	s, root := etagServer(t)
	victim, _, c := takeLock(s, "/ws/f.txt", "0", "")
	if !okCode(c) {
		t.Fatal(c)
	}
	seen := map[string]bool{victim: true}
	var mine string
	for i := range 50 {
		do(s, "PUT", "/ws/other.txt", nil, "x") // a temporary lock of its own
		mine, _, _ = takeLock(s, fmt.Sprintf("/ws/m%d.txt", i), "0", "")
		if !regexp.MustCompile(`^opaquelocktoken:[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`).MatchString(mine) || seen[mine] {
			t.Errorf("token %q", mine)
		}
		seen[mine] = true
	}
	guesses := []string{"", "opaquelocktoken:", strings.ToUpper(victim), victim[:len(victim)-1], mine}
	if n, err := strconv.ParseInt(mine, 10, 64); err == nil {
		for d := range int64(300) {
			guesses = append(guesses, strconv.FormatInt(n-d, 10))
		}
	}
	for d := range int64(400) { // memLS's own tokens
		guesses = append(guesses, strconv.FormatInt(time.Now().Unix()+200-d, 10))
	}
	for _, g := range guesses {
		for _, m := range []string{"PUT", "DELETE"} {
			if c := do(s, m, "/ws/f.txt", ifTok(g), "stolen").Code; okCode(c) {
				t.Fatalf("%s with the guess %q: %d", m, g, c)
			}
		}
		if c := do(s, "UNLOCK", "/ws/f.txt", map[string]string{"Lock-Token": "<" + g + ">"}, "").Code; g != mine && c == 204 {
			t.Fatalf("UNLOCK with the guess %q", g)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "ws/f.txt")); string(b) == "stolen" {
		t.Error("overwritten")
	}
	if c := do(s, "PUT", "/ws/f.txt", nil, "x").Code; c != 423 {
		t.Errorf("no token: %d", c)
	}
	// a client's whole round
	if c := do(s, "PUT", "/ws/f.txt", ifTok(victim), "mine").Code; !okCode(c) {
		t.Errorf("own token: %d", c)
	}
	w := do(s, "LOCK", "/ws/f.txt", ifTok(victim), "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), victim) || !strings.Contains(w.Body.String(), "<D:owner>me</D:owner>") {
		t.Errorf("refresh: %d %s", w.Code, w.Body)
	}
	if c := do(s, "UNLOCK", "/ws/f.txt", map[string]string{"Lock-Token": "<" + victim + ">"}, "").Code; c != 204 {
		t.Errorf("unlock: %d", c)
	}
	if c := do(s, "PUT", "/ws/f.txt", nil, "x").Code; !okCode(c) {
		t.Errorf("after unlock: %d", c)
	}
}

func TestLockTimeouts(t *testing.T) {
	s, _ := etagServer(t)
	for h, want := range map[string]int{"": 600, "Infinite": 600, "Infinite, Second-4100000000": 600, "Second-4100000000": 3600,
		"Second-4100000000, Infinite": 3600, "Second-3601": 3600, "Second-120": 120, " Second-180 , Infinite": 180} {
		tok, sec, c := takeLock(s, "/ws/f.txt", "0", h)
		if !okCode(c) || sec != want {
			t.Errorf("LOCK Timeout %q: %d, %d s, want %d", h, c, sec, want)
		}
		hd := ifTok(tok)
		if h != "" {
			hd["Timeout"] = h
		}
		w := do(s, "LOCK", "/ws/f.txt", hd, "")
		if m := reTimeout.FindStringSubmatch(w.Body.String()); w.Code != 200 || m == nil || m[1] != strconv.Itoa(want) {
			t.Errorf("refresh Timeout %q: %d %s", h, w.Code, w.Body)
		}
		do(s, "UNLOCK", "/ws/f.txt", map[string]string{"Lock-Token": "<" + tok + ">"}, "")
	}
	for _, h := range []string{"Second-", "Second--5", "Second-+5", "Second-4294967296", "forever", "infinite"} {
		if _, _, c := takeLock(s, "/ws/f.txt", "0", h); c != 400 {
			t.Errorf("Timeout %q: %d", h, c)
		}
	}
	// it ends by itself, and Depth infinity gives the tree back
	if _, sec, c := takeLock(s, "/ws/dir/", "infinity", "Second-1"); !okCode(c) || sec != 1 {
		t.Fatal(c, sec)
	}
	if c := do(s, "PUT", "/ws/dir/new.txt", nil, "x").Code; c != 423 {
		t.Errorf("in a locked folder: %d", c)
	}
	time.Sleep(1100 * time.Millisecond)
	if c := do(s, "PUT", "/ws/dir/new.txt", nil, "x").Code; !okCode(c) {
		t.Errorf("after its time: %d", c)
	}
}

// The same with a clock: no lock outlives an hour without a refresh, whatever the caller asks trackLS for.
func TestLockExpiry(t *testing.T) {
	ls, now := newTrackLS(), time.Now()
	for _, c := range []struct{ ask, get time.Duration }{{-1, lockDefault}, {100 * time.Hour, lockMax}, {time.Minute, time.Minute}} {
		if _, err := ls.createClient(now, webdav.LockDetails{Root: "/b", Duration: c.ask}); err != nil {
			t.Fatal(err)
		}
		if n := len(ls.under(now.Add(c.get), "/b")); n != 0 {
			t.Errorf("%v: no end", c.ask)
		}
		tok, err := ls.createClient(now, webdav.LockDetails{Root: "/a/", Duration: c.ask})
		if err != nil {
			t.Fatal(err)
		}
		if n := len(ls.under(now.Add(c.get-1), "/a")); n != 1 {
			t.Errorf("%v: ended early", c.ask)
		}
		at := now.Add(c.get - 1)
		if d, err := ls.Refresh(at, tok, c.ask); err != nil || d.Duration != c.get {
			t.Errorf("refresh %v: %v %v", c.ask, d.Duration, err)
		}
		if n := len(ls.under(at.Add(c.get-1), "/a")); n != 1 {
			t.Errorf("%v: refresh did not extend", c.ask)
		}
		end := at.Add(c.get)
		if _, err := ls.Refresh(end, tok, -1); err != webdav.ErrNoSuchLock {
			t.Errorf("%v: still there: %v", c.ask, err)
		}
		if ls.n != 0 || len(ls.m) != 0 {
			t.Errorf("left: %d %v", ls.n, ls.m)
		}
		now = end
	}
	// a request in progress keeps its lock, and the client can extend it meanwhile (a long upload)
	tok, _ := ls.createClient(now, webdav.LockDetails{Root: "/a", Duration: time.Minute})
	cond := webdav.Condition{Token: tok}
	release, err := ls.Confirm(now, "/a", "", cond)
	if err != nil {
		t.Fatal(err)
	}
	late := now.Add(5 * time.Minute)
	if _, err := ls.Create(late, webdav.LockDetails{Root: "/a", Duration: -1, ZeroDepth: true}); err != webdav.ErrLocked || len(ls.under(late, "/")) != 1 {
		t.Errorf("the lock of an upload ended: %v", err)
	}
	if _, err := ls.Refresh(late, tok, time.Minute); err != nil {
		t.Errorf("refresh during an upload: %v", err)
	}
	release()
	if release, err = ls.Confirm(late.Add(59*time.Second), "/a", "", cond); err != nil {
		t.Fatal("extended lock:", err)
	}
	release()
	if _, err := ls.Confirm(late.Add(time.Minute), "/a", "", cond); err != webdav.ErrConfirmationFailed {
		t.Error("over:", err)
	}
	if ls.n != 0 || len(ls.m) != 0 {
		t.Errorf("left: %d %v", ls.n, ls.m)
	}
}

func TestLockLimits(t *testing.T) {
	s, root := etagServer(t)
	first, _, _ := takeLock(s, "/ws/f.txt", "0", "")
	if c := do(s, "LOCK", "/ws/big.txt", map[string]string{"Depth": "0"}, fmt.Sprintf(lockBody, strings.Repeat("o", 300<<10))).Code; c != 413 {
		t.Errorf("owner of 300 KiB: %d", c)
	}
	if _, err := os.Stat(filepath.Join(root, "ws/big.txt")); err == nil {
		t.Error("the refused LOCK made the file")
	}
	owner := fmt.Sprintf(lockBody, strings.Repeat("o", 15<<10))
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := 1; i < maxLocks; i++ {
		if c := do(s, "LOCK", fmt.Sprintf("/ws/dir/l%d", i), map[string]string{"Depth": "0"}, owner).Code; c != 201 {
			t.Fatalf("lock %d: %d", i, c)
		}
	}
	for range 200 {
		if _, _, c := takeLock(s, "/ws/more.txt", "0", ""); c != 507 {
			t.Fatalf("over the limit: %d", c)
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if mb := (int64(after.HeapAlloc) - int64(before.HeapAlloc)) >> 20; mb > 40 {
		t.Errorf("%d MB for the locks", mb)
	}
	if _, err := s.locks.createClient(time.Now(), webdav.LockDetails{Root: "/ws/x"}); err != errTooManyLocks {
		t.Error(err)
	}
	// everyone else goes on: writes, refreshes, the locks held
	if c := do(s, "PUT", "/ws/more.txt", nil, "x").Code; !okCode(c) {
		t.Errorf("a write at the limit: %d", c)
	}
	if c := do(s, "PUT", "/ws/f.txt", nil, "x").Code; c != 423 {
		t.Errorf("the first lock is gone: %d", c)
	}
	if c := do(s, "LOCK", "/ws/f.txt", ifTok(first), "").Code; c != 200 {
		t.Errorf("refresh at the limit: %d", c)
	}
	do(s, "UNLOCK", "/ws/f.txt", map[string]string{"Lock-Token": "<" + first + ">"}, "")
	if _, _, c := takeLock(s, "/ws/more.txt", "0", ""); !okCode(c) {
		t.Errorf("a place is free: %d", c)
	}
}

// A lock ends with what it is on; one on something that stays does not.
func TestLocksEndWithResource(t *testing.T) {
	s, root := etagServer(t)
	mk := func(p string) {
		full := filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(full), 0o755)
		os.WriteFile(full, []byte("x"), 0o644)
	}
	to := func(d string, h map[string]string) map[string]string {
		h["Destination"] = "http://example.com" + d
		return h
	}
	count := func(what string, want int) {
		t.Helper()
		if n := len(s.locks.under(time.Now(), "/")); n != want || s.locks.n != want || len(s.locks.m) != want {
			t.Errorf("%s: %d locks (%d, %d), want %d", what, n, s.locks.n, len(s.locks.m), want)
		}
	}
	mk("ws/t/a.txt")
	tree, _, _ := takeLock(s, "/ws/t/", "infinity", "")
	other, _, _ := takeLock(s, "/ws/t2.txt", "0", "") // same beginning, not in the tree
	if c := do(s, "DELETE", "/ws/t/", ifTok(tree), "").Code; c != 204 {
		t.Fatal(c)
	}
	count("DELETE", 1)
	if c := do(s, "MKCOL", "/ws/t/", nil, "").Code; c != 201 {
		t.Errorf("the folder again: %d", c)
	}
	if c := do(s, "PUT", "/ws/t/a.txt", nil, "x").Code; c != 201 {
		t.Errorf("a file in it: %d", c)
	}
	// one member: the lock of the folder above stays
	tree, _, _ = takeLock(s, "/ws/t/", "infinity", "")
	if c := do(s, "DELETE", "/ws/t/a.txt", ifTok(tree), "").Code; c != 204 {
		t.Error(c)
	}
	if c := do(s, "PUT", "/ws/t/a.txt", nil, "x").Code; c != 423 {
		t.Errorf("the folder's lock: %d", c)
	}
	do(s, "UNLOCK", "/ws/t/", map[string]string{"Lock-Token": "<" + tree + ">"}, "")

	// refused or failed: nothing ends
	mk("ws/t/sub/in.txt")
	in, _, _ := takeLock(s, "/ws/t/sub/in.txt", "0", "")
	count("before", 2)
	for _, h := range []map[string]string{{}, ifTok(other)} {
		if c := do(s, "DELETE", "/ws/t/", h, "").Code; c != 423 && c != 412 {
			t.Errorf("DELETE over someone's lock: %d", c)
		}
	}
	named := map[string]string{"If": "<http://example.com/ws/t/sub/in.txt> (<" + in + ">)"}
	if c := do(s, "MOVE", "/ws/t/", to("/ws/dir/", map[string]string{"If": named["If"], "Overwrite": "F"}), "").Code; c != 412 {
		t.Errorf("MOVE, Overwrite F: %d", c)
	}
	count("after refusals", 2)
	if c := do(s, "PUT", "/ws/t/sub/in.txt", nil, "y").Code; c != 423 {
		t.Errorf("still locked: %d", c)
	}

	// MOVE: the lock does not follow, and the old name is free
	if c := do(s, "MOVE", "/ws/t/", to("/ws/moved/", named), "").Code; !okCode(c) {
		t.Fatalf("MOVE: %d", c)
	}
	count("MOVE", 1)
	for _, p := range []string{"/ws/moved/sub/in.txt", "/ws/t/sub/in.txt"} {
		if c := do(s, "PUT", p, nil, "y").Code; !okCode(c) {
			t.Errorf("PUT %s after MOVE: %d", p, c)
		}
	}

	// COPY / MOVE onto a folder: what was in it is gone, with its locks; a lock on the folder itself stays
	for _, m := range []string{"COPY", "MOVE"} {
		mk("ws/src/n.txt")
		mk("ws/dst/old.txt")
		old, _, _ := takeLock(s, "/ws/dst/old.txt", "0", "")
		self, _, _ := takeLock(s, "/ws/dst/", "0", "")
		h := map[string]string{"If": "<http://example.com/ws/dst/> (<" + self + ">) <http://example.com/ws/dst/old.txt> (<" + old + ">)"}
		if c := do(s, m, "/ws/src/", to("/ws/dst/", h), "").Code; c != 204 {
			t.Fatalf("%s onto the folder: %d", m, c)
		}
		count(m, 2)
		if c := do(s, "PUT", "/ws/dst/old.txt", nil, "y").Code; !okCode(c) {
			t.Errorf("%s: the old member's name: %d", m, c)
		}
		if c := do(s, "UNLOCK", "/ws/dst/", map[string]string{"Lock-Token": "<" + self + ">"}, "").Code; c != 204 {
			t.Errorf("%s: the folder's own lock: %d", m, c)
		}
	}
	// a source someone else locked can be copied, and keeps its lock
	takeLock(s, "/ws/f.txt", "0", "")
	if c := do(s, "COPY", "/ws/f.txt", to("/ws/copy.txt", map[string]string{}), "").Code; c != 201 {
		t.Error(c)
	}
	if c := do(s, "PUT", "/ws/f.txt", nil, "y").Code; c != 423 {
		t.Errorf("the source's lock: %d", c)
	}
}

// A DELETE that fails on the disk leaves the locks.
func TestLockStaysAfterFailedDelete(t *testing.T) {
	s, err := newServer(config{Root: "/proc/sys/kernel", UIDir: t.TempDir()}) // nobody can delete there, root neither
	if err != nil {
		t.Skip(err)
	}
	const p = "/random/boot_id"
	tok, _, c := takeLock(s, p, "0", "")
	if !okCode(c) {
		t.Fatal(c)
	}
	if c := do(s, "DELETE", p, ifTok(tok), "").Code; c != 405 {
		t.Fatalf("DELETE: %d", c)
	}
	if n := s.locks.under(time.Now(), "/"); len(n) != 1 || n[0] != tok {
		t.Errorf("lock lost: %v", n)
	}
}

func TestLocksInParallel(t *testing.T) {
	s, _ := etagServer(t)
	done := make(chan bool)
	for g := range 8 {
		go func() {
			defer func() { done <- true }()
			for i := range 60 {
				p := fmt.Sprintf("/ws/p%d.txt", (g+i)%3)
				tok, _, c := takeLock(s, p, "0", "")
				if !okCode(c) {
					do(s, "DELETE", p, nil, "")
					continue
				}
				do(s, "PUT", p, ifTok(tok), "x")
				if i%2 == 0 {
					do(s, "DELETE", p, ifTok(tok), "")
				} else {
					do(s, "LOCK", p, ifTok(tok), "")
					do(s, "UNLOCK", p, map[string]string{"Lock-Token": "<" + tok + ">"}, "")
				}
			}
		}()
	}
	for range 8 {
		<-done
	}
	if s.locks.n != 0 || len(s.locks.m) != 0 {
		t.Errorf("left: %d, %v", s.locks.n, s.locks.m)
	}
	for i := range 3 { // memLS agrees
		if c := do(s, "PUT", fmt.Sprintf("/ws/p%d.txt", i), nil, "x").Code; !okCode(c) {
			t.Error(c)
		}
	}
}

func TestLockBodyCut(t *testing.T) {
	s, _ := etagServer(t)
	r := httptest.NewRequest("LOCK", "/ws/f.txt", http.NoBody)
	w := httptest.NewRecorder()
	s.serveDAV(w, r, "/ws/f.txt")
	if w.Code != 400 {
		t.Errorf("no body, no token: %d", w.Code)
	}
}
