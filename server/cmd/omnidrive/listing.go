package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
	"time"
)

// Folder listings, byte for byte what nginx fancyindex 0.5.2 writes with the settings of entrypoint.sh
// (fancyindex_exact_size off, fancyindex_localtime on, header / footer, fancyindex_ignore "fancyindex",
// default name_length 50, no charset). The UI (odp-app.js) reads this table.

const listHead = `</h1>
<table id="list"><thead><tr><th style="width:55%"><a href="?C=N&amp;O=A">File Name</a>&nbsp;<a href="?C=N&amp;O=D">&nbsp;&darr;&nbsp;</a></th><th style="width:20%"><a href="?C=S&amp;O=A">File Size</a>&nbsp;<a href="?C=S&amp;O=D">&nbsp;&darr;&nbsp;</a></th><th style="width:25%"><a href="?C=M&amp;O=A">Date</a>&nbsp;<a href="?C=M&amp;O=D">&nbsp;&darr;&nbsp;</a></th></tr></thead>
<tbody>`

const listTail = "</tbody></table>"

const nameLength = 50

type listEntry struct {
	name  string
	dir   bool
	size  int64
	mtime int64
	pos   int
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// uploadTemp marks the temporary files of uploads in progress: never listed.
const uploadTemp = ".odp-upload-"

// readEntries: the entries of a folder; only (root folder, rootOnlyKey) limits it to these names, nil = all.
func (s *server) readEntries(dir string, only map[string]bool) ([]listEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	names, err := f.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	fd := int(f.Fd())
	keep := names[:0]
	for _, n := range names {
		if only != nil && !only[n] {
			continue
		}
		if n[0] == '.' && (!s.c.ShowDotfiles || strings.HasPrefix(n, uploadTemp)) {
			continue
		}
		if s.c.Fancy && strings.Contains(n, "fancyindex") { // fancyindex_ignore "fancyindex"
			continue
		}
		keep = append(keep, n)
	}
	all := make([]listEntry, len(keep))
	ok := make([]bool, len(keep))
	// stat relative to the open folder (links followed, like nginx); a broken link is listed as itself, and so is a link
	// leaving its share: size, date and "is a folder" of its target are not this user's to see (opening it gives 403).
	// Big folders: several stats at once (a spinning disk or a network mount answers them in parallel).
	statRange := func(lo, hi int) {
		var st unix.Stat_t
		for i := lo; i < hi; i++ {
			err := unix.Fstatat(fd, keep[i], &st, unix.AT_SYMLINK_NOFOLLOW)
			if err == nil && st.Mode&unix.S_IFMT == unix.S_IFLNK && s.inShare(filepath.Join(dir, keep[i])) {
				own := st
				if err = unix.Fstatat(fd, keep[i], &st, 0); err == unix.ENOENT {
					st, err = own, nil
				}
			}
			if err == nil {
				all[i] = listEntry{name: keep[i], dir: st.Mode&unix.S_IFMT == unix.S_IFDIR, size: st.Size, mtime: st.Mtim.Sec}
				ok[i] = true
			}
		}
	}
	if workers := min(8, len(keep)/256); workers > 1 {
		var wg sync.WaitGroup
		step := (len(keep) + workers - 1) / workers
		for lo := 0; lo < len(keep); lo += step {
			wg.Add(1)
			go func(lo, hi int) { defer wg.Done(); statRange(lo, hi) }(lo, min(lo+step, len(keep)))
		}
		wg.Wait()
	} else {
		statRange(0, len(keep))
	}
	out := all[:0]
	for i := range all {
		if ok[i] {
			out = append(out, all[i])
		}
	}
	return out, nil
}

// sortEntries: ?C=N|M|S&O=A|D exactly as fancyindex reads it; directories first. Returns the sort arguments
// fancyindex adds to the folder links ("" for the default name order).
func sortEntries(es []listEntry, args string) string {
	crit, desc := byte('N'), false
	urlArgs := ""
	if (len(args) == 3 || (len(args) == 7 && args[3] == '&')) && args[0] == 'C' && args[1] == '=' {
		desc = len(args) == 7 && args[4] == 'O' && args[5] == '=' && args[6] == 'D'
		crit = args[2]
		switch {
		case crit == 'M' && desc:
			urlArgs = "?C=M&amp;O=D"
		case crit == 'M':
			urlArgs = "?C=M&amp;O=A"
		case crit == 'S' && desc:
			urlArgs = "?C=S&amp;O=D"
		case crit == 'S':
			urlArgs = "?C=S&amp;O=A"
		case desc:
			crit, urlArgs = 'N', "?C=N&amp;O=D"
		default:
			crit = 'N'
		}
	}
	if len(es) < 2 {
		return urlArgs
	}
	// Directories first: the same partition fancyindex does (it swaps entries), then each part sorted.
	l, r := 0, len(es)-1
	for l < r {
		for l < r && es[l].dir {
			l++
		}
		for l < r && !es[r].dir {
			r--
		}
		if l < r {
			es[l], es[r] = es[r], es[l]
		}
	}
	if es[r].dir {
		r++
	}
	// Equal keys keep their order (glibc qsort is a merge sort): the position breaks ties.
	for i := range es {
		es[i].pos = i
	}
	var cmp func(a, b listEntry) int
	switch crit {
	case 'M':
		cmp = func(a, b listEntry) int { return cmpInt(a.mtime, b.mtime) }
	case 'S':
		cmp = func(a, b listEntry) int { return cmpInt(a.size, b.size) }
	default:
		cmp = func(a, b listEntry) int { return strings.Compare(a.name, b.name) }
	}
	sorter := func(a, b listEntry) int {
		c := cmp(a, b)
		if desc {
			c = -c
		}
		if c == 0 {
			return a.pos - b.pos
		}
		return c
	}
	slices.SortFunc(es[:r], sorter)
	slices.SortFunc(es[r:], sorter)
	return urlArgs
}

// escapeHTML is ngx_escape_html: < > & " only.
func escapeHTML(dst *bytes.Buffer, s string) {
	if strings.IndexAny(s, `<>&"`) < 0 {
		dst.WriteString(s)
		return
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '<':
			dst.WriteString("&lt;")
		case '>':
			dst.WriteString("&gt;")
		case '&':
			dst.WriteString("&amp;")
		case '"':
			dst.WriteString("&quot;")
		default:
			dst.WriteByte(c)
		}
	}
}

// escapeName is ngx_escape_uri(NGX_ESCAPE_URI_COMPONENT): everything but A-Z a-z 0-9 - . _ ~
func escapeName(dst *bytes.Buffer, s string) {
	const hex = "0123456789ABCDEF"
	plain := true
	for i := 0; i < len(s) && plain; i++ {
		c := s[i]
		plain = c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~'
	}
	if plain {
		dst.WriteString(s)
		return
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~' {
			dst.WriteByte(c)
		} else {
			dst.WriteByte('%')
			dst.WriteByte(hex[c>>4])
			dst.WriteByte(hex[c&15])
		}
	}
}

var sizeUnits = [...]string{"EiB", "PiB", "TiB", "GiB", "MiB", "KiB", "B"}

// humanSize: fancyindex_exact_size off ("%.1f %s" on a float, bytes without decimals).
func humanSize(n int64) string {
	mult := int64(1) << 60
	j := 0
	for j < len(sizeUnits)-1 && n < mult {
		mult /= 1024
		j++
	}
	if j == len(sizeUnits)-1 {
		return strconv.FormatInt(n, 10) + " B"
	}
	f := float64(float32(n) / float32(mult))
	// ngx_sprintf %.1f: integer part, then the fraction rounded half up
	ip := uint64(f)
	frac := uint64((f-float64(ip))*10 + 0.5)
	if frac == 10 {
		ip++
		frac = 0
	}
	return strconv.FormatUint(ip, 10) + "." + string(rune('0'+frac)) + " " + sizeUnits[j]
}

func two(b *bytes.Buffer, n int) {
	b.WriteByte(byte('0' + n/10))
	b.WriteByte(byte('0' + n%10))
}

var months = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

func (s *server) renderList(es []listEntry, uri, args string) []byte {
	urlArgs := sortEntries(es, args)
	_, off := time.Now().Zone() // fancyindex adds the current UTC offset (fancyindex_localtime on)
	var b bytes.Buffer
	b.Grow(1024 + len(es)*256)
	escapeHTML(&b, uri)
	b.WriteString(listHead)
	if len(uri) > 1 {
		b.WriteString(`<tr><td class="link"><a href="../`)
		b.WriteString(urlArgs)
		b.WriteString("\">Parent directory/</a></td><td class=\"size\">-</td><td class=\"date\">-</td></tr>\r\n")
	}
	var esc bytes.Buffer
	var num [24]byte
	for _, e := range es {
		b.WriteString(`<tr><td class="link"><a href="`)
		escapeName(&b, e.name)
		if e.dir {
			b.WriteByte('/')
			b.WriteString(urlArgs)
		}
		b.WriteString(`" title="`)
		escapeHTML(&b, e.name)
		b.WriteString(`">`)
		// Display name: fancyindex cuts the escaped text in bytes (no charset set, so utf_len = byte length)
		n := len(e.name)
		if n > nameLength {
			esc.Reset()
			escapeHTML(&esc, e.name[:nameLength+1])
			out := esc.Bytes()
			b.Write(out[:len(out)-3])
			b.WriteString("..&gt;")
		} else {
			escapeHTML(&b, e.name)
			if e.dir && n != nameLength {
				b.WriteByte('/')
			}
		}
		b.WriteString(`</a></td><td class="size">`)
		if e.dir {
			b.WriteByte('-')
		} else {
			b.WriteString(humanSize(e.size))
		}
		t := time.Unix(e.mtime+int64(off), 0).UTC()
		y, mo, d := t.Date()
		hh, mm, _ := t.Clock()
		b.WriteString(`</td><td class="date">`)
		b.Write(strconv.AppendInt(num[:0], int64(y), 10))
		b.WriteByte('-')
		b.WriteString(months[mo-1])
		b.WriteByte('-')
		two(&b, d)
		b.WriteByte(' ')
		two(&b, hh)
		b.WriteByte(':')
		two(&b, mm)
		b.WriteString("</td></tr>\r\n")
	}
	b.WriteString(listTail)
	return b.Bytes()
}

// plainList: the nginx autoindex look, used when the OmniDrive UI is turned off (FANCY_UI=false).
func (s *server) plainList(es []listEntry, uri string) []byte {
	sortEntries(es, "")
	var b bytes.Buffer
	b.WriteString("<html>\r\n<head><title>Index of ")
	escapeHTML(&b, uri)
	b.WriteString("</title></head>\r\n<body>\r\n<h1>Index of ")
	escapeHTML(&b, uri)
	b.WriteString("</h1><hr><pre><a href=\"../\">../</a>\r\n")
	for _, e := range es {
		b.WriteString(`<a href="`)
		escapeName(&b, e.name)
		if e.dir {
			b.WriteByte('/')
		}
		b.WriteString(`">`)
		escapeHTML(&b, e.name)
		if e.dir {
			b.WriteByte('/')
		}
		b.WriteString("</a> ")
		size := "-"
		if !e.dir {
			size = humanSize(e.size)
		}
		fmt.Fprintf(&b, "%s %s\r\n", time.Unix(e.mtime, 0).Format("02-Jan-2006 15:04"), size)
	}
	b.WriteString("</pre><hr></body>\r\n</html>\r\n")
	return b.Bytes()
}

// uiPart caches header.html / footer.html (re-read when the file changes).
type uiPart struct {
	mu   sync.Mutex
	mod  time.Time
	size int64
	data []byte
}

var headerPart, footerPart uiPart

func (u *uiPart) get(file string) []byte {
	st, err := os.Stat(file)
	if err != nil {
		return nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.data == nil || !st.ModTime().Equal(u.mod) || st.Size() != u.size {
		if d, err := os.ReadFile(file); err == nil {
			u.data, u.mod, u.size = d, st.ModTime(), st.Size()
		}
	}
	return u.data
}

// serveListing answers GET / HEAD on a folder.
func (s *server) serveListing(w http.ResponseWriter, r *http.Request, dir, uri string) {
	only := rootOnly(r.Context())
	if uri != "/" {
		only = nil
	}
	es, err := s.readEntries(dir, only)
	if err != nil {
		if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EACCES) {
			errorPage(w, http.StatusForbidden)
		} else {
			errorPage(w, http.StatusInternalServerError)
		}
		return
	}
	var page []byte
	if s.c.Fancy {
		var b bytes.Buffer
		b.Write(headerPart.get(filepath.Join(s.c.UIDir, "header.html")))
		b.Write(s.renderList(es, uri, r.URL.RawQuery))
		b.Write(footerPart.get(filepath.Join(s.c.UIDir, "footer.html")))
		page = b.Bytes()
	} else {
		page = s.plainList(es, uri)
	}
	h := w.Header()
	h.Set("Content-Type", "text/html")
	s.pageHeaders(h)
	h.Set("Vary", "Accept-Encoding")
	if len(page) >= 1024 && acceptsGzip(r) {
		var z bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&z, 5) // nginx gzip_comp_level 5
		zw.Write(page)
		zw.Close()
		page = z.Bytes()
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("Content-Length", strconv.Itoa(len(page)))
	w.WriteHeader(http.StatusOK)
	if r.Method != "HEAD" {
		w.Write(page)
	}
}
