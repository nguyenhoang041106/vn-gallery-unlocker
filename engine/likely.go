package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Likely is a quick look for lists of folders: whether this holds a game
// that this tool may be able to open. It reads little, so a game whose files
// are packed into its program is only seen by Open.
func Likely(dir string) bool {
	list, _ := os.ReadDir(dir)
	names := make([]string, len(list))
	for i, d := range list {
		names[i] = strings.ToLower(d.Name())
	}
	if slices.ContainsFunc(names, func(n string) bool { return strings.HasSuffix(n, ".xp3") }) {
		return true
	}
	if slices.ContainsFunc([]string{"0.txt", "00.txt", "0.utf", "0.utf.txt", "00.utf", "00.utf.txt", "nscr_sec.dat", "nscript.___", "nscript.dat", "pscript.dat"},
		func(n string) bool { return slices.Contains(names, n) }) {
		script, name := nsScript(dir)
		return name != "" && (script == nil || nsStart.Match(script))
	}
	for _, d := range list {
		if g := (&Game{data: filepath.Join(dir, d.Name())}); d.IsDir() && strings.HasSuffix(d.Name(), "_Data") && g.naninovel() {
			return true
		}
	}
	src, _ := tyranoSource(dir)
	if src != nil {
		src.Close()
	}
	return src != nil
}
