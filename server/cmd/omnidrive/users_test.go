package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubCommands puts fake id / adduser / chpasswd / smbpasswd ... on PATH; each call is logged to cmds.log.
func stubCommands(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
n=$(basename "$0"); in=$(cat | tr '\n' '|')
echo "$n $* <$in>" >> "` + dir + `/cmds.log"
case "$n" in
  id) exit 1 ;;
  pdbedit) exit 1 ;;
  openssl) echo '$6$stub$hash' ;;
esac
exit 0
`
	for _, c := range []string{"id", "adduser", "usermod", "chpasswd", "passwd", "smbpasswd", "pdbedit", "openssl"} {
		if err := os.WriteFile(filepath.Join(bin, c), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	return filepath.Join(dir, "cmds.log")
}

func newUsersRun(dir string) *usersRun {
	return &usersRun{cfg: filepath.Join(dir, "options.json"), rootDir: "/var/webdav_root",
		adminFile: filepath.Join(dir, "admin_users.txt"), allFile: filepath.Join(dir, "all_users.txt"),
		fpFile: filepath.Join(dir, "env_pass_fp.json"), passwdFile: filepath.Join(dir, "passwd"),
		smb: true, runUser: "root", puid: "1000", pgid: "1000"}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUsersProvisioning(t *testing.T) {
	dir := t.TempDir()
	log := stubCommands(t, dir)
	os.WriteFile(filepath.Join(dir, "passwd"), []byte("root:x:0:0::/root:/bin/sh\nsshd:x:22:22::/:/sbin/nologin\nboss:x:1001:1001::/:/bin/sh\n"), 0o644)
	for _, k := range []string{"OMNI_USER", "OMNI_PASS", "OMNI_PASS_FILE"} {
		t.Setenv(k, "")
	}

	// No account at all: the default admin, refused (exit 3)
	os.WriteFile(filepath.Join(dir, "options.json"), []byte(`{"users": []}`), 0o600)
	if rc := newUsersRun(dir).run(); rc != 3 {
		t.Fatalf("default password: exit %d, want 3", rc)
	}

	// OMNI_USER / OMNI_PASS create the admin; bad names and system accounts are skipped; other keys kept in order
	os.WriteFile(filepath.Join(dir, "options.json"), []byte(`{"theme": "vé", "users": [
		{"username": "old", "password": "x"},
		{"username": "root", "password": "p"},
		{"username": "123", "password": "p"},
		{"username": "bob", "quota": 5, "password": "bob-pw", "role": "User"}]}`), 0o600)
	t.Setenv("OMNI_USER", "boss")
	t.Setenv("OMNI_PASS", "boss-pw")
	u := newUsersRun(dir)
	u.runUser = "app"
	u.puid, u.pgid = "99", "100"
	if rc := u.run(); rc != 0 {
		t.Fatalf("exit %d", rc)
	}
	cfg := readFile(t, filepath.Join(dir, "options.json"))
	if !strings.HasPrefix(cfg, "{\n  \"theme\": \"v\\u00e9\",\n  \"users\": [\n    {\n      \"username\": \"boss\",\n      \"role\": \"admin\",\n      \"password_hash\": \"pbkdf2_sha512$600000$") ||
		!strings.Contains(cfg, "\"username\": \"bob\",\n      \"role\": \"user\",\n      \"quota\": 5,\n      \"password_hash\"") ||
		strings.Contains(cfg, "\"root\"") || strings.Contains(cfg, "\"123\"") || strings.Contains(cfg, "\"password\"") {
		t.Errorf("options.json:\n%s", cfg)
	}
	if !checkHash(strings.Split(strings.Split(cfg, "\"password_hash\": \"")[1], "\"")[0], "boss-pw") {
		t.Error("boss hash does not match the password")
	}
	if a, all := readFile(t, filepath.Join(dir, "admin_users.txt")), readFile(t, filepath.Join(dir, "all_users.txt")); a != "boss\n" || all != "boss bob\n" {
		t.Errorf("admin %q all %q", a, all)
	}
	if p := readFile(t, filepath.Join(dir, "passwd")); !strings.Contains(p, "boss:x:99:100::") {
		t.Errorf("passwd uid/gid not rewritten:\n%s", p)
	}
	cmds := readFile(t, log)
	for _, want := range []string{"adduser -D -H -h /var/webdav_root -s /bin/bash -G root boss", "chpasswd  <boss:boss-pw|>",
		"passwd -l bob", "smbpasswd -a -s bob <bob-pw|bob-pw|>", "adduser -D -H -h /var/webdav_root -s /sbin/nologin -G omnidrive_users bob"} {
		if !strings.Contains(cmds, want) {
			t.Errorf("missing command %q in\n%s", want, cmds)
		}
	}
	fp := readFile(t, filepath.Join(dir, "env_pass_fp.json"))
	if !strings.HasPrefix(fp, `{"user": "boss", "fp": {"salt": "`) {
		t.Errorf("fingerprint file %q", fp)
	}

	// Same OMNI_PASS again: the password (maybe changed in the Web UI) is kept
	before := cfg
	if rc := newUsersRun(dir).run(); rc != 0 {
		t.Fatalf("second run exit %d", rc)
	}
	if after := readFile(t, filepath.Join(dir, "options.json")); after != before {
		t.Errorf("unchanged OMNI_PASS rewrote the accounts:\n%s", after)
	}
}

func TestPyRepr(t *testing.T) {
	for in, want := range map[string]string{"ab": "'ab'", "o'k": `"o'k"`, `a"b'c` + "\n": `'a"b\'c\n'`, "tiếng": "'tiếng'", "\x01\u00a0": `'\x01\xa0'`} {
		if got := pyRepr(in); got != want {
			t.Errorf("pyRepr(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestScrubCompose(t *testing.T) {
	p := filepath.Join(t.TempDir(), "docker-compose.yml")
	t.Setenv("OMNI_COMPOSE_FILE", p)
	in := "e:\n  - OMNI_PASS=secret\r\n  OMNI_PASS: \"x\"\n  - OMNI_PASS=${OMNI_PASS}\n  OMNI_PASSWORD: keep\n  - OMNI_PASS=last"
	os.WriteFile(p, []byte(in), 0o644)
	var out bytes.Buffer
	scrubCompose(&out)
	want := "e:\n  " + composeNote + "\r\n  " + composeNote + "\n  - OMNI_PASS=${OMNI_PASS}\n  OMNI_PASSWORD: keep\n  " + composeNote + "\n"
	if got := readFile(t, p); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	if !strings.Contains(out.String(), "Removed OMNI_PASS from") || !strings.Contains(out.String(), "left unchanged") {
		t.Errorf("messages: %s", out.String())
	}
}
