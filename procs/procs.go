// Package procs tells whether a game is still open.
package procs

import (
	"os"
	"path/filepath"
)

// within gives a test for files below a folder. It compares the folders
// themselves and not their names, since a folder can be reached through a
// link or another drive letter.
func within(folder string) func(file string) bool {
	is, err := os.Stat(folder)
	known := map[string]bool{}
	var in func(dir string) bool
	in = func(dir string) bool {
		if yes, ok := known[dir]; ok {
			return yes
		}
		st, bad := os.Stat(dir)
		yes := err == nil && bad == nil && os.SameFile(st, is)
		if up := filepath.Dir(dir); !yes && up != dir {
			yes = in(up)
		}
		known[dir] = yes
		return yes
	}
	return func(file string) bool { return filepath.IsAbs(file) && in(filepath.Dir(file)) }
}
