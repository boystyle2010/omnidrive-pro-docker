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
	"strconv"
	"strings"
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
	for _, n := range []string{l.src, l.dst} { // never the same path: x/net refuses a COPY / MOVE onto itself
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

// ifTagsOK: every resource tag of an If header ("<url>" outside the parentheses; inside them "<...>" is a lock token)
// is one of the given WebDAV paths or a folder above one (a lock on a folder covers what is in it). An unreadable
// tag is refused too.
func ifTagsOK(h string, paths ...string) bool {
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
				return false
			}
			if depth == 0 {
				u, err := url.Parse(h[i+1 : i+j])
				if err != nil {
					return false
				}
				tp, ok := cleanPath(u.Path)
				if !ok || !tagCovers(tp, paths) {
					return false
				}
			}
			i += j
		}
	}
	return true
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
