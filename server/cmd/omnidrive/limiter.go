package main

import (
	"sync"
	"time"
)

// limiter is nginx limit_req with nodelay: per client IP, <rate> requests a second plus a burst; requests over
// the burst are refused at once.
type limiter struct {
	rate  float64
	mu    sync.Mutex
	items map[string]*bucket
	last  time.Time
}

type bucket struct {
	excess float64
	at     time.Time
}

func newLimiter(rate float64) *limiter {
	return &limiter{rate: rate, items: map[string]*bucket{}, last: time.Now()}
}

func (l *limiter) allow(key string, burst int) bool {
	_, ok := l.reserve(key, burst, burst)
	return ok
}

// reserve is limit_req burst=<burst> delay=<delay>: up to <delay> extra requests pass at once, the next ones wait
// (returned duration) until the rate allows them, past <burst> they are refused.
func (l *limiter) reserve(key string, burst, delay int) (time.Duration, bool) {
	if l.rate <= 0 {
		return 0, true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.last) > time.Minute { // forget idle clients
		for k, b := range l.items {
			if now.Sub(b.at) > time.Minute {
				delete(l.items, k)
			}
		}
		l.last = now
	}
	b := l.items[key]
	if b == nil {
		l.items[key] = &bucket{at: now}
		return 0, true
	}
	ex := b.excess - l.rate*now.Sub(b.at).Seconds()
	if ex < 0 {
		ex = 0
	}
	if ex+1 > float64(burst) {
		return 0, false
	}
	b.excess, b.at = ex+1, now
	if over := ex + 1 - float64(delay); over > 0 {
		return time.Duration(over / l.rate * float64(time.Second)), true
	}
	return 0, true
}
