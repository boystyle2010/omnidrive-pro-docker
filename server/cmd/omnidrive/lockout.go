package main

import (
	"container/list"
	"crypto/rand"
	"crypto/sha256"
	"log"
	"sync"
	"time"
)

// Wrong password lockout: 10 failures in 300 s per key. Every secret somebody can guess goes through attempt: Basic
// auth, web sign-in, API token, Home OS ticket (sign-in and backup), change password, share link password.
//
// Whoever is not signed in chooses part of the key (the user name), so the memory used is bounded here: a key is kept
// as a hash (fixed size; no user name or share link in memory), its failures are forgotten when they are too old, and
// at most maxLockKeys keys are kept. When that many are known, the ones with the fewest failures make room, never a
// locked one: else a flood of made-up names would unlock the account being guessed.

type lockout struct {
	mu    sync.Mutex
	salt  []byte
	fails map[lockKey]*list.Element    // of *lockEntry, in byN[len(times)]
	byN   [maxLoginFails + 1]list.List // by number of failures, oldest last failure first
	held  map[lockKey]*heldKey         // keys being checked right now
	now   func() time.Time             // tests; nil = time.Now
	max   int                          // tests; 0 = maxLockKeys
	full  time.Time                    // last "full" line in the log
}

type lockKey [sha256.Size]byte

type lockEntry struct {
	key   lockKey
	times []time.Time // the last failures, maxLoginFails at most
}

type heldKey struct {
	mu    sync.Mutex
	users int // holding or waiting; 0 = dropped from the map
}

const (
	maxLoginFails = 10
	loginWindow   = 300 * time.Second
	maxLockKeys   = 20000 // about 10 MB
)

// attempt is one try at a secret. The key is held from the lockout check until the result is counted, so tries sent at
// the same time go one after the other: without that every request of a burst passes the check before the first
// failure is counted, and all of them are tried. verify says whether the secret is right, and when it is not, whether
// that counts as a wrong guess. verify must not start another attempt.
func (l *lockout) attempt(name string, verify func() (ok, wrong bool)) (ok, locked bool) {
	key := l.hash(name)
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

func (l *lockout) hash(name string) lockKey {
	l.mu.Lock()
	if l.salt == nil {
		l.salt = make([]byte, 32)
		_, _ = rand.Read(l.salt)
	}
	salt := l.salt
	l.mu.Unlock()
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(name))
	return lockKey(h.Sum(nil))
}

// hold waits until nobody else holds key; the returned function lets it go.
func (l *lockout) hold(key lockKey) func() {
	l.mu.Lock()
	if l.held == nil {
		l.held = map[lockKey]*heldKey{}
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

func (l *lockout) time() time.Time {
	if l.now != nil {
		return l.now()
	}
	return time.Now()
}

func (l *lockout) limit() int {
	if l.max > 0 {
		return l.max
	}
	return maxLockKeys
}

// recent: the failures of key that still count.
func recent(e *list.Element, now time.Time) []time.Time {
	if e == nil {
		return nil
	}
	t := e.Value.(*lockEntry).times
	for len(t) > 0 && now.Sub(t[0]) >= loginWindow {
		t = t[1:]
	}
	return t
}

func (l *lockout) locked(key lockKey) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.time()
	l.sweep(now)
	e := l.fails[key]
	if e == nil && len(l.fails) >= l.limit() && l.weakest() == nil {
		// Nothing but locked keys: a guess could not be counted, so it is not tried. 10 failures for each of 20000
		// keys within 300 s get here only from a great many addresses at once.
		if now.Sub(l.full) > time.Minute {
			l.full = now
			log.Printf("lockout: %d locked keys, new sign-ins are refused until some expire", len(l.fails))
		}
		return true
	}
	return len(recent(e, now)) >= maxLoginFails
}

func (l *lockout) failed(key lockKey) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.time()
	l.sweep(now)
	e := l.fails[key]
	times := append(append(make([]time.Time, 0, len(recent(e, now))+1), recent(e, now)...), now)
	if e != nil {
		l.drop(e)
	} else if len(l.fails) >= l.limit() {
		if w := l.weakest(); w != nil {
			l.drop(w)
		}
	}
	if len(times) > maxLoginFails {
		times = times[1:]
	}
	if l.fails == nil {
		l.fails = map[lockKey]*list.Element{}
	}
	l.fails[key] = l.byN[len(times)].PushBack(&lockEntry{key: key, times: times})
}

func (l *lockout) ok(key lockKey) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := l.fails[key]; e != nil {
		l.drop(e)
	}
}

// The rest is called with mu held.

func (l *lockout) drop(e *list.Element) {
	x := e.Value.(*lockEntry)
	l.byN[len(x.times)].Remove(e)
	delete(l.fails, x.key)
}

// weakest: the key to give up when there are too many: fewest failures, then oldest. nil when all are locked.
func (l *lockout) weakest() *list.Element {
	for i := range maxLoginFails {
		if e := l.byN[i].Front(); e != nil {
			return e
		}
	}
	return nil
}

// sweep forgets every key whose last failure is too old, whoever it belongs to.
func (l *lockout) sweep(now time.Time) {
	for i := range l.byN {
		for e := l.byN[i].Front(); e != nil && len(recent(e, now)) == 0; e = l.byN[i].Front() {
			l.drop(e)
		}
	}
}

// sweepLoop: also when nobody tries to sign in any more.
func (l *lockout) sweepLoop() {
	for range time.Tick(time.Minute) {
		l.mu.Lock()
		l.sweep(l.time())
		l.mu.Unlock()
	}
}
