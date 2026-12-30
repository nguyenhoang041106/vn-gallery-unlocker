package engine

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"vngalleryunlocker/kirikiri"
	"vngalleryunlocker/naninovel"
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

func TestAUnityGameWithAGalleryOfItsOwn(t *testing.T) {
	m := write(t)
	for title, want := range map[string]error{"Star Ferry": ErrCustom, "Harbour Day": ErrRenPy} {
		if _, err := m.open(t, title).Plan(); !errors.Is(err, want) {
			t.Error(title, err)
		}
	}
}

func TestPlansTheUnlockOfANaninovelGame(t *testing.T) {
	m := write(t)
	g := m.open(t, "Last Tram")
	p, err := g.Plan()
	if err != nil {
		t.Fatal(err)
	}
	if p.Pictures != 4 || p.New != 3 || p.Aside != 1 || p.Other != 2 || len(p.Files) != 1 ||
		p.String() != "4 pictures, 1 more left alone because of its name (it looks like something paid, a code or an age check), 2 closed items not called pictures left alone" {
		t.Errorf("%+v %v", p, p)
	}
	do(t, p)
	saves := filepath.Join(g.Places[0].Path, "Saves")
	if got, _ := os.ReadFile(filepath.Join(saves, "GlobalSave.nson")); string(got) == testgames.Tram("CG/Stop_1") || len(got) == 0 {
		t.Error("nothing was written")
	}
	if p = m.plan(t, "Last Tram"); p.New != 0 || len(p.Files) != 0 {
		t.Errorf("after the unlock still %d new", p.New)
	}
	// The same save as plain text, one folder deeper.
	os.RemoveAll(saves)
	deep := filepath.Join(saves, "player1", "globalsave.JSON")
	os.MkdirAll(filepath.Dir(deep), 0o755)
	os.WriteFile(deep, []byte(testgames.TramText()), 0o644)
	if p = m.plan(t, "Last Tram"); p.New != 4 || len(p.Files[deep]) == 0 {
		t.Errorf("as text: %+v", p)
	}
}

func TestNaninovelGamesWithoutAPlan(t *testing.T) {
	m := write(t)
	os.Rename(filepath.Join(m.dir, "Last Tram"), filepath.Join(m.dir, "[Last Tram"))
	g := m.open(t, "[Last Tram")
	file := filepath.Join(g.Places[0].Path, "Saves", "GlobalSave.nson")
	only := func(names ...string) string { return testgames.NaniPack(testgames.NaniSave(names, nil)) }
	for text, want := range map[string]error{
		"scrambled": naninovel.ErrLocked, only("Tips/Tram"): ErrCustom, only("CG/Patreon"): ErrAside, only(): ErrNoGallery,
		testgames.NaniPack(`{"objectJsonMap":{"keys":[],"values":[]}}`): ErrNotPlayed,
	} {
		os.WriteFile(file, []byte(text), 0o644)
		if _, err := g.Plan(); !errors.Is(err, want) {
			t.Errorf("%v, want %v", err, want)
		}
	}
	// One save that cannot be read must stop the other from being changed.
	os.WriteFile(filepath.Join(filepath.Dir(file), "GlobalSave.json"), []byte(testgames.TramText()), 0o644)
	os.WriteFile(file, []byte("scrambled"), 0o644)
	if _, err := g.Plan(); !errors.Is(err, naninovel.ErrLocked) {
		t.Error(err)
	}
	// Not played yet. The add-on is known by its file, or by its name in the compiled program.
	os.RemoveAll(filepath.Dir(file))
	if _, err := g.Plan(); !errors.Is(err, ErrNotPlayed) {
		t.Error(err)
	}
	data := filepath.Join(g.Folder, "Last Tram_Data")
	os.RemoveAll(filepath.Join(data, "Managed"))
	if _, err := g.Plan(); !errors.Is(err, ErrCustom) {
		t.Error(err)
	}
	os.MkdirAll(filepath.Join(data, "il2cpp_data", "Metadata"), 0o755)
	os.WriteFile(filepath.Join(data, "il2cpp_data", "Metadata", "global-metadata.dat"), []byte("\x00Elringus.Naninovel.Runtime.dll\x00"), 0o644)
	if _, err := g.Plan(); !errors.Is(err, ErrNotPlayed) {
		t.Error(err)
	}
}

func TestNamesThatLookPaidAreLeftAlone(t *testing.T) {
	m := write(t)
	was := m.plan(t, "Night Bus")
	for i, list := range func() []map[string]string { a, b := testgames.NightBus(); return []map[string]string{a, b} }() {
		other := map[string]string{}
		for name, text := range list {
			other[name] = strings.ReplaceAll(text, "sf.endings.sea", "sf.endings.premiumSea")
		}
		os.WriteFile(filepath.Join(m.dir, "Night Bus", []string{"data.xp3", "patch.xp3"}[i]), []byte(testgames.Pack(other, testgames.XP3Options{})), 0o644)
	}
	if p := m.plan(t, "Night Bus"); p.Marks != was.Marks-1 || p.Aside != 1 {
		t.Errorf("KiriKiri: %+v", p)
	}

	file := filepath.Join(m.dir, "Tea House", "resources", "app", "data", "scenario", "cg.ks")
	page, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	was = m.plan(t, "Tea House")
	images := filepath.Join(filepath.Dir(file), "..", "bgimage")
	list, _ := os.ReadDir(images)
	text := string(page)
	for _, d := range list {
		if name := d.Name(); strings.Contains(text, name) {
			os.Rename(filepath.Join(images, name), filepath.Join(images, "premium_"+name))
			text = strings.ReplaceAll(text, name, "premium_"+name)
			break
		}
	}
	os.WriteFile(file, []byte(text), 0o644)
	if p := m.plan(t, "Tea House"); p.Pictures != was.Pictures-1 || p.Aside != 1 {
		t.Errorf("Tyrano: %+v", p)
	}

	script := filepath.Join(m.dir, "Old Harbour", "nscript.dat")
	old, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	was = m.plan(t, "Old Harbour")
	os.WriteFile(script, []byte(testgames.NScript(strings.ReplaceAll(testgames.NScript(string(old)), "*storm", "*dlc_storm"))), 0o644)
	if p := m.plan(t, "Old Harbour"); p.Scenes != was.Scenes-1 || p.Aside != 1 {
		t.Errorf("NScripter: %+v", p)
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

func TestPlansTheUnlockOfAKiriKiriGame(t *testing.T) {
	m := write(t)
	p := m.plan(t, "Night Bus")
	if p.Marks != 7 || p.New != 3 || p.Missing != 0 || p.Unclear != 0 || len(p.Files) != 1 || p.String() != "7 marks" {
		t.Errorf("%+v", p)
	}
	do(t, p)
	want := testgames.KAGSave(false, "(const) %[",
		` "trail_story_over" => 1,`, ` "seen" => (const) [`, "  1,", "  1,", "  1,", "  1", " ],", ` "speed" => 1,`,
		` "trail_story_hill" => 1,`, ` "trail_story_start" => 1,`, ` "trail_first_title" => 2,`,
		` "endings" => (const) %[`, `  "hill" => 1,`, `  "sea" => 1`, " ],", ` "finished" => 1`, "]")
	if got, _ := os.ReadFile(filepath.Join(m.dir, "Night Bus", "savedata", "datasu.ksd")); string(got) != want {
		t.Errorf("%q", got)
	}
	p = m.plan(t, "Glass Garden")
	if p.Pictures != 3 || p.New != 2 || p.Missing != 1 || len(p.Files) != 1 || p.String() != "3 pictures, 1 entry that the game does not hold left out" {
		t.Errorf("%+v %v", p, p)
	}
	do(t, p)
	for _, title := range []string{"Night Bus", "Glass Garden"} {
		if p = m.plan(t, title); p.New != 0 || len(p.Files) != 0 {
			t.Errorf("%s: after the unlock still %d new", title, p.New)
		}
	}
}

// The same game in every way that such games are given out.
func TestKiriKiriGamesInEveryForm(t *testing.T) {
	data, patch := testgames.NightBus()
	all := maps.Clone(data)
	all["scenario/gallery.ks"] = patch["gallery.ks"]
	scripts := map[string]string{"gallery.ks": patch["gallery.ks"]}
	for name, text := range data {
		if strings.HasPrefix(name, "scenario/") && name != "scenario/gallery.ks" {
			scripts[name] = text
		}
	}
	pack := func(list map[string]string) string { return testgames.Pack(list, testgames.XP3Options{Compress: true}) }
	exe := testgames.KiriKiri2("")
	loose := map[string]string{"nightbus.exe": exe}
	for name, text := range data {
		loose["data/"+name] = text
	}
	loose["data/scenario/gallery.ks"] = patch["gallery.ks"]
	old := map[string]string{"gallery.ks": "*page\n[s]\n"}
	for form, files := range map[string]map[string]string{
		"a folder":            loose,
		"inside the program":  {"nightbus.exe": exe + pack(all)},
		"an old folder left":  {"nightbus.exe": exe + pack(all), "data/gallery.ks": old["gallery.ks"]},
		"data comes first":    {"nightbus.exe": exe, "data.xp3": pack(data), "bgimage.xp3": pack(patch)},
		"an archive for each": {"nightbus.exe": exe, "data.xp3": pack(map[string]string{"startup.tjs": ""}), "scenario.xp3": pack(scripts)},
		"many patches":        {"nightbus.exe": exe, "DATA.XP3": pack(data), "patch.xp3": pack(old), "patch2.xp3": pack(old), "patch10.xp3": pack(patch)},
		"other endings":       {"nightbus.exe": exe, "data.xp3": pack(all), "readme.xp3.txt": "text", "tool.exe": "MZ" + strings.Repeat("\x00", 500)},
	} {
		m := write(t)
		dir := filepath.Join(m.dir, "Night Bus")
		for _, name := range []string{"nightbus.exe", "data.xp3", "patch.xp3"} {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		for name, text := range files {
			file := filepath.Join(dir, filepath.FromSlash(name))
			os.MkdirAll(filepath.Dir(file), 0o755)
			if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if p, err := m.open(t, "Night Bus").Plan(); err != nil || p.Marks != 7 || p.New != 3 {
			t.Errorf("%s: %v %v", form, p, err)
		}
	}
}

func TestKiriKiriGamesWithoutAPlan(t *testing.T) {
	m := write(t)
	dir := filepath.Join(m.dir, "Night Bus")
	data, patch := testgames.NightBus()
	put := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := func(target error) {
		t.Helper()
		if p, err := m.open(t, "Night Bus").Plan(); !errors.Is(err, target) {
			t.Error(p, err, "want", target)
		}
	}
	saved := filepath.Join("savedata", "datasu.ksd")
	put(saved, "%[]")
	want(kirikiri.ErrSave)
	put(saved, testgames.KAGSave(false, "(const) %[", ` "seen" => (const) [`, " ]", "]"))
	want(kirikiri.ErrNotSetUp)
	os.Remove(filepath.Join(dir, saved))
	want(ErrNotPlayed)
	os.RemoveAll(filepath.Join(dir, "savedata"))
	want(ErrNotPlayed)
	os.Remove(filepath.Join(dir, "patch.xp3"))
	want(ErrNoGallery)
	for _, o := range []testgames.XP3Options{{Protected: true}, {Scramble: true}, {Scramble: true, Compress: true}} {
		put("data.xp3", testgames.Pack(data, o))
		want(ErrLocked)
	}
	put("data.xp3", testgames.Pack(map[string]string{"first.ks": "\xfe\xfe\x01\xff\xfea\x00"}, testgames.XP3Options{}))
	want(ErrLocked)
	put("data.xp3", testgames.Pack(patch, testgames.XP3Options{})[:300])
	want(kirikiri.ErrArchive)
	put("data.xp3", testgames.Pack(map[string]string{"first.ks": "*top\n[button graphic=1 cond=\"sf[System.getArgument('-x') + 'a']\"]\n[s]\n"}, testgames.XP3Options{}))
	want(ErrCustom)
}

// The settings of a game can name another folder and other files.
func TestWhereKAGKeepsItsSaves(t *testing.T) {
	data, patch := testgames.NightBus()
	for line, folder := range map[string]string{
		`;saveDataLocation = "slots"; // text`:                          "GAME/slots",
		`;saveDataLocation = System.exePath + "slots";`:                 "GAME/slots",
		"saveDataLocation=System.personalPath+'Bus';":                   "HOME/Documents/Bus",
		`;saveDataLocation = System.appDataPath + "Maker\\Bus";`:        "HOME/AppData/Roaming/Maker/Bus",
		`// ;saveDataLocation = "slots";`:                               "GAME/savedata",
		`;saveDataLocation = "..\\..";`:                                 "GAME/savedata",
		";dataName = \"bus\";\n// ;saveDataLocation = \"\";\n;x = 1;\n": "GAME/savedata",
	} {
		m := write(t)
		dir := filepath.Join(m.dir, "Night Bus")
		all := map[string]string{"gallery.ks": patch["gallery.ks"]}
		for name, text := range data {
			all[name] = text
		}
		delete(all, "scenario/gallery.ks")
		name := "data"
		if strings.Contains(line, "dataName") {
			name = "bus"
			all["system/Config.tjs"] = ""
		}
		all["system/Config.tjs"] += "\r\n" + line + "\r\n"
		os.Remove(filepath.Join(dir, "patch.xp3"))
		os.WriteFile(filepath.Join(dir, "data.xp3"), []byte(testgames.Pack(all, testgames.XP3Options{})), 0o644)
		folder = filepath.FromSlash(strings.NewReplacer("GAME", dir, "HOME", m.p.Home).Replace(folder))
		old := filepath.Join(dir, "savedata", "datasu.ksd")
		save, _ := os.ReadFile(old)
		os.Remove(old)
		os.MkdirAll(folder, 0o755)
		file := filepath.Join(folder, name+"su.ksd")
		os.WriteFile(file, save, 0o644)
		if name == "data" && !strings.HasSuffix(folder, "savedata") {
			os.WriteFile(filepath.Join(dir, "nightbus.cf"), []byte("datapath=$(exepath)\\less"), 0o644)
		}
		os.WriteFile(filepath.Join(folder, "othersu.ksd"), []byte("another game's"), 0o644)
		p, err := m.open(t, "Night Bus").Plan()
		if err != nil || p.New != 3 || len(p.Files[file]) == 0 {
			t.Errorf("%s: %v %v", line, p, err)
		}
	}
}

// With no settings to read, the only shared save that is there is the one.
func TestTheOnlySharedSave(t *testing.T) {
	m := write(t)
	dir := filepath.Join(m.dir, "Night Bus", "savedata")
	if err := os.Rename(filepath.Join(dir, "datasu.ksd"), filepath.Join(dir, "BUSSU.KSD")); err != nil {
		t.Fatal(err)
	}
	if p := m.plan(t, "Night Bus"); p.New != 3 {
		t.Error(p)
	}
	os.WriteFile(filepath.Join(dir, "othersu.ksd"), nil, 0o644)
	if p, err := m.open(t, "Night Bus").Plan(); !errors.Is(err, ErrNotPlayed) {
		t.Error(p, err)
	}
}
