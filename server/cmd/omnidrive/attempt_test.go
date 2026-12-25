package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A burst of wrong guesses for one key: exactly maxLoginFails are tried, the rest are refused; other keys do not wait.
func TestAttemptBurst(t *testing.T) {
	l := &lockout{fails: map[string][]time.Time{}}
	var tried, refused atomic.Int32
	var wg sync.WaitGroup
	for range 60 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, locked := l.attempt("ip|a", func() (bool, bool) {
				tried.Add(1)
				time.Sleep(2 * time.Millisecond)
				return false, true
			})
			if locked {
				refused.Add(1)
			}
		}()
	}
	wg.Wait()
	if tried.Load() != maxLoginFails || refused.Load() != 60-maxLoginFails {
		t.Fatalf("tried %d, refused %d", tried.Load(), refused.Load())
	}
	if len(l.held) != 0 {
		t.Fatalf("%d keys left in held", len(l.held))
	}
	inside, done := make(chan bool), make(chan bool)
	go l.attempt("ip|b", func() (bool, bool) { inside <- true; <-done; return true, true })
	<-inside
	if ok, locked := l.attempt("ip|c", func() (bool, bool) { return true, true }); !ok || locked {
		t.Fatal("another key was refused")
	}
	close(done)
}

// A failure that is not a wrong guess (expired Home OS ticket) does not count; a good try clears the count; a panic
// in verify lets the key go.
func TestAttemptCounting(t *testing.T) {
	l := &lockout{fails: map[string][]time.Time{}}
	try := func(ok, wrong bool) bool {
		_, locked := l.attempt("k", func() (bool, bool) { return ok, wrong })
		return locked
	}
	for range 3 * maxLoginFails {
		if try(false, false) {
			t.Fatal("locked by failures that do not count")
		}
	}
	for range maxLoginFails - 1 {
		try(false, true)
	}
	try(true, true)
	for i := range maxLoginFails {
		if try(false, true) {
			t.Fatalf("locked after %d (count not cleared by the good try)", i)
		}
	}
	if !try(true, true) {
		t.Fatal("not locked")
	}
	func() {
		defer func() { _ = recover() }()
		l.attempt("p", func() (bool, bool) { panic("x") })
	}()
	if ok, _ := l.attempt("p", func() (bool, bool) { return true, true }); !ok {
		t.Fatal("key kept after a panic")
	}
}
