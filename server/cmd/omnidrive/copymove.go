package main

// COPY and MOVE. x/net/webdav deletes the destination first and then copies / renames: a destination that is, holds or
// aliases the source took the source with it, and a failure after the delete (another filesystem, disk full) lost what
// was there. Its handler still does the headers, the locks and Overwrite; copyMoveFS turns the calls it makes on the
// file system into one placeTree at the end: the new content is complete, next to the destination, before anything
// that exists is touched.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"syscall"

	"golang.org/x/net/webdav"
	"golang.org/x/sys/unix"
)

var errOverlap = errors.New("source and destination are, contain or alias each other")

// copyMoveFS is the file system of one COPY / MOVE request.
type copyMoveFS struct {
	*davFS
	src, dst string
	shallow  bool // COPY with Depth 0: the folder without what is in it
}

// RemoveAll: x/net wants the destination gone. placeTree replaces it once the new content is there.
func (c *copyMoveFS) RemoveAll(context.Context, string) error { return nil }

func (c *copyMoveFS) Rename(context.Context, string, string) error {
	return c.placeTree(c.src, c.dst, true)
}

// OpenFile: for x/net every COPY is the copy of one empty file (never a folder to walk), done when it closes the
// destination. What cannot work is refused when it opens it (403, 409 for a missing parent folder).
func (c *copyMoveFS) OpenFile(_ context.Context, name string, flag int, _ os.FileMode) (webdav.File, error) {
	if flag&os.O_CREATE == 0 {
		p, err := c.resolve(name)
		if err != nil {
			return nil, err
		}
		fi, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		return &copyEnd{info: copySource{fi}}, nil
	}
	n, err := c.resolve(c.dst)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Dir(n)); err != nil {
		return nil, err
	}
	if err := c.overlap(c.src, c.dst, false, c.shallow); err != nil {
		return nil, err
	}
	return &copyEnd{fs: c}, nil
}

type copySource struct{ os.FileInfo }

func (copySource) IsDir() bool { return false }

// copyEnd: the source (info) or the destination (fs) of a COPY as x/net sees them.
type copyEnd struct {
	info os.FileInfo
	fs   *copyMoveFS
}

func (e *copyEnd) Read([]byte) (int, error)           { return 0, io.EOF }
func (e *copyEnd) Write(p []byte) (int, error)        { return len(p), nil }
func (e *copyEnd) Seek(int64, int) (int64, error)     { return 0, nil }
func (e *copyEnd) Readdir(int) ([]os.FileInfo, error) { return nil, os.ErrInvalid }
func (e *copyEnd) Stat() (os.FileInfo, error)         { return e.info, nil }
func (e *copyEnd) Close() error {
	if e.fs == nil {
		return nil
	}
	return e.fs.placeTree(e.fs.src, e.fs.dst, false)
}

// ---------------------------------------------------------------------------------------------------------

// holds: folder fi is path p (a real path) or above it. By inode: links, bind mounts and names that differ only in
// case on a case-insensitive disk are the same folder.
func holds(fi os.FileInfo, p string) bool {
	for {
		if q, err := os.Lstat(p); err == nil && os.SameFile(q, fi) {
			return true
		}
		up := filepath.Dir(p)
		if up == p {
			return false
		}
		p = up
	}
}

// entry: the real path of the name itself (its folder's links followed, a link with that name not).
func entry(p string) (string, error) {
	dir, err := filepath.EvalSymlinks(filepath.Dir(p))
	return filepath.Join(dir, filepath.Base(p)), err
}

// overlap refuses (errOverlap) a COPY / MOVE whose destination is the source, holds it, or is inside it.
func (d *davFS) overlap(src, dst string, move, shallow bool) error {
	o, err := d.resolve(src)
	if err != nil {
		return err
	}
	n, err := d.resolve(dst)
	if err != nil {
		return err
	}
	oe, err := entry(o)
	if err != nil {
		return err
	}
	ne, err := entry(n)
	if err != nil {
		return err
	}
	ofi, err := os.Lstat(oe)
	if err != nil {
		return err
	}
	target, err := filepath.EvalSymlinks(o)
	if err != nil && (!move || !os.IsNotExist(err)) { // a broken link can still be moved
		return err
	}
	if err == nil && !move {
		if ofi, err = os.Stat(o); err != nil {
			return err
		}
	}
	if ne == oe || ne == target {
		return errOverlap
	}
	// replacing the destination must not take the source with it
	if real, err := filepath.EvalSymlinks(n); err == nil {
		if real == oe || real == target {
			return errOverlap
		}
		if nfi, err := os.Stat(real); err == nil && nfi.IsDir() {
			caseOnly := move && filepath.Dir(ne) == filepath.Dir(oe) && os.SameFile(nfi, ofi) // "Photos" -> "photos"
			if !caseOnly && (holds(nfi, oe) || target != "" && holds(nfi, target)) {
				return errOverlap
			}
		}
	}
	// a folder cannot go into itself (its bare copy can)
	if ofi.IsDir() && !shallow && holds(ofi, filepath.Dir(ne)) {
		return errOverlap
	}
	return nil
}

// refuse: the status of a request that cannot work whatever the locks say (0: go on). The locks x/net takes on the two
// paths collide when one is inside the other, which would be a misleading 423.
func (c *copyMoveFS) refuse(move bool) int {
	o, err := c.resolve(c.src)
	if err != nil {
		return http.StatusForbidden
	}
	if _, err := os.Lstat(o); os.IsNotExist(err) {
		return http.StatusNotFound
	}
	n, err := c.resolve(c.dst)
	if err != nil {
		return http.StatusForbidden
	}
	if _, err := os.Stat(filepath.Dir(n)); os.IsNotExist(err) {
		return http.StatusConflict
	}
	if err := c.overlap(c.src, c.dst, move, c.shallow); errors.Is(err, errOverlap) {
		return http.StatusForbidden
	}
	return 0
}

// tempName: a free hidden name next to p, for what is on its way in or out. Never listed (uploadTemp).
func tempName(p string) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(p), uploadTemp+"*")
	if err != nil {
		return "", err
	}
	f.Close()
	return f.Name(), os.Remove(f.Name())
}

// placeTree puts a copy of src (or src itself) at dst, replacing what is there only once the new content is complete.
func (c *copyMoveFS) placeTree(src, dst string, move bool) error {
	clear(c.real)
	defer clear(c.real)
	if err := c.overlap(src, dst, move, c.shallow); err != nil {
		return err
	}
	o, err := c.resolve(src)
	if err != nil {
		return err
	}
	n, err := c.resolve(dst)
	if err != nil {
		return err
	}
	_, nerr := os.Lstat(n)
	if nerr != nil && !os.IsNotExist(nerr) {
		return nerr
	}
	props := func() { // and the locks: see drop
		c.s.locks.drop(dst, false)
		if move {
			c.s.locks.drop(src, true)
			c.s.props.moved(src, dst)
		} else {
			c.s.props.copied(src, dst, c.shallow)
		}
	}
	if !move {
		stage, err := tempName(n)
		if err != nil {
			return err
		}
		if err = c.copyTree(src, stage, c.shallow, nil); err == nil {
			err = swapIn(stage, n)
		}
		if err != nil {
			discard(stage)
			return err
		}
		props()
		if nerr == nil {
			dropDouble(n)
		}
		return nil
	}
	if err := movePath(o, n); err != nil {
		return err
	}
	props()
	od, ob := filepath.Split(o)
	nd, nb := filepath.Split(n)
	if !macFile(ob) && !macFile(nb) { // Finder's AppleDouble file follows its file (web UI renames)
		if _, err := os.Lstat(filepath.Join(od, "._"+ob)); err == nil {
			if err := movePath(filepath.Join(od, "._"+ob), filepath.Join(nd, "._"+nb)); err != nil {
				log.Printf("move: ._%s: %v", ob, err)
			}
		} else if nerr == nil {
			dropDouble(n)
		}
	}
	return nil
}

// dropDouble removes the AppleDouble file of a file that was replaced.
func dropDouble(p string) {
	if dir, base := filepath.Split(p); !macFile(base) {
		os.Remove(filepath.Join(dir, "._"+base))
	}
}

func discard(p string) {
	if err := os.RemoveAll(p); err != nil {
		log.Printf("cannot delete the temporary %s: %v", p, err)
	}
}

// swapIn renames x (same folder or same filesystem as n) to n. What is at n goes away only after that.
func swapIn(x, n string) error {
	err := unix.Renameat2(unix.AT_FDCWD, x, unix.AT_FDCWD, n, unix.RENAME_NOREPLACE)
	unsupported := errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.ENOTSUP)
	if err == nil {
		return nil
	}
	if unsupported { // some network / FUSE disks
		if _, lerr := os.Lstat(n); os.IsNotExist(lerr) {
			return os.Rename(x, n)
		}
	} else if !errors.Is(err, unix.EEXIST) {
		return &os.LinkError{Op: "rename", Old: x, New: n, Err: err}
	}
	xfi, err := os.Lstat(x)
	if err != nil {
		return err
	}
	nfi, err := os.Lstat(n)
	if err != nil {
		return err
	}
	if !xfi.IsDir() && !nfi.IsDir() && !os.SameFile(xfi, nfi) {
		return os.Rename(x, n) // atomic
	}
	old, err := tempName(n)
	if err != nil {
		return err
	}
	// Both change places in one step: at no moment is n missing, not even when the power goes. Never for one entry
	// with two names: what is then deleted would be the content itself.
	if !os.SameFile(xfi, nfi) {
		err := unix.Renameat2(unix.AT_FDCWD, x, unix.AT_FDCWD, n, unix.RENAME_EXCHANGE)
		if err == nil {
			if os.Rename(x, old) != nil {
				old = x
			}
			discard(old)
			return nil
		}
		if !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOSYS) && !errors.Is(err, unix.ENOTSUP) {
			return &os.LinkError{Op: "rename", Old: x, New: n, Err: err}
		}
	}
	return swapAside(x, n, old)
}

// swapAside is swapIn for disks that cannot exchange two names: n waits under the name old until x is in place.
func swapAside(x, n, old string) error {
	if err := os.Rename(n, old); err != nil {
		return err
	}
	if _, err := os.Lstat(x); os.IsNotExist(err) { // x and n are one entry (a new spelling on a case-insensitive disk)
		x, old = old, ""
	}
	if err := os.Rename(x, n); err != nil {
		back := old
		if back == "" {
			back = x
		}
		if berr := os.Rename(back, n); berr != nil {
			return fmt.Errorf("%w; the old content is in %s (%v)", err, back, berr)
		}
		return err
	}
	if old != "" {
		discard(old)
	}
	return nil
}

// movePath moves an entry as it is (links stay links). To another filesystem: copied, put in place, then removed.
func movePath(o, n string) error {
	err := swapIn(o, n)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	stage, err := tempName(n)
	if err != nil {
		return err
	}
	var done []copied
	if err = cloneTree(o, stage, &done); err == nil {
		err = swapIn(stage, n)
	}
	if err != nil {
		discard(stage)
		return err
	}
	if err := syncDisk(filepath.Dir(n)); err != nil { // the only copy is about to be this one
		return err
	}
	return removeCopied(done)
}

// syncDisk writes what the filesystem of dir still has in memory to the disk.
func syncDisk(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return unix.Syncfs(int(f.Fd()))
}

// copied: an entry that cloneTree has copied, as it was then.
type copied struct {
	path string
	fi   os.FileInfo
}

// removeCopied deletes the source of a move, inside first: only what was copied and has not changed since.
func removeCopied(done []copied) error {
	for i := len(done) - 1; i >= 0; i-- {
		c := done[i]
		if fi, err := os.Lstat(c.path); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		} else if !c.fi.IsDir() && (!os.SameFile(fi, c.fi) || fi.Size() != c.fi.Size() || !fi.ModTime().Equal(c.fi.ModTime())) {
			return fmt.Errorf("%s changed while it was moved: copied, but not removed", c.path)
		}
		if err := os.Remove(c.path); err != nil {
			return err
		}
	}
	return nil
}

var errSpecial = errors.New("not a file, folder or link: cannot be copied")

// cloneTree copies an entry with everything in it, hidden files too, as it is: links, modes, times, owners (if allowed).
func cloneTree(src, dst string, done *[]copied) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	*done = append(*done, copied{src, fi})
	st, _ := fi.Sys().(*syscall.Stat_t)
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		to, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(to, dst); err != nil {
			return err
		}
		if st != nil {
			os.Lchown(dst, int(st.Uid), int(st.Gid))
		}
		return nil
	case fi.IsDir():
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		ents, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if err := cloneTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()), done); err != nil {
				return err
			}
		}
	case fi.Mode().IsRegular():
		if err := copyFile(src, dst, 0o600); err != nil {
			return err
		}
	default:
		return &os.PathError{Op: "copy", Path: src, Err: errSpecial}
	}
	if st != nil {
		os.Lchown(dst, int(st.Uid), int(st.Gid)) // before the mode: it clears setuid / setgid
	}
	if err := os.Chmod(dst, fi.Mode()&(fs.ModePerm|fs.ModeSetgid|fs.ModeSticky)); err != nil && !errors.Is(err, fs.ErrPermission) {
		return err // (FAT and some shares refuse modes)
	}
	os.Chtimes(dst, fi.ModTime(), fi.ModTime())
	return nil
}

// copyFile copies the content of a regular file to a new one. O_NONBLOCK: opening a FIFO that took its place must not
// wait for a writer.
func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.OpenFile(src, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer in.Close()
	if fi, err := in.Stat(); err != nil {
		return err
	} else if !fi.Mode().IsRegular() {
		return &os.PathError{Op: "copy", Path: src, Err: errSpecial}
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if err = os.Chmod(dst, mode); errors.Is(err, fs.ErrPermission) {
			err = nil
		}
	}
	return err
}

// copyTree copies what WebDAV shows of a file or folder: links followed (inside their share only), hidden names left out,
// modes as for an upload. above: the folders it is in, so a link back up is an error and not an endless copy.
func (d *davFS) copyTree(name, dst string, shallow bool, above []os.FileInfo) error {
	p, err := d.resolve(name)
	if err != nil {
		return err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	if fi.Mode().IsRegular() {
		return copyFile(p, dst, 0o664)
	}
	if !fi.IsDir() {
		return &os.PathError{Op: "copy", Path: p, Err: errSpecial}
	}
	for _, a := range above {
		if os.SameFile(a, fi) {
			return &os.PathError{Op: "copy", Path: p, Err: syscall.ELOOP}
		}
	}
	if err := os.Mkdir(dst, 0o775); err != nil {
		return err
	}
	if shallow {
		return nil
	}
	dir := &davFile{fs: d, dir: p, name: name, flag: os.O_RDONLY}
	children, err := dir.Readdir(-1)
	dir.Close()
	if err != nil && err != io.EOF {
		return err
	}
	above = append(above[:len(above):len(above)], fi)
	for _, c := range children {
		if err := d.copyTree(path.Join(name, c.Name()), filepath.Join(dst, c.Name()), false, above); err != nil {
			return err
		}
	}
	return nil
}
