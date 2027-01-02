package main

// "omnidrive api": the OmniDrive Pro API (Go migration, wave 2; it replaced the Python API wpro_api.py with the
// same routes, answers and data files, checked request by request against it before the Python one was removed).
//
// It runs as its own process, as root, on 127.0.0.1 like the Python API did: it reads options.json (0600, password
// hashes), sets SFTP / FTP / SMB passwords and Samba shares, while the web server has switched to PUID / PGID so
// every file it writes belongs to the user. Commands on user files (zip, du, terminal) run as PUID / PGID.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

type apiConfig struct {
	Listen      string
	Root        string
	DataDir     string
	ConfigPath  string
	MntDir      string
	HostRoot    string
	DefaultDirs []string
	SMBConf     string

	Terminal    bool
	RunAsRoot   bool
	LockRoot    bool
	UID, GID    uint32
	ShareZipMax int64

	// Home Assistant add-on (api_ha.go): -platform ha
	Platform        string // "docker" or "ha"
	UsersFile       string // ha: accounts (hashes) live here, options.json keeps the add-on configuration
	IngressToken    string // ha: secret the web server sends on Ingress requests (X-WPro-Ingress)
	SupervisorURL   string
	SupervisorToken string
}

type apiServer struct {
	c apiConfig

	cfg   configCache
	cfgMu sync.Mutex // edits of options.json

	sess      sessionStore
	pw        pwCache
	pbkdf2Sem chan struct{}
	fails     lockout

	tokMu  sync.Mutex
	hosMu  sync.Mutex
	nonces map[string]int64

	shareMu sync.Mutex
	zipMu   sync.Mutex
	zipJobs map[string]*zipJob

	zipSem chan struct{}
	du     duCache

	storMu  sync.Mutex
	storage map[string]*storageHit

	auditMu sync.Mutex
}

func envTrue(k, def string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(k)))
	if _, ok := os.LookupEnv(k); !ok {
		v = def
	}
	return v == "true" || v == "1" || v == "yes" || v == "on"
}

func envInt(k string, def int) int {
	if v, ok := os.LookupEnv(k); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

func runAPI(args []string) {
	fs := flag.NewFlagSet("api", flag.ExitOnError)
	c := apiConfig{}
	var defaults string
	fs.StringVar(&c.Listen, "listen", "127.0.0.1:8098", "address to listen on")
	fs.StringVar(&c.Root, "root", "/var/webdav_root", "folder with one link per share")
	fs.StringVar(&c.DataDir, "data", "/data/wpro", "sessions, share links, tokens, audit log")
	fs.StringVar(&c.ConfigPath, "config", "/data/options.json", "users and shares")
	fs.StringVar(&c.MntDir, "mnt", "/mnt", "auto-shared mounts (admins only until declared)")
	fs.StringVar(&c.HostRoot, "host-root", "/host_root", "host file system for the host_system share")
	fs.StringVar(&defaults, "default-dirs", "/storage,/media,/share,/backup", "folders offered in Settings -> Shared folders")
	fs.StringVar(&c.SMBConf, "smbconf", "/usr/local/bin/wpro_smbconf.sh", "writes smb.conf; --reload <share> after a change")
	fs.StringVar(&c.Platform, "platform", "docker", "docker, or ha for the Home Assistant add-on (api_ha.go)")
	fs.StringVar(&c.UsersFile, "users", "", "ha: accounts file (default <data>/users.json)")
	fs.StringVar(&c.SupervisorURL, "supervisor", "http://supervisor", "ha: Supervisor API")
	check := fs.Bool("check", false, "check the settings and exit")
	_ = fs.Parse(args)
	if err := c.haDefaults(); err != nil {
		log.Fatalf("api: %v", err)
	}
	for _, d := range strings.Split(defaults, ",") {
		if d = strings.TrimSpace(d); d != "" {
			c.DefaultDirs = append(c.DefaultDirs, d)
		}
	}
	c.Root = filepath.Clean(c.Root)
	c.Terminal = envTrue("ENABLE_TERMINAL", "false")
	c.RunAsRoot = envTrue("RUN_AS_ROOT", "false")
	c.LockRoot = envTrue("LOCK_ROOT", "true")
	uid, gid := envInt("PUID", 1000), envInt("PGID", 1000)
	if _, err := strconv.Atoi(os.Getenv("PUID")); os.Getenv("PUID") != "" && err != nil {
		uid, gid = 1000, 1000
	}
	if _, err := strconv.Atoi(os.Getenv("PGID")); os.Getenv("PGID") != "" && err != nil {
		uid, gid = 1000, 1000
	}
	c.UID, c.GID = uint32(uid), uint32(gid)
	c.ShareZipMax = int64(envInt("SHARE_ZIP_MAX_MB", 2048)) * 1024 * 1024

	a, err := newAPIServer(c)
	if err != nil {
		log.Fatalf("api: %v", err)
	}
	if *check {
		fmt.Println("omnidrive api: settings are valid")
		return
	}
	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		log.Fatalf("api listen: %v", err)
	}
	go a.auditLoop()
	go a.fails.sweepLoop()
	hs := &http.Server{Handler: a, ReadHeaderTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 64 << 10,
		ErrorLog: log.New(quietErrors{}, "", 0)}
	log.Printf("omnidrive api listening on %s (root %s, data %s)", c.Listen, c.Root, c.DataDir)
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("api serve: %v", err)
	}
}

func newAPIServer(c apiConfig) (*apiServer, error) {
	if !isDir(c.Root) {
		return nil, fmt.Errorf("root %s is not a folder", c.Root)
	}
	if err := os.MkdirAll(c.DataDir, 0o700); err != nil {
		return nil, err
	}
	a := &apiServer{c: c, pbkdf2Sem: make(chan struct{}, 2), zipSem: make(chan struct{}, maxZips), nonces: map[string]int64{}, zipJobs: map[string]*zipJob{},
		storage: map[string]*storageHit{}}
	a.pw.m = map[string]time.Time{}
	a.pw.key = []byte(tokenHex(32))
	if err := a.loadSecret(); err != nil {
		return nil, fmt.Errorf("session secret: %v", err)
	}
	if err := a.loadSessions(); err != nil {
		return nil, fmt.Errorf("sessions: %v", err)
	}
	return a, nil
}

// ---------------------------------------------------------------------------------------------------------
// One request

type apiReq struct {
	a     *apiServer
	w     http.ResponseWriter
	r     *http.Request
	route string
	q     url.Values
	ip    string
	sid   string

	ingress bool // ha: the request came through Home Assistant Ingress (X-WPro-Ingress matched)
}

// qget is parse_qs(...).get(k, [def])[0]: blank values do not count.
func (q *apiReq) qget(k, def string) string {
	for _, v := range q.q[k] {
		if v != "" {
			return v
		}
	}
	return def
}

func (a *apiServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ip := r.Header.Get("X-Real-IP")
	if ip == "" {
		ip, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	q, _ := url.ParseQuery(r.URL.RawQuery)
	rq := &apiReq{a: a, w: w, r: r, route: r.URL.Path, q: q, ip: ip, ingress: a.ingressOK(r)}
	defer func() {
		if e := recover(); e != nil {
			if e == http.ErrAbortHandler {
				panic(e)
			}
			log.Printf("api: %s %s: %v", r.Method, logPath(r.URL.Path), e)
			rq.json(map[string]any{"ok": false, "error": "Internal error"}, 500, nil)
		}
	}()
	switch r.Method {
	case http.MethodGet:
		rq.get()
	case http.MethodPost:
		rq.post()
	default:
		w.Header().Set("Content-Type", "text/html;charset=utf-8")
		w.WriteHeader(http.StatusNotImplemented)
		io.WriteString(w, "Unsupported method ('"+r.Method+"')\n")
	}
}

func (q *apiReq) json(v any, code int, extra map[string]string) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	body := bytes.TrimRight(b.Bytes(), "\n")
	h := q.w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store, no-cache, must-revalidate")
	for k, v := range extra {
		h.Set(k, v)
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	q.w.WriteHeader(code)
	q.w.Write(body)
}

func (q *apiReq) shareGone(code int, text string) {
	h := q.w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Content-Length", strconv.Itoa(len(text)))
	q.w.WriteHeader(code)
	io.WriteString(q.w, text)
}

const linkGone = "Share link expired or invalid."

// authUser: the web session cookie, else Basic auth (with the wrong-password lockout); sets q.sid for a session.
func (q *apiReq) authUser() string {
	q.sid = ""
	a := q.a
	if c, err := q.r.Cookie("wpro_sess"); err == nil && c.Value != "" {
		if u, sid := a.verifySession(c.Value, q.ip); u != "" {
			q.sid = sid
			return u
		}
	}
	h := q.r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Basic ") {
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(h[6:]))
		if err != nil || !utf8.Valid(raw) {
			return ""
		}
		uname, upass, ok := strings.Cut(string(raw), ":")
		if !ok {
			return ""
		}
		key := q.ip + "|" + strings.ToLower(uname)
		good, locked := a.fails.attempt(key, func() (bool, bool) { return a.verifyCredentials(uname, upass), true })
		if locked {
			return ""
		}
		if good {
			return uname
		}
	}
	if q.ingress {
		return a.ingressUser()
	}
	return ""
}

// webSession: a signed-in web page (a session cookie, or Home Assistant Ingress), not Basic auth from a file app.
func (q *apiReq) webSession() bool { return q.sid != "" || q.ingress }

// tokenUser: a Bearer API token, only for the read-only /__wpro_api/v1/* routes.
func (q *apiReq) tokenUser() string {
	h := q.r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	key := q.ip + "|token"
	owner := ""
	q.a.fails.attempt(key, func() (bool, bool) {
		owner = q.a.tokenLookup(strings.TrimSpace(h[7:]), q.ip)
		return owner != "", true
	})
	return owner
}

func (q *apiReq) isHTTPS() bool {
	return strings.ToLower(q.r.Header.Get("X-Forwarded-Proto")) == "https" ||
		strings.Contains(strings.ToLower(q.r.Header.Get("CF-Visitor")), "https") || q.a.config().truthy("ssl", false)
}

func (q *apiReq) sessionCookie(tok string, ttl int64) string {
	c := "wpro_sess=" + tok + "; Path=/; Max-Age=" + strconv.FormatInt(ttl, 10) + "; HttpOnly; SameSite=Lax"
	if q.isHTTPS() {
		c += "; Secure"
	}
	return c
}

var clearCookie = map[string]string{"Set-Cookie": "wpro_sess=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax"}

var unauthorized = map[string]any{"error": "Unauthorized"}

// errStatus: PermissionError 403, ValueError / FileNotFoundError 404, anything else 500 (v1 routes).
func errStatus(err error) int {
	switch kindOf(err) {
	case errPerm:
		return 403
	case errValue, errNotFound:
		return 404
	}
	return 500
}

// ---------------------------------------------------------------------------------------------------------
// GET

func (q *apiReq) get() {
	a, route := q.a, q.route
	if strings.HasPrefix(route, "/__wpro_api/v1/") {
		q.v1()
		return
	}
	switch route {
	case "/__wpro_api/share_folders":
		// Settings -> Shared folders (signed-in admins only)
		user := q.authUser()
		if user == "" || !q.webSession() {
			q.json(unauthorized, 401, nil)
		} else if !a.isAdmin(user) {
			q.json(map[string]any{"error": "Admins only"}, 403, nil)
		} else {
			q.json(map[string]any{"folders": a.shareFolders(), "smb": a.config().truthy("smb_enabled", true)}, 200, nil)
		}
		return
	case "/__wpro_api/tokens":
		user := q.authUser()
		if user == "" || !q.webSession() {
			q.json(unauthorized, 401, nil)
		} else if !a.isAdmin(user) {
			q.json(map[string]any{"error": "Admins only"}, 403, nil)
		} else {
			out := []tokenPublic{}
			a.tokMu.Lock()
			items, err := a.tokensLoad()
			a.tokMu.Unlock()
			if err != nil {
				q.json(map[string]any{"error": "The tokens cannot be read: " + diskErr(err)}, 500, nil)
				return
			}
			for _, t := range items {
				out = append(out, t.public())
			}
			q.json(map[string]any{"tokens": out}, 200, nil)
		}
		return
	case "/__wpro_api/homeos_sso":
		q.homeosSSO()
		return
	case "/__wpro_api/homeos_link":
		user := q.authUser()
		if user == "" || !q.webSession() {
			q.json(unauthorized, 401, nil)
		} else if !a.isAdmin(user) {
			q.json(map[string]any{"error": "Admins only"}, 403, nil)
		} else {
			link, err := a.homeosPublic()
			if err != nil {
				q.json(map[string]any{"error": diskErr(err)}, 500, nil)
				return
			}
			q.json(link, 200, nil)
		}
		return
	case "/__wpro_api/auth_check":
		q.authCheck()
		return
	case "/__wpro_api/protocols":
		user := q.authUser()
		if user == "" {
			q.json(unauthorized, 401, nil)
			return
		}
		cfg := a.config()
		adm := a.isAdmin(user)
		role := "user"
		if adm {
			role = "admin"
		}
		lan := os.Getenv("LAN_IP")
		if _, ok := os.LookupEnv("LAN_IP"); !ok {
			lan = os.Getenv("FTP_PASV_ADDRESS")
		}
		o := newOmap()
		for _, kv := range []struct {
			k string
			v any
		}{{"webdav", true}, {"smb", cfg.truthy("smb_enabled", true)}, {"sftp", cfg.truthy("sftp_enabled", true) && adm},
			{"ftp", cfg.truthy("ftp_enabled", true) && adm}, {"default_user", user}, {"role", role},
			{"shares", a.allowedShares(user)}, {"root_locked", a.c.LockRoot}, {"lan_ip", lan},
			{"public_url", os.Getenv("PUBLIC_URL")}, {"smb_port", envInt("SMB_PORT", 445)}, {"sftp_port", envInt("SFTP_PORT", 2222)},
			{"ftp_port", envInt("FTP_PORT", 2121)}, {"ext_port", envInt("EXTERNAL_PORT", 8090)},
			{"terminal", a.c.Terminal && adm}, {"run_as_root", a.c.RunAsRoot && adm}} {
			o.set(kv.k, kv.v)
		}
		if a.isHA() {
			o.set("platform", "ha")
		}
		q.json(o, 200, nil)
		return
	case "/__wpro_api/share_dl":
		q.shareGet(q.qget("token", ""))
		return
	case "/__wpro_api/zip_selected":
		user := q.authUser()
		if user == "" {
			q.json(unauthorized, 401, nil)
			return
		}
		a.zipMu.Lock()
		job := a.zipJobs[q.qget("token", "")]
		delete(a.zipJobs, q.qget("token", ""))
		a.zipMu.Unlock()
		if job == nil || job.exp.Before(time.Now()) || job.user != user {
			q.shareGone(404, "Download link expired. Select the items again.")
			return
		}
		q.serveZipSelection(user, job)
		return
	case "/__wpro_api/sessions":
		user := q.authUser()
		if user == "" {
			q.json(unauthorized, 401, nil)
			return
		}
		only := user
		if a.isAdmin(user) {
			only = ""
		}
		q.json(map[string]any{"sessions": a.listSessions(q.sid, only)}, 200, nil)
		return
	case "/__wpro_api/disk":
		user := q.authUser()
		if user == "" {
			q.json(unauthorized, 401, nil)
			return
		}
		total, used, free, err := diskUsage(a.diskRef())
		if err != nil {
			q.json(map[string]any{"error": err.Error()}, 500, nil)
			return
		}
		o := newOmap()
		o.set("total", total)
		o.set("used", used)
		o.set("free", free)
		o.set("folders", a.folderSizes(user))
		q.json(o, 200, nil)
		return
	case "/__wpro_api/perm_info":
		user := q.authUser()
		if user == "" {
			q.json(map[string]any{"ok": false, "error": "Unauthorized"}, 401, nil)
			return
		}
		if !a.isAdmin(user) {
			q.json(map[string]any{"ok": false, "error": "Admin privileges required"}, 403, nil)
			return
		}
		res, err := a.permInfo(user, q.qget("path", "/"))
		if err != nil {
			if k := kindOf(err); k == errValue || k == errPerm || isOSErr(err) {
				q.json(map[string]any{"ok": false, "error": err.Error()}, 400, nil)
				return
			}
			panic(err)
		}
		q.json(res, 200, nil)
		return
	case "/__wpro_api/git_status":
		user := q.authUser()
		if user == "" {
			q.json(map[string]any{"is_git": false, "statuses": map[string]any{}}, 401, nil)
			return
		}
		res, err := a.gitStatus(user, q.qget("path", "/"))
		if err != nil {
			q.json(map[string]any{"is_git": false, "statuses": map[string]any{}}, 200, nil)
			return
		}
		o := newOmap()
		o.set("is_git", true)
		o.set("branch", res["branch"])
		o.set("statuses", res["statuses"])
		q.json(o, 200, nil)
		return
	case "/__wpro_api/shares":
		user := q.authUser()
		if user == "" {
			q.json(unauthorized, 401, nil)
			return
		}
		adm := a.isAdmin(user)
		shares, err := a.loadShares()
		if err != nil {
			q.json(map[string]any{"error": "The share links cannot be read: " + diskErr(err)}, 500, nil)
			return
		}
		type it struct {
			o       *omap
			created float64
		}
		items := []it{}
		for _, k := range shares.keys {
			v := shares.m[k].(*omap)
			if ow, isStr := v.m["owner"].(string); !adm && (!isStr || ow != user) {
				continue
			}
			o := newOmap()
			o.set("token", k)
			for _, kk := range v.keys {
				if kk != "pw_hash" && kk != "pw_salt" {
					o.set(kk, v.m[kk])
				}
			}
			o.set("has_password", pyTruthy(v.m["pw_hash"]))
			items = append(items, it{o, pyFloat(v.m["created"])})
		}
		// sort(key=created, reverse=True) keeps equal items in order
		stableSort(len(items), func(i, j int) bool { return items[i].created > items[j].created },
			func(i, j int) { items[i], items[j] = items[j], items[i] })
		out := make([]*omap, len(items))
		for i := range items {
			out[i] = items[i].o
		}
		q.json(map[string]any{"shares": out}, 200, nil)
		return
	case "/__wpro_api/audit":
		user := q.authUser()
		if user == "" {
			q.json(unauthorized, 401, nil)
			return
		}
		q.auditList(user)
		return
	}
	if strings.HasPrefix(route, "/s/") {
		q.shareGet(shareTokenOf(route))
		return
	}
	q.json(map[string]any{"error": "Not found"}, 404, nil)
}

func shareTokenOf(route string) string {
	rest := route[strings.Index(route, "/s/")+3:]
	return strings.SplitN(rest, "/", 2)[0]
}

func (q *apiReq) shareGet(token string) {
	shares, _ := q.a.loadShares()
	info, _ := shares.m[token].(*omap)
	if info == nil || pyFloat(info.m["exp"]) < float64(time.Now().UnixNano())/1e9 {
		q.shareGone(404, linkGone)
		return
	}
	if pyTruthy(info.m["pw_hash"]) {
		q.sharePage(info, "", 200)
		return
	}
	q.serveShare(token, info)
}

func (q *apiReq) auditList(user string) {
	adm := q.a.isAdmin(user)
	limit, err := strconv.Atoi(q.qget("limit", "150"))
	if err != nil {
		limit = 150
	}
	logs := []json.RawMessage{}
	data, err := q.a.auditTail()
	if err == nil {
		text := strings.ToValidUTF8(string(data), "")
		lines := strings.SplitAfter(text, "\n")
		if n := len(lines); n > 0 && lines[n-1] == "" {
			lines = lines[:n-1]
		}
		start := 0
		switch {
		case limit > 0:
			start = max(0, len(lines)-limit)
		case limit < 0:
			start = min(-limit, len(lines))
		}
		lines = lines[start:]
		for i := len(lines) - 1; i >= 0; i-- {
			ln := strings.TrimSpace(lines[i])
			if ln == "" {
				continue
			}
			v, err := decodeOrdered([]byte(ln))
			obj, ok := v.(*omap)
			if err != nil || !ok {
				continue
			}
			if !adm {
				if u, isStr := obj.m["user"].(string); !isStr || u != user {
					continue
				}
			}
			pv, ok := obj.get("path")
			if !ok {
				pv = ""
			}
			p, isStr := pv.(string)
			if !isStr {
				continue
			}
			m, _ := obj.m["method"].(string)
			old := p // lines written before links were masked: the address, or the token alone
			if m == "SHARE_REVOKE" && !strings.HasPrefix(p, "/") {
				old = "/s/" + p
			}
			if m := maskLink(old); m != p {
				p = m
				obj.set("path", m)
			}
			if strings.HasPrefix(p, "/.fancyindex") || strings.HasPrefix(p, "/__wpro_api") || (m == "GET" && strings.HasSuffix(p, "/")) {
				continue
			}
			b, _ := obj.MarshalJSON()
			logs = append(logs, b)
		}
	}
	if len(logs) > 100 {
		logs = logs[:100]
	}
	q.json(map[string]any{"logs": logs}, 200, nil)
}

// authCheck answers the web server's sign-in check (nginx auth_request / Go authorize) for a request it is about
// to serve: 200 + X-WPro-User, 401 (not signed in) or 403 (share, root lock, COPY / MOVE destination).
func (q *apiReq) authCheck() {
	a := q.a
	user := q.authUser()
	if user == "" {
		q.w.WriteHeader(401)
		return
	}
	origPath := normReqPath(q.r.Header.Get("X-Original-URI"))
	if q.r.Header.Get("X-Original-URI") == "" {
		origPath = "/"
	}
	method := strings.ToUpper(q.r.Header.Get("X-Original-Method"))
	if method == "" {
		method = "GET"
	}
	isWrite := true // PROPPATCH too, and any method added later
	switch method {
	case "GET", "HEAD", "OPTIONS", "PROPFIND":
		isWrite = false
	}
	ok := func() {
		q.w.Header().Set("X-WPro-User", user)
		q.w.WriteHeader(200)
	}
	for _, pre := range []string{"/__wpro_api", "/.fancyindex", "/s"} {
		if origPath == pre || strings.HasPrefix(origPath, pre+"/") {
			ok()
			return
		}
	}
	stripped := strings.TrimLeft(origPath, "/")
	if stripped != "" {
		share := strings.SplitN(stripped, "/", 2)[0]
		smap, _ := a.shareMap()
		// a COPY only reads its source; its Destination is checked below
		if !a.canAccessIn(smap, user, share, isWrite && method != "COPY") {
			q.w.WriteHeader(403)
			return
		}
		if method == "COPY" || method == "MOVE" {
			if dest := q.r.Header.Get("X-Original-Destination"); dest != "" {
				dp := urlPathPart(dest)
				destPath := strings.TrimLeft(normReqPath(dp), "/")
				destShare := ""
				if destPath != "" {
					destShare = strings.SplitN(destPath, "/", 2)[0]
				}
				if destShare == "" || !a.canAccessIn(smap, user, destShare, true) {
					q.w.WriteHeader(403)
					return
				}
			}
		}
	} else if isWrite && (a.c.LockRoot || !a.isAdmin(user)) {
		q.w.WriteHeader(403)
		return
	} else if !a.isAdmin(user) {
		// The root folder: the web server shows only the shares this user can open (an admin sees everything)
		names := a.allowedShares(user)
		for i, n := range names {
			names[i] = url.PathEscape(n)
		}
		q.w.Header().Set("X-WPro-Shares", strings.Join(names, ","))
	}
	ok()
}

// urlPathPart: the path of a URL the way urllib.parse.urlparse splits it, for values url.Parse refuses.
func urlPathPart(s string) string {
	if strings.HasPrefix(s, "//") {
		s = "x:" + s
	}
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
		if j := strings.IndexByte(s, '/'); j >= 0 {
			s = s[j:]
		} else {
			return ""
		}
	}
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	return s
}

func (q *apiReq) homeosSSO() {
	a := q.a
	// Public (the web server sends it here without a sign-in check): the signed ticket is checked here
	nxt := homeosSafeNext(q.qget("next", "/"))
	key := q.ip + "|homeos"
	account, why := "", "locked"
	a.fails.attempt(key, func() (bool, bool) {
		account, why = a.homeosTicketCheck(q.qget("ticket", ""))
		return account != "", why == "sig"
	})
	h := q.w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	if account == "" {
		if why == "" {
			why = "?"
		}
		a.audit("homeos", "HOMEOS_LOGIN_FAIL", why, 401, q.ip)
		h.Set("Location", "/.fancyindex/login.html?rd="+pyQuote(nxt, ""))
		q.w.WriteHeader(302)
		return
	}
	if q.authUser() != account {
		var ttl int64 = 2592000
		tok := a.createSession(account, ttl, q.ip, q.r.Header.Get("User-Agent"), "homeos")
		h.Set("Set-Cookie", q.sessionCookie(tok, ttl))
		a.audit(account, "HOMEOS_LOGIN", "/", 200, q.ip)
	}
	h.Set("Location", nxt)
	q.w.WriteHeader(302)
}

func (q *apiReq) v1() {
	a := q.a
	user := q.tokenUser()
	// The whole host file system is for people signed in: a token kept by another app does not reach it
	mayRead := a.tokenMayRead
	if user == "" {
		user = q.authUser()
		mayRead = func(string) error { return nil }
	}
	if user == "" {
		q.json(unauthorized, 401, nil)
		return
	}
	fail := func(err error) { q.json(map[string]any{"error": err.Error()}, errStatus(err), nil) }
	switch q.route {
	case "/__wpro_api/v1/info":
		shares := []string{}
		for _, n := range a.allowedShares(user) {
			if n != "host_system" {
				shares = append(shares, n)
			}
		}
		sortStrings(shares)
		o := newOmap()
		o.set("app", "omnidrive-pro")
		o.set("version", os.Getenv("APP_VERSION"))
		o.set("user", user)
		o.set("role", a.userRole(user))
		o.set("shares", shares)
		q.json(o, 200, nil)
	case "/__wpro_api/v1/storage":
		res, err := a.storageSummary(user, q.qget("refresh", "0") == "1")
		if err != nil {
			fail(err)
			return
		}
		q.json(res, 200, nil)
	case "/__wpro_api/v1/list":
		err := mayRead(q.qget("path", "/"))
		if err != nil {
			fail(err)
			return
		}
		res, err := a.listFolder(user, q.qget("path", "/"), 500)
		if err != nil {
			fail(err)
			return
		}
		o := newOmap()
		o.set("path", res["path"])
		o.set("items", res["items"])
		o.set("total", res["total"])
		q.json(o, 200, nil)
	case "/__wpro_api/v1/image":
		err := mayRead(q.qget("path", ""))
		if err != nil {
			fail(err)
			return
		}
		full, ctype, err := a.imageFile(user, q.qget("path", ""))
		if err != nil {
			fail(err)
			return
		}
		f, err := openImage(full)
		if err != nil {
			fail(err)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			fail(err)
			return
		}
		h := q.w.Header()
		h.Set("Content-Type", ctype)
		h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
		h.Set("Cache-Control", "private, max-age=300")
		h.Set("X-Content-Type-Options", "nosniff")
		q.w.WriteHeader(200)
		io.CopyN(q.w, f, st.Size()) // not read into memory: 15 MB for each request at the same time
	default:
		q.json(map[string]any{"error": "Unknown endpoint"}, 404, nil)
	}
}

// tokenMayRead: a token reads the shares, not host_system (v1/info and the folder sizes leave it out as well).
func (a *apiServer) tokenMayRead(rel string) error {
	full, err := a.safeResolve(rel)
	if err != nil {
		return err
	}
	if top, _, _ := strings.Cut(strings.TrimLeft(full[len(a.c.Root):], "/"), "/"); top == "host_system" {
		return permErr("API tokens cannot read host_system")
	}
	return nil
}

// openImage opens what imageFile checked; it may have been exchanged since (O_NONBLOCK: a named pipe must not wait).
func openImage(full string) (*os.File, error) {
	f, err := os.OpenFile(full, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || st.Size() > maxImage {
		f.Close()
		return nil, valueErr("Picture is larger than 15 MB")
	}
	return f, nil
}

func sortStrings(s []string) {
	stableSort(len(s), func(i, j int) bool { return s[i] < s[j] }, func(i, j int) { s[i], s[j] = s[j], s[i] })
}

// ---------------------------------------------------------------------------------------------------------
// POST

// readJSONBody: the JSON object sent (anything else counts as {}); an error for a body over 1 MiB or bad JSON.
func (q *apiReq) readJSONBody() (*omap, error) {
	n, _ := strconv.ParseInt(q.r.Header.Get("Content-Length"), 10, 64)
	if n <= 0 {
		return newOmap(), nil
	}
	if n > 1<<20 {
		return nil, errors.New("too large")
	}
	b, err := io.ReadAll(io.LimitReader(q.r.Body, n))
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(b) {
		return nil, errors.New("not UTF-8")
	}
	v, err := decodeOrdered(b)
	if err != nil {
		return nil, err
	}
	if o, ok := v.(*omap); ok {
		return o, nil
	}
	return newOmap(), nil
}

// bstr: the string a body field holds (Python passes the value on as it is; other types are rare and treated as text).
func bstr(body *omap, k, def string) string {
	v, ok := body.get(k)
	if !ok {
		return def
	}
	if s, isStr := v.(string); isStr {
		return s
	}
	if v == nil {
		return def
	}
	return pyStr(v)
}

func (q *apiReq) post() {
	a, route := q.a, q.route
	if strings.HasPrefix(route, "/s/") {
		q.sharePost(route)
		return
	}
	if q.r.Header.Get("X-WPro-CSRF") != "1" {
		q.json(map[string]any{"ok": false, "error": "Missing CSRF header"}, 403, nil)
		return
	}
	if route == "/__wpro_api/v1/homeos_backup" {
		q.homeosBackup()
		return
	}
	body, err := q.readJSONBody()
	if err != nil {
		q.w.Header().Set("Connection", "close")
		q.json(map[string]any{"ok": false, "error": "Invalid or too large request body"}, 413, nil)
		return
	}
	switch route {
	case "/__wpro_api/login":
		q.login(body)
		return
	case "/__wpro_api/logout":
		if c, err := q.r.Cookie("wpro_sess"); err == nil {
			sid := c.Value
			if i := strings.LastIndexByte(sid, '.'); i >= 0 {
				sid = sid[:i]
			}
			if _, err := a.revokeSession(sid, ""); err != nil {
				q.json(notSaved(err, signedOutOnly("The device is")), 500, clearCookie)
				return
			}
		}
		q.json(map[string]any{"ok": true}, 200, clearCookie)
		return
	}
	// Every route below needs a signed-in user
	user := q.authUser()
	if user == "" {
		q.json(map[string]any{"ok": false, "error": "Unauthorized"}, 401, nil)
		return
	}
	ip, adm := q.ip, a.isAdmin(user)
	only := user
	if adm {
		only = ""
	}
	adminOnly := func() bool {
		if !adm {
			q.json(map[string]any{"ok": false, "error": "Admin privileges required"}, 403, nil)
		}
		return adm
	}
	switch route {
	case "/__wpro_api/share_folders":
		if !adm || !q.webSession() {
			q.json(map[string]any{"ok": false, "error": "Admins only"}, 403, nil)
			return
		}
		name := strings.TrimSpace(bstr(body, "name", ""))
		enabled := body.truthy("enabled", true)
		ok, msg := a.applyShareChange(name, enabled, body.truthy("read_only", false))
		if !ok {
			q.json(map[string]any{"ok": false, "error": msg}, 400, nil)
			return
		}
		state := "rw"
		if !enabled {
			state = "off"
		} else if body.truthy("read_only", false) {
			state = "ro"
		}
		a.audit(user, "SHARE_SET", name+" "+state, 200, ip)
		o := newOmap()
		o.set("ok", true)
		o.set("warning", msg)
		o.set("folders", a.shareFolders())
		q.json(o, 200, nil)
	case "/__wpro_api/token_create", "/__wpro_api/token_delete":
		// Signed-in admins only (a web session, not Basic auth from a file app)
		if !adm || !q.webSession() {
			q.json(map[string]any{"ok": false, "error": "Admins only"}, 403, nil)
			return
		}
		if route == "/__wpro_api/token_create" {
			tok, item, err := a.tokenCreate(user, bstr(body, "name", ""))
			if err != nil {
				if kindOf(err) != errValue {
					q.json(notSaved(err, nothingChanged), 500, nil)
					return
				}
				q.json(map[string]any{"ok": false, "error": err.Error()}, 400, nil)
				return
			}
			a.audit(user, "TOKEN_CREATE", "/"+item.Name, 200, ip)
			o := newOmap()
			o.set("ok", true)
			o.set("token", tok)
			o.set("item", item.public())
			q.json(o, 200, nil)
			return
		}
		id := bstr(body, "id", "")
		ok, err := a.tokenDelete(id)
		if err != nil {
			a.audit(user, "TOKEN_DELETE", "/"+id, 500, ip)
			q.json(notSaved(err, "The token may still work. Check the disk, then delete it again."), 500, nil)
			return
		}
		if ok {
			a.audit(user, "TOKEN_DELETE", "/"+id, 200, ip)
		}
		code := 200
		if !ok {
			code = 404
		}
		q.json(map[string]any{"ok": ok}, code, nil)
	case "/__wpro_api/homeos_link_create", "/__wpro_api/homeos_link_off":
		if !adm || !q.webSession() {
			q.json(map[string]any{"ok": false, "error": "Admins only"}, 403, nil)
			return
		}
		o := newOmap()
		o.set("ok", true)
		if route == "/__wpro_api/homeos_link_create" {
			code, err := a.homeosCreate(user)
			if err != nil {
				q.json(notSaved(err, nothingChanged), 500, nil)
				return
			}
			a.audit(user, "HOMEOS_LINK_CREATE", "/", 200, ip)
			o.set("code", code)
		} else {
			if err := a.homeosOff(); err != nil {
				a.audit(user, "HOMEOS_LINK_OFF", "/", 500, ip)
				q.json(notSaved(err, "The code may still work. Check the disk, then turn it off again."), 500, nil)
				return
			}
			a.audit(user, "HOMEOS_LINK_OFF", "/", 200, ip)
		}
		link, _ := a.homeosPublic()
		o.set("link", link)
		q.json(o, 200, nil)
	case "/__wpro_api/change_password":
		target := user
		// Ingress (Home Assistant admin, no session): may change the password of any account
		if q.sid == "" && q.ingress && adm {
			if want := strings.TrimSpace(bstr(body, "user", "")); want != "" && a.userExists(want) {
				target = want
			}
		}
		q.changePassword(target, body)
	case "/__wpro_api/restart_addon":
		if !adminOnly() {
			return
		}
		if !a.isHA() {
			q.json(map[string]any{"ok": false, "error": "Not available on this platform"}, 400, nil)
			return
		}
		a.audit(user, "ADDON_RESTART", "requested from the Web UI", 200, ip)
		q.json(map[string]any{"ok": true}, 200, nil)
		go func() {
			time.Sleep(1500 * time.Millisecond)
			if err := a.supervisorPost("/addons/self/restart", nil, 30*time.Second); err != nil {
				log.Printf("restart_addon: %v", err)
			}
		}()
	case "/__wpro_api/zip_prepare":
		paths, _ := body.get("paths")
		tok, pl, err := a.zipJobCreate(user, paths)
		if err != nil {
			q.json(map[string]any{"ok": false, "error": err.Error()}, 400, nil)
			return
		}
		o := newOmap()
		o.set("ok", true)
		o.set("token", tok)
		o.set("items", len(pl.names))
		o.set("bytes", pl.total)
		q.json(o, 200, nil)
	case "/__wpro_api/session_ack":
		all := body.truthy("all", false)
		sidWant := bstr(body, "sid", "")
		a.sess.mu.Lock()
		n := 0
		for _, k := range a.sess.order {
			v := a.sess.m[k]
			if !adm && v.User != user {
				continue
			}
			if (all || k == sidWant) && v.New && !v.Ack {
				v.Ack = true
				n++
			}
		}
		if n > 0 {
			_ = a.saveSessions() // only a mark
		}
		a.sess.mu.Unlock()
		q.json(map[string]any{"ok": true, "acked": n}, 200, nil)
	case "/__wpro_api/session_revoke":
		if body.truthy("rotate", false) {
			if !adminOnly() {
				return
			}
			n, err := a.rotateSecret()
			if err != nil {
				a.audit(user, "SESSION_ROTATE", "not saved, "+strconv.Itoa(n)+" session(s) ended until a restart", 500, ip)
				res := notSaved(err, signedOutOnly("Every device is"))
				res["self"] = true
				q.json(res, 500, clearCookie)
				return
			}
			a.audit(user, "SESSION_ROTATE", "signing key rotated, "+strconv.Itoa(n)+" session(s) ended", 200, ip)
			o := newOmap()
			o.set("ok", true)
			o.set("revoked", n)
			o.set("self", true)
			q.json(o, 200, clearCookie)
			return
		}
		if body.truthy("all_others", false) {
			n, err := a.revokeOthers(q.sid, only)
			if err != nil {
				a.audit(user, "SESSION_REVOKE", "all other devices ("+strconv.Itoa(n)+"), not saved", 500, ip)
				q.json(notSaved(err, signedOutOnly("The other devices are")), 500, nil)
				return
			}
			a.audit(user, "SESSION_REVOKE", "all other devices ("+strconv.Itoa(n)+")", 200, ip)
			q.json(map[string]any{"ok": true, "revoked": n}, 200, nil)
			return
		}
		sid := bstr(body, "sid", "")
		found, err := a.revokeSession(sid, only)
		if err != nil {
			a.audit(user, "SESSION_REVOKE", "device "+truncRunes(sid, 6)+", not saved", 500, ip)
			var extra map[string]string
			if sid == q.sid {
				extra = clearCookie
			}
			q.json(notSaved(err, signedOutOnly("The device is")), 500, extra)
			return
		}
		if found {
			a.audit(user, "SESSION_REVOKE", "device "+truncRunes(sid, 6), 200, ip)
			self := sid == q.sid
			var extra map[string]string
			if self {
				extra = clearCookie
			}
			o := newOmap()
			o.set("ok", true)
			o.set("revoked", 1)
			o.set("self", self)
			q.json(o, 200, extra)
		} else {
			q.json(map[string]any{"ok": false, "error": "Session not found"}, 404, nil)
		}
	case "/__wpro_api/snapshot":
		if !adminOnly() {
			return
		}
		q.snapshot(user, body)
	case "/__wpro_api/share":
		q.shareCreate(user, adm, body)
	case "/__wpro_api/audit_clear":
		if !adminOnly() {
			return
		}
		if err := a.auditClear(); err != nil {
			q.json(map[string]any{"ok": false, "error": err.Error()}, 500, nil)
			return
		}
		a.audit(user, "AUDIT_CLEAR", "/", 200, ip)
		q.json(map[string]any{"ok": true}, 200, nil)
	case "/__wpro_api/perm_set":
		if !adminOnly() {
			return
		}
		pRel := bstr(body, "path", "")
		res, err := a.permApply(user, pRel, bstr(body, "mode", ""), body.truthy("recursive", false), bstr(body, "scope", "all"),
			strings.TrimSpace(strOrEmpty(body, "owner")), strings.TrimSpace(strOrEmpty(body, "group")))
		if err != nil {
			if k := kindOf(err); k == errValue || k == errPerm || isOSErr(err) {
				q.json(map[string]any{"ok": false, "error": err.Error()}, 400, nil)
				return
			}
			panic(err)
		}
		m := "CHMOD " + res.Mode
		if body.truthy("recursive", false) {
			m += " -R"
		}
		a.audit(user, m, pRel, 200, ip)
		q.json(res, 200, nil)
	case "/__wpro_api/exec":
		q.exec(user, adm, body)
	default:
		q.json(map[string]any{"error": "Unknown endpoint"}, 404, nil)
	}
}

// strOrEmpty: str(body.get(k, "") or "").
func strOrEmpty(body *omap, k string) string {
	v, _ := body.get(k)
	if !pyTruthy(v) {
		return ""
	}
	return pyStr(v)
}

// maxAuditName: characters of a refused user name kept in the audit log.
const maxAuditName = 128

func (q *apiReq) login(body *omap) {
	a := q.a
	uname := strings.TrimSpace(bstr(body, "username", ""))
	upass := bstr(body, "password", "")
	if v, ok := body.get("password"); ok && v == nil {
		upass = "None"
	}
	remember := body.truthy("remember", true)
	key := q.ip + "|" + strings.ToLower(uname)
	who := uname
	if who == "" {
		who = "unknown"
	} else if r := []rune(who); len(r) > maxAuditName { // not signed in: 1 MB names would push out the whole log
		who = string(r[:maxAuditName]) + "..."
	}
	good, locked := a.fails.attempt(key, func() (bool, bool) { return a.verifyCredentials(uname, upass), true })
	if locked {
		a.audit(who, "LOGIN_LOCKED", "/", 429, q.ip)
		q.json(map[string]any{"ok": false, "error": "Too many failed attempts. Try again in a few minutes."}, 429, nil)
		return
	}
	if good {
		var ttl int64 = 86400
		if remember {
			ttl = 2592000
		}
		tok := a.createSession(uname, ttl, q.ip, q.r.Header.Get("User-Agent"), "")
		a.audit(uname, "WEB_LOGIN", "/", 200, q.ip)
		o := newOmap()
		o.set("ok", true)
		o.set("user", uname)
		o.set("role", a.userRole(uname))
		q.json(o, 200, map[string]string{"Set-Cookie": q.sessionCookie(tok, ttl)})
		return
	}
	time.Sleep(400 * time.Millisecond)
	a.audit(who, "LOGIN_FAIL", "/", 401, q.ip)
	q.json(map[string]any{"ok": false, "error": "Invalid username or password"}, 401, nil)
}

func (q *apiReq) changePassword(user string, body *omap) {
	a, ip := q.a, q.ip
	oldPw, newPw := bstr(body, "old", ""), bstr(body, "new", "")
	key := "chpw|" + ip + "|" + strings.ToLower(user)
	good, locked := a.fails.attempt(key, func() (bool, bool) { return a.verifyCredentials(user, oldPw), true })
	if locked {
		q.json(map[string]any{"ok": false, "error": "Too many wrong attempts. Try again in a few minutes."}, 429, nil)
		return
	}
	if !good {
		time.Sleep(400 * time.Millisecond)
		a.audit(user, "PASSWORD_CHANGE_FAIL", "wrong current password", 403, ip)
		msg := "Current password is wrong"
		if a.isHA() {
			msg += ". If you just typed a new password in the add-on configuration, restart the add-on first; until then the previous password is still the active one."
		}
		q.json(map[string]any{"ok": false, "error": msg}, 403, nil)
		return
	}
	n := utf8.RuneCountInString(newPw)
	bad := n < 8 || n > 128
	for _, c := range newPw {
		if c < 32 {
			bad = true
		}
	}
	if bad {
		q.json(map[string]any{"ok": false, "error": "New password must be 8-128 characters with no control characters"}, 400, nil)
		return
	}
	if newPw == oldPw {
		q.json(map[string]any{"ok": false, "error": "New password must be different"}, 400, nil)
		return
	}
	ok, warnings := a.changeUserPassword(user, newPw)
	if !ok {
		q.json(map[string]any{"ok": false, "error": "Could not change the password"}, 500, nil)
		return
	}
	revoked, err := a.revokeOthers(q.sid, user)
	if err != nil {
		warnings = append(warnings, "The other devices are signed out now, but this could not be saved ("+diskErr(err)+"): they could be signed in again after a restart")
	}
	a.audit(user, "PASSWORD_CHANGE", "other devices signed out: "+strconv.Itoa(revoked), 200, ip)
	// OMNI_PASS only applies when its value changes, so it no longer overrides this password; scrub it from compose
	// (quietly, as before: the container log already said so at start)
	if os.Getenv("OMNI_PASS") != "" {
		scrubCompose(io.Discard)
	}
	o := newOmap()
	o.set("ok", true)
	o.set("revoked", revoked)
	o.set("env_override", false)
	o.set("warnings", warnings)
	if a.isHA() {
		o.set("needs_restart", a.configPasswordPending(user))
	}
	q.json(o, 200, nil)
}

func (q *apiReq) exec(user string, adm bool, body *omap) {
	a := q.a
	if !adm {
		q.json(map[string]any{"output": "Admin privileges required.\n", "code": 403}, 403, nil)
		return
	}
	if !a.c.Terminal {
		q.json(map[string]any{"output": "Web Terminal is disabled (ENABLE_TERMINAL=false).\n", "code": 403}, 403, nil)
		return
	}
	cmdStr := strings.TrimSpace(bstr(body, "cmd", ""))
	if cmdStr == "" {
		q.json(map[string]any{"output": ""}, 200, nil)
		return
	}
	full, err := a.verifyUserPath(user, bstr(body, "cwd", "/"), false)
	if err != nil {
		q.json(map[string]any{"output": "Error: " + err.Error() + "\n", "code": 1}, 200, nil)
		return
	}
	cwd := realpath(full)
	if !isDir(cwd) {
		cwd = a.c.Root
	}
	out, code, timedOut, err := a.runShell(cmdStr, cwd)
	if timedOut {
		q.json(map[string]any{"output": "Command timed out after 25s.\n", "code": 124}, 200, nil)
		return
	}
	if err != nil {
		q.json(map[string]any{"output": "Error: " + err.Error() + "\n", "code": 1}, 200, nil)
		return
	}
	a.audit(user, "TERM_CMD", truncRunes(cmdStr, 80), code, q.ip)
	q.json(map[string]any{"output": out, "code": code}, 200, nil)
}

func (q *apiReq) snapshot(user string, body *omap) {
	a := q.a
	mode := bstr(body, "target", "storage")
	stamp := time.Now().Format("20060102_150405")
	backupLink := filepath.Join(a.c.Root, "backup")
	backupDir := "/backup"
	if exists(backupLink) {
		backupDir = realpath(backupLink)
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		q.json(map[string]any{"ok": false, "error": err.Error()}, 500, nil)
		return
	}
	cfgLink := filepath.Join(a.c.Root, "config")
	cfgDir := realpath(filepath.Join(a.c.Root, "storage"))
	if exists(cfgLink) {
		cfgDir = realpath(cfgLink)
	}
	excl := []string{".", "-x", "backup/*", "*.db*", "*.log*"}
	var name, cwd string
	var args []string
	timeout := 120 * time.Second
	switch {
	case mode == "automations" && exists(cfgLink):
		name, cwd, timeout = "quick_automations_"+stamp+".zip", cfgDir, 60*time.Second
		args = []string{"automations.yaml", "scripts.yaml", "scenes.yaml", "configuration.yaml", "automations", "packages"}
	case mode == "storage":
		name, cwd, args = "backup_storage_"+stamp+".zip", realpath(filepath.Join(a.c.Root, "storage")), excl
	case mode == "current":
		full, err := a.verifyUserPath(user, bstr(body, "cwd", "/"), false)
		if err != nil {
			q.json(map[string]any{"ok": false, "error": err.Error()}, 500, nil)
			return
		}
		cur := realpath(full)
		if !isDir(cur) {
			q.json(map[string]any{"ok": false, "error": "Current folder is not valid."}, 500, nil)
			return
		}
		name, cwd, args = "backup_current_"+stamp+".zip", cur, excl
	default:
		name, cwd, args = "quick_snapshot_"+stamp+".zip", cfgDir, excl
	}
	zipPath := filepath.Join(backupDir, name)
	ctx, cancel := contextTimeout(timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "zip", append([]string{"-r", "-y", "-q", zipPath}, args...)...)
	cmd.Dir = cwd
	a.asUser(cmd)
	skipped, err := runZip(ctx, cmd)
	if err != nil {
		os.Remove(zipPath)
		msg := err.Error()
		if err == errZipTime {
			msg = fmt.Sprintf("The backup was stopped: it took longer than %d seconds. Nothing was saved.", int(timeout.Seconds()))
		}
		a.audit(user, "SNAPSHOT_FAIL", "/backup/"+name, 500, q.ip)
		q.json(map[string]any{"ok": false, "error": msg}, 500, nil)
		return
	}
	size := 0.0
	if st, err := os.Stat(zipPath); err == nil {
		size = float64(int64(float64(st.Size())/1024*10+0.5)) / 10
	}
	a.audit(user, "SNAPSHOT", "/backup/"+name, 200, q.ip)
	o := newOmap()
	o.set("ok", true)
	o.set("filename", name)
	o.set("path", "/backup/"+name)
	o.set("size_kb", size)
	if skipped {
		o.set("warning", "Some files could not be read and are not in the zip.")
	}
	q.json(o, 200, nil)
}

func (q *apiReq) shareCreate(user string, adm bool, body *omap) {
	a, ip := q.a, q.ip
	if bstr(body, "action", "create") == "revoke" {
		tok := bstr(body, "token", "")
		a.shareMu.Lock()
		shares, err := a.loadSharesLocked()
		if ex, _ := shares.m[tok].(*omap); ex != nil && !adm {
			if ow, isStr := ex.m["owner"].(string); !isStr || ow != user {
				a.shareMu.Unlock()
				q.json(map[string]any{"ok": false, "error": "Cannot revoke another user's share"}, 403, nil)
				return
			}
		}
		if err == nil {
			shares.del(tok)
			err = a.saveSharesLocked(shares)
		}
		a.shareMu.Unlock()
		if err != nil {
			a.audit(user, "SHARE_REVOKE", maskLink("/s/"+tok), 500, ip)
			q.json(notSaved(err, "The link may still work. Check the disk, then revoke it again."), 500, nil)
			return
		}
		a.audit(user, "SHARE_REVOKE", maskLink("/s/"+tok), 200, ip)
		q.json(map[string]any{"ok": true}, 200, nil)
		return
	}
	relPath := bstr(body, "path", "")
	ttl := int64(3600)
	if v, ok := pyInt(valueOr(body, "ttl", json.Number("3600"))); ok {
		ttl = max(60, min(v, 365*86400))
	}
	maxUses := int64(0)
	if v, ok := pyInt(orZero(valueOr(body, "max_uses", json.Number("0")))); ok {
		maxUses = max(0, min(v, 1000000))
	}
	password := strOrEmpty(body, "password")
	if utf8.RuneCountInString(password) > 128 {
		q.json(map[string]any{"ok": false, "error": "Password is too long (max 128 characters)"}, 400, nil)
		return
	}
	full, err := a.verifyUserPath(user, relPath, false)
	if err != nil {
		code := 500
		if kindOf(err) == errPerm {
			code = 403
		}
		q.json(map[string]any{"ok": false, "error": err.Error()}, code, nil)
		return
	}
	if full == a.c.Root || !exists(full) {
		q.json(map[string]any{"ok": false, "error": "Target path does not exist"}, 400, nil)
		return
	}
	dir := isDir(full)
	base := filepath.Base(strings.TrimRight(full, "/"))
	if base == "" || base == "/" {
		base = "root"
	}
	display := base
	if dir {
		display += ".zip"
	}
	token := tokenURLSafe(16) // 128 bits
	t := now()
	entry := newOmap()
	entry.set("path", relPath)
	entry.set("name", display)
	entry.set("is_dir", dir)
	entry.set("owner", user)
	entry.set("created", t)
	entry.set("exp", t+ttl)
	entry.set("max_uses", maxUses)
	entry.set("uses", 0)
	if password != "" {
		salt, h := hashSharePw(password, "")
		entry.set("pw_salt", salt)
		entry.set("pw_hash", h)
	}
	a.shareMu.Lock()
	shares, err := a.loadSharesLocked()
	if err != nil {
		a.shareMu.Unlock()
		q.json(notSaved(err, nothingChanged), 500, nil)
		return
	}
	live := 0
	for _, v := range shares.m {
		if e, _ := v.(*omap); e != nil && e.m["owner"] == any(user) {
			live++
		}
	}
	if live >= maxShareLinks {
		a.shareMu.Unlock()
		q.json(map[string]any{"ok": false, "error": fmt.Sprintf("You have %d share links. Revoke some first (Tools -> Share links).", live)}, 409, nil)
		return
	}
	shares.set(token, entry)
	err = a.saveSharesLocked(shares)
	a.shareMu.Unlock()
	if err != nil {
		q.json(notSaved(err, nothingChanged), 500, nil)
		return
	}
	a.audit(user, "SHARE_CREATE", relPath, 200, ip)
	o := newOmap()
	o.set("ok", true)
	o.set("token", token)
	o.set("exp", t+ttl)
	o.set("name", display)
	o.set("is_dir", dir)
	o.set("max_uses", maxUses)
	o.set("has_password", password != "")
	q.json(o, 200, nil)
}

func valueOr(body *omap, k string, def any) any {
	if v, ok := body.get(k); ok {
		return v
	}
	return def
}

func (q *apiReq) homeosBackup() {
	a, ip := q.a, q.ip
	// Signed like the Home OS sign-in (one-time ticket in X-HomeOS-Ticket): the read-only API token never writes
	key := ip + "|homeos"
	account, why := "", "locked"
	a.fails.attempt(key, func() (bool, bool) {
		account, why = a.homeosTicketCheck(q.r.Header.Get("X-HomeOS-Ticket"))
		return account != "", why == "sig"
	})
	if account == "" {
		msg := "Ticket refused: " + why
		if why == "sig" || why == "off" {
			msg = "Home OS sign-in code is wrong or off (OmniDrive -> Security -> Sign-in from Home OS)"
		}
		q.json(map[string]any{"ok": false, "error": msg}, 401, nil)
		return
	}
	n, _ := strconv.ParseInt(q.r.Header.Get("Content-Length"), 10, 64)
	if n <= 0 || n > 20*1024*1024 {
		q.w.Header().Set("Connection", "close")
		q.json(map[string]any{"ok": false, "error": "Backup is empty or larger than 20 MB"}, 413, nil)
		return
	}
	data, err := io.ReadAll(io.LimitReader(q.r.Body, n))
	if err != nil {
		return
	}
	if v, err := decodeOrdered(data); err != nil || !utf8.Valid(data) {
		q.json(map[string]any{"ok": false, "error": "Not a Home OS backup (JSON object expected)"}, 400, nil)
		return
	} else if _, ok := v.(*omap); !ok {
		q.json(map[string]any{"ok": false, "error": "Not a Home OS backup (JSON object expected)"}, 400, nil)
		return
	}
	folder := q.qget("folder", "")
	if folder == "" {
		folder = "/"
	}
	out, err := a.homeosBackupSave(account, folder, data)
	if err != nil {
		code := 500
		switch kindOf(err) {
		case errPerm:
			code = 403
		case errValue, errNotFound:
			code = 404
		}
		q.json(map[string]any{"ok": false, "error": err.Error()}, code, nil)
		return
	}
	a.audit(account, "HOMEOS_BACKUP", out["file"].(string), 200, ip)
	o := newOmap()
	o.set("file", out["file"])
	o.set("kept", out["kept"])
	o.set("removed", out["removed"])
	o.set("ok", true)
	q.json(o, 200, nil)
}
