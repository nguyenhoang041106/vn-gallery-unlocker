// Package engine tells which engine a visual novel was made with and where
// that engine keeps the player's saves. It only reads.
package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"vngalleryunlocker/vault"
)

// ErrUnknown means that no known engine was seen.
var ErrUnknown = errors.New("this does not look like a game of an engine this tool knows")

// Several means that a folder holds more than one game.
type Several struct{ Folders []string }

func (s *Several) Error() string {
	return fmt.Sprintf("there are %d games in this folder: pick one of them", len(s.Folders))
}

// Game is what could be found out about a game.
type Game struct {
	Folder    string
	Engine    string
	Name      string
	Form      string        // where the game's files are, if packed or deeper
	Places    []vault.Place // where its saves are now
	Looked    []string      // every folder that was tried
	Protected string        // why this tool must leave the game's files alone
	Notes     []string

	Tyrano *Tyrano
	data   string // the folder of a Unity game that holds its files
}

func (g *Game) note(format string, a ...any) { g.Notes = append(g.Notes, fmt.Sprintf(format, a...)) }

// System is the PC: its kind and its environment.
type System struct {
	GOOS string
	Env  func(string) string
}

// Open looks at a game folder, at the program in it, or at a folder right
// above it.
func (s System) Open(path string) (*Game, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		path = filepath.Dir(path)
	}
	if g := s.look(path); g != nil {
		return g, nil
	}
	list, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var found []*Game
	for _, d := range list {
		if d.IsDir() {
			if g := s.look(filepath.Join(path, d.Name())); g != nil {
				found = append(found, g)
			}
		}
	}
	switch len(found) {
	case 0:
		return nil, ErrUnknown
	case 1:
		return found[0], nil
	}
	many := &Several{}
	for _, g := range found {
		many.Folders = append(many.Folders, g.Folder)
	}
	return nil, many
}

func (s System) look(dir string) *Game {
	for _, try := range []func(System, *Game) bool{renpy, isTyrano, unity, isNScripter, isKiriKiri} {
		g := &Game{Folder: dir, Name: filepath.Base(dir)}
		if try(s, g) {
			s.apart(g)
			return g
		}
	}
	return nil
}

func renpy(s System, g *Game) bool {
	if !isDir(g.Folder, "renpy") || !isDir(g.Folder, "game") {
		return false
	}
	g.Engine = "Ren'Py"
	g.note("Use the Ren'Py Gallery Unlocker for this game. This tool is for the other engines.")
	return true
}

// saves adds a folder with saves if it is there. A folder that holds more
// than one game's saves is never taken: undo would touch all of it.
func (s System) saves(g *Game, dir string, match ...string) {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) || slices.ContainsFunc(g.Looked, func(d string) bool { return s.same(d, dir) }) {
		return
	}
	if len(match) == 0 && s.tooWide(g, dir) {
		g.note("The game says its saves are in %s. That is too wide to back up as one game's saves, so it is left alone.", dir)
		return
	}
	g.Looked = append(g.Looked, dir)
	if !isDir(dir) {
		return
	}
	p := vault.Place{Path: dir, Match: match}
	if len(match) > 0 && !anyFits(dir, match) {
		return
	}
	// Two places of which one holds the other would be backed up twice.
	if slices.ContainsFunc(g.Places, func(q vault.Place) bool { return len(q.Match) == 0 && s.holds(q.Path, dir) }) {
		return
	}
	if len(match) == 0 {
		g.Places = slices.DeleteFunc(g.Places, func(q vault.Place) bool { return s.holds(dir, q.Path) })
	}
	g.Places = append(g.Places, p)
}

func (s System) same(a, b string) bool {
	return a == b || s.GOOS == "windows" && strings.EqualFold(a, b)
}

func (s System) holds(dir, file string) bool {
	if s.GOOS == "windows" {
		dir, file = strings.ToLower(dir), strings.ToLower(file)
	}
	return within(dir, file)
}

// apart looks where Windows puts the saves of an old game that is not allowed
// to write in its own folder. With saves in two places it is not certain
// which ones the game reads, so nothing is changed there.
func (s System) apart(g *Game) {
	if s.GOOS != "windows" || s.Env("LOCALAPPDATA") == "" || g.Protected != "" || g.Engine != "NScripter" && g.Engine != "KiriKiri" {
		return
	}
	dir := filepath.Join(s.Env("LOCALAPPDATA"), "VirtualStore", strings.TrimPrefix(g.Folder, filepath.VolumeName(g.Folder)))
	if isDir(dir) {
		g.Protected = "Windows does not let this game write in its own folder and keeps its saves in " + dir +
			". Copy the game to a folder of your own, such as Documents, copy the saves from there into it, and use that copy."
	}
}

func anyFits(dir string, match []string) bool {
	list, _ := os.ReadDir(dir)
	return slices.ContainsFunc(list, func(d os.DirEntry) bool {
		return !d.IsDir() && vault.Fits(match, d.Name())
	})
}

func (s System) tooWide(g *Game, dir string) bool {
	if within(dir, g.Folder) || filepath.Dir(dir) == dir {
		return true
	}
	home := s.home()
	shared := append(s.documents(), home, filepath.Join(home, "Desktop"), filepath.Join(home, "Downloads"), filepath.Join(home, "Saved Games"),
		s.Env("APPDATA"), s.Env("LOCALAPPDATA"), s.localLow(), s.Env("ProgramData"), os.TempDir())
	return slices.ContainsFunc(shared, func(d string) bool { return d != "" && within(dir, d) })
}

func (s System) home() string {
	if s.GOOS == "windows" {
		return s.Env("USERPROFILE")
	}
	return s.Env("HOME")
}

// documents gives the Documents folder: Windows can keep it in OneDrive.
func (s System) documents() []string {
	out := []string{filepath.Join(s.home(), "Documents")}
	if d := s.Env("OneDrive"); d != "" {
		out = append(out, filepath.Join(d, "Documents"))
	}
	return out
}

func (s System) localLow() string { return filepath.Join(s.home(), "AppData", "LocalLow") }

// within reports whether a file is a folder itself or below it.
func within(folder, file string) bool {
	rel, err := filepath.Rel(folder, file)
	return err == nil && filepath.IsLocal(rel)
}

// plain reports whether a name out of a game is one folder name and nothing
// more, so that it cannot lead elsewhere.
func plain(name string) bool {
	return name != "" && name != "." && filepath.IsLocal(name) && !strings.ContainsAny(name, `/\:*?"<>|`) && strings.TrimRight(name, ". ") != ""
}

func isDir(parts ...string) bool {
	st, err := os.Stat(filepath.Join(parts...))
	return err == nil && st.IsDir()
}

func isFile(parts ...string) bool {
	st, err := os.Stat(filepath.Join(parts...))
	return err == nil && st.Mode().IsRegular()
}

// withEnding lists the files in a folder with an ending such as .exe.
func withEnding(dir, ending string) []string {
	var out []string
	list, _ := os.ReadDir(dir)
	for _, d := range list {
		if !d.IsDir() && strings.HasSuffix(strings.ToLower(d.Name()), ending) {
			out = append(out, d.Name())
		}
	}
	return out
}
