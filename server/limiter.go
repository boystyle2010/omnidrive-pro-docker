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
	if l.rate <= 0 {
		return true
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
		return true
	}
	ex := b.excess - l.rate*now.Sub(b.at).Seconds()
	if ex < 0 {
		ex = 0
	}
	if ex+1 > float64(burst) {
		return false
	}
	b.excess, b.at = ex+1, now
	return true
}
