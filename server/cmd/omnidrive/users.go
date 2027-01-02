// "omnidrive users": creates / updates the accounts from /data/options.json at container start (entrypoint.sh
// step 3), and "omnidrive scrub-compose": removes the plain-text OMNI_PASS from the mounted docker-compose.yml.
// Both replaced Python scripts (wpro_users.py, wpro_compose_scrub.py, 2026-12-11) so the image needs no Python;
// they do the same steps and print the same messages.
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const defaultPassword = "changeme_strong_password"

var userNameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@-]{0,31}$`)

type usersRun struct {
	cfg, rootDir, adminFile, allFile, fpFile, passwdFile string
	smb                                                  bool
	runUser, puid, pgid                                  string
	known                                                map[string]bool
}

func uInfo(msg string) { fmt.Println("[INFO] " + msg) }
func uWarn(msg string) { fmt.Println("[WARN] " + msg) }

// pyRepr is Python's repr() of a str (the old script logged names with %r).
func pyRepr(s string) string {
	q := byte('\'')
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = '"'
	}
	var b strings.Builder
	b.WriteByte(q)
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == rune(q):
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r < 0x80 || unicode.IsPrint(r):
			b.WriteRune(r)
		case r < 0x100:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r < 0x10000:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteByte(q)
	return b.String()
}

// passwdUID: the uid of name in /etc/passwd (pwd.getpwnam).
func passwdUID(file, name string) (int, bool) {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, false
	}
	for _, ln := range strings.Split(string(data), "\n") {
		f := strings.Split(ln, ":")
		if len(f) >= 3 && f[0] == name {
			if uid, err := strconv.Atoi(f[2]); err == nil {
				return uid, true
			}
		}
	}
	return 0, false
}

// isSystemAccount: root, sshd, nobody... (uid < 1000 or >= 60000) are never OmniDrive accounts. Accounts made at
// an earlier start (all_users.txt) are not system accounts even when the admin got a low PUID (Unraid 99, ...).
func (u *usersRun) isSystemAccount(name string) bool {
	if u.known[name] {
		return name == "root" || name == "nobody"
	}
	uid, ok := passwdUID(u.passwdFile, name)
	return ok && (uid < 1000 || uid >= 60000) // 65534 = nobody (runs git safely)
}

// checkHash: the stored pbkdf2 hash matches pw (False for anything else, like Python's check_hash).
func checkHash(stored any, pw string) bool {
	s, ok := stored.(string)
	if !ok {
		return false
	}
	parts := strings.Split(s, "$")
	if len(parts) != 4 {
		return false
	}
	if it, err := strconv.Atoi(strings.TrimSpace(parts[1])); err != nil || it < 1 {
		return false
	}
	return pbkdf2CheckRaw(s, pw)
}

// runCmd runs a command; a missing command counts as a failure.
func runCmd(input string, args ...string) (int, string, string) {
	cmd := exec.Command(args[0], args[1:]...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), out.String(), errb.String()
		}
		return 127, out.String(), err.Error()
	}
	return 0, out.String(), errb.String()
}

func cryptHash(pw string) string {
	rc, out, _ := runCmd(pw+"\n", "openssl", "passwd", "-6", "-stdin")
	if rc == 0 && strings.HasPrefix(out, "$6$") {
		return strings.TrimSpace(out)
	}
	return ""
}

func fpHash(pw string, salt []byte) string {
	k, _ := pbkdf2.Key(sha256.New, pw, salt, 100000, 32)
	return hex.EncodeToString(k)
}

func matchFP(fp any, pw string) bool {
	o, ok := fp.(*omap)
	if !ok {
		return false
	}
	salt, _ := o.get("salt")
	h, _ := o.get("hash")
	ss, ok1 := salt.(string)
	hs, ok2 := h.(string)
	if !ok1 || !ok2 {
		return false
	}
	sb, err := hex.DecodeString(ss)
	if err != nil {
		return false
	}
	return hmac.Equal([]byte(fpHash(pw, sb)), []byte(hs))
}

// writeFile600 writes through a temporary file, mode 0600, then renames it into place.
func writeFile600(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// envFP: what is kept of the applied OMNI_PASS (env_pass_fp.json).
func envFP(user, pass string) []byte {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	var b bytes.Buffer
	b.WriteString(`{"user": `)
	pyString(&b, user)
	b.WriteString(`, "fp": {"salt": "` + hex.EncodeToString(salt) + `", "hash": "` + fpHash(pass, salt) + `"}}`)
	return b.Bytes()
}

// isFP: fp looks like a fingerprint matchFP can use.
func isFP(fp any) bool {
	o, _ := fp.(*omap)
	s, _ := o.get("salt")
	h, _ := o.get("hash")
	ss, _ := s.(string)
	hs, _ := h.(string)
	sb, err1 := hex.DecodeString(ss)
	hb, err2 := hex.DecodeString(hs)
	return err1 == nil && err2 == nil && len(sb) > 0 && len(hb) == sha256.Size
}

func runUsers(args []string) {
	fs := flag.NewFlagSet("users", flag.ExitOnError)
	u := &usersRun{}
	dataDir := ""
	fs.StringVar(&u.cfg, "config", "/data/options.json", "accounts file")
	fs.StringVar(&dataDir, "data-dir", "/data/wpro", "folder of admin_users.txt, all_users.txt, env_pass_fp.json")
	fs.StringVar(&u.rootDir, "root", "/var/webdav_root", "home folder of the system accounts")
	fs.StringVar(&u.passwdFile, "passwd", "/etc/passwd", "system account file")
	platform := fs.String("platform", "docker", "docker, or ha for the Home Assistant add-on (users_ha.go)")
	_ = fs.Parse(args)
	u.adminFile = dataDir + "/admin_users.txt"
	u.allFile = dataDir + "/all_users.txt"
	u.fpFile = dataDir + "/env_pass_fp.json"
	u.smb = envOr("SMB_ENABLED_RESOLVED", "true") == "true"
	switch *platform {
	case "ha":
		os.Exit(u.runHA(dataDir+"/users.json", dataDir+"/clear_pw.json"))
	case "docker":
	default:
		fmt.Printf("[ERROR] unknown platform %q (docker or ha)\n", *platform)
		os.Exit(2)
	}
	u.runUser = envOr("RUN_USER_RESOLVED", "root")
	u.puid = envOr("PUID", "1000")
	u.pgid = envOr("PGID", "1000")
	os.Exit(u.run())
}

// envOr is os.environ.get(k, def): an empty value set in the environment stays empty.
func envOr(k, def string) string {
	if v, ok := os.LookupEnv(k); ok {
		return v
	}
	return def
}

// hasAdmin: one of the accounts that will be created has the role admin.
func hasAdmin(accounts []*omap) bool {
	for _, e := range accounts {
		if r, _ := e.get("role"); r == any("admin") {
			return true
		}
	}
	return false
}

func accountNames(accounts []*omap) string {
	names := make([]string, len(accounts))
	for i, e := range accounts {
		names[i] = e.str("username", "")
	}
	return strings.Join(names, ", ")
}

func (u *usersRun) run() int {
	u.known = map[string]bool{}
	if data, err := os.ReadFile(u.allFile); err == nil {
		for _, n := range strings.Fields(string(data)) {
			u.known[n] = true
		}
	}
	data, err := os.ReadFile(u.cfg)
	var root any
	if err == nil {
		root, err = decodeOrdered(data)
	}
	cfg, isObj := root.(*omap)
	if err == nil && !isObj {
		err = fmt.Errorf("not a JSON object")
	}
	if err != nil {
		fmt.Printf("[ERROR] cannot read options.json: %v\n", err)
		return 1
	}
	var users []*omap
	if v, _ := cfg.get("users"); pyTruthy(v) {
		list, ok := v.([]any)
		if !ok {
			fmt.Println("[ERROR] 'users' in options.json must be a list of accounts")
			return 1
		}
		for _, x := range list {
			o, ok := x.(*omap)
			if !ok {
				fmt.Println("[ERROR] every entry of 'users' in options.json must be an object")
				return 1
			}
			users = append(users, o)
		}
	}

	envUser := strings.TrimSpace(os.Getenv("OMNI_USER"))
	envPass := os.Getenv("OMNI_PASS")
	passFile := os.Getenv("OMNI_PASS_FILE")
	if passFile != "" {
		if b, err := os.ReadFile(passFile); err != nil {
			uWarn(fmt.Sprintf("OMNI_PASS_FILE unreadable: %v", err))
		} else {
			envPass = strings.TrimRight(string(b), "\r\n")
		}
	}
	if len(users) == 0 && !(envUser != "" && envPass != "") {
		envUser, envPass = "admin", defaultPassword
	}
	// OMNI_PASS / OMNI_PASS_FILE apply only when the value CHANGED since it was last applied (compared through a
	// PBKDF2 fingerprint, the password is not stored), so a password changed in the Web UI is not overwritten by the
	// old value still in compose on the next restart.
	var fpNew []byte
	if envUser != "" && envPass != "" {
		var st *omap
		lost := true // missing or not usable
		damaged, err := readState(u.fpFile, func(b []byte) error {
			v, err := decodeOrdered(b)
			if err != nil {
				return err
			}
			o, _ := v.(*omap)
			n, _ := o.get("user")
			fp, _ := o.get("fp")
			if _, ok := n.(string); !ok || !isFP(fp) {
				return errShape
			}
			st, lost = o, false
			return nil
		})
		if err != nil && !damaged {
			uWarn(fmt.Sprintf("cannot read %s: %v", u.fpFile, err))
		}
		exists := false
		for _, x := range users {
			if strings.TrimSpace(x.str("username", "")) == envUser && x.truthy("password_hash", false) {
				exists = true
			}
		}
		stUser, _ := st.get("user")
		stFP, _ := st.get("fp")
		if exists && stUser == any(envUser) && matchFP(stFP, envPass) {
			uInfo(fmt.Sprintf("OMNI_PASS has not changed since it was last applied -> keeping the current password of %s "+
				"(for example one changed in the Web UI). Set a NEW value in OMNI_PASS only when you want to reset it.", envUser))
		} else if exists && lost {
			// Nobody can tell whether this value is new or the old one still in compose: the current password wins
			uWarn(fmt.Sprintf("The note of the last applied OMNI_PASS is missing or damaged, so it is unknown whether OMNI_PASS is new: it is NOT applied, %s keeps "+
				"the current password. To reset the password, set OMNI_PASS to a value you have not used before and restart.", envUser))
			fpNew = envFP(envUser, envPass)
		} else {
			first := (*omap)(nil)
			if len(users) > 0 {
				first = users[0]
			}
			if n, _ := first.get("username"); first != nil && n == any(envUser) {
				first.set("password", envPass)
				if r, _ := first.get("role"); !pyTruthy(r) {
					first.set("role", "admin")
				}
			} else {
				o := newOmap()
				o.set("username", envUser)
				o.set("password", envPass)
				o.set("role", "admin")
				if len(users) > 0 {
					users[0] = o
				} else {
					users = []*omap{o}
				}
			}
			fpNew = envFP(envUser, envPass)
			src := "OMNI_PASS"
			if passFile != "" {
				src = "OMNI_PASS_FILE"
			}
			uInfo(fmt.Sprintf("Applied the password from %s for %s.", src, envUser))
		}
	}

	plain := map[string]string{}
	var out []*omap
	dup, lower := map[string]bool{}, map[string]string{}
	for idx, x := range users {
		name := strings.TrimSpace(x.str("username", ""))
		if !userNameRe.MatchString(name) || isDigits(name) {
			uWarn(fmt.Sprintf("Skipping invalid username %s (letters, digits, '_', '.', '-', '@', max 32 characters; must not start with '-' or '@' or be only digits).", pyRepr(name)))
			continue
		}
		if u.isSystemAccount(name) {
			uWarn(fmt.Sprintf("Skipping username %s: it is a reserved system account of the container (e.g. root, sshd). Choose another name.", pyRepr(name)))
			continue
		}
		if dup[name] {
			uWarn(fmt.Sprintf("Username %s is listed more than once: only the first entry is used.", pyRepr(name)))
			continue
		}
		dup[name] = true
		if low := strings.ToLower(name); lower[low] != "" {
			uWarn(fmt.Sprintf("Usernames %s and %s differ only in upper / lower case: SMB treats them as one account (one password). Rename one of them.", pyRepr(lower[low]), pyRepr(name)))
		} else {
			lower[low] = name
		}
		rv, _ := x.get("role")
		rawRole := ""
		if pyTruthy(rv) {
			rawRole = strings.ToLower(strings.TrimSpace(pyStr(rv)))
		}
		role := rawRole
		if rawRole != "admin" && rawRole != "user" {
			role = "user"
			if idx == 0 {
				role = "admin"
			}
		}
		entry := newOmap()
		entry.set("username", name)
		entry.set("role", role)
		for _, k := range x.keys {
			switch k {
			case "username", "password", "password_hash", "crypt_hash", "role":
			default:
				entry.set(k, x.m[k])
			}
		}
		pw, _ := x.get("password")
		if pyTruthy(pw) && !haKeepMarkers[strings.ToLower(strings.TrimSpace(pyStr(pw)))] { // "__KEEP__" is no password
			p := pyStr(pw)
			plain[name] = p
			old, hasOld := x.get("password_hash")
			if !hasOld {
				old = ""
			}
			if pyTruthy(old) && checkHash(old, p) {
				entry.set("password_hash", old)
				if ch, _ := x.get("crypt_hash"); pyTruthy(ch) {
					entry.set("crypt_hash", ch)
				} else {
					entry.set("crypt_hash", cryptHash(p))
				}
			} else {
				entry.set("password_hash", makePwHash(p))
				entry.set("crypt_hash", cryptHash(p))
			}
		} else {
			ph, ok := x.get("password_hash")
			if !ok {
				ph = ""
			}
			ch, ok := x.get("crypt_hash")
			if !ok {
				ch = ""
			}
			entry.set("password_hash", ph)
			entry.set("crypt_hash", ch)
			if !pyTruthy(ph) {
				uWarn(fmt.Sprintf("User %s has no password: skipped", name))
				continue
			}
		}
		out = append(out, entry)
	}
	if len(out) == 0 {
		fmt.Printf("[ERROR] you must define at least one account under 'users' in %s\n", u.cfg)
		return 1
	}
	// Refuse to start with the default password (it is public in the docs)
	var defaults []string
	for _, e := range out {
		ph, _ := e.get("password_hash")
		if checkHash(ph, defaultPassword) {
			defaults = append(defaults, e.str("username", ""))
		}
	}
	if len(defaults) > 0 {
		fmt.Printf("[ERROR] Account(s) %s still use the DEFAULT password '%s'. "+
			"For your safety OmniDrive Pro will not start with it: set a new OMNI_PASS (or a new 'password' for these users in "+
			"/data/options.json) and restart the container.\n", strings.Join(defaults, ", "), defaultPassword)
		return 3
	}
	// Never without an admin, and never by promoting someone else: an admin entry that was skipped above (no password,
	// invalid name) must not hand a "role": "user" account every folder
	if !hasAdmin(out) {
		fmt.Printf("[ERROR] No usable account has the role 'admin' (accounts found: %s). OmniDrive Pro will not start without one and "+
			"does not turn another user into an admin. Fix it in one of these ways and restart the container: set \"role\": \"admin\" for one of the "+
			"'users' in %s, or set OMNI_USER to a new account name with OMNI_PASS (it replaces the first entry of 'users'). "+
			"If an admin account was skipped, the warning above says why.\n", accountNames(out), u.cfg)
		return 1
	}

	list := make([]any, len(out))
	for i, e := range out {
		list[i] = e
	}
	cfg.set("users", list)
	if err := writeFile600(u.cfg, pyDumpIndent2(cfg)); err != nil {
		fmt.Printf("[ERROR] cannot write %s: %v\n", u.cfg, err)
		return 1
	}
	if fpNew != nil {
		if err := writeFile600(u.fpFile, fpNew); err != nil {
			// Without it OMNI_PASS is applied again at the next start, over a password changed in the Web UI
			fmt.Printf("[ERROR] cannot write %s: %v\n", u.fpFile, err)
			return 1
		}
	}
	var adminNames, allNames []string
	for _, e := range out {
		n := e.str("username", "")
		allNames = append(allNames, n)
		if r, _ := e.get("role"); r == any("admin") {
			adminNames = append(adminNames, n)
		}
	}
	for path, names := range map[string][]string{u.adminFile: adminNames, u.allFile: allNames} {
		if err := writeFile600(path, []byte(strings.Join(names, " ")+"\n")); err != nil {
			fmt.Printf("[ERROR] cannot write %s: %v\n", path, err)
			return 1
		}
	}

	for _, e := range out {
		name := e.str("username", "")
		r, _ := e.get("role")
		isAdm := r == any("admin")
		shell, grp := "/sbin/nologin", "omnidrive_users"
		if isAdm {
			shell, grp = "/bin/bash", "root"
		}
		if rc, _, _ := runCmd("", "id", name); rc != 0 {
			runCmd("", "adduser", "-D", "-H", "-h", u.rootDir, "-s", shell, "-G", grp, name)
		} else {
			runCmd("", "usermod", "-s", shell, "-g", grp, name)
		}
		p, hasPlain := plain[name]
		ch := ""
		if e.truthy("crypt_hash", false) {
			ch = e.str("crypt_hash", "")
		}
		if isAdm {
			rc, errOut, ran := 0, "", true
			switch {
			case hasPlain:
				rc, _, errOut = runCmd(name+":"+p+"\n", "chpasswd")
			case ch != "":
				rc, _, errOut = runCmd(name+":"+ch+"\n", "chpasswd", "-e")
			default:
				ran = false
			}
			if ran && rc != 0 {
				uWarn(fmt.Sprintf("Could not set system password of admin %s (SFTP/FTP may fail): %s", name, strings.TrimSpace(errOut)))
			}
			if u.runUser != "root" {
				if err := u.setIDs(name); err != nil {
					uWarn(fmt.Sprintf("uid/gid rewrite failed for %s: %v", name, err))
				}
			}
		} else {
			// Lock the system password of plain users (they only use the Web UI / WebDAV / SMB by permission)
			runCmd("", "passwd", "-l", name)
		}
		if u.smb {
			if hasPlain {
				runCmd(p+"\n"+p+"\n", "smbpasswd", "-a", "-s", name)
				runCmd("", "smbpasswd", "-e", name)
			} else if rc, _, _ := runCmd("", "pdbedit", "-L", "-u", name); rc == 0 {
				runCmd("", "smbpasswd", "-e", name)
			} else {
				uWarn(fmt.Sprintf("SMB password of %s is not stored yet. Set a temporary 'password' in options.json and restart.", name))
			}
		}
		uInfo(fmt.Sprintf("Provisioned account: %s (role=%s)", name, pyStr(r)))
	}
	return 0
}

// setIDs gives an admin account the PUID / PGID in /etc/passwd (files then belong to the host user).
func (u *usersRun) setIDs(name string) error {
	data, err := os.ReadFile(u.passwdFile)
	if err != nil {
		return err
	}
	lines := splitLinesPy(string(data))
	for i, ln := range lines {
		f := strings.Split(ln, ":")
		if f[0] == name && len(f) >= 4 {
			f[2], f[3] = u.puid, u.pgid
			lines[i] = strings.Join(f, ":")
		}
	}
	return os.WriteFile(u.passwdFile, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// splitLinesPy is str.splitlines() for \n / \r\n / \r line ends.
func splitLinesPy(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// ---- scrub-compose ----------------------------------------------------------------------------------------

var (
	composeList = regexp.MustCompile(`^(\s*)-\s*["']?OMNI_PASS=(.*)$`)
	composeMap  = regexp.MustCompile(`^(\s*)["']?OMNI_PASS["']?\s*:(.*)$`)
)

const composeNote = "# OMNI_PASS removed by OmniDrive Pro: the password is stored hashed in ./data (change it in the Web UI > Security)"

// scrubCompose removes the plain-text OMNI_PASS from the docker-compose file mounted at /compose/docker-compose.yml
// (or OMNI_COMPOSE_FILE): the password is stored hashed in /data, the plain copy is not needed.
func scrubCompose(w io.Writer) {
	path := strings.TrimSpace(os.Getenv("OMNI_COMPOSE_FILE"))
	if path == "" {
		path = "/compose/docker-compose.yml"
	}
	if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
		fmt.Fprintln(w, "[INFO] OMNI_PASS is still set in your compose file (plain text). It is no longer needed: the password is stored "+
			"hashed in ./data. Remove it yourself, or mount the compose file to /compose/docker-compose.yml and "+
			"OmniDrive Pro removes it automatically.")
		return
	}
	data, err := os.ReadFile(path)
	if err == nil && !utf8.Valid(data) {
		err = fmt.Errorf("not UTF-8 text")
	}
	if err != nil {
		fmt.Fprintf(w, "[WARN] Could not read %s: %v\n", path, err)
		return
	}
	var out strings.Builder
	removed, kept := 0, 0
	for _, ln := range strings.SplitAfter(string(data), "\n") {
		if ln == "" {
			continue
		}
		body := strings.TrimRight(ln, "\r\n")
		m := composeList.FindStringSubmatch(body)
		if m == nil {
			m = composeMap.FindStringSubmatch(body)
		}
		if m == nil {
			out.WriteString(ln)
			continue
		}
		val := strings.Trim(strings.TrimSpace(m[2]), `'"`)
		// Keep: a variable reference (${OMNI_PASS} from an .env file) or a multi-line block (| >), not to break YAML
		if strings.Contains(val, "${") || strings.HasPrefix(val, "|") || strings.HasPrefix(val, ">") {
			kept++
			out.WriteString(ln)
			continue
		}
		end := ln[len(body):]
		if end == "" {
			end = "\n"
		}
		out.WriteString(m[1] + composeNote + end)
		removed++
	}
	if removed > 0 {
		// Write in place (keeps inode / owner) so a bind mount of one file works
		err := func() error {
			f, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			defer f.Close()
			if _, err := f.WriteAt([]byte(out.String()), 0); err != nil {
				return err
			}
			if err := f.Truncate(int64(out.Len())); err != nil {
				return err
			}
			return f.Close()
		}()
		if err != nil {
			fmt.Fprintf(w, "[WARN] Could not update %s (mounted read-only?): %v\n", path, err)
		} else {
			fmt.Fprintf(w, "[INFO] Removed OMNI_PASS from %s. It takes effect the next time the container is recreated "+
				"(docker compose up -d); the running container is not affected.\n", path)
		}
	}
	if kept > 0 {
		fmt.Fprintf(w, "[INFO] OMNI_PASS in %s refers to another file (e.g. .env) or is a multi-line value: left unchanged, "+
			"remove it there yourself.\n", path)
	}
}
