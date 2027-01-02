package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/webdav"
)

// blockWrites: saving name fails (also for root), as on a full or read-only disk.
func blockWrites(t *testing.T, name string) (free func()) {
	t.Helper()
	if err := os.Mkdir(name+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	return func() { os.Remove(name + ".tmp") }
}

func damagedCopies(t *testing.T, name string) []string {
	t.Helper()
	m, _ := filepath.Glob(name + ".damaged-*")
	return m
}

func fewRounds(t *testing.T) {
	old := pwRounds
	pwRounds = 1000
	t.Cleanup(func() { pwRounds = old })
}

// restart: the API again, from what is on the disk.
func restart(t *testing.T, a *apiServer) *apiServer {
	t.Helper()
	b, err := newAPIServer(a.c)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func stateAPI(t *testing.T) *apiServer {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "www/docs"), 0o755)
	os.WriteFile(filepath.Join(dir, "www/docs/f.txt"), []byte("hello"), 0o644)
	cfg := filepath.Join(dir, "options.json")
	os.WriteFile(cfg, []byte(`{"users":[{"username":"boss","role":"admin","password":"boss-pass-1"},{"username":"bob","role":"user","password":"bob-pass-11"}],"shares":[{"name":"docs","path":"`+filepath.Join(dir, "www/docs")+`","allowed_users":[]}]}`), 0o600)
	a, err := newAPIServer(apiConfig{Root: filepath.Join(dir, "www"), DataDir: filepath.Join(dir, "data"), ConfigPath: cfg, RunAsRoot: true, ShareZipMax: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (a *apiServer) ask(t *testing.T, cookie, method, route, body string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(method, "/__wpro_api/"+route, strings.NewReader(body))
	r.Header.Set("Cookie", "wpro_sess="+cookie)
	r.Header.Set("Content-Length", fmt.Sprint(len(body)))
	r.Header.Set("X-WPro-CSRF", "1")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	m := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return w.Code, m
}

func (a *apiServer) login(t *testing.T, user string) string {
	t.Helper()
	return a.createSession(user, 3600, "192.0.2.1", "UA", "")
}

func (a *apiServer) who(cookie string) string { u, _ := a.verifySession(cookie, "192.0.2.1"); return u }

// A revocation is "done" only when it is on the disk.
func TestRevokeNotSaved(t *testing.T) {
	type env struct {
		a    *apiServer
		me   string // cookie of the admin who revokes
		bob  string
		tok  string
		id   string
		link string
	}
	sid := func(c string) string { return c[:strings.LastIndexByte(c, '.')] }
	for _, c := range []struct {
		what, file, route string
		body              func(e env) string
		alive             func(a *apiServer, e env) bool
		memory            bool // ended at once in memory, though not saved
	}{
		{"session", "sessions.json", "session_revoke", func(e env) string { return `{"sid":"` + sid(e.bob) + `"}` }, func(a *apiServer, e env) bool { return a.who(e.bob) != "" }, true},
		{"other sessions", "sessions.json", "session_revoke", func(e env) string { return `{"all_others":true}` }, func(a *apiServer, e env) bool { return a.who(e.bob) != "" }, true},
		{"sign-out", "sessions.json", "logout", func(e env) string { return `{}` }, func(a *apiServer, e env) bool { return a.who(e.me) != "" }, true},
		{"new key", "sessions.json", "session_revoke", func(e env) string { return `{"rotate":true}` }, func(a *apiServer, e env) bool { return a.who(e.bob) != "" }, true},
		{"new key, key not saved", "session.secret", "session_revoke", func(e env) string { return `{"rotate":true}` }, func(a *apiServer, e env) bool { return a.who(e.bob) != "" }, true},
		{"token", "api_tokens.json", "token_delete", func(e env) string { return `{"id":"` + e.id + `"}` }, func(a *apiServer, e env) bool { return a.tokenLookup(e.tok, "192.0.2.2") != "" }, false},
		{"link", "shares.json", "share", func(e env) string { return `{"action":"revoke","token":"` + e.link + `"}` }, func(a *apiServer, e env) bool { s, _ := a.loadShares(); return s.m[e.link] != nil }, false},
	} {
		for _, blocked := range []bool{true, false} {
			a := stateAPI(t)
			e := env{a: a, me: a.login(t, "boss"), bob: a.login(t, "bob")}
			tok, item, err := a.tokenCreate("boss", "x")
			if err != nil {
				t.Fatal(err)
			}
			e.tok, e.id = tok, item.ID
			code, m := a.ask(t, e.me, "POST", "share", `{"path":"/docs/f.txt"}`)
			if code != 200 {
				t.Fatalf("share: %d %v", code, m)
			}
			e.link = m["token"].(string)
			if !c.alive(restart(t, a), e) {
				t.Fatalf("%s: not there before", c.what)
			}
			file := filepath.Join(a.c.DataDir, c.file)
			if c.what == "link" {
				file = a.sharesFile()
			}
			free := func() {}
			if blocked {
				free = blockWrites(t, file)
			}
			code, m = a.ask(t, e.me, "POST", c.route, c.body(e))
			if !blocked {
				if code != 200 || m["ok"] != true || c.alive(a, e) || c.alive(restart(t, a), e) {
					t.Errorf("%s: %d %v, alive %v", c.what, code, m, c.alive(a, e))
				}
				continue
			}
			msg, _ := m["error"].(string)
			if code != 500 || m["ok"] != false || !strings.Contains(msg, "could not be saved") || strings.Contains(msg, a.c.DataDir) {
				t.Errorf("%s not saved: %d %v", c.what, code, m)
			}
			if c.alive(a, e) == c.memory {
				t.Errorf("%s not saved: alive %v", c.what, c.alive(a, e))
			}
			if c.memory { // saved as soon as the disk works again
				free()
				a.saveAgain()
				if c.alive(restart(t, a), e) {
					t.Errorf("%s: back after a restart", c.what)
				}
			}
		}
	}
}

func TestCreateNotSaved(t *testing.T) {
	a := stateAPI(t)
	me := a.login(t, "boss")
	for _, c := range [][3]string{{a.tokensFile(), "token_create", `{"name":"x"}`}, {a.sharesFile(), "share", `{"path":"/docs/f.txt"}`}, {a.homeosFile(), "homeos_link_create", `{}`}} {
		free := blockWrites(t, c[0])
		if code, m := a.ask(t, me, "POST", c[1], c[2]); code != 500 || m["ok"] != false || m["token"] != nil || m["code"] != nil {
			t.Errorf("%s: %d %v", c[1], code, m)
		}
		free()
		if code, m := a.ask(t, me, "POST", c[1], c[2]); code != 200 || m["ok"] != true {
			t.Errorf("%s: %d %v", c[1], code, m)
		}
	}
	// the code from Home OS: turning it off
	os.Remove(a.homeosFile())
	os.MkdirAll(filepath.Join(a.homeosFile(), "x"), 0o700) // cannot be removed
	if code, m := a.ask(t, me, "POST", "homeos_link_off", `{}`); code != 500 || m["ok"] != false {
		t.Errorf("homeos_link_off: %d %v", code, m)
	}
}

// A link for one download does not work for ever because its use cannot be counted.
func TestLimitedLinkNotCounted(t *testing.T) {
	a := stateAPI(t)
	me := a.login(t, "boss")
	_, m1 := a.ask(t, me, "POST", "share", `{"path":"/docs/f.txt","max_uses":1}`)
	_, m2 := a.ask(t, me, "POST", "share", `{"path":"/docs/f.txt"}`)
	free := blockWrites(t, a.sharesFile())
	if a.consumeShareUse(m1["token"].(string)) {
		t.Error("a use that is not counted")
	}
	if !a.consumeShareUse(m2["token"].(string)) {
		t.Error("a link without a limit must work")
	}
	free()
	if !a.consumeShareUse(m1["token"].(string)) || a.consumeShareUse(m1["token"].(string)) {
		t.Error("one use")
	}
}

var damagedContents = map[string]string{"empty": "", "zeros": strings.Repeat("\x00", 200), "cut": `{"a": {"user": "bo`, "another shape": `"text"`}

// A damaged file is kept aside, never written over; what it allowed is closed; the log says it.
func TestDamagedState(t *testing.T) {
	for what, content := range damagedContents {
		a := stateAPI(t)
		me := a.login(t, "boss")
		tok, _, _ := a.tokenCreate("boss", "x")
		code, _ := a.homeosCreate("boss")
		_, m := a.ask(t, me, "POST", "share", `{"path":"/docs/f.txt"}`)
		for _, f := range []string{a.tokensFile(), a.sharesFile(), a.homeosFile(), a.sessionsFile(), filepath.Join(a.c.DataDir, "known_devices.json")} {
			if err := os.WriteFile(f, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if s, _ := a.loadShares(); a.tokenLookup(tok, "192.0.2.2") != "" || s.m[m["token"].(string)] != nil {
			t.Errorf("%s: token or link works", what)
		}
		if acc, why := a.homeosTicketCheck("v1.e30.e30"); acc != "" || why != "off" {
			t.Errorf("%s: Home OS code %q: %q %q", what, code, acc, why)
		}
		b := restart(t, a)
		if b.who(me) != "" {
			t.Errorf("%s: session works", what)
		}
		me = b.login(t, "boss")
		if !b.listSessions("", "")[0].New {
			t.Errorf("%s: a device nobody can know is not marked as new", what)
		}
		if _, _, err := b.tokenCreate("boss", "y"); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		for _, f := range []string{a.tokensFile(), a.sharesFile(), a.homeosFile(), a.sessionsFile()} {
			d := damagedCopies(t, f)
			if len(d) != 1 || readFile(t, d[0]) != content {
				t.Errorf("%s: %s kept as %v", what, filepath.Base(f), d)
			}
		}
		if log := readFile(t, a.auditFile()); strings.Count(log, "STATE_DAMAGED") != 5 || !strings.Contains(log, "api_tokens.json") {
			t.Errorf("%s: audit log\n%s", what, log)
		}
	}
}

// A file that cannot be read (disk error) is not taken for an empty one: nothing is written over it.
func TestUnreadableState(t *testing.T) {
	a := stateAPI(t)
	me := a.login(t, "boss")
	for _, c := range [][4]string{{a.tokensFile(), "token_create", `{"name":"x"}`, "tokens"}, {a.sharesFile(), "share", `{"path":"/docs/f.txt"}`, "shares"}} {
		os.Remove(c[0])
		os.Mkdir(c[0], 0o700) // reading a folder: EISDIR
		if code, m := a.ask(t, me, "POST", c[1], c[2]); code != 500 || m["ok"] != false {
			t.Errorf("%s: %d %v", c[1], code, m)
		}
		if code, m := a.ask(t, me, "GET", c[3], ""); code != 500 || m["error"] == nil {
			t.Errorf("%s: %d %v", c[3], code, m)
		}
		if st, err := os.Stat(c[0]); err != nil || !st.IsDir() {
			t.Errorf("%s: written over", c[0])
		}
		os.Remove(c[0])
	}
	os.Remove(a.sessionsFile())
	os.Mkdir(a.sessionsFile(), 0o700)
	if _, err := newAPIServer(a.c); err == nil {
		t.Error("starts without knowing which sessions were ended")
	}
}

func TestDamagedSecret(t *testing.T) {
	for what, content := range map[string]string{"empty": "", "zeros": strings.Repeat("\x00", 64), "cut": "0123456789abcdef", "line end only": "\n"} {
		a := stateAPI(t)
		me := a.login(t, "boss")
		os.WriteFile(a.secretFile(), []byte(content), 0o600)
		b := restart(t, a)
		if len(b.sess.secret) != 64 || b.who(me) != "" || readFile(t, a.secretFile()) != string(b.sess.secret) {
			t.Errorf("%s: key %q", what, b.sess.secret)
		}
		// what anyone could have signed with the damaged key
		b.sess.secret = []byte(strings.TrimSpace(content))
		forged := me[:strings.LastIndexByte(me, '.')] + "." + b.sessSign(me[:strings.LastIndexByte(me, '.')])
		if restart(t, a).who(forged) != "" {
			t.Errorf("%s: forged cookie works", what)
		}
	}
	a := stateAPI(t)
	me := a.login(t, "boss")
	if restart(t, a).who(me) != "boss" {
		t.Error("a good key is replaced")
	}
}

// options.json that cannot be read: no change is saved over it.
func TestDamagedConfigNotWrittenOver(t *testing.T) {
	a := stateAPI(t)
	good := readFile(t, a.c.ConfigPath)
	for _, content := range []string{"", good[:len(good)/2], "[]"} {
		os.WriteFile(a.c.ConfigPath, []byte(content), 0o600)
		if ok, w := a.changeUserPassword("boss", "new-pass-123"); ok || len(w) == 0 || strings.Contains(w[0], "not found") {
			t.Errorf("password: %v %v", ok, w)
		}
		if ok, w := a.applyShareChange("docs", true, true); ok || w == "" {
			t.Errorf("share: %v %v", ok, w)
		}
		if readFile(t, a.c.ConfigPath) != content {
			t.Error("written over")
		}
		if a.verifyCredentials("boss", "boss-pass-1") {
			t.Error("signs in")
		}
	}
}

// Home Assistant: without a good users.json nobody signs in, above all not with the plain passwords of options.json.
func TestHADamagedUsers(t *testing.T) {
	fewRounds(t)
	e := haSetup(t)
	opts := strings.Replace(strings.Replace(readFile(t, e.optsPath), `"password": ""`, `"password": "old-plain-1"`, 1), `"password": ""`, `"password": "__KEEP__"`, 1)
	os.WriteFile(e.optsPath, []byte(opts), 0o600)
	good := readFile(t, e.usersPth)
	if !e.a.verifyCredentials("admin", "adminpass1") || e.a.verifyCredentials("admin", "old-plain-1") {
		t.Fatal("before")
	}
	for what, content := range map[string]string{"missing": "-", "empty": "", "cut": good[:len(good)-20], "object": `{"users": []}`, "folder": "/"} {
		os.RemoveAll(e.usersPth)
		switch content {
		case "-":
		case "/":
			os.Mkdir(e.usersPth, 0o700)
		default:
			os.WriteFile(e.usersPth, []byte(content), 0o600)
		}
		for _, c := range [][2]string{{"admin", "old-plain-1"}, {"bob", "__KEEP__"}, {"admin", "adminpass1"}, {"bob", ""}} {
			if e.a.verifyCredentials(c[0], c[1]) {
				t.Errorf("%s: %s signs in with %q", what, c[0], c[1])
			}
		}
		if u := e.a.ingressUser(); u != "" {
			t.Errorf("%s: Ingress is %q", what, u)
		}
		if ok, _ := e.a.changeUserPassword("admin", "new-pass-123"); ok {
			t.Errorf("%s: password changed", what)
		}
		if got, _ := os.ReadFile(e.usersPth); content != "-" && content != "/" && string(got) != content {
			t.Errorf("%s: written over", what)
		}
	}
	os.RemoveAll(e.usersPth)
	os.WriteFile(e.usersPth, []byte(good), 0o600)
	if !e.a.verifyCredentials("admin", "adminpass1") {
		t.Error("good again")
	}
}

// The add-on starts with a damaged users.json: a password that was in the configuration before is not applied, however
// often it starts; a new one is.
func TestHAStartDamagedUsers(t *testing.T) {
	fewRounds(t)
	for what, content := range map[string]string{"empty": "", "zeros": "\x00\x00", "object": "{}", "no account": "[]", "odd entry": `[{"username": 5}]`, "cut": `[{"username": "admin", "pass`} {
		dir := t.TempDir()
		stubCommands(t, dir)
		os.WriteFile(filepath.Join(dir, "passwd"), nil, 0o644)
		u := newUsersRun(dir)
		usersFile := filepath.Join(dir, "users.json")
		start := func(admin, bob string) int {
			os.WriteFile(u.cfg, []byte(fmt.Sprintf(`{"users": [{"username": "admin", "password": %q}, {"username": "bob", "password": %q}]}`, admin, bob)), 0o600)
			return u.runHA(usersFile, filepath.Join(dir, "clear.json"))
		}
		has := func(name, pw string) bool {
			b, _ := os.ReadFile(usersFile)
			v, _ := decodeOrdered(b)
			l, _ := v.([]any)
			for _, x := range l {
				if o := x.(*omap); o.str("username", "") == name {
					return checkHash(o.m["password_hash"], pw)
				}
			}
			return false
		}
		if rc := start("old-admin-1", "old-bob-11"); rc != 0 || !has("admin", "old-admin-1") {
			t.Fatalf("%s: first start %d", what, rc)
		}
		os.WriteFile(usersFile, []byte(content), 0o600)
		for i := range 3 {
			if rc := start("old-admin-1", "old-bob-11"); rc == 0 || exists(usersFile) {
				t.Errorf("%s: start %d with the old passwords: %d", what, i+1, rc)
			}
		}
		if len(damagedCopies(t, usersFile)) != 1 {
			t.Errorf("%s: not kept aside", what)
		}
		if rc := start("new-admin-1", "old-bob-11"); rc != 0 || !has("admin", "new-admin-1") || has("bob", "old-bob-11") {
			t.Errorf("%s: a new admin password: %d", what, rc)
		}
		if rc := start("", "old-bob-11"); rc != 0 || has("bob", "old-bob-11") || !has("admin", "new-admin-1") {
			t.Errorf("%s: bob's old password: %d", what, rc)
		}
		if rc := start("", "new-bob-11"); rc != 0 || !has("bob", "new-bob-11") || exists(filepath.Join(dir, "lost_users.json")) {
			t.Errorf("%s: bob's new password: %d", what, rc)
		}
	}
	// the file is there but cannot be read: not started, nothing touched
	dir := t.TempDir()
	stubCommands(t, dir)
	u := newUsersRun(dir)
	os.Mkdir(filepath.Join(dir, "users.json"), 0o700)
	os.WriteFile(u.cfg, []byte(`{"users": [{"username": "admin", "password": "some-pass-1"}]}`), 0o600)
	if rc := u.runHA(filepath.Join(dir, "users.json"), filepath.Join(dir, "clear.json")); rc == 0 {
		t.Error("started without reading users.json")
	}
}

// Docker: the note of the last applied OMNI_PASS is damaged -> the old OMNI_PASS still in compose does not come back.
func TestDamagedEnvPassNote(t *testing.T) {
	fewRounds(t)
	for what, content := range map[string]string{"empty": "", "zeros": "\x00\x00\x00", "no fingerprint": `{"user": "boss"}`, "cut hash": `{"user": "boss", "fp": {"salt": "00ff", "hash": "12"}}`, "list": "[]", "folder": "/"} {
		dir := t.TempDir()
		stubCommands(t, dir)
		os.WriteFile(filepath.Join(dir, "passwd"), nil, 0o644)
		t.Setenv("OMNI_PASS_FILE", "")
		t.Setenv("OMNI_USER", "boss")
		t.Setenv("OMNI_PASS", "compose-old-1")
		u := newUsersRun(dir)
		os.WriteFile(u.cfg, []byte(`{"users": []}`), 0o600)
		if rc := newUsersRun(dir).run(); rc != 0 {
			t.Fatal(rc)
		}
		setWeb := func(pw string) { // as the Web UI does
			v, _ := decodeOrdered([]byte(readFile(t, u.cfg)))
			objList(v.(*omap), "users")[0].set("password_hash", makePwHash(pw))
			os.WriteFile(u.cfg, pyDumpIndent2(v.(*omap)), 0o600)
		}
		has := func(pw string) bool {
			v, _ := decodeOrdered([]byte(readFile(t, u.cfg)))
			return checkHash(objList(v.(*omap), "users")[0].m["password_hash"], pw)
		}
		setWeb("from-web-ui-1")
		os.Remove(u.fpFile)
		if content == "/" {
			os.Mkdir(u.fpFile, 0o700)
		} else {
			os.WriteFile(u.fpFile, []byte(content), 0o600)
		}
		for i := range 2 {
			rc := newUsersRun(dir).run()
			if !has("from-web-ui-1") || (rc == 0) == (content == "/") {
				t.Errorf("%s: start %d: %d, password kept %v", what, i+1, rc, has("from-web-ui-1"))
			}
		}
		if content == "/" {
			continue
		}
		t.Setenv("OMNI_PASS", "compose-new-2")
		if rc := newUsersRun(dir).run(); rc != 0 || !has("compose-new-2") {
			t.Errorf("%s: a new OMNI_PASS: %d", what, rc)
		}
	}
}

func TestPropsNotSavedOrDamaged(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "props.db")
	os.WriteFile(filepath.Join(dir, "f"), nil, 0o600)
	patch := func(ps *propStore, v string) int {
		n := xml.Name{Space: "u", Local: "a"}
		st, _ := ps.patch("/f", []webdav.Proppatch{{Props: []webdav.Property{{XMLName: n, InnerXML: []byte(v)}}}})
		return st[0].Status
	}
	get := func(ps *propStore) string {
		return string(ps.get("/f")[xml.Name{Space: "u", Local: "a"}].InnerXML)
	}
	ps := newPropStore(file, dir)
	if c := patch(ps, "1"); c != 200 {
		t.Fatal(c)
	}
	free := blockWrites(t, file)
	if c := patch(ps, "2"); c != 500 || get(ps) != "1" || get(newPropStore(file, dir)) != "1" {
		t.Errorf("not saved: %d, now %q", c, get(ps))
	}
	free()
	os.WriteFile(file, []byte(`{"/f": [`), 0o600)
	if ps = newPropStore(file, dir); patch(ps, "3") != 200 || len(damagedCopies(t, file)) != 1 || get(newPropStore(file, dir)) != "3" {
		t.Error("damaged store")
	}
	os.Remove(file)
	os.Mkdir(file, 0o700)
	if c := patch(newPropStore(file, dir), "4"); c != 500 {
		t.Errorf("unreadable store: %d", c)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x")
	os.WriteFile(f, []byte("old"), 0o644)
	os.WriteFile(f+".tmp", []byte("left from a crash"), 0o644)
	if err := writeFileAtomic(f, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(f); readFile(t, f) != "new" || st.Mode().Perm() != 0o600 || exists(f+".tmp") {
		t.Errorf("%q %v", readFile(t, f), st.Mode())
	}
	free := blockWrites(t, f)
	defer free()
	if err := writeFileAtomic(f, []byte("newer"), 0o600); err == nil || readFile(t, f) != "new" {
		t.Errorf("blocked: %v %q", err, readFile(t, f))
	}
	if os.Geteuid() == 0 { // a full disk: the old content stays, no rest is left
		if err := writeFileAtomic("/dev/full/x", nil, 0o600); err == nil {
			t.Error("no error")
		}
	}
}
