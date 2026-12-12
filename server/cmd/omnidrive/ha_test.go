package main

// Home Assistant add-on mode: Ingress port (ingress.go) + API -platform ha (api_ha.go), end to end: the real API
// on a test listener, the web server in front of it, a fake Supervisor.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSupervisor struct {
	mu   sync.Mutex
	reqs []string // "METHOD path auth body"
	fail bool
	soft bool // 200 with {"result": "error"}
	text bool // 502 with a plain text body
	srv  *httptest.Server
}

func newFakeSupervisor(t *testing.T) *fakeSupervisor {
	f := &fakeSupervisor{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.reqs = append(f.reqs, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(b))
		fail, soft, text := f.fail, f.soft, f.text
		f.mu.Unlock()
		if text {
			w.WriteHeader(502)
			io.WriteString(w, "Bad Gateway")
			return
		}
		if soft {
			io.WriteString(w, `{"result": "error", "message": "soft refusal"}`)
			return
		}
		if fail {
			w.WriteHeader(400)
			io.WriteString(w, `{"result": "error", "message": "bad option"}`)
			return
		}
		io.WriteString(w, `{"result": "ok", "data": {}}`)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeSupervisor) all() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reqs...)
}

type haEnv struct {
	s                  *server
	a                  *apiServer
	sup                *fakeSupervisor
	root, data, docs   string
	optsPath, usersPth string
}

const haOptions = `{
  "smb_enabled": false,
  "users": [
    {
      "username": "admin",
      "password": "",
      "role": "admin"
    },
    {
      "username": "bob",
      "password": ""
    }
  ],
  "shares": [
    {
      "name": "docs",
      "path": "DOCS",
      "read_only": false,
      "allowed_users": []
    }
  ]
}`

func haSetup(t *testing.T) *haEnv {
	t.Helper()
	e := &haEnv{root: t.TempDir(), data: t.TempDir()}
	e.docs = filepath.Join(t.TempDir(), "docs")
	os.MkdirAll(e.docs, 0o755)
	os.Symlink(e.docs, filepath.Join(e.root, "docs"))
	e.optsPath = filepath.Join(e.data, "options.json")
	e.usersPth = filepath.Join(e.data, "users.json")
	os.WriteFile(e.optsPath, []byte(strings.Replace(haOptions, "DOCS", e.docs, 1)), 0o600)
	users := []any{}
	for _, u := range [][3]string{{"admin", "adminpass1", "admin"}, {"bob", "bobpass11", "user"}} {
		o := newOmap()
		o.set("username", u[0])
		o.set("role", u[2])
		o.set("password_hash", makePwHash(u[1]))
		o.set("crypt_hash", "")
		users = append(users, o)
	}
	os.WriteFile(e.usersPth, pyDumpIndent2(users), 0o600)
	e.sup = newFakeSupervisor(t)
	c := apiConfig{Root: e.root, DataDir: e.data, ConfigPath: e.optsPath, MntDir: filepath.Join(e.data, "nomnt"),
		SMBConf: filepath.Join(e.data, "nosmb.sh"), LockRoot: true, RunAsRoot: true, Platform: "ha",
		SupervisorURL: e.sup.srv.URL}
	t.Setenv("INGRESS_TOKEN", "ingress-secret")
	t.Setenv("SUPERVISOR_TOKEN", "sup-token")
	if err := c.haDefaults(); err != nil {
		t.Fatal(err)
	}
	a, err := newAPIServer(c)
	if err != nil {
		t.Fatal(err)
	}
	e.a = a
	api := httptest.NewServer(a)
	t.Cleanup(api.Close)
	e.s, err = newServer(config{Root: e.root, UIDir: e.root, API: strings.TrimPrefix(api.URL, "http://"),
		IngressListen: ":0", IngressFrom: "192.0.2.1", IngressToken: "ingress-secret", LockRoot: true, FilesRate: 100})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// call sends a request to the Ingress port (from = remote IP) or, with from == "", to the main port.
func (e *haEnv) call(from, method, p string, hdr map[string]string, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, p, strings.NewReader(body))
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	if from == "" {
		r.RemoteAddr = "198.51.100.7:5000"
		e.s.ServeHTTP(w, r)
	} else {
		r.RemoteAddr = from + ":4000"
		e.s.ingressHandler().ServeHTTP(w, r)
	}
	return w
}

var csrf = map[string]string{"X-WPro-CSRF": "1", "Content-Type": "application/json"}

func jsonOf(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	m := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("not JSON (%d): %s", w.Code, w.Body.String())
	}
	return m
}

func basic(u, p string) map[string]string {
	return map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(u+":"+p))}
}

func TestIngressOnlyFromProxy(t *testing.T) {
	e := haSetup(t)
	for _, p := range []string{"/", "/__wpro_api/protocols", "/.fancyindex/x", "/s/abc"} {
		if w := e.call("192.0.2.9", "GET", p, nil, ""); w.Code != 403 {
			t.Errorf("%s from another IP: %d", p, w.Code)
		}
	}
	// a forwarded IP does not make a connection the proxy's
	if w := e.call("192.0.2.9", "GET", "/", map[string]string{"X-Forwarded-For": "192.0.2.1"}, ""); w.Code != 403 {
		t.Errorf("forwarded proxy IP: %d", w.Code)
	}
}

func TestIngressIsFirstAdmin(t *testing.T) {
	e := haSetup(t)
	w := e.call("192.0.2.1", "GET", "/__wpro_api/protocols", nil, "")
	m := jsonOf(t, w)
	if w.Code != 200 || m["default_user"] != "admin" || m["role"] != "admin" || m["platform"] != "ha" {
		t.Fatalf("protocols over Ingress: %d %v", w.Code, m)
	}
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Errorf("Cache-Control %q", w.Header().Get("Cache-Control"))
	}
	// first role "admin" wins over the first account
	os.WriteFile(e.usersPth, []byte(`[{"username": "zed", "role": "user", "password_hash": "x"}, {"username": "boss", "role": "admin", "password_hash": "x"}]`), 0o600)
	if u := e.a.ingressUser(); u != "boss" {
		t.Errorf("ingressUser = %q", u)
	}
	os.WriteFile(e.usersPth, []byte(`[{"username": "zed", "role": "user", "password_hash": "x"}]`), 0o600)
	if u := e.a.ingressUser(); u != "zed" {
		t.Errorf("ingressUser without admin = %q", u)
	}
}

func TestIngressHeaderNotForgeable(t *testing.T) {
	e := haSetup(t)
	forged := map[string]string{"X-WPro-Ingress": "ingress-secret", "Accept": "application/json"}
	// main port: the header is never passed on, so nothing is signed in
	if w := e.call("", "GET", "/__wpro_api/protocols", forged, ""); w.Code != 401 {
		t.Errorf("main port with the secret: %d %s", w.Code, w.Body.String())
	}
	if w := e.call("", "PROPFIND", "/docs/", map[string]string{"X-WPro-Ingress": "ingress-secret", "Depth": "1"}, ""); w.Code != 401 {
		t.Errorf("main port WebDAV with the secret: %d", w.Code)
	}
	// what the proxy sends on: secret only for Ingress API calls, a client's own header always removed
	for _, c := range []struct {
		ing  bool
		path string
		want string
	}{{false, "/__wpro_api/protocols", ""}, {true, "/__wpro_api/protocols", "ingress-secret"}, {true, "/s/tok", ""},
		{true, "/__wpro_api/../s/tok", ""}} {
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = c.path
		if c.ing {
			r = r.WithContext(contextWithIngress(r))
		}
		out := http.Header{"X-Wpro-Ingress": {"forged"}}
		e.s.ingressHeader(r, out)
		if got := out.Get("X-WPro-Ingress"); got != c.want {
			t.Errorf("ingress=%v %s: header %q, want %q", c.ing, c.path, got, c.want)
		}
	}
	// the API never takes a wrong or empty secret, and the Docker API never takes one
	for _, v := range []string{"", "ingress-secreT", "ingress-secret "} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-WPro-Ingress", v)
		if e.a.ingressOK(r) {
			t.Errorf("secret %q accepted", v)
		}
	}
	d := &apiServer{c: e.a.c}
	d.c.Platform = "docker"
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-WPro-Ingress", "ingress-secret")
	if d.ingressOK(r) {
		t.Error("Docker API took the Ingress secret")
	}
}

func TestIngressWebDAV(t *testing.T) {
	e := haSetup(t)
	w := e.call("192.0.2.1", "PUT", "/docs/a.txt", nil, "hello")
	if w.Code != 201 {
		t.Fatalf("PUT over Ingress: %d %s", w.Code, w.Body.String())
	}
	w = e.call("192.0.2.1", "GET", "/docs/a.txt", nil, "")
	if w.Code != 200 || w.Body.String() != "hello" || w.Header().Get("Cache-Control") != noStore {
		t.Errorf("GET: %d %q %q", w.Code, w.Body.String(), w.Header().Get("Cache-Control"))
	}
	w = e.call("192.0.2.1", "GET", "/docs/", nil, "")
	if w.Code != 200 || w.Header().Get("Cache-Control") != noStore {
		t.Errorf("listing: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
	if w := e.call("192.0.2.1", "PUT", "/b.txt", nil, "x"); w.Code != 403 {
		t.Errorf("root lock over Ingress: %d", w.Code)
	}
	// the main port still asks
	if w := e.call("", "GET", "/docs/a.txt", nil, ""); w.Code != 401 {
		t.Errorf("main port without sign-in: %d", w.Code)
	}
	if w := e.call("", "GET", "/docs/a.txt", basic("bob", "bobpass11"), ""); w.Code != 200 {
		t.Errorf("main port Basic auth from users.json: %d", w.Code)
	}
}

func TestIngressClientIP(t *testing.T) {
	e := haSetup(t)
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.1:1"
	r.Header.Set("X-Forwarded-For", "10.1.2.3")
	if ip := clientIP(e.s.withClientIP(r.WithContext(contextWithIngress(r)))); ip != "10.1.2.3" {
		t.Errorf("Ingress client IP %q", ip)
	}
	if ip := clientIP(e.s.withClientIP(r)); ip != "192.0.2.1" {
		t.Errorf("main port took X-Forwarded-For from an untrusted IP: %q", ip)
	}
}

func TestHAChangePassword(t *testing.T) {
	e := haSetup(t)
	before, _ := os.ReadFile(e.optsPath)
	w := e.call("192.0.2.1", "POST", "/__wpro_api/change_password", csrf, `{"user": "bob", "old": "bobpass11", "new": "bobpass22"}`)
	m := jsonOf(t, w)
	if w.Code != 200 || m["ok"] != true || m["needs_restart"] != false {
		t.Fatalf("change_password: %d %v", w.Code, m)
	}
	after, _ := os.ReadFile(e.optsPath)
	if !bytes.Equal(before, after) {
		t.Error("options.json was written")
	}
	if !e.a.verifyCredentials("bob", "bobpass22") || e.a.verifyCredentials("bob", "bobpass11") {
		t.Error("new password not in users.json")
	}
	if !e.a.verifyCredentials("admin", "adminpass1") {
		t.Error("admin password changed")
	}
	// wrong current password: the add-on hint
	w = e.call("192.0.2.1", "POST", "/__wpro_api/change_password", csrf, `{"old": "nope-nope", "new": "adminpass2"}`)
	if m := jsonOf(t, w); w.Code != 403 || !strings.HasPrefix(m["error"].(string), "Current password is wrong. If you just typed") {
		t.Errorf("wrong password: %d %v", w.Code, m)
	}
	// a non-admin (Basic auth) cannot pick another account
	w = e.call("", "POST", "/__wpro_api/change_password", merge(csrf, basic("bob", "bobpass22")), `{"user": "admin", "old": "bobpass22", "new": "bobpass33"}`)
	if w.Code != 200 || !e.a.verifyCredentials("bob", "bobpass33") || !e.a.verifyCredentials("admin", "adminpass1") {
		t.Errorf("bob changed %d: admin password touched?", w.Code)
	}
	// an admin signed in with a password (not Ingress) changes only their own
	w = e.call("", "POST", "/__wpro_api/change_password", merge(csrf, basic("admin", "adminpass1")), `{"user": "bob", "old": "adminpass1", "new": "adminpass9"}`)
	if w.Code != 200 || !e.a.verifyCredentials("admin", "adminpass9") || !e.a.verifyCredentials("bob", "bobpass33") {
		t.Errorf("admin Basic auth with user=bob: %d %s", w.Code, w.Body.String())
	}
	w = e.call("192.0.2.1", "POST", "/__wpro_api/change_password", csrf, `{"old": "adminpass9", "new": "adminpass1"}`)
	if w.Code != 200 {
		t.Fatalf("change back: %d %s", w.Code, w.Body.String())
	}
	// the configuration still holds the default password, not emptied at start -> needs_restart
	os.WriteFile(e.optsPath, bytes.Replace(after, []byte(`"username": "admin",
      "password": ""`), []byte(`"username": "admin",
      "password": "changeme_strong_password"`), 1), 0o600)
	w = e.call("192.0.2.1", "POST", "/__wpro_api/change_password", csrf, `{"old": "adminpass1", "new": "adminpass2"}`)
	if m := jsonOf(t, w); w.Code != 200 || m["needs_restart"] != true {
		t.Errorf("needs_restart: %d %v", w.Code, m)
	}
	// any other password left in the configuration: applied only if it changed (cfg_fp), no restart needed
	os.WriteFile(e.optsPath, bytes.Replace(after, []byte(`"username": "admin",
      "password": ""`), []byte(`"username": "admin",
      "password": "other-pass1"`), 1), 0o600)
	w = e.call("192.0.2.1", "POST", "/__wpro_api/change_password", csrf, `{"old": "adminpass2", "new": "adminpass4"}`)
	if m := jsonOf(t, w); w.Code != 200 || m["needs_restart"] != false {
		t.Errorf("needs_restart with another password: %d %v", w.Code, m)
	}
	os.WriteFile(e.optsPath, bytes.Replace(after, []byte(`"username": "admin",
      "password": ""`), []byte(`"username": "admin",
      "password": "changeme_strong_password"`), 1), 0o600)
	w = e.call("192.0.2.1", "POST", "/__wpro_api/change_password", csrf, `{"old": "adminpass4", "new": "adminpass2"}`)
	if w.Code != 200 {
		t.Fatalf("change back: %d", w.Code)
	}
	os.WriteFile(filepath.Join(e.data, "cleared_users.json"), []byte(`["admin"]`), 0o600)
	w = e.call("192.0.2.1", "POST", "/__wpro_api/change_password", csrf, `{"old": "adminpass2", "new": "adminpass3"}`)
	if m := jsonOf(t, w); w.Code != 200 || m["needs_restart"] != false {
		t.Errorf("needs_restart after clearing: %d %v", w.Code, m)
	}
}

func merge(a, b map[string]string) map[string]string {
	o := map[string]string{}
	for k, v := range a {
		o[k] = v
	}
	for k, v := range b {
		o[k] = v
	}
	return o
}

func TestHARestartAddon(t *testing.T) {
	e := haSetup(t)
	if w := e.call("", "POST", "/__wpro_api/restart_addon", merge(csrf, basic("bob", "bobpass11")), `{}`); w.Code != 403 {
		t.Errorf("restart by a user: %d", w.Code)
	}
	w := e.call("192.0.2.1", "POST", "/__wpro_api/restart_addon", csrf, `{}`)
	if m := jsonOf(t, w); w.Code != 200 || m["ok"] != true {
		t.Fatalf("restart_addon: %d %v", w.Code, m)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(e.sup.all()) == 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if got := e.sup.all(); len(got) != 1 || got[0] != "POST /addons/self/restart Bearer sup-token " {
		t.Errorf("Supervisor calls: %q", got)
	}
}

func TestHASharedFolders(t *testing.T) {
	e := haSetup(t)
	// Basic auth (a file app) may not; Ingress may
	if w := e.call("", "GET", "/__wpro_api/share_folders", basic("admin", "adminpass1"), ""); w.Code != 401 {
		t.Errorf("share_folders with Basic auth: %d", w.Code)
	}
	w := e.call("192.0.2.1", "POST", "/__wpro_api/share_folders", csrf, `{"name": "docs", "enabled": true, "read_only": true}`)
	if m := jsonOf(t, w); w.Code != 200 || m["ok"] != true {
		t.Fatalf("share_folders: %d %v", w.Code, m)
	}
	got := e.sup.all()
	if len(got) != 1 || !strings.HasPrefix(got[0], "POST /addons/self/options Bearer sup-token ") {
		t.Fatalf("Supervisor calls: %q", got)
	}
	var sent struct {
		Options struct {
			SMB    bool `json:"smb_enabled"`
			Users  []map[string]any
			Shares []map[string]any
		}
	}
	body := strings.SplitN(got[0], " ", 5)[4]
	if err := json.Unmarshal([]byte(body), &sent); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "password_hash") || len(sent.Options.Users) != 2 || sent.Options.Users[0]["password"] != "" {
		t.Errorf("users sent to the Supervisor: %s", body)
	}
	if len(sent.Options.Shares) != 1 || sent.Options.Shares[0]["read_only"] != true {
		t.Errorf("shares sent: %v", sent.Options.Shares)
	}
	if b, _ := os.ReadFile(e.optsPath); !strings.Contains(string(b), `"read_only": true`) || strings.Contains(string(b), "password_hash") {
		t.Errorf("options.json after the change: %s", b)
	}
	if w := e.call("192.0.2.1", "PUT", "/docs/c.txt", nil, "x"); w.Code != 403 {
		t.Errorf("PUT into a read-only share: %d", w.Code)
	}
	// Home Assistant refuses: nothing changes here
	e.sup.mu.Lock()
	e.sup.fail = true
	e.sup.mu.Unlock()
	before, _ := os.ReadFile(e.optsPath)
	w = e.call("192.0.2.1", "POST", "/__wpro_api/share_folders", csrf, `{"name": "docs", "enabled": false}`)
	if m := jsonOf(t, w); w.Code != 400 || !strings.Contains(m["error"].(string), "bad option") {
		t.Errorf("refused change: %d %v", w.Code, m)
	}
	if after, _ := os.ReadFile(e.optsPath); !bytes.Equal(before, after) {
		t.Error("options.json written although the Supervisor refused")
	}
	e.sup.mu.Lock()
	e.sup.fail, e.sup.text = false, true
	e.sup.mu.Unlock()
	w = e.call("192.0.2.1", "POST", "/__wpro_api/share_folders", csrf, `{"name": "docs", "enabled": false}`)
	if m := jsonOf(t, w); w.Code != 400 || !strings.Contains(m["error"].(string), "Bad Gateway") {
		t.Errorf("refused change (502 text): %d %v", w.Code, m)
	}
	e.sup.mu.Lock()
	e.sup.text, e.sup.soft = false, true
	e.sup.mu.Unlock()
	w = e.call("192.0.2.1", "POST", "/__wpro_api/share_folders", csrf, `{"name": "docs", "enabled": false}`)
	if m := jsonOf(t, w); w.Code != 400 || !strings.Contains(m["error"].(string), "soft refusal") {
		t.Errorf("refused change (200 + error): %d %v", w.Code, m)
	}
	if after, _ := os.ReadFile(e.optsPath); !bytes.Equal(before, after) {
		t.Error("options.json written although the Supervisor answered an error")
	}
}

// Ingress may only pick another account for an admin (users.json without any admin)
func TestIngressNonAdminCannotPickUser(t *testing.T) {
	e := haSetup(t)
	os.WriteFile(e.usersPth, []byte(`[{"username": "zed", "role": "user", "password_hash": "`+makePwHash("zedpass11")+`"}, {"username": "bob", "role": "user", "password_hash": "`+makePwHash("bobpass11")+`"}]`), 0o600)
	w := e.call("192.0.2.1", "POST", "/__wpro_api/change_password", csrf, `{"user": "bob", "old": "zedpass11", "new": "zedpass22"}`)
	if w.Code != 200 || !e.a.verifyCredentials("zed", "zedpass22") || !e.a.verifyCredentials("bob", "bobpass11") {
		t.Errorf("non-admin Ingress user picked another account: %d %s", w.Code, w.Body.String())
	}
}

// Ingress API calls have no rate limit (the main port allows 20 r/s, burst 15, on sign-in)
func TestIngressNoRateLimit(t *testing.T) {
	e := haSetup(t)
	for i := 0; i < 40; i++ {
		if w := e.call("192.0.2.1", "GET", "/__wpro_api/v1/info", nil, ""); w.Code == 429 || w.Code == 503 {
			t.Fatalf("Ingress request %d: %d", i, w.Code)
		}
	}
	limited := false
	for i := 0; i < 40; i++ {
		if w := e.call("", "POST", "/__wpro_api/login", csrf, `{}`); w.Code == 503 {
			limited = true
		}
	}
	if !limited {
		t.Error("main port sign-in not limited (test broken?)")
	}
}

// The Docker API answers as before: no platform, no needs_restart, no restart_addon
func TestDockerHasNoHAFields(t *testing.T) {
	e := haSetup(t)
	users, _ := os.ReadFile(e.usersPth)
	opts, _ := os.ReadFile(e.optsPath)
	m := map[string]any{}
	json.Unmarshal(opts, &m)
	var ul any
	json.Unmarshal(users, &ul)
	m["users"] = ul
	b, _ := json.Marshal(m)
	os.WriteFile(e.optsPath, b, 0o600)
	e.a.c.Platform, e.a.c.UsersFile = "docker", ""
	w := e.call("", "GET", "/__wpro_api/protocols", basic("admin", "adminpass1"), "")
	if m := jsonOf(t, w); w.Code != 200 || m["platform"] != nil {
		t.Errorf("Docker protocols: %d %v", w.Code, m)
	}
	w = e.call("", "POST", "/__wpro_api/change_password", merge(csrf, basic("admin", "adminpass1")), `{"old": "adminpass1", "new": "adminpass2"}`)
	if m := jsonOf(t, w); w.Code != 200 || m["needs_restart"] != nil {
		t.Errorf("Docker change_password: %d %v", w.Code, m)
	}
	w = e.call("", "POST", "/__wpro_api/restart_addon", merge(csrf, basic("admin", "adminpass2")), `{}`)
	if w.Code != 400 || len(e.sup.all()) != 0 {
		t.Errorf("Docker restart_addon: %d %v", w.Code, e.sup.all())
	}
}
