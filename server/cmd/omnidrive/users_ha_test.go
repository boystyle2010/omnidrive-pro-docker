package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// "omnidrive users -platform ha" over several starts (checked byte for byte against the add-on's wpro_users.py
// when it was written: output, users.json, clear_pw.json, admin / all lists, commands run).
func TestUsersHA(t *testing.T) {
	dir := t.TempDir()
	log := stubCommands(t, dir)
	os.WriteFile(filepath.Join(dir, "passwd"), []byte("root:x:0:0::/root:/bin/sh\n"), 0o644)
	u := newUsersRun(dir)
	usersFile, clearFile := filepath.Join(dir, "users.json"), filepath.Join(dir, "clear_pw.json")
	start := func(opts string) (int, string) {
		t.Helper()
		os.WriteFile(u.cfg, []byte(opts), 0o600)
		os.WriteFile(log, nil, 0o644)
		r, w, _ := os.Pipe()
		old := os.Stdout
		os.Stdout = w
		rc := u.runHA(usersFile, clearFile)
		w.Close()
		os.Stdout = old
		b := make([]byte, 1<<16)
		n, _ := r.Read(b)
		return rc, string(b[:n])
	}
	stored := func(name string) *omap {
		v, _ := decodeOrdered([]byte(readFile(t, usersFile)))
		for _, x := range v.([]any) {
			if o := x.(*omap); o.str("username", "") == name {
				return o
			}
		}
		return nil
	}

	// 1. first start: accounts created from the configuration, passwords to be emptied
	rc, out := start(`{"users": [{"username": "admin", "password": "first-pass1", "role": "admin"}, {"username": "bob", "password": "bobpass11", "note": "x"}, {"username": "root", "password": "rootpass1"}]}`)
	if rc != 0 || !strings.Contains(out, "User admin [admin]: account CREATED") || !strings.Contains(out, "Skipping username 'root'") {
		t.Fatalf("first start %d:\n%s", rc, out)
	}
	if got := readFile(t, clearFile); got != `["admin", "bob"]` {
		t.Errorf("clear_pw.json %q", got)
	}
	if readFile(t, u.adminFile) != "admin\n" || readFile(t, u.allFile) != "admin bob\n" {
		t.Error("admin / all lists")
	}
	b := stored("bob")
	if strings.Join(b.keys, ",") != "username,role,note,password_hash,crypt_hash,cfg_fp" || !checkHash(b.m["password_hash"], "bobpass11") {
		t.Errorf("users.json entry %v", b.keys)
	}
	if l := readFile(t, log); !strings.Contains(l, "chpasswd -e <admin:$6$stub$hash|>") || !strings.Contains(l, "passwd -l bob") ||
		!strings.Contains(l, "smbpasswd -a -s bob <bobpass11|bobpass11|>") || !strings.Contains(l, "-G omnidrive bob") {
		t.Errorf("commands:\n%s", l)
	}

	// 2. emptied field / __KEEP__: kept (__KEEP__ is emptied too, like any text in the field)
	rc, out = start(`{"users": [{"username": "admin", "password": ""}, {"username": "bob", "password": "__KEEP__"}]}`)
	if rc != 0 || !strings.Contains(out, "User admin [admin]: KEEP") || !strings.Contains(out, "status=kept") || readFile(t, clearFile) != `["bob"]` {
		t.Fatalf("second start %d:\n%s", rc, out)
	}
	if rc, _ := start(`{"users": [{"username": "admin", "password": ""}, {"username": "bob"}]}`); rc != 0 || exists(clearFile) {
		t.Errorf("nothing to empty: %d, clear_pw.json still there: %v", rc, exists(clearFile))
	}
	if stored("bob").m["cfg_fp"] != nil || !checkHash(stored("bob").m["password_hash"], "bobpass11") {
		t.Error("kept account")
	}

	// 3. a new password resets, the same password as the last one applied keeps the current one
	rc, out = start(`{"users": [{"username": "admin", "password": "second-pass"}, {"username": "bob", "password": "bobpass22"}]}`)
	if rc != 0 || !strings.Contains(out, "password RESET") {
		t.Fatalf("third start %d:\n%s", rc, out)
	}
	v, _ := decodeOrdered([]byte(readFile(t, usersFile)))
	for _, x := range v.([]any) {
		if o := x.(*omap); o.str("username", "") == "admin" {
			o.set("password_hash", makePwHash("changed-in-ui"))
		}
	}
	os.WriteFile(usersFile, pyDumpIndent2(v), 0o600)
	rc, out = start(`{"users": [{"username": "admin", "password": "second-pass"}, {"username": "bob", "password": ""}]}`)
	if rc != 0 || !strings.Contains(out, "User admin [admin]: config password unchanged") || !checkHash(stored("admin").m["password_hash"], "changed-in-ui") {
		t.Fatalf("unchanged password %d:\n%s", rc, out)
	}
	if got := readFile(t, clearFile); got != `["admin"]` {
		t.Errorf("clear_pw.json %q", got)
	}

	// 4. the default password is refused, an unknown account without password is skipped
	rc, out = start(`{"users": [{"username": "admin", "password": "changeme_strong_password"}, {"username": "eve", "password": ""}]}`)
	if rc != 3 || !strings.Contains(out, "Account(s) admin still use the DEFAULT password") || !strings.Contains(out, "User eve: password is empty") {
		t.Errorf("default password %d:\n%s", rc, out)
	}
	if rc, _ := start(`{"users": []}`); rc != 1 {
		t.Errorf("no accounts: %d", rc)
	}
}

// No usable admin: refused with a clear message, nothing written, no "role": "user" account turned into an admin.
func TestUsersNoAdmin(t *testing.T) {
	const kid = `{"username": "kid", "password": "abcXYZ123", "role": "user"}`
	for _, k := range []string{"OMNI_USER", "OMNI_PASS", "OMNI_PASS_FILE"} {
		t.Setenv(k, "")
	}
	for name, c := range map[string]struct {
		users string
		rc    int
	}{
		"only role user":        {kid, 1},
		"admin has no password": {`{"username": "boss", "password": "", "role": "admin"}, ` + kid, 1},
		"admin name invalid":    {`{"username": "bo ss", "password": "q1w2e3r4", "role": "admin"}, ` + kid, 1},
		"admin is second":       {kid + `, {"username": "boss", "password": "q1w2e3r4", "role": "admin"}`, 0},
	} {
		for _, ha := range []bool{true, false} {
			dir := t.TempDir()
			log := stubCommands(t, dir)
			os.WriteFile(filepath.Join(dir, "passwd"), []byte("root:x:0:0::/root:/bin/sh\n"), 0o644)
			u := newUsersRun(dir)
			opts := `{"users": [` + c.users + `]}`
			os.WriteFile(u.cfg, []byte(opts), 0o600)
			usersFile := filepath.Join(dir, "users.json")
			r, w, _ := os.Pipe()
			old := os.Stdout
			os.Stdout = w
			var rc int
			if ha {
				rc = u.runHA(usersFile, filepath.Join(dir, "clear_pw.json"))
			} else {
				rc = u.run()
			}
			w.Close()
			os.Stdout = old
			b := make([]byte, 1<<16)
			n, _ := r.Read(b)
			out := string(b[:n])
			if rc != c.rc {
				t.Errorf("%s (ha %v): exit %d, want %d\n%s", name, ha, rc, c.rc, out)
				continue
			}
			if rc == 0 {
				if got := readFile(t, u.adminFile); got != "boss\n" {
					t.Errorf("%s (ha %v): admins %q", name, ha, got)
				}
				continue
			}
			if !strings.Contains(out, "[ERROR] No usable account has the role 'admin' (accounts found: kid)") || ha != strings.Contains(out, "Configuration tab") {
				t.Errorf("%s (ha %v): message\n%s", name, ha, out)
			}
			if exists(u.adminFile) || exists(usersFile) || readFile(t, u.cfg) != opts || (exists(log) && strings.Contains(readFile(t, log), "kid")) {
				t.Errorf("%s (ha %v): something was written or an account was created", name, ha)
			}
		}
	}
}
