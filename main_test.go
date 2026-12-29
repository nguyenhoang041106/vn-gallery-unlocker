package main

import (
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
		in:      strings.NewReader(""),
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
	has(t, d.try(t, 0, "check", filepath.Join(d.games, "Old Harbour")), "NScripter", "Old Harbour", "4 save files", "Nothing was changed")
	has(t, d.try(t, 0, "check", filepath.Join(d.games, "Sealed Box")), "locked by its maker")
	has(t, d.try(t, 1, "check", filepath.Join(d.games, "Mystery Disc")), "does not look like")
	has(t, d.try(t, 1, "check", d.games), "10 games", "Night Bus")
	os.RemoveAll(filepath.Join(d.games, "Night Bus", "savedata"))
	has(t, d.try(t, 0, "check", filepath.Join(d.games, "Night Bus")), "No saves yet", "savedata", "Start the game once")
	if _, err := os.Stat(d.vault.Dir); err == nil {
		t.Error("a check made a backup folder")
	}
}

func TestAPathAloneIsACheck(t *testing.T) {
	d := newDesk(t)
	d.in = strings.NewReader("\n")
	has(t, d.try(t, 0, filepath.Join(d.games, "Night Bus", "nightbus.exe")), "KiriKiri", "Press Enter")
}

func TestStartedWithNothingAsksForAFolder(t *testing.T) {
	d := newDesk(t)
	d.in = strings.NewReader("\"" + filepath.Join(d.games, "Tea House") + "\"\n\n")
	has(t, d.try(t, 0), "folder of a game", "TyranoScript", "Press Enter")
}

func TestBackupThenUndo(t *testing.T) {
	d := newDesk(t)
	game := filepath.Join(d.games, "Old Harbour")
	save := filepath.Join(game, "gloval.sav")
	has(t, d.try(t, 1, "undo", game), "nothing to undo")
	has(t, d.try(t, 0, "backup", game), "4 save files", "read back and compared")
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
	has(t, d.try(t, 2, "unlock", d.games), "check", "backup", "undo")
	has(t, d.try(t, 2, "backup"), "check", "backup", "undo")
}
