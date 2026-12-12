package main

// ETags. A file's ETag is "<modification time in ns, hex><size, hex>" (x/net/webdav's getetag, also sent on GET /
// HEAD since 2026-12-12: nginx had etag off). The If header of a write (RFC 4918 10.4) may name ETags and use
// "Not"; x/net/webdav's lock system ignores both ("TODO: support Condition.Not and Condition.ETag"): a write with a
// wrong ETag went through, and "Not <token>" counted as the token. reqLocks checks them before the lock system does.

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/webdav"
)

// fileETag: the ETag of a file as GET, PROPFIND (getetag) and PUT give it.
func fileETag(fi os.FileInfo) string {
	b := make([]byte, 0, 32)
	b = append(b, '"')
	b = strconv.AppendInt(b, fi.ModTime().UnixNano(), 16)
	b = strconv.AppendInt(b, fi.Size(), 16)
	return string(append(b, '"'))
}

// reqLocks: the lock system as one request sees it (made per request, around the server's memLS). The ETag and
// "Not" conditions of one If list are checked here, against the list's resource. x/net/webdav gives Confirm the
// list's resource tag in place of the request's own path when the list has one ("<url> (...)"), so the paths the
// request writes (src, dst) are confirmed here too: each must be covered by a token of the list or not be locked
// at all (else a lock token for some other resource would let a write through a lock someone else holds).
type reqLocks struct {
	webdav.LockSystem
	s        *server
	self     string // the request's path
	src, dst string // the paths the request writes: the request's path ("" for COPY), the Destination
	// the request removes / replaces everything below src / dst (DELETE, MOVE; COPY / MOVE destination)
	deepSrc, deepDst bool
	submitted        []string // the lock tokens anywhere in the If header
}

// deep: the request removes or replaces what is below path n.
func (l *reqLocks) deep(n string) bool {
	n = slashClean(n)
	return (l.deepSrc && l.src != "" && n == slashClean(l.src)) || (l.deepDst && l.dst != "" && n == slashClean(l.dst))
}

// Create: x/net/webdav's temporary lock for a write without an If header (zero-depth, no timeout) covers the
// whole tree when the request removes it, so a lock inside held by anyone makes it fail (423).
func (l *reqLocks) Create(now time.Time, d webdav.LockDetails) (string, error) {
	if l.deep(d.Root) {
		d.ZeroDepth = false
	}
	return l.LockSystem.Create(now, d)
}

// currentETag: the ETag of the resource at a WebDAV path now ("" if there is none).
func (l *reqLocks) currentETag(name string) string {
	full := filepath.Join(l.s.c.Root, filepath.FromSlash(path.Clean("/"+name)))
	if !l.s.inShare(full) {
		return ""
	}
	fi, err := os.Stat(full)
	if err != nil {
		return ""
	}
	return fileETag(fi)
}

// holds: one of the tokens is a lock the lock system has on name.
func (l *reqLocks) holds(now time.Time, name string, tokens ...webdav.Condition) bool {
	release, err := l.LockSystem.Confirm(now, name, "", tokens...)
	if err != nil {
		return false
	}
	release()
	return true
}

// Confirm: one If list. name0 is the list's resource (its tag, else the request's path; "" for an untagged COPY),
// name1 the Destination.
func (l *reqLocks) Confirm(now time.Time, name0, name1 string, conditions ...webdav.Condition) (func(), error) {
	// The resource of the list: its ETags are about the request's path (RFC 4918 10.4.1); its lock tokens about
	// the Destination for an untagged COPY (x/net/webdav: the source of a COPY is not written)
	res, etagRes := name0, name0
	if name0 == "" {
		res, etagRes = l.dst, l.self
	}
	var tokens []webdav.Condition
	etag := ""
	etagRead := false
	for _, c := range conditions {
		if c.ETag != "" {
			if !etagRead {
				etag, etagRead = l.currentETag(etagRes), true
			}
			if (etag == c.ETag) == c.Not { // c.ETag is never "": a missing file matches no ETag
				return nil, webdav.ErrConfirmationFailed
			}
			continue
		}
		if c.Not {
			// "Not <token>": true unless the token is a lock on this resource (e.g. "Not <DAV:no-lock>" always is)
			if l.holds(now, res, c) {
				return nil, webdav.ErrConfirmationFailed
			}
			continue
		}
		tokens = append(tokens, c)
	}
	// The list's tokens are about its resource (as x/net: one of them must be a lock on it)
	if len(tokens) > 0 && !l.holds(now, res, tokens...) {
		return nil, webdav.ErrConfirmationFailed
	}
	// The written paths: held through a token of the list, else locked by nobody (a zero-depth lock of our own,
	// like x/net's temporary locks for a write without an If header), for the length of the request
	var releases []func()
	release := func() {
		for _, f := range releases {
			f()
		}
	}
	written := []string{l.src, l.dst} // never the same path: x/net refuses a COPY / MOVE onto itself
	// A tree the request removes: every lock in it must be one the If header names (in any list: RFC 4918 9.6.1
	// names each locked file in its own tagged list), checked before our own temporary locks exist
	for _, n := range written {
		if n == "" || !l.deep(n) {
			continue
		}
		for _, t := range l.s.locks.under(now, n) {
			if !slices.Contains(l.submitted, t) {
				return nil, webdav.ErrConfirmationFailed
			}
		}
	}
	for _, n := range written {
		if n == "" {
			continue
		}
		if len(tokens) > 0 {
			if f, err := l.LockSystem.Confirm(now, n, "", tokens...); err == nil {
				releases = append(releases, f)
				continue
			}
		}
		t, err := l.LockSystem.Create(now, webdav.LockDetails{Root: n, Duration: -1, ZeroDepth: true})
		if err != nil {
			release()
			return nil, webdav.ErrConfirmationFailed
		}
		releases = append(releases, func() { l.LockSystem.Unlock(now, t) })
	}
	return release, nil
}

// ifParts: the resource tags of an If header ("<url>" outside the parentheses, as clean paths) and its lock tokens
// ("<...>" inside them, "Not" ones too: a token is the proof that a lock is the client's). ok is false when a tag
// cannot be read or a "<" is not closed.
func ifParts(h string) (tags, tokens []string, ok bool) {
	depth := 0
	for i := 0; i < len(h); i++ {
		switch h[i] {
		case '(':
			depth++
		case ')':
			depth--
		case '<':
			j := strings.IndexByte(h[i:], '>')
			if j < 0 {
				return nil, nil, false
			}
			v := h[i+1 : i+j]
			if depth == 0 {
				u, err := url.Parse(v)
				if err != nil {
					return nil, nil, false
				}
				tp, ok := cleanPath(u.Path)
				if !ok {
					return nil, nil, false
				}
				tags = append(tags, tp)
			} else {
				tokens = append(tokens, v)
			}
			i += j
		}
	}
	return tags, tokens, true
}

// ifTagsOK: every tag is one of the request's paths or a folder above one (a lock on a folder covers what is in
// it), or is inside a tree the request removes (RFC 4918 9.6.1: the client names the locked files in it). Other
// paths are refused: their ETag / lock checks would tell what is there.
func ifTagsOK(tags, paths, deep []string) bool {
	for _, tp := range tags {
		if !tagCovers(tp, paths) && !tagInside(tp, deep) {
			return false
		}
	}
	return true
}

// tagInside: path p is one of the folders in dirs or below one.
func tagInside(p string, dirs []string) bool {
	for _, d := range dirs {
		if d != "" && inTree(p, d) {
			return true
		}
	}
	return false
}

// tagCovers: tag path p is one of paths or a folder above one ("/ws/dir" and "/ws/dir/" are the same).
func tagCovers(p string, paths []string) bool {
	p = strings.TrimSuffix(p, "/")
	for _, q := range paths {
		if q == p || strings.HasPrefix(q, p+"/") {
			return true
		}
	}
	return false
}

func slashClean(n string) string { return path.Clean("/" + n) }

// inTree: path p is folder d or inside it ("/a/b" is in "/a", "/a/" and "/", not in "/ab"). Clean paths: from
// cleanPath, the request, memLS.
func inTree(p, d string) bool {
	return strings.HasPrefix(p+"/", strings.TrimSuffix(d, "/")+"/")
}

// trackLS: the server's lock system (memLS), keeping a list of its locks: memLS cannot say which locks are below a
// path, which a DELETE / MOVE of a folder must know (RFC 4918 9.6.1: a locked member makes it fail).
type trackLS struct {
	webdav.LockSystem
	mu sync.Mutex
	m  map[string]trackedLock // token -> lock
}

type trackedLock struct {
	root string
	exp  time.Time // zero: no timeout
}

func newTrackLS() *trackLS {
	return &trackLS{LockSystem: webdav.NewMemLS(), m: map[string]trackedLock{}}
}

func lockExpiry(now time.Time, d time.Duration) time.Time {
	if d < 0 {
		return time.Time{}
	}
	return now.Add(d) // as memLS
}

func (t *trackLS) Create(now time.Time, d webdav.LockDetails) (string, error) {
	tok, err := t.LockSystem.Create(now, d)
	if err == nil {
		t.mu.Lock()
		t.m[tok] = trackedLock{d.Root, lockExpiry(now, d.Duration)}
		t.mu.Unlock()
	}
	return tok, err
}

func (t *trackLS) Refresh(now time.Time, token string, d time.Duration) (webdav.LockDetails, error) {
	ld, err := t.LockSystem.Refresh(now, token, d)
	t.mu.Lock()
	if err == nil {
		t.m[token] = trackedLock{ld.Root, lockExpiry(now, d)}
	} else if err == webdav.ErrNoSuchLock {
		delete(t.m, token)
	}
	t.mu.Unlock()
	return ld, err
}

func (t *trackLS) Unlock(now time.Time, token string) error {
	err := t.LockSystem.Unlock(now, token)
	if err == nil || err == webdav.ErrNoSuchLock {
		t.mu.Lock()
		delete(t.m, token)
		t.mu.Unlock()
	}
	return err
}

// under: the tokens of the locks at path n or below it, now.
func (t *trackLS) under(now time.Time, n string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for tok, l := range t.m {
		if !l.exp.IsZero() && !now.Before(l.exp) {
			delete(t.m, tok) // expired (memLS drops it too)
			continue
		}
		if inTree(l.root, n) {
			out = append(out, tok)
		}
	}
	return out
}
