package main

import (
	"os"
	"path/filepath"
	"strings"
)

// inShare: a path may not leave its share through a symbolic link (like the API's verify_user_path). Shares are links
// at the root (entrypoint.sh step 2), so the real path of what is asked for, or of its closest existing parent for
// something new, must lie inside the real path of its share. The root and the share entries themselves are allowed.
func (s *server) inShare(full string) bool { return s.inShareCached(full, nil) }

// realCache: real paths of folders (and "\x00"+path: entries known not to be links) looked up during ONE request (a PROPFIND of a folder asks about every
// entry in it, often twice; looking up the whole path again each time cost ~56 stat calls an entry). Never kept
// between requests, so a link changed on disk is seen by the next request.
type realCache map[string]string

func (rc realCache) eval(p string) (string, error) {
	if rc != nil {
		if v, ok := rc[p]; ok {
			return v, nil
		}
	}
	v, err := filepath.EvalSymlinks(p)
	if err == nil && rc != nil {
		rc[p] = v
	}
	return v, err
}

func (s *server) inShareCached(full string, rc realCache) bool {
	root := filepath.Clean(s.c.Root)
	full = filepath.Clean(full)
	if full == root {
		return true
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}
	top := filepath.Join(root, strings.SplitN(rel, string(filepath.Separator), 2)[0])
	if full == top {
		return true
	}
	topReal, err := rc.eval(top)
	if err != nil {
		return os.IsNotExist(err) // no such share: nothing below it exists either (the request fails later)
	}
	inside := func(real string) bool {
		return real == topReal || strings.HasPrefix(real, topReal+string(filepath.Separator))
	}
	// Quick way: real path of the folder (cached) + the last name, when that name is not a link itself
	if rd, err := rc.eval(filepath.Dir(full)); err == nil {
		if rc != nil && rc["\x00"+full] != "" { // seen in this request: exists, not a link
			return inside(filepath.Join(rd, filepath.Base(full)))
		}
		fi, lerr := os.Lstat(full)
		if lerr == nil && fi.Mode()&os.ModeSymlink == 0 {
			if rc != nil {
				rc["\x00"+full] = "plain"
			}
			return inside(filepath.Join(rd, filepath.Base(full)))
		}
		if os.IsNotExist(lerr) {
			return inside(filepath.Join(rd, filepath.Base(full)))
		}
	}
	cur, tail := full, ""
	for {
		real, err := filepath.EvalSymlinks(cur)
		if err == nil {
			if tail != "" {
				real = filepath.Join(real, tail)
			}
			return inside(real)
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
