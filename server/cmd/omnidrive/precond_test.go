package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A write with conditions happens only when they are met, and says 412 otherwise.
func TestWriteConditions(t *testing.T) {
	s, root := etagServer(t)
	f := filepath.Join(root, "ws/f.txt")
	old := time.Date(2025, 1, 2, 3, 4, 5, 6, time.UTC)
	tag := `"1816c11eeef332065"`
	same, before, after := old.Format(http.TimeFormat), old.Add(-time.Second).Format(http.TimeFormat), old.Add(time.Hour).Format(http.TimeFormat)
	for _, c := range []struct {
		h    string // "Header: value", several with |
		f, n bool   // may write the existing /ws/f.txt, the new /ws/new.txt
	}{
		{"If-Match: " + tag, true, false},
		{"If-Match: " + `"other", ` + tag, true, false},
		{"If-Match: " + `"other"|If-Match: ` + tag, true, false},
		{"If-Match: " + `"a,b" ,, ` + tag, true, false},
		{`If-Match: "other"`, false, false},
		{"If-Match: W/" + tag, false, false},
		{"If-Match: " + strings.Trim(tag, `"`), false, false}, // no quotes
		{"If-Match: " + tag + " x", false, false},
		{"If-Match: " + tag[:len(tag)-1], false, false},
		{"If-Match: ", false, false},
		{"If-Match: *", true, false},
		{"If-None-Match: *", false, true},
		{"If-None-Match: " + tag, false, true},
		{"If-None-Match: W/" + tag, false, true},
		{`If-None-Match: "other"`, true, true},
		{"If-None-Match: " + strings.Trim(tag, `"`), false, false},
		{"If-Unmodified-Since: " + same, true, true},
		{"If-Unmodified-Since: " + after, true, true},
		{"If-Unmodified-Since: " + before, false, true},
		{"If-Unmodified-Since: yesterday", true, true},
		{"If-Match: " + tag + "|If-Unmodified-Since: " + before, true, false}, // If-Match decides
		{"If-Match: " + tag + `|If-None-Match: "other"`, true, false},
		{"If-Match: " + tag + "|If-None-Match: *", false, false},
	} {
		for p, want := range map[string]bool{"/ws/f.txt": c.f, "/ws/new.txt": c.n} {
			for _, m := range []string{"PUT", "DELETE", "MOVE", "COPY", "PROPPATCH", "MKCOL", "LOCK"} {
				if p == "/ws/new.txt" && m != "PUT" && m != "MKCOL" && m != "LOCK" || p == "/ws/f.txt" && m == "MKCOL" && want {
					continue // nothing there to work on / a file is there
				}
				os.RemoveAll(filepath.Join(root, "ws/new.txt"))
				os.RemoveAll(filepath.Join(root, "ws/to.txt"))
				os.WriteFile(f, []byte("hello"), 0o644)
				os.Chtimes(f, old, old)
				body := map[string]string{"PUT": "changed", "LOCK": fmt.Sprintf(lockBody, "o"),
					"PROPPATCH": `<D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><a xmlns="x">1</a></D:prop></D:set></D:propertyupdate>`}[m]
				r := httptest.NewRequest(m, "http://example.com"+p, strings.NewReader(body))
				r.Header.Set("Destination", "http://example.com/ws/to.txt")
				if m != "MOVE" && m != "COPY" {
					r.Header.Del("Destination")
				}
				for _, h := range strings.Split(c.h, "|") {
					k, v, _ := strings.Cut(h, ": ")
					r.Header.Add(k, v)
				}
				w := httptest.NewRecorder()
				s.serveDAV(w, r, p)
				if got := w.Code < 300; got != want || !got && w.Code != 412 {
					t.Errorf("%s %s with %s: %d, allowed should be %v", m, p, c.h, w.Code, want)
				}
				if !want {
					b, _ := os.ReadFile(f)
					_, e1 := os.Stat(filepath.Join(root, "ws/new.txt"))
					_, e2 := os.Stat(filepath.Join(root, "ws/to.txt"))
					if string(b) != "hello" || e1 == nil || e2 == nil {
						t.Errorf("%s %s with %s: refused, but something changed", m, p, c.h)
					}
				}
				if s.locks.n != 0 && m == "LOCK" {
					do(s, "UNLOCK", p, map[string]string{"Lock-Token": w.Header().Get("Lock-Token")}, "")
				}
				if len(s.locks.m) != 0 {
					t.Fatalf("%s %s: a lock is left", m, p)
				}
			}
		}
	}
	// a locked file: the lock comes first, and with its token the condition still counts
	tok := lockFile(t, s, "/ws/f.txt")
	if c := do(s, "PUT", "/ws/f.txt", map[string]string{"If-Match": "*"}, "x").Code; c != 423 {
		t.Errorf("locked: %d", c)
	}
	h := ifTok(tok)
	h["If-Match"] = `"other"`
	if c := do(s, "PUT", "/ws/f.txt", h, "x").Code; c != 412 {
		t.Errorf("token, wrong ETag: %d", c)
	}
	if c := do(s, "DELETE", "/ws/f.txt", h, "").Code; c != 412 || len(s.locks.m) != 1 {
		t.Errorf("DELETE with the token, wrong ETag: %d, %d locks", c, len(s.locks.m))
	}
	h["If-Match"] = "*"
	if c := do(s, "PUT", "/ws/f.txt", h, "x").Code; !okCode(c) {
		t.Errorf("token, If-Match *: %d", c)
	}
	// reading is as before
	if c := do(s, "PROPFIND", "/ws/f.txt", map[string]string{"Depth": "0", "If-Match": `"other"`}, "").Code; c != 207 {
		t.Errorf("PROPFIND: %d", c)
	}
	// a folder has no ETag
	fi, _ := os.Stat(filepath.Join(root, "ws/dir"))
	for _, h := range []string{fileETag(fi), tag, "*"} {
		want := h == "*"
		if c := do(s, "DELETE", "/ws/dir", map[string]string{"If-Match": h}, "").Code; okCode(c) != want {
			t.Errorf("DELETE a folder, If-Match %s: %d", h, c)
		}
	}
}

// The ETag a PUT answers is the one the next PUT may use, also with the client's own time.
func TestPutETagChain(t *testing.T) {
	s, _ := etagServer(t)
	for _, mt := range []string{"", "1700000000"} {
		tag := ""
		for i := range 3 {
			h := map[string]string{"If-Match": tag}
			if i == 0 {
				h = map[string]string{"If-None-Match": "*"}
			}
			if mt != "" {
				h["X-OC-Mtime"] = mt
			}
			w := do(s, "PUT", "/ws/chain"+mt, h, strings.Repeat("x", i+1))
			if w.Code != 201 {
				t.Fatalf("PUT %d (mtime %q) with %v: %d", i, mt, h, w.Code)
			}
			tag = w.Header().Get("ETag")
			if g := do(s, "GET", "/ws/chain"+mt, nil, "").Header().Get("ETag"); g != tag {
				t.Errorf("PUT says %s, GET %s", tag, g)
			}
		}
	}
}

type bodyHook struct {
	io.Reader
	f func()
}

func (b *bodyHook) Read(p []byte) (int, error) {
	if b.f != nil {
		b.f()
		b.f = nil
	}
	return b.Reader.Read(p)
}

// The file changes on the disk (SMB, SFTP) while the upload comes in.
func TestConditionsAtTheEnd(t *testing.T) {
	s, root := etagServer(t)
	for _, c := range []struct{ p, h, v string }{{"f.txt", "If-Match", `"1816c11eeef332065"`}, {"new.txt", "If-None-Match", "*"}} {
		full := filepath.Join(root, "ws", c.p)
		r := httptest.NewRequest("PUT", "/ws/"+c.p, &bodyHook{strings.NewReader("upload"), func() { os.WriteFile(full, []byte("someone else"), 0o644) }})
		r.Header.Set(c.h, c.v)
		w := httptest.NewRecorder()
		s.serveDAV(w, r, "/ws/"+c.p)
		if b, _ := os.ReadFile(full); w.Code != 412 || string(b) != "someone else" {
			t.Errorf("%s: %d, the file is %q", c.h, w.Code, b)
		}
	}
	if l, _ := filepath.Glob(filepath.Join(root, "ws", uploadTemp+"*")); len(l) != 0 {
		t.Errorf("left: %v", l)
	}
	// in the last moment: the rename itself refuses
	c := &precond{full: filepath.Join(root, "ws/none"), none: []string{"*"}}
	tmp, target := filepath.Join(root, "ws/tmp"), filepath.Join(root, "ws/g.txt")
	os.WriteFile(tmp, []byte("t"), 0o644)
	if err := c.place(tmp, target); err != errPrecondition || !c.failed {
		t.Error(err)
	}
	if b, _ := os.ReadFile(target); string(b) != "other" {
		t.Errorf("replaced: %q", b)
	}
}

// Many clients at once: one creates the file, one changes each version.
func TestConditionsInParallel(t *testing.T) {
	s, root := etagServer(t)
	tag := map[string]string{"If-None-Match": "*"}
	for round := range 10 {
		var wg sync.WaitGroup
		var mu sync.Mutex
		won := ""
		for g := range 12 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for try := 0; ; try++ {
					body := fmt.Sprintf("%d-%d", round, g)
					w := do(s, "PUT", "/ws/race.txt", tag, body)
					if w.Code == 423 && try < 2000 { // another one is writing: ask again
						time.Sleep(time.Millisecond)
						continue
					}
					mu.Lock()
					if w.Code == 201 {
						if won != "" {
							t.Errorf("round %d: %s and %s both wrote", round, won, body)
						}
						won = body
					} else if w.Code != 412 {
						t.Errorf("%d", w.Code)
					}
					mu.Unlock()
					return
				}
			}()
		}
		wg.Wait()
		if b, _ := os.ReadFile(filepath.Join(root, "ws/race.txt")); won == "" || string(b) != won {
			t.Fatalf("round %d: winner %q, file %q", round, won, b)
		}
		tag = map[string]string{"If-Match": do(s, "GET", "/ws/race.txt", nil, "").Header().Get("ETag")}
	}
}
