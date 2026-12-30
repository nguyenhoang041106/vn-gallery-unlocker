package engine

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"vngalleryunlocker/names"
	"vngalleryunlocker/nscripter"
)

// nsFiles are the names of everything NScripter and ONScripter save.
var nsFiles = []string{"save*.dat", "gloval.sav", "global.sav", "envdata", "nscrllog.dat", "nscrflog.dat", "kidoku.dat"}

// isNScripter follows the order in which ONScripter looks for the script.
func isNScripter(s System, g *Game) bool {
	script, name := nsScript(g.Folder)
	if name == "" || script != nil && !nsStart.Match(script) {
		return false
	}
	g.Engine, g.Form = "NScripter", name
	if script == nil {
		g.Protected = "Its script (" + name + ") was locked by its maker, and this tool does not open locked scripts."
	}
	s.saves(g, g.Folder, nsFiles...)
	s.saves(g, filepath.Join(g.Folder, "sav"))
	if script == nil {
		return true
	}
	if dir := nsFolder(nsSaveDir, script); dir != "" {
		s.saves(g, filepath.Join(g.Folder, dir))
	}
	id := onsID(script)
	if data, err := os.ReadFile(filepath.Join(g.Folder, "game.id")); err == nil {
		line, _, _ := bytes.Cut(data, []byte("\n"))
		id = strings.TrimRight(string(line), "\r")
	}
	if !plain(id) || !ascii(id) {
		g.note("The game's own save name is not usable, so only the game folder was looked at.")
		return true
	}
	if s.GOOS != "windows" {
		s.saves(g, filepath.Join(s.home(), "."+id))
		return true
	}
	for _, env := range []string{"ProgramData", "APPDATA"} {
		if s.Env(env) != "" {
			s.saves(g, filepath.Join(s.Env(env), id))
		}
	}
	return true
}

// nsScript gives the script, or only its name if it is a locked one.
func nsScript(dir string) ([]byte, string) {
	for _, first := range []string{"0.txt", "00.txt", "0.utf", "0.utf.txt", "00.utf", "00.utf.txt"} {
		if !isFile(dir, first) {
			continue
		}
		// A plain script comes in up to 100 numbered parts.
		var all []byte
		_, ending, _ := strings.Cut(first, ".")
		for i := range 100 {
			for _, form := range []string{"%d.%s", "%02d.%s"} {
				if data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf(form, i, ending))); err == nil {
					all = append(all, nsLines(data)...)
					break
				}
			}
		}
		return all, first
	}
	for _, name := range []string{"nscr_sec.dat", "nscript.___"} {
		if isFile(dir, name) {
			return nil, name
		}
	}
	for _, name := range []string{"nscript.dat", "pscript.dat"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			for i := range data {
				data[i] ^= 0x84
			}
			return nsLines(data), name
		}
	}
	return nil, ""
}

// nsLines makes every line end in LF and adds one more, as ONScripter does.
func nsLines(data []byte) []byte {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	data = bytes.ReplaceAll(data, []byte("\r"), []byte("\n"))
	return append(data, '\n')
}

var nsSaveDir = regexp.MustCompile(`(?mi)^[ \t]*savedir[ \t]*"([^"\n]+)"`)
var nsaDir = regexp.MustCompile(`(?mi)^[ \t]*nsadir[ \t]*"([^"\n]+)"`)
var nsStart = regexp.MustCompile(`(?mi)^[ \t]*(game|\*start)\b`)

// nsFolder is a folder inside the game that its settings name, or nothing.
func nsFolder(what *regexp.Regexp, script []byte) string {
	m := what.FindSubmatch(nsDefine(script))
	if m == nil {
		return ""
	}
	dir := filepath.FromSlash(strings.ReplaceAll(string(m[1]), `\`, "/"))
	if !filepath.IsLocal(dir) || dir == "." {
		return ""
	}
	return dir
}

// nsDefine is the part of a script before the game starts, with settings.
func nsDefine(script []byte) []byte {
	if at := nsStart.FindIndex(script); at != nil {
		return script[:at[0]]
	}
	return script
}

// onsID is the name of ONScripter's save folder: what a ;gameid line at the
// very top says, or else a number that is only the length of the script, as
// nsLines left it.
func onsID(script []byte) string {
	for _, line := range strings.Split(strings.TrimLeft(string(script[:min(len(script), 4096)]), "\n\t "), "\n") {
		if !strings.HasPrefix(line, ";") {
			break
		}
		if id, ok := strings.CutPrefix(line, ";gameid "); ok {
			return id
		}
	}
	return fmt.Sprintf("ONScripter-%x", len(script))
}

func ascii(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' })
}

func (g *Game) planNScripter() (*Plan, error) {
	script, _ := nsScript(g.Folder)
	if script == nil {
		return nil, ErrUnknown
	}
	files, err := nscripter.List(g.Folder, nsFolder(nsaDir, script))
	if err != nil {
		return nil, err
	}
	found := nscripter.Scan(script, files)
	p := &Plan{Word: "numbered mark", Missing: found.Missing, Unclear: found.Unclear, Files: map[string][]byte{}}
	found.Files = keep(p, found.Files, names.Paid, itself)
	found.Labels = keep(p, found.Labels, names.Paid, itself)
	p.Pictures, p.Scenes, p.Marks = len(found.Files), len(found.Labels), len(found.Flags)
	if p.Pictures+p.Scenes+p.Marks == 0 {
		if p.Aside > 0 {
			return nil, ErrAside
		}
		if found.Unclear > 0 {
			return nil, ErrCustom
		}
		return nil, ErrNoGallery
	}
	add := func(list []string) func([]byte) ([]byte, int, error) {
		return func(log []byte) ([]byte, int, error) { return nscripter.AddNames(log, list) }
	}
	parts := []struct {
		need  int
		files []string
		open  func([]byte) ([]byte, int, error)
	}{
		{len(found.Files), []string{"nscrflog.dat"}, add(found.Files)},
		{len(found.Labels), []string{"nscrllog.dat"}, add(found.Labels)},
		{len(found.Flags), []string{"gloval.sav", "global.sav"}, found.SetFlags},
	}
	played := false
places:
	for _, place := range g.Places {
		total, files := 0, map[string][]byte{}
		for _, part := range parts {
			if part.need == 0 {
				continue
			}
			path, data, err := nsRead(place.Path, part.files)
			if err != nil {
				return nil, err
			}
			if path == "" {
				// The engines write all these files together when a game is
				// closed, so this is not where it keeps its marks.
				continue places
			}
			data, added, err := part.open(data)
			if err != nil {
				return nil, err
			}
			if added > 0 {
				total += added
				files[path] = data
			}
		}
		played = true
		p.New = max(p.New, total)
		maps.Copy(p.Files, files)
	}
	if !played {
		return nil, ErrNotPlayed
	}
	return p, nil
}

// nsRead reads the first of some files that a folder has, whatever letters
// its name is in.
func nsRead(dir string, names []string) (string, []byte, error) {
	list, err := os.ReadDir(dir)
	if err != nil {
		return "", nil, err
	}
	for _, name := range names {
		for _, e := range list {
			if e.Type().IsRegular() && strings.EqualFold(e.Name(), name) {
				path := filepath.Join(dir, e.Name())
				data, err := os.ReadFile(path)
				return path, data, err
			}
		}
	}
	return "", nil, nil
}
