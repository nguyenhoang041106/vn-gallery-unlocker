package engine

import (
	"archive/zip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Tyrano is what a TyranoScript game says about its saves.
type Tyrano struct {
	ID   string // projectID: the first part of every save's name
	Save string // configSave: file, webstorage or webstorage_compress
	App  string // the name in package.json: the folder of web saves
}

// source reads a game's files, packed or not. Names have / in them.
type source interface {
	List() ([]string, error)
	Read(name string) ([]byte, error)
	Close() error
}

type loose string

func (l loose) Read(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(string(l), filepath.FromSlash(name)))
}
func (loose) Close() error { return nil }

func (l loose) List() (out []string, err error) {
	err = fs.WalkDir(os.DirFS(string(l)), "data", func(name string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			out = append(out, name)
		}
		return err
	})
	return out, err
}

type zipped struct{ *zip.ReadCloser }

func (z zipped) Read(name string) ([]byte, error) {
	f, err := z.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 64<<20))
}

func (z zipped) List() (out []string, err error) {
	for _, f := range z.File {
		if !f.FileInfo().IsDir() {
			out = append(out, f.Name)
		}
	}
	return out, nil
}

// asar is Electron's archive: sizes, a list in JSON, then the files.
type asar struct {
	*os.File
	files map[string]asarEntry
	start int64
}

type asarEntry struct {
	Files    map[string]asarEntry
	Size     int64
	Offset   string
	Unpacked bool
}

func openAsar(name string) (*asar, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	a := &asar{File: f}
	var head [16]byte
	if _, err = io.ReadFull(f, head[:]); err == nil {
		n := binary.LittleEndian.Uint32(head[12:])
		if binary.LittleEndian.Uint32(head[:]) != 4 || n > 256<<20 {
			err = errors.New("not an asar archive")
		} else {
			root := asarEntry{}
			err = json.NewDecoder(io.LimitReader(f, int64(n))).Decode(&root)
			a.files = root.Files
			a.start = 8 + int64(binary.LittleEndian.Uint32(head[4:]))
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return a, nil
}

func (a *asar) Read(name string) ([]byte, error) {
	at, parts := a.files, strings.Split(name, "/")
	for _, p := range parts[:len(parts)-1] {
		at = at[p].Files
	}
	e, ok := at[parts[len(parts)-1]]
	if !ok || e.Files != nil {
		return nil, fs.ErrNotExist
	}
	if e.Unpacked {
		return loose(a.Name() + ".unpacked").Read(name)
	}
	off, err := strconv.ParseInt(e.Offset, 10, 64)
	if err != nil || e.Size < 0 || e.Size > 64<<20 {
		return nil, errors.New("bad entry in the asar archive")
	}
	return io.ReadAll(io.NewSectionReader(a, a.start+off, e.Size))
}

func (a *asar) List() (out []string, err error) {
	var walk func(string, map[string]asarEntry)
	walk = func(dir string, files map[string]asarEntry) {
		for name, e := range files {
			if e.Files != nil {
				walk(dir+name+"/", e.Files)
			} else {
				out = append(out, dir+name)
			}
		}
	}
	walk("", a.files)
	return out, nil
}

const tyranoConfig = "data/system/Config.tjs"

// tyranoSource finds the game's files in every way they are shipped.
func tyranoSource(dir string) (source, string) {
	for _, form := range []string{"", "resources/app", "package.nw", "www"} {
		d := filepath.Join(dir, filepath.FromSlash(form))
		if isFile(d, filepath.FromSlash(tyranoConfig)) && isDir(d, "tyrano") {
			return loose(d), form
		}
	}
	if a, err := openAsar(filepath.Join(dir, "resources", "app.asar")); err == nil {
		if _, err := a.Read(tyranoConfig); err == nil {
			return a, "resources/app.asar"
		}
		a.Close()
	}
	// NW.js games: a zip of its own, or a zip behind the program.
	for _, name := range append(withEnding(dir, ".nw"), withEnding(dir, ".exe")...) {
		z, err := zip.OpenReader(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if _, err := z.Open(tyranoConfig); err == nil {
			return zipped{z}, name
		}
		z.Close()
	}
	return nil, ""
}

func isTyrano(s System, g *Game) bool {
	src, form := tyranoSource(g.Folder)
	if src == nil {
		return false
	}
	defer src.Close()
	text, err := src.Read(tyranoConfig)
	if err != nil {
		return false
	}
	config := tyranoSettings(string(text))
	g.Engine, g.Form = "TyranoScript", form
	if t := config["System.title"]; t != "" {
		g.Name = t
	}
	t := &Tyrano{ID: config["projectID"], Save: config["configSave"]}
	g.Tyrano = t
	var pack struct{ Name, ProductName string }
	if data, err := src.Read("package.json"); err == nil {
		json.Unmarshal(data, &pack)
	}
	t.App = pack.Name
	if pack.ProductName != "" {
		t.App = pack.ProductName
	}
	if t.Save == "file" {
		if !plain(t.ID) {
			g.note("The game's save name is not usable.")
			return true
		}
		s.saves(g, g.Folder, literal(t.ID)+"_*.sav")
		return true
	}
	if len(withEnding(g.Folder, ".exe")) == 0 {
		g.note("This copy is played in a web browser, so its saves are inside the browser and not reachable from here.")
		return true
	}
	for _, name := range []string{pack.ProductName, pack.Name} {
		if !plain(name) {
			continue
		}
		for _, env := range []string{"APPDATA", "LOCALAPPDATA"} {
			if s.Env(env) == "" {
				continue
			}
			for _, sub := range []string{"Local Storage", "User Data/Default/Local Storage", "Default/Local Storage"} {
				s.saves(g, filepath.Join(s.Env(env), name, filepath.FromSlash(sub)))
			}
		}
	}
	return true
}

// tyranoSettings reads Config.tjs the way the engine does: only lines that
// start with a semicolon count.
func tyranoSettings(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, ";") {
			continue
		}
		line, _, _ = strings.Cut(line, "//")
		line = strings.NewReplacer(";", "", `"`, "").Replace(line)
		parts := strings.Split(line, "=")
		if len(parts) > 1 {
			out[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
		}
	}
	return out
}

// literal makes a name match only itself in a pattern.
func literal(name string) string {
	if ok, err := path.Match(name, name); ok && err == nil && !strings.ContainsAny(name, `*?`) {
		return name
	}
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(name)
}
