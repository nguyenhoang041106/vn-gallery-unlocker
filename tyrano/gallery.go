package tyrano

import (
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Files gives the files of a game, packed or not. Names have / in them.
type Files interface {
	List() ([]string, error)
	Read(name string) ([]byte, error)
}

// Gallery is what the scripts of a game say about its gallery.
type Gallery struct {
	Pictures []Mark
	Scenes   []Mark
	// Missing counts entries whose picture or scene is not in the game.
	Missing int
	// Unclear counts tags with a name that is made up only while playing.
	Unclear int
	// Custom: the gallery tags are there, but the game made something of
	// its own of them.
	Custom bool
}

const scripts = "data/scenario/"

// Where the gallery tags of the engine keep what was seen. A game that
// changed these lines has a gallery of its own.
var (
	showsPicture = regexp.MustCompile(`sf\s*\.\s*cg_view\s*\[\s*mp\s*\.\s*graphic\s*\[\s*0\s*\]\s*\]`)
	marksPicture = regexp.MustCompile(`sf\s*\.\s*cg_view\s*\[\s*mp\s*\.\s*storage\s*\]\s*=[^=]`)
	showsScene   = regexp.MustCompile(`sf\s*\.\s*replay_view\s*\[\s*mp\s*\.\s*name\s*\]`)
	marksScene   = regexp.MustCompile(`sf\s*\.\s*replay_view\s*\[\s*mp\s*\.\s*name\s*\]\s*=\s*\{\s*storage\s*:\s*mp\s*\.\s*storage\s*,\s*target\s*:\s*mp\s*\.\s*target\s*,?\s*\}`)
)

var galleryTags = map[string]*regexp.Regexp{
	"cg_image_button":     showsPicture,
	"cg":                  marksPicture,
	"replay_image_button": showsScene,
	"setreplay":           marksScene,
}

// ErrLarge is for scripts that no real game has.
var ErrLarge = errors.New("they are too large")

const most = 2_000_000 // tags in one game

type scanner struct {
	Gallery
	files   map[string]bool            // every file, in small letters
	labels  map[string]map[string]bool // by script, in small letters
	macros  map[string][]*tag
	known   map[string]bool // gallery tags that work as the engine made them
	counted map[string]bool
	unclear map[*tag]bool
	wanted  []string // scenes with a button
	steps   int
}

// Scan reads all scripts of a game. It keeps only pictures and scenes that
// are in the game's files.
func Scan(files Files) (*Gallery, error) {
	list, err := files.List()
	if err != nil {
		return nil, err
	}
	s := &scanner{files: map[string]bool{}, labels: map[string]map[string]bool{}, macros: map[string][]*tag{},
		known: map[string]bool{}, counted: map[string]bool{}, unclear: map[*tag]bool{}}
	var flow []*tag
	bytes, count := 0, 0
	for _, name := range slices.Sorted(slices.Values(list)) {
		low := strings.ToLower(name)
		s.files[low] = true
		if !strings.HasPrefix(low, scripts) || !strings.HasSuffix(low, ".ks") {
			continue
		}
		text, err := files.Read(name)
		if err != nil {
			return nil, err
		}
		tags := parse(string(text))
		bytes, count = bytes+len(text), count+len(tags)
		if bytes > 256<<20 || count > most {
			return nil, ErrLarge
		}
		flow = append(flow, s.script(low, tags)...)
	}
	for name, how := range galleryTags {
		var code strings.Builder
		for _, t := range s.macros[name] {
			code.WriteString(t.text + "\n")
		}
		s.known[name] = how.MatchString(code.String())
	}
	for _, t := range flow {
		s.run(t, nil, 0)
	}
	for _, name := range s.wanted {
		if !slices.ContainsFunc(s.Scenes, func(m Mark) bool { return m.Name == name }) && len(s.unclear) == 0 {
			s.missing("scene", name)
		}
	}
	s.Unclear = len(s.unclear)
	return &s.Gallery, nil
}

// script takes the labels and macros out and answers the other tags.
func (s *scanner) script(name string, tags []*tag) (flow []*tag) {
	labels := map[string]bool{}
	s.labels[name] = labels
	macro := ""
	for _, t := range tags {
		switch {
		case t.name == "label":
			labels[t.text] = true
		case t.name == "macro":
			macro = t.attr["name"]
		case t.name == "endmacro":
			macro = ""
		case macro != "":
			s.macros[macro] = append(s.macros[macro], t)
		default:
			flow = append(flow, t)
		}
	}
	return flow
}

// run follows a tag, and the game's own macros with the values given to
// them.
func (s *scanner) run(t *tag, given map[string]string, depth int) {
	how, ours := galleryTags[t.name]
	body := s.macros[t.name]
	// The steps are counted for macros that call each other over and over.
	if s.steps++; !ours && (body == nil || depth > 8 || s.steps > 1<<20) {
		return
	}
	attr, clear := values(t, given)
	if !ours {
		for _, inner := range body {
			s.run(inner, attr, depth+1)
		}
		return
	}
	if !s.known[t.name] {
		s.Custom = s.Custom || how != nil
		return
	}
	need := map[string][]string{"cg_image_button": {"graphic"}, "cg": {"storage"}, "replay_image_button": {"name"}, "setreplay": {"name", "storage", "target"}}[t.name]
	for _, n := range need {
		if !clear(n) {
			s.unclear[t] = true
			return
		}
	}
	switch t.name {
	case "cg_image_button":
		pictures := strings.Split(attr["graphic"], ",")
		s.picture(pictures[0], pictures)
	case "cg":
		s.picture(attr["storage"], []string{attr["storage"]})
	case "replay_image_button":
		s.wanted = append(s.wanted, attr["name"])
	case "setreplay":
		s.scene(attr)
	}
}

// values fills in what a macro was given. A name that is unclear is one
// whose value the engine works out while playing.
func values(t *tag, given map[string]string) (map[string]string, func(string) bool) {
	out := map[string]string{}
	bad := map[string]bool{}
	if v, ok := t.attr["*"]; ok && v == "" {
		for name, value := range given {
			out[name] = value
		}
	}
	for _, name := range t.order {
		value := t.attr[name]
		switch {
		case strings.HasPrefix(value, "%"):
			from, other, _ := strings.Cut(value[1:], "|")
			from = strings.TrimSpace(from)
			v, ok := given[from]
			if !ok {
				v = strings.TrimSpace(other)
				ok = given != nil && v != ""
			}
			bad[name] = !ok
			value = v
		case strings.HasPrefix(value, "&"):
			v, ok := given[strings.TrimPrefix(strings.TrimSpace(value[1:]), "mp.")]
			if ok && strings.HasPrefix(strings.TrimSpace(value[1:]), "mp.") {
				value = v
			} else {
				bad[name] = true
			}
		}
		out[name] = value
	}
	// A value that came through a macro can itself be worked out later.
	return out, func(name string) bool {
		return !bad[name] && !strings.HasPrefix(out[name], "&") && !strings.HasPrefix(out[name], "%")
	}
}

func (s *scanner) missing(kind, name string) {
	if !s.counted[kind+"\x00"+name] {
		s.counted[kind+"\x00"+name] = true
		s.Missing++
	}
}

// Pictures of a gallery can stand in any of these.
var pictureFolders = []string{"bgimage", "image", "fgimage", "video", "others"}

func (s *scanner) hasPicture(name string) bool {
	if name = strings.ToLower(strings.TrimSpace(name)); name == "" {
		return false
	}
	return slices.ContainsFunc(pictureFolders, func(folder string) bool {
		return s.files[path.Join("data", folder, name)]
	})
}

func (s *scanner) picture(name string, all []string) {
	for _, p := range all {
		if !s.hasPicture(p) {
			s.missing("picture", strings.Join(all, ","))
			return
		}
	}
	add(&s.Pictures, Mark{List: "cg_view", Name: name, Value: `"on"`})
}

func (s *scanner) scene(attr map[string]string) {
	name, storage, target := attr["name"], attr["storage"], attr["target"]
	labels := s.labels[path.Join(scripts, strings.ToLower(storage))]
	label := strings.TrimSpace(strings.Replace(target, "*", "", 1))
	if name == "" || storage == "" || labels == nil || label != "" && !labels[label] {
		s.missing("scene", name)
		return
	}
	value, _ := json.Marshal(struct {
		Storage string `json:"storage"`
		Target  string `json:"target,omitempty"`
	}{storage, target})
	add(&s.Scenes, Mark{List: "replay_view", Name: name, Value: string(value)})
}

func add(list *[]Mark, m Mark) {
	if !slices.ContainsFunc(*list, func(have Mark) bool { return have.Name == m.Name }) {
		*list = append(*list, m)
	}
}
