package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/net/webdav"
)

// propStore keeps WebDAV dead properties (PROPPATCH) per path, in one JSON file (/data/wpro/props.db). They follow
// their file on MOVE / rename and go away with it on DELETE. nginx dav-ext had no PROPPATCH at all: Finder, Windows
// and some sync apps set properties and give up (or keep retrying) when the server refuses.
type propStore struct {
	mu   sync.Mutex
	file string
	root string
	m    map[string]map[xml.Name]webdav.Property

	broken error // the file is there but cannot be read: it is not written over
}

type savedProp struct {
	Space    string `json:"ns"`
	Local    string `json:"name"`
	Lang     string `json:"lang,omitempty"`
	InnerXML string `json:"xml"`
}

const (
	maxPropBytes = 64 << 10  // one property value
	maxPathBytes = 256 << 10 // all properties of one file or folder
	maxPathProps = 200
)

var maxStoreBytes = 16 << 20 // everything: the store is kept in memory and written whole at every change

// propBytes: how much an answer to allprop has of these properties (and about what they take in the store).
func propBytes(path string, props map[xml.Name]webdav.Property) int {
	n := 0
	for k, p := range props {
		n += len(path) + escapedLen(k.Space) + 2*escapedLen(k.Local) + escapedLen(p.Lang) + len(p.InnerXML) + 32 // the tags
	}
	return n
}

// prune drops the properties of files removed some other way (SMB, SFTP, terminal...); called with mu held.
func (ps *propStore) prune() {
	for p := range ps.m {
		if _, err := os.Lstat(filepath.Join(ps.root, filepath.FromSlash(p))); os.IsNotExist(err) {
			delete(ps.m, p)
		}
	}
}

func (ps *propStore) total() int {
	n := 0
	for p, props := range ps.m {
		n += propBytes(p, props)
	}
	return n
}

func newPropStore(file, root string) *propStore {
	ps := &propStore{file: file, root: root, m: map[string]map[xml.Name]webdav.Property{}}
	if file == "" {
		return ps
	}
	var saved map[string][]savedProp
	damaged, err := readState(file, func(b []byte) error { return json.Unmarshal(b, &saved) })
	if err != nil {
		log.Printf("props: %v: no property can be changed until the next start", err)
		ps.broken = err
	}
	if damaged || err != nil {
		return ps
	}
	for p, list := range saved {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
			continue // file removed some other way (SMB, SFTP, terminal...)
		}
		props := map[xml.Name]webdav.Property{}
		for _, sp := range list {
			n := xml.Name{Space: sp.Space, Local: sp.Local}
			props[n] = webdav.Property{XMLName: n, Lang: sp.Lang, InnerXML: []byte(sp.InnerXML)}
		}
		ps.m[p] = props
	}
	return ps
}

// save writes the whole store (called with mu held): temporary file + rename, never half written.
// No fsync: Explorer sets properties for every file it uploads. A power cut can cost them, never an account or a right.
func (ps *propStore) save() error {
	if ps.file == "" {
		return nil
	}
	if ps.broken != nil {
		return ps.broken
	}
	out := make(map[string][]savedProp, len(ps.m))
	for p, props := range ps.m {
		for _, pr := range props {
			out[p] = append(out[p], savedProp{pr.XMLName.Space, pr.XMLName.Local, pr.Lang, string(pr.InnerXML)})
		}
	}
	data, _ := json.Marshal(out)
	tmp := ps.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		log.Printf("props: %v", err)
		return err
	}
	if err := os.Rename(tmp, ps.file); err != nil {
		log.Printf("props: %v", err)
		return err
	}
	return nil
}

func propKey(name string) string { return path.Clean("/" + name) }

func (ps *propStore) get(name string) map[xml.Name]webdav.Property {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	src := ps.m[propKey(name)]
	out := make(map[xml.Name]webdav.Property, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func (ps *propStore) patch(name string, patches []webdav.Proppatch) ([]webdav.Propstat, error) {
	key := propKey(name)
	ps.mu.Lock()
	defer ps.mu.Unlock()
	// all or nothing (RFC 4918 9.2): refuse the whole request if one value is too large
	for _, pp := range patches {
		for _, p := range pp.Props {
			if !pp.Remove && len(p.InnerXML) > maxPropBytes {
				return failAll(patches, http.StatusInsufficientStorage), nil
			}
		}
	}
	props := map[xml.Name]webdav.Property{} // a copy: the store changes only when the request is accepted
	for k, v := range ps.m[key] {
		props[k] = v
	}
	before, count := propBytes(key, props), len(props)
	st := webdav.Propstat{Status: http.StatusOK}
	for _, pp := range patches {
		for _, p := range pp.Props {
			if pp.Remove {
				delete(props, p.XMLName)
			} else {
				props[p.XMLName] = p
			}
			st.Props = append(st.Props, webdav.Property{XMLName: p.XMLName})
		}
	}
	// Removing always works. The number has its own check: removing one large property does not make room for 5000 small ones.
	if len(props) > count && len(props) > maxPathProps {
		return failAll(patches, http.StatusInsufficientStorage), nil
	}
	if after := propBytes(key, props); after > before {
		full := after > maxPathBytes
		if grow := after - before; !full && ps.total()+grow > maxStoreBytes {
			ps.prune()
			full = ps.total()+grow > maxStoreBytes
		}
		if full {
			return failAll(patches, http.StatusInsufficientStorage), nil
		}
	}
	old, had := ps.m[key]
	if len(props) == 0 {
		delete(ps.m, key)
	} else {
		ps.m[key] = props
	}
	if err := ps.save(); err != nil {
		delete(ps.m, key)
		if had {
			ps.m[key] = old
		}
		code := http.StatusInternalServerError
		if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
			code = http.StatusInsufficientStorage
		}
		return failAll(patches, code), nil
	}
	return []webdav.Propstat{st}, nil
}

func failAll(patches []webdav.Proppatch, code int) []webdav.Propstat {
	st := webdav.Propstat{Status: code}
	for _, pp := range patches {
		for _, p := range pp.Props {
			st.Props = append(st.Props, webdav.Property{XMLName: p.XMLName})
		}
	}
	return []webdav.Propstat{st}
}

// in: the properties kept for the folder dir and its entries, by path. Only to read: what is kept for a path is replaced
// whole, never changed.
func (ps *propStore) in(dir string) map[string]map[xml.Name]webdav.Property {
	pre := strings.TrimSuffix(dir, "/") + "/"
	out := map[string]map[xml.Name]webdav.Property{}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for k, v := range ps.m {
		if k == dir || strings.HasPrefix(k, pre) && strings.IndexByte(k[len(pre):], '/') < 0 {
			out[k] = v
		}
	}
	return out
}

func under(key, dir string) bool { return key == dir || dir == "/" || strings.HasPrefix(key, dir+"/") }

// moved: the properties of a file or folder (and everything inside) go with it.
func (ps *propStore) moved(oldName, newName string) {
	o, n := propKey(oldName), propKey(newName)
	ps.mu.Lock()
	defer ps.mu.Unlock()
	changed := false
	for k := range ps.m { // the destination was replaced: its old properties go
		if under(k, n) {
			delete(ps.m, k)
			changed = true
		}
	}
	moving := map[string]map[xml.Name]webdav.Property{}
	for k, v := range ps.m {
		if under(k, o) {
			moving[k] = v
		}
	}
	for k, v := range moving {
		delete(ps.m, k)
		ps.m[n+strings.TrimPrefix(k, o)] = v
		changed = true
	}
	if changed {
		_ = ps.save()
	}
}

// copied: the copy has the properties of its source (with a folder: of everything inside), as far as there is room.
func (ps *propStore) copied(oldName, newName string, shallow bool) {
	o, n := propKey(oldName), propKey(newName)
	ps.mu.Lock()
	defer ps.mu.Unlock()
	changed := false
	add := map[string]map[xml.Name]webdav.Property{}
	for k, v := range ps.m {
		if k == o || !shallow && under(k, o) {
			c := make(map[xml.Name]webdav.Property, len(v))
			for name, p := range v {
				c[name] = p
			}
			add[n+strings.TrimPrefix(k, o)] = c
		}
	}
	for k := range ps.m { // the destination was replaced
		if under(k, n) {
			delete(ps.m, k)
			changed = true
		}
	}
	left := maxStoreBytes - ps.total()
	for k, v := range add {
		if _, err := os.Lstat(filepath.Join(ps.root, filepath.FromSlash(k))); err != nil {
			continue // not copied (hidden)
		}
		if left -= propBytes(k, v); left < 0 {
			break
		}
		ps.m[k] = v
		changed = true
	}
	if changed {
		_ = ps.save()
	}
}

func (ps *propStore) removed(name string) {
	key := propKey(name)
	ps.mu.Lock()
	defer ps.mu.Unlock()
	changed := false
	for k := range ps.m {
		if under(k, key) {
			delete(ps.m, k)
			changed = true
		}
	}
	if changed {
		_ = ps.save()
	}
}
