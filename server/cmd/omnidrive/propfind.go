package main

// PROPFIND Depth 1 without x/net/webdav: one pass over the folder and the XML written straight out (x/net opens and
// stats every entry several times and encodes through reflection; 3000 files took ~60 ms, this ~10 ms).
//
// The answer is the one x/net/webdav gives (propfind_test.go compares the two on the same folders, names with every
// kind of character included), only the property order is fixed (x/net's follows Go's random map order). The same
// checks apply: links leaving their share are left out (inShareCached), dotfiles hidden as in Readdir. Anything
// this path does not cover goes to x/net/webdav unchanged:
//   - Depth 0 (one entry, nothing to gain) and every other method
//   - a body other than empty / <allprop/> / <prop> with a list of names (propname, include, unknown shapes, a body
//     over 64 KiB); x/net also gives the 400 answers for bad bodies
//   - a folder or entry that cannot be read the usual way (the first stat fails)
// Switch: -fast-propfind=false (entrypoint: ODP_FAST_PROPFIND=false) sends every PROPFIND to x/net/webdav.

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/xml"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/webdav"
)

// The answer repeats every requested name for every entry: 54 KB of names made 1.4 GB out of 3000 files. Real clients ask
// for about 40 names.
const (
	maxPropfindBody  = 64 << 10
	maxPropfindNames = 200
	maxPropfindText  = 8 << 10 // all names with their namespaces, as the answer has them (escaped)
)

// limitPropfind reads the body of a PROPFIND and refuses (status, else 0) one that asks for too much. A name asked for
// several times is answered once, whoever answers.
func limitPropfind(w http.ResponseWriter, r *http.Request) int {
	if r.Body == nil {
		return 0
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPropfindBody))
	if err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			return http.StatusRequestEntityTooLarge
		}
		return http.StatusBadRequest
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	seen := map[xml.Name]bool{}
	var kept []byte // the body without the repeated names, once there is one: cut out, so nothing has to be written anew
	from, cut := 0, -1
	elements, names, text, depth := 0, 0, 0, 0
	for d := xml.NewDecoder(bytes.NewReader(body)); ; {
		at := int(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF && elements == 0 {
			return 0 // nothing in it: x/net's answer
		}
		if err != nil {
			return http.StatusBadRequest
		}
		switch t := tok.(type) {
		case xml.StartElement:
			elements++
			text += escapedLen(t.Name.Space) + escapedLen(t.Name.Local)
			if depth++; depth >= 3 {
				names++
			}
			if names > maxPropfindNames || elements > maxPropfindNames+10 || text > maxPropfindText {
				return http.StatusRequestEntityTooLarge
			}
			if depth == 3 {
				if seen[t.Name] {
					cut = at
				}
				seen[t.Name] = true
			}
		case xml.EndElement:
			if depth == 3 && cut >= 0 {
				kept = append(kept, body[from:cut]...)
				from, cut = int(d.InputOffset()), -1
			}
			depth--
		}
		if elements > 0 && depth == 0 {
			break // x/net does not read on either
		}
	}
	if from > 0 {
		r.Body = io.NopCloser(bytes.NewReader(append(kept, body[from:]...)))
	}
	return 0
}

// pfName: a requested property; dav = in the DAV: namespace.
type pfName struct {
	space, local string
}

// parsePropfind reads the shapes this path answers: empty body or <allprop/> (names nil, ok) and <prop> with
// property names (names set, ok). Anything else: ok false.
func parsePropfind(body []byte) (names []pfName, ok bool) {
	if len(body) == 0 {
		return nil, true
	}
	d := xml.NewDecoder(bytes.NewReader(body))
	depth, mode := 0, "" // mode: "" before the first child of propfind, "allprop", "prop"
	seenRoot := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch depth {
			case 1:
				if seenRoot || t.Name.Space != "DAV:" || t.Name.Local != "propfind" {
					return nil, false
				}
				seenRoot = true
			case 2:
				if mode != "" || t.Name.Space != "DAV:" {
					return nil, false
				}
				switch t.Name.Local {
				case "allprop", "prop":
					mode = t.Name.Local
				default:
					return nil, false
				}
			case 3:
				if mode != "prop" || !safeNS(t.Name.Space) {
					return nil, false
				}
				if n := (pfName{t.Name.Space, t.Name.Local}); !slices.Contains(names, n) {
					names = append(names, n)
				}
			default:
				return nil, false // a property name with content
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if len(bytes.TrimSpace(t)) != 0 {
				return nil, false
			}
		case xml.Comment, xml.ProcInst:
		default:
			return nil, false
		}
	}
	if mode == "" || (mode == "prop" && len(names) == 0) {
		return nil, false
	}
	if mode == "allprop" {
		return nil, true
	}
	return names, true
}

// escapedLen: the length of s as XML text (xml.EscapeText).
func escapedLen(s string) int {
	n := 0
	for _, r := range s {
		switch r {
		case '"', '\'', '&', '\t', '\n', '\r':
			n += 5
		case '<', '>':
			n += 4
		default:
			if r < 0x20 || r == 0xFFFE || r == 0xFFFF {
				r = utf8.RuneError // what XML cannot hold is written as U+FFFD
			}
			n += utf8.RuneLen(r)
		}
	}
	return n
}

// safeNS: a namespace written back as xmlns="..." without escaping (all real ones are URIs like this).
func safeNS(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x21 || c > 0x7e || c == '"' || c == '&' || c == '<' || c == '>' || c == '\'' {
			return false
		}
	}
	return true
}

type pfEntry struct {
	href string // WebDAV path (no trailing slash for folders yet)
	fi   os.FileInfo
	dead map[xml.Name]webdav.Property // PROPPATCH
}

// fastPropfind answers the request and returns true, or returns false having written nothing (x/net takes over;
// r.Body is then as it was).
func (s *server) fastPropfind(w http.ResponseWriter, r *http.Request, p, full string) bool {
	if !s.c.FastPropfind || r.Header.Get("Depth") != "1" {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxPropfindBody+1))
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(body), r.Body), r.Body}
	if err != nil || len(body) > maxPropfindBody {
		return false
	}
	names, ok := parsePropfind(body)
	if !ok {
		return false
	}
	reqPath := path.Clean("/" + p)
	fi, err := os.Stat(full)
	if err != nil {
		return false
	}
	entries := []pfEntry{{href: reqPath, fi: fi}}
	if fi.IsDir() {
		entries = append(entries, s.pfChildren(full, reqPath, rootOnly(r.Context()))...)
	}
	if dead := s.props.in(reqPath); len(dead) > 0 {
		for i := range entries {
			entries[i].dead = dead[entries[i].href]
		}
	}

	w.Header().Add("Content-Type", "text/xml; charset=utf-8")
	w.WriteHeader(webdavStatusMulti)
	bw := bufio.NewWriterSize(w, 32<<10)
	bw.WriteString(`<?xml version="1.0" encoding="UTF-8"?><D:multistatus xmlns:D="DAV:">`)
	var buf []byte
	for _, e := range entries {
		buf = appendPfResponse(buf[:0], e, names)
		if _, err := bw.Write(buf); err != nil {
			return true // the client went away
		}
	}
	bw.WriteString(`</D:multistatus>`)
	bw.Flush()
	return true
}

const webdavStatusMulti = 207

// pfChildren: the entries of a folder as x/net's walk sees them through davFS (Readdir + Stat).
func (s *server) pfChildren(dir, reqPath string, only map[string]bool) []pfEntry {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	names, _ := f.Readdirnames(-1)
	f.Close()
	rc := realCache{}
	if reqPath != "/" {
		only = nil
	}
	out := make([]pfEntry, 0, len(names))
	for _, n := range names {
		if only != nil && !only[n] {
			continue
		}
		if n[0] == '.' && (!s.c.ShowDotfiles || strings.HasPrefix(n, uploadTemp)) {
			continue
		}
		cp := filepath.Join(dir, n)
		if !s.inShareCached(cp, rc) {
			continue // a link leaving its share
		}
		fi, err := os.Stat(cp)
		if err != nil {
			continue
		}
		out = append(out, pfEntry{href: path.Join(reqPath, n), fi: fi})
	}
	return out
}

const supportedLockXML = `<D:lockentry xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype></D:lockentry>`

// livePropOrder: the properties allprop lists (x/net liveProps with a value), in a fixed order.
var livePropOrder = []string{"resourcetype", "displayname", "getlastmodified", "getcontenttype", "getetag", "getcontentlength", "supportedlock"}

// liveValue: the XML x/net gives for a DAV: live property of this entry; ok false when it has none (folder-only /
// file-only rules of x/net liveProps, and creationdate / getcontentlanguage / lockdiscovery which it never gives).
func liveValue(b []byte, local string, e pfEntry) ([]byte, bool) {
	dir := e.fi.IsDir()
	switch local {
	case "resourcetype":
		if dir {
			return append(b, `<D:collection xmlns:D="DAV:"/>`...), true
		}
		return b, true
	case "displayname":
		if e.href == "/" {
			return b, true // x/net hides the root's real name
		}
		return appendEscaped(b, e.fi.Name()), true
	case "getlastmodified":
		return e.fi.ModTime().UTC().AppendFormat(b, http.TimeFormat), true
	case "supportedlock":
		return append(b, supportedLockXML...), true
	}
	if dir {
		return b, false
	}
	switch local {
	case "getcontenttype":
		return appendEscapedRaw(b, contentType(e.fi.Name())), true
	case "getetag":
		return append(b, fileETag(e.fi)...), true
	case "getcontentlength":
		return strconv.AppendInt(b, e.fi.Size(), 10), true
	}
	return b, false
}

// appendEscapedRaw: content types go out as x/net writes them (raw inner XML); escaped only if one ever needed it.
func appendEscapedRaw(b []byte, s string) []byte {
	if strings.ContainsAny(s, "<>&") {
		return appendEscaped(b, s)
	}
	return append(b, s...)
}

// appendEscaped: xml.EscapeText of s (what x/net's escapeXML and its encoder write for text).
func appendEscaped(b []byte, s string) []byte {
	var bb bytes.Buffer
	plain := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c >= 0x7f || c == '&' || c == '<' || c == '>' || c == '"' || c == '\'' {
			plain = false
			break
		}
	}
	if plain {
		return append(b, s...)
	}
	xml.EscapeText(&bb, []byte(s))
	return append(b, bb.Bytes()...)
}

func appendPropName(b []byte, n pfName, open bool) []byte {
	b = append(b, '<')
	if !open {
		b = append(b, '/')
	}
	if n.space == "DAV:" {
		b = append(b, "D:"...)
	}
	b = append(b, n.local...)
	if open && n.space != "DAV:" && n.space != "" {
		b = append(b, ` xmlns="`...)
		b = append(b, n.space...)
		b = append(b, '"')
	}
	return append(b, '>')
}

// appendDead: a property set by a client, as x/net writes it.
func appendDead(b []byte, p webdav.Property) []byte {
	n := pfName{p.XMLName.Space, p.XMLName.Local}
	if !safeNS(n.space) {
		n.space = string(appendEscaped(nil, n.space))
	}
	b = appendPropName(b, n, true)
	if p.Lang != "" {
		b = append(b[:len(b)-1], ` xml:lang="`...)
		b = appendEscaped(b, p.Lang)
		b = append(b, `">`...)
	}
	b = append(b, p.InnerXML...)
	return appendPropName(b, n, false)
}

func appendPfResponse(b []byte, e pfEntry, names []pfName) []byte {
	href := e.href
	if href != "/" && e.fi.IsDir() {
		href += "/"
	}
	b = append(b, `<D:response><D:href>`...)
	b = appendEscaped(b, (&url.URL{Path: href}).EscapedPath())
	b = append(b, `</D:href>`...)
	if names == nil { // allprop
		b = append(b, `<D:propstat><D:prop>`...)
		for _, local := range livePropOrder {
			n := pfName{"DAV:", local}
			start := len(b)
			b = appendPropName(b, n, true)
			var ok bool
			if b, ok = liveValue(b, local, e); !ok {
				b = b[:start]
				continue
			}
			b = appendPropName(b, n, false)
		}
		for _, n := range slices.SortedFunc(maps.Keys(e.dead), func(a, b xml.Name) int {
			return cmp.Or(strings.Compare(a.Space, b.Space), strings.Compare(a.Local, b.Local))
		}) {
			b = appendDead(b, e.dead[n])
		}
		b = append(b, `</D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat>`...)
		return append(b, `</D:response>`...)
	}
	var missing []pfName
	found := false
	for _, n := range names {
		if p, ok := e.dead[xml.Name{Space: n.space, Local: n.local}]; ok {
			if !found {
				b = append(b, `<D:propstat><D:prop>`...)
				found = true
			}
			b = appendDead(b, p)
			continue
		}
		if n.space == "DAV:" {
			start := len(b)
			if !found {
				b = append(b, `<D:propstat><D:prop>`...)
			}
			b = appendPropName(b, n, true)
			var ok bool
			if b, ok = liveValue(b, n.local, e); ok {
				b = appendPropName(b, n, false)
				found = true
				continue
			}
			b = b[:start]
		}
		missing = append(missing, n)
	}
	if found {
		b = append(b, `</D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat>`...)
	}
	if len(missing) > 0 {
		b = append(b, `<D:propstat><D:prop>`...)
		for _, n := range missing {
			b = appendPropName(b, n, true)
			b = appendPropName(b, n, false)
		}
		b = append(b, `</D:prop><D:status>HTTP/1.1 404 Not Found</D:status></D:propstat>`...)
	}
	return append(b, `</D:response>`...)
}
