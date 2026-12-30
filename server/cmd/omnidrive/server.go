package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

const noStore = "no-store, no-cache, must-revalidate, max-age=0"

type server struct {
	c        config
	proxy    *httputil.ReverseProxy
	authHTTP *http.Client
	locks    *trackLS
	props    *propStore
	trusted  []*net.IPNet
	ingFrom  []*net.IPNet // Home Assistant Ingress proxy (ingress.go)
	ui       *staticFiles

	davLimit   *limiter // nginx zone dav_auth_limit: 20 r/s per IP (sign-in, SSO, v1)
	apiLimit   *limiter // /__wpro_api/* once signed in: 30 r/s per IP, burst 400 delay 150
	filesLimit *limiter // nginx zone files_limit: 100 r/s per IP, burst 1000 delay 400 (folder pages + WebDAV)
	shareLimit *limiter // nginx zone share_limit: 5 r/s per IP

	// MKCOL one at a time: x/net/webdav locks the path while it makes the folder, so uploads making the same
	// parent folder at once (rclone --transfers 8) got 423 Locked; in turn they get 201 then 405 (already there)
	mkcolMu sync.Mutex

	logMu   sync.Mutex
	audit   *os.File
	logOut  *bufio.Writer
	logTick *time.Ticker
}

func newServer(c config) (*server, error) {
	st, err := os.Stat(c.Root)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("root %s is not a folder", c.Root)
	}
	if st, err := os.Stat(c.UIDir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("ui %s is not a folder", c.UIDir)
	}
	if !reFrameAncestors.MatchString(c.FrameAncestors) {
		return nil, fmt.Errorf("frame-ancestors %q: only site addresses separated by spaces", c.FrameAncestors)
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return nil, fmt.Errorf("tls-cert and tls-key go together")
	}
	s := &server{c: c, locks: newTrackLS(), ui: newStaticFiles(c.UIDir), props: newPropStore(c.Props, c.Root)}
	if s.trusted, err = parseNets(c.TrustedProxy, "trusted proxy"); err != nil {
		return nil, err
	}
	if c.IngressListen != "" {
		if c.IngressToken == "" {
			return nil, fmt.Errorf("ingress-listen needs INGRESS_TOKEN in the environment")
		}
		if s.ingFrom, err = parseNets(c.IngressFrom, "ingress-from"); err != nil {
			return nil, err
		}
		if len(s.ingFrom) == 0 {
			return nil, fmt.Errorf("ingress-from is empty")
		}
	}
	api := &url.URL{Scheme: "http", Host: c.API}
	tr := &http.Transport{MaxIdleConnsPerHost: 32, IdleConnTimeout: 60 * time.Second, DisableCompression: true,
		ResponseHeaderTimeout: 600 * time.Second}
	s.authHTTP = &http.Client{Transport: tr, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	s.proxy = &httputil.ReverseProxy{
		Transport:     tr,
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(api)
			s.ingressHeader(pr.In, pr.Out.Header)
			pr.Out.Host = pr.In.Host // proxy_set_header Host $host
			pr.Out.Header.Set("X-Real-IP", clientIP(pr.In))
			// nginx passes the client's forwarding headers through unchanged (the API reads X-Forwarded-Proto)
			for _, h := range []string{"X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "Forwarded"} {
				if v, ok := pr.In.Header[h]; ok {
					pr.Out.Header[h] = v
				}
			}
		},
		ModifyResponse: func(r *http.Response) error {
			r.Header.Add("Cache-Control", noStore) // server-level add_header of the nginx config
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() == nil {
				log.Printf("api: %s %s: %v", r.Method, logPath(r.URL.Path), err)
			}
			errorPage(w, http.StatusBadGateway)
		},
	}
	s.davLimit = newLimiter(20)
	s.apiLimit = newLimiter(30)
	s.filesLimit = newLimiter(c.FilesRate)
	s.shareLimit = newLimiter(5)
	return s, nil
}

func (s *server) openLogs() error {
	if s.c.AccessLog {
		s.logOut = bufio.NewWriterSize(os.Stdout, 32<<10)
		s.logTick = time.NewTicker(time.Second)
		go func() {
			for range s.logTick.C {
				s.logMu.Lock()
				_ = s.logOut.Flush()
				s.logMu.Unlock()
			}
		}()
	}
	if s.c.AuditFile == "" {
		return nil
	}
	f, err := os.OpenFile(s.c.AuditFile, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o640)
	if err != nil {
		return err
	}
	s.audit = f
	return nil
}

// ---------------------------------------------------------------------------------------------------------
// Routing (same order and rules as the nginx server block in entrypoint.sh)

var reIgnoreDot = regexp.MustCompile(`/\.`)

// macFile: the files macOS Finder writes next to the real ones (AppleDouble "._name", ".DS_Store").
func macFile(name string) bool {
	return name == ".DS_Store" || (len(name) > 2 && strings.HasPrefix(name, "._"))
}

// hiddenDot reports a path the dotfile rule refuses (SHOW_DOTFILES=false). Finder's files are let through
// when only the last segment is one (else Finder fails copies with error -36); listings still hide them.
func hiddenDot(p string) bool {
	if !reIgnoreDot.MatchString(p) {
		return false
	}
	dir, base := path.Split(p)
	return !macFile(base) || reIgnoreDot.MatchString(dir)
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rec := &recorder{ResponseWriter: w, status: 200}
	r = s.withClientIP(r)
	logAccess, user := true, ""
	defer func() {
		if logAccess {
			s.logRequest(r, rec, user, start)
		}
	}()

	p, ok := cleanPath(r.URL.Path)
	if !ok {
		errorPage(rec, http.StatusBadRequest)
		return
	}
	h := rec.Header()
	ing := isIngress(r)
	switch {
	case ing && strings.HasPrefix(p, "/__wpro_api/"):
		// Ingress: Home Assistant signed the person in; the API takes the X-WPro-Ingress secret (no rate limit, like nginx)
		logAccess = false
		limit := int64(1 << 20)
		if strings.HasPrefix(p, "/__wpro_api/v1/") {
			limit = 21 << 20
		}
		s.proxyAPI(rec, r, limit)
		return
	case strings.HasPrefix(p, "/.fancyindex/vendor/"):
		logAccess = false
		s.ui.serve(rec, r, strings.TrimPrefix(p, "/.fancyindex/"), vendorCache(r))
		return
	case p == "/.fancyindex/login.html":
		logAccess = false
		h.Set("Cache-Control", noStore)
		s.pageHeaders(h)
		h.Set("X-Content-Type-Options", "nosniff")
		s.ui.serve(rec, r, "login.html", "")
		return
	case strings.HasPrefix(p, "/.fancyindex/"):
		logAccess = false
		s.ui.serve(rec, r, strings.TrimPrefix(p, "/.fancyindex/"), staticCache(r))
		return
	case p == "/__wpro_api/login":
		logAccess = false
		if !s.davLimit.allow(clientIP(r), 15) {
			errorPage(rec, http.StatusServiceUnavailable)
			return
		}
		s.proxyAPI(rec, r, 16<<10)
		return
	case p == "/__wpro_api/logout":
		logAccess = false
		if !s.pace(rec, r, s.apiLimit, 400, 150, http.StatusTooManyRequests) {
			return
		}
		s.proxyAPI(rec, r, 16<<10)
		return
	case strings.HasPrefix(p, "/s/"):
		if !ing && !s.shareLimit.allow(clientIP(r), 15) {
			errorPage(rec, http.StatusTooManyRequests)
			return
		}
		s.proxyAPI(rec, r, 16<<10)
		user = rec.Header().Get("X-Wpro-User")
		return
	case p == "/__wpro_api/homeos_sso":
		logAccess = false
		if !s.davLimit.allow(clientIP(r), 15) {
			errorPage(rec, http.StatusTooManyRequests)
			return
		}
		s.proxyAPI(rec, r, 16<<10)
		return
	case strings.HasPrefix(p, "/__wpro_api/v1/"):
		logAccess = false
		if !s.davLimit.allow(clientIP(r), 20) {
			errorPage(rec, http.StatusTooManyRequests)
			return
		}
		s.proxyAPI(rec, r, 21<<20)
		return
	case strings.HasPrefix(p, "/__wpro_api/"):
		logAccess = false
		if !s.pace(rec, r, s.apiLimit, 400, 150, http.StatusTooManyRequests) {
			return
		}
		if _, _, ok := s.authorize(rec, r, p); !ok {
			return
		}
		s.proxyAPI(rec, r, 1<<20)
		return
	}
	if !s.c.ShowDotfiles && hiddenDot(p) {
		h.Set("Cache-Control", noStore)
		errorPage(rec, http.StatusForbidden)
		return
	}

	// location / : headers first (nginx "always"), then root lock (rewrite phase), rate limit, sign-in check
	if ing {
		h.Set("Cache-Control", noStore)
	} else {
		h.Set("Cache-Control", davCache(p))
	}
	h.Set("X-Content-Type-Options", "nosniff")
	if forceDownload(p) {
		h.Set("Content-Disposition", "attachment")
	}
	// Destination (COPY / MOVE) is read once, here: the root lock, the sign-in check and the write itself must all
	// look at the same path. Each reading the raw header its own way let "/private/x://h/../../media/f" pass as /media/f.
	if d := r.Header.Get("Destination"); d != "" {
		dp, ok := destPath(d)
		if !ok {
			errorPage(rec, http.StatusBadRequest)
			return
		}
		r.Header.Set("Destination", escapePath(dp))
	}
	if s.c.LockRoot {
		if msg := rootLock(r, p); msg != "" {
			textError(rec, http.StatusForbidden, msg)
			return
		}
	}
	// file apps copying a folder send hundreds of requests at once: past 400 extra they are slowed, past 1000 refused
	// Ingress: no rate limit (all requests come through the Supervisor, like the add-on's nginx)
	if !ing && !s.pace(rec, r, s.filesLimit, 1000, 400, http.StatusServiceUnavailable) {
		return
	}
	u, shares, ok := s.authorize(rec, r, p)
	if !ok {
		return
	}
	user = u
	if shares != nil {
		r = r.WithContext(context.WithValue(r.Context(), rootOnlyKey{}, shares))
	}
	s.serveDAV(rec, r, p)
}

// pace applies a limit: past delay extra requests the client is slowed, past burst refused with code. False: answered
// (or the client is gone).
func (s *server) pace(w http.ResponseWriter, r *http.Request, l *limiter, burst, delay, code int) bool {
	wait, ok := l.reserve(clientIP(r), burst, delay)
	if !ok {
		errorPage(w, code)
		return false
	}
	if wait > 0 {
		select {
		case <-time.After(wait):
		case <-r.Context().Done():
			return false
		}
	}
	return true
}

// pageHeaders: for the UI's own pages (folder page, sign-in page). Only pages of the same origin may show them in a
// frame (Home Assistant and Home OS serve them from their own origin); -frame-ancestors names others. The pages use
// inline scripts, so 'unsafe-inline' stays; scripts, plugins, forms and connections to other sites are refused.
// Pictures may come from anywhere (Markdown preview).
func (s *server) pageHeaders(h http.Header) {
	fa := strings.TrimSpace(s.c.FrameAncestors)
	if fa == "" {
		fa = "'self'"
	}
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval' blob:; "+
		"style-src 'self' 'unsafe-inline'; img-src * data: blob:; media-src 'self' data: blob:; font-src 'self' data: blob:; "+
		"connect-src 'self' data: blob: https://api.github.com; worker-src 'self' blob:; frame-src 'self' blob:; "+
		"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors "+fa)
	if fa == "'self'" { // older browsers; it cannot name other sites
		h.Set("X-Frame-Options", "SAMEORIGIN")
	}
	h.Set("Referrer-Policy", "same-origin")
}

var reFrameAncestors = regexp.MustCompile(`^[A-Za-z0-9 .:/*'\[\]-]*$`)

// escapePath writes a decoded path the way it goes into a URL or header ("#", "?", "%" escaped).
func escapePath(p string) string { return (&url.URL{Path: p}).EscapedPath() }

// destPath: the path a Destination header names, decoded and normalised like the request path. nginx only looks at its
// path (the host may be a proxy's: Home OS, Ingress, Cloudflare).
func destPath(d string) (string, bool) {
	u, err := url.Parse(d)
	if err != nil || u.Path == "" {
		return "", false
	}
	return cleanPath(u.Path)
}

// rootOnlyKey: the names a user may see at the root (map[string]bool in the request context); not set = everything.
type rootOnlyKey struct{}

func rootOnly(ctx context.Context) map[string]bool {
	m, _ := ctx.Value(rootOnlyKey{}).(map[string]bool)
	return m
}

// cleanPath decodes and normalises like nginx $uri: merges slashes, resolves . and .., keeps the final slash.
func cleanPath(p string) (string, bool) {
	if p == "" || p[0] != '/' || strings.IndexByte(p, 0) >= 0 {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			// nginx refuses a path that climbs above the root
			depth := 0
			for _, s := range strings.Split(p, "/") {
				switch s {
				case "", ".":
				case "..":
					depth--
					if depth < 0 {
						return "", false
					}
				default:
					depth++
				}
			}
			break
		}
	}
	c := path.Clean(p)
	if strings.HasSuffix(p, "/") && c != "/" {
		c += "/"
	} else if (strings.HasSuffix(p, "/.") || strings.HasSuffix(p, "/..")) && c != "/" {
		c += "/"
	}
	return c, true
}

func vendorCache(r *http.Request) string {
	if r.URL.Query().Get("v") != "" {
		return "public, max-age=31536000, immutable"
	}
	return "public, max-age=604800"
}

func staticCache(r *http.Request) string {
	if r.URL.Query().Get("v") != "" {
		return "public, max-age=31536000, immutable"
	}
	return "no-cache"
}

// davCache: folder listings may be kept to revalidate and for Back / Forward; user files are never stored.
func davCache(p string) string {
	if strings.HasSuffix(p, "/") {
		return "no-cache, private"
	}
	return noStore
}

var reForceDL = regexp.MustCompile(`(?i)\.(html?|xht|xhtml|shtml|svgz?|xml|xsl|xslt|js|mjs)$`)

// forceDownload: files people upload may hold scripts; they are downloaded, never shown on the UI's origin.
func forceDownload(p string) bool { return reForceDL.MatchString(p) }

var (
	reRootItem = regexp.MustCompile(`^/[^/]+/?$`)
	reRootDest = regexp.MustCompile(`^(https?://[^/]+)?/[^/]+/?$`)
)

// rootLock mirrors ROOT_LOCK_RULES: nothing is created, renamed or deleted directly at the root.
func rootLock(r *http.Request, p string) string {
	switch r.Method {
	case "PUT", "MKCOL", "DELETE", "MOVE":
		if reRootItem.MatchString(p) {
			return "Blocked: files and folders cannot be created, renamed or deleted directly at Root. Open a folder first."
		}
	}
	switch r.Method {
	case "COPY", "MOVE":
		if reRootDest.MatchString(r.Header.Get("Destination")) {
			return "Blocked: the destination is directly at Root. Choose a folder."
		}
	}
	return ""
}

// ---------------------------------------------------------------------------------------------------------
// Sign-in check: the API decides (like nginx auth_request /__wpro_auth_check did)

// p is the path that will be served (cleanPath), never the raw request line: the API must decide about the same path
// ("/#/../private/x" was "/" for the API and /private/x here). Destination was normalised by ServeHTTP.
// The second result is set for the root folder when the user may not see all of it (header X-WPro-Shares).
func (s *server) authorize(w http.ResponseWriter, r *http.Request, p string) (string, map[string]bool, bool) {
	req, _ := http.NewRequestWithContext(r.Context(), "GET", "http://"+s.c.API+"/__wpro_api/auth_check", nil)
	req.Host = r.Host
	req.Header.Set("X-Real-IP", clientIP(r))
	req.Header.Set("X-Original-URI", escapePath(p))
	req.Header.Set("X-Original-Method", r.Method)
	if v := r.Header.Get("Destination"); v != "" {
		req.Header.Set("X-Original-Destination", v)
	}
	if v := r.Header.Get("Cookie"); v != "" {
		req.Header.Set("Cookie", v)
	}
	if v := r.Header.Get("Authorization"); v != "" {
		req.Header.Set("Authorization", v)
	}
	if isIngress(r) {
		req.Header.Set(ingressHeaderName, s.c.IngressToken)
	}
	for _, h := range []string{"X-Forwarded-Proto", "X-Forwarded-For"} {
		if v, ok := r.Header[h]; ok {
			req.Header[h] = v
		}
	}
	res, err := s.authHTTP.Do(req)
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("auth_check: %v", err)
		}
		errorPage(w, http.StatusInternalServerError)
		return "", nil, false
	}
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	res.Body.Close()
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		var only map[string]bool
		if v, ok := res.Header["X-Wpro-Shares"]; ok && p == "/" {
			only = map[string]bool{}
			for _, n := range strings.Split(v[0], ",") {
				if n, err := url.PathUnescape(n); err == nil && n != "" {
					only[n] = true
				}
			}
		}
		return res.Header.Get("X-Wpro-User"), only, true
	case res.StatusCode == http.StatusUnauthorized && isIngress(r):
		log.Printf("ingress: the API refused the Ingress secret (no accounts, or the API was started without INGRESS_TOKEN)")
		errorPage(w, http.StatusForbidden)
	case res.StatusCode == http.StatusUnauthorized:
		loginOrBasic(w, r)
	case res.StatusCode == http.StatusForbidden:
		errorPage(w, http.StatusForbidden)
	default:
		errorPage(w, http.StatusInternalServerError)
	}
	return "", nil, false
}

// loginOrBasic: browsers go to the sign-in page, WebDAV clients get a Basic challenge (@login_or_basic).
func loginOrBasic(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	for _, k := range []string{"Cache-Control", "X-Content-Type-Options", "Content-Disposition"} {
		h.Del(k)
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html") {
		h.Set("Location", "/.fancyindex/login.html?rd="+r.RequestURI)
		errorPage(w, http.StatusFound)
		return
	}
	h.Set("WWW-Authenticate", `Basic realm="OmniDrive Pro WebDAV"`)
	textError(w, http.StatusUnauthorized, "Authentication required")
}

func (s *server) proxyAPI(w http.ResponseWriter, r *http.Request, maxBody int64) {
	if r.ContentLength > maxBody {
		errorPage(w, http.StatusRequestEntityTooLarge)
		return
	}
	if r.Body != nil && r.ContentLength < 0 {
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	}
	s.proxy.ServeHTTP(w, r)
}

// ---------------------------------------------------------------------------------------------------------
// Client IP (nginx realip: set_real_ip_from <trusted>, real_ip_header, real_ip_recursive on)

type ipKey struct{}

func (s *server) withClientIP(r *http.Request) *http.Request {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := host
	trusted, header := s.trusted, s.c.RealIPHeader
	if isIngress(r) { // nginx: set_real_ip_from 172.30.32.2; real_ip_header X-Forwarded-For
		trusted, header = s.ingFrom, "X-Forwarded-For"
	}
	if len(trusted) > 0 && inNets(trusted, host) {
		if v := r.Header.Get(header); v != "" {
			parts := strings.Split(v, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				if net.ParseIP(cand) == nil {
					break
				}
				ip = cand
				if !inNets(trusted, cand) {
					break
				}
			}
		}
	}
	return r.WithContext(context.WithValue(r.Context(), ipKey{}, ip))
}

func inNets(nets []*net.IPNet, ip string) bool {
	a := net.ParseIP(ip)
	if a == nil {
		return false
	}
	for _, n := range nets {
		if n.Contains(a) {
			return true
		}
	}
	return false
}

func clientIP(r *http.Request) string {
	if v, ok := r.Context().Value(ipKey{}).(string); ok {
		return v
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

// ---------------------------------------------------------------------------------------------------------
// Logs: stdout (nginx "combined") + audit.jsonl for PUT DELETE MKCOL COPY MOVE GET (format wpro_audit)

// maskLink: whoever knows the token of a share link can open it, so logs only name its beginning (enough to tell links
// apart). p is a path; anything but /s/<token> comes back as it is.
func maskLink(p string) string {
	i := strings.Index(p, "/s/")
	if i < 0 || strings.Trim(p[:i], "/.") != "" {
		return p
	}
	return p[:i] + "/s/" + maskToken(strings.TrimLeft(p[i+3:], "/"))
}

func maskToken(rest string) string {
	token, _, _ := strings.Cut(rest, "/")
	if strings.HasSuffix(token, "***") {
		return token // already done
	}
	if len(token) < 16 {
		return "***" // too short to show any of it
	}
	return truncRunes(token, 6) + "***"
}

// logPath is maskLink for a path as a client wrote it (/x/../s/..., //s/...).
func logPath(raw string) string {
	p, ok := cleanPath(raw)
	if !ok && strings.Contains(raw, "/s/") {
		return "(refused path)"
	}
	if m := maskLink(p); m != p {
		return m
	}
	return raw
}

// loggedURI: the request as it came, or the masked path for a share link however it was written.
func loggedURI(r *http.Request) string {
	if p := logPath(r.URL.Path); p != r.URL.Path {
		return p
	}
	return r.RequestURI
}

// maskReferer: the page of a link sends its own address along with the password form. It may be behind a prefix
// (reverse proxy, Home Assistant Ingress).
func maskReferer(ref string) string {
	if !strings.Contains(ref, "/s/") && !strings.Contains(ref, "%") {
		return ref
	}
	u, err := url.Parse(ref)
	if err != nil {
		return "(unreadable)"
	}
	i := strings.Index(u.Path, "/s/")
	if i < 0 {
		return ref
	}
	return u.Scheme + "://" + u.Host + u.Path[:i] + "/s/" + maskToken(u.Path[i+3:])
}

func (s *server) logRequest(r *http.Request, rec *recorder, user string, start time.Time) {
	if s.logOut == nil && s.audit == nil {
		return
	}
	now := time.Now()
	s.logMu.Lock()
	defer s.logMu.Unlock()
	if s.logOut != nil {
		fmt.Fprintf(s.logOut, "%s - %s [%s] %q %d %d %q %q\n", clientIP(r), dash(user),
			now.Format("02/Jan/2006:15:04:05 -0700"), r.Method+" "+loggedURI(r)+" "+r.Proto, rec.status, rec.bytes,
			dash(maskReferer(r.Referer())), dash(r.UserAgent()))
	}
	if s.audit != nil {
		switch r.Method {
		case "PUT", "DELETE", "MKCOL", "COPY", "MOVE", "GET":
			p, _ := cleanPath(r.URL.Path)
			b, _ := json.Marshal(struct {
				Time   string `json:"time"`
				User   string `json:"user"`
				IP     string `json:"ip"`
				Method string `json:"method"`
				Path   string `json:"path"`
				Status int    `json:"status"`
			}{now.Format("2006-01-02T15:04:05-07:00"), user, clientIP(r), r.Method, maskLink(p), rec.status})
			s.audit.Write(append(b, '\n'))
		}
	}
	_ = start
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// ---------------------------------------------------------------------------------------------------------
// Response helpers

type recorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (r *recorder) WriteHeader(code int) {
	if r.wroteHeader { // x/net/webdav can write a second status after an error; the first one was sent
		return
	}
	r.status, r.wroteHeader = code, true
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

func (r *recorder) ReadFrom(src io.Reader) (int64, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	n, err := io.Copy(r.ResponseWriter, src) // uses sendfile when the connection allows it
	r.bytes += n
	return n, err
}

func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// errorPage writes nginx's small HTML error page.
func errorPage(w http.ResponseWriter, code int) {
	text := fmt.Sprintf("%d %s", code, http.StatusText(code))
	body := "<html>\r\n<head><title>" + text + "</title></head>\r\n<body>\r\n<center><h1>" + text +
		"</h1></center>\r\n<hr><center>OmniDrive</center>\r\n</body>\r\n</html>\r\n"
	h := w.Header()
	h.Del("Content-Disposition")
	h.Set("Content-Type", "text/html")
	h.Set("Content-Length", fmt.Sprint(len(body)))
	w.WriteHeader(code)
	io.WriteString(w, body)
}

func textError(w http.ResponseWriter, code int, msg string) {
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream") // nginx "return <code> text" uses default_type
	h.Set("Content-Length", fmt.Sprint(len(msg)))
	w.WriteHeader(code)
	io.WriteString(w, msg)
}
