package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 1536: "1.5 KiB",
		10239: "10.0 KiB", 1048576 + 52429: "1.1 MiB", 5<<30 + 7: "5.0 GiB"} {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestCleanPath(t *testing.T) {
	for in, want := range map[string]string{"/": "/", "/a//b/": "/a/b/", "/a/./b": "/a/b", "/a/../b/": "/b/", "/a/b/..": "/a/"} {
		if got, ok := cleanPath(in); !ok || got != want {
			t.Errorf("cleanPath(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"/../etc/passwd", "/a/../../b", "a", "/x\x00"} {
		if _, ok := cleanPath(in); ok {
			t.Errorf("cleanPath(%q) accepted", in)
		}
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int64{"0": 0, "": 0, "1024": 1024, "500k": 500 << 10, "100m": 100 << 20, "10G": 10 << 30} {
		if got, err := parseSize(in); err != nil || got != want {
			t.Errorf("parseSize(%q) = %d %v", in, got, err)
		}
	}
	if _, err := parseSize("abc"); err == nil {
		t.Error("parseSize(abc) accepted")
	}
}

func TestRootLock(t *testing.T) {
	cases := []struct {
		method, path, dest string
		blocked            bool
	}{
		{"PUT", "/file.txt", "", true}, {"MKCOL", "/New/", "", true}, {"DELETE", "/Share", "", true},
		{"PUT", "/Share/file.txt", "", false}, {"GET", "/file.txt", "", false},
		{"COPY", "/Share/a", "http://h/b", true}, {"MOVE", "/Share/a", "/Share/b", false}, {"COPY", "/Share/a", "/b/", true},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, c.path, nil)
		if c.dest != "" {
			r.Header.Set("Destination", c.dest)
		}
		if got := rootLock(r, c.path) != ""; got != c.blocked {
			t.Errorf("%s %s -> %s: blocked %v, want %v", c.method, c.path, c.dest, got, c.blocked)
		}
	}
}

func TestLimiter(t *testing.T) {
	l := newLimiter(20)
	ok := 0
	for i := 0; i < 100; i++ {
		if l.allow("1.2.3.4", 40) {
			ok++
		}
	}
	if ok < 40 || ok > 42 {
		t.Errorf("burst of 40: %d allowed", ok)
	}
	if !l.allow("5.6.7.8", 40) {
		t.Error("other client refused")
	}
}

func TestLimiterDelay(t *testing.T) {
	l := newLimiter(100)
	var waits, refused int
	for i := 0; i < 1200; i++ {
		w, ok := l.reserve("ip", 1000, 400)
		if !ok {
			refused++
		} else if w > 0 {
			waits++
		}
	}
	if refused < 150 || refused > 210 || waits < 550 || waits > 610 {
		t.Errorf("waits %d refused %d", waits, refused)
	}
}

func TestHiddenDot(t *testing.T) {
	for p, want := range map[string]bool{
		"/docs/a.txt": false, "/docs/._a.txt": false, "/docs/.DS_Store": false,
		"/docs/.env": true, "/docs/._": true, "/.git/._a": true, "/docs/.ssh/.DS_Store": true, "/docs/._x/y": true,
	} {
		if got := hiddenDot(p); got != want {
			t.Errorf("hiddenDot(%q) = %v, want %v", p, got, want)
		}
	}
}

// realpath must give what Python's os.path.realpath gives (the API's share boundary checks depend on it).
func TestRealpathLikePython(t *testing.T) {
	d := t.TempDir()
	d, _ = filepath.EvalSymlinks(d)
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(d, "share/sub"), 0o755))
	must(os.Symlink(filepath.Join(d, "share"), filepath.Join(d, "link")))
	must(os.Symlink("/etc/no-such-file", filepath.Join(d, "share/out"))) // outside, target missing
	must(os.Symlink("sub/../..", filepath.Join(d, "share/up")))          // relative, climbs out
	must(os.Symlink("loop2", filepath.Join(d, "share/loop1")))
	must(os.Symlink("loop1", filepath.Join(d, "share/loop2")))
	cases := map[string]string{
		filepath.Join(d, "link/sub"):        filepath.Join(d, "share/sub"),
		filepath.Join(d, "link/out"):        "/etc/no-such-file",
		filepath.Join(d, "link/out/x"):      "/etc/no-such-file/x",
		filepath.Join(d, "link/up"):         d,
		filepath.Join(d, "link/missing/a"):  filepath.Join(d, "share/missing/a"),
		filepath.Join(d, "link/sub/../sub"): filepath.Join(d, "share/sub"),
	}
	for in, want := range cases {
		if got := realpath(in); got != want {
			t.Errorf("realpath(%q) = %q, want %q", in, got, want)
		}
	}
	if got := realpath(filepath.Join(d, "link/loop1")); got != filepath.Join(d, "share/loop1") {
		t.Errorf("loop: %q", got)
	}
}
