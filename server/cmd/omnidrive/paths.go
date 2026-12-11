package main

import (
	"os"
	"path/filepath"
	"strings"
)

// inShare: a path may not leave its share through a symbolic link (like the API's verify_user_path). Shares are links
// at the root (entrypoint.sh step 2), so the real path of what is asked for, or of its closest existing parent for
// something new, must lie inside the real path of its share. The root and the share entries themselves are allowed.
func (s *server) inShare(full string) bool {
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
	topReal, err := filepath.EvalSymlinks(top)
	if err != nil {
		return os.IsNotExist(err) // no such share: nothing below it exists either (the request fails later)
	}
	cur, tail := full, ""
	for {
		real, err := filepath.EvalSymlinks(cur)
		if err == nil {
			if tail != "" {
				real = filepath.Join(real, tail)
			}
			return real == topReal || strings.HasPrefix(real, topReal+string(filepath.Separator))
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
