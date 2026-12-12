package main

import (
	"strings"
	"testing"
)

// PROPPATCH on a folder (Windows Explorer sets properties on a new folder): was a 500, x/net/webdav opens what it
// patches read-write.
func TestProppatchFolder(t *testing.T) {
	s, _ := etagServer(t)
	pp := `<?xml version="1.0"?><D:propertyupdate xmlns:D="DAV:" xmlns:Z="urn:schemas-microsoft-com:"><D:set><D:prop><Z:Win32FileAttributes>00000010</Z:Win32FileAttributes></D:prop></D:set></D:propertyupdate>`
	for _, p := range []string{"/ws/dir/", "/ws/dir", "/ws/f.txt"} {
		if w := do(s, "PROPPATCH", p, nil, pp); w.Code != 207 || !strings.Contains(w.Body.String(), "200 OK") {
			t.Fatalf("PROPPATCH %s: %d %s", p, w.Code, w.Body)
		}
	}
	w := do(s, "PROPFIND", "/ws/dir/", map[string]string{"Depth": "0"}, "")
	if w.Code != 207 || !strings.Contains(w.Body.String(), "00000010") {
		t.Fatalf("PROPFIND after PROPPATCH: %d %s", w.Code, w.Body)
	}
	// still a folder: no write went to it
	if w := do(s, "PUT", "/ws/dir", nil, "x"); w.Code < 400 {
		t.Fatalf("PUT onto a folder: %d", w.Code)
	}
}
