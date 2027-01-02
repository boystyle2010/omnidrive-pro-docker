package main

// If-Match, If-None-Match and If-Unmodified-Since of a write (RFC 9110 13). x/net/webdav ignores them ("TODO: support the
// If-Match, If-None-Match headers"), so a client that asked to write only what it had read wrote over someone else's
// changes, and was told it went well.
//
// They are checked once the request has its locks (reqLocks): from then on no other WebDAV request changes the file. An
// upload is checked again right before it takes the place of the file (upload.Close), which may have changed on the disk
// (SMB, SFTP) while it came in.

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

var errPrecondition = errors.New("a condition of the request (If-Match, If-None-Match, If-Unmodified-Since) is not met")

// precond: the conditions of one request, about the file at full. A nil one is always met.
type precond struct {
	full        string
	match, none []string // the values of the two headers; nil: not sent
	since       string
	failed      bool
}

func newPrecond(r *http.Request, full string) *precond {
	switch r.Method {
	case "PUT", "DELETE", "MKCOL", "COPY", "MOVE", "PROPPATCH", "LOCK":
	default:
		return nil
	}
	c := &precond{full: full, match: r.Header.Values("If-Match"), none: r.Header.Values("If-None-Match"),
		since: r.Header.Get("If-Unmodified-Since")}
	if c.match == nil && c.none == nil && c.since == "" {
		return nil
	}
	return c
}

// check returns errPrecondition when the file as it is now does not meet the conditions.
func (c *precond) check() error {
	if c == nil {
		return nil
	}
	fi, err := os.Stat(c.full)
	if err != nil && !os.IsNotExist(err) {
		c.failed = true // cannot be known
		return errPrecondition
	}
	exists, etag := err == nil, ""
	if exists && !fi.IsDir() { // a folder has no ETag (PROPFIND gives none)
		etag = fileETag(fi)
	}
	ok := true
	if c.match != nil {
		found, valid := hasETag(c.match, etag, exists, false)
		ok = found && valid
	} else if t, err := http.ParseTime(c.since); err == nil && exists { // not a date: ignored (RFC 9110 13.1.4)
		ok = !fi.ModTime().Truncate(time.Second).After(t)
	}
	if c.none != nil {
		found, valid := hasETag(c.none, etag, exists, true)
		ok = ok && !found && valid
	}
	if !ok {
		c.failed = true
		return errPrecondition
	}
	return nil
}

// onlyNew: the request may only create the file.
func (c *precond) onlyNew() bool {
	return c != nil && len(c.none) == 1 && strings.TrimSpace(c.none[0]) == "*"
}

// place renames a finished upload to its name, if the conditions are still met.
func (c *precond) place(tmp, target string) error {
	if err := c.check(); err != nil {
		return err
	}
	if c.onlyNew() {
		err := unix.Renameat2(unix.AT_FDCWD, tmp, unix.AT_FDCWD, target, unix.RENAME_NOREPLACE)
		if errors.Is(err, unix.EEXIST) {
			c.failed = true
			return errPrecondition
		}
		if !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOSYS) && !errors.Is(err, unix.ENOTSUP) {
			return err
		}
	}
	return os.Rename(tmp, target)
}

// hasETag: etag ("" for none) is in the lists, "*" stands for anything that exists. weak: W/"x" is the same as "x"
// (If-None-Match); If-Match never accepts a weak one. valid false: not a list of ETags, e.g. one without its quotes: what
// the client meant cannot be checked, so the request is refused.
func hasETag(lists []string, etag string, exists, weak bool) (found, valid bool) {
	n := 0
	for _, s := range lists {
		for {
			s = strings.TrimLeft(s, " \t,")
			if s == "" {
				break
			}
			n++
			if rest := strings.TrimLeft(s[1:], " \t"); s[0] == '*' && (rest == "" || rest[0] == ',') {
				found = found || exists
				s = rest
				continue
			}
			v, w := strings.CutPrefix(s, "W/")
			if v == "" || v[0] != '"' {
				return false, false
			}
			i := strings.IndexByte(v[1:], '"')
			if i < 0 {
				return false, false
			}
			if etag != "" && v[:i+2] == etag && (weak || !w) {
				found = true
			}
			if s = strings.TrimLeft(v[i+2:], " \t"); s != "" && s[0] != ',' {
				return false, false
			}
		}
	}
	return found, n > 0
}

// condWriter answers 412 for a request that x/net/webdav gave up because of a condition (it says 405 or 500).
type condWriter struct {
	http.ResponseWriter
	c    *precond
	sent bool
}

func (w *condWriter) WriteHeader(code int) {
	if w.c.failed && !w.sent {
		w.sent = true
		errorPage(w.ResponseWriter, http.StatusPreconditionFailed)
	}
	if !w.sent {
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *condWriter) Write(b []byte) (int, error) {
	if w.c.failed {
		w.WriteHeader(http.StatusPreconditionFailed)
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}
