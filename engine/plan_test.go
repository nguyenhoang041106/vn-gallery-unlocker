package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"vngalleryunlocker/nscripter"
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
	if _, err := m.open(t, "Night Bus").Plan(); !errors.Is(err, ErrNotYet) {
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

func TestPlansTheUnlockOfAnNScripterGame(t *testing.T) {
	m := write(t)
	p := m.plan(t, "Old Harbour")
	if p.Pictures != 4 || p.Scenes != 2 || p.Marks != 4 || p.New != 9 || p.Missing != 1 || p.Unclear != 0 || len(p.Files) != 3 {
		t.Errorf("%+v", p.String())
	}
	if want := "4 pictures, 2 scenes and 4 numbered marks, 1 entry that the game does not hold left out"; p.String() != want {
		t.Error(p)
	}
	do(t, p)
	dir := filepath.Join(m.dir, "Old Harbour")
	for name, want := range map[string]string{
		"gloval.sav":   testgames.Numbers(map[int]int{200: 1, 210: 1, 211: 1, 212: 1, 220: 1}),
		"NScrflog.dat": testgames.Seen("CURSOR0.BMP", "CURSOR1.BMP", `UI\START.BMP`, `UI\SLOW.BMP`, `UI\END.BMP`, `CG\HARBOUR0.BMP`, `UI\FAST.BMP`, `CG\HARBOUR1.BMP`, `CG\HARBOUR2.BMP`, `CG\HARBOUR3.BMP`),
		"NScrllog.dat": testgames.Seen("START", "TITLE", "CHOOSE", "STORY", "FERRY", "STORM"),
	} {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
			t.Errorf("%s: %q", name, got[:min(len(got), 300)])
		}
	}
	if p = m.plan(t, "Old Harbour"); p.New != 0 || len(p.Files) != 0 {
		t.Errorf("after the unlock still %d new", p.New)
	}
}

func TestNScripterGamesWithoutAPlan(t *testing.T) {
	m := write(t)
	dir := filepath.Join(m.dir, "Old Harbour")
	want := func(target error) {
		t.Helper()
		if p, err := m.open(t, "Old Harbour").Plan(); !errors.Is(err, target) {
			t.Error(p, err)
		}
	}
	put := func(name, data string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("gloval.sav", "made up")
	want(nscripter.ErrSave)
	os.Remove(filepath.Join(dir, "gloval.sav"))
	want(ErrNotPlayed)
	put("global.sav", testgames.Numbers(nil))
	if p := m.plan(t, "Old Harbour"); p.New != 9 {
		t.Error(p.New)
	}
	put("NScrllog.dat", "")
	want(nscripter.ErrSave)
	put("arc.nsa", "\x00\x05cut")
	want(nscripter.ErrArchive)
	os.Remove(filepath.Join(dir, "nscript.dat"))
	put("0.txt", "*define\nfilelog\ngame\n*start\ninput $1,\"\",9,0\nif fchk $1 click\nend\n")
	os.Remove(filepath.Join(dir, "arc.nsa"))
	want(ErrCustom)
	put("0.txt", "*define\nfilelog\ngame\n*start\nend\n")
	want(ErrNoGallery)
	if _, err := m.open(t, "Sealed Box").Plan(); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
}

// Every folder in which the game may have saved gets the unlock.
func TestNScripterSavesInTwoPlaces(t *testing.T) {
	m := write(t)
	dir := filepath.Join(m.dir, "Old Harbour")
	os.Mkdir(filepath.Join(dir, "sav"), 0o755)
	for _, name := range []string{"gloval.sav", "NScrflog.dat", "NScrllog.dat"} {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		os.WriteFile(filepath.Join(dir, "sav", name), data, 0o644)
	}
	if p := m.plan(t, "Old Harbour"); p.New != 9 || len(p.Files) != 6 {
		t.Error(p.New, len(p.Files))
	}
	os.Remove(filepath.Join(dir, "sav", "gloval.sav"))
	if p := m.plan(t, "Old Harbour"); p.New != 9 || len(p.Files) != 3 {
		t.Error(p.New, len(p.Files))
	}
	// The same with the marks in the second folder only.
	os.Rename(filepath.Join(dir, "gloval.sav"), filepath.Join(dir, "sav", "gloval.sav"))
	if p := m.plan(t, "Old Harbour"); p.New != 9 || len(p.Files) != 3 {
		t.Error(p.New, len(p.Files))
	}
}

// A gallery that asks for numbers only needs no list of seen pictures.
func TestNScripterGameWithNumbersOnly(t *testing.T) {
	m := write(t)
	dir := filepath.Join(m.dir, "Old Harbour")
	for _, name := range []string{"nscript.dat", "NScrflog.dat", "NScrllog.dat"} {
		os.Remove(filepath.Join(dir, name))
	}
	os.WriteFile(filepath.Join(dir, "0.txt"), []byte("*define\nglobalon\ngame\n*start\nend\n*a\nmov %201,1:mov %202,1:mov %203,1:return\n"+
		"*page\nif %201=1 lsp 1,\"a\",0,0\nif %202=1 lsp 2,\"b\",0,0\nif %203=1 lsp 3,\"c\",0,0\n"), 0o644)
	if p := m.plan(t, "Old Harbour"); p.Marks != 3 || p.New != 3 || len(p.Files) != 1 {
		t.Error(p)
	}
}
