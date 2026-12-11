package main

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// contentType: nginx mime.types by extension, default_type application/octet-stream.
func contentType(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if t, ok := mimeTypes[ext]; ok {
		return t
	}
	return "application/octet-stream"
}

// gzipTypes: what nginx compresses for the UI files (text/html is always included by nginx).
var gzipTypes = map[string]bool{
	"text/html": true, "application/javascript": true, "text/javascript": true, "text/css": true,
	"application/json": true, "application/manifest+json": true, "image/svg+xml": true, "application/wasm": true,
}

// staticFiles serves the UI folder (/.fancyindex/). Compressed copies are kept in memory: the files only change
// with a new image.
type staticFiles struct {
	dir   string
	mu    sync.Mutex
	gzips map[string]*gzEntry
}

type gzEntry struct {
	mod  time.Time
	size int64
	data []byte
}

func newStaticFiles(dir string) *staticFiles {
	return &staticFiles{dir: dir, gzips: map[string]*gzEntry{}}
}

func (s *staticFiles) serve(w http.ResponseWriter, r *http.Request, rel, cache string) {
	if r.Method != "GET" && r.Method != "HEAD" {
		errorPage(w, http.StatusMethodNotAllowed)
		return
	}
	rel = path.Clean("/" + rel)
	full := filepath.Join(s.dir, filepath.FromSlash(rel))
	f, err := os.Open(full)
	if err != nil {
		if os.IsNotExist(err) {
			errorPage(w, http.StatusNotFound)
		} else {
			errorPage(w, http.StatusForbidden)
		}
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		errorPage(w, http.StatusForbidden)
		return
	}
	h := w.Header()
	if cache != "" {
		h.Set("Cache-Control", cache)
	}
	ct := contentType(rel)
	h.Set("Content-Type", ct)
	gz := gzipTypes[ct]
	if gz {
		h.Set("Vary", "Accept-Encoding")
	}
	if gz && st.Size() >= 1024 && acceptsGzip(r) {
		data := s.gzipped(rel, f, st)
		if data != nil {
			h.Set("Last-Modified", st.ModTime().UTC().Format(http.TimeFormat))
			if notModified(r, st.ModTime()) {
				h.Del("Content-Type")
				w.WriteHeader(http.StatusNotModified)
				return
			}
			h.Set("Content-Encoding", "gzip")
			h.Set("Content-Length", strconv.Itoa(len(data)))
			w.WriteHeader(http.StatusOK)
			if r.Method != "HEAD" {
				w.Write(data)
			}
			return
		}
	}
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (s *staticFiles) gzipped(rel string, f *os.File, st os.FileInfo) []byte {
	s.mu.Lock()
	e := s.gzips[rel]
	s.mu.Unlock()
	if e != nil && e.mod.Equal(st.ModTime()) && e.size == st.Size() {
		return e.data
	}
	if st.Size() > 16<<20 {
		return nil
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, 6)
	if _, err := zw.Write(mustRead(f)); err != nil {
		return nil
	}
	zw.Close()
	f.Seek(0, 0)
	data := buf.Bytes()
	s.mu.Lock()
	s.gzips[rel] = &gzEntry{mod: st.ModTime(), size: st.Size(), data: data}
	s.mu.Unlock()
	return data
}

func mustRead(f *os.File) []byte {
	var b bytes.Buffer
	b.ReadFrom(f)
	return b.Bytes()
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		part = strings.TrimSpace(part)
		name, q, _ := strings.Cut(part, ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			q = strings.ReplaceAll(strings.TrimSpace(q), " ", "")
			return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
		}
	}
	return false
}

func notModified(r *http.Request, mod time.Time) bool {
	ims := r.Header.Get("If-Modified-Since")
	if ims == "" || r.Header.Get("If-None-Match") != "" {
		return false
	}
	t, err := http.ParseTime(ims)
	if err != nil {
		return false
	}
	return !mod.Truncate(time.Second).After(t)
}
