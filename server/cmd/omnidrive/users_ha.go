package main

// "omnidrive users -platform ha": the accounts of the Home Assistant add-on (was wpro_users.py in the add-on's
// run.sh, step 3; same steps and messages). Unlike the Docker image the add-on never writes /data/options.json
// (the Supervisor owns it):
//   - the configuration lists users with a password field; the hashes are kept in users.json
//   - an empty password (or __KEEP__) keeps the stored one; the same password as at the last start (checked through
//     a PBKDF2 fingerprint, cfg_fp) keeps the current one, so a password changed in the Web UI is not reset
//   - the accounts whose password field should be emptied are listed in clear_pw.json; run.sh then asks the
//     Supervisor to empty them (POST /addons/self/options)

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var haKeepMarkers = map[string]bool{"": true, "__keep__": true}

// haMakeFP is make_fp(): {"salt": ..., "hash": PBKDF2-SHA256 100000}.
func haMakeFP(pw string) *omap {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	o := newOmap()
	o.set("salt", hex.EncodeToString(salt))
	o.set("hash", fpHash(pw, salt))
	return o
}

// haLost checks users.json (parse keeps what is in it). When it is damaged, or gone though the add-on was started before, nobody can tell whether a password in the
// configuration is new or an old one that was changed in the Web UI since: fingerprints of the ones there now are kept in
// lostFile, and only a password entered after that is applied (also when the add-on was started again by itself meanwhile).
func haLost(usersFile, lostFile string, startedBefore bool, users []*omap, parse func([]byte) error) (map[string]any, error) {
	b, err := os.ReadFile(usersFile)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	missing := err != nil
	damaged := !missing && parse(b) != nil
	if !damaged {
		b, err = os.ReadFile(lostFile)
		if os.IsNotExist(err) {
			if !missing || !startedBefore { // as always, or the very first start
				return nil, nil
			}
		} else if err != nil {
			return nil, err
		}
		if v, err := decodeOrdered(b); err == nil {
			if o, ok := v.(*omap); ok {
				return o.m, nil
			}
		}
	}
	marks := newOmap()
	for _, x := range users {
		if pw, _ := x.get("password"); pyTruthy(pw) {
			marks.set(strings.TrimSpace(x.str("username", "")), haMakeFP(pyStr(pw)))
		}
	}
	if err := writeFile600(lostFile, pyDumpIndent2(marks)); err != nil {
		return nil, err
	}
	if damaged {
		if err := setAside(usersFile, errShape); err != nil {
			return nil, err
		}
	}
	uWarn("The accounts file of the add-on is missing or was damaged (then it is set aside). Passwords changed in the Web UI are lost: enter a NEW password for every user in the add-on configuration.")
	return marks.m, nil
}

func (u *usersRun) runHA(usersFile, clearFile string) int {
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

	// users.json from the last start
	stored := map[string]*omap{}
	parse := func(b []byte) error {
		v, err := decodeOrdered(b)
		if err != nil {
			return err
		}
		list, _ := v.([]any)
		if len(list) == 0 {
			return errShape
		}
		m := map[string]*omap{}
		for _, x := range list {
			o, _ := x.(*omap)
			n, _ := o.get("username")
			s, ok := n.(string)
			if !ok {
				return errShape
			}
			m[s] = o
		}
		stored = m
		return nil
	}
	lostFile := filepath.Join(filepath.Dir(usersFile), "lost_users.json")
	lost, err := haLost(usersFile, lostFile, exists(u.allFile), users, parse)
	if err != nil {
		fmt.Printf("[ERROR] the accounts file %s cannot be read: %v\n", usersFile, err)
		return 1
	}
	stillLost := false

	plain := map[string]string{}
	status := map[string]string{}
	toClear := []string{}
	var out []*omap
	dup, lower := map[string]bool{}, map[string]string{}
	for idx, x := range users {
		nv, ok := x.get("username")
		if !ok {
			nv = ""
		}
		name := strings.TrimSpace(pyStr(nv))
		if !userNameRe.MatchString(name) || isDigits(name) {
			uWarn(fmt.Sprintf("Skipping invalid username %s (letters, digits, '_', '.', '-', '@', max 32 characters; must not start with '-' or '@' or be only digits).", pyRepr(name)))
			continue
		}
		if uid, ok := passwdUID(u.passwdFile, name); ok && (uid < 1000 || uid >= 60000) {
			uWarn(fmt.Sprintf("Skipping username %s: it is a reserved system account of the container (e.g. root, nginx, sshd). Choose another name.", pyRepr(name)))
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
		pw := ""
		if raw, ok := x.get("password"); ok && raw != nil {
			pw = pyStr(raw)
		}
		keep := haKeepMarkers[strings.ToLower(strings.TrimSpace(pw))]
		st := stored[name]
		hasSt := pyTruthy(st) && st.truthy("password_hash", false)
		entry := newOmap()
		entry.set("username", name)
		entry.set("role", role)
		for _, k := range x.keys {
			switch k {
			case "username", "password", "password_hash", "crypt_hash", "cfg_fp", "role":
			default:
				entry.set(k, x.m[k])
			}
		}
		stCrypt := func() any {
			if v, ok := st.get("crypt_hash"); ok {
				return v
			}
			return ""
		}
		switch {
		case keep:
			if !hasSt {
				uWarn(fmt.Sprintf("User %s: password is empty / __KEEP__ but this account does not exist yet -> SKIPPED. Enter a password in the add-on configuration to create it.", name))
				continue
			}
			ph, _ := st.get("password_hash")
			entry.set("password_hash", ph)
			entry.set("crypt_hash", stCrypt())
			status[name] = "kept"
			uInfo(fmt.Sprintf("User %s [%s]: KEEP -> existing password kept.", name, role))
		case hasSt && st.truthy("cfg_fp", false) && matchFP(st.m["cfg_fp"], pw):
			ph, _ := st.get("password_hash")
			entry.set("password_hash", ph)
			entry.set("crypt_hash", stCrypt())
			entry.set("cfg_fp", st.m["cfg_fp"])
			status[name] = "unchanged"
			uInfo(fmt.Sprintf("User %s [%s]: config password unchanged -> current password kept.", name, role))
		case !hasSt && matchFP(lost[name], pw):
			uWarn(fmt.Sprintf("User %s: the accounts file was damaged and the password in the configuration was there before, so it may be an old one -> NOT applied, account SKIPPED. Enter a NEW password for this user in the add-on configuration.", name))
			stillLost = true
			continue
		default:
			entry.set("password_hash", makePwHash(pw))
			entry.set("crypt_hash", cryptHash(pw))
			entry.set("cfg_fp", haMakeFP(pw))
			plain[name] = pw
			if hasSt {
				status[name] = "reset"
				uInfo(fmt.Sprintf("User %s [%s]: new password in config -> password RESET.", name, role))
			} else {
				status[name] = "created"
				uInfo(fmt.Sprintf("User %s [%s]: account CREATED from config password.", name, role))
			}
		}
		if strings.TrimSpace(pw) != "" && (pw != defaultPassword || !checkHash(entry.m["password_hash"], pw)) {
			toClear = append(toClear, name)
		}
		out = append(out, entry)
	}
	if len(out) == 0 {
		fmt.Println("[ERROR] you must define at least one account under 'users' in the add-on configuration")
		return 1
	}
	// Refuse to start with the default password (it is public in the docs)
	var defaults []string
	for _, e := range out {
		if checkHash(e.m["password_hash"], defaultPassword) {
			defaults = append(defaults, e.str("username", ""))
		}
	}
	if len(defaults) > 0 {
		fmt.Printf("[ERROR] Account(s) %s still use the DEFAULT password '%s'. "+
			"For your safety OmniDrive Pro will not start with it: open the add-on Configuration tab, "+
			"enter a new password for these users and restart the add-on.\n", strings.Join(defaults, ", "), defaultPassword)
		return 3
	}
	// Never without an admin, and never by promoting someone else (see users.go)
	if !hasAdmin(out) {
		fmt.Printf("[ERROR] No usable account has the role 'admin' (accounts found: %s). OmniDrive Pro will not start without one and "+
			"does not turn another user into an admin. Open the add-on Configuration tab -> users, add an account with role: admin "+
			"and a password (or set role: admin for an existing one), save and start the add-on again. "+
			"If an admin account was skipped, the warning above says why.\n", accountNames(out))
		return 1
	}

	list := make([]any, len(out))
	for i, e := range out {
		list[i] = e
	}
	if err := writeFile600(usersFile, pyDumpIndent2(list)); err != nil {
		fmt.Printf("[ERROR] cannot write %s: %v\n", usersFile, err)
		return 1
	}
	if !stillLost {
		_ = os.Remove(lostFile)
	}
	var adminNames, allNames []string
	for _, e := range out {
		n := e.str("username", "")
		allNames = append(allNames, n)
		if r, _ := e.get("role"); r == any("admin") {
			adminNames = append(adminNames, n)
		}
	}
	for _, f := range []struct {
		path  string
		names []string
	}{{u.adminFile, adminNames}, {u.allFile, allNames}} {
		if err := writeFile600(f.path, []byte(strings.Join(f.names, " ")+"\n")); err != nil {
			fmt.Printf("[ERROR] cannot write %s: %v\n", f.path, err)
			return 1
		}
	}
	// Errors here are ignored (like the Python script): run.sh then just does not empty the field
	if len(toClear) > 0 {
		var b bytes.Buffer
		b.WriteByte('[')
		for i, n := range toClear {
			if i > 0 {
				b.WriteString(", ")
			}
			pyString(&b, n)
		}
		b.WriteByte(']')
		if os.WriteFile(clearFile, b.Bytes(), 0o600) == nil {
			_ = os.Chmod(clearFile, 0o600)
		}
	} else if exists(clearFile) {
		_ = os.Remove(clearFile)
	}

	for _, e := range out {
		name := e.str("username", "")
		r, _ := e.get("role")
		isAdm := r == any("admin")
		shell, grp := "/sbin/nologin", "omnidrive"
		if isAdm {
			shell, grp = "/bin/bash", "root"
		}
		if rc, _, _ := runCmd("", "id", name); rc != 0 {
			runCmd("", "adduser", "-D", "-H", "-h", u.rootDir, "-s", shell, "-G", grp, name)
		} else {
			runCmd("", "usermod", "-s", shell, "-g", grp, name)
		}
		p, hasPlain := plain[name]
		if isAdm {
			switch {
			case e.truthy("crypt_hash", false):
				runCmd(name+":"+pyStr(e.m["crypt_hash"])+"\n", "chpasswd", "-e")
			case hasPlain:
				runCmd(name+":"+p+"\n", "chpasswd")
			default:
				uWarn(fmt.Sprintf("Admin %s has no stored system hash: SFTP/FTP login unavailable until you set a new password.", name))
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
				uWarn(fmt.Sprintf("User %s is missing from the Samba database: enter a new password in the add-on configuration to recreate the SMB login.", name))
			}
		}
		st := status[name]
		if st == "" {
			st = "?"
		}
		uInfo(fmt.Sprintf("Provisioned account: %s (role=%s, status=%s)", name, pyStr(r), st))
	}
	return 0
}
