package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// inTime runs f; a request that waits for a pipe is set free and reported.
func inTime(t *testing.T, what, pipe string, f func()) {
	t.Helper()
	done := make(chan bool)
	go func() { f(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Errorf("%s waits for the pipe", what)
		if w, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close()
		}
		<-done
	}
}

// Opening a named pipe waits for a writer: no request may do that.
func TestPipeNeverWaits(t *testing.T) {
	s, root := etagServer(t)
	pipe := filepath.Join(root, "ws/pipe")
	if err := syscall.Mkfifo(pipe, 0o666); err != nil {
		t.Skip(err)
	}
	os.Symlink(pipe, filepath.Join(root, "ws/link"))
	prop := `<D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><a xmlns="x">1</a></D:prop></D:set></D:propertyupdate>`
	for _, p := range []string{"/ws/pipe", "/ws/link"} {
		for _, c := range []struct {
			m, body string
			h       map[string]string
			code    int
		}{
			{"GET", "", nil, 403}, {"HEAD", "", nil, 403}, {"GET", "", map[string]string{"Range": "bytes=0-5"}, 403},
			{"PROPFIND", "", map[string]string{"Depth": "0"}, 207}, {"PROPFIND", "", map[string]string{"Depth": "1"}, 207},
			{"PROPPATCH", prop, nil, 500}, {"COPY", "", map[string]string{"Destination": "http://example.com/ws/copy"}, 0},
		} {
			inTime(t, c.m+" "+p, pipe, func() {
				if got := do(s, c.m, p, c.h, c.body).Code; got != c.code && c.code != 0 {
					t.Errorf("%s %s: %d, want %d", c.m, p, got, c.code)
				}
			})
		}
	}
	inTime(t, "listing", pipe, func() {
		if w := do(s, "GET", "/ws/", nil, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "pipe") {
			t.Errorf("listing: %d", w.Code)
		}
	})
	if w := do(s, "GET", "/ws/f.txt", nil, ""); w.Code != 200 || w.Body.String() != "hello" {
		t.Errorf("a file: %d %q", w.Code, w.Body)
	}
	if w := do(s, "GET", "/ws/f.txt", map[string]string{"Range": "bytes=1-3"}, ""); w.Code != 206 || w.Body.String() != "ell" {
		t.Errorf("part of a file: %d %q", w.Code, w.Body)
	}
	if c := do(s, "GET", "/ws/none", nil, "").Code; c != 404 {
		t.Errorf("nothing there: %d", c)
	}
	if c := do(s, "DELETE", "/ws/pipe", nil, "").Code; c != 204 {
		t.Errorf("DELETE: %d", c)
	}
}

// The API: downloads and zips of a folder with pipes and sockets in it.
func TestPipeInDownloads(t *testing.T) {
	a := limitsAPI(t)
	d := filepath.Join(filepath.Dir(a.c.Root), "store")
	put(t, d, "a.txt=1", "sub/b.txt=2")
	pipe := filepath.Join(d, "pipe")
	if err := syscall.Mkfifo(pipe, 0o666); err != nil {
		t.Skip(err)
	}
	syscall.Mkfifo(filepath.Join(d, "sub/pipe2"), 0o666)
	inTime(t, "sendFile", pipe, func() { // it was a file when it was checked
		w := httptest.NewRecorder()
		q := &apiReq{a: a, w: w, r: httptest.NewRequest("GET", "/", nil)}
		q.sendFile(pipe, "application/octet-stream", "pipe")
		if w.Code != 404 {
			t.Errorf("sendFile: %d", w.Code)
		}
	})
	inTime(t, "zip", pipe, func() {
		tmp, zip, err := a.makeZip(d, []string{"@ZIP@", "."}, 20*time.Second)
		if err != nil {
			t.Error(err)
			return
		}
		defer os.RemoveAll(tmp)
		if b, _ := os.ReadFile(zip); !strings.Contains(string(b), "sub/b.txt") || strings.Contains(string(b), "pipe2") {
			t.Error("the zip lacks a file, or has a pipe")
		}
	})
	inTime(t, "zip of the pipe", pipe, func() {
		if _, _, err := a.makeZip(d, []string{"@ZIP@", "./pipe"}, 20*time.Second); err != errZipEmpty {
			t.Error(err)
		}
	})
}
