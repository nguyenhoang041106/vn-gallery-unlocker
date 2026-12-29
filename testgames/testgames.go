// Package testgames writes small made-up games, each laid out like a real
// one of its engine, with made-up saves of a made-up player. They hold no
// engine and no real game, so they cannot be played.
package testgames

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/binary"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Player is the made-up user folder. Env answers like Windows would.
type Player struct{ Home string }

func (p Player) Env(name string) string {
	switch name {
	case "USERPROFILE", "HOME":
		return p.Home
	case "APPDATA":
		return filepath.Join(p.Home, "AppData", "Roaming")
	case "LOCALAPPDATA":
		return filepath.Join(p.Home, "AppData", "Local")
	case "ProgramData":
		return filepath.Join(p.Home, "ProgramData")
	}
	return ""
}

// Game is one made-up game: how it is written, and what should be found.
type Game struct {
	Title  string // the folder name
	Engine string // as the tool should call it
	Saves  bool   // whether the player has saves
	Write  func(dir string, p Player) error
}

type files map[string]string

func (f files) write(dir string) error {
	for name, text := range f {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (f files) under(dir string) files {
	out := files{}
	for name, text := range f {
		out[dir+"/"+name] = text
	}
	return out
}

func join(all ...files) files {
	out := files{}
	for _, f := range all {
		for name, text := range f {
			out[name] = text
		}
	}
	return out
}

// Tyrano gives the files of a TyranoScript game.
func Tyrano(id, title, saveMode string) map[string]string {
	pack, _ := json.Marshal(map[string]any{"name": id + "-app", "main": "main.js", "window": map[string]any{"title": title}})
	return files{
		"index.html":                       "<html></html>",
		"package.json":                     string(pack),
		"tyrano/libs.js":                   "// made up",
		"tyrano/tyrano.js":                 "// made up",
		"tyrano/plugins/kag/kag.js":        "// made up",
		"data/scenario/first.ks":           "*start\n[jump storage=title.ks]\n",
		"data/system/Config.tjs":           "\ufeff;System.title = \"" + title + "\"; // the title\r\n;projectID = " + id + ";\r\n;game_version = 1.2;\r\n;configSave = " + saveMode + ";\r\n",
		"data/bgimage/room.jpg":            "picture",
		"data/bgimage/sea.jpg":             "picture",
		"data/bgimage/sunset.jpg":          "picture",
		"data/scenario/tyrano.ks":          galleryTags,
		"data/scenario/cg.ks":              "[cg_image_button graphic=\"room.jpg,sea.jpg\" no_graphic=\"no.png\"]\n[cg_image_button graphic=\"sunset.jpg\"]\n[cg_image_button graphic=\"lost.jpg\"]\n",
		"data/scenario/replay.ks":          "[replay_image_button name=\"tea\" graphic=\"room.jpg\"]\n",
		"data/scenario/scene1.ks":          "*start\n[cg storage=\"room.jpg\"]\n*tea|Tea time\n[setreplay name=\"tea\" storage=\"scene1.ks\" target=\"*tea\"]\nTea is ready.[l]\n[endreplay]\n",
		"data/scenario/system/_preview.ks": "",
	}
}

func tyranoSaves(id string) files {
	return files{id + "_sf.sav": "%7B%22cg_view%22%3A%7B%7D%7D", id + "_tyrano_data.sav": "%7B%22data%22%3A%5B%5D%7D"}
}

// Written after the engine's own gallery tags, in fewer words.
const galleryTags = `[macro name="cg_image_button"]
[iscript]
mp.graphic = mp.graphic.split(',');
tf.is_cg_open = false;
if(sf.cg_view[mp.graphic[0]]){ tf.is_cg_open = true; }
[endscript]
[endmacro]
[macro name="cg"]
[iscript]
sf.cg_view[mp.storage] = "on";
[endscript]
[endmacro]
[macro name="replay_image_button"]
[iscript]
tf.is_replay_open = false;
if(sf.replay_view[mp.name]){ tf.is_replay_open = true; }
[endscript]
[endmacro]
[macro name="setreplay"]
[iscript]
sf.replay_view[mp.name] = {storage:mp.storage, target:mp.target};
[endscript]
[endmacro]
[return]
`

// The folders in web are browser storages with made-up saves in them,
// written by a real browser: rain by a page out of a file, moon by a page
// under an address of its own.
//
//go:embed web
var web embed.FS

// Web gives the browser storage of a made-up game.
func Web(name string) map[string]string {
	out := files{"LOCK": "", "LOG": "made up"}
	list, err := web.ReadDir(path.Join("web", name))
	if err != nil {
		panic(err)
	}
	for _, e := range list {
		data, err := web.ReadFile(path.Join("web", name, e.Name()))
		if err != nil {
			panic(err)
		}
		out[e.Name()] = string(data)
	}
	return out
}

// Asar packs files the way Electron does.
func Asar(list map[string]string) []byte {
	root := map[string]any{}
	var body bytes.Buffer
	for name, text := range list {
		at := root
		parts := strings.Split(name, "/")
		for _, dir := range parts[:len(parts)-1] {
			f, _ := at["files"].(map[string]any)
			if f == nil {
				f = map[string]any{}
				at["files"] = f
			}
			next, _ := f[dir].(map[string]any)
			if next == nil {
				next = map[string]any{}
				f[dir] = next
			}
			at = next
		}
		f, _ := at["files"].(map[string]any)
		if f == nil {
			f = map[string]any{}
			at["files"] = f
		}
		f[parts[len(parts)-1]] = map[string]any{"size": len(text), "offset": itoa(body.Len())}
		body.WriteString(text)
	}
	head, _ := json.Marshal(root)
	n := len(head)
	for len(head)%4 != 0 {
		head = append(head, 0)
	}
	out := binary.LittleEndian.AppendUint32(nil, 4)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(head)+8))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(head)+4))
	out = binary.LittleEndian.AppendUint32(out, uint32(n))
	return append(append(out, head...), body.Bytes()...)
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// Zip packs files, also as they are when put behind a program.
func Zip(list map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range list {
		w, _ := z.Create(name)
		w.Write([]byte(text))
	}
	z.Close()
	return b.Bytes()
}

// NScript hides a script the way nscript.dat does.
func NScript(text string) string {
	b := []byte(text)
	for i := range b {
		b[i] ^= 0x84
	}
	return string(b)
}

const XP3 = "XP3\r\n \n\x1a\x8b\x67\x01"

// KiriKiri2 makes a stand-in for a KiriKiri 2 program with options in it.
func KiriKiri2(options string) string {
	b := make([]byte, 600<<10)
	copy(b, "MZ")
	copy(b[0x1000:], Wide("TVP(KIRIKIRI) 2 core / Scripting Platform for Win32"))
	area := append([]byte("XOPT_EMBED_AREA_\x00\x10\x00\x00"), options...)
	copy(b[560<<10:], area)
	return string(b)
}

// KiriKiriZ makes a stand-in for a KiriKiri Z program with options in it.
func KiriKiriZ(options string) string {
	const va, at = 0x1000, 0x400
	le := binary.LittleEndian
	b := make([]byte, 0x2000)
	copy(b, "MZ")
	le.PutUint32(b[0x3c:], 0x80)
	copy(b[0x80:], "PE\x00\x00")
	h := b[0x84:]
	le.PutUint16(h[0:], 0x14c)
	le.PutUint16(h[2:], 1)    // sections
	le.PutUint16(h[16:], 224) // optional header
	o := h[20:]
	le.PutUint16(o[0:], 0x10b)
	le.PutUint32(o[92:], 16) // directories
	le.PutUint32(o[96+2*8:], va)
	le.PutUint32(o[96+2*8+4:], 0x1000)
	s := o[224:]
	copy(s, ".rsrc")
	le.PutUint32(s[8:], 0x1000)
	le.PutUint32(s[12:], va)
	le.PutUint32(s[16:], 0x1000)
	le.PutUint32(s[20:], at)
	r := b[at:]
	// type "TEXT" > id 139 > language > data
	le.PutUint16(r[12:], 1)
	le.PutUint32(r[16:], 0x80000000|0x100)
	le.PutUint32(r[20:], 0x80000000|0x20)
	le.PutUint16(r[0x20+14:], 1)
	le.PutUint32(r[0x20+16:], 139)
	le.PutUint32(r[0x20+20:], 0x80000000|0x40)
	le.PutUint16(r[0x40+14:], 1)
	le.PutUint32(r[0x40+16:], 1041)
	le.PutUint32(r[0x40+20:], 0x60)
	le.PutUint32(r[0x60:], va+0x200)
	le.PutUint32(r[0x64:], uint32(len(options)))
	le.PutUint16(r[0x100:], 4)
	copy(r[0x102:], Wide("TEXT"))
	copy(r[0x200:], options)
	copy(r[0x800:], Wide("TVP(KIRIKIRI) Z core / Scripting Platform for Win32"))
	return string(b)
}

// Wide writes plain letters as UTF-16.
func Wide(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		b.WriteByte(c)
		b.WriteByte(0)
	}
	return b.String()
}

const script = ";mode640\r\n*define\r\nglobalon\r\ngame\r\n*start\r\nbg \"cg\\a.jpg\",1\r\nend\r\n"

var nsSaves = files{"gloval.sav": "made up", "envdata": "made up", "save1.dat": "made up", "NScrflog.dat": "made up"}

// Games lists every made-up game.
func Games() []Game {
	both := func(game files, saves func(p Player, dir string) string, s files) func(string, Player) error {
		return func(dir string, p Player) error {
			if err := game.write(dir); err != nil {
				return err
			}
			if s == nil {
				return nil
			}
			return s.write(saves(p, dir))
		}
	}
	here := func(p Player, dir string) string { return dir }
	at := func(env, sub string) func(Player, string) string {
		return func(p Player, _ string) string { return filepath.Join(p.Env(env), filepath.FromSlash(sub)) }
	}
	ty := func(id, title, mode string) files { return files(Tyrano(id, title, mode)) }
	return []Game{
		{"Tea House", "TyranoScript", true, both(join(ty("teahouse", "Tea House", "file").under("resources/app"), files{"teahouse.exe": "MZ"}), here, tyranoSaves("teahouse"))},
		{"Rain Diary", "TyranoScript", true, both(files{"rain.exe": "MZ", "resources/app.asar": string(Asar(ty("rain", "Rain Diary", "webstorage_compress")))}, at("APPDATA", "rain-app/Local Storage/leveldb"), Web("rain"))},
		{"Paper Moon", "TyranoScript", true, both(files{"moon.exe": "MZ" + strings.Repeat("\x00", 4096) + string(Zip(ty("moon", "Paper Moon", "webstorage")))}, at("LOCALAPPDATA", "moon-app/User Data/Default/Local Storage/leveldb"), Web("moon"))},
		{"Old Harbour", "NScripter", true, both(files{"harbour.exe": "MZ", "nscript.dat": NScript(script), "arc.nsa": "\x00\x00"}, here, nsSaves)},
		{"Snow Letter", "NScripter", true, both(files{"onscripter-en.exe": "MZ", "0.txt": ";gameid SnowLetter\n*define\nsavedir \"slots\"\nglobalon\ngame\n*start\nend\n"}, at("ProgramData", "SnowLetter"), join(files{"envdata": "made up"}, files{"gloval.sav": "made up", "save1.dat": "made up"}.under("slots")))},
		{"Night Bus", "KiriKiri", true, both(files{"nightbus.exe": KiriKiri2(""), "data.xp3": XP3 + "made up"}, here, files{"datasc.ksd": "%[]", "datasu.ksd": "%[]", "data0.bmp": "BM"}.under("savedata"))},
		{"Glass Garden", "KiriKiri", true, both(files{"garden.exe": KiriKiriZ("; options\r\n-datapath=\"$(personalpath)\\\\GlassGarden\"\r\n"), "data.xp3": XP3 + "made up"}, at("USERPROFILE", "Documents/GlassGarden"), files{"datasu.ksd": "%[]"})},
		{"Star Ferry", "Unity", true, both(files{"Star Ferry.exe": "MZ", "UnityPlayer.dll": "MZ", "Star Ferry_Data/app.info": "Made Up Studio\nStar Ferry", "Star Ferry_Data/globalgamemanagers": "\x00"}, at("USERPROFILE", "AppData/LocalLow/Made Up Studio/Star Ferry"), files{"save.json": "{}"})},
		{"Sealed Box", "NScripter", false, both(files{"box.exe": "MZ", "nscript.___": "\x01\x02"}, nil, nil)},
		{"Harbour Day", "Ren'Py", false, both(files{"harbour.exe": "MZ", "renpy/__init__.py": "", "game/script.rpyc": ""}, nil, nil)},
		{"Mystery Disc", "", false, both(files{"game.exe": "MZ", "data.bin": "?"}, nil, nil)},
	}
}

// WriteAll writes all games and their saves below a folder.
func WriteAll(dir string) (Player, error) {
	p := Player{Home: filepath.Join(dir, "Player")}
	for _, g := range Games() {
		if err := g.Write(filepath.Join(dir, "Games", g.Title), p); err != nil {
			return p, err
		}
	}
	return p, nil
}
