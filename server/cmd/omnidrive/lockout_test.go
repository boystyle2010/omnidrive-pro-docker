package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func newTestLockout(limit int) (*lockout, *fakeClock) {
	c := &fakeClock{time.Unix(1e9, 0)}
	return &lockout{now: c.now, max: limit}, c
}

func wrongTry(l *lockout, key string) (locked bool) {
	_, locked = l.attempt(key, func() (bool, bool) { return false, true })
	return locked
}

func rightTry(l *lockout, key string) (ok bool) {
	ok, _ = l.attempt(key, func() (bool, bool) { return true, true })
	return ok
}

// consistent: the lists and the map hold the same keys, each in the list of its number of failures.
func consistent(t *testing.T, l *lockout) {
	t.Helper()
	n := 0
	for i := range l.byN {
		var last time.Time
		for e := l.byN[i].Front(); e != nil; e = e.Next() {
			x := e.Value.(*lockEntry)
			if len(x.times) != i || l.fails[x.key] != e || x.times[i-1].Before(last) {
				t.Fatalf("list %d is wrong", i)
			}
			last = x.times[i-1]
			n++
		}
	}
	if n != len(l.fails) || len(l.held) != 0 {
		t.Fatalf("%d in the lists, %d in the map, %d held", n, len(l.fails), len(l.held))
	}
}

// Long made-up names cost no more memory than short ones, and are forgotten without anyone asking for them again.
func TestLockoutMemory(t *testing.T) {
	l, c := newTestLockout(0)
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	for i := range 5000 {
		wrongTry(l, "ip|"+fmt.Sprint(i)+strings.Repeat("x", 40000))
	}
	runtime.GC()
	runtime.ReadMemStats(&b)
	if kept := int64(b.HeapAlloc) - int64(a.HeapAlloc); kept > 5<<20 {
		t.Errorf("5000 names of 40 KB keep %d KB", kept>>10)
	}
	consistent(t, l)
	c.t = c.t.Add(loginWindow - time.Second)
	wrongTry(l, "ip|late")
	if len(l.fails) != 5001 {
		t.Fatalf("%d keys, want 5001: forgotten too early", len(l.fails))
	}
	c.t = c.t.Add(time.Second)
	rightTry(l, "ip|somebody else")
	if len(l.fails) != 1 {
		t.Errorf("%d keys after the window, want 1", len(l.fails))
	}
	consistent(t, l)
}

// A flood of made-up names never unlocks the account being guessed, nor resets one that is close to the limit.
func TestLockoutFlood(t *testing.T) {
	l, c := newTestLockout(100)
	for range maxLoginFails {
		wrongTry(l, "ip|victim")
	}
	for range maxLoginFails - 1 {
		wrongTry(l, "ip|nearly")
	}
	for i := range 5000 {
		c.t = c.t.Add(time.Millisecond)
		wrongTry(l, fmt.Sprint("ip|junk", i))
		wrongTry(l, fmt.Sprint("ip|junk", i))
	}
	consistent(t, l)
	if len(l.fails) != 100 {
		t.Errorf("%d keys, want 100", len(l.fails))
	}
	if rightTry(l, "ip|victim") {
		t.Error("the flood unlocked the victim")
	}
	wrongTry(l, "ip|nearly")
	if rightTry(l, "ip|nearly") {
		t.Error("the flood made the server forget 9 wrong guesses")
	}
	if !rightTry(l, "ip|honest") {
		t.Error("someone else cannot sign in during the flood")
	}
	c.t = c.t.Add(loginWindow)
	if !rightTry(l, "ip|victim") {
		t.Error("still locked after the window")
	}
}

// Only locked keys left: a new key is refused without trying its secret; known keys go on; it ends with the window.
func TestLockoutFullOfLocked(t *testing.T) {
	l, c := newTestLockout(20)
	wrongTry(l, "known")
	for i := range 19 {
		for range maxLoginFails {
			wrongTry(l, fmt.Sprint("bot", i))
		}
	}
	for range maxLoginFails - 1 {
		wrongTry(l, "known")
	}
	if len(l.fails) != 20 || l.weakest() != nil {
		t.Fatalf("%d keys, not all locked", len(l.fails))
	}
	tried := false
	if ok, locked := l.attempt("new", func() (bool, bool) { tried = true; return true, true }); ok || !locked || tried {
		t.Errorf("new key: ok %v, locked %v, tried %v", ok, locked, tried)
	}
	for i := range 19 {
		if rightTry(l, fmt.Sprint("bot", i)) {
			t.Fatal("a locked key was given up")
		}
	}
	c.t = c.t.Add(loginWindow)
	if !rightTry(l, "new") {
		t.Error("still refused after the window")
	}
	consistent(t, l)
}

// The window slides: ten failures count only while all ten are less than 300 s old.
func TestLockoutWindow(t *testing.T) {
	l, c := newTestLockout(0)
	for range maxLoginFails {
		wrongTry(l, "k")
		c.t = c.t.Add(20 * time.Second)
	}
	if rightTry(l, "k") {
		t.Fatal("not locked")
	}
	c.t = c.t.Add(100 * time.Second) // the first one is 300 s old
	if wrongTry(l, "k") {
		t.Fatal("still locked")
	}
	if rightTry(l, "k") { // the second one is still inside
		t.Fatal("one more wrong guess did not lock again")
	}
	consistent(t, l)
}

// Many at once, more keys than fit (go test -race).
func TestLockoutConcurrent(t *testing.T) {
	l := &lockout{max: 50}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 500 {
				if key := fmt.Sprint((g*31 + i) % 200); i%7 == 0 {
					rightTry(l, key)
				} else {
					wrongTry(l, key)
				}
			}
		}()
	}
	wg.Wait()
	consistent(t, l)
	if len(l.fails) > 50+16 {
		t.Errorf("%d keys, limit 50", len(l.fails))
	}
}

// Every way to try a secret, over HTTP: ten wrong ones are tried, then the right one is refused; from another address
// it works. No key holds the user name or the token of the link as text (lockKey is a hash).
func TestLockoutEveryWay(t *testing.T) {
	a := limitsAPI(t)
	os.WriteFile(filepath.Join(a.c.DataDir, "homeos_link.json"), []byte(`{"secret":"hos_right","account":"bob"}`), 0o600)
	os.MkdirAll(filepath.Join(a.c.Root, "media"), 0o755)
	os.WriteFile(filepath.Join(a.c.Root, "media", "f.txt"), []byte("x"), 0o644)
	os.WriteFile(a.c.ConfigPath, []byte(`{"users":[{"username":"bob","role":"admin","password":"first-pw"}],"shares":[{"name":"media","path":"`+
		filepath.Join(a.c.Root, "media")+`"}]}`), 0o600)
	send := func(ip, m, p, body string, h ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(m, p, strings.NewReader(body))
		r.Header.Set("X-Real-IP", ip)
		r.Header.Set("X-WPro-CSRF", "1")
		r.Header.Set("Content-Length", fmt.Sprint(len(body)))
		for i := 0; i < len(h); i += 2 {
			r.Header.Set(h[i], h[i+1])
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	login := func(ip, pw string) *httptest.ResponseRecorder {
		return send(ip, "POST", "/__wpro_api/login", `{"username":"bob","password":"`+pw+`"}`)
	}
	w := login("10.9.9.9", "first-pw")
	cookie, _, _ := strings.Cut(w.Header().Get("Set-Cookie"), ";")
	if w.Code != 200 || cookie == "" {
		t.Fatalf("sign-in: %d %s", w.Code, w.Body)
	}
	made := func(route, body, field string) string {
		w := send("10.9.9.9", "POST", "/__wpro_api/"+route, body, "Cookie", cookie)
		var m map[string]any
		json.Unmarshal(w.Body.Bytes(), &m)
		s, _ := m[field].(string)
		if s == "" {
			t.Fatalf("%s: %d %s", route, w.Code, w.Body)
		}
		return s
	}
	token := made("token_create", `{"name":"t"}`, "token")
	link := made("share", `{"path":"/media/f.txt","password":"link-pw","ttl":3600}`, "token")
	var nonce atomic.Int64
	ticket := func(secret string) string {
		now := time.Now().Unix()
		p := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"iss":"homeos","user":"x","iat":%d,"exp":%d,"nonce":"nonce-%012d"}`, now, now+60, nonce.Add(1)))
		m := hmac.New(sha256.New, []byte(secret))
		m.Write([]byte("v1." + p))
		return "v1." + p + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	}
	basic := func(pw string) string { return "Basic " + base64.StdEncoding.EncodeToString([]byte("bob:"+pw)) }
	ways := []struct {
		name string
		try  func(ip string, right bool) bool // did it get in?
	}{
		{"Basic auth", func(ip string, right bool) bool {
			return send(ip, "GET", "/__wpro_api/auth_check", "", "Authorization", basic(pick(right, "first-pw"))).Code != 401
		}},
		{"API token", func(ip string, right bool) bool {
			return send(ip, "GET", "/__wpro_api/v1/info", "", "Authorization", "Bearer "+pick(right, token)).Code == 200
		}},
		{"Home OS sign-in", func(ip string, right bool) bool {
			w := send(ip, "GET", "/__wpro_api/homeos_sso?ticket="+url.QueryEscape(ticket(pick(right, "hos_right"))), "")
			return w.Header().Get("Set-Cookie") != ""
		}},
		{"Home OS backup", func(ip string, right bool) bool {
			return send(ip, "POST", "/__wpro_api/v1/homeos_backup", "", "X-HomeOS-Ticket", ticket(pick(right, "hos_right"))).Code == 413
		}},
		{"web sign-in", func(ip string, right bool) bool { return login(ip, pick(right, "first-pw")).Code == 200 }},
		{"change password", func(ip string, right bool) bool { // the new one is too short: 400 = the old one was right
			return send(ip, "POST", "/__wpro_api/change_password", `{"old":"`+pick(right, "first-pw")+`","new":"x"}`, "Cookie", cookie).Code == 400
		}},
		{"share link password", func(ip string, right bool) bool {
			return send(ip, "POST", "/s/"+link, "password="+pick(right, "link-pw")).Code == 200
		}},
	}
	for i, way := range ways {
		t.Run(way.name, func(t *testing.T) {
			ip, other := fmt.Sprintf("10.0.0.%d", i+1), fmt.Sprintf("10.0.1.%d", i+1)
			before := len(a.fails.fails)
			var wg sync.WaitGroup
			for range maxLoginFails {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if way.try(ip, false) {
						t.Error("a wrong one got in")
					}
				}()
			}
			wg.Wait()
			if n := len(a.fails.fails) - before; n != 1 {
				t.Errorf("%d keys counted, want 1", n)
			}
			if way.try(ip, true) {
				t.Error("not locked after 10 wrong ones")
			}
			if !way.try(other, true) {
				t.Error("the right one is refused from another address")
			}
		})
	}
	consistent(t, &a.fails)
}

func pick(right bool, secret string) string {
	if right {
		return secret
	}
	return "wrong"
}

// A refused user name of any length does not fill the audit log.
func TestLoginFailAuditName(t *testing.T) {
	a := limitsAPI(t)
	body := `{"username":"` + strings.Repeat("é", 200000) + `","password":"x"}`
	r := httptest.NewRequest("POST", "/__wpro_api/login", strings.NewReader(body))
	r.Header.Set("X-WPro-CSRF", "1")
	r.Header.Set("Content-Length", fmt.Sprint(len(body)))
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	b, _ := os.ReadFile(a.auditFile())
	if w.Code != http.StatusUnauthorized || len(b) > 1000 || !strings.Contains(string(b), "LOGIN_FAIL") {
		t.Errorf("%d, %d bytes in the audit log", w.Code, len(b))
	}
}
