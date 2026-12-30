package engine

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"vngalleryunlocker/kirikiri"
	"vngalleryunlocker/names"
)

// krFiles are the files of a game as the engine finds them: by name only,
// and where two have the same name the later one counts.
type krFiles struct {
	read map[string]func() ([]byte, error)
	open []io.Closer
}

func (f *krFiles) Close() {
	for _, c := range f.open {
		c.Close()
	}
}

func (f *krFiles) get(name string) ([]byte, error) {
	if read := f.read[name]; read != nil {
		return read()
	}
	return nil, os.ErrNotExist
}

func (f *krFiles) archive(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	f.open = append(f.open, file)
	st, err := file.Stat()
	if err != nil {
		return err
	}
	a, err := kirikiri.Open(file, st.Size())
	if err != nil {
		return err
	}
	for _, name := range a.Names() {
		f.read[kirikiri.Base(name)] = func() ([]byte, error) { return a.Read(name) }
	}
	return nil
}

func (f *krFiles) folder(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			f.read[kirikiri.Base(d.Name())] = func() ([]byte, error) { return os.ReadFile(path) }
		}
		return err
	})
}

var krPatch = regexp.MustCompile(`^patch(\d*)\.xp3$`)

// krOpen gathers the files. The engine starts with one source, the first of
// those below that is there; the scripts then add the archives beside it,
// and the patches last.
func krOpen(folder string) (*krFiles, error) {
	f := &krFiles{read: map[string]func() ([]byte, error){}}
	if err := f.gather(folder); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (f *krFiles) gather(folder string) error {
	started := false
	for _, name := range withEnding(folder, ".exe") {
		if data, err := readStart(filepath.Join(folder, name), 64<<20); err != nil || !hasXP3(data) {
			continue
		}
		if err := f.archive(filepath.Join(folder, name)); err != nil && !errors.Is(err, kirikiri.ErrArchive) {
			return err
		}
	}
	started = len(f.read) > 0
	order := func(name string) int {
		name = strings.ToLower(name)
		if name == "data.xp3" {
			return -1
		}
		if m := krPatch.FindStringSubmatch(name); m != nil {
			n, _ := strconv.Atoi(m[1])
			return 1 + n
		}
		return 0
	}
	list := withEnding(folder, ".xp3")
	slices.SortStableFunc(list, func(a, b string) int { return order(a) - order(b) })
	if dir := filepath.Join(folder, "data"); !started && isDir(dir) && (len(list) == 0 || order(list[0]) >= 0) {
		if err := f.folder(dir); err != nil {
			return err
		}
	}
	for _, name := range list {
		if err := f.archive(filepath.Join(folder, name)); err != nil {
			return err
		}
	}
	return nil
}

var (
	krDataName = regexp.MustCompile(`(?m)^[ \t]*;?[ \t]*dataName[ \t]*=[ \t]*(?:"([^"\r\n]+)"|'([^'\r\n]+)')`)
	krLocation = regexp.MustCompile(`(?m)^[ \t]*;?[ \t]*saveDataLocation[ \t]*=[ \t]*(?:System\.(exePath|personalPath|appDataPath)[ \t]*\+[ \t]*)?("[^"\r\n]+"|'[^'\r\n]+')`)
)

// krSettings reads the name of the save and its folder from the settings of
// KAG, which are lines that look like notes.
func (f *krFiles) settings() (name, folder string) {
	name = "data"
	data, err := f.get("config.tjs")
	if err != nil {
		return
	}
	text, err := kirikiri.Script(data)
	if err != nil {
		return
	}
	if m := krDataName.FindStringSubmatch(text); m != nil {
		name = m[1] + m[2]
	}
	if m := krLocation.FindStringSubmatch(text); m != nil {
		base := map[string]string{"personalPath": "$(personalpath)", "appDataPath": "$(appdatapath)"}[m[1]]
		if folder = unquote(m[2]); base == "" {
			base = "$(exepath)"
		}
		if !filepath.IsLocal(filepath.FromSlash(strings.ReplaceAll(folder, `\`, "/"))) {
			return name, ""
		}
		folder = base + `\` + folder
	}
	return
}

func (g *Game) planKiriKiri() (*Plan, error) {
	files, err := krOpen(g.Folder)
	if err != nil {
		return nil, krError(err)
	}
	defer files.Close()
	found, err := kirikiri.Scan(slices.Sorted(maps.Keys(files.read)), files.get)
	if err != nil {
		return nil, krError(err)
	}
	p := &Plan{Word: "mark", Missing: found.Missing, Unclear: found.Unclear, Files: map[string][]byte{}}
	named := func(m kirikiri.Mark) string { return strings.Join(m.Path, " ") }
	pictures, story := keep(p, found.Pictures, names.Paid, named), keep(p, found.Marks, names.Mark, named)
	p.Pictures, p.Marks = len(pictures), len(story)
	marks := slices.Concat(pictures, story)
	if len(marks) == 0 {
		if p.Aside > 0 {
			return nil, ErrAside
		}
		if found.Unclear > 0 {
			return nil, ErrCustom
		}
		return nil, ErrNoGallery
	}
	name, _ := files.settings()
	played := false
	for _, place := range g.Places {
		path, data, err := nsRead(place.Path, []string{name + "su.ksd"})
		if err == nil && path == "" {
			// Only one shared save there: it can be no other game's.
			if list := withEnding(place.Path, "su.ksd"); len(list) == 1 {
				path, data, err = nsRead(place.Path, list)
			}
		}
		if err != nil {
			return nil, err
		}
		if path == "" {
			continue
		}
		text, form, err := kirikiri.Decode(data)
		if err != nil {
			return nil, err
		}
		text, added, err := kirikiri.Set(text, marks)
		if err != nil {
			return nil, err
		}
		played = true
		p.New = max(p.New, added)
		if added > 0 {
			p.Files[path] = kirikiri.Encode(text, form)
		}
	}
	if !played {
		return nil, ErrNotPlayed
	}
	return p, nil
}

func krError(err error) error {
	if errors.Is(err, kirikiri.ErrLocked) || errors.Is(err, kirikiri.ErrCompiled) {
		return ErrLocked
	}
	return err
}
