package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"vngalleryunlocker/testgames"
	"vngalleryunlocker/tyrano"
)

func (m made) plan(t *testing.T, title string) *Plan {
	t.Helper()
	p, err := m.open(t, title).Plan()
	if err != nil {
		t.Fatalf("%s: %v", title, err)
	}
	return p
}

// do writes what a plan says.
func do(t *testing.T, p *Plan) {
	t.Helper()
	for name, data := range p.Files {
		if err := os.WriteFile(name, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPlansTheUnlockOfATyranoGame(t *testing.T) {
	m := write(t)
	for title, fresh := range map[string]int{"Tea House": 3, "Rain Diary": 2, "Paper Moon": 3} {
		p := m.plan(t, title)
		if p.Pictures != 2 || p.Scenes != 1 || p.New != fresh || p.Missing != 1 || len(p.Files) != 1 {
			t.Errorf("%s: %d pictures, %d scenes, %d new, %d missing, %d files", title, p.Pictures, p.Scenes, p.New, p.Missing, len(p.Files))
		}
		do(t, p)
		if p = m.plan(t, title); p.New != 0 || len(p.Files) != 0 {
			t.Errorf("%s: after the unlock still %d new", title, p.New)
		}
	}
}

func TestTheFileSaveIsWhatTheEngineWrites(t *testing.T) {
	m := write(t)
	p := m.plan(t, "Tea House")
	for name, data := range p.Files {
		if filepath.Base(name) != "teahouse_sf.sav" {
			t.Error(name)
		}
		want := "%7B%22cg_view%22%3A%7B%22room.jpg%22%3A%22on%22%2C%22sunset.jpg%22%3A%22on%22%7D%2C%22replay_view%22%3A%7B%22tea%22%3A%7B%22storage%22%3A%22scene1.ks%22%2C%22target%22%3A%22*tea%22%7D%7D%7D"
		if string(data) != want {
			t.Errorf("got  %s\nwant %s", data, want)
		}
	}
}

func TestABrowserSaveGetsOneNewFile(t *testing.T) {
	m := write(t)
	for name := range m.plan(t, "Rain Diary").Files {
		if _, err := os.Stat(name); err == nil || filepath.Ext(name) != ".log" || filepath.Base(filepath.Dir(name)) != "leveldb" {
			t.Error(name)
		}
	}
}

func TestNoPlanWithoutASharedSave(t *testing.T) {
	m := write(t)
	g := m.open(t, "Tea House")
	os.Remove(filepath.Join(g.Folder, "teahouse_sf.sav"))
	if _, err := g.Plan(); !errors.Is(err, ErrNotPlayed) {
		t.Error(err)
	}
	g = m.open(t, "Rain Diary")
	g.Tyrano.ID = "storm"
	if _, err := g.Plan(); !errors.Is(err, ErrNotPlayed) {
		t.Error(err)
	}
}

func TestNoPlanForOldBrowserStorage(t *testing.T) {
	m := write(t)
	g := m.open(t, "Rain Diary")
	dir := g.Places[0].Path
	if err := os.RemoveAll(filepath.Join(dir, "leveldb")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file__0.localstorage"), []byte("SQLite format 3\x00"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Plan(); !errors.Is(err, ErrOldStorage) {
		t.Error(err)
	}
}

func TestDamagedSavesGiveNoPlan(t *testing.T) {
	m := write(t)
	g := m.open(t, "Tea House")
	os.WriteFile(filepath.Join(g.Folder, "teahouse_sf.sav"), []byte("%7B%22cut"), 0o644)
	if _, err := g.Plan(); err == nil {
		t.Error("a cut save was taken")
	}
	g = m.open(t, "Paper Moon")
	logs, _ := filepath.Glob(filepath.Join(g.Places[0].Path, "leveldb", "MANIFEST-*"))
	os.WriteFile(logs[0], []byte("x"), 0o644)
	if _, err := g.Plan(); err == nil {
		t.Error("a damaged storage was taken")
	}
}

func TestSaysWhenAGalleryIsNotUnderstood(t *testing.T) {
	m := write(t)
	g := m.open(t, "Tea House")
	file := filepath.Join(g.Folder, "resources", "app", "data", "scenario", "tyrano.ks")
	os.WriteFile(file, []byte(`[macro name=cg][eval exp="f.x=1"][endmacro][macro name=cg_image_button][endmacro]`), 0o644)
	if _, err := g.Plan(); !errors.Is(err, ErrCustom) {
		t.Error(err)
	}
	for _, name := range []string{"cg.ks", "replay.ks", "scene1.ks"} {
		os.WriteFile(filepath.Join(filepath.Dir(file), name), []byte("Hello.[l]"), 0o644)
	}
	if _, err := g.Plan(); !errors.Is(err, ErrNoGallery) {
		t.Error(err)
	}
}

func TestOtherEnginesHaveNoPlanYet(t *testing.T) {
	m := write(t)
	if _, err := m.open(t, "Old Harbour").Plan(); !errors.Is(err, ErrNotYet) {
		t.Error(err)
	}
}

func TestEverySourceListsItsFiles(t *testing.T) {
	want := testgames.Tyrano("x", "X", "file")
	m := write(t)
	for _, title := range []string{"Tea House", "Rain Diary", "Paper Moon"} {
		src, _ := tyranoSource(m.open(t, title).Folder)
		list, err := src.List()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, name := range list {
			if strings.HasPrefix(name, "data/") {
				n++
				if _, ok := want[name]; !ok {
					t.Errorf("%s: %s", title, name)
				}
			}
		}
		for name := range want {
			if strings.HasPrefix(name, "data/") {
				n--
			}
		}
		if n != 0 {
			t.Errorf("%s: %d files off", title, n)
		}
		src.Close()
	}
}

func TestASaveWithBrokenLettersIsLeftAlone(t *testing.T) {
	m := write(t)
	g := m.open(t, "Tea House")
	os.WriteFile(filepath.Join(g.Folder, "teahouse_sf.sav"), []byte("%7B%22a%22%3A%22\xff%22%7D"), 0o644)
	if p, err := g.Plan(); !errors.Is(err, tyrano.ErrSave) {
		t.Errorf("%v %v", p, err)
	}
}

func TestWebTextKeepsEveryLetter(t *testing.T) {
	for text, want := range map[string]int{"plain": 6, "caf\u00e9\u00ff": 6, "\u0100": 3, "ti\u1ebfng Vi\u1ec7t": 21} {
		b := webBytes(utf16.Encode([]rune(text)))
		if back := string(utf16.Decode(webText(b))); back != text || len(b) != want {
			t.Errorf("%q became %q in %d bytes", text, back, len(b))
		}
	}
}
