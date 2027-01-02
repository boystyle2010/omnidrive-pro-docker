package main

// Sign-in for the API: web sessions (cookie wpro_sess, same session.secret / sessions.json as the Python API had,
// so nobody was signed out by the switch), PBKDF2 passwords, new-device notice, read-only API
// tokens and the signed "Sign-in from Home OS" tickets.

import (
	"bytes"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"hash"
	"log"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

func tokenHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// tokenURLSafe is Python's secrets.token_urlsafe(n).
func tokenURLSafe(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func eqStr(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func now() int64 { return time.Now().Unix() }

// ---- Session secret + sessions --------------------------------------------------------------------------

type session struct {
	User     string `json:"user"`
	Created  int64  `json:"created"`
	LastSeen int64  `json:"last_seen"`
	Exp      int64  `json:"exp"`
	IP       string `json:"ip"`
	LastIP   string `json:"last_ip"`
	UA       string `json:"ua"`
	New      bool   `json:"new"`
	Via      string `json:"via,omitempty"`
	Ack      bool   `json:"ack,omitempty"`
}

type sessionStore struct {
	mu     sync.Mutex
	secret []byte
	order  []string
	m      map[string]*session
}

func (a *apiServer) secretFile() string   { return filepath.Join(a.c.DataDir, "session.secret") }
func (a *apiServer) sessionsFile() string { return filepath.Join(a.c.DataDir, "sessions.json") }

// loadSecret: a damaged key (empty, cut, zeros) is replaced, which signs everyone out. Signing with it would let anyone
// make a good signature.
func (a *apiServer) loadSecret() error {
	f := a.secretFile()
	_, err := a.readState(f, func(b []byte) error {
		a.sess.secret = []byte(strings.TrimSpace(string(b)))
		if len(a.sess.secret) < 32 || bytes.ContainsFunc(a.sess.secret, func(r rune) bool { return r <= ' ' || r > '~' }) {
			a.sess.secret = nil
			return errShape
		}
		return nil
	})
	if err != nil {
		return err
	}
	if a.sess.secret != nil {
		_ = os.Chmod(f, 0o600)
		return nil
	}
	nw := tokenHex(32)
	if err := writeFileAtomic(f, []byte(nw), 0o600); err != nil {
		return err
	}
	a.sess.secret = []byte(nw)
	return nil
}

func (a *apiServer) loadSessions() error {
	a.sess.m, a.sess.order = map[string]*session{}, nil
	_, err := a.readState(a.sessionsFile(), func(data []byte) error {
		v, err := decodeOrdered(data)
		if err != nil {
			return err
		}
		o, ok := v.(*omap)
		if !ok {
			return errShape
		}
		t := now()
		for _, k := range o.keys {
			raw, _ := json.Marshal(o.m[k])
			var s session
			if json.Unmarshal(raw, &s) != nil || s.Exp <= t {
				continue
			}
			a.sess.m[k] = &s
			a.sess.order = append(a.sess.order, k)
		}
		return nil
	})
	return err
}

// saveSessions: call with sess.mu held.
func (a *apiServer) saveSessions() error {
	o := newOmap()
	for _, k := range a.sess.order {
		if s, ok := a.sess.m[k]; ok {
			o.set(k, s)
		}
	}
	b, _ := o.MarshalJSON()
	err := writeFileAtomic(a.sessionsFile(), b, 0o600)
	if err != nil {
		log.Printf("sessions: not saved: %v", err)
	}
	return err
}

// endSessions (sess.mu held) ends these sessions for good. When that cannot be saved they all go on: one that is ended in
// memory only would come back with the next start, after somebody was told that it is gone.
func (a *apiServer) endSessions(sids []string) error {
	m, order := maps.Clone(a.sess.m), slices.Clone(a.sess.order)
	for _, k := range sids {
		a.dropSession(k)
	}
	err := a.saveSessions()
	if err != nil {
		a.sess.m, a.sess.order = m, order
	}
	return err
}

func (a *apiServer) dropSession(sid string) {
	delete(a.sess.m, sid)
	for i, k := range a.sess.order {
		if k == sid {
			a.sess.order = append(a.sess.order[:i], a.sess.order[i+1:]...)
			break
		}
	}
}

func (a *apiServer) sessSign(sid string) string {
	m := hmac.New(sha256.New, a.sess.secret)
	m.Write([]byte(sid))
	return hex.EncodeToString(m.Sum(nil))
}

var reDigitsDots = regexp.MustCompile(`[0-9._]+`)

func (a *apiServer) isNewDevice(user, ua string) bool {
	sum := sha256.Sum256([]byte(user + "|" + reDigitsDots.ReplaceAllString(ua, "")))
	fp := hex.EncodeToString(sum[:])[:20]
	file := filepath.Join(a.c.DataDir, "known_devices.json")
	var known []string
	damaged, err := a.readState(file, func(b []byte) error { return json.Unmarshal(b, &known) })
	if damaged || err != nil { // unknown: better one warning too many
		known = nil
	}
	has := false
	for _, k := range known {
		if k == fp {
			has = true
			break
		}
	}
	isNew := (len(known) > 0 || damaged || err != nil) && !has
	if !has && err == nil {
		known = append(known, fp)
		if len(known) > 300 {
			known = known[len(known)-300:]
		}
		_ = writeFileAtomic(file, pyJSON(known), 0o600)
	}
	return isNew
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func (a *apiServer) createSession(user string, ttl int64, ip, ua, via string) string {
	t := now()
	sid := tokenURLSafe(12)
	a.sess.mu.Lock()
	defer a.sess.mu.Unlock()
	for _, k := range append([]string(nil), a.sess.order...) {
		if a.sess.m[k].Exp <= t {
			a.dropSession(k)
		}
	}
	a.dropOldest(user, maxSessions-1)
	s := &session{User: user, Created: t, LastSeen: t, Exp: t + ttl, IP: ip, LastIP: ip, UA: truncRunes(ua, 200), Via: via}
	if via == "" { // Sign-in from Home OS: Home OS already checked the person, so no "new device" warning
		s.New = a.isNewDevice(user, ua)
	}
	a.sess.m[sid] = s
	a.sess.order = append(a.sess.order, sid)
	_ = a.saveSessions() // not saved: this device signs in again after a restart
	return sid + "." + a.sessSign(sid)
}

const maxSessions = 100 // per user; the file is written whole at every change

// dropOldest signs out the devices of user not seen for the longest time until keep are left (sess.mu held).
func (a *apiServer) dropOldest(user string, keep int) {
	for {
		n, old := 0, ""
		for _, k := range a.sess.order {
			if s := a.sess.m[k]; s.User == user {
				if n++; old == "" || s.LastSeen < a.sess.m[old].LastSeen {
					old = k
				}
			}
		}
		if n <= keep {
			return
		}
		a.dropSession(old)
	}
}

func (a *apiServer) rotateSecret() (int, error) {
	a.sess.mu.Lock()
	defer a.sess.mu.Unlock()
	nw := tokenHex(32)
	if err := writeFileAtomic(a.secretFile(), []byte(nw), 0o600); err != nil {
		return 0, err
	}
	a.sess.secret = []byte(nw)
	n := len(a.sess.m)
	a.sess.m, a.sess.order = map[string]*session{}, nil
	_ = a.saveSessions() // the new key alone ends every session, also the ones still in the file
	return n, nil
}

// verifySession returns the user and session id of a good cookie value.
func (a *apiServer) verifySession(token, ip string) (string, string) {
	i := strings.LastIndexByte(token, '.')
	if i < 0 {
		return "", ""
	}
	sid, sig := token[:i], token[i+1:]
	a.sess.mu.Lock()
	defer a.sess.mu.Unlock()
	if !hmac.Equal([]byte(sig), []byte(a.sessSign(sid))) {
		return "", ""
	}
	t := now()
	s := a.sess.m[sid]
	if s == nil || s.Exp < t || !a.userExists(s.User) {
		return "", ""
	}
	if t-s.LastSeen >= 60 || (ip != "" && ip != s.LastIP) {
		s.LastSeen = t
		if ip != "" {
			s.LastIP = ip
		}
		_ = a.saveSessions()
	}
	return s.User, sid
}

// revokeSession: err = not saved, the session goes on.
func (a *apiServer) revokeSession(sid, onlyUser string) (bool, error) {
	a.sess.mu.Lock()
	defer a.sess.mu.Unlock()
	s := a.sess.m[sid]
	if s == nil || (onlyUser != "" && s.User != onlyUser) {
		return false, nil
	}
	return true, a.endSessions([]string{sid})
}

func (a *apiServer) revokeOthers(keep, onlyUser string) (int, error) {
	a.sess.mu.Lock()
	defer a.sess.mu.Unlock()
	var end []string
	for _, k := range a.sess.order {
		if k != keep && (onlyUser == "" || a.sess.m[k].User == onlyUser) {
			end = append(end, k)
		}
	}
	if len(end) == 0 {
		return 0, nil
	}
	return len(end), a.endSessions(end)
}

type sessionOut struct {
	SID      string `json:"sid"`
	User     string `json:"user"`
	IP       string `json:"ip"`
	LastIP   string `json:"last_ip"`
	UA       string `json:"ua"`
	Created  int64  `json:"created"`
	LastSeen int64  `json:"last_seen"`
	Exp      int64  `json:"exp"`
	Current  bool   `json:"current"`
	New      bool   `json:"new"`
	Ack      bool   `json:"ack"`
	Via      string `json:"via"`
}

func (a *apiServer) listSessions(current, onlyUser string) []sessionOut {
	t := now()
	a.sess.mu.Lock()
	items := []sessionOut{}
	for _, sid := range a.sess.order {
		v := a.sess.m[sid]
		if v.Exp <= t || (onlyUser != "" && v.User != onlyUser) {
			continue
		}
		items = append(items, sessionOut{sid, v.User, v.IP, v.LastIP, v.UA, v.Created, v.LastSeen, v.Exp, sid == current,
			v.New && t-v.Created < 604800, v.Ack, v.Via})
	}
	a.sess.mu.Unlock()
	stableSort(len(items), func(i, j int) bool {
		if items[i].Current != items[j].Current {
			return items[i].Current
		}
		return items[i].LastSeen > items[j].LastSeen
	}, func(i, j int) { items[i], items[j] = items[j], items[i] })
	return items
}

// stableSort: insertion sort (lists are small), keeps equal items in order like Python's sort.
func stableSort(n int, less func(i, j int) bool, swap func(i, j int)) {
	for i := 1; i < n; i++ {
		for j := i; j > 0 && less(j, j-1); j-- {
			swap(j, j-1)
		}
	}
}

// ---- Passwords ------------------------------------------------------------------------------------------

type pwCache struct {
	mu  sync.Mutex
	key []byte
	m   map[string]time.Time
}

var dummyHash = "pbkdf2_sha512$600000$" + strings.Repeat("00", 16) + "$" + strings.Repeat("00", 64)

// pbkdf2Check: at most 2 hashes at once (a burst of guesses cannot hang the CPU).
func (a *apiServer) pbkdf2Check(stored, password string) bool {
	a.pbkdf2Sem <- struct{}{}
	defer func() { <-a.pbkdf2Sem }()
	return pbkdf2CheckRaw(stored, password)
}

func pbkdf2CheckRaw(stored, password string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 {
		return false
	}
	var h func() hash.Hash
	switch parts[0] {
	case "pbkdf2_sha256":
		h = sha256.New
	case "pbkdf2_sha512":
		h = sha512.New
	default:
		return false
	}
	it, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return false
	}
	it = max(1, min(it, 5000000))
	salt, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	key, err := pbkdf2.Key(h, password, salt, it, h().Size())
	if err != nil {
		return false
	}
	return hmac.Equal([]byte(hex.EncodeToString(key)), []byte(parts[3]))
}

var pwRounds = 600000 // tests use fewer

func makePwHash(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key, _ := pbkdf2.Key(sha512.New, pw, salt, pwRounds, 64)
	return "pbkdf2_sha512$" + strconv.Itoa(pwRounds) + "$" + hex.EncodeToString(salt) + "$" + hex.EncodeToString(key)
}

func (a *apiServer) verifyCredentials(username, password string) bool {
	var found *omap
	for _, u := range a.users() {
		if eqStr(u.str("username", ""), username) { // the first one, like userRole and the password change
			found = u
			break
		}
	}
	if found != nil && len(found.keys) == 0 {
		found = nil
	}
	stored, legacy := "", ""
	if found != nil {
		if v, _ := found.get("password_hash"); pyTruthy(v) {
			stored = pyStr(v)
		}
		if v, _ := found.get("password"); pyTruthy(v) && !haKeepMarkers[strings.ToLower(strings.TrimSpace(pyStr(v)))] {
			legacy = pyStr(v)
		}
	}
	m := hmac.New(sha256.New, a.pw.key)
	m.Write([]byte(username + "\x00" + password + "\x00" + stored + "\x00" + legacy))
	ck := hex.EncodeToString(m.Sum(nil))
	t := time.Now()
	a.pw.mu.Lock()
	if found != nil && a.pw.m[ck].After(t) {
		a.pw.mu.Unlock()
		return true
	}
	a.pw.mu.Unlock()
	ok := false
	switch {
	case found != nil && stored != "":
		ok = a.pbkdf2Check(stored, password)
	case found != nil && legacy != "":
		ok = eqStr(legacy, password)
	default:
		a.pbkdf2Check(dummyHash, password)
	}
	if ok {
		a.pw.mu.Lock()
		if len(a.pw.m) > 2000 {
			for k, v := range a.pw.m {
				if !v.After(t) {
					delete(a.pw.m, k)
				}
			}
		}
		a.pw.m[ck] = t.Add(300 * time.Second)
		a.pw.mu.Unlock()
	}
	return ok
}

// ---- API tokens (read-only, for Home OS and other dashboards) -------------------------------------------
// "odp_<hex>": only its SHA-256 is stored. A token acts as the admin who created it, but ONLY on the read-only
// /__wpro_api/v1/* routes (never WebDAV, writes, the terminal or account settings).

type apiToken struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Hash     string `json:"hash"`
	User     string `json:"user"`
	Created  int64  `json:"created"`
	LastUsed int64  `json:"last_used"`
	LastIP   string `json:"last_ip"`
}

type tokenPublic struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	User     string `json:"user"`
	Created  int64  `json:"created"`
	LastUsed int64  `json:"last_used"`
	LastIP   string `json:"last_ip"`
}

func (t apiToken) public() tokenPublic {
	return tokenPublic{t.ID, t.Name, t.User, t.Created, t.LastUsed, t.LastIP}
}

func (a *apiServer) tokensFile() string { return filepath.Join(a.c.DataDir, "api_tokens.json") }

// tokensLoad: tokMu held.
func (a *apiServer) tokensLoad() ([]apiToken, error) {
	items := []apiToken{}
	damaged, err := a.readState(a.tokensFile(), func(b []byte) error { return json.Unmarshal(b, &items) })
	if damaged || err != nil || items == nil {
		items = []apiToken{}
	}
	return items, err
}

func (a *apiServer) tokensSave(items []apiToken) error {
	return writeFileAtomic(a.tokensFile(), pyJSON(items), 0o600)
}

func tokenHash(tok string) string { s := sha256.Sum256([]byte(tok)); return hex.EncodeToString(s[:]) }

func (a *apiServer) tokenCreate(owner, name string) (string, apiToken, error) {
	name = truncRunes(strings.TrimSpace(name), 60)
	if name == "" {
		name = "API token"
	}
	tok := "odp_" + tokenHex(24)
	a.tokMu.Lock()
	defer a.tokMu.Unlock()
	items, err := a.tokensLoad()
	if err != nil {
		return "", apiToken{}, err
	}
	if len(items) >= 20 {
		return "", apiToken{}, valueErr("Too many tokens (max 20)")
	}
	item := apiToken{ID: tokenHex(6), Name: name, Hash: tokenHash(tok), User: owner, Created: now()}
	items = append(items, item)
	if err := a.tokensSave(items); err != nil {
		return "", apiToken{}, err
	}
	return tok, item, nil
}

func (a *apiServer) tokenDelete(id string) (bool, error) {
	a.tokMu.Lock()
	defer a.tokMu.Unlock()
	items, err := a.tokensLoad()
	if err != nil {
		return false, err
	}
	left := items[:0:0]
	for _, t := range items {
		if t.ID != id {
			left = append(left, t)
		}
	}
	if len(left) == len(items) {
		return false, nil
	}
	return true, a.tokensSave(left)
}

func (a *apiServer) tokenLookup(tok, ip string) string {
	if !strings.HasPrefix(tok, "odp_") || len([]rune(tok)) > 100 {
		return ""
	}
	h := tokenHash(tok)
	a.tokMu.Lock()
	defer a.tokMu.Unlock()
	items, _ := a.tokensLoad()
	for i, t := range items {
		if eqStr(t.Hash, h) {
			owner := t.User
			if !a.userExists(owner) || !a.isAdmin(owner) {
				return ""
			}
			n := now()
			if n-t.LastUsed > 60 || t.LastIP != ip {
				items[i].LastUsed, items[i].LastIP = n, ip
				_ = a.tokensSave(items)
			}
			return owner
		}
	}
	return ""
}

// ---- Sign-in from Home OS (like AppManager Pro homeos_link.py) ------------------------------------------
// An admin creates a link code "hos_..." and pastes it in Home OS. Home OS signs tickets
// v1.<b64url JSON {iss, user, iat, exp, nonce}>.<b64url HMAC-SHA256(code, "v1." + JSON part)>: valid <= 120 s,
// 30 s clock skew, each nonce once. A good ticket acts as the admin who created the code.

type homeosLink struct {
	Secret  string `json:"secret"`
	Account string `json:"account"`
	Created int64  `json:"created"`
}

func (a *apiServer) homeosFile() string { return filepath.Join(a.c.DataDir, "homeos_link.json") }

// homeosLoad: hosMu held.
func (a *apiServer) homeosLoad() (homeosLink, error) {
	var d homeosLink
	damaged, err := a.readState(a.homeosFile(), func(b []byte) error { return json.Unmarshal(b, &d) })
	if damaged || err != nil {
		return homeosLink{}, err
	}
	return d, nil
}

type homeosPublic struct {
	Enabled bool   `json:"enabled"`
	Account string `json:"account"`
	Created int64  `json:"created"`
}

func (a *apiServer) homeosPublic() (homeosPublic, error) {
	a.hosMu.Lock()
	defer a.hosMu.Unlock()
	d, err := a.homeosLoad()
	return homeosPublic{d.Secret != "", d.Account, d.Created}, err
}

func (a *apiServer) homeosCreate(account string) (string, error) {
	code := "hos_" + tokenURLSafe(32)
	a.hosMu.Lock()
	defer a.hosMu.Unlock()
	return code, writeFileAtomic(a.homeosFile(), pyJSON(homeosLink{code, account, now()}), 0o600)
}

func (a *apiServer) homeosOff() error {
	a.hosMu.Lock()
	defer a.hosMu.Unlock()
	if err := os.Remove(a.homeosFile()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return syncDir(a.c.DataDir)
}

func b64urlDec(s string) ([]byte, error) {
	return base64.URLEncoding.DecodeString(s + strings.Repeat("=", (4-len(s)%4)%4))
}

// homeosTicketCheck returns the account for a good ticket, else the reason ("sig" = wrong signature).
func (a *apiServer) homeosTicketCheck(ticket string) (string, string) {
	a.hosMu.Lock()
	d, _ := a.homeosLoad()
	a.hosMu.Unlock()
	if d.Secret == "" || d.Account == "" {
		return "", "off"
	}
	if len([]rune(ticket)) > 2048 {
		return "", "format"
	}
	parts := strings.Split(ticket, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return "", "format"
	}
	m := hmac.New(sha256.New, []byte(d.Secret))
	m.Write([]byte("v1." + asciiReplace(parts[1])))
	got, err := b64urlDec(parts[2])
	if err != nil {
		return "", "format"
	}
	if !hmac.Equal(m.Sum(nil), got) {
		return "", "sig"
	}
	raw, err := b64urlDec(parts[1])
	if err != nil {
		return "", "format"
	}
	if !utf8.Valid(raw) {
		return "", "format"
	}
	v, err := decodeOrdered(raw)
	p, ok := v.(*omap)
	if err != nil || !ok {
		return "", "format"
	}
	if iss, isStr := p.m["iss"].(string); !isStr || iss != "homeos" {
		return "", "format"
	}
	iat, ok1 := pyInt(p.m["iat"])
	exp, ok2 := pyInt(p.m["exp"])
	if !ok1 || !ok2 {
		return "", "format"
	}
	t := now()
	if exp-iat > 120 || exp < iat || iat > t+30 || exp < t-30 {
		return "", "expired"
	}
	nonce, isStr := p.m["nonce"].(string)
	if !isStr || len([]rune(nonce)) < 8 || len([]rune(nonce)) > 128 {
		return "", "format"
	}
	a.hosMu.Lock()
	for k, v := range a.nonces {
		if v < t {
			delete(a.nonces, k)
		}
	}
	if _, seen := a.nonces[nonce]; seen {
		a.hosMu.Unlock()
		return "", "replay"
	}
	a.nonces[nonce] = exp + 60
	a.hosMu.Unlock()
	if !a.userExists(d.Account) || !a.isAdmin(d.Account) {
		return "", "account"
	}
	return d.Account, ""
}

// asciiReplace: str.encode("ascii", "replace") (non-ASCII becomes "?").
func asciiReplace(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 128 {
			b.WriteRune(r)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

// pyInt: int(x) for a JSON number or a string of digits.
func pyInt(v any) (int64, bool) {
	switch t := v.(type) {
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n, true
		}
		if f, err := t.Float64(); err == nil {
			return int64(f), true
		}
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return n, err == nil
	case bool:
		if t {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// homeosSafeNext: only a local path, quoted like urllib.parse.quote(nxt, safe="/%?=&:@!$'()*+,;~-._#").
func homeosSafeNext(nxt string) string {
	if !strings.HasPrefix(nxt, "/") || strings.HasPrefix(nxt, "//") || strings.Contains(nxt, "\\") ||
		len([]rune(nxt)) > 2048 || strings.ContainsAny(nxt, "\r\n\t") || strings.HasPrefix(nxt, "/__wpro_api") {
		return "/"
	}
	return pyQuote(nxt, "/%?=&:@!$'()*+,;~-._#")
}

// pyQuote is urllib.parse.quote(s, safe): letters, digits, "_.-~" and the safe characters are kept.
func pyQuote(s, safe string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9') || strings.IndexByte("_.-~", c) >= 0 ||
			(c < 128 && strings.IndexByte(safe, c) >= 0) {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{c})))
		}
	}
	return b.String()
}
