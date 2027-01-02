package main

// The small files that keep the state: a damaged one is never taken for an empty one and written over. It is moved aside
// (and said so), and what it allowed is closed until it is set up again.

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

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
	for i, base := 2, bad; lexists(bad); i++ { // never over an earlier copy
		bad = base + "-" + strconv.Itoa(i)
	}
	if err := os.Rename(name, bad); err != nil {
		log.Printf("state: %s is damaged (%v) and cannot be moved aside: %v", name, why, err)
		return fmt.Errorf("damaged file: %w", err)
	}
	log.Printf("state: %s is damaged (%v): kept as %s, starting without it", name, why, filepath.Base(bad))
	return nil
}

var errShape = errors.New("unexpected content")
