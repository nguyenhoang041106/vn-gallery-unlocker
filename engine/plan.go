package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"vngalleryunlocker/leveldb"
	"vngalleryunlocker/names"
	"vngalleryunlocker/tyrano"
)

var (
	ErrLocked     = errors.New("the game's scripts were locked by its maker, and this tool does not open locked scripts")
	ErrRenPy      = errors.New("this is a Ren'Py game: use the Ren'Py Gallery Unlocker for it")
	ErrAside      = errors.New("every entry that was found has a name that looks like something paid, a code or an age check, so all were left alone")
	ErrNotPlayed  = errors.New("the game has not saved anything the gallery uses yet: start it once, close it and try again")
	ErrOldStorage = errors.New("this game keeps its saves in the old browser storage, which this tool can back up but not change")
	ErrUnity      = errors.New("this Unity game does not look like one made with Naninovel, and that is the only kind whose gallery this tool can open, so it changes nothing")
	ErrCustom     = errors.New("this game has a gallery of its own that this tool does not understand, so it changes nothing")
	ErrNoGallery  = errors.New("no gallery was found in this game's scripts. If it has one, it is of a kind this tool does not understand, so it changes nothing")
)

// Plan is what an unlock would do. Making one changes nothing.
type Plan struct {
	Pictures int // in the gallery and in the game's files
	Scenes   int
	Marks    int    // that the story sets for its gallery
	Word     string // what to call them
	New      int    // of these, how many are not open yet
	Missing  int    // left out because the game does not hold them
	Unclear  int    // left out because the game names them only while playing
	Aside    int    // left out because of a name that looks like something paid
	Other    int    // closed items that are not called pictures
	Note     string // what to know before the unlock
	Files    map[string][]byte
}

// String says it in words, with what was left out.
func (p *Plan) String() string {
	var parts []string
	for _, part := range []struct {
		n    int
		word string
	}{{p.Pictures, "picture"}, {p.Scenes, "scene"}, {p.Marks, p.Word}} {
		if part.n > 0 {
			parts = append(parts, count(part.n, part.word))
		}
	}
	s := strings.Join(parts, ", ")
	if i := strings.LastIndex(s, ", "); i >= 0 {
		s = s[:i] + " and" + s[i+1:]
	}
	left := ""
	if p.Missing == 1 {
		left = ", 1 entry that the game does not hold left out"
	} else if p.Missing > 1 {
		left = fmt.Sprintf(", %d entries that the game does not hold left out", p.Missing)
	}
	if p.Unclear > 0 {
		left += ", " + count(p.Unclear, "script line") + " not understood"
	}
	if p.Aside == 1 {
		left += ", 1 more left alone because of its name (it looks like something paid, a code or an age check)"
	} else if p.Aside > 1 {
		left += fmt.Sprintf(", %d more left alone because of their names (they look like something paid, a code or an age check)", p.Aside)
	}
	if p.Other > 0 {
		left += ", " + count(p.Other, "closed item") + " not called pictures left alone"
	}
	return s + left
}

func count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// keep drops what has a name that this tool leaves alone, and counts it.
func keep[T any](p *Plan, list []T, look func(string) bool, words func(T) string) []T {
	kept := slices.DeleteFunc(slices.Clone(list), func(v T) bool { return look(words(v)) })
	p.Aside += len(list) - len(kept)
	return kept
}

func itself(s string) string { return s }

// Plan works out how to open a game's gallery.
func (g *Game) Plan() (*Plan, error) {
	if g.Protected != "" {
		return nil, ErrLocked
	}
	if g.Engine == "NScripter" {
		return g.planNScripter()
	}
	if g.Engine == "KiriKiri" {
		return g.planKiriKiri()
	}
	if g.Engine == "Unity" {
		return g.planUnity()
	}
	if g.Tyrano == nil {
		return nil, ErrRenPy
	}
	src, _ := tyranoSource(g.Folder)
	if src == nil {
		return nil, ErrUnknown
	}
	defer src.Close()
	found, err := tyrano.Scan(src)
	if err != nil {
		return nil, fmt.Errorf("the game's scripts could not be read: %w", err)
	}
	p := &Plan{Missing: found.Missing, Unclear: found.Unclear, Files: map[string][]byte{}}
	named := func(m tyrano.Mark) string { return m.Name }
	pictures, scenes := keep(p, found.Pictures, names.Paid, named), keep(p, found.Scenes, names.Paid, named)
	p.Pictures, p.Scenes = len(pictures), len(scenes)
	marks := slices.Concat(pictures, scenes)
	if len(marks) == 0 {
		if p.Aside > 0 {
			return nil, ErrAside
		}
		if found.Custom || found.Unclear > 0 {
			return nil, ErrCustom
		}
		return nil, ErrNoGallery
	}
	fill := g.planWeb
	if g.Tyrano.Save == "file" {
		fill = g.planFile
	}
	if err := fill(p, marks); err != nil {
		return nil, err
	}
	return p, nil
}

func (g *Game) planFile(p *Plan, marks []tyrano.Mark) error {
	if len(g.Places) == 0 {
		return ErrNotPlayed
	}
	file := filepath.Join(g.Folder, g.Tyrano.ID+"_sf.sav")
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotPlayed
	}
	if err != nil {
		return err
	}
	if !utf8.Valid(data) {
		return tyrano.ErrSave
	}
	save, added, err := tyrano.Unlock(utf16.Encode([]rune(string(data))), "file", marks)
	if err != nil {
		return err
	}
	if p.New = added; added > 0 {
		p.Files[file] = []byte(string(utf16.Decode(save)))
	}
	return nil
}

func (g *Game) planWeb(p *Plan, marks []tyrano.Mark) error {
	old, seen := false, false
	for _, place := range g.Places {
		dir := filepath.Join(place.Path, "leveldb")
		if !isDir(dir) {
			old = old || len(withEnding(place.Path, ".localstorage")) > 0
			continue
		}
		files, err := storage(dir)
		if err != nil {
			return err
		}
		db, err := leveldb.Open(files)
		if err != nil {
			return err
		}
		var change []leveldb.Entry
		for key, value := range db.All() {
			name, ok := webKey(key)
			if ok && name != g.Tyrano.ID+"_sf" && strings.HasSuffix(name, "_sf") {
				p.Note = "Another game keeps its saves in the same browser storage. An undo puts back the saves of both."
			}
			if !ok || name != g.Tyrano.ID+"_sf" {
				continue
			}
			seen = true
			save, added, err := tyrano.Unlock(webText(value), g.Tyrano.Save, marks)
			if err != nil {
				return err
			}
			if added > 0 {
				change = append(change, leveldb.Entry{Key: key, Value: webBytes(save)})
			}
			p.New = max(p.New, added)
		}
		if len(change) == 0 {
			continue
		}
		name, log := db.Add(change)
		// Read it back together with the rest, as the game will.
		files[name] = log
		again, err := leveldb.Open(files)
		if err != nil {
			return err
		}
		for _, e := range change {
			if string(again.All()[e.Key]) != string(e.Value) {
				return leveldb.ErrDamaged
			}
		}
		p.Files[filepath.Join(dir, name)] = log
	}
	switch {
	case seen:
		return nil
	case old:
		return ErrOldStorage
	}
	return ErrNotPlayed
}

// storage reads the files of a browser storage.
func storage(dir string) (map[string][]byte, error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, e := range list {
		if !e.Type().IsRegular() {
			continue
		}
		if files[e.Name()], err = os.ReadFile(filepath.Join(dir, e.Name())); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// Browsers write a key as _, the address of the page, a zero and the name.
// Names and values start with a byte that tells how the letters are
// written: 0 for two bytes each, 1 for one.
func webKey(key string) (name string, ok bool) {
	_, text, ok := strings.Cut(key, "\x00")
	return string(utf16.Decode(webText([]byte(text)))), ok && key[0] == '_'
}

func webText(b []byte) []uint16 {
	if len(b) == 0 {
		return nil
	}
	var out []uint16
	if b[0] == 1 {
		for _, c := range b[1:] {
			out = append(out, uint16(c))
		}
	} else if b[0] == 0 {
		for i := 1; i+1 < len(b); i += 2 {
			out = append(out, uint16(b[i])|uint16(b[i+1])<<8)
		}
	}
	return out
}

func webBytes(text []uint16) []byte {
	if !slices.ContainsFunc(text, func(c uint16) bool { return c > 255 }) {
		out := []byte{1}
		for _, c := range text {
			out = append(out, byte(c))
		}
		return out
	}
	out := []byte{0}
	for _, c := range text {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}
