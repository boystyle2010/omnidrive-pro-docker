package main

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/net/webdav"
)

const maxDavXML = 2 << 20

// serveDAV handles everything under / once signed in: folder listings and file downloads for GET / HEAD,
// WebDAV (golang.org/x/net/webdav) for the rest.
func (s *server) serveDAV(w http.ResponseWriter, r *http.Request, p string) {
	full := filepath.Join(s.c.Root, filepath.FromSlash(p))
	switch r.Method {
	case "GET", "HEAD":
		if !s.inShare(full) {
			errorPage(w, http.StatusForbidden)
			return
		}
		s.serveGet(w, r, p, full)
		return
	case "PROPFIND":
		// Finite depth only: "infinity" (also the default without a Depth header) would walk every share
		if d := r.Header.Get("Depth"); d != "0" && d != "1" {
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?>`+"\n"+`<D:error xmlns:D="DAV:"><D:propfind-finite-depth/></D:error>`)
			return
		}
	case "PUT", "MKCOL", "DELETE", "COPY", "MOVE", "LOCK", "UNLOCK", "OPTIONS", "PROPPATCH":
	default:
		errorPage(w, http.StatusMethodNotAllowed)
		return
	}
	if (r.Method == "DELETE" || r.Method == "MOVE") && p == "/" {
		errorPage(w, http.StatusForbidden)
		return
	}
	if !s.inShare(full) {
		errorPage(w, http.StatusForbidden)
		return
	}
	if r.Method == "PROPFIND" {
		if code := limitPropfind(w, r); code != 0 {
			errorPage(w, code)
			return
		}
		if s.fastPropfind(w, r, p, full) {
			return
		}
	}
	dest := ""
	if d := r.Header.Get("Destination"); d != "" {
		dp, ok := destPath(d) // already normalised by ServeHTTP, before the sign-in check
		if !ok {
			errorPage(w, http.StatusBadRequest)
			return
		}
		if !s.c.ShowDotfiles && hiddenDot(dp) {
			errorPage(w, http.StatusForbidden)
			return
		}
		if dp == "/" || !s.inShare(filepath.Join(s.c.Root, filepath.FromSlash(dp))) {
			errorPage(w, http.StatusForbidden)
			return
		}
		r.Header.Set("Destination", escapePath(dp))
		dest = dp
	}
	src := p
	if r.Method == "COPY" {
		src = "" // x/net/webdav: a COPY writes only its Destination
	}
	// DELETE / MOVE remove the source's whole tree, COPY / MOVE replace the destination's: no lock inside may be
	// someone else's (x/net/webdav only checks the path itself)
	deepSrc := r.Method == "DELETE" || r.Method == "MOVE"
	// If header: its lists may name a resource ("<url> (...)"): only the request's own, the folders above them and
	// what is inside a tree it removes (ifTagsOK): the ETag / lock checks of another path would tell what is there
	// (a file in a share this user cannot open)
	var ifTokens []string
	if h := r.Header.Get("If"); h != "" {
		tags, toks, ok := ifParts(h)
		deep := []string{dest}
		if deepSrc {
			deep = append(deep, src)
		}
		if !ok || !ifTagsOK(tags, []string{p, dest}, deep) {
			errorPage(w, http.StatusPreconditionFailed)
			return
		}
		ifTokens = toks
	}
	// RFC 4918: no Overwrite header means "T" (x/net/webdav reads it as "F" for MOVE; nginx follows the RFC)
	if r.Method == "MOVE" && r.Header.Get("Overwrite") == "" {
		r.Header.Set("Overwrite", "T")
	}
	if r.Method == "LOCK" {
		if code := s.locks.prepare(w, r); code != 0 {
			errorPage(w, code)
			return
		}
	} else if r.Method != "PUT" && r.Body != nil { // PROPPATCH / PROPFIND: XML, read into memory
		r.Body = http.MaxBytesReader(w, r.Body, maxDavXML)
	}
	cond := newPrecond(r, full) // precond.go
	if cond != nil {
		w = &condWriter{ResponseWriter: w, c: cond}
	}
	st := &bodyState{put: r.Method == "PUT", cond: cond}
	if st.put {
		if s.c.MaxUpload > 0 && r.ContentLength > s.c.MaxUpload {
			errorPage(w, http.StatusRequestEntityTooLarge)
			return
		}
		body := r.Body
		if s.c.MaxUpload > 0 {
			body = http.MaxBytesReader(w, body, s.c.MaxUpload)
		}
		r.Body = &trackedBody{ReadCloser: body, st: st}
	}
	fs := &davFS{s: s, st: st, real: realCache{}, lazy: r.Method == "PROPFIND", stats: map[string]os.FileInfo{},
		only: rootOnly(r.Context())}
	if r.Method == "MKCOL" {
		s.mkcolMu.Lock()
		defer s.mkcolMu.Unlock()
	}
	// If headers: ETag / "Not" conditions, tagged lists, locks inside removed trees (etag.go)
	var files webdav.FileSystem = fs
	if (r.Method == "COPY" || r.Method == "MOVE") && dest != "" { // copymove.go
		c := &copyMoveFS{davFS: fs, src: p, dst: dest, shallow: r.Method == "COPY" && r.Header.Get("Depth") == "0"}
		if code := c.refuse(r.Method == "MOVE"); code != 0 {
			errorPage(w, code)
			return
		}
		files = c
	}
	h := &webdav.Handler{FileSystem: files, LockSystem: &reqLocks{trackLS: s.locks, s: s, lock: r.Method == "LOCK", cond: cond, self: p, src: src, dst: dest,
		deepSrc: deepSrc, deepDst: dest != "", submitted: ifTokens}}
	r.URL.Path = p
	// X-OC-Mtime (ownCloud / Nextcloud clients, rclone vendor=owncloud): keep the client's modification time, so a
	// sync tool sees an edit that keeps the size. Applied once the upload is in place.
	if mt := r.Header.Get("X-OC-Mtime"); st.put && mt != "" {
		if sec, err := strconv.ParseInt(strings.SplitN(mt, ".", 2)[0], 10, 64); err == nil && sec > 0 {
			w = &mtimeWriter{ResponseWriter: w, file: full, mtime: time.Unix(sec, 0)}
		}
	}
	h.ServeHTTP(w, r)
}

type mtimeWriter struct {
	http.ResponseWriter
	file  string
	mtime time.Time
	done  bool
}

func (m *mtimeWriter) WriteHeader(code int) {
	if !m.done {
		m.done = true
		if code >= 200 && code < 300 && os.Chtimes(m.file, m.mtime, m.mtime) == nil {
			m.Header().Set("X-OC-Mtime", "accepted")
			if fi, err := os.Stat(m.file); err == nil { // the time is part of the ETag
				m.Header().Set("ETag", fileETag(fi))
			}
		}
	}
	m.ResponseWriter.WriteHeader(code)
}

func (m *mtimeWriter) Write(b []byte) (int, error) {
	if !m.done {
		m.WriteHeader(http.StatusOK)
	}
	return m.ResponseWriter.Write(b)
}

var errNotFile = errors.New("not a file")

// openFile opens a file to send it. Opening a named pipe waits until someone writes to it (a request that never ends, and a
// thread with it), so nothing but a regular file is opened, and O_NONBLOCK covers one that was exchanged meanwhile.
func openFile(p string) (*os.File, os.FileInfo, error) {
	if fi, err := os.Stat(p); err != nil {
		return nil, nil, err
	} else if !fi.Mode().IsRegular() {
		return nil, nil, errNotFile
	}
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err == nil && !fi.Mode().IsRegular() {
		err = errNotFile
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, fi, nil
}

func (s *server) serveGet(w http.ResponseWriter, r *http.Request, p, full string) {
	st, err := os.Stat(full)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			errorPage(w, http.StatusForbidden)
		} else {
			errorPage(w, http.StatusNotFound)
		}
		return
	}
	if st.IsDir() {
		uri := p
		if !strings.HasSuffix(uri, "/") {
			uri += "/" // nginx rewrites a folder without the final slash, no redirect
			w.Header().Set("Cache-Control", davCache(uri))
		}
		s.serveListing(w, r, full, uri)
		return
	}
	if strings.HasSuffix(p, "/") {
		errorPage(w, http.StatusNotFound)
		return
	}
	f, st, err := openFile(full)
	if err != nil {
		errorPage(w, http.StatusForbidden)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", contentType(p))
	// Same ETag as PROPFIND / PUT: If-None-Match (304), If-Match / If-Range work, and a client can name it in the If
	// header of a later write (etag.go)
	w.Header().Set("ETag", fileETag(st))
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// ---------------------------------------------------------------------------------------------------------
// Upload body: a PUT whose body did not arrive whole must not replace the file.

type bodyState struct {
	put    bool
	cond   *precond
	failed atomic.Bool
}

type trackedBody struct {
	io.ReadCloser
	st *bodyState
}

func (t *trackedBody) Read(p []byte) (int, error) {
	n, err := t.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		t.st.failed.Store(true)
	}
	return n, err
}

// ---------------------------------------------------------------------------------------------------------
// FileSystem for x/net/webdav: the root folder, links followed (shares are links), uploads written to a
// temporary file and renamed (nginx dav does the same), file mode 0664 / folders 0775 (dav_access
// user:rw group:rw all:r), missing parent folders of a PUT created (create_full_put_path on).

type davFS struct {
	s    *server
	st   *bodyState
	real realCache // made for each request (see realCache)
	// PROPFIND only (reads nothing, changes nothing): webdav opens every entry twice just to read its properties,
	// so a read-only open is put off until something is read, and stat results are kept for the request.
	lazy  bool
	only  map[string]bool // names shown at the root (rootOnlyKey); nil = all
	stats map[string]os.FileInfo
}

// stat: os.Stat, remembered for the request while d.lazy.
func (d *davFS) stat(p string) (os.FileInfo, error) {
	if d.lazy {
		if fi, ok := d.stats[p]; ok {
			return fi, nil
		}
	}
	fi, err := os.Stat(p)
	if err == nil && d.lazy {
		d.stats[p] = fi
	}
	return fi, err
}

func (d *davFS) resolve(name string) (string, error) {
	if strings.IndexByte(name, 0) >= 0 {
		return "", os.ErrInvalid
	}
	p := filepath.Join(d.s.c.Root, filepath.FromSlash(path.Clean("/"+name)))
	if !d.s.inShareCached(p, d.real) {
		return "", os.ErrPermission
	}
	return p, nil
}

func (d *davFS) Mkdir(_ context.Context, name string, _ os.FileMode) error {
	clear(d.real) // the folder tree changes: look paths up again
	p, err := d.resolve(name)
	if err != nil {
		return err
	}
	return os.Mkdir(p, 0o775)
}

func (d *davFS) OpenFile(_ context.Context, name string, flag int, _ os.FileMode) (webdav.File, error) {
	p, err := d.resolve(name)
	if err != nil {
		return nil, err
	}
	if flag&os.O_CREATE != 0 && flag&os.O_TRUNC != 0 && flag&(os.O_WRONLY|os.O_RDWR) != 0 {
		return d.newUpload(p, name)
	}
	if d.lazy && flag == os.O_RDONLY {
		fi, err := d.stat(p) // same "not found" / "no permission" answer as opening it
		if err != nil {
			return nil, err
		}
		return &davFile{fs: d, dir: p, name: name, flag: flag, info: fi}, nil
	}
	if fi, err := os.Stat(p); err == nil && !fi.IsDir() && !fi.Mode().IsRegular() {
		return nil, os.ErrPermission // a pipe, a device: opening one can wait for ever, or do something
	}
	f, err := os.OpenFile(p, flag|syscall.O_NONBLOCK, 0o664)
	if err != nil && flag == os.O_RDWR && errors.Is(err, syscall.EISDIR) {
		// PROPPATCH: x/net/webdav opens what it patches read-write, which a folder cannot be (was a 500, e.g. for
		// the properties Windows Explorer sets on a new folder). Nothing is written to it: its dead properties
		// are in the property store.
		f, err = os.Open(p)
	}
	if err != nil {
		return nil, err
	}
	return &davFile{File: f, fs: d, dir: p, name: name, flag: flag}, nil
}

func (d *davFS) RemoveAll(_ context.Context, name string) error {
	clear(d.real) // the folder tree changes: look paths up again
	p, err := d.resolve(name)
	if err != nil {
		return err
	}
	if p == filepath.Clean(d.s.c.Root) {
		return os.ErrPermission
	}
	err = os.RemoveAll(p)
	if err == nil {
		d.s.props.removed(name)
		d.s.locks.drop(name, true)
		if dir, base := filepath.Split(p); !macFile(base) {
			os.Remove(filepath.Join(dir, "._"+base)) // Finder's AppleDouble file goes with its file
		}
	}
	return err
}

// Rename: only MOVE renames, see copyMoveFS.
func (d *davFS) Rename(context.Context, string, string) error { return os.ErrInvalid }

func (d *davFS) Stat(_ context.Context, name string) (os.FileInfo, error) {
	p, err := d.resolve(name)
	if err != nil {
		return nil, err
	}
	fi, err := d.stat(p)
	if err != nil {
		return nil, err
	}
	return davInfo{fi}, nil
}

// davInfo gives the content type from the name: webdav would otherwise open every file to sniff it.
type davInfo struct{ os.FileInfo }

func (i davInfo) ContentType(context.Context) (string, error) {
	if i.IsDir() {
		return "", webdav.ErrNotImplemented
	}
	return contentType(i.Name()), nil
}

type davFile struct {
	*os.File // nil until first used when opened lazily (davFS.lazy)
	fs       *davFS
	dir      string // full path on disk
	name     string
	flag     int
	info     os.FileInfo // lazily opened: what stat said
}

// file: the open file, opened now if it was opened lazily.
func (f *davFile) file() (*os.File, error) {
	if f.File == nil {
		fh, err := os.OpenFile(f.dir, f.flag|syscall.O_NONBLOCK, 0o664)
		if err != nil {
			return nil, err
		}
		f.File = fh
	}
	return f.File, nil
}

func (f *davFile) Read(p []byte) (int, error) {
	fh, err := f.file()
	if err != nil {
		return 0, err
	}
	return fh.Read(p)
}

func (f *davFile) Seek(off int64, whence int) (int64, error) {
	fh, err := f.file()
	if err != nil {
		return 0, err
	}
	return fh.Seek(off, whence)
}

func (f *davFile) Write(p []byte) (int, error) {
	fh, err := f.file()
	if err != nil {
		return 0, err
	}
	return fh.Write(p)
}

func (f *davFile) Close() error {
	if f.File == nil {
		return nil
	}
	return f.File.Close()
}

// Dead properties (PROPPATCH), kept in the server's property store under the WebDAV path.
func (f *davFile) DeadProps() (map[xml.Name]webdav.Property, error) {
	return f.fs.s.props.get(f.name), nil
}
func (f *davFile) Patch(p []webdav.Proppatch) ([]webdav.Propstat, error) {
	return f.fs.s.props.patch(f.name, p)
}
func (u *upload) DeadProps() (map[xml.Name]webdav.Property, error) { return u.props.get(u.name), nil }
func (u *upload) Patch(p []webdav.Proppatch) ([]webdav.Propstat, error) {
	return u.props.patch(u.name, p)
}

// Readdir follows links (shares at the root are links to folders) and hides what the listing hides.
func (f *davFile) Readdir(count int) ([]os.FileInfo, error) {
	fh, err := f.file()
	if err != nil {
		return nil, err
	}
	names, err := fh.Readdirnames(count)
	if err != nil && (err != io.EOF || len(names) == 0) {
		return nil, err
	}
	only := f.fs.only
	if f.dir != filepath.Clean(f.fs.s.c.Root) {
		only = nil
	}
	out := make([]os.FileInfo, 0, len(names))
	for _, n := range names {
		if only != nil && !only[n] {
			continue
		}
		if n[0] == '.' && (!f.fs.s.c.ShowDotfiles || strings.HasPrefix(n, uploadTemp)) {
			continue
		}
		fi, err := f.fs.stat(filepath.Join(f.dir, n))
		if err != nil {
			continue
		}
		out = append(out, davInfo{fi})
	}
	return out, nil
}

func (f *davFile) Stat() (os.FileInfo, error) {
	if f.File == nil && f.info != nil {
		return davInfo{f.info}, nil
	}
	fh, err := f.file()
	if err != nil {
		return nil, err
	}
	fi, err := fh.Stat()
	if err != nil {
		return nil, err
	}
	return davInfo{fi}, nil
}

// upload: a new file's content goes to a temporary file next to it, renamed into place on Close.
type upload struct {
	*os.File
	name   string
	props  *propStore
	target string
	st     *bodyState
	closed bool
}

func (d *davFS) newUpload(target, name string) (webdav.File, error) {
	if fi, err := os.Stat(target); err == nil && fi.IsDir() {
		return nil, &os.PathError{Op: "open", Path: target, Err: syscall.EISDIR}
	}
	dir := filepath.Dir(target)
	if d.st != nil && d.st.put { // PUT creates missing parent folders; COPY must not
		if err := os.MkdirAll(dir, 0o775); err != nil {
			return nil, err
		}
	}
	f, err := os.CreateTemp(dir, uploadTemp+"*")
	if err != nil {
		return nil, err
	}
	return &upload{File: f, name: name, props: d.s.props, target: target, st: d.st}, nil
}

func (u *upload) Readdir(int) ([]os.FileInfo, error) { return nil, os.ErrInvalid }

func (u *upload) Close() error {
	if u.closed {
		return nil
	}
	u.closed = true
	tmp := u.File.Name()
	err := u.File.Close()
	if err == nil && u.st != nil && u.st.failed.Load() {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		err = os.Chmod(tmp, 0o664)
	}
	if err == nil {
		var c *precond
		if u.st != nil {
			c = u.st.cond
		}
		err = c.place(tmp, u.target)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
