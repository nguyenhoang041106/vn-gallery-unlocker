package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vngalleryunlocker/engine"
	"vngalleryunlocker/testgames"
	"vngalleryunlocker/vault"
)

type desk struct {
	*app
	out   *strings.Builder
	games string
}

func newDesk(t *testing.T) desk {
	dir := t.TempDir()
	p, err := testgames.WriteAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := &strings.Builder{}
	return desk{&app{
		sys:     engine.System{GOOS: "windows", Env: p.Env},
		vault:   &vault.Vault{Dir: filepath.Join(dir, "backups")},
		running: func(string) ([]string, error) { return nil, nil },
		out:     out,
	}, out, filepath.Join(dir, "Games")}
}

func (d desk) try(t *testing.T, code int, args ...string) string {
	t.Helper()
	d.out.Reset()
	if got := d.run(args); got != code {
		t.Errorf("%v: exit %d, want %d\n%s", args, got, code, d.out)
	}
	return d.out.String()
}

func has(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("no %q in:\n%s", w, text)
		}
	}
}

func TestCheckTellsAndChangesNothing(t *testing.T) {
	d := newDesk(t)
	has(t, d.try(t, 0, "check", filepath.Join(d.games, "Old Harbour")), "NScripter", "Old Harbour", "5 save files", "4 pictures", "9 still closed", "Nothing was changed")
	has(t, d.try(t, 0, "check", filepath.Join(d.games, "Sealed Box")), "locked by its maker")
	has(t, d.try(t, 1, "check", filepath.Join(d.games, "Mystery Disc")), "does not look like")
	has(t, d.try(t, 1, "check", d.games), "11 games", "Night Bus")
	os.RemoveAll(filepath.Join(d.games, "Night Bus", "savedata"))
	has(t, d.try(t, 0, "check", filepath.Join(d.games, "Night Bus")), "No saves yet", "savedata", "Start the game once")
	if _, err := os.Stat(d.vault.Dir); err == nil {
		t.Error("a check made a backup folder")
	}
}

func TestADoubleClickAndADroppedFolderOpenTheWindow(t *testing.T) {
	d := newDesk(t)
	opened := "nothing"
	d.window = func(path string) error { opened = path; return nil }
	d.try(t, 0)
	if opened != "" {
		t.Errorf("%q", opened)
	}
	tea := filepath.Join(d.games, "Tea House")
	if d.try(t, 0, tea); opened != tea {
		t.Errorf("%q", opened)
	}
	has(t, d.try(t, 0, "version"), version)
	d.window = func(string) error { return errors.New("no luck") }
	has(t, d.try(t, 1), "No luck.")
}

func TestBackupThenUndo(t *testing.T) {
	d := newDesk(t)
	game := filepath.Join(d.games, "Old Harbour")
	save := filepath.Join(game, "envdata")
	has(t, d.try(t, 1, "undo", game), "nothing to undo")
	has(t, d.try(t, 0, "backup", game), "5 save files", "read back and compared")
	has(t, d.try(t, 0, "undo", game), "already as they were")
	d.try(t, 0, "backup", game)
	os.WriteFile(save, []byte("played on"), 0o644)
	has(t, d.try(t, 1, "undo", game), "saved since", "-full")
	has(t, d.try(t, 0, "undo", "-full", game), "exactly as they were")
	if data, _ := os.ReadFile(save); string(data) != "made up" {
		t.Errorf("%q", data)
	}
	text := d.try(t, 0, "list", game)
	has(t, text, "before an undo")
	id := strings.Fields(text)[0]
	d.try(t, 0, "undo", "-full", "-id", id, game)
	if data, _ := os.ReadFile(save); string(data) != "played on" {
		t.Errorf("%q", data)
	}
	has(t, d.try(t, 1, "undo", "-id", id, filepath.Join(d.games, "Tea House")), "another game")
}

func TestNothingIsDoneWhileTheGameIsOpen(t *testing.T) {
	d := newDesk(t)
	d.running = func(string) ([]string, error) { return []string{"harbour.exe"}, nil }
	game := filepath.Join(d.games, "Old Harbour")
	has(t, d.try(t, 1, "backup", game), "Close the game first", "harbour.exe")
	has(t, d.try(t, 1, "undo", game), "Close the game first")
	has(t, d.try(t, 0, "check", game), "NScripter")
}

func TestNoSavesNoBackup(t *testing.T) {
	d := newDesk(t)
	has(t, d.try(t, 1, "backup", filepath.Join(d.games, "Sealed Box")), "No saves")
}

func TestWrongWords(t *testing.T) {
	d := newDesk(t)
	has(t, d.try(t, 2, "open", d.games), "check", "backup", "undo")
	has(t, d.try(t, 2, "backup"), "check", "backup", "undo")
}

// tree is every file below some folders with its content.
func tree(t *testing.T, dirs ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(name string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			data, err := os.ReadFile(name)
			out[name] = string(data)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func changes(was, is map[string]string) int {
	n := 0
	for name, data := range is {
		if old, ok := was[name]; !ok || old != data {
			n++
		}
	}
	for name := range was {
		if _, ok := is[name]; !ok {
			n++
		}
	}
	return n
}

func TestUnlockThenUndoForEveryKindOfSave(t *testing.T) {
	for title, fresh := range map[string]string{"Tea House": "3 still closed", "Rain Diary": "2 still closed", "Paper Moon": "3 still closed", "Old Harbour": "9 still closed", "Night Bus": "3 still closed", "Glass Garden": "2 still closed", "Last Tram": "3 still closed"} {
		found, files, left := "2 pictures and 1 scene", 1, "1 entry"
		switch title {
		case "Old Harbour":
			found, files = "4 pictures, 2 scenes and 4 numbered marks", 3
		case "Night Bus":
			found, left = "7 marks", ""
		case "Glass Garden":
			found = "3 pictures"
		case "Last Tram":
			found, left = "4 pictures", "2 closed items"
		}
		d := newDesk(t)
		game := filepath.Join(d.games, title)
		all := []string{d.games, filepath.Join(d.games, "..", "Player")}
		was := tree(t, all...)
		has(t, d.try(t, 0, "check", game), found, fresh, left, "Nothing was changed", "unlock")
		if n := changes(was, tree(t, all...)); n != 0 {
			t.Fatalf("%s: a check changed %d files", title, n)
		}
		has(t, d.try(t, 0, "unlock", game), "Backed up", "every byte is right", "The gallery of "+title+" is open", "undo")
		if n := changes(was, tree(t, all...)); n != files {
			t.Errorf("%s: the unlock changed %d files", title, n)
		}
		has(t, d.try(t, 0, "check", game), "all open")
		has(t, d.try(t, 0, "unlock", game), "open already", "Nothing was changed")
		has(t, d.try(t, 0, "undo", game), "exactly as they were")
		if n := changes(was, tree(t, all...)); n != 0 {
			t.Errorf("%s: %d files are different after the undo", title, n)
		}
	}
}

func TestNoUnlockWithoutAGoodReason(t *testing.T) {
	d := newDesk(t)
	tea := filepath.Join(d.games, "Tea House")
	was := tree(t, d.games)
	has(t, d.try(t, 1, "unlock", filepath.Join(d.games, "Star Ferry")), "made with Naninovel")
	d.running = func(string) ([]string, error) { return []string{"teahouse.exe"}, nil }
	has(t, d.try(t, 1, "unlock", tea), "Close the game first")
	d.running = func(string) ([]string, error) { return nil, nil }
	os.WriteFile(d.vault.Dir, []byte("in the way"), 0o644)
	d.try(t, 1, "unlock", tea)
	if n := changes(was, tree(t, d.games)); n != 0 {
		t.Errorf("%d files changed", n)
	}
}

func TestAGameStartedMeanwhile(t *testing.T) {
	d := newDesk(t)
	tea := filepath.Join(d.games, "Tea House")
	looks := 0
	d.running = func(string) ([]string, error) {
		if looks++; looks == 2 {
			return []string{"teahouse.exe"}, nil
		}
		return nil, nil
	}
	was := tree(t, d.games)
	has(t, d.try(t, 1, "unlock", tea), "Close the game first")
	if !maps.Equal(tree(t, d.games), was) {
		t.Error("changed while the game was open")
	}
	d.try(t, 0, "unlock", tea)
	was, looks = tree(t, d.games), 0
	has(t, d.try(t, 1, "undo", tea), "Close the game first")
	if !maps.Equal(tree(t, d.games), was) {
		t.Error("undone while the game was open")
	}
}
