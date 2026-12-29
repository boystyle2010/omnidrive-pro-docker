package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

// tree: every path below dir with its content ("/" folder, "-> x" link), for comparing before and after.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		switch {
		case d.IsDir():
			rel += "/"
		case d.Type()&fs.ModeSymlink != 0:
			to, _ := os.Readlink(p)
			rel += " -> " + to
		case d.Type().IsRegular():
			b, _ := os.ReadFile(p)
			rel += "=" + string(b)
		}
		if out = append(out, rel); len(out) > 5000 {
			return fmt.Errorf("endless tree")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func put(t *testing.T, root string, files ...string) {
	t.Helper()
	for _, f := range files {
		p, body, _ := strings.Cut(f, "=")
		p = filepath.Join(root, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func to(dest string, more ...string) map[string]string {
	h := map[string]string{"Destination": "http://example.com" + dest}
	for i := 0; i+1 < len(more); i += 2 {
		h[more[i]] = more[i+1]
	}
	return h
}

// quick runs one request that must not hang.
func quick(t *testing.T, s *server, m, p string, h map[string]string) int {
	t.Helper()
	c := make(chan int, 1)
	go func() { c <- do(s, m, p, h, "").Code }()
	select {
	case code := <-c:
		return code
	case <-time.After(20 * time.Second):
		t.Fatalf("%s %s -> %s hangs", m, p, h["Destination"])
		return 0
	}
}

// Source and destination that are, contain or alias each other: refused, and nothing on disk changes.
func TestCopyMoveOntoItself(t *testing.T) {
	cases := []struct{ m, src, dst string }{
		{"COPY", "/ws/a/b/", "/ws/a/"},      // child over its parent
		{"MOVE", "/ws/a/b/", "/ws/a/"},      //
		{"MOVE", "/ws/a/b/f", "/ws/a"},      //
		{"MOVE", "/ws/a/", "/ws/a"},         // itself, written another way
		{"COPY", "/ws/a", "/ws/a/"},         //
		{"MOVE", "/ws/a", "/ws/./a/"},       //
		{"COPY", "/ws/a/", "/ws/a/new/"},    // into itself
		{"COPY", "/ws/a/", "/ws/a/b/"},      //
		{"MOVE", "/ws/a/", "/ws/a/b/"},      //
		{"MOVE", "/ws/a/", "/ws/a/b/new"},   //
		{"COPY", "/ws/a/", "/ws/link"},      // link to the source
		{"MOVE", "/ws/a/", "/ws/link"},      //
		{"COPY", "/ws/link/", "/ws/a/"},     //
		{"MOVE", "/ws/link", "/ws/a"},       // the link over what it points to
		{"COPY", "/ws/link/b/", "/ws/a/"},   // child over its parent, through a link
		{"MOVE", "/ws/link/b/", "/ws/a/"},   //
		{"MOVE", "/ws/link/b", "/ws/a/b"},   // the same folder through a link
		{"COPY", "/ws/a/", "/ws/link/new/"}, // into itself through a link
		{"MOVE", "/ws/a/", "/ws/link/b/"},   //
		{"COPY", "/ws/a/b/f", "/ws/flink"},  // file and a link to it
		{"MOVE", "/ws/flink", "/ws/a/b/f"},  //
		{"COPY", "/ws/a/", "/ws2/a/"},       // the same folder in another share
		{"MOVE", "/ws/a/b/", "/ws2/a/"},     //
		{"MOVE", "/ws/d/out", "/ws/d/"},     // a link over the folder it is in
		{"COPY", "/ws/d/out", "/ws/d/"},     //
		{"COPY", "/ws/a/b/", "/ws/"},        // the share itself
		{"MOVE", "/ws/a/b/", "/ws/"},        //
	}
	for _, c := range cases {
		s, root := etagServer(t)
		store := t.TempDir() // as in the container: shares are links at the root
		os.RemoveAll(filepath.Join(root, "ws"))
		put(t, store, "a/b/f=1", "a/b/g=2", "a/c/h=3", "other=4")
		for l, to := range map[string]string{"ws": store, "ws2": store} {
			os.Symlink(to, filepath.Join(root, l))
		}
		os.Symlink("a", filepath.Join(store, "link"))
		os.Symlink("a/b/f", filepath.Join(store, "flink"))
		put(t, store, "d/x=5")
		os.Symlink("../other", filepath.Join(store, "d/out"))
		before := tree(t, store) + tree(t, root)
		code := quick(t, s, c.m, c.src, to(c.dst))
		if code != 403 {
			t.Errorf("%s %s -> %s: %d, want 403", c.m, c.src, c.dst, code)
		}
		if after := tree(t, store) + tree(t, root); after != before {
			t.Errorf("%s %s -> %s changed the disk:\n%s\n--- was\n%s", c.m, c.src, c.dst, after, before)
		}
	}
}

// otherFS is a folder on another filesystem than the test's root.
func otherFS(t *testing.T, root string) string {
	t.Helper()
	d, err := os.MkdirTemp("/dev/shm", "odp-test-")
	if err != nil {
		t.Skip("no second filesystem: ", err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	var a, b syscall.Stat_t
	syscall.Stat(root, &a)
	syscall.Stat(d, &b)
	if a.Dev == b.Dev {
		t.Skip("/dev/shm is not another filesystem")
	}
	return d
}

func TestMoveToAnotherFilesystem(t *testing.T) {
	s, root := etagServer(t)
	d := otherFS(t, root)
	os.Symlink(d, filepath.Join(root, "usb"))
	put(t, root, "ws/t/one=1", "ws/t/sub/two=2", "ws/t/.hidden=3")
	os.Symlink("one", filepath.Join(root, "ws/t/l"))
	os.Symlink("/nowhere", filepath.Join(root, "ws/t/broken"))
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chmod(filepath.Join(root, "ws/t/one"), 0o600)
	os.Chtimes(filepath.Join(root, "ws/t/one"), old, old)
	want := tree(t, filepath.Join(root, "ws/t"))
	put(t, d, "t/previous=9")
	if code := quick(t, s, "MOVE", "/ws/t/", to("/usb/t/")); code != 204 {
		t.Fatalf("MOVE over a folder on another filesystem: %d", code)
	}
	if got := tree(t, filepath.Join(d, "t")); got != want {
		t.Errorf("arrived:\n%s\nwant:\n%s", got, want)
	}
	if fi, _ := os.Stat(filepath.Join(d, "t/one")); fi == nil || !fi.ModTime().Equal(old) || fi.Mode().Perm() != 0o600 {
		t.Errorf("time / mode not kept: %v", fi)
	}
	if _, err := os.Lstat(filepath.Join(root, "ws/t")); err == nil {
		t.Error("the source is still there")
	}
	if code := quick(t, s, "MOVE", "/usb/t/one", to("/ws/new")); code != 201 {
		t.Errorf("MOVE of a file back: %d", code)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "ws/new")); string(b) != "1" {
		t.Errorf("content %q", b)
	}
	noTemps(t, root, d)
}

func noTemps(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if s := tree(t, d); strings.Contains(s, ".odp-") {
			t.Errorf("temporary files left:\n%s", s)
		}
	}
}

// Whatever goes wrong, the destination keeps what it had and the source stays.
func TestCopyMoveFailureKeepsBoth(t *testing.T) {
	for _, m := range []string{"COPY", "MOVE"} {
		s, root := etagServer(t)
		d := otherFS(t, root)
		os.Symlink(d, filepath.Join(root, "usb"))
		put(t, root, "ws/t/one=1", "ws/dst/keep=9")
		put(t, d, "dst/keep=9")
		syscall.Mkfifo(filepath.Join(root, "ws/t/zfifo"), 0o644) // cannot be copied
		before := tree(t, root) + tree(t, d)
		if code := quick(t, s, m, "/ws/t/", to("/usb/dst/")); code < 400 {
			t.Errorf("%s with a FIFO: %d", m, code)
		}
		if code := quick(t, s, m, "/ws/gone/", to("/ws/dst/")); code != 404 {
			t.Errorf("%s of nothing: %d", m, code)
		}
		if code := quick(t, s, m, "/ws/t/one", to("/ws/dst/", "Overwrite", "F")); code != 412 {
			t.Errorf("%s Overwrite F: %d", m, code)
		}
		if code := quick(t, s, m, "/ws/t/one", to("/ws/no/where")); code != 409 {
			t.Errorf("%s into a missing folder: %d", m, code)
		}
		if after := tree(t, root) + tree(t, d); after != before {
			t.Errorf("%s: the disk changed:\n%s\n--- was\n%s", m, after, before)
		}
	}
}

func TestCopyMoveStillWork(t *testing.T) {
	s, root := etagServer(t)
	ws := filepath.Join(root, "ws")
	os.RemoveAll(ws)
	put(t, ws, "src/a=1", "src/sub/b=2", "dst/old=9", "file=f", "file2=g", "._file=mac", "._file2=oldmac", "keep/._file=stale", "keep/file=z")
	os.Symlink("src", filepath.Join(ws, "l"))
	os.Symlink("/nowhere", filepath.Join(ws, "broken"))
	os.Link(filepath.Join(ws, "file"), filepath.Join(ws, "hard"))
	check := func(m, src, dst string, code int, h ...string) {
		t.Helper()
		if got := quick(t, s, m, src, to(dst, h...)); got != code {
			t.Errorf("%s %s -> %s: %d, want %d", m, src, dst, got, code)
		}
	}
	is := func(sub, want string) {
		t.Helper()
		if got := strings.ReplaceAll(tree(t, filepath.Join(ws, sub)), "\n", " "); got != want {
			t.Errorf("%s: %s, want %s", sub, got, want)
		}
	}
	check("COPY", "/ws/src/", "/ws/dst/", 204) // replaced, not merged
	is("dst", "./ a=1 sub/ sub/b=2")
	is("src", "./ a=1 sub/ sub/b=2")
	check("COPY", "/ws/src/", "/ws/new/", 201)
	check("COPY", "/ws/src/", "/ws/bare/", 201, "Depth", "0")
	is("bare", "./")
	check("COPY", "/ws/src/", "/ws/src/bare/", 201, "Depth", "0") // only the folder: no loop
	is("src/bare", "./")
	check("COPY", "/ws/l/sub/", "/ws/l/sub2/", 201) // neighbours, through a link
	is("src/sub2", "./ b=2")
	check("COPY", "/ws/file", "/ws/new/", 204) // a file over a folder
	is("new", ".=f")
	check("MOVE", "/ws/src/sub/", "/ws/new", 204) // a folder over a file
	is("new", "./ b=2")
	check("MOVE", "/ws/dst/", "/ws/new/", 204) // over a folder
	is("new", "./ a=1 sub/ sub/b=2")
	check("MOVE", "/ws/broken", "/ws/broken2", 201)
	check("MOVE", "/ws/l", "/ws/src/l", 201)   // a link into the folder it points to: only the link moves
	check("MOVE", "/ws/hard", "/ws/file", 204) // two names of one file
	if _, err := os.Lstat(filepath.Join(ws, "hard")); err == nil {
		t.Error("the old name is still there")
	}
	is("file", ".=f")
	check("MOVE", "/ws/file2", "/ws/file", 204)
	is("._file", ".=oldmac")
	check("COPY", "/ws/file", "/ws/keep/file", 204)
	is("keep", "./ file=g") // the replaced file's AppleDouble file went with it
	noTemps(t, root)
}

func TestCopyOfALoop(t *testing.T) {
	s, root := etagServer(t)
	put(t, root, "ws/t/a=1", "ws/dst/keep=9")
	os.Symlink("..", filepath.Join(root, "ws/t/up"))
	before := tree(t, root)
	if code := quick(t, s, "COPY", "/ws/t/", to("/ws/dst/")); code < 400 {
		t.Errorf("COPY: %d", code)
	}
	if after := tree(t, root); after != before {
		t.Errorf("changed:\n%s", after)
	}
	if code := quick(t, s, "MOVE", "/ws/t/", to("/ws/t2/")); code != 201 { // moved as it is
		t.Errorf("MOVE: %d", code)
	}
}

func TestCopyMoveProps(t *testing.T) {
	s, root := etagServer(t)
	put(t, root, "ws/t/a=1", "ws/dst/old=9")
	set := func(p, v string) {
		body := `<?xml version="1.0"?><D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><x xmlns="t:">` + v + `</x></D:prop></D:set></D:propertyupdate>`
		if c := do(s, "PROPPATCH", p, nil, body).Code; c != 207 {
			t.Fatalf("PROPPATCH %s: %d", p, c)
		}
	}
	has := func(p, v string) {
		t.Helper()
		got := ""
		for _, x := range s.props.get(p) {
			got = string(x.InnerXML)
		}
		if got != v {
			t.Errorf("property of %s: %q, want %q", p, got, v)
		}
	}
	set("/ws/t/", "folder")
	set("/ws/t/a", "file")
	set("/ws/dst/old", "old")
	quick(t, s, "COPY", "/ws/t/", to("/ws/dst/"))
	has("/ws/dst", "folder")
	has("/ws/dst/a", "file")
	has("/ws/dst/old", "")
	has("/ws/t/a", "file")
	quick(t, s, "MOVE", "/ws/t/", to("/ws/dst/"))
	has("/ws/dst/a", "file")
	has("/ws/t/a", "")
	quick(t, s, "COPY", "/ws/dst/a", to("/ws/dst")) // refused: nothing changes
	has("/ws/dst/a", "file")
}

// A real full disk: the destination keeps its content.
func TestCopyMoveDiskFull(t *testing.T) {
	s, root := etagServer(t)
	d := filepath.Join(root, "small")
	os.Mkdir(d, 0o755)
	if err := syscall.Mount("tmpfs", d, "tmpfs", 0, "size=256k"); err != nil {
		t.Skip("cannot mount: ", err)
	}
	defer syscall.Unmount(d, syscall.MNT_DETACH)
	put(t, root, "ws/big/f="+strings.Repeat("x", 1<<20), "small/dst/keep=9", "small/file=8")
	before := tree(t, d)
	for _, m := range []string{"COPY", "MOVE"} {
		for src, dst := range map[string]string{"/ws/big/": "/small/dst/", "/ws/big/f": "/small/file"} {
			if code := quick(t, s, m, src, to(dst)); code < 400 {
				t.Errorf("%s: %d", m, code)
			}
			if after := tree(t, d); after != before {
				t.Errorf("%s %s changed the destination:\n%s", m, src, after)
			}
		}
	}
	if fi, err := os.Stat(filepath.Join(root, "ws/big/f")); err != nil || fi.Size() != 1<<20 {
		t.Error("the source is gone", err)
	}
	// a mounted disk cannot be renamed: what was moved aside for it comes back
	put(t, root, "ws/there/keep=7")
	if code := quick(t, s, "MOVE", "/small/", to("/ws/there/")); code < 400 {
		t.Errorf("MOVE of a mount: %d", code)
	}
	if got := tree(t, filepath.Join(root, "ws/there")); !strings.Contains(got, "keep=7") {
		t.Errorf("not put back: %s", got)
	}
	noTemps(t, root)
	// a disk mounted in the way cannot be replaced, and is not emptied
	if code := quick(t, s, "COPY", "/ws/dir/", to("/small/")); code < 400 {
		t.Errorf("COPY over a mount: %d", code)
	}
	if after := tree(t, d); after != before {
		t.Errorf("the mounted disk changed:\n%s", after)
	}
}

// Moving to another disk takes time: what is written meanwhile must not be deleted with the source.
func TestRemoveCopiedKeepsChanges(t *testing.T) {
	d := t.TempDir()
	put(t, d, "t/a=1", "t/b=2")
	var done []copied
	if err := cloneTree(filepath.Join(d, "t"), filepath.Join(d, "copy"), &done); err != nil {
		t.Fatal(err)
	}
	put(t, d, "t/a=changed", "t/new=3")
	if err := removeCopied(done); err == nil {
		t.Error("no error")
	}
	got := tree(t, filepath.Join(d, "t"))
	if !strings.Contains(got, "a=changed") || !strings.Contains(got, "new=3") {
		t.Errorf("lost: %s", got)
	}
}

// Disks without RENAME_EXCHANGE: replaced all the same, and put back when the new content cannot take the place.
func TestSwapAside(t *testing.T) {
	d := t.TempDir()
	put(t, d, "x/new=1", "n/old=2")
	x, n, old := filepath.Join(d, "x"), filepath.Join(d, "n"), filepath.Join(d, "tmp")
	if err := swapAside(x, n, old); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, d); got != "./\nn/\nn/new=1" {
		t.Errorf("replaced: %q", got)
	}
	if err := syscall.Mkdir(x, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mount("tmpfs", x, "tmpfs", 0, "size=64k"); err != nil { // a mount cannot be renamed
		t.Skip("cannot mount: ", err)
	}
	defer syscall.Unmount(x, syscall.MNT_DETACH)
	if err := swapAside(x, n, old); err == nil {
		t.Error("no error")
	}
	if got := tree(t, n); got != "./\nnew=1" {
		t.Errorf("not put back: %q", got)
	}
}
