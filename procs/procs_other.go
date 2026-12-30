//go:build !windows

package procs

import (
	"os"
	"path/filepath"
	"strconv"
)

// In names the programs started from a folder, this tool itself aside.
func In(folder string) ([]string, error) {
	list, err := filepath.Glob("/proc/[0-9]*")
	if err != nil {
		return nil, err
	}
	var out []string
	inside := within(folder)
	for _, p := range list {
		if exe, _ := os.Readlink(filepath.Join(p, "exe")); inside(exe) && filepath.Base(p) != strconv.Itoa(os.Getpid()) {
			out = append(out, filepath.Base(exe))
		}
	}
	return out, nil
}
