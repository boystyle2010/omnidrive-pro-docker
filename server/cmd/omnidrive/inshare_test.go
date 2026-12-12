package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inShareSlow is the plain check (no cache, no quick path) that inShareCached must agree with.
func inShareSlow(root, full string) bool {
	root, full = filepath.Clean(root), filepath.Clean(full)
	if full == root {
		return true
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	top := filepath.Join(root, strings.SplitN(rel, "/", 2)[0])
	if full == top {
		return true
	}
	topReal, err := filepath.EvalSymlinks(top)
	if err != nil {
		return os.IsNotExist(err)
	}
	cur, tail := full, ""
	for {
		real, err := filepath.EvalSymlinks(cur)
		if err == nil {
			real = filepath.Join(real, tail)
			return real == topReal || strings.HasPrefix(real, topReal+"/")
		}
		if !os.IsNotExist(err) {
			return false
		}
		tail = filepath.Join(filepath.Base(cur), tail)
		cur = filepath.Dir(cur)
		if cur == top || cur == root {
			return true
		}
	}
}

func TestInShareCachedMatchesSlow(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{"root/a/sub/deep", "root/b/x", "root/ab/y", "outside/o"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(root, "a/f.txt"), nil, 0o644)
	os.WriteFile(filepath.Join(outside, "secret"), nil, 0o644)
	links := map[string]string{
		"root/a/out":      outside,                      // escapes the root
		"root/a/tob":      filepath.Join(root, "b"),     // other share
		"root/a/insub":    filepath.Join(root, "a/sub"), // same share
		"root/a/rel":      "sub/deep",                   // relative, same share
		"root/a/up":       "../b/x",                     // relative, other share
		"root/a/dangling": filepath.Join(base, "none"),  // target missing
		"root/a/sub/f2":   outside + "/secret",          // file link out
		"root/c":          outside,                      // share that is a link
		"root/a/toab":     filepath.Join(root, "ab"),    // share whose name starts like this one ("ab" is not inside "a")
		"root/a/toaby":    filepath.Join(root, "ab/y"),  // the same, one level down
		"root/loop":       filepath.Join(root, "loop"),  // a share that is a link to itself
		"root/a/loopy":    "loopy",                      // the same inside a share
	}
	for l, to := range links {
		if err := os.Symlink(to, filepath.Join(base, l)); err != nil {
			t.Fatal(err)
		}
	}
	s := &server{c: config{Root: root}}
	paths := []string{"", "a", "a/f.txt", "a/sub", "a/sub/deep", "a/sub/f2", "a/out", "a/out/o", "a/out/secret",
		"a/tob", "a/tob/x", "a/insub", "a/insub/deep", "a/rel", "a/up", "a/dangling", "a/dangling/x",
		"a/missing", "a/missing/more/x", "a/sub/missing", "b/x", "c", "c/o", "c/secret", "nosuch/x", "../outside",
		"a/toab", "a/toab/y", "a/toaby", "a/toaby/z", "ab/y", "loop", "loop/x", "a/loopy", "a/loopy/x",
		"a/f.txt/x", "a/f.txt/x/y", "a/sub/deep/missing/x"}
	rc := realCache{}
	for round := 0; round < 2; round++ { // second round: answers come from the cache
		for _, p := range paths {
			full := filepath.Join(root, p)
			want := inShareSlow(root, full)
			if got := s.inShareCached(full, rc); got != want {
				t.Errorf("round %d %q: cached %v, want %v", round, p, got, want)
			}
			if got := s.inShare(full); got != want {
				t.Errorf("%q: inShare %v, want %v", p, got, want)
			}
		}
	}
	for _, p := range []string{"a/out/secret", "a/tob/x", "a/up", "a/sub/f2", "a/toab/y", "a/toaby", "loop/x", "a/f.txt/x"} {
		if s.inShare(filepath.Join(root, p)) {
			t.Errorf("%q must be outside its share", p)
		}
	}
}
