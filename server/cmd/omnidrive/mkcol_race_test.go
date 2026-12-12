package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Many uploads into one folder at once (rclone --transfers 8): each makes sure the parent folder exists with
// MKCOL. x/net/webdav locks the path for the length of a MKCOL, so the others got 423 Locked (seen in CI).
func TestConcurrentMkcolNotLocked(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "ws"), 0o755)
	s, err := newServer(config{Root: root, UIDir: root})
	if err != nil {
		t.Fatal(err)
	}
	for round := 0; round < 50; round++ {
		dir := "/ws/d" + string(rune('a'+round%26)) + string(rune('a'+round/26)) + "/"
		var wg sync.WaitGroup
		codes := make([]int, 16)
		for i := range codes {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				r := httptest.NewRequest("MKCOL", dir, nil)
				w := httptest.NewRecorder()
				s.serveDAV(w, r, dir)
				codes[i] = w.Code
			}(i)
		}
		wg.Wait()
		created := 0
		for _, c := range codes {
			switch c {
			case 201:
				created++
			case 405: // already there
			default:
				t.Fatalf("round %d: MKCOL answered %d (codes %v)", round, c, codes)
			}
		}
		if created != 1 {
			t.Fatalf("round %d: %d MKCOL created the folder (codes %v)", round, created, codes)
		}
	}
}

// A lock a client really holds still stops a MKCOL without its token.
func TestMkcolRespectsClientLock(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "ws", "locked"), 0o755)
	s, err := newServer(config{Root: root, UIDir: root})
	if err != nil {
		t.Fatal(err)
	}
	body := `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockinfo>`
	r := httptest.NewRequest("LOCK", "/ws/locked/", strings.NewReader(body))
	r.Header.Set("Depth", "infinity")
	w := httptest.NewRecorder()
	s.serveDAV(w, r, "/ws/locked/")
	if w.Code != 200 {
		t.Fatalf("LOCK: %d %s", w.Code, w.Body)
	}
	r = httptest.NewRequest("MKCOL", "/ws/locked/new/", nil)
	w = httptest.NewRecorder()
	s.serveDAV(w, r, "/ws/locked/new/")
	if w.Code != 423 {
		t.Fatalf("MKCOL inside a locked folder without the token: %d, want 423", w.Code)
	}
}
