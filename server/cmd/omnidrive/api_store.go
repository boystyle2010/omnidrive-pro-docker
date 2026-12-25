package main

// The API's data: options.json (users, shares), share permissions, paths, wrong-password lockout, audit log and
// commands run as the file owner (PUID / PGID). Same files and rules as the Python API had.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// ---- Errors that pick the HTTP status, like the Python exception classes -------------------------------

type apiErrKind int

const (
	errValue    apiErrKind = iota + 1 // ValueError
	errPerm                           // PermissionError
	errNotFound                       // FileNotFoundError
	errOther                          // any other exception
)

type apiErr struct {
	kind apiErrKind
	msg  string
}

func (e *apiErr) Error() string { return e.msg }

func valueErr(msg string) error    { return &apiErr{errValue, msg} }
func permErr(msg string) error     { return &apiErr{errPerm, msg} }
func notFoundErr(msg string) error { return &apiErr{errNotFound, msg} }

// kindOf maps an error to its Python class (os errors: PermissionError / FileNotFoundError / OSError).
func kindOf(err error) apiErrKind {
	var ae *apiErr
	if errors.As(err, &ae) {
		return ae.kind
	}
	if errors.Is(err, os.ErrPermission) {
		return errPerm
	}
	if errors.Is(err, os.ErrNotExist) {
		return errNotFound
	}
	return errOther
}

// isOSErr: Python's OSError (PermissionError and FileNotFoundError are OSErrors too).
func isOSErr(err error) bool {
	var pe *os.PathError
	var le *os.LinkError
	var se syscall.Errno
	k := kindOf(err)
	return k == errPerm || k == errNotFound || errors.As(err, &pe) || errors.As(err, &le) || errors.As(err, &se)
}

// ---- options.json ---------------------------------------------------------------------------------------

type configCache struct {
	mu    sync.Mutex
	key   string
	value *omap
}

// config reads options.json (cached until the file changes); {} when it is missing or broken, like get_config().
func (a *apiServer) config() *omap {
	st, err := os.Stat(a.c.ConfigPath)
	if err != nil {
		return newOmap()
	}
	key := statKey(st)
	if a.c.UsersFile != "" {
		key += "/"
		if us, err := os.Stat(a.c.UsersFile); err == nil {
			key += statKey(us)
		}
	}
	a.cfg.mu.Lock()
	defer a.cfg.mu.Unlock()
	if a.cfg.key == key && a.cfg.value != nil {
		return a.cfg.value
	}
	data, err := os.ReadFile(a.c.ConfigPath)
	if err != nil {
		return newOmap()
	}
	v, err := decodeOrdered(data)
	o, ok := v.(*omap)
	if err != nil || !ok {
		return newOmap()
	}
	if a.c.UsersFile != "" {
		o = a.overlayUsers(o)
	}
	a.cfg.key, a.cfg.value = key, o
	return o
}

func statKey(st os.FileInfo) string {
	key := st.ModTime().String() + "|" + strconv.FormatInt(st.Size(), 10)
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		key += "|" + strconv.FormatUint(s.Ino, 10)
	}
	return key
}

// freshConfig reads options.json again for an edit (without users.json in the add-on) (the cached copy is shared and never changed in place).
func (a *apiServer) freshConfig() *omap {
	data, err := os.ReadFile(a.c.ConfigPath)
	if err != nil {
		return newOmap()
	}
	v, err := decodeOrdered(data)
	if o, ok := v.(*omap); ok && err == nil {
		return o
	}
	return newOmap()
}

func (a *apiServer) saveConfig(cfg *omap) error {
	if a.isHA() {
		return a.haSaveConfig(cfg)
	}
	return writeFileAtomic(a.c.ConfigPath, pyDumpIndent2(cfg), 0o600)
}

func objList(o *omap, k string) []*omap {
	v, _ := o.get(k)
	arr, _ := v.([]any)
	out := make([]*omap, 0, len(arr))
	for _, x := range arr {
		if m, ok := x.(*omap); ok {
			out = append(out, m)
		}
	}
	return out
}

func (a *apiServer) users() []*omap { return objList(a.config(), "users") }

func (a *apiServer) userRole(username string) string {
	for i, u := range a.users() {
		if n, ok := u.m["username"].(string); ok && n == username {
			v, _ := u.get("role")
			r := ""
			if pyTruthy(v) {
				r = strings.ToLower(strings.TrimSpace(pyStr(v)))
			}
			if r == "admin" || r == "user" {
				return r
			}
			if i == 0 {
				return "admin"
			}
			return "user"
		}
	}
	return "user"
}

func (a *apiServer) isAdmin(username string) bool {
	return username != "" && a.userRole(username) == "admin"
}

func (a *apiServer) userExists(username string) bool {
	for _, u := range a.users() {
		if n, ok := u.m["username"].(string); ok && n == username {
			return true
		}
	}
	return false
}

// ---- Shares ---------------------------------------------------------------------------------------------

type shareInfo struct {
	Name         string
	Path         string // real path
	ReadOnly     bool
	AllowedUsers []string
	AdminOnly    bool
}

func shareEnabled(s *omap) bool {
	v, ok := s.get("enabled")
	if !ok {
		return true
	}
	b, isBool := v.(bool)
	return !(isBool && !b)
}

func allowedUsers(s *omap) []string {
	v, _ := s.get("allowed_users")
	if !pyTruthy(v) {
		return []string{}
	}
	arr, _ := v.([]any)
	out := []string{}
	for _, x := range arr {
		if !pyTruthy(x) {
			continue
		}
		if t := strings.TrimSpace(pyStr(x)); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// smbReserved: names Samba (or the [OmniDrive] share of all folders) uses itself. A second [OmniDrive] section would
// take over its "wide links = yes" and let plain users follow links out of the share.
var smbReserved = map[string]bool{"global": true, "homes": true, "printers": true, "omnidrive": true}

// skippedShares: the entries of "shares" that are turned on but not served, with the reason. Same rules as
// share_list() in entrypoint.sh (links at the root, smb.conf): change both.
func skippedShares(cfg *omap) map[*omap]string {
	skip, seen := map[*omap]string{}, map[string]bool{}
	for _, s := range objList(cfg, "shares") {
		if !shareEnabled(s) {
			continue
		}
		// str() writes null as "None" (Python): here null is empty
		name, p := s.str("name", ""), s.str("path", "")
		if v, _ := s.get("name"); v == nil {
			name = ""
		}
		if v, _ := s.get("path"); v == nil {
			p = ""
		}
		key := asciiLower(strings.TrimSpace(name))
		switch {
		case key == "" || key == "." || key == ".." || strings.ContainsAny(name, "[]/") || hasControl(name):
			skip[s] = "the name is empty or has characters that are not allowed"
		case smbReserved[key]:
			skip[s] = "the name is reserved"
		case !strings.HasPrefix(p, "/") || hasControl(p):
			skip[s] = "the path is empty or not an absolute path"
		case seen[key]:
			skip[s] = "another share has the same name (upper / lower case does not count)"
		default:
			seen[key] = true
		}
	}
	return skip
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 32 || r == 127 })
}

// asciiLower is jq's ascii_downcase.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return r
	}, s)
}

// shareMap is get_share_map(): the shares a request can reach, in options.json order, then host_system and
// the /mnt/<name> mounts (admins only until declared).
func (a *apiServer) shareMap() (map[string]*shareInfo, []string) {
	m := map[string]*shareInfo{}
	order := []string{}
	add := func(s *shareInfo) {
		if _, ok := m[s.Name]; !ok {
			order = append(order, s.Name)
		}
		m[s.Name] = s
	}
	offNames, offPaths := map[string]bool{}, map[string]bool{}
	cfg := a.config()
	skip := skippedShares(cfg)
	for _, s := range objList(cfg, "shares") {
		name := strings.TrimSpace(s.str("name", ""))
		if name == "" || skip[s] != "" {
			continue
		}
		if !shareEnabled(s) {
			offNames[name] = true
			offPaths[realpath(s.str("path", ""))] = true
			continue
		}
		add(&shareInfo{Name: name, Path: realpath(s.str("path", "")), ReadOnly: s.truthy("read_only", false),
			AllowedUsers: allowedUsers(s), AdminOnly: s.truthy("admin_only", false)})
	}
	if exists(filepath.Join(a.c.Root, "host_system")) {
		add(&shareInfo{Name: "host_system", Path: realpath(a.c.HostRoot), AllowedUsers: []string{}, AdminOnly: true})
	}
	if isDir(a.c.MntDir) {
		for _, d := range listNames(a.c.MntDir) {
			full := filepath.Join(a.c.MntDir, d)
			if _, dup := m[d]; isDir(full) && !dup && !offNames[d] && !offPaths[realpath(full)] {
				add(&shareInfo{Name: d, Path: realpath(full), AllowedUsers: []string{}, AdminOnly: true})
			}
		}
	}
	return m, order
}

func (a *apiServer) canAccessShare(username, share string, write bool) bool {
	smap, _ := a.shareMap()
	return a.canAccessIn(smap, username, share, write)
}

func (a *apiServer) canAccessIn(smap map[string]*shareInfo, username, share string, write bool) bool {
	info := smap[share]
	if info == nil {
		return false
	}
	if write && info.ReadOnly {
		return false
	}
	if a.isAdmin(username) {
		return true
	}
	if info.AdminOnly {
		return false
	}
	if len(info.AllowedUsers) == 0 {
		return true
	}
	for _, u := range info.AllowedUsers {
		if u == username {
			return true
		}
	}
	return false
}

func (a *apiServer) allowedShares(username string) []string {
	smap, order := a.shareMap()
	out := []string{}
	for _, n := range order {
		if a.canAccessIn(smap, username, n, false) {
			out = append(out, n)
		}
	}
	return out
}

// ---- Paths ----------------------------------------------------------------------------------------------

// pyUnquote is urllib.parse.unquote: %XX decoded, bad escapes kept, invalid UTF-8 replaced.
func pyUnquote(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			n, _ := strconv.ParseUint(s[i+1:i+3], 16, 8)
			b = append(b, byte(n))
			i += 2
			continue
		}
		b = append(b, s[i])
	}
	if utf8.Valid(b) {
		return string(b)
	}
	var out strings.Builder
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			out.WriteRune('�')
		} else {
			out.WriteRune(r)
		}
		b = b[size:]
	}
	return out.String()
}

func isHex(c byte) bool {
	return ('0' <= c && c <= '9') || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
}

// normReqPath: the path nginx serves for a request URI (decode, merge //, resolve . and ..).
func normReqPath(raw string) string {
	if raw == "" {
		raw = "/"
	}
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		raw = raw[:i]
	}
	if i := strings.IndexByte(raw, '#'); i >= 0 {
		raw = raw[:i]
	}
	p := pyUnquote(raw)
	return path.Clean("/" + strings.TrimLeft(p, "/"))
}

// safeResolve: a path under the root (the API decodes the path it is given once more, like safe_resolve).
func (a *apiServer) safeResolve(rel string) (string, error) {
	if rel == "" {
		rel = "/"
	}
	clean := strings.TrimLeft(pyUnquote(rel), "/")
	full := filepath.Join(a.c.Root, clean)
	if full != a.c.Root && !strings.HasPrefix(full, a.c.Root+"/") {
		return "", valueErr("Invalid path")
	}
	return full, nil
}

// verifyUserPath: the share must allow the user (and writing, when asked) and the real path must stay inside it.
func (a *apiServer) verifyUserPath(username, rel string, write bool) (string, error) {
	full, err := a.safeResolve(rel)
	if err != nil {
		return "", err
	}
	if full == a.c.Root {
		if write {
			return "", permErr("Cannot modify root directory")
		}
		return full, nil
	}
	relp := strings.TrimLeft(full[len(a.c.Root):], "/")
	share := strings.SplitN(relp, "/", 2)[0]
	smap, _ := a.shareMap()
	if !a.canAccessIn(smap, username, share, write) {
		return "", permErr("Access denied to share '" + share + "'")
	}
	shareReal := smap[share].Path
	real := realpath(full)
	if shareReal != "/" && real != shareReal && !strings.HasPrefix(real, shareReal+"/") {
		return "", permErr("Path escapes allowed share boundary")
	}
	return full, nil
}

// realpath is Python's os.path.realpath (not strict): every link is followed, even one whose target is missing,
// one part at a time like Python, so ".." in a link target is resolved after the link; missing parts are kept.
func realpath(p string) string {
	if !filepath.IsAbs(p) {
		wd, _ := os.Getwd()
		p = filepath.Join(wd, p)
	}
	rest := strings.Split(p, "/")
	resolved := "/"
	seen := map[string]bool{} // link + what is left: the same twice = a loop
	for len(rest) > 0 {
		comp := rest[0]
		rest = rest[1:]
		switch comp {
		case "", ".":
			continue
		case "..":
			resolved = filepath.Dir(resolved)
			continue
		}
		next := filepath.Join(resolved, comp)
		st, err := os.Lstat(next)
		if err != nil || st.Mode()&os.ModeSymlink == 0 {
			resolved = next
			continue
		}
		state := next + "\x00" + strings.Join(rest, "/")
		if seen[state] || len(seen) > 4096 { // loop: Python keeps the link and the rest as they are
			return filepath.Join(append([]string{next}, rest...)...)
		}
		seen[state] = true
		target, err := os.Readlink(next)
		if err != nil {
			resolved = next
			continue
		}
		if strings.HasPrefix(target, "/") {
			resolved = "/"
		}
		rest = append(strings.Split(target, "/"), rest...)
	}
	return resolved
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func lexists(p string) bool { _, err := os.Lstat(p); return err == nil }

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

func isFile(p string) bool { st, err := os.Stat(p); return err == nil && st.Mode().IsRegular() }

func listNames(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(ents))
	for _, e := range ents {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

// writeFileAtomic: temp file + rename, mode set before the rename (json.dump + os.replace in the Python API).
func writeFileAtomic(name string, data []byte, mode os.FileMode) error {
	tmp := name + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	_ = os.Chmod(tmp, mode)
	return os.Rename(tmp, name)
}

// pyJSON is json.dumps(v) with Python's default separators (", " and ": "); used for small state files.
func pyJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// ---- Wrong password lockout (10 failures in 300 s per key) ----------------------------------------------

type lockout struct {
	mu    sync.Mutex
	fails map[string][]time.Time
	held  map[string]*heldKey // keys being checked right now
}

type heldKey struct {
	mu    sync.Mutex
	users int // holding or waiting; 0 = dropped from the map
}

const (
	maxLoginFails = 10
	loginWindow   = 300 * time.Second
)

// attempt is one try at a secret. The key is held from the lockout check until the result is counted, so tries sent at
// the same time go one after the other: without that every request of a burst passes the check before the first
// failure is counted, and all of them are tried. verify says whether the secret is right, and when it is not, whether
// that counts as a wrong guess. verify must not start another attempt.
func (l *lockout) attempt(key string, verify func() (ok, wrong bool)) (ok, locked bool) {
	defer l.hold(key)()
	if l.locked(key) {
		return false, true
	}
	ok, wrong := verify()
	if ok {
		l.ok(key)
	} else if wrong {
		l.failed(key)
	}
	return ok, false
}

// hold waits until nobody else holds key; the returned function lets it go.
func (l *lockout) hold(key string) func() {
	l.mu.Lock()
	if l.held == nil {
		l.held = map[string]*heldKey{}
	}
	h := l.held[key]
	if h == nil {
		h = &heldKey{}
		l.held[key] = h
	}
	h.users++
	l.mu.Unlock()
	h.mu.Lock()
	return func() {
		h.mu.Unlock()
		l.mu.Lock()
		if h.users--; h.users == 0 {
			delete(l.held, key)
		}
		l.mu.Unlock()
	}
}

func (l *lockout) locked(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	recent := l.fails[key][:0:0]
	for _, t := range l.fails[key] {
		if now.Sub(t) < loginWindow {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(l.fails, key)
	} else {
		l.fails[key] = recent
	}
	return len(recent) >= maxLoginFails
}

func (l *lockout) failed(key string) {
	l.mu.Lock()
	l.fails[key] = append(l.fails[key], time.Now())
	l.mu.Unlock()
}

func (l *lockout) ok(key string) {
	l.mu.Lock()
	delete(l.fails, key)
	l.mu.Unlock()
}

// ---- Audit log ------------------------------------------------------------------------------------------

func (a *apiServer) audit(user, method, p string, status int, ip string) {
	if user == "" {
		user = "web"
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(struct {
		Time   string `json:"time"`
		User   string `json:"user"`
		Method string `json:"method"`
		Path   string `json:"path"`
		Status int    `json:"status"`
		IP     string `json:"ip"`
	}{time.Now().Format("2006-01-02 15:04:05"), user, method, pyUnquote(p), status, ip})
	a.auditMu.Lock()
	defer a.auditMu.Unlock()
	a.auditRotate()
	f, err := os.OpenFile(a.auditFile(), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o640)
	if err != nil {
		return
	}
	f.Write(b.Bytes())
	f.Close()
}

func (a *apiServer) auditFile() string { return filepath.Join(a.c.DataDir, "audit.jsonl") }

// auditMax: at this size audit.jsonl becomes audit.jsonl.1 (the one before is dropped): 2 files of 10 MB at most.
var auditMax int64 = 10 << 20

// auditRotate (auditMu held). The web server keeps audit.jsonl open and, no longer root, could not open a new one: the
// file is copied and emptied, never renamed. Both write with O_APPEND, so they go on at the new end. Lines written
// during the copy are copied too; only one written between the last read and the truncate (microseconds) could be lost.
func (a *apiServer) auditRotate() {
	st, err := os.Stat(a.auditFile())
	if err != nil || st.Size() < auditMax {
		return
	}
	src, err := os.Open(a.auditFile())
	if err != nil {
		return
	}
	defer src.Close()
	old := a.auditFile() + ".1"
	dst, err := os.OpenFile(old+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		log.Printf("audit log: %v", err)
		return
	}
	_, err = io.Copy(dst, src)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(old+".tmp", old)
	}
	if err != nil { // e.g. disk full: keep the log as it is
		os.Remove(old + ".tmp")
		log.Printf("audit log: %v", err)
		return
	}
	_ = os.Truncate(a.auditFile(), 0)
}

// auditLoop: file requests are logged by the web server, so the size is also checked without any API entry.
func (a *apiServer) auditLoop() {
	for range time.Tick(time.Minute) {
		a.auditMu.Lock()
		a.auditRotate()
		a.auditMu.Unlock()
	}
}

func (a *apiServer) auditClear() error {
	a.auditMu.Lock()
	defer a.auditMu.Unlock()
	if err := os.Remove(a.auditFile() + ".1"); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(a.auditFile(), nil, 0o640)
}

// auditTail: the newest 4 MB of the log (audit.jsonl.1 + audit.jsonl), whole lines.
func (a *apiServer) auditTail() ([]byte, error) {
	const most = 4 << 20
	a.auditMu.Lock()
	defer a.auditMu.Unlock()
	cur, cut, err := fileTail(a.auditFile(), most)
	if err != nil {
		return nil, err
	}
	if !cut && len(cur) < most {
		if old, _, err := fileTail(a.auditFile()+".1", int64(most-len(cur))); err == nil {
			cur = append(old, cur...)
		}
	}
	return cur, nil
}

// fileTail: the last n bytes of a file, without the line they may start in the middle of (cut = there was more).
func fileTail(name string, n int64) (data []byte, cut bool, err error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	off := st.Size() - n
	if off > 0 {
		if _, err := f.Seek(off-1, io.SeekStart); err != nil { // one more byte: a line may start right at off
			return nil, false, err
		}
	}
	if data, err = io.ReadAll(f); err != nil || off <= 0 {
		return data, false, err
	}
	return data[bytes.IndexByte(data, '\n')+1:], true, nil
}

// ---- Commands as the file owner -------------------------------------------------------------------------

var secretEnv = map[string]bool{"SUPERVISOR_TOKEN": true, "HASSIO_TOKEN": true, "INGRESS_TOKEN": true, "OMNI_PASS": true}

// asUser makes cmd run as PUID / PGID with no extra groups (run_as_kwargs), unless RUN_AS_ROOT.
func (a *apiServer) asUser(cmd *exec.Cmd) {
	if a.c.RunAsRoot {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: a.c.UID, Gid: a.c.GID, Groups: []uint32{}}}
}

func (a *apiServer) childEnv() []string {
	out := []string{}
	for _, kv := range os.Environ() {
		k := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			k = kv[:i]
		}
		if secretEnv[k] || (!a.c.RunAsRoot && k == "HOME") {
			continue
		}
		out = append(out, kv)
	}
	if !a.c.RunAsRoot {
		out = append(out, "HOME=/tmp")
	}
	return out
}

func (a *apiServer) userTest(flag, p string) bool {
	if a.c.RunAsRoot {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "test", flag, p)
	a.asUser(cmd)
	return cmd.Run() == nil
}

func (a *apiServer) userCanRead(p string) bool  { return a.userTest("-r", p) }
func (a *apiServer) userCanWrite(p string) bool { return a.userTest("-w", p) }

// duBytes: du -sk (8 s at most); ok false when du fails or times out.
func duBytes(p string) (int64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "du", "-sk", p).Output()
	if err != nil {
		return 0, false
	}
	f := strings.Fields(string(out))
	if len(f) == 0 {
		return 0, false
	}
	n, err := strconv.ParseInt(f[0], 10, 64)
	if err != nil {
		return 0, false
	}
	return n * 1024, true
}

var reShareName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,63}$`)
