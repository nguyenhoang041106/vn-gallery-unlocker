package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Place is somewhere a game keeps saves: a whole folder, or with Match only
// the files right in that folder whose names fit one of the patterns.
type Place struct {
	Path  string
	Match []string `json:",omitempty"`
}

func (p Place) fits(name string) bool { return len(p.Match) == 0 || Fits(p.Match, name) }

// Fits reports whether a file name fits a pattern, in large or small letters.
func Fits(match []string, name string) bool {
	for _, m := range match {
		if ok, _ := path.Match(strings.ToLower(m), strings.ToLower(name)); ok {
			return true
		}
	}
	return false
}

// name gives a file's name inside the place, and whether it belongs to it.
func (p Place) name(file string) (string, bool) {
	rel, err := filepath.Rel(p.Path, file)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", false
	}
	rel = filepath.ToSlash(rel)
	if len(p.Match) > 0 && (strings.Contains(rel, "/") || !p.fits(rel)) {
		return "", false
	}
	return rel, true
}

// Entry is one file or folder in a place.
type Entry struct {
	Name string // with / between folders
	Dir  bool   `json:",omitempty"`
	Hash string `json:",omitempty"`
	Size int64  `json:",omitempty"`
	Time time.Time
	Copy string `json:",omitempty"` // the file in the backup
}

// Root is a place as it was at one moment.
type Root struct {
	Place
	Missing bool `json:",omitempty"`
	Entries []Entry
}

func (r *Root) find(name string) *Entry {
	for i := range r.Entries {
		if key(r.Entries[i].Name) == key(name) {
			return &r.Entries[i]
		}
	}
	return nil
}

func (r *Root) file(name string) string { return filepath.Join(r.Path, filepath.FromSlash(name)) }

// scan reads what is in a place. It never follows a link: undo would then
// write somewhere else than where the backup was made.
func scan(p Place) (Root, error) {
	r := Root{Place: p}
	st, err := os.Lstat(p.Path)
	if errors.Is(err, os.ErrNotExist) {
		r.Missing = true
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if !st.IsDir() {
		return r, fmt.Errorf("%w: %s", ErrLink, p.Path)
	}
	add := func(file, name string, d os.DirEntry) error {
		st, err := d.Info()
		if err != nil {
			return err
		}
		e := Entry{Name: name, Dir: d.IsDir(), Time: st.ModTime()}
		if !e.Dir {
			if !st.Mode().IsRegular() {
				return fmt.Errorf("%w: %s", ErrLink, file)
			}
			e.Size = st.Size()
			if e.Hash, err = hashFile(file); err != nil {
				return err
			}
		}
		r.Entries = append(r.Entries, e)
		return nil
	}
	if len(p.Match) > 0 {
		list, err := os.ReadDir(p.Path)
		if err != nil {
			return r, err
		}
		for _, d := range list {
			if !d.IsDir() && p.fits(d.Name()) {
				if err := add(filepath.Join(p.Path, d.Name()), d.Name(), d); err != nil {
					return r, err
				}
			}
		}
		return r, nil
	}
	err = filepath.WalkDir(p.Path, func(file string, d os.DirEntry, err error) error {
		if err != nil || file == p.Path {
			return err
		}
		rel, err := filepath.Rel(p.Path, file)
		if err != nil {
			return err
		}
		return add(file, filepath.ToSlash(rel), d)
	})
	return r, err
}

func scanAll(places []Place) ([]Root, error) {
	var out []Root
	for _, p := range places {
		r, err := scan(p)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// fold is for disks that take large and small letters for the same.
var fold = runtime.GOOS == "windows"

func key(file string) string {
	if fold {
		return strings.ToLower(file)
	}
	return file
}

// contents maps every file to its hash.
func contents(roots []Root) map[string]string {
	out := map[string]string{}
	for i := range roots {
		for _, e := range roots[i].Entries {
			if !e.Dir {
				out[key(roots[i].file(e.Name))] = e.Hash
			}
		}
	}
	return out
}

// restore makes the places as they were, writing only what differs.
func (v *Vault) restore(b *Backup) error {
	for i := range b.Roots {
		want := &b.Roots[i]
		now, err := scan(want.Place)
		if err != nil {
			return err
		}
		if !want.Missing {
			if err := os.MkdirAll(want.Path, 0o755); err != nil {
				return err
			}
		}
		for _, e := range want.Entries {
			file := want.file(e.Name)
			is := now.find(e.Name)
			if is != nil && is.Name != e.Name {
				// The same file under a name in other letters.
				if err := os.Rename(want.file(is.Name), file); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			switch {
			case is != nil && is.Dir != e.Dir:
				if err := os.RemoveAll(file); err != nil {
					return err
				}
				is = nil
			case is != nil && !e.Dir && is.Hash == e.Hash:
				if !is.Time.Equal(e.Time) {
					os.Chtimes(file, e.Time, e.Time)
				}
				continue
			}
			if e.Dir {
				if err := os.MkdirAll(file, 0o755); err != nil {
					return err
				}
				continue
			}
			data, err := os.ReadFile(filepath.Join(v.Dir, b.ID, e.Copy))
			if err != nil {
				return err
			}
			if err := v.put(file, data, e.Time); err != nil {
				return err
			}
		}
		// What is new since goes, deepest first.
		extra := now.Entries
		sort.Slice(extra, func(i, j int) bool { return extra[i].Name > extra[j].Name })
		for _, e := range extra {
			if want.find(e.Name) == nil {
				if err := os.Remove(want.file(e.Name)); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
		}
		if want.Missing && !now.Missing {
			err := os.Remove(want.Path)
			if err != nil && len(want.Match) == 0 {
				return err
			}
		}
	}
	now, err := scanAll(b.places())
	if err == nil && !maps.Equal(contents(now), contents(b.Roots)) {
		err = errors.New("the saves could not be put back as they were")
	}
	return err
}

func (v *Vault) put(file string, data []byte, at time.Time) error {
	if v.replace != nil {
		return v.replace(file, data, at)
	}
	return replaceFile(file, data, at)
}

// replaceFile swaps a file for a new one in one step, so that a power cut
// leaves either the old file or the new one. A zero date means now.
func replaceFile(file string, data []byte, at time.Time) error {
	f, err := os.CreateTemp(filepath.Dir(file), ".unlocker-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(file); err == nil {
		mode = st.Mode()
	}
	os.Chmod(f.Name(), mode)
	if !at.IsZero() {
		os.Chtimes(f.Name(), at, at)
	}
	return os.Rename(f.Name(), file)
}

func hashFile(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	return errors.Join(err, out.Close())
}
