package main

// The locks of WebDAV clients. x/net/webdav's memLS says who may lock what; trackLS around it does what memLS leaves out:
//   - its tokens count up from the start time of the server, so a client could work out the token of someone else's lock
//     from its own: clients get a random one, memLS's never leaves this file;
//   - a client may ask for a lock without an end, and memLS keeps a lock on what was deleted;
//   - there is no limit on their number or size.

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/webdav"
)

const (
	lockDefault = 10 * time.Minute // no Timeout header, or "Infinite"
	lockMax     = time.Hour        // more is asked for
	maxLocks    = 1000             // of all clients together, held at the same time
	maxLockXML  = 16 << 10         // body of a LOCK: its <owner> stays in memory as long as the lock
)

var errTooManyLocks = errors.New("too many WebDAV locks")

// trackLS is the server's lock system. mu is held around every call of memLS, so both always know the same locks.
type trackLS struct {
	mu  sync.Mutex
	mem webdav.LockSystem
	m   map[string]*trackedLock // by the token clients see
	n   int                     // how many of them are clients'
}

type trackedLock struct {
	inner  string // memLS's token
	d      webdav.LockDetails
	client bool      // made by a LOCK request; else a lock of one request on what it writes
	exp    time.Time // clients' only. memLS is not told: it could not extend a lock that a long upload is using
	held   int       // requests that write under this lock now: it does not end before they do
	gone   bool      // what it locked was removed; ends with the last of these requests
}

func newTrackLS() *trackLS {
	return &trackLS{mem: webdav.NewMemLS(), m: map[string]*trackedLock{}}
}

func lockTime(d time.Duration) time.Duration {
	if d < 0 {
		return lockDefault
	}
	return min(d, lockMax)
}

// newLockToken: 128 random bits, written as a UUID (RFC 4918 6.5: a URI).
func newLockToken() string {
	var b [16]byte
	rand.Read(b[:]) // never fails (crypto/rand ends the program instead)
	return fmt.Sprintf("opaquelocktoken:%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// end forgets a lock nobody is using. mu is held.
func (t *trackLS) end(now time.Time, token string, l *trackedLock) error {
	err := t.mem.Unlock(now, l.inner)
	if err == webdav.ErrLocked {
		return err
	}
	delete(t.m, token)
	if l.client {
		t.n--
	}
	return err
}

// sweep ends the locks whose time is over. mu is held.
func (t *trackLS) sweep(now time.Time) {
	if t.n == 0 {
		return
	}
	for tok, l := range t.m {
		if l.client && l.held == 0 && !now.Before(l.exp) {
			t.end(now, tok, l)
		}
	}
}

// Create: a lock for the length of one request.
func (t *trackLS) Create(now time.Time, d webdav.LockDetails) (string, error) {
	return t.create(now, d, false)
}

func (t *trackLS) createClient(now time.Time, d webdav.LockDetails) (string, error) {
	return t.create(now, d, true)
}

func (t *trackLS) create(now time.Time, d webdav.LockDetails, client bool) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sweep(now)
	if client && t.n >= maxLocks {
		return "", errTooManyLocks // nobody else's lock makes room
	}
	l := &trackedLock{d: d, client: client}
	l.d.Root = slashClean(d.Root)
	if client {
		l.d.Duration = lockTime(d.Duration)
		l.exp = now.Add(l.d.Duration)
	}
	d = l.d
	d.Duration, d.OwnerXML = -1, ""
	inner, err := t.mem.Create(now, d)
	if err != nil {
		return "", err
	}
	l.inner = inner
	tok := newLockToken()
	t.m[tok] = l
	if client {
		t.n++
	}
	return tok, nil
}

// Refresh works during an upload too: a client extends its lock while it sends a large file.
func (t *trackLS) Refresh(now time.Time, token string, d time.Duration) (webdav.LockDetails, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sweep(now)
	l := t.m[token]
	if l == nil || !l.client || l.gone {
		return webdav.LockDetails{}, webdav.ErrNoSuchLock
	}
	l.d.Duration = lockTime(d)
	l.exp = now.Add(l.d.Duration)
	return l.d, nil
}

func (t *trackLS) Unlock(now time.Time, token string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sweep(now)
	l := t.m[token]
	if l == nil {
		return webdav.ErrNoSuchLock
	}
	return t.end(now, token, l)
}

// Confirm with memLS's tokens in place of the clients'. A token that is not in the list confirms nothing.
func (t *trackLS) Confirm(now time.Time, name0, name1 string, conditions ...webdav.Condition) (func(), error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sweep(now)
	var used []string
	var inner []webdav.Condition
	for _, c := range conditions {
		if l := t.m[c.Token]; l != nil && !l.gone {
			used = append(used, c.Token)
			c.Token = l.inner
			inner = append(inner, c)
		}
	}
	release, err := t.mem.Confirm(now, name0, name1, inner...)
	if err != nil {
		return nil, err
	}
	for _, tok := range used {
		t.m[tok].held++
	}
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		release()
		for _, tok := range used {
			l := t.m[tok]
			if l == nil {
				continue // unlocked meanwhile: named in the list, but not the lock that was used
			}
			if l.held--; l.held == 0 && l.gone {
				t.end(now, tok, l)
			}
		}
	}, nil
}

// under: the tokens of the locks at path n or below it, now.
func (t *trackLS) under(now time.Time, n string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sweep(now)
	var out []string
	for tok, l := range t.m {
		if !l.gone && inTree(l.d.Root, n) {
			out = append(out, tok)
		}
	}
	return out
}

// drop ends the clients' locks below path n, and with self the one at n too. For what a request has just removed: a lock
// ends with the resource it is on (RFC 4918 6.1), and does not move with it (7.6). A
// replaced destination still exists, so the lock on the destination itself stays (self false) and only what was in it goes.
// Only called by a request that was allowed to: every lock in the tree is one it named.
func (t *trackLS) drop(n string, self bool) {
	n = slashClean(n)
	now := time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	for tok, l := range t.m {
		if !l.client || !inTree(l.d.Root, n) || (l.d.Root == n && !self) {
			continue
		}
		if l.held > 0 || t.end(now, tok, l) == webdav.ErrLocked {
			l.gone = true
		}
	}
}

// prepare: what x/net/webdav does not check of a LOCK request (0: go on). It answers with the Timeout of the request, so
// that is set to what the lock gets.
func (t *trackLS) prepare(w http.ResponseWriter, r *http.Request) int {
	if d, ok := lockTimeout(r.Header.Get("Timeout")); ok {
		r.Header.Set("Timeout", "Second-"+strconv.FormatInt(int64(d/time.Second), 10))
	}
	if r.Body == nil {
		return 0
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxLockXML))
	if err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			return http.StatusRequestEntityTooLarge
		}
		return http.StatusBadRequest
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	if len(b) == 0 {
		return 0 // a refresh
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sweep(time.Now())
	if t.n >= maxLocks {
		return http.StatusInsufficientStorage
	}
	return 0
}

// lockTimeout reads a Timeout header the way x/net/webdav does (the first of a list); ok false: it will refuse it.
func lockTimeout(h string) (time.Duration, bool) {
	h, _, _ = strings.Cut(h, ",")
	h = strings.TrimSpace(h)
	if h == "" || h == "Infinite" {
		return lockDefault, true
	}
	v, ok := strings.CutPrefix(h, "Second-")
	n, err := strconv.ParseUint(v, 10, 32)
	if !ok || err != nil {
		return 0, false
	}
	return lockTime(time.Duration(n) * time.Second), true
}
