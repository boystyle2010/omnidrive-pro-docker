package main

// The small files that keep the state (sessions, tokens, links, accounts). Two rules:
//   - a change is reported as done only when it is on the disk
//   - a damaged file is never taken for an empty one and written over: it is moved aside (and said so), and what it
//     allowed is closed until it is set up again

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// writeFileAtomic: temporary file, on the disk before it takes the place of the old one (else a power cut can leave an
// empty file under the real name), mode set before the rename.
func writeFileAtomic(name string, data []byte, mode os.FileMode) error {
	tmp := name + ".tmp"
	err := func() error {
		f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := f.Write(data); err != nil {
			return err
		}
		_ = f.Chmod(mode)
		if err := syncErr(f.Sync()); err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		return os.Rename(tmp, name)
	}()
	if err != nil {
		if st, serr := os.Lstat(tmp); serr == nil && st.Mode().IsRegular() {
			os.Remove(tmp)
		}
		return err
	}
	return syncDir(filepath.Dir(name))
}

// syncDir: the rename (or removal) itself is on the disk.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return syncErr(d.Sync())
}

// syncErr: some file systems (FUSE, network) have no fsync; that is not a failed write.
func syncErr(err error) error {
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOSYS) || errors.Is(err, syscall.ENOTSUP) {
		return nil
	}
	return err
}

// readState gives the content of a state file to parse. A missing file is not an error (parse is not called). A damaged
// one is moved aside: damaged, and the caller goes on with nothing. err: the file is there but cannot be read or moved
// (a disk error): nothing may be written over it.
func readState(name string, parse func([]byte) error) (damaged bool, err error) {
	b, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	perr := parse(b)
	if perr == nil {
		return false, nil
	}
	return true, setAside(name, perr)
}

func setAside(name string, why error) error {
	bad := name + ".damaged-" + time.Now().Format("20060102-150405")
	if err := os.Rename(name, bad); err != nil {
		log.Printf("state: %s is damaged (%v) and cannot be moved aside: %v", name, why, err)
		return fmt.Errorf("damaged file: %w", err)
	}
	log.Printf("state: %s is damaged (%v): kept as %s, starting without it", name, why, filepath.Base(bad))
	return nil
}

// readState + a line in the audit log, where an admin sees it.
func (a *apiServer) readState(name string, parse func([]byte) error) (bool, error) {
	damaged, err := readState(name, parse)
	if damaged {
		a.audit("system", "STATE_DAMAGED", filepath.Base(name), 500, "")
	}
	return damaged, err
}

var errShape = errors.New("unexpected content")

// diskErr: the reason of a failed read or write for the person, without paths of the server.
func diskErr(err error) string {
	var no syscall.Errno
	if errors.As(err, &no) {
		return no.Error()
	}
	return "disk error"
}

func notSaved(err error, then string) map[string]any {
	return map[string]any{"ok": false, "error": "This could not be saved on the server (" + diskErr(err) + "). " + then}
}

const (
	nothingChanged = "Nothing was changed. Check the disk, then try again."
)

// signedOutOnly: who ("The device is", "Every device is") was signed out, but only in memory.
func signedOutOnly(who string) string {
	return who + " signed out now, but that could be undone by a restart of OmniDrive. Check the disk: saving is tried again every minute."
}
