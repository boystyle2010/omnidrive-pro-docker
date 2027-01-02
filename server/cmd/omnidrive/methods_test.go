package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Which method may do what: the answer of the sign-in check for every kind of share and user.
func TestMethodRights(t *testing.T) {
	a := limitsAPI(t)
	a.c.LockRoot = true
	base := filepath.Dir(a.c.Root)
	shares := ""
	for _, n := range []string{"rw", "ro", "private"} {
		d := filepath.Join(base, "sh", n)
		put(t, d, "a.txt=1")
		os.Symlink(d, filepath.Join(a.c.Root, n))
		shares += fmt.Sprintf(`,{"name":%q,"path":%q,"read_only":%v,"admin_only":%v}`, n, d, n == "ro", n == "private")
	}
	os.WriteFile(a.c.ConfigPath, []byte(`{"users":[{"username":"bob","role":"admin","password":"first-pw"},{"username":"kid","role":"user","password":"first-pw"}],"shares":[`+shares[1:]+`]}`), 0o600)
	ask := func(user, method, p, dest string) int {
		r := httptest.NewRequest("GET", "/__wpro_api/auth_check", nil)
		r.SetBasicAuth(user, "first-pw")
		r.Header.Set("X-Original-Method", method)
		r.Header.Set("X-Original-URI", p)
		if dest != "" {
			r.Header.Set("X-Original-Destination", dest)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w.Code
	}
	reads := []string{"GET", "HEAD", "OPTIONS", "PROPFIND"}
	writes := []string{"PUT", "DELETE", "MKCOL", "LOCK", "UNLOCK", "PATCH", "PROPPATCH", "proppatch", "ACL", "POST"}
	// user, path: may read, may write
	for _, c := range []struct {
		user, p     string
		read, write bool
	}{
		{"bob", "/rw/a.txt", true, true}, {"kid", "/rw/a.txt", true, true}, {"kid", "/rw/", true, true}, {"kid", "/rw", true, true},
		{"bob", "/ro/a.txt", true, false}, {"kid", "/ro/a.txt", true, false}, {"bob", "/ro/", true, false}, {"kid", "/ro", true, false},
		{"bob", "/private/a.txt", true, true}, {"kid", "/private/a.txt", false, false},
		{"bob", "/", true, false}, {"kid", "/", true, false}, {"bob", "/none/x", false, false},
	} {
		for _, set := range []struct {
			m  []string
			ok bool
		}{{reads, c.read}, {writes, c.write}} {
			for _, m := range set.m {
				if got := ask(c.user, m, c.p, ""); (got == 200) != set.ok || (got != 200 && got != 403) {
					t.Errorf("%s %s %s: %d, allowed should be %v", c.user, m, c.p, got, set.ok)
				}
			}
		}
	}
	for _, c := range []struct {
		user, src, dst string
		copy, move     bool
	}{
		{"kid", "/rw/a.txt", "/rw/b.txt", true, true},
		{"kid", "/ro/a.txt", "/rw/b.txt", true, false}, {"bob", "/ro/a.txt", "/rw/b.txt", true, false}, {"kid", "/ro/", "/rw/ro/", true, false},
		{"kid", "/rw/a.txt", "/ro/b.txt", false, false}, {"kid", "/ro/a.txt", "/ro/b.txt", false, false},
		{"kid", "/private/a.txt", "/rw/b.txt", false, false}, {"bob", "/private/a.txt", "/rw/b.txt", true, true},
		{"kid", "/rw/a.txt", "/private/b.txt", false, false}, {"kid", "/ro/a.txt", "/private/b.txt", false, false},
		// the root holds every share: not a source
		{"kid", "/", "/rw/all/", false, false}, {"bob", "/", "/rw/all/", false, false}, {"kid", "/ro/a.txt", "/", false, false},
	} {
		for m, want := range map[string]bool{"COPY": c.copy, "MOVE": c.move} {
			if got := ask(c.user, m, c.src, "http://h"+c.dst); (got == 200) != want {
				t.Errorf("%s %s %s -> %s: %d, allowed should be %v", c.user, m, c.src, c.dst, got, want)
			}
		}
	}
	// without the root lock an admin may change the root, nobody else
	a.c.LockRoot = false
	for user, want := range map[string]int{"bob": 200, "kid": 403} {
		if got := ask(user, "PROPPATCH", "/", ""); got != want {
			t.Errorf("no root lock, %s PROPPATCH /: %d, want %d", user, got, want)
		}
	}
}
