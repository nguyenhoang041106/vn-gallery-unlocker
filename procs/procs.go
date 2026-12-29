// Package procs tells whether a game is still open.
package procs

import "path/filepath"

func inside(folder, file string) bool {
	rel, err := filepath.Rel(folder, file)
	return err == nil && rel != "." && filepath.IsLocal(rel)
}
