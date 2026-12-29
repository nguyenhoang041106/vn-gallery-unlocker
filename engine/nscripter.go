package engine

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// nsFiles are the names of everything NScripter and ONScripter save.
var nsFiles = []string{"save*.dat", "gloval.sav", "global.sav", "envdata", "nscrllog.dat", "nscrflog.dat", "kidoku.dat"}

// nscripter follows the order in which ONScripter looks for the script.
func nscripter(s System, g *Game) bool {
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
	if m := nsSaveDir.FindSubmatch(nsDefine(script)); m != nil {
		dir := filepath.FromSlash(strings.ReplaceAll(string(m[1]), `\`, "/"))
		if filepath.IsLocal(dir) && dir != "." {
			s.saves(g, filepath.Join(g.Folder, dir))
		}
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
var nsStart = regexp.MustCompile(`(?mi)^[ \t]*(game|\*start)\b`)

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
