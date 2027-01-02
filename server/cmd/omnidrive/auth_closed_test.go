package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func damagedCopies(t *testing.T, name string) []string {
	t.Helper()
	m, _ := filepath.Glob(name + ".damaged-*")
	return m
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

func fewRounds(t *testing.T) {
	old := pwRounds
	pwRounds = 1000
	t.Cleanup(func() { pwRounds = old })
}

// The markers of the add-on configuration are never a password, wherever they stand.
func TestKeepMarkerIsNoPassword(t *testing.T) {
	a := stateAPI(t)
	for _, pw := range []string{"__KEEP__", "__keep__", " __KEEP__ ", "", " "} {
		b, _ := json.Marshal(pw)
		os.WriteFile(a.c.ConfigPath, []byte(`{"users":[{"username":"boss","role":"admin","password":`+string(b)+`,"password_hash":""}]}`), 0o600)
		if a.verifyCredentials("boss", pw) || a.verifyCredentials("boss", "") {
			t.Errorf("signs in with %q", pw)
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
	for what, content := range map[string]string{"empty": "", "zeros": "\x00\x00", "object": "{}", "no account": "[]", "missing": "-", "odd entry": `[{"username": 5}]`, "cut": `[{"username": "admin", "pass`} {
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
		os.Remove(usersFile)
		if content != "-" {
			os.WriteFile(usersFile, []byte(content), 0o600)
		}
		for i := range 3 {
			if rc := start("old-admin-1", "old-bob-11"); rc == 0 || exists(usersFile) {
				t.Errorf("%s: start %d with the old passwords: %d", what, i+1, rc)
			}
		}
		if len(damagedCopies(t, usersFile)) != 1 && content != "-" {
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
	for what, content := range map[string]string{"empty": "", "zeros": "\x00\x00\x00", "no fingerprint": `{"user": "boss"}`, "cut hash": `{"user": "boss", "fp": {"salt": "00ff", "hash": "12"}}`, "list": "[]", "missing": "-", "folder": "/"} {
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
		} else if content != "-" {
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
