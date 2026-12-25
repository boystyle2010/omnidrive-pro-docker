package main

// API work on files and settings: share links + zip downloads, permissions, git status, storage, the v1 folder
// list / picture / Home OS backup, quick zip, the web terminal, password change and Shared folders.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"os/user"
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

// ---- Share links (shares.json) --------------------------------------------------------------------------

func (a *apiServer) sharesFile() string { return filepath.Join(a.c.DataDir, "shares.json") }

const maxShareLinks = 500 // live links per user (shares.json is read and written whole)

func shareAlive(v *omap, t float64) bool {
	mu, _ := pyInt(orZero(v.m["max_uses"]))
	uses, _ := pyInt(orZero(v.m["uses"]))
	exp := pyFloat(v.m["exp"])
	return exp > t && (mu == 0 || uses < mu)
}

func orZero(v any) any {
	if !pyTruthy(v) {
		return json.Number("0")
	}
	return v
}

func pyFloat(v any) float64 {
	switch t := v.(type) {
	case json.Number:
		f, _ := t.Float64()
		return f
	case int64:
		return float64(t)
	case int:
		return float64(t)
	case bool:
		if t {
			return 1
		}
	}
	return 0
}

// loadShares: the live links (expired / used up ones are dropped from the file).
func (a *apiServer) loadShares() *omap {
	a.shareMu.Lock()
	defer a.shareMu.Unlock()
	return a.loadSharesLocked()
}

func (a *apiServer) loadSharesLocked() *omap {
	b, err := os.ReadFile(a.sharesFile())
	if err != nil {
		return newOmap()
	}
	v, err := decodeOrdered(b)
	data, ok := v.(*omap)
	if err != nil || !ok {
		return newOmap()
	}
	t := float64(time.Now().UnixNano()) / 1e9
	clean := newOmap()
	for _, k := range data.keys {
		if e, ok := data.m[k].(*omap); ok && shareAlive(e, t) {
			clean.set(k, e)
		} else if !ok {
			return newOmap() // Python: v.get on a non-object fails and the whole load gives {}
		}
	}
	if len(clean.keys) != len(data.keys) {
		a.saveSharesLocked(clean)
	}
	return clean
}

func (a *apiServer) saveSharesLocked(d *omap) {
	_ = writeFileAtomic(a.sharesFile(), pyDumpIndent2(d), 0o600)
}

func hashSharePw(password, salt string) (string, string) {
	if salt == "" {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		salt = hex.EncodeToString(b)
	}
	sb, _ := hex.DecodeString(salt)
	key, _ := pbkdf2.Key(sha256.New, password, sb, 200000, 32)
	return salt, hex.EncodeToString(key)
}

func checkSharePw(info *omap, password string) bool {
	salt, expected := info.str("pw_salt", ""), info.str("pw_hash", "")
	if !pyTruthy(info.m["pw_salt"]) || !pyTruthy(info.m["pw_hash"]) {
		return true
	}
	_, got := hashSharePw(password, salt)
	return hmac.Equal([]byte(got), []byte(expected))
}

func (a *apiServer) consumeShareUse(token string) bool {
	a.shareMu.Lock()
	defer a.shareMu.Unlock()
	data := a.loadSharesLocked()
	info, _ := data.m[token].(*omap)
	if info == nil {
		return false
	}
	mu, _ := pyInt(orZero(info.m["max_uses"]))
	uses, _ := pyInt(info.m["uses"])
	if mu > 0 && uses >= mu {
		return false
	}
	info.set("uses", json.Number(strconv.FormatInt(uses+1, 10)))
	a.saveSharesLocked(data)
	return true
}

// contentDisposition: attachment with an ASCII fallback name and the UTF-8 name.
func contentDisposition(fname string) string {
	var b strings.Builder
	for _, r := range fname {
		if r >= 32 && r < 127 && r != '"' && r != '\\' && r != ';' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	ascii := b.String()
	if ascii == "" {
		ascii = "download"
	}
	return `attachment; filename="` + ascii + `"; filename*=UTF-8''` + pyQuote(fname, "/")
}

// ---- Zip of a selection ---------------------------------------------------------------------------------

type zipJob struct {
	user  string
	paths []any
	exp   time.Time
}

type zipPlan struct {
	parent string
	names  []string
	total  int64
}

func (a *apiServer) zipPlan(username string, raw any) (*zipPlan, error) {
	paths, ok := raw.([]any)
	if !ok || len(paths) == 0 {
		return nil, valueErr("Nothing selected")
	}
	if len(paths) > 500 {
		return nil, valueErr("Too many items selected (max 500)")
	}
	pl := &zipPlan{}
	seen := map[string]bool{}
	first := true
	for _, rp := range paths {
		full, err := a.verifyUserPath(username, strings.TrimRight(pyStr(rp), "/"), false)
		if err != nil {
			if kindOf(err) == errPerm {
				return nil, valueErr(err.Error())
			}
			return nil, valueErr("Invalid path")
		}
		name, par := filepath.Base(full), filepath.Dir(full)
		if full == a.c.Root || strings.TrimRight(full, "/") == strings.TrimRight(a.c.Root, "/") {
			return nil, valueErr("Invalid path")
		}
		if first {
			pl.parent, first = par, false
		} else if par != pl.parent {
			return nil, valueErr("Select items from a single folder")
		}
		real := realpath(full)
		if !exists(real) || !a.userCanRead(real) {
			return nil, valueErr("Cannot read: " + name)
		}
		if isDir(real) {
			sz, ok := zipBytes(real, a.c.ShareZipMax)
			if !ok {
				return nil, valueErr("A selected folder is too large to measure")
			}
			pl.total += sz
		} else if st, err := os.Stat(real); err == nil {
			pl.total += st.Size()
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		pl.names = append(pl.names, name)
	}
	if pl.total > a.c.ShareZipMax {
		return nil, valueErr(fmt.Sprintf("Selection is too large (limit %d MB)", a.c.ShareZipMax/(1024*1024)))
	}
	return pl, nil
}

func (a *apiServer) zipJobCreate(user string, raw any) (string, *zipPlan, error) {
	pl, err := a.zipPlan(user, raw)
	if err != nil {
		return "", nil, err
	}
	paths, _ := raw.([]any)
	a.zipMu.Lock()
	defer a.zipMu.Unlock()
	for k, v := range a.zipJobs {
		if v.exp.Before(time.Now()) {
			delete(a.zipJobs, k)
		}
	}
	mine, oldest := 0, ""
	for k, v := range a.zipJobs {
		if v.user == user {
			mine++
			if oldest == "" || v.exp.Before(a.zipJobs[oldest].exp) {
				oldest = k
			}
		}
	}
	if mine >= maxZipJobs {
		delete(a.zipJobs, oldest)
	}
	tok := tokenURLSafe(18)
	a.zipJobs[tok] = &zipJob{user: user, paths: paths, exp: time.Now().Add(120 * time.Second)}
	return tok, pl, nil
}

const (
	maxZipJobs  = 20               // prepared, not yet downloaded selections per user
	maxZips     = 3                // zips made at the same time (each up to ShareZipMax in /tmp)
	zipSlotWait = 60 * time.Second // then "busy"
)

var (
	errZipBusy  = errors.New("Too many zip downloads at once. Try again in a minute.")
	errZipEmpty = errors.New("There is nothing to put in the zip.")
	errZipTime  = errors.New("Making the zip took too long. Download smaller parts instead.")
	errZip      = errors.New("Could not create the zip file.")
)

// zipBytes: what zip would read from a folder: every name counts in full (du counts a hard linked file once and a
// sparse file by its blocks, zip stores each whole). Links are stored as links. Stops as soon as the sum is over limit;
// ok false when the folder cannot be measured in 8 s.
func zipBytes(root string, limit int64) (total int64, ok bool) {
	end := time.Now().Add(8 * time.Second)
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // zip cannot read it either
		}
		if time.Now().After(end) {
			return context.DeadlineExceeded
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
			}
		}
		if total > limit {
			return fs.SkipAll
		}
		return nil
	})
	return total, err == nil
}

// runZip runs a zip command and tells what went wrong. Exit code 18 = some files could not be read, the rest is in the
// archive: skipped is true then. On a timeout zip is asked to stop first, so it removes its temporary file.
func runZip(ctx context.Context, cmd *exec.Cmd) (skipped bool, err error) {
	var out capWriter
	out.max = 4 << 10
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return false, errZipTime
	}
	if err == nil {
		return false, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch ee.ExitCode() {
		case 18:
			return true, nil
		case 12:
			return false, errZipEmpty
		}
	}
	log.Printf("zip in %s: %v: %s", cmd.Dir, err, strings.TrimSpace(out.String()))
	return false, errZip
}

// capWriter keeps the first max bytes and drops the rest (the program writing goes on).
type capWriter struct {
	b   bytes.Buffer
	max int
	cut bool
}

func (c *capWriter) Write(p []byte) (int, error) {
	if room := c.max - c.b.Len(); len(p) > room {
		c.b.Write(p[:room])
		c.cut = true
	} else {
		c.b.Write(p)
	}
	return len(p), nil
}

func (c *capWriter) String() string { return c.b.String() }

// makeZip runs zip as the file owner into a fresh temp folder; the caller removes dir (nothing is left on an error).
func (a *apiServer) makeZip(cwd string, args []string, timeout time.Duration) (dir, zipPath string, err error) {
	select {
	case a.zipSem <- struct{}{}:
		defer func() { <-a.zipSem }()
	case <-time.After(zipSlotWait):
		return "", "", errZipBusy
	}
	dir, err = os.MkdirTemp("", "odpzip")
	if err != nil {
		log.Printf("zip: %v", err)
		return "", "", errZip
	}
	if !a.c.RunAsRoot {
		_ = os.Chown(dir, int(a.c.UID), int(a.c.GID))
	}
	zipPath = filepath.Join(dir, "out.zip")
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// args name the archive "@ZIP@"
	cmd := exec.CommandContext(ctx, "zip", replaceArg(append([]string{"-r", "-y", "-q"}, args...), "@ZIP@", zipPath)...)
	cmd.Dir = cwd
	a.asUser(cmd)
	skipped, err := runZip(ctx, cmd)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	if skipped {
		log.Printf("zip in %s: some files could not be read and are not in the archive", cwd)
	}
	return dir, zipPath, nil
}

func replaceArg(args []string, from, to string) []string {
	out := make([]string, len(args))
	for i, s := range args {
		if s == from {
			s = to
		}
		out[i] = s
	}
	return out
}

// ---- Permissions ----------------------------------------------------------------------------------------

func (a *apiServer) permTarget(username, rel string) (string, os.FileInfo, error) {
	full, err := a.verifyUserPath(username, strings.TrimRight(rel, "/"), true)
	if err != nil {
		return "", nil, err
	}
	if strings.TrimRight(full, "/") == strings.TrimRight(a.c.Root, "/") {
		return "", nil, valueErr("Invalid path")
	}
	st, err := os.Lstat(full)
	if err != nil {
		return "", nil, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return "", nil, valueErr("This is a link to a shared folder. Open it and change the items inside instead.")
	}
	return full, st, nil
}

// fileMode is stat.filemode(mode)[1:] (rwx with s / S / t / T).
func fileMode(m uint32) string {
	b := []byte("---------")
	bits := []uint32{0o400, 0o200, 0o100, 0o040, 0o020, 0o010, 0o004, 0o002, 0o001}
	chars := "rwxrwxrwx"
	for i, bit := range bits {
		if m&bit != 0 {
			b[i] = chars[i]
		}
	}
	special := func(i int, bit uint32, on, off byte) {
		if m&bit != 0 {
			if b[i] == 'x' {
				b[i] = on
			} else {
				b[i] = off
			}
		}
	}
	special(2, 0o4000, 's', 'S')
	special(5, 0o2000, 's', 'S')
	special(8, 0o1000, 't', 'T')
	return string(b)
}

type permInfoOut struct {
	OK       bool   `json:"ok"`
	Name     string `json:"name"`
	IsDir    bool   `json:"is_dir"`
	Mode     string `json:"mode"`
	Symbolic string `json:"symbolic"`
	Owner    string `json:"owner"`
	Group    string `json:"group"`
	UID      uint32 `json:"uid"`
	GID      uint32 `json:"gid"`
}

func (a *apiServer) permInfo(username, rel string) (*permInfoOut, error) {
	full, st, err := a.permTarget(username, rel)
	if err != nil {
		return nil, err
	}
	sys := st.Sys().(*syscall.Stat_t)
	owner, group := strconv.Itoa(int(sys.Uid)), strconv.Itoa(int(sys.Gid))
	if u, err := user.LookupId(owner); err == nil {
		owner = u.Username
	}
	if g, err := user.LookupGroupId(group); err == nil {
		group = g.Name
	}
	return &permInfoOut{true, filepath.Base(full), st.IsDir(), fmt.Sprintf("%04o", sys.Mode&0o7777), fileMode(sys.Mode & 0o7777),
		owner, group, sys.Uid, sys.Gid}, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

type permSetOut struct {
	OK      bool   `json:"ok"`
	Changed int    `json:"changed"`
	Failed  int    `json:"failed"`
	Mode    string `json:"mode"`
}

func (a *apiServer) permApply(username, rel, modeStr string, recursive bool, scope, owner, group string) (*permSetOut, error) {
	modeStr = strings.TrimSpace(modeStr)
	if len(modeStr) < 3 || len(modeStr) > 4 || strings.Trim(modeStr, "01234567") != "" {
		return nil, valueErr("Mode must be 3 or 4 octal digits (e.g. 644 or 0755)")
	}
	mode, _ := strconv.ParseUint(modeStr, 8, 32)
	uid, gid := -1, -1
	if (owner != "" || group != "") && !a.c.RunAsRoot {
		return nil, permErr("Changing owner/group requires ROOT_ACCESS=true in docker-compose.yml.")
	}
	if owner != "" {
		if isDigits(owner) {
			uid, _ = strconv.Atoi(owner)
		} else if u, err := user.Lookup(owner); err == nil {
			uid, _ = strconv.Atoi(u.Uid)
		} else {
			return nil, valueErr("Unknown owner or group name")
		}
	}
	if group != "" {
		if isDigits(group) {
			gid, _ = strconv.Atoi(group)
		} else if g, err := user.LookupGroup(group); err == nil {
			gid, _ = strconv.Atoi(g.Gid)
		} else {
			return nil, valueErr("Unknown owner or group name")
		}
	}
	full, st, err := a.permTarget(username, rel)
	if err != nil {
		return nil, err
	}
	targets := []string{full}
	recursive = recursive && st.IsDir()
	if recursive {
		tooMany := errors.New("too many")
		err := filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
			if err != nil || p == full {
				return nil
			}
			targets = append(targets, p)
			if len(targets) > 200000 {
				return tooMany
			}
			return nil
		})
		if err == tooMany {
			return nil, valueErr("Too many items (limit 200,000)")
		}
	}
	out := &permSetOut{OK: true, Mode: fmt.Sprintf("%04o", mode)}
	for _, t := range targets {
		lst, err := os.Lstat(t)
		if err != nil {
			out.Failed++
			continue
		}
		if lst.Mode()&os.ModeSymlink != 0 {
			continue
		}
		isd := lst.IsDir()
		if recursive && ((scope == "files" && isd) || (scope == "dirs" && !isd)) {
			continue
		}
		if uid != -1 || gid != -1 {
			if err := os.Lchown(t, uid, gid); err != nil {
				out.Failed++
				continue
			}
		}
		if err := syscall.Chmod(t, uint32(mode)); err != nil {
			out.Failed++
			continue
		}
		out.Changed++
	}
	return out, nil
}

// ---- Git status (as nobody, hooks and fsmonitor off: a hostile .git/config cannot run commands) ---------

func gitOut(args []string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	full := append([]string{"-c", "safe.directory=*", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null",
		"-c", "core.untrackedCache=false", "--no-optional-locks"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	p := os.Getenv("PATH")
	if p == "" {
		p = "/usr/sbin:/usr/bin:/sbin:/bin"
	}
	cmd.Env = []string{"PATH=" + p, "HOME=/tmp", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"}
	cmd.Dir = "/tmp"
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534, Groups: []uint32{}}}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	if !utf8.Valid(out) {
		return "", errors.New("not UTF-8")
	}
	return string(out), nil
}

func (a *apiServer) gitStatus(user, rel string) (map[string]any, error) {
	full, err := a.verifyUserPath(user, rel, false)
	if err != nil {
		return nil, err
	}
	target := realpath(full)
	if !isDir(target) {
		target = filepath.Dir(target)
	}
	top, err := gitOut([]string{"-C", target, "rev-parse", "--show-toplevel"}, 4*time.Second)
	if err != nil {
		return nil, err
	}
	top = strings.TrimSpace(top)
	branch, err := gitOut([]string{"-C", target, "rev-parse", "--abbrev-ref", "HEAD"}, 4*time.Second)
	if err != nil {
		return nil, err
	}
	porcelain, err := gitOut([]string{"-C", target, "status", "--porcelain", "-uall", "--ignore-submodules=all"}, 5*time.Second)
	if err != nil {
		return nil, err
	}
	relTop, err := filepath.Rel(top, target)
	if err != nil {
		return nil, err
	}
	prefix := ""
	if relTop != "." {
		prefix = strings.TrimRight(relTop, "/") + "/"
	}
	statuses := newOmap()
	for _, line := range splitLines(porcelain) {
		if len([]rune(line)) < 4 {
			continue
		}
		st := line[:2]
		fp := strings.Trim(strings.TrimSpace(line[3:]), `"`)
		if i := strings.LastIndex(fp, " -> "); i >= 0 {
			fp = strings.Trim(fp[i+4:], `"`)
		}
		if prefix != "" && !strings.HasPrefix(fp, prefix) {
			continue
		}
		sub := strings.TrimPrefix(fp, prefix)
		first := strings.SplitN(sub, "/", 2)[0]
		if first == "" {
			continue
		}
		kind := "modified"
		if strings.ContainsAny(st, "?A") {
			kind = "added"
		}
		if _, ok := statuses.m[first]; !ok || kind == "modified" {
			statuses.set(first, kind)
		}
	}
	return map[string]any{"is_git": true, "branch": strings.TrimSpace(branch), "statuses": statuses}, nil
}

// splitLines is str.splitlines() for git's output.
func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// ---- Storage --------------------------------------------------------------------------------------------

type folderSize struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

func diskUsage(p string) (total, used, free int64, err error) {
	var st syscall.Statfs_t
	if err = syscall.Statfs(p, &st); err != nil {
		return
	}
	bs := int64(st.Frsize)
	if bs == 0 {
		bs = int64(st.Bsize)
	}
	return int64(st.Blocks) * bs, int64(st.Blocks-st.Bfree) * bs, int64(st.Bavail) * bs, nil
}

func (a *apiServer) diskRef() string {
	if exists(a.c.HostRoot) {
		return a.c.HostRoot
	}
	return a.c.Root
}

// duCache: du of a share, kept for a short time and measured by one request at a time (du reads the whole disk).
type duCache struct {
	mu sync.Mutex
	m  map[string]duHit // real path
}

type duHit struct {
	at time.Time
	n  int64
}

func (c *duCache) get(p string, maxAge time.Duration) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if h, ok := c.m[p]; ok && time.Since(h.at) < maxAge {
		return h.n
	}
	n, _ := duBytes(p)
	if c.m == nil {
		c.m = map[string]duHit{}
	}
	c.m[p] = duHit{time.Now(), n}
	return n
}

const duMaxAge = 30 * time.Second

// folderSizes: du of each top-level folder the user may open (host_system never).
func (a *apiServer) folderSizes(user string) []folderSize {
	allowed := map[string]bool{}
	for _, n := range a.allowedShares(user) {
		allowed[n] = true
	}
	out := []folderSize{}
	for _, name := range listNames(a.c.Root) {
		if name == "host_system" || !allowed[name] {
			continue
		}
		fp := filepath.Join(a.c.Root, name)
		if isDir(fp) {
			out = append(out, folderSize{name, a.du.get(realpath(fp), duMaxAge)})
		}
	}
	return out
}

type storageOut struct {
	Total   int64        `json:"total"`
	Used    int64        `json:"used"`
	Free    int64        `json:"free"`
	Folders []folderSize `json:"folders"`
	Updated int64        `json:"updated"`
}

func (a *apiServer) storageSummary(user string, refresh bool) (*storageOut, error) {
	allowed := append([]string(nil), a.allowedShares(user)...)
	sort.Strings(allowed)
	key := strings.Join(allowed, "\x00")
	a.storMu.Lock()
	hit := a.storage[key]
	a.storMu.Unlock()
	if hit != nil && !refresh && time.Since(hit.at) < 600*time.Second {
		return hit.data, nil
	}
	total, used, free, err := diskUsage(a.diskRef())
	if err != nil {
		return nil, err
	}
	folders := a.folderSizes(user)
	sort.SliceStable(folders, func(i, j int) bool { return folders[i].Bytes > folders[j].Bytes })
	data := &storageOut{total, used, free, folders, now()}
	a.storMu.Lock()
	a.storage[key] = &storageHit{time.Now(), data}
	a.storMu.Unlock()
	return data, nil
}

type storageHit struct {
	at   time.Time
	data *storageOut
}

func (a *apiServer) showDotfiles() bool {
	v, ok := a.config().get("show_dotfiles")
	if !ok {
		return true
	}
	if b, isBool := v.(bool); isBool {
		return b
	}
	s := strings.ToLower(strings.TrimSpace(pyStr(v)))
	return s == "true" || s == "1" || s == "yes" || s == "on"
}

type listItem struct {
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"`
}

func (a *apiServer) listFolder(user, rel string, limit int) (map[string]any, error) {
	full, err := a.verifyUserPath(user, rel, false)
	if err != nil {
		return nil, err
	}
	if !isDir(full) {
		return nil, notFoundErr("Not a folder")
	}
	var allowed map[string]bool
	if full == a.c.Root {
		allowed = map[string]bool{}
		for _, n := range a.allowedShares(user) {
			allowed[n] = true
		}
	}
	dots := a.showDotfiles()
	ents, err := os.ReadDir(full)
	if err != nil {
		return nil, err
	}
	out := []listItem{}
	for _, e := range ents {
		n := e.Name()
		if !dots && strings.HasPrefix(n, ".") {
			continue
		}
		if allowed != nil && (!allowed[n] || n == "host_system") {
			continue
		}
		st, err := os.Stat(filepath.Join(full, n))
		if err != nil {
			continue
		}
		it := listItem{Name: n, Dir: st.IsDir(), Mtime: st.ModTime().Unix()}
		if !it.Dir {
			it.Size = st.Size()
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	relClean := "/" + strings.TrimLeft(full[len(a.c.Root):], "/")
	total := len(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return map[string]any{"path": relClean, "items": out, "total": total}, nil
}

var imageTypes = map[string]string{"jpg": "image/jpeg", "jpeg": "image/jpeg", "png": "image/png", "webp": "image/webp",
	"gif": "image/gif", "avif": "image/avif"}

// imageFile: one picture for Home OS (wallpaper / icon picker); read-only, never SVG (it can carry script).
func (a *apiServer) imageFile(user, rel string) (string, string, error) {
	full, err := a.verifyUserPath(user, rel, false)
	if err != nil {
		return "", "", err
	}
	base := filepath.Base(full)
	ext := ""
	if i := strings.LastIndexByte(base, '.'); i >= 0 {
		ext = strings.ToLower(base[i+1:])
	}
	ctype, ok := imageTypes[ext]
	if !ok {
		return "", "", valueErr("Not a picture")
	}
	if !isFile(full) {
		return "", "", notFoundErr("Not a file")
	}
	if !a.userCanRead(full) {
		return "", "", permErr("No access to this file")
	}
	if st, err := os.Stat(full); err != nil {
		return "", "", err
	} else if st.Size() > 15*1024*1024 {
		return "", "", valueErr("Picture is larger than 15 MB")
	}
	return full, ctype, nil
}

var reHomeosBackup = regexp.MustCompile(`^home-os-backup-\d{8}-\d{6}\.json$`)

// homeosBackupSave: home-os-backup-YYYYMMDD-HHMMSS.json, the newest 10 kept (only that name pattern is removed).
func (a *apiServer) homeosBackupSave(user, folder string, data []byte) (map[string]any, error) {
	full, err := a.verifyUserPath(user, folder, true)
	if err != nil {
		return nil, err
	}
	if !isDir(full) {
		return nil, notFoundErr("Backup folder not found")
	}
	if !a.userCanWrite(full) {
		return nil, permErr("OmniDrive cannot write to this folder")
	}
	name := "home-os-backup-" + time.Now().Format("20060102-150405") + ".json"
	target := filepath.Join(full, name)
	tmp := filepath.Join(full, "."+name+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, err
	}
	if !a.c.RunAsRoot {
		_ = os.Chown(tmp, int(a.c.UID), int(a.c.GID))
	}
	_ = os.Chmod(tmp, 0o640)
	if err := os.Rename(tmp, target); err != nil {
		return nil, err
	}
	olds := []string{}
	for _, n := range listNames(full) {
		if reHomeosBackup.MatchString(n) {
			olds = append(olds, n)
		}
	}
	removed := 0
	if len(olds) > 10 {
		for _, n := range olds[:len(olds)-10] {
			if os.Remove(filepath.Join(full, n)) == nil {
				removed++
			}
		}
	}
	relClean := "/" + strings.TrimLeft(full[len(a.c.Root):], "/")
	return map[string]any{"file": strings.TrimRight(relClean, "/") + "/" + name, "kept": min(len(olds), 10), "removed": removed}, nil
}

// ---- Web terminal ---------------------------------------------------------------------------------------

const maxTermOutput = 1 << 20

// runShell: sh -c as the file owner, stdout + stderr together, 25 s at most (the whole process group is stopped).
func (a *apiServer) runShell(cmdStr, cwd string) (string, int, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.Command("/bin/sh", "-c", cmdStr)
	cmd.Dir = cwd
	cmd.Env = a.childEnv()
	a.asUser(cmd)
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	out := capWriter{max: maxTermOutput}
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		return "", 1, false, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		return "", 124, true, nil
	}
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return "", 1, false, err
		}
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			code = -int(ws.Signal())
		} else {
			code = ee.ExitCode()
		}
	}
	s := strings.ToValidUTF8(out.String(), "�")
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n") // text=True: universal newlines
	if out.cut {
		s += "\n[Output cut at 1 MB. Send it to a file to see all of it: command > file.txt]\n"
	}
	return s, code, false, nil
}

// ---- Password change ------------------------------------------------------------------------------------

func runInput(name string, input string, args ...string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(input)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	return so.String(), se.String(), err
}

func (a *apiServer) changeUserPassword(username, newPw string) (bool, []string) {
	crypt := ""
	if out, _, err := runInput("openssl", newPw+"\n", "passwd", "-6", "-stdin"); err == nil && strings.HasPrefix(out, "$6$") {
		crypt = strings.TrimSpace(out)
	}
	userIsAdmin := a.isAdmin(username)
	a.cfgMu.Lock()
	if a.isHA() {
		err := a.haChangePassword(username, makePwHash(newPw), crypt)
		a.cfgMu.Unlock()
		if err != nil {
			return false, []string{err.Error()}
		}
		return true, a.setSystemPasswords(username, newPw, crypt, userIsAdmin, a.config())
	}
	cfg := a.freshConfig()
	var target *omap
	for _, u := range objList(cfg, "users") {
		if n, ok := u.m["username"].(string); ok && n == username {
			target = u
			break
		}
	}
	if target == nil {
		a.cfgMu.Unlock()
		return false, []string{"user not found"}
	}
	target.set("password_hash", makePwHash(newPw))
	target.set("crypt_hash", crypt)
	target.del("password")
	err := a.saveConfig(cfg)
	a.cfgMu.Unlock()
	if err != nil {
		return false, []string{err.Error()}
	}
	return true, a.setSystemPasswords(username, newPw, crypt, userIsAdmin, cfg)
}

// setSystemPasswords: the SFTP / FTP (admins) and SMB passwords follow the web password.
func (a *apiServer) setSystemPasswords(username, newPw, crypt string, userIsAdmin bool, cfg *omap) []string {
	warnings := []string{}
	if userIsAdmin {
		var err error
		if crypt != "" {
			_, _, err = runInput("chpasswd", username+":"+crypt+"\n", "-e")
		} else {
			_, _, err = runInput("chpasswd", username+":"+newPw+"\n")
		}
		if err != nil {
			warnings = append(warnings, "SFTP/FTP password could not be updated")
		}
	}
	if cfg.truthy("smb_enabled", true) {
		if _, _, err := runInput("smbpasswd", newPw+"\n"+newPw+"\n", "-a", "-s", username); err != nil {
			warnings = append(warnings, "SMB password could not be updated")
		}
	}
	return warnings
}

// ---- Settings -> Shared folders -------------------------------------------------------------------------

type shareFolder struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Enabled   bool   `json:"enabled"`
	ReadOnly  bool   `json:"read_only"`
	AdminOnly bool   `json:"admin_only"`
	Users     int    `json:"users"`
	Exists    bool   `json:"exists"`
}

// shareFolders: every share in options.json (on or off), every /mnt/<name> mount and the default folders.
func (a *apiServer) shareFolders() []shareFolder {
	out := []shareFolder{}
	seenN, seenP := map[string]bool{}, map[string]bool{}
	cfg := a.config()
	skip := skippedShares(cfg)
	for _, s := range objList(cfg, "shares") {
		name := strings.TrimSpace(s.str("name", ""))
		if name == "" || name == "host_system" || skip[s] != "" {
			continue
		}
		p := s.str("path", "")
		users := 0
		if v, _ := s.get("allowed_users"); pyTruthy(v) {
			arr, _ := v.([]any)
			for _, x := range arr {
				if pyTruthy(x) {
					users++
				}
			}
		}
		out = append(out, shareFolder{name, p, shareEnabled(s), s.truthy("read_only", false), s.truthy("admin_only", false), users, isDir(p)})
		seenN[name], seenP[realpath(p)] = true, true
	}
	type cand struct {
		name, path string
		mnt        bool
	}
	extra := []cand{}
	if isDir(a.c.MntDir) {
		for _, d := range listNames(a.c.MntDir) {
			extra = append(extra, cand{d, filepath.Join(a.c.MntDir, d), true})
		}
	}
	for _, d := range a.c.DefaultDirs {
		extra = append(extra, cand{filepath.Base(d), d, false})
	}
	for _, c := range extra {
		if !isDir(c.path) || seenN[c.name] || seenP[realpath(c.path)] || !reShareName.MatchString(c.name) || c.name == "host_system" {
			continue
		}
		// /mnt mounts are shared to admins until set otherwise; the default folders are off until turned on
		out = append(out, shareFolder{c.name, c.path, c.mnt, false, c.mnt, 0, true})
		seenN[c.name], seenP[realpath(c.path)] = true, true
	}
	return out
}

// syncRootLinks: the links at the root match the shares (like entrypoint.sh step 2); only links are touched.
func (a *apiServer) syncRootLinks() error {
	smap, _ := a.shareMap()
	want := map[string]string{}
	for name, info := range smap {
		if name == "host_system" {
			want[name] = a.c.HostRoot
		} else {
			want[name] = info.Path
		}
	}
	ents, err := os.ReadDir(a.c.Root)
	if err != nil {
		return err
	}
	for _, e := range ents {
		full := filepath.Join(a.c.Root, e.Name())
		st, err := os.Lstat(full)
		if err != nil || st.Mode()&os.ModeSymlink == 0 {
			continue
		}
		tgt, _ := os.Readlink(full)
		if w, ok := want[e.Name()]; !ok || tgt != w {
			if err := os.Remove(full); err != nil {
				return err
			}
		}
	}
	for name, target := range want {
		full := filepath.Join(a.c.Root, name)
		if !lexists(full) && isDir(target) {
			if err := os.Symlink(target, full); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *apiServer) applyShareChange(name string, enabled, readOnly bool) (bool, string) {
	var folder *shareFolder
	for _, f := range a.shareFolders() {
		if f.Name == name {
			f := f
			folder = &f
			break
		}
	}
	if folder == nil {
		return false, "Unknown folder"
	}
	a.cfgMu.Lock()
	cfg := a.freshConfig()
	sv, ok := cfg.get("shares")
	arr, isArr := sv.([]any)
	if !ok || !isArr {
		arr = []any{}
	}
	var entry *omap
	for _, x := range arr {
		if s, ok := x.(*omap); ok && strings.TrimSpace(s.str("name", "")) == name {
			entry = s
			break
		}
	}
	if entry == nil {
		entry = newOmap()
		entry.set("name", name)
		entry.set("path", folder.Path)
		entry.set("read_only", false)
		entry.set("allowed_users", []any{})
		if folder.AdminOnly {
			entry.set("admin_only", true)
		}
		arr = append(arr, entry)
	}
	cfg.set("shares", arr)
	skippedBefore := len(skippedShares(cfg))
	entry.set("read_only", readOnly)
	if enabled {
		entry.del("enabled")
	} else {
		entry.set("enabled", false)
	}
	// Turned on, but it (or a later share of the same name) would then not be served
	if skip := skippedShares(cfg); enabled && len(skip) > skippedBefore {
		a.cfgMu.Unlock()
		why := skip[entry]
		if why == "" {
			why = "another share has the same name (upper / lower case does not count)"
		}
		return false, "This folder cannot be shared: " + why
	}
	err := a.saveConfig(cfg)
	a.cfgMu.Unlock()
	if err != nil {
		return false, err.Error()
	}
	warn := ""
	if err := a.syncRootLinks(); err != nil {
		warn = "Folder links: " + err.Error()
	}
	if exists(a.c.SMBConf) && cfg.truthy("smb_enabled", true) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var so, se bytes.Buffer
		cmd := exec.CommandContext(ctx, a.c.SMBConf, "--reload", name)
		cmd.Stdout, cmd.Stderr = &so, &se
		if err := cmd.Run(); err != nil {
			var ee *exec.ExitError
			msg := ""
			if errors.As(err, &ee) {
				msg = se.String()
				if msg == "" {
					msg = so.String()
				}
				msg = truncRunes(strings.TrimSpace(msg), 200)
			} else {
				msg = err.Error()
			}
			if warn != "" {
				warn += "; "
			}
			warn += "SMB: " + msg
		}
	}
	return true, warn
}
