package nscripter

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, data := range files {
		name = filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func sar(nsa bool, names ...string) string {
	be := binary.BigEndian
	var head []byte
	for _, name := range names {
		head = append(append(head, name...), 0)
		if nsa {
			head = append(head, 2)
			head = be.AppendUint32(head, 7)
		}
		head = append(head, 0, 0, 0, 0, 0, 0, 0, 1)
	}
	out := be.AppendUint32(be.AppendUint16(nil, uint16(len(names))), uint32(len(head)+6))
	return string(out) + string(head) + "x"
}

func ns2(names ...string) string {
	le := binary.LittleEndian
	var head []byte
	for _, name := range names {
		head = le.AppendUint32(append(append(append(head, '"'), name...), '"'), 1)
	}
	return string(le.AppendUint32(nil, uint32(len(head)+5))) + string(head) + "e" + strings.Repeat("x", len(names))
}

func TestListsLooseFilesAndArchives(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, map[string]string{
		"cg/a.jpg": "", "0.txt": "",
		"ARC.SAR": sar(false, `s\1.bmp`, `s\2.bmp`), "arc.nsa": sar(true, `n\1.bmp`, "\x83\x5c.bmp"), "arc1.nsa": sar(true, `n\2.bmp`), "arc9.nsa": sar(true),
		"dat/arc2.nsa": sar(true, `d\1.bmp`), "00.ns2": ns2(`2\1.bmp`, `2\2.bmp`), "01.ns2": ns2(),
	})
	got, err := List(dir, "dat")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cg/a.jpg", `s\1.bmp`, `s\2.bmp`, `n\1.bmp`, "\x83\x5c.bmp", `n\2.bmp`, `d\1.bmp`, `2\1.bmp`, `2\2.bmp`} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
}

func TestBrokenArchives(t *testing.T) {
	whole := map[string]string{"arc.nsa": sar(true, "a", "b"), "arc.sar": sar(false, "a", "b"), "00.ns2": ns2("a", "b")}
	for name, data := range whole {
		for n := range len(data) - 1 {
			if name == "00.ns2" && n >= 4+2*7 {
				break // what is cut there is no name
			}
			dir := t.TempDir()
			put(t, dir, map[string]string{name: data[:n]})
			if got, err := List(dir, ""); !errors.Is(err, ErrArchive) {
				t.Errorf("%s with %d bytes: %q %v", name, n, got, err)
			}
		}
	}
	dir := t.TempDir()
	put(t, dir, map[string]string{"arc.nsa": "\xff\xff\xff\xff\xff\xff" + strings.Repeat("x", 1<<20)})
	if _, err := List(dir, ""); !errors.Is(err, ErrArchive) {
		t.Error(err)
	}
}

// On a disk names are written in other letters than in an old script, so a
// name beyond plain letters cannot be told to be missing.
func TestForeignNamesOnTheDisk(t *testing.T) {
	script := "if fchk \"\x89\xe6.jpg\" click"
	if g := scan(t, script, "\u753b.jpg"); g.Missing != 0 || g.Unclear != 1 || len(g.Files) != 0 {
		t.Error(g)
	}
	if g := scan(t, script, "a.jpg"); g.Missing != 1 || g.Unclear != 0 {
		t.Error(g)
	}
	if g := scan(t, script, "\x89\xe6.jpg"); g.Missing != 0 || g.Unclear != 0 || len(g.Files) != 1 {
		t.Error(g)
	}
}
