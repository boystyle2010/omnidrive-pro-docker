package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// tokenAPI: an API server with a share, host_system mounted, an admin's token and a web session.
func tokenAPI(t *testing.T) (call func(path string, h ...string) *httptest.ResponseRecorder, a *apiServer, token, cookie string) {
	t.Helper()
	a = limitsAPI(t)
	host := filepath.Join(filepath.Dir(a.c.Root), "host")
	a.c.HostRoot = host
	put(t, host, "etc/passwd=root", "wall.jpg=hostpic", "sub/x.png=1")
	store := filepath.Join(filepath.Dir(a.c.Root), "store")
	put(t, store, "pic.jpg="+strings.Repeat("p", 300000), "note.txt=1")
	os.Symlink(host, filepath.Join(a.c.Root, "host_system"))
	os.Symlink(store, filepath.Join(a.c.Root, "media"))
	os.Symlink(host+"/wall.jpg", filepath.Join(store, "out.jpg"))
	os.WriteFile(a.c.ConfigPath, fmt.Appendf(nil, `{"users":[{"username":"bob","role":"admin","password":"first-pw"}],"shares":[{"name":"media","path":%q}]}`, store), 0o600)
	call = func(path string, h ...string) *httptest.ResponseRecorder {
		method, body := "GET", ""
		if p, b, ok := strings.Cut(path, " "); ok {
			method, path, body = "POST", p, b
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-WPro-CSRF", "1")
		r.Header.Set("Content-Length", fmt.Sprint(len(body)))
		for i := 0; i < len(h); i += 2 {
			r.Header.Set(h[i], h[i+1])
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	w := call(`/__wpro_api/login {"username":"bob","password":"first-pw"}`)
	cookie, _, _ = strings.Cut(w.Header().Get("Set-Cookie"), ";")
	w = call(`/__wpro_api/token_create {"name":"t"}`, "Cookie", cookie)
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	if token, _ = m["token"].(string); token == "" {
		t.Fatalf("token: %d %s", w.Code, w.Body)
	}
	return call, a, "Bearer " + token, cookie
}

func TestTokenNoHostSystem(t *testing.T) {
	call, _, token, cookie := tokenAPI(t)
	for _, p := range []string{"list?path=/host_system", "list?path=/host_system/etc", "list?path=//host_system/", "list?path=/media/../host_system",
		"list?path=%252Fhost_system", "list?path=/%2568ost_system", "image?path=/host_system/wall.jpg", "image?path=/media/../host_system/wall.jpg",
		"image?path=/media/out.jpg"} {
		w := call("/__wpro_api/v1/"+p, "Authorization", token)
		if w.Code == 200 || strings.Contains(w.Body.String(), "passwd") || strings.Contains(w.Body.String(), "hostpic") {
			t.Errorf("token reads %s: %d %.80s", p, w.Code, w.Body)
		}
	}
	for _, p := range []string{"info", "list?path=/"} {
		if w := call("/__wpro_api/v1/"+p, "Authorization", token); w.Code != 200 || strings.Contains(w.Body.String(), "host_system") || !strings.Contains(w.Body.String(), "media") {
			t.Errorf("%s: %d %s", p, w.Code, w.Body)
		}
	}
	if w := call("/__wpro_api/v1/list?path=/media", "Authorization", token); w.Code != 200 || !strings.Contains(w.Body.String(), "note.txt") {
		t.Errorf("list: %d %s", w.Code, w.Body)
	}
	w := call("/__wpro_api/v1/image?path=/media/pic.jpg", "Authorization", token)
	if w.Code != 200 || w.Body.Len() != 300000 || w.Header().Get("Content-Length") != "300000" || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("image: %d, %d bytes, %v", w.Code, w.Body.Len(), w.Header())
	}
	// signed in on the web: as before
	if w := call("/__wpro_api/v1/list?path=/host_system", "Cookie", cookie); w.Code != 200 || !strings.Contains(w.Body.String(), "etc") {
		t.Errorf("admin session: %d %s", w.Code, w.Body)
	}
}

func TestOpenImage(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(d+"/big", nil, 0o600)
	os.Truncate(d+"/big", maxImage+1)
	syscall.Mkfifo(d+"/pipe", 0o600)
	done := make(chan bool)
	go func() {
		for _, n := range []string{"/big", "/pipe", ""} {
			if f, err := openImage(d + n); err == nil {
				f.Close()
				t.Errorf("%q opened", n)
			}
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("waits for the pipe")
	}
}

// The token of a share link opens it: no log may hold it.
func TestLogsHideShareToken(t *testing.T) {
	const tok = "AbCdEf0123456789_-xYz9"
	audit, err := os.Create(filepath.Join(t.TempDir(), "audit"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	buf := bufio.NewWriter(&out)
	s := &server{logOut: buf, audit: audit}
	for _, p := range []string{"/s/" + tok, "/s/" + tok + "/", "//s/" + tok, "/%73/" + tok, "/s/%41" + tok[1:], "/x/../s/" + tok + "?a=" + tok, "/s/" + tok + "/more",
		"/s/x/../../../s/" + tok, "/./s//" + tok} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RequestURI = p
		r.URL, _ = r.URL.Parse("http://h" + p)
		r.URL.Path = strings.NewReplacer("%73", "s", "%41", "A").Replace(strings.SplitN(p, "?", 2)[0])
		for _, ref := range []string{"", "https://h/s/" + tok, "https://h/api/hassio_ingress/abc/s/" + tok + "/?x=" + tok, "https://h/%73/%41" + tok[1:]} {
			r.Header.Set("Referer", ref)
			out.Reset()
			s.logRequest(r, &recorder{status: 200}, "", time.Now())
			buf.Flush()
			if l := out.String(); strings.Contains(l, tok[1:]) {
				t.Errorf("access log: %s", l)
			}
		}
	}
	b, _ := os.ReadFile(audit.Name())
	if strings.Contains(string(b), tok[1:]) || !strings.Contains(string(b), "/s/AbCdEf***") {
		t.Errorf("audit log:\n%s", b)
	}
	// everything else is logged as it came
	r := httptest.NewRequest("GET", "/media/s/"+tok+"/a%20b?x=1", nil)
	r.Header.Set("Referer", "https://h/media/")
	out.Reset()
	s.logRequest(r, &recorder{status: 200}, "bob", time.Now())
	buf.Flush()
	if l := out.String(); !strings.Contains(l, "GET /media/s/"+tok+"/a%20b?x=1 HTTP/1.1") || !strings.Contains(l, `"https://h/media/"`) {
		t.Errorf("changed: %s", l)
	}
}

func TestAuditHidesShareToken(t *testing.T) {
	call, a, _, cookie := tokenAPI(t)
	w := call(`/__wpro_api/share {"path":"/media/note.txt","ttl":3600}`, "Cookie", cookie)
	var m map[string]any
	json.Unmarshal(w.Body.Bytes(), &m)
	tok, _ := m["token"].(string)
	if tok == "" {
		t.Fatalf("share: %d %s", w.Code, w.Body)
	}
	f, _ := os.OpenFile(a.auditFile(), os.O_APPEND|os.O_WRONLY, 0) // a line an older version wrote
	fmt.Fprintf(f, `{"time":"2026-12-01T00:00:00Z","user":"","ip":"","method":"GET","path":"/s/%s","status":200}`+"\n", tok)
	fmt.Fprintf(f, `{"time":"2026-12-01T00:00:00Z","user":"bob","ip":"","method":"SHARE_REVOKE","path":"%s","status":200}`+"\n", tok)
	f.Close()
	if w := call("/s/" + tok); w.Code != http.StatusOK {
		t.Errorf("link: %d", w.Code)
	}
	call(`/__wpro_api/share {"action":"revoke","token":"`+tok+`"}`, "Cookie", cookie)
	l := call("/__wpro_api/audit", "Cookie", cookie).Body.String()
	if strings.Contains(l, tok) || strings.Count(l, "/s/"+tok[:6]+"***") != 3 {
		t.Errorf("%s\n%s", tok, l)
	}
	if b, _ := os.ReadFile(a.auditFile()); strings.Count(string(b), tok) != 2 { // only the old lines
		t.Errorf("%s", b)
	}
	if w := call("/s/" + tok); w.Code != 404 {
		t.Errorf("revoked link: %d", w.Code)
	}
}

// The API is down, or fails: the error lines have the path of the link too.
func TestErrorLogHidesShareToken(t *testing.T) {
	const tok = "AbCdEf0123456789_-xYz9"
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	s, err := newServer(config{Root: t.TempDir(), UIDir: t.TempDir(), API: "127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/s/" + tok, "/x/../s/" + tok, "//s/" + tok, "/./s//" + tok, "/%73/" + tok} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "http://h"+p, nil))
		if w.Code != http.StatusBadGateway {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	if l := out.String(); strings.Contains(l, tok[6:]) || strings.Count(l, "api: GET /s/AbCdEf***") != 5 {
		t.Errorf("%s", l)
	}
	if p := logPath("/media/x/../a"); p != "/media/x/../a" {
		t.Error(p)
	}
}
