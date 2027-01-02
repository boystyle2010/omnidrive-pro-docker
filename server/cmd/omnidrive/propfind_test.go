package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math/rand"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"golang.org/x/net/webdav"
)

// pfProp / pfStat / pfResp: a parsed multistatus, to compare the fast path with x/net/webdav.
type pfProp struct {
	XMLName xml.Name
	Inner   string `xml:",innerxml"`
}
type pfStat struct {
	Prop struct {
		Props []pfProp `xml:",any"`
	} `xml:"prop"`
	Status string `xml:"status"`
}
type pfResp struct {
	Href  string   `xml:"href"`
	Stats []pfStat `xml:"propstat"`
}
type pfMulti struct {
	XMLName xml.Name `xml:"DAV: multistatus"`
	Resps   []pfResp `xml:"response"`
}

func parseMulti(t *testing.T, body []byte) pfMulti {
	t.Helper()
	var m pfMulti
	if err := xml.Unmarshal(body, &m); err != nil {
		t.Fatalf("response is not XML: %v\n%s", err, body)
	}
	return m
}

// canon: the parsed answer with the property order inside each propstat sorted (x/net's allprop order is random).
func canon(m pfMulti) string {
	var b strings.Builder
	for _, r := range m.Resps {
		fmt.Fprintf(&b, "href %q\n", r.Href)
		for _, s := range r.Stats {
			var ps []string
			for _, p := range s.Prop.Props {
				ps = append(ps, fmt.Sprintf("  %q %q = %q", p.XMLName.Space, p.XMLName.Local, p.Inner))
			}
			if len(ps) == 0 && strings.Contains(s.Status, "200") && r.Href != "" {
				ps = append(ps, "  (no property)")
			}
			sort.Strings(ps)
			fmt.Fprintf(&b, " %s\n%s\n", s.Status, strings.Join(ps, "\n"))
		}
	}
	return b.String()
}

// propfindBoth runs one PROPFIND through the fast path and through x/net/webdav; fast says whether the fast path
// answered (false: it handed over, and must have written nothing).
func propfindBoth(t *testing.T, s *server, p, depth, body string) (fast bool, a, b *httptest.ResponseRecorder) {
	t.Helper()
	req := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("PROPFIND", "/", strings.NewReader(body))
		r.URL.Path = p
		r.Header.Set("Depth", depth)
		w := httptest.NewRecorder()
		s.serveDAV(w, r, p)
		return w
	}
	s.c.FastPropfind = false
	b = req()
	// the fast path on its own first, to know whether it answered
	r := httptest.NewRequest("PROPFIND", "/", strings.NewReader(body))
	r.Header.Set("Depth", depth)
	w := httptest.NewRecorder()
	s.c.FastPropfind = true
	full := filepath.Join(s.c.Root, filepath.FromSlash(p))
	fast = s.inShare(full) && s.fastPropfind(w, r, p, full)
	if !fast {
		if w.Body.Len() != 0 || len(w.Header()) != 0 {
			t.Fatalf("%s: handed over after writing", p)
		}
		if rest, _ := io.ReadAll(r.Body); string(rest) != body {
			t.Fatalf("%s: body not given back whole (%d of %d bytes)", p, len(rest), len(body))
		}
	}
	a = req()
	if fast && (a.Code != w.Code || !bytes.Equal(a.Body.Bytes(), w.Body.Bytes())) {
		t.Fatalf("%s: serveDAV did not answer through the fast path", p)
	}
	// the switch (-fast-propfind=false) sends everything to x/net
	s.c.FastPropfind = false
	r = httptest.NewRequest("PROPFIND", "/", strings.NewReader(body))
	r.Header.Set("Depth", depth)
	if s.fastPropfind(httptest.NewRecorder(), r, p, full) {
		t.Fatalf("%s: fast path used while switched off", p)
	}
	return fast, a, b
}

func checkSame(t *testing.T, what string, a, b *httptest.ResponseRecorder, exactBytes bool) {
	t.Helper()
	if a.Code != b.Code || a.Header().Get("Content-Type") != b.Header().Get("Content-Type") {
		t.Fatalf("%s: status %d %q, x/net %d %q", what, a.Code, a.Header().Get("Content-Type"), b.Code, b.Header().Get("Content-Type"))
	}
	if a.Code != 207 {
		if a.Body.String() != b.Body.String() {
			t.Fatalf("%s: body %q, x/net %q", what, a.Body, b.Body)
		}
		return
	}
	if exactBytes && !bytes.Equal(a.Body.Bytes(), b.Body.Bytes()) {
		t.Fatalf("%s: bytes differ\nfast:  %s\nx/net: %s", what, a.Body, b.Body)
	}
	ca, cb := canon(parseMulti(t, a.Body.Bytes())), canon(parseMulti(t, b.Body.Bytes()))
	if ca != cb {
		t.Fatalf("%s: answers differ\nfast:\n%s\nx/net:\n%s", what, ca, cb)
	}
}

var pfBodies = []struct {
	body  string
	exact bool // property order fixed in x/net too: the bytes must match
}{
	{"", false},
	{`<?xml version="1.0" encoding="utf-8"?><D:propfind xmlns:D="DAV:"><D:allprop/></D:propfind>`, false},
	{`<propfind xmlns="DAV:"><prop><getcontentlength/><getlastmodified/><resourcetype/><displayname/><getetag/><getcontenttype/><supportedlock/></prop></propfind>`, true},
	// Finder / iOS Files / rclone style lists, with names x/net does not know
	{`<?xml version="1.0"?><D:propfind xmlns:D="DAV:" xmlns:x="http://apple.com/ns" xmlns:oc="http://owncloud.org/ns">
	  <D:prop><D:getlastmodified/><D:getcontentlength/><D:creationdate/><D:checked-in/><D:executable/>
	  <D:resourcetype/><D:quota-available-bytes/><D:quota-used-bytes/><D:lockdiscovery/><D:getcontentlanguage/>
	  <x:x-apple-something/><oc:checksums/><oc:id/><plain xmlns=""/><D:getetag/></D:prop>
	</D:propfind>`, true},
	{`<D:propfind xmlns:D="DAV:"><!-- c --><D:prop><D:resourcetype/></D:prop></D:propfind>`, true},
	{`<D:propfind xmlns:D="DAV:"><D:prop><D:displayname/><D:displayname/><D:getetag/></D:prop></D:propfind>`, true},
}

// handed over to x/net (which answers or refuses them)
var pfOtherBodies = []string{
	`<D:propfind xmlns:D="DAV:"><D:propname/></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:allprop/><D:include><D:supportedlock/></D:include></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop/></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><D:getetag>x</D:getetag></D:prop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><D:getetag><D:x/></D:getetag></D:prop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><D:getetag/></D:prop></D:propfind>` + strings.Repeat(" ", maxPropfindBody),
	`<D:propfind xmlns:D="DAV:" a="1"><D:allprop/><D:prop><D:getetag/></D:prop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><D:getetag/></D:prop><D:prop><D:resourcetype/></D:prop></D:propfind>`,
	`<D:other xmlns:D="DAV:"><D:allprop/></D:other>`,
	`<x:propfind xmlns:x="urn:x" xmlns:D="DAV:"><D:allprop/></x:propfind>`,
	`<propfind xmlns:D="DAV:"><D:allprop/></propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:allprop/>`,
	`<D:propfind xmlns:D="DAV:"><D:allprop/></D:propfind`,
	`<D:propfind xmlns:D="DAV:"><D:prop><D:getetag/></D:prop></D:propfind><`,
	`<D:propfind xmlns:D="DAV:"><D:prop><D:getetag/></D:prop></x>`,
	`<D:propfind xmlns:D="DAV:"><D:allprop>x</D:allprop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><x:allprop xmlns:x="urn:x"/></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><n xmlns="urn:a&amp;b"/></D:prop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><n xmlns="urn:a&lt;b"/></D:prop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><n xmlns="urn:a&gt;b"/></D:prop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><n xmlns="urn:a&quot;b"/></D:prop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><n xmlns="urn:a'b"/></D:prop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><n xmlns="urn:a b"/></D:prop></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><n xmlns="urn:é"/></D:prop></D:propfind>`,
	`<propfind><prop><getetag/></prop></propfind>`,
	`<D:propfind xmlns:D="DAV:">`,
	`not xml`,
	`<D:propfind xmlns:D="DAV:"><D:allprop/></D:propfind><D:propfind xmlns:D="DAV:"><D:allprop/></D:propfind>`,
	`<D:propfind xmlns:D="DAV:"><D:prop><D:getetag/></D:prop>` + strings.Repeat(" ", maxPropfindBody) + `</D:propfind>`,
}

func pfServer(t *testing.T) (*server, string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{"root/ws/sub", "root/other/in", "outside/o", "ui"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s, err := newServer(config{Root: root, UIDir: filepath.Join(base, "ui")})
	if err != nil {
		t.Fatal(err)
	}
	return s, root, outside
}

// notUTC: the server's local time zone is not UTC (dates must still go out in GMT)
func notUTC(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("UTC+7", 7*3600)
	t.Cleanup(func() { time.Local = old })
}

func TestFastPropfindMatchesXNet(t *testing.T) {
	notUTC(t)
	s, root, outside := pfServer(t)
	ws := filepath.Join(root, "ws")
	mk := func(name, content string, mtime time.Time) {
		p := filepath.Join(ws, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, mtime, mtime)
	}
	t0 := time.Date(2024, 2, 29, 23, 59, 58, 123456789, time.UTC)
	names := []string{"a.txt", "noext", "UPPER.JPG", "photo.heic", "doc.PDF", "a&b<c>d\"e'f.md", "100% #1 ?q=1;x.txt",
		"tiếng Việt có dấu.docx", "R&D notes.txt", "AT&T", "x>y", "a<b", "<", "&", "'", "\"", "it's", `say "hi"`, "emoji 😀👍🏽.png", "tab\tname", "new\nline", "ctrl\x01\x1f.bin", "bad\xff\xfeutf8",
		"space at end ", " lead", "plus+comma,semi;colon:eq=.csv", "[brackets]{braces}.json", "back\\slash", "~tilde`grave^",
		"한국어.txt", "中文.txt", "العربية.txt", "zero.mp4", strings.Repeat("l", 250) + ".txt", "dot.in.name.tar.gz",
		".hidden", "._a.txt", ".DS_Store", uploadTemp + "123", "\u00a0nbsp", "\u202eright-to-left", "\ufeffbom"}
	for i, n := range names {
		mk(n, strings.Repeat("x", i*37), t0.Add(time.Duration(i)*time.Hour))
	}
	os.WriteFile(filepath.Join(ws, "sub", "inner.txt"), []byte("in"), 0o644)
	os.Mkdir(filepath.Join(ws, "folder & <ü>"), 0o755)
	os.Chtimes(filepath.Join(ws, "folder & <ü>"), time.Unix(0, 0), time.Unix(-86400*365, 5))
	os.Symlink(outside, filepath.Join(ws, "link-out"))                              // leaves the share: hidden
	os.Symlink(filepath.Join(outside, "o"), filepath.Join(ws, "link-out-file"))     // also
	os.Symlink(filepath.Join(root, "other"), filepath.Join(ws, "link-other-share")) // other share: hidden
	os.Symlink(filepath.Join(ws, "sub"), filepath.Join(ws, "link-in"))              // stays inside: listed
	os.Symlink("a.txt", filepath.Join(ws, "link-file-in"))                          // relative, inside
	os.Symlink(filepath.Join(root, "missing"), filepath.Join(ws, "dangling"))       // broken: hidden
	os.Symlink(outside, filepath.Join(root, "share-link"))                          // a share that is a link
	os.WriteFile(filepath.Join(root, "file-at-root.txt"), []byte("r"), 0o644)

	paths := []string{"/ws/", "/ws", "/", "/ws/sub/", "/ws/a.txt", "/ws/folder & <ü>/", "/ws/link-in/", "/share-link/",
		"/ws/missing/", "/ws/link-out/"}
	for _, dot := range []bool{false, true} {
		s.c.ShowDotfiles = dot
		for _, p := range paths {
			for i, bd := range pfBodies {
				fast, a, b := propfindBoth(t, s, p, "1", bd.body)
				what := fmt.Sprintf("dot=%v %s body %d", dot, p, i)
				wantFast := p != "/ws/missing/" && p != "/ws/link-out/"
				if fast != wantFast {
					t.Fatalf("%s: fast path used %v, want %v", what, fast, wantFast)
				}
				checkSame(t, what, a, b, bd.exact)
			}
		}
	}
	s.c.ShowDotfiles = false

	// The links that leave the share must not be listed
	_, a, _ := propfindBoth(t, s, "/ws/", "1", "")
	if c := canon(parseMulti(t, a.Body.Bytes())); !strings.Contains(c, `"getcontenttype" = "text/plain`) || !strings.Contains(c, `D:collection`) {
		t.Fatalf("the comparison does not see the properties:\n%s", c)
	}
	for _, hidden := range []string{"link-out", "link-other-share", "dangling", ".hidden", "._a.txt", "DS_Store", uploadTemp} {
		if strings.Contains(a.Body.String(), hidden+"<") || strings.Contains(a.Body.String(), "/ws/"+hidden) {
			t.Errorf("%s listed", hidden)
		}
	}
	if !strings.Contains(a.Body.String(), "/ws/link-in/") || !strings.Contains(a.Body.String(), "/ws/link-file-in<") {
		t.Error("links inside the share must be listed")
	}

	// Other bodies and Depth 0 go to x/net
	for i, bd := range pfOtherBodies {
		fast, a, b := propfindBoth(t, s, "/ws/", "1", bd)
		if fast {
			t.Fatalf("other body %d answered by the fast path", i)
		}
		checkSame(t, fmt.Sprintf("other body %d", i), a, b, false)
	}
	if fast, _, _ := propfindBoth(t, s, "/ws/", "0", ""); fast {
		t.Fatal("Depth 0 answered by the fast path")
	}
}

// Random names: every one listed by the fast path exactly as x/net lists it.
func TestFastPropfindRandomNames(t *testing.T) {
	notUTC(t)
	seed := time.Now().UnixNano()
	t.Logf("seed %d", seed)
	rng := rand.New(rand.NewSource(seed))
	pool := []rune("aZ09 ._-~!$&'()*+,;=:@%#?[]{}<>\"\\^`|\t\n\r\x01\x7fàéỹđƯ漢字😀\u00a0\u200b\u202e\ufeff\ufffd")
	s, root, _ := pfServer(t)
	ws := filepath.Join(root, "ws")
	rounds := 30
	if testing.Short() {
		rounds = 5
	}
	for round := 0; round < rounds; round++ {
		dir := filepath.Join(ws, fmt.Sprintf("r%d", round))
		os.Mkdir(dir, 0o755)
		for i := 0; i < 60; i++ {
			var b []byte
			for j, n := 0, 1+rng.Intn(20); j < n; j++ {
				if rng.Intn(15) == 0 {
					b = append(b, byte(0x80+rng.Intn(0x80))) // not UTF-8
				} else {
					b = utf8.AppendRune(b, pool[rng.Intn(len(pool))])
				}
			}
			name := strings.ReplaceAll(string(b), "/", "_")
			if name == "." || name == ".." {
				continue
			}
			p := filepath.Join(dir, name)
			if rng.Intn(4) == 0 {
				os.Mkdir(p, 0o755)
			} else {
				os.WriteFile(p, bytes.Repeat([]byte("x"), rng.Intn(5000)), 0o644)
			}
			mt := time.Unix(rng.Int63n(4e9)-1e9, rng.Int63n(1e9))
			os.Chtimes(p, mt, mt)
		}
		p := fmt.Sprintf("/ws/r%d/", round)
		for i, bd := range pfBodies {
			fast, a, b := propfindBoth(t, s, p, "1", bd.body)
			if !fast {
				t.Fatalf("%s: fast path not used", p)
			}
			checkSame(t, fmt.Sprintf("seed %d %s body %d", seed, p, i), a, b, bd.exact)
		}
	}
}

// Properties set by clients (PROPPATCH): one of them made the whole folder go to x/net, several times slower.
func TestFastPropfindDeadProps(t *testing.T) {
	s, root, _ := pfServer(t)
	ws := filepath.Join(root, "ws")
	for i := range 20 {
		os.WriteFile(filepath.Join(ws, fmt.Sprintf("f%d.txt", i)), []byte("x"), 0o644)
	}
	os.WriteFile(filepath.Join(ws, "R&D <ü>.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(ws, "sub", "in.txt"), []byte("x"), 0o644)
	set := func(p, prop string) {
		t.Helper()
		if w := do(s, "PROPPATCH", p, nil, `<D:propertyupdate xmlns:D="DAV:"><D:set><D:prop>`+prop+`</D:prop></D:set></D:propertyupdate>`); w.Code != 207 || !strings.Contains(w.Body.String(), "200 OK") {
			t.Fatalf("PROPPATCH %s: %d %s", p, w.Code, w.Body)
		}
	}
	set("/ws/", `<c xmlns="urn:t">the folder</c>`)
	set("/ws/f1.txt", `<c xmlns="urn:t">v &amp; &lt;w&gt;</c><Win32FileAttributes xmlns="urn:schemas-microsoft-com:">00000020</Win32FileAttributes>`)
	set("/ws/f2.txt", `<c xmlns="urn:t" xml:lang="vi">chữ</c><empty xmlns="urn:t"/><plain xmlns="">p</plain>`)
	set("/ws/f3.txt", `<D:mine>in DAV:</D:mine><x:t xmlns:x="urn:x"><x:a b="1">deep</x:a><y xmlns="urn:y"/></x:t>`)
	set("/ws/f4.txt", `<n xmlns="urn:a&amp;b &quot;q&quot; &lt;é&gt;'">odd namespace</n>`)
	set("/ws/R&D <ü>.txt", `<c xmlns="urn:t">name</c>`)
	set("/ws/sub/in.txt", `<c xmlns="urn:t">not in this folder</c>`)
	set("/", `<c xmlns="urn:t">root</c>`)
	bodies := append([]struct {
		body  string
		exact bool
	}{{`<propfind xmlns="DAV:"><prop><nothing/><c xmlns="urn:t"/><getetag/><x:t xmlns:x="urn:x"/><mine/><plain xmlns=""/><empty xmlns="urn:t"/><resourcetype/><Win32FileAttributes xmlns="urn:schemas-microsoft-com:"/></prop></propfind>`, true},
		{`<propfind xmlns="DAV:"><prop><c xmlns="urn:t"/></prop></propfind>`, true}}, pfBodies...)
	for _, p := range []string{"/ws/", "/ws", "/ws/f2.txt", "/ws/sub/", "/"} {
		for i, bd := range bodies {
			fast, a, b := propfindBoth(t, s, p, "1", bd.body)
			if !fast {
				t.Errorf("%s body %d: not the fast path", p, i)
			}
			checkSame(t, fmt.Sprintf("%s body %d", p, i), a, b, bd.exact)
			if p == "/ws/" && i < 2 && (strings.Count(a.Body.String(), `<c xmlns="urn:t"`) < 4 || strings.Contains(a.Body.String(), "not in this folder")) {
				t.Errorf("body %d: %s", i, a.Body)
			}
		}
	}
}

// One small request must not make an answer of gigabytes.
func TestPropfindLimits(t *testing.T) {
	s, root, _ := pfServer(t)
	for i := range 300 {
		os.WriteFile(filepath.Join(root, "ws", fmt.Sprintf("f%d.txt", i)), nil, 0o644)
	}
	s.props.m["/ws/f1.txt"] = map[xml.Name]webdav.Property{{Space: "u", Local: "c"}: {XMLName: xml.Name{Space: "u", Local: "c"}, InnerXML: bytes.Repeat([]byte("v"), 60000)}}
	wrap := func(x string) string { return `<D:propfind xmlns:D="DAV:"><D:prop>` + x + `</D:prop></D:propfind>` }
	var many, ok strings.Builder
	for i := range 201 {
		fmt.Fprintf(&many, "<D:p%d/>", i)
		if i < 200 {
			fmt.Fprintf(&ok, "<D:p%d/>", i)
		}
	}
	long := strings.Repeat("n", 9000)
	for _, c := range []struct {
		what, body string
		code       int
	}{
		{"201 names", wrap(many.String()), 413},
		{"200 names", wrap(ok.String()), 207},
		{"the same 3000 times", wrap(strings.Repeat("<D:supportedlock/>", 3000)), 413},
		{"the same 150 times", wrap(strings.Repeat("<D:supportedlock/>", 150)), 207},
		{"a large property 150 times", wrap(strings.Repeat(`<c xmlns="u"/>`, 150)), 207},
		{"two, mixed", wrap(strings.Repeat(`<c xmlns="u"/><D:getetag/>`, 60)), 207},
		{"a long name", wrap("<" + long + "/>"), 413},
		{"a long namespace", `<D:propfind xmlns:D="DAV:" xmlns:x="` + long + `"><D:prop><x:a/></D:prop></D:propfind>`, 413},
		{"a namespace of 100 bytes, 150 names", `<D:propfind xmlns:D="DAV:" xmlns:x="` + long[:100] + `"><D:prop>` + strings.ReplaceAll(ok.String(), "D:", "x:") + `</D:prop></D:propfind>`, 413},
		{"over 64 KiB", "<!--" + strings.Repeat(" ", 64<<10) + "-->" + wrap("<D:getetag/>"), 413},
		{"include, twice", `<D:propfind xmlns:D="DAV:"><D:allprop/><D:include><c xmlns="u"/><c xmlns="u"/></D:include></D:propfind>`, 207},
		{"prop twice, same name", `<D:propfind xmlns:D="DAV:"><D:prop><D:getetag/></D:prop><D:prop><D:getetag/></D:prop></D:propfind>`, 207},
		{"deep", strings.Repeat("<a>", 5000), 413},
	} {
		for _, depth := range []string{"0", "1"} {
			for _, p := range []string{"/ws/", "/ws/f1.txt"} {
				var a, b *httptest.ResponseRecorder
				for _, s.c.FastPropfind = range []bool{false, true} {
					a, b = do(s, "PROPFIND", p, map[string]string{"Depth": depth}, c.body), a
				}
				for _, w := range []*httptest.ResponseRecorder{a, b} {
					if w.Code != c.code || w.Body.Len() > 2_000_000 {
						t.Errorf("%s, Depth %s, %s: %d, %d bytes", c.what, depth, p, w.Code, w.Body.Len())
					}
				}
				checkSame(t, c.what, a, b, false)
				if n := strings.Count(a.Body.String(), "<D:supportedlock>"); n > strings.Count(a.Body.String(), "<D:response>") {
					t.Errorf("%s: answered several times", c.what)
				}
			}
		}
	}
}

// Asked for once or twice, a property gets the same answer, whatever it is called.
func TestPropfindTwice(t *testing.T) {
	s, root, _ := pfServer(t)
	os.WriteFile(filepath.Join(root, "ws/f.txt"), []byte("x"), 0o644)
	n := xml.Name{Space: "u", Local: "xmlns"}
	s.props.m["/ws/f.txt"] = map[xml.Name]webdav.Property{n: {XMLName: n, InnerXML: []byte("v")}}
	for _, name := range []string{`<p:xmlns xmlns:p="u"/>`, `<xmlns xmlns=""/>`, `<p:p xmlns:p="p"/>`, `<a xmlns=""/>`, `<a/>`, `<D:getetag/>`, `<D:xmlns/>`,
		`<xml:lang/>`, `<undeclared:a/>`, `<a xmlns="u"/>`, `<a xmlns="&amp;&quot;&#9;&lt;é"/>`, `<D:getetag>x</D:getetag>`, `<D:getetag ></D:getetag >`, `<a><b/></a>`, `<a:b:c xmlns="u"/>`, `<é xmlns="u"/>`} {
		for _, depth := range []string{"0", "1"} {
			for _, s.c.FastPropfind = range []bool{false, true} {
				ask := func(x string) *httptest.ResponseRecorder {
					return do(s, "PROPFIND", "/ws/f.txt", map[string]string{"Depth": depth}, `<D:propfind xmlns:D="DAV:"><D:prop>`+x+`</D:prop></D:propfind>`)
				}
				once, twice := ask(name), ask(name+name)
				if once.Code != twice.Code || once.Body.String() != twice.Body.String() {
					t.Errorf("%s Depth %s fast %v:\nonce  %d %s\ntwice %d %s", name, depth, s.c.FastPropfind, once.Code, once.Body, twice.Code, twice.Body)
				}
				if strings.Contains(name, "p:xmlns") && !strings.Contains(twice.Body.String(), ">v<") {
					t.Errorf("Depth %s fast %v: the property is not found: %s", depth, s.c.FastPropfind, twice.Body)
				}
			}
		}
	}
}

// The limits count what is written: a tab, a quote, a & take 5 bytes in the answer.
func TestPropfindEscapedSize(t *testing.T) {
	for _, x := range []string{"", "plain", "\t\n\r", `"'&<>`, "é漢😀", "a\xffb", "\x01", "\ufffd"} {
		var b bytes.Buffer
		xml.EscapeText(&b, []byte(x))
		if escapedLen(x) != b.Len() {
			t.Errorf("%q: %d, want %d", x, escapedLen(x), b.Len())
		}
	}
	s, root, _ := pfServer(t)
	for i := range 300 {
		os.WriteFile(filepath.Join(root, "ws", fmt.Sprintf("f%d.txt", i)), nil, 0o644)
	}
	for _, c := range []struct {
		ch   string
		n    int
		code int
	}{{"n", 8150, 207}, {"&#9;", 8150, 413}, {"&quot;", 8150, 413}, {"&amp;", 1700, 413}, {"&amp;", 1600, 207}, {"&lt;", 2040, 207}, {"&lt;", 2060, 413}} {
		body := `<D:propfind xmlns:D="DAV:"><D:prop><a xmlns="` + strings.Repeat(c.ch, c.n) + `"/></D:prop></D:propfind>`
		w := do(s, "PROPFIND", "/ws/", map[string]string{"Depth": "1"}, body)
		if w.Code != c.code || w.Body.Len() > 302*(maxPropfindText+400) {
			t.Errorf("%d x %s: %d, %d bytes", c.n, c.ch, w.Code, w.Body.Len())
		}
	}
}

func TestPropStoreLimits(t *testing.T) {
	s, _, _ := pfServer(t)
	set := func(p, x string) bool {
		t.Helper()
		w := do(s, "PROPPATCH", p, nil, `<D:propertyupdate xmlns:D="DAV:">`+x+`</D:propertyupdate>`)
		if w.Code != 207 {
			t.Fatalf("PROPPATCH: %d %.200s", w.Code, w.Body)
		}
		return strings.Contains(w.Body.String(), "200 OK")
	}
	many := func(n int, name string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, `<%s%d xmlns="u"/>`, name, i)
		}
		return "<D:set><D:prop>" + b.String() + "</D:prop></D:set>"
	}
	const rm = `<D:remove><D:prop><big xmlns="u"/></D:prop></D:remove>`
	// removing a large one does not make room for more than 200
	if !set("/ws/", `<D:set><D:prop><big xmlns="u">`+strings.Repeat("v", 60000)+`</big></D:prop></D:set>`) {
		t.Fatal("one large property refused")
	}
	if set("/ws/", rm+many(1000, "a")) || len(s.props.m["/ws"]) != 1 {
		t.Errorf("%d properties on one folder", len(s.props.m["/ws"]))
	}
	if !set("/ws/", rm+many(200, "a")) || len(s.props.m["/ws"]) != 200 {
		t.Errorf("200 refused: %d", len(s.props.m["/ws"]))
	}
	// over the limit since an older version: it can shrink and change, not grow
	for i := range 300 {
		n := xml.Name{Space: "u", Local: fmt.Sprintf("old%d", i)}
		s.props.m["/ws"][n] = webdav.Property{XMLName: n}
	}
	if !set("/ws/", `<D:remove><D:prop><old1 xmlns="u"/></D:prop></D:remove>`) || set("/ws/", many(1, "new")) || len(s.props.m["/ws"]) != 499 {
		t.Errorf("500 kept: %d", len(s.props.m["/ws"]))
	}
	// 256 KiB for one path, as the answer has them
	tabs := `<D:set><D:prop><a xmlns="` + strings.Repeat("&#9;", 60000) + `"/></D:prop></D:set>`
	if set("/ws/sub/", tabs) {
		t.Error("a namespace of 300 KB when written")
	}
	// the whole store: an allprop answer is not several times the limit
	defer func(n int) { maxStoreBytes = n }(maxStoreBytes)
	maxStoreBytes = 200_000
	s.props.m = map[string]map[xml.Name]webdav.Property{}
	for i := range 30 {
		set("/ws/sub/", fmt.Sprintf(`<D:set><D:prop><a%d xmlns="%s"/></D:prop></D:set>`, i, strings.Repeat("&#9;", 4000)))
	}
	w := do(s, "PROPFIND", "/ws/sub/", map[string]string{"Depth": "0"}, "")
	if n := len(s.props.m["/ws/sub"]); n == 0 || w.Body.Len() > maxStoreBytes+5000 {
		t.Errorf("%d properties, answer of %d bytes", n, w.Body.Len())
	}
}
