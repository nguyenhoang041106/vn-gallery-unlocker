package engine

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"vngalleryunlocker/leveldb"
	"vngalleryunlocker/testgames"
	"vngalleryunlocker/vault"
)

type made struct {
	dir string
	sys System
	p   testgames.Player
}

func write(t *testing.T) made {
	dir := t.TempDir()
	p, err := testgames.WriteAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	return made{filepath.Join(dir, "Games"), System{GOOS: "windows", Env: p.Env}, p}
}

func (m made) open(t *testing.T, title string) *Game {
	t.Helper()
	g, err := m.sys.Open(filepath.Join(m.dir, title))
	if err != nil {
		t.Fatal(title, ": ", err)
	}
	return g
}

func TestNamesTheEngineOfEveryMadeUpGame(t *testing.T) {
	m := write(t)
	for _, want := range testgames.Games() {
		g, err := m.sys.Open(filepath.Join(m.dir, want.Title))
		if want.Engine == "" {
			if !errors.Is(err, ErrUnknown) {
				t.Errorf("%s: %v %v", want.Title, g, err)
			}
			continue
		}
		if err != nil || g.Engine != want.Engine || g.Name != want.Title || g.Folder != filepath.Join(m.dir, want.Title) {
			t.Errorf("%s: %+v %v", want.Title, g, err)
			continue
		}
		if want.Saves != (len(g.Places) > 0) {
			t.Errorf("%s: saves %v, looked in %v", want.Title, g.Places, g.Looked)
		}
		if len(g.Places) == 0 && g.Protected == "" && g.Engine != "Ren'Py" && len(g.Looked) == 0 {
			t.Errorf("%s: does not say where it looked", want.Title)
		}
	}
}

func TestFindsTheSavesWhereTheEngineKeepsThem(t *testing.T) {
	m := write(t)
	game := func(p ...string) string { return filepath.Join(append([]string{m.dir}, p...)...) }
	home := func(p ...string) string { return filepath.Join(append([]string{m.p.Home}, p...)...) }
	for title, want := range map[string][]vault.Place{
		"Tea House":    {{Path: game("Tea House"), Match: []string{"teahouse_*.sav"}}},
		"Rain Diary":   {{Path: home("AppData", "Roaming", "rain-app", "Local Storage")}},
		"Paper Moon":   {{Path: home("AppData", "Local", "moon-app", "User Data", "Default", "Local Storage")}},
		"Old Harbour":  {{Path: game("Old Harbour"), Match: nsFiles}},
		"Snow Letter":  {{Path: home("ProgramData", "SnowLetter")}},
		"Night Bus":    {{Path: game("Night Bus", "savedata")}},
		"Glass Garden": {{Path: home("Documents", "GlassGarden")}},
		"Last Tram":    {{Path: home("AppData", "LocalLow", "Made Up Studio", "Last Tram")}},
		"Star Ferry":   {{Path: home("AppData", "LocalLow", "Made Up Studio", "Star Ferry")}},
	} {
		if g := m.open(t, title); !reflect.DeepEqual(g.Places, want) {
			t.Errorf("%s: %v\nwant %v\nlooked in %v", title, g.Places, want, g.Looked)
		}
	}
}

func TestSaysWhatItCannotDo(t *testing.T) {
	m := write(t)
	if g := m.open(t, "Sealed Box"); g.Protected == "" {
		t.Error("a protected script is not named")
	}
	if g := m.open(t, "Harbour Day"); !strings.Contains(strings.Join(g.Notes, " "), "Ren'Py Gallery Unlocker") {
		t.Error(g.Notes)
	}
	if g := m.open(t, "Tea House"); g.Protected != "" {
		t.Error(g.Protected)
	}
	os.WriteFile(filepath.Join(m.dir, "Night Bus", "guard.tpm"), nil, 0o644)
	if g := m.open(t, "Night Bus"); !strings.Contains(strings.Join(g.Notes, " "), "guard.tpm") {
		t.Error(g.Notes)
	}
}

func TestReadsTheTyranoSettings(t *testing.T) {
	m := write(t)
	for title, form := range map[string]string{"Tea House": "resources/app", "Rain Diary": "resources/app.asar", "Paper Moon": "moon.exe"} {
		g := m.open(t, title)
		if g.Form != form || g.Tyrano == nil || g.Tyrano.ID == "" {
			t.Errorf("%s: %q %+v", title, g.Form, g.Tyrano)
		}
	}
	if g := m.open(t, "Rain Diary"); *g.Tyrano != (Tyrano{ID: "rain", Save: "webstorage_compress", App: "rain-app"}) {
		t.Errorf("%+v", g.Tyrano)
	}
}

func TestOpensAProgramOrAFolderAbove(t *testing.T) {
	m := write(t)
	want := filepath.Join(m.dir, "Night Bus")
	if g, err := m.sys.Open(filepath.Join(want, "nightbus.exe")); err != nil || g.Folder != want {
		t.Error("the program: ", g, err)
	}
	outer := filepath.Join(t.TempDir(), "Downloaded game")
	os.CopyFS(filepath.Join(outer, "Night Bus v1"), os.DirFS(want))
	if g, err := m.sys.Open(outer); err != nil || filepath.Base(g.Folder) != "Night Bus v1" {
		t.Error("one folder down: ", g, err)
	}
	var several *Several
	if _, err := m.sys.Open(m.dir); !errors.As(err, &several) || len(several.Folders) != len(testgames.Games())-1 {
		t.Error("a folder of games: ", err)
	}
	if _, err := m.sys.Open(filepath.Join(m.dir, "nowhere")); err == nil {
		t.Error("opened nothing")
	}
}

func TestSaveFolderIsNeverAWholeUserFolder(t *testing.T) {
	m := write(t)
	exe := filepath.Join(m.dir, "Night Bus", "nightbus.exe")
	for _, path := range []string{`$(personalpath)`, `$(appdatapath)`, `$(exepath)`, `$(exepath)\..`, `$(personalpath)\..\..`} {
		os.WriteFile(exe+".cf", nil, 0o644)
		os.WriteFile(filepath.Join(m.dir, "Night Bus", "nightbus.cf"), []byte("datapath="+path+"\r\n"), 0o644)
		g := m.open(t, "Night Bus")
		if len(g.Places) != 0 || !strings.Contains(strings.Join(g.Notes, " "), "too wide") {
			t.Errorf("%s: %v %v", path, g.Places, g.Notes)
		}
	}
	// The same with names out of the game that point elsewhere.
	os.WriteFile(filepath.Join(m.dir, "Snow Letter", "0.txt"), []byte(";gameid ..\n*define\ngame\n*start\n"), 0o644)
	if g := m.open(t, "Snow Letter"); len(g.Places) != 0 {
		t.Error(g.Places)
	}
	os.WriteFile(filepath.Join(m.dir, "Star Ferry", "Star Ferry_Data", "app.info"), []byte("..\n.."), 0o644)
	if g := m.open(t, "Star Ferry"); len(g.Places) != 0 {
		t.Error(g.Places)
	}
}

func TestKiriKiriOptionsInOrder(t *testing.T) {
	m := write(t)
	dir := filepath.Join(m.dir, "Glass Garden")
	os.MkdirAll(filepath.Join(dir, "own"), 0o755)
	os.WriteFile(filepath.Join(dir, "garden.cf"), []byte("; mine\ndatapath=$(exepath)\\own\n"), 0o644)
	if g := m.open(t, "Glass Garden"); len(g.Places) != 1 || g.Places[0].Path != filepath.Join(dir, "own") {
		t.Error("the settings file does not win: ", g.Places)
	}
}

func TestONScripterNameFromTheScriptLength(t *testing.T) {
	// abcde, one LF for CR LF, f, and one more LF at the end = 8
	if id := onsID(nsLines([]byte("abcde\r\nf"))); id != "ONScripter-8" {
		t.Error(id)
	}
	for text, want := range map[string]string{
		";mode800\r\n;gameid Snow Letter\r\n*define": "Snow Letter",
		"\n;gameid Late\n":                           "Late",
		"*define\n;gameid Not Read\n":                "ONScripter-1a",
	} {
		if id := onsID(nsLines([]byte(text))); id != want {
			t.Errorf("%q: %q, want %q", text, id, want)
		}
	}
}

func TestGameIDFileWins(t *testing.T) {
	m := write(t)
	dir := filepath.Join(m.dir, "Snow Letter")
	os.WriteFile(filepath.Join(dir, "game.id"), []byte("Other\r\n"), 0o644)
	os.MkdirAll(filepath.Join(m.p.Env("APPDATA"), "Other"), 0o755)
	if g := m.open(t, "Snow Letter"); len(g.Places) != 1 || g.Places[0].Path != filepath.Join(m.p.Env("APPDATA"), "Other") {
		t.Error(g.Places)
	}
}

func TestBrokenFilesAreNoTrouble(t *testing.T) {
	m := write(t)
	for name, data := range map[string]string{
		"Rain Diary/resources/app.asar": "\x04\x00\x00\x00\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff\x7f{",
		"Paper Moon/moon.exe":           "MZ",
	} {
		os.WriteFile(filepath.Join(m.dir, filepath.FromSlash(name)), []byte(data), 0o644)
		if g, err := m.sys.Open(filepath.Join(m.dir, strings.Split(name, "/")[0])); err == nil {
			t.Errorf("%s: %+v", name, g)
		}
	}
	z := testgames.KiriKiriZ("datapath=x")
	for _, n := range []int{0x3e, 0x90, 0x1a0, 0x410, 0x450, 0x468, 0x601} {
		os.WriteFile(filepath.Join(m.dir, "Glass Garden", "garden.exe"), []byte(z[:n]), 0o644)
		m.open(t, "Glass Garden")
	}
}

func TestAnyNumberedTextIsNotAScript(t *testing.T) {
	m := write(t)
	os.WriteFile(filepath.Join(m.dir, "Mystery Disc", "0.txt"), []byte("chapter one"), 0o644)
	if g, err := m.sys.Open(filepath.Join(m.dir, "Mystery Disc")); err == nil {
		t.Error(g.Engine)
	}
}

func TestKiriKiri2OptionsInTheProgram(t *testing.T) {
	m := write(t)
	dir := filepath.Join(m.dir, "Night Bus")
	os.MkdirAll(filepath.Join(m.p.Env("APPDATA"), "Maker", "Bus"), 0o755)
	os.WriteFile(filepath.Join(dir, "nightbus.exe"), []byte(testgames.KiriKiri2("debug=no\r\ndatapath=\"$(appdatapath)\\\\Maker\\\\Bus\"\r\n")), 0o644)
	if g := m.open(t, "Night Bus"); len(g.Places) != 1 || g.Places[0].Path != filepath.Join(m.p.Env("APPDATA"), "Maker", "Bus") {
		t.Error(g.Places, g.Looked)
	}
	// The engine puts the dash before a line itself, and takes the first of
	// two; its settings program writes other letters as numbers.
	os.WriteFile(filepath.Join(dir, "nightbus.cf"), []byte("-datapath=$(exepath)\\no\n;datapath=$(exepath)\\no\ndatapath=$(exepath)\\yes\ndatapath=$(exepath)\\no\n"), 0o644)
	if g := m.open(t, "Night Bus"); len(g.Looked) != 1 || filepath.Base(g.Looked[0]) != "yes" {
		t.Error(g.Looked)
	}
	if got := unquote(`"\x30D0\\x\x3b1!"`); got != `バ\xα!` {
		t.Error(got)
	}
	if got := unquote(`"a\\b\"c"`); got != `a\b"c` {
		t.Error(got)
	}
}

func TestDocumentsInOneDrive(t *testing.T) {
	m := write(t)
	cloud := filepath.Join(m.p.Home, "OneDrive")
	env := m.sys.Env
	m.sys.Env = func(k string) string {
		if k == "OneDrive" {
			return cloud
		}
		return env(k)
	}
	os.MkdirAll(cloud, 0o755)
	os.Rename(filepath.Join(m.p.Home, "Documents"), filepath.Join(cloud, "Documents"))
	if g := m.open(t, "Glass Garden"); len(g.Places) != 1 || g.Places[0].Path != filepath.Join(cloud, "Documents", "GlassGarden") {
		t.Error(g.Places, g.Looked)
	}
	os.WriteFile(filepath.Join(m.dir, "Glass Garden", "garden.cf"), []byte("datapath=$(personalpath)"), 0o644)
	if g := m.open(t, "Glass Garden"); len(g.Places) != 0 {
		t.Error("took all documents: ", g.Places)
	}
}

func TestNScripterSaveFolderInTheGame(t *testing.T) {
	m := write(t)
	dir := filepath.Join(m.dir, "Old Harbour")
	os.WriteFile(filepath.Join(dir, "nscript.dat"), []byte(testgames.NScript("*define\r\nsavedir \"data\\slots\"\r\ngame\r\n*start\r\nsavedir \"no\"\r\n")), 0o644)
	os.MkdirAll(filepath.Join(dir, "data", "slots"), 0o755)
	os.MkdirAll(filepath.Join(dir, "no"), 0o755)
	if g := m.open(t, "Old Harbour"); len(g.Places) != 2 || g.Places[1].Path != filepath.Join(dir, "data", "slots") {
		t.Error(g.Places, g.Looked)
	}
}

func TestSettingsOnTheVeryFirstLine(t *testing.T) {
	if got := tyranoSettings("\ufeff;projectID = a;\n;b"); got["projectID"] != "a" {
		t.Error(got)
	}
}

func TestASaveFolderInsideAnother(t *testing.T) {
	for _, dirs := range [][]string{{"sav", "sav/data"}, {"sav/data", "sav"}, {"sav", "SAV"}} {
		root := t.TempDir()
		g := &Game{Folder: root}
		for _, d := range dirs {
			os.MkdirAll(filepath.Join(root, d), 0o755)
			System{GOOS: "windows", Env: func(string) string { return "" }}.saves(g, filepath.Join(root, d))
		}
		if len(g.Places) != 1 || !strings.EqualFold(g.Places[0].Path, filepath.Join(root, "sav")) {
			t.Error(dirs, g.Places)
		}
	}
}

func TestSavesThatWindowsKeepsApart(t *testing.T) {
	m := write(t)
	g := m.open(t, "Old Harbour")
	apart := filepath.Join(m.p.Env("LOCALAPPDATA"), "VirtualStore", strings.TrimPrefix(g.Folder, filepath.VolumeName(g.Folder)))
	os.MkdirAll(apart, 0o755)
	g = m.open(t, "Old Harbour")
	if !strings.Contains(g.Protected, apart) {
		t.Errorf("%q", g.Protected)
	}
}

func TestTellsOfAnotherGameInTheSameStorage(t *testing.T) {
	m := write(t)
	g := m.open(t, "Rain Diary")
	if p, err := g.Plan(); err != nil || p.Note != "" {
		t.Fatal(p, err)
	}
	dir := filepath.Join(g.Places[0].Path, "leveldb")
	files, _ := storage(dir)
	db, err := leveldb.Open(files)
	if err != nil {
		t.Fatal(err)
	}
	name, log := db.Add([]leveldb.Entry{{Key: "_file://\x00\x01other_sf", Value: []byte("\x01x")}})
	os.WriteFile(filepath.Join(dir, name), log, 0o644)
	if p, err := g.Plan(); err != nil || !strings.Contains(p.Note, "Another game") {
		t.Error(p, err)
	}
}
