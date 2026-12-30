// Package vault keeps backups of a game's saves and puts them back exactly.
//
// Nothing of a game is ever changed without a backup that was read back and
// compared first.
package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
)

var (
	ErrChanged = errors.New("the saves are not what they were: the game has saved since")
	ErrDamaged = errors.New("this backup is missing or damaged, so nothing was changed")
	ErrOutside = errors.New("that file is not part of the backup")
	ErrTooBig  = errors.New("the save folder is too large to back up")
	ErrTooWide = errors.New("that is not a save folder of one game")
	ErrLink    = errors.New("a link to another folder is in the way")
	ErrNothing = errors.New("there is nothing to undo")
	ErrSame    = errors.New("the saves are already as they were in this backup")
)

// Vault is the folder with all backups.
type Vault struct {
	Dir   string
	Limit int64 // the most bytes in one backup, 0 for 2 GB

	// Ready is asked right before a change and can still stop it.
	Ready func() error

	replace func(file string, data []byte, at time.Time) error // for tests
}

// Backup is a copy of all saves of a game at one moment.
type Backup struct {
	ID     string
	Game   string
	Folder string
	Made   time.Time
	Roots  []Root
	After  map[string]string `json:",omitempty"` // the files this tool wrote afterwards, with their hashes
	Undone bool              `json:",omitempty"`
	Safety bool              `json:",omitempty"` // made just before an undo
	Past   bool              `json:",omitempty"` // an older backup was put back since
}

// Files counts the files in the backup.
func (b *Backup) Files() int { return len(contents(b.Roots)) }

// Size is the number of bytes in the backup.
func (b *Backup) Size() int64 {
	var n int64
	for _, r := range b.Roots {
		for _, e := range r.Entries {
			n += e.Size
		}
	}
	return n
}

func (b *Backup) places() []Place {
	var out []Place
	for _, r := range b.Roots {
		out = append(out, r.Place)
	}
	return out
}

// Create copies the places and reads the copy back before it counts.
func (v *Vault) Create(game, folder string, places []Place) (*Backup, error) {
	return v.create(&Backup{Game: game, Folder: folder}, places)
}

func (v *Vault) create(b *Backup, places []Place) (*Backup, error) {
	if err := v.checkPlaces(places); err != nil {
		return nil, err
	}
	var err error
	if b.Roots, err = scanAll(places); err != nil {
		return nil, err
	}
	limit := v.Limit
	if limit == 0 {
		limit = 2 << 30
	}
	if n := b.Size(); n > limit {
		return nil, fmt.Errorf("%w (%d MB)", ErrTooBig, n>>20)
	}
	if err := os.MkdirAll(v.Dir, 0o755); err != nil {
		return nil, err
	}
	b.Made = time.Now()
	var part string
	for n := 1; ; n++ {
		b.ID = fmt.Sprintf("%s-%02d", b.Made.Format("20060102-150405"), n)
		part = filepath.Join(v.Dir, b.ID+".partial")
		if _, err := os.Lstat(filepath.Join(v.Dir, b.ID)); err == nil {
			continue
		}
		if err = os.Mkdir(part, 0o755); err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) || n == 99 {
			return nil, err
		}
	}
	defer os.RemoveAll(part)
	n := 0
	for i := range b.Roots {
		r := &b.Roots[i]
		for j := range r.Entries {
			e := &r.Entries[j]
			if e.Dir {
				continue
			}
			n++
			e.Copy = fmt.Sprintf("%04d.bin", n)
			if err := copyFile(r.file(e.Name), filepath.Join(part, e.Copy)); err != nil {
				return nil, err
			}
		}
	}
	if err := b.verify(part); err != nil {
		return nil, fmt.Errorf("%w while the backup was made", ErrChanged)
	}
	now, err := scanAll(places)
	if err != nil {
		return nil, err
	}
	if !maps.Equal(contents(now), contents(b.Roots)) {
		return nil, fmt.Errorf("%w while the backup was made", ErrChanged)
	}
	if err := v.save(b, part); err != nil {
		return nil, err
	}
	if err := os.Rename(part, filepath.Join(v.Dir, b.ID)); err != nil {
		return nil, err
	}
	return b, nil
}

// checkPlaces refuses folders that cannot be the saves of one game.
func (v *Vault) checkPlaces(places []Place) error {
	for i, p := range places {
		if !filepath.IsAbs(p.Path) || filepath.Clean(p.Path) != p.Path {
			return fmt.Errorf("%w: %s", ErrTooWide, p.Path)
		}
		whole := len(p.Match) == 0
		if whole && (filepath.Dir(p.Path) == p.Path || within(p.Path, v.Dir) || within(v.Dir, p.Path)) {
			return fmt.Errorf("%w: %s", ErrTooWide, p.Path)
		}
		for j, q := range places {
			if i != j && (samePath(p.Path, q.Path) || whole && within(p.Path, q.Path)) {
				return fmt.Errorf("%w: %s is listed twice", ErrTooWide, q.Path)
			}
		}
	}
	return nil
}

func samePath(a, b string) bool {
	return a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b)
}

// within reports whether a file is a folder itself or below it.
func within(folder, file string) bool {
	rel, err := filepath.Rel(folder, file)
	return err == nil && filepath.IsLocal(rel)
}

func (b *Backup) verify(dir string) error {
	for _, r := range b.Roots {
		for _, e := range r.Entries {
			if e.Dir {
				continue
			}
			if h, err := hashFile(filepath.Join(dir, e.Copy)); err != nil || h != e.Hash {
				return ErrDamaged
			}
		}
	}
	return nil
}

func (v *Vault) save(b *Backup, dir string) error {
	data, err := json.MarshalIndent(b, "", " ")
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(dir, "backup.json"), data, time.Time{})
}

var goodID = regexp.MustCompile(`^\d{8}-\d{6}-\d\d$`)
var goodCopy = regexp.MustCompile(`^\d+\.bin$`)

// read loads the list of a backup and trusts no name in it.
func (v *Vault) read(id string) (*Backup, error) {
	if !goodID.MatchString(id) {
		return nil, ErrDamaged
	}
	data, err := os.ReadFile(filepath.Join(v.Dir, id, "backup.json"))
	if err != nil {
		return nil, ErrDamaged
	}
	b := &Backup{}
	if json.Unmarshal(data, b) != nil || b.ID != id || v.checkPlaces(b.places()) != nil {
		return nil, ErrDamaged
	}
	if b.After != nil {
		after := map[string]string{}
		for file, h := range b.After {
			after[key(file)] = h
		}
		b.After = after
	}
	for _, r := range b.Roots {
		for _, e := range r.Entries {
			if name, ok := r.name(r.file(e.Name)); !ok || name != e.Name || !e.Dir && !goodCopy.MatchString(e.Copy) {
				return nil, ErrDamaged
			}
		}
	}
	return b, nil
}

// Check reads a whole backup and compares it with its list.
func (v *Vault) Check(id string) error {
	_, err := v.checked(id)
	return err
}

func (v *Vault) checked(id string) (*Backup, error) {
	b, err := v.read(id)
	if err != nil {
		return nil, err
	}
	return b, b.verify(filepath.Join(v.Dir, id))
}

// Apply writes new saves. It stops before the first change if the backup is
// not good or no longer matches, and puts all back if a change fails.
func (v *Vault) Apply(id string, files map[string][]byte) error {
	b, err := v.checked(id)
	if err != nil {
		return err
	}
	after := map[string]string{}
	for file, data := range files {
		if !slices.ContainsFunc(b.Roots, func(r Root) bool { _, ok := r.name(file); return ok }) {
			return fmt.Errorf("%w: %s", ErrOutside, file)
		}
		h := sha256.Sum256(data)
		after[key(filepath.Clean(file))] = hex.EncodeToString(h[:])
	}
	now, err := scanAll(b.places())
	if err != nil {
		return err
	}
	if !maps.Equal(contents(now), contents(b.Roots)) {
		return ErrChanged
	}
	if err := v.ready(); err != nil {
		return err
	}
	// Written down first: after a power cut the undo still knows which
	// files are the tool's own.
	b.After = after
	dir := filepath.Join(v.Dir, id)
	if err := v.save(b, dir); err != nil {
		return err
	}
	err = func() error {
		for _, file := range slices.Sorted(maps.Keys(files)) {
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				return err
			}
			if err := v.put(filepath.Clean(file), files[file], time.Time{}); err != nil {
				return err
			}
		}
		now, err := scanAll(b.places())
		if err != nil {
			return err
		}
		want := contents(b.Roots)
		maps.Copy(want, after)
		if !maps.Equal(contents(now), want) {
			return ErrChanged
		}
		return nil
	}()
	if err != nil {
		if back := v.restore(b); back != nil {
			return errors.Join(err, back)
		}
		b.After = nil
		return errors.Join(err, v.save(b, dir))
	}
	return nil
}

// Undo makes the saves exactly as they were in the backup. Without full it
// refuses if the game has saved since, because that play would be lost. What
// was there just before is kept as a backup of its own, which it returns.
func (v *Vault) Undo(id string, full bool) (*Backup, error) {
	b, err := v.checked(id)
	if err != nil {
		return nil, err
	}
	same, since, err := v.State(b)
	if err != nil {
		return nil, err
	}
	if same {
		b.Undone = true
		return nil, errors.Join(ErrSame, v.save(b, filepath.Join(v.Dir, id)), v.pass(b))
	}
	if !full && since {
		return nil, ErrChanged
	}
	kept, err := v.create(&Backup{Game: b.Game, Folder: b.Folder, Safety: true}, b.places())
	if err != nil {
		return nil, err
	}
	if err := v.ready(); err != nil {
		return nil, err
	}
	if err := v.restore(b); err != nil {
		return nil, errors.Join(err, v.restore(kept))
	}
	b.Undone = true
	return kept, errors.Join(v.save(b, filepath.Join(v.Dir, id)), v.pass(b))
}

func (v *Vault) ready() error {
	if v.Ready == nil {
		return nil
	}
	return v.Ready()
}

// pass marks the backups made after the one that was put back, so that the
// next undo does not go forward to one of them.
func (v *Vault) pass(b *Backup) error {
	list, err := v.List(b.Folder)
	for _, later := range list {
		if later.ID > b.ID && !later.Safety && !later.Undone && !later.Past {
			later.Past = true
			err = errors.Join(err, v.save(later, filepath.Join(v.Dir, later.ID)))
		}
	}
	return err
}

// State tells what an undo would meet: whether the saves are already as in
// the backup, and whether the game has saved since.
func (v *Vault) State(b *Backup) (same, since bool, err error) {
	now, err := scanAll(b.places())
	if err != nil {
		return false, false, err
	}
	is, was := contents(now), contents(b.Roots)
	same = maps.Equal(is, was)
	return same, !same && changed(is, was, b.After), nil
}

// changed reports whether any file is neither as in the backup nor as this
// tool wrote it.
func changed(is, was, after map[string]string) bool {
	for file, h := range is {
		if h != was[file] && h != after[file] {
			return true
		}
	}
	for file := range was {
		if is[file] == "" {
			return true
		}
	}
	return false
}

// List gives the backups of a game, newest first.
func (v *Vault) List(folder string) ([]*Backup, error) {
	list, err := os.ReadDir(v.Dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var out []*Backup
	for _, d := range list {
		if b, err := v.read(d.Name()); err == nil && samePath(b.Folder, folder) {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

// Latest is the backup that an undo should put back: the one before this
// tool's newest change, or else the newest one made by hand.
func (v *Vault) Latest(folder string) (*Backup, error) {
	list, err := v.List(folder)
	if err != nil {
		return nil, err
	}
	var byHand *Backup
	for _, b := range list {
		if b.Undone || b.Safety || b.Past {
			continue
		}
		if b.After != nil {
			return b, nil
		}
		if byHand == nil {
			byHand = b
		}
	}
	if byHand == nil {
		return nil, ErrNothing
	}
	return byHand, nil
}

// Count counts the files that a backup of a place would hold.
func Count(p Place) (int, error) {
	r, err := scan(p)
	return len(contents([]Root{r})), err
}
