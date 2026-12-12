package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func etagServer(t *testing.T) (*server, string) {
	t.Helper()
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "ws", "dir"), 0o755)
	os.WriteFile(filepath.Join(root, "ws", "f.txt"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(root, "ws", "g.txt"), []byte("other"), 0o644)
	mt := time.Date(2025, 1, 2, 3, 4, 5, 6, time.UTC)
	os.Chtimes(filepath.Join(root, "ws", "f.txt"), mt, mt)
	s, err := newServer(config{Root: root, UIDir: root, Props: filepath.Join(t.TempDir(), "props.db")})
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

func do(s *server, method, p string, hdr map[string]string, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/", strings.NewReader(body))
	r.URL.Path = p
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.serveDAV(w, r, p)
	return w
}

func lockFile(t *testing.T, s *server, p string) string {
	t.Helper()
	return lockDepth(t, s, p, "0")
}

func lockDepth(t *testing.T, s *server, p, depth string) string {
	t.Helper()
	body := `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockinfo>`
	w := do(s, "LOCK", p, map[string]string{"Depth": depth}, body)
	tok := strings.Trim(w.Header().Get("Lock-Token"), "<>")
	if w.Code != 200 || tok == "" {
		t.Fatalf("LOCK %s: %d %q", p, w.Code, w.Body)
	}
	return tok
}

func TestETagOnGet(t *testing.T) {
	s, root := etagServer(t)
	fi, _ := os.Stat(filepath.Join(root, "ws", "f.txt"))
	want := `"1816c11eeef332065"` // 2025-01-02 03:04:05.000000006 UTC in ns (hex) + size 5
	if got := fileETag(fi); got != want {
		t.Fatalf("fileETag %s, want %s", got, want)
	}
	for _, m := range []string{"GET", "HEAD"} {
		w := do(s, m, "/ws/f.txt", nil, "")
		if w.Code != 200 || w.Header().Get("ETag") != want {
			t.Fatalf("%s: %d ETag %q", m, w.Code, w.Header().Get("ETag"))
		}
	}
	// the same value as PROPFIND getetag (fast path and x/net) and PUT
	for _, fast := range []bool{true, false} {
		s.c.FastPropfind = fast
		w := do(s, "PROPFIND", "/ws/", map[string]string{"Depth": "1"}, "")
		if !strings.Contains(w.Body.String(), "<D:getetag>"+want+"</D:getetag>") {
			t.Fatalf("PROPFIND (fast %v) getetag differs from GET's ETag:\n%s", fast, w.Body)
		}
	}
	s.c.FastPropfind = false
	w := do(s, "PUT", "/ws/new.txt", nil, "abc")
	fi, _ = os.Stat(filepath.Join(root, "ws", "new.txt"))
	if w.Header().Get("ETag") != fileETag(fi) {
		t.Fatalf("PUT ETag %q, file %q", w.Header().Get("ETag"), fileETag(fi))
	}
	// conditional GET
	if w := do(s, "GET", "/ws/f.txt", map[string]string{"If-None-Match": want}, ""); w.Code != 304 {
		t.Fatalf("If-None-Match same ETag: %d, want 304", w.Code)
	}
	if w := do(s, "GET", "/ws/f.txt", map[string]string{"If-None-Match": `"x"`}, ""); w.Code != 200 {
		t.Fatalf("If-None-Match other ETag: %d, want 200", w.Code)
	}
	if w := do(s, "GET", "/ws/f.txt", map[string]string{"If-Match": `"x"`}, ""); w.Code != 412 {
		t.Fatalf("If-Match other ETag: %d, want 412", w.Code)
	}
	// folders: listing, no ETag (their getetag is not given either)
	if w := do(s, "GET", "/ws/dir/", nil, ""); w.Header().Get("ETag") != "" {
		t.Fatalf("folder page has an ETag %q", w.Header().Get("ETag"))
	}
	// a change gives another ETag
	os.WriteFile(filepath.Join(root, "ws", "f.txt"), []byte("hellO"), 0o644)
	if w := do(s, "GET", "/ws/f.txt", nil, ""); w.Header().Get("ETag") == want {
		t.Fatal("ETag kept after the file changed")
	}
}

func TestIfHeaderETagAndNot(t *testing.T) {
	s, root := etagServer(t)
	f := filepath.Join(root, "ws", "f.txt")
	etagOf := func() string {
		fi, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		return fileETag(fi)
	}
	put := func(ifh string) int {
		return do(s, "PUT", "/ws/f.txt", map[string]string{"If": ifh}, "new content "+ifh).Code
	}
	ok := func(c int) bool { return c == 201 || c == 204 }

	// Not locked
	if c := put("([" + etagOf() + "])"); !ok(c) {
		t.Fatalf("right ETag, not locked: %d", c)
	}
	if c := put(`(["0123"])`); c != 412 {
		t.Fatalf("wrong ETag, not locked: %d, want 412", c)
	}
	if c := put("(Not [" + etagOf() + "])"); c != 412 {
		t.Fatalf("Not right ETag: %d, want 412", c)
	}
	if c := put(`(Not ["0123"])`); !ok(c) {
		t.Fatalf("Not wrong ETag: %d", c)
	}
	if c := put(`(["0123"]) ([` + etagOf() + `])`); !ok(c) {
		t.Fatalf("second list right: %d (lists are an OR)", c)
	}
	if c := put(`([` + etagOf() + `] ["0123"])`); c != 412 {
		t.Fatalf("one of two ETags wrong in one list: %d, want 412 (a list is an AND)", c)
	}
	if c := do(s, "PUT", "/ws/missing.txt", map[string]string{"If": `(["0123"])`}, "x").Code; c != 412 {
		t.Fatalf("ETag of a missing file: %d, want 412", c)
	}

	// Locked
	tok := lockFile(t, s, "/ws/f.txt")
	if c := put("(<" + tok + "> [" + etagOf() + "])"); !ok(c) {
		t.Fatalf("token + right ETag: %d", c)
	}
	if c := put("(<" + tok + `> ["0123"])`); c != 412 {
		t.Fatalf("token + wrong ETag: %d, want 412", c)
	}
	if c := put("([" + etagOf() + "])"); ok(c) {
		t.Fatalf("right ETag without the lock token of a locked file: %d, must fail", c)
	}
	if c := put("(Not <" + tok + ">)"); ok(c) {
		t.Fatalf("Not <the lock's token>: %d, must fail", c)
	}
	if c := put("(Not <DAV:no-lock> [" + etagOf() + "])"); ok(c) {
		t.Fatalf("Not <DAV:no-lock> without the token of a locked file: %d, must fail", c)
	}
	if c := put("(<" + tok + "> [" + etagOf() + "]) (Not <DAV:no-lock> [" + etagOf() + "])"); !ok(c) {
		t.Fatalf("litmus complex_cond_put: %d", c)
	}
	if c := put("(<" + tok + `> ["0123"]) (Not <DAV:no-lock> ["0123"])`); c != 412 {
		t.Fatalf("litmus fail_complex_cond_put: %d, want 412", c)
	}
	if c := put("(<" + tok + "> Not <" + tok + ">)"); ok(c) {
		t.Fatalf("(<token> Not <token>) holds nothing: %d, must fail", c)
	}
	if c := put("(<" + tok + ">)"); !ok(c) {
		t.Fatalf("token alone: %d", c)
	}
	// the lock is still there after all these (temporary locks released, nothing held)
	if c := put(""); ok(c) {
		t.Fatalf("write without the token after the If requests: %d, the lock must still stop it", c)
	}
	// other files are not affected by the lock and accept an ETag-only If
	g := filepath.Join(root, "ws", "g.txt")
	gi, _ := os.Stat(g)
	if c := do(s, "PUT", "/ws/g.txt", map[string]string{"If": "([" + fileETag(gi) + "])"}, "x").Code; !ok(c) {
		t.Fatalf("ETag If on an unlocked file next to a locked one: %d", c)
	}
	// an ETag-only write does not leave a lock behind
	gi, _ = os.Stat(g)
	if c := do(s, "PUT", "/ws/g.txt", map[string]string{"If": "([" + fileETag(gi) + "])"}, "y").Code; !ok(c) {
		t.Fatalf("second ETag If write: %d (a temporary lock was left behind?)", c)
	}
	if c := do(s, "PUT", "/ws/g.txt", nil, "z").Code; !ok(c) {
		t.Fatalf("plain write after ETag If writes: %d (a temporary lock was left behind?)", c)
	}
	if !regexp.MustCompile(`^"[0-9a-f]+"$`).MatchString(etagOf()) {
		t.Fatalf("ETag form %s", etagOf())
	}
}

// The If header may only name the request's own resources: an ETag check on another path would tell whether a file
// is there and what it is (outside the share through a link, or in a share this user cannot open).
func TestIfHeaderOtherResources(t *testing.T) {
	s, root := etagServer(t)
	outside := filepath.Join(filepath.Dir(root), filepath.Base(root)+"-outside")
	os.MkdirAll(outside, 0o755)
	t.Cleanup(func() { os.RemoveAll(outside) })
	os.WriteFile(filepath.Join(outside, "secret"), []byte("s"), 0o644)
	os.Symlink(outside, filepath.Join(root, "ws", "escape"))
	os.MkdirAll(filepath.Join(root, "private"), 0o755)
	os.WriteFile(filepath.Join(root, "private", "p.txt"), []byte("p"), 0o644)
	sfi, _ := os.Stat(filepath.Join(outside, "secret"))
	pfi, _ := os.Stat(filepath.Join(root, "private", "p.txt"))
	ffi, _ := os.Stat(filepath.Join(root, "ws", "f.txt"))
	for _, tag := range []string{
		"<http://example.com/ws/escape/secret> ([" + fileETag(sfi) + "])",
		"<http://example.com/ws/escape/secret> (Not [" + fileETag(sfi) + "])",
		"</ws/escape/secret> ([" + fileETag(sfi) + "])",
		"<http://example.com/private/p.txt> ([" + fileETag(pfi) + "])",
		"<http://example.com/private/p.txt> (Not [\"0\"])",
		"<http://example.com/ws/f.txt> ([" + fileETag(ffi) + "]) <http://example.com/private/p.txt> ([" + fileETag(pfi) + "])",
		"<http://example.com/ws/%2e%2e/private/p.txt> ([" + fileETag(pfi) + "])",
		"<http://example.com/../private/p.txt> ([" + fileETag(pfi) + "])",
		"<:bad url> ([" + fileETag(ffi) + "])",
		"<http://example.com/ws/f.txt ([" + fileETag(ffi) + "])",
		// one bad tag refuses the whole header, even when a later list (tagged with the request's own URL) holds
		"<:bad url> ([\"0\"]) <http://example.com/ws/f.txt> ([" + fileETag(ffi) + "])",
		"<http://example.com/ws/f.txt.bak> ([\"0\"]) <http://example.com/ws/f.txt> ([" + fileETag(ffi) + "])",
		"<http://example.com/w> ([\"0\"]) <http://example.com/ws/f.txt> ([" + fileETag(ffi) + "])",
		"<http://example.com/ws/dir> ([\"0\"]) <http://example.com/ws/f.txt> ([" + fileETag(ffi) + "])",
	} {
		if c := do(s, "PUT", "/ws/f.txt", map[string]string{"If": tag}, "x").Code; c != 412 {
			t.Fatalf("If %s: %d, want 412", tag, c)
		}
	}
	// a folder request cannot name what is inside it either (but a DELETE can: deeplock_test.go)
	for _, m := range []string{"PROPPATCH", "MKCOL"} {
		hdr := map[string]string{"If": "<http://example.com/ws/escape/secret> ([" + fileETag(sfi) + "])"}
		if c := do(s, m, "/ws/dir/", hdr, "").Code; c != 412 {
			t.Fatalf("%s /ws/dir/ naming a path below it: %d, want 412", m, c)
		}
		hdr = map[string]string{"If": "<http://example.com/ws/dir/x> (Not [\"0\"])"}
		if c := do(s, m, "/ws/dir/", hdr, "").Code; c != 412 {
			t.Fatalf("%s /ws/dir/ naming a path below it: %d, want 412", m, c)
		}
	}
	// a request on the root: a tag climbing above it ("/../x") is not the root
	for _, tag := range []string{"<http://example.com/../private/p.txt> ([" + fileETag(pfi) + "])",
		"<http://example.com/%2e%2e/private/p.txt> ([" + fileETag(pfi) + "])"} {
		if c := do(s, "PROPPATCH", "/", map[string]string{"If": tag}, "").Code; c != 412 {
			t.Fatalf("PROPPATCH / with If %s: %d, want 412", tag, c)
		}
	}
	// the folders above the request's resource may be named (a lock on a folder covers what is in it)
	for _, tag := range []string{"<http://example.com/> ([\"0\"]) <http://example.com/ws/f.txt> ([%s])",
		"<http://example.com/ws> ([\"0\"]) <http://example.com/ws/f.txt> ([%s])",
		"<http://example.com/ws/> (Not [\"0\"]) <http://example.com/ws/f.txt> (Not [%s])"} {
		ffi, _ = os.Stat(filepath.Join(root, "ws", "f.txt"))
		tag = fmt.Sprintf(tag, fileETag(ffi))
		if c := do(s, "PUT", "/ws/f.txt", map[string]string{"If": tag}, "x").Code; c != 201 && c != 204 {
			t.Fatalf("If %s: %d, want a write", tag, c)
		}
	}
	// the request's own resource, tagged, works (with or without host, final slash for folders)
	ffi, _ = os.Stat(filepath.Join(root, "ws", "f.txt"))
	if c := do(s, "PUT", "/ws/f.txt", map[string]string{"If": "<http://example.com/ws/f.txt> ([" + fileETag(ffi) + "])"}, "y").Code; c != 201 && c != 204 {
		t.Fatalf("tagged with its own URL: %d", c)
	}
	ffi, _ = os.Stat(filepath.Join(root, "ws", "f.txt"))
	// a tag without scheme and host does not count (x/net/webdav: the list is skipped), as before
	if c := do(s, "PUT", "/ws/f.txt", map[string]string{"If": "</ws/f.txt> ([" + fileETag(ffi) + "])"}, "z").Code; c != 412 {
		t.Fatalf("tagged with its own path only: %d, want 412", c)
	}
	// COPY / MOVE: the destination may be named too
	tok := lockFile(t, s, "/ws/g.txt")
	ffi, _ = os.Stat(filepath.Join(root, "ws", "f.txt"))
	hdr := map[string]string{"Destination": "http://example.com/ws/g.txt",
		"If": "<http://example.com/ws/f.txt> ([" + fileETag(ffi) + "]) <http://example.com/ws/g.txt> (<" + tok + ">)"}
	if c := do(s, "COPY", "/ws/f.txt", hdr, "").Code; c != 201 && c != 204 {
		t.Fatalf("COPY onto a locked file with its token: %d", c)
	}
	if c := do(s, "COPY", "/ws/f.txt", map[string]string{"Destination": "http://example.com/ws/g.txt"}, "").Code; c != 423 {
		t.Fatalf("COPY onto a locked file without the token: %d, want 423", c)
	}
	// COPY without a destination lock: the source's tag and token do not matter to the destination
	if c := do(s, "COPY", "/ws/g.txt", map[string]string{"Destination": "http://example.com/ws/c.txt",
		"If": "<http://example.com/ws/g.txt> (<" + tok + ">)"}, "").Code; c != 201 && c != 204 {
		t.Fatalf("COPY to a free path with the source's token: %d", c)
	}
	// lock tokens inside a list are not resource tags
	if tags, toks, ok := ifParts("(<opaquelocktoken:x> [\"e\"]) (Not <DAV:no-lock>)"); !ok || len(tags) != 0 ||
		!slices.Equal(toks, []string{"opaquelocktoken:x", "DAV:no-lock"}) {
		t.Fatal("lock tokens taken for resource tags", tags, toks)
	}
}

// A list tagged with a folder above the request's resource (litmus lock_collection): the folder's lock token covers
// the write only when that lock covers the resource; a lock someone else has on the resource still holds.
func TestIfHeaderFolderTag(t *testing.T) {
	s, root := etagServer(t)
	os.MkdirAll(filepath.Join(root, "ws", "deep"), 0o755)
	os.MkdirAll(filepath.Join(root, "ws", "flat"), 0o755)
	ok := func(c int) bool { return c == 201 || c == 204 }
	// Depth infinity lock on a folder: writes inside it with the folder's tag + token
	tokDeep := lockDepth(t, s, "/ws/deep/", "infinity")
	in := map[string]string{"If": "<http://example.com/ws/deep/> (<" + tokDeep + ">)"}
	if c := do(s, "PUT", "/ws/deep/a.txt", in, "a").Code; !ok(c) {
		t.Fatalf("PUT in a locked folder with the folder's tag + token: %d", c)
	}
	if c := do(s, "PUT", "/ws/deep/a.txt", nil, "b").Code; c != 423 {
		t.Fatalf("PUT in a locked folder without the token: %d, want 423", c)
	}
	if c := do(s, "PUT", "/ws/deep/a.txt", map[string]string{"If": "<http://example.com/ws/deep/> (<" + tokDeep + "x>)"}, "b").Code; c != 412 {
		t.Fatalf("PUT in a locked folder with a wrong token: %d, want 412", c)
	}
	// MOVE out of the locked folder (its tag + token) onto a file someone else locked: still refused
	tokF := lockFile(t, s, "/ws/f.txt")
	mv := map[string]string{"Destination": "http://example.com/ws/f.txt", "If": in["If"]}
	if c := do(s, "MOVE", "/ws/deep/a.txt", mv, "").Code; c != 412 && c != 423 {
		t.Fatalf("MOVE onto a file locked by another: %d", c)
	}
	mv["If"] = in["If"] + " <http://example.com/ws/f.txt> (<" + tokF + ">)"
	if c := do(s, "MOVE", "/ws/deep/a.txt", mv, "").Code; c != 412 && c != 423 {
		t.Fatalf("MOVE with each token in its own list (none covers both): %d", c)
	}
	// Depth 0 lock on a folder: its token does not cover a file inside, locked by someone else
	tokFlat := lockDepth(t, s, "/ws/flat/", "0")
	if c := do(s, "PUT", "/ws/flat/x.txt", nil, "x").Code; !ok(c) {
		t.Fatalf("PUT in a depth 0 locked folder: %d", c)
	}
	lockFile(t, s, "/ws/flat/x.txt")
	for _, h := range []string{
		"<http://example.com/ws/flat/> (<" + tokFlat + ">)",
		"<http://example.com/ws/flat> (<" + tokFlat + ">)",
		"<http://example.com/ws/flat/> (Not <DAV:no-lock>)",
		"<http://example.com/ws/flat/> (Not [\"0\"])",
		"<http://example.com/> (Not [\"0\"])",
		"(<" + tokFlat + ">)",
	} {
		for _, m := range []string{"PUT", "DELETE", "PROPPATCH"} {
			if c := do(s, m, "/ws/flat/x.txt", map[string]string{"If": h}, "y").Code; c != 412 && c != 423 {
				t.Fatalf("%s a file locked by another, If %s: %d", m, h, c)
			}
		}
	}
	// nothing was left locked by the checks
	if c := do(s, "PUT", "/ws/flat/y.txt", nil, "y").Code; !ok(c) {
		t.Fatalf("plain PUT after the checks: %d", c)
	}
	if c := do(s, "PUT", "/ws/deep/b.txt", in, "b").Code; !ok(c) {
		t.Fatalf("PUT with the folder's token after the checks: %d", c)
	}
}

// Which resource a list's conditions are about, and what a write must hold, per method.
func TestIfHeaderResources(t *testing.T) {
	s, root := etagServer(t)
	ok := func(c int) bool { return c == 201 || c == 204 }
	st := func(p string) string {
		fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		return fileETag(fi)
	}
	put := func(p, h string) int { return do(s, "PUT", p, map[string]string{"If": h}, "data-"+p).Code }
	// a lock token must be a lock on the list's resource, even when the written file is not locked
	tokG := lockFile(t, s, "/ws/g.txt")
	for _, h := range []string{"(<opaquelocktoken:nope>)", "(<DAV:no-lock>)", "(<" + tokG + ">)",
		"<http://example.com/ws/> (<" + tokG + ">)", "<http://example.com/ws/f.txt> (<" + tokG + ">)"} {
		if c := put("/ws/f.txt", h); c != 412 {
			t.Fatalf("PUT an unlocked file with If %s: %d, want 412", h, c)
		}
	}
	// a folder's ETag, in a list tagged with the folder
	if c := put("/ws/dir/n.txt", "<http://example.com/ws/dir/> (["+st("ws/dir")+"])"); !ok(c) {
		t.Fatalf("PUT with the folder's ETag: %d", c)
	}
	if c := put("/ws/dir/n.txt", "<http://example.com/ws/dir/> (Not ["+st("ws/dir")+"])"); c != 412 {
		t.Fatalf("PUT with Not the folder's ETag: %d, want 412", c)
	}
	// COPY reads its source: a lock on it does not matter; its ETags are about the source, tokens about the
	// destination (as x/net/webdav)
	if c := do(s, "COPY", "/ws/g.txt", map[string]string{"Destination": "http://example.com/ws/c1.txt"}, "").Code; !ok(c) {
		t.Fatalf("COPY from a locked file: %d", c)
	}
	// (no If header: x/net/webdav's own check; with one: ours)
	if c := do(s, "COPY", "/ws/g.txt", map[string]string{"Destination": "http://example.com/ws/c0.txt",
		"If": "([" + st("ws/g.txt") + "])"}, "").Code; !ok(c) {
		t.Fatalf("COPY from a locked file, its ETag in If: %d", c)
	}
	cp := func(dst, h string) int {
		return do(s, "COPY", "/ws/f.txt", map[string]string{"Destination": "http://example.com" + dst, "If": h}, "").Code
	}
	if c := cp("/ws/c2.txt", "(["+st("ws/f.txt")+"])"); !ok(c) {
		t.Fatalf("COPY with the source's ETag: %d", c)
	}
	if c := cp("/ws/c2.txt", "(["+st("ws/c1.txt")+"])"); c != 412 {
		t.Fatalf("COPY with the destination's ETag, untagged: %d, want 412", c)
	}
	if c := cp("/ws/c1.txt", "<http://example.com/ws/c1.txt> (["+st("ws/c1.txt")+"])"); !ok(c) {
		t.Fatalf("COPY with the destination's ETag, tagged: %d", c)
	}
	if c := cp("/ws/g.txt", "(<"+tokG+">)"); !ok(c) {
		t.Fatalf("COPY onto a locked file with its token, untagged: %d", c)
	}
	if c := cp("/ws/g.txt", "(["+st("ws/f.txt")+"])"); c != 423 && c != 412 {
		t.Fatalf("COPY onto a locked file with the source's ETag only: %d", c)
	}
	// a write on a folder is not stopped by a lock inside it (the temporary checks are zero-depth, as x/net's)
	os.WriteFile(filepath.Join(root, "ws", "dir", "in.txt"), []byte("i"), 0o644)
	lockFile(t, s, "/ws/dir/in.txt")
	pp := `<?xml version="1.0"?><D:propertyupdate xmlns:D="DAV:" xmlns:Z="urn:x"><D:set><D:prop><Z:a>1</Z:a></D:prop></D:set></D:propertyupdate>`
	for _, h := range []string{"", "([" + st("ws/dir") + "])"} {
		hdr := map[string]string{}
		if h != "" {
			hdr["If"] = h
		}
		if c := do(s, "PROPPATCH", "/ws/dir/", hdr, pp).Code; c != 207 {
			t.Fatalf("PROPPATCH a folder with a locked file in it, If %q: %d %s", h, c, do(s, "PROPPATCH", "/ws/dir/", hdr, pp).Body)
		}
	}
}
