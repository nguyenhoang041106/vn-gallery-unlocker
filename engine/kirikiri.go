package engine

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

const xp3 = "XP3\r\n \n\x1a\x8b\x67\x01"

// krName is in the version details of every KiriKiri 2 and KiriKiri Z.
var krName = wide("TVP(KIRIKIRI)")

func isKiriKiri(s System, g *Game) bool {
	for _, name := range withEnding(g.Folder, ".xp3") {
		if start, _ := readStart(filepath.Join(g.Folder, name), len(xp3)); string(start) == xp3 && g.Form == "" {
			g.Form = name
		}
	}
	found := g.Form != ""
	var options [][]string // one list for each program that can be the game
	for _, name := range withEnding(g.Folder, ".exe") {
		data, err := readStart(filepath.Join(g.Folder, name), 64<<20)
		if err != nil {
			continue
		}
		inside := hasXP3(data)
		if !inside && !bytes.Contains(data, krName) {
			continue
		}
		found = true
		if inside && g.Form == "" {
			g.Form = name
		}
		list := krEmbedded(data)
		if text, err := os.ReadFile(filepath.Join(g.Folder, strings.TrimSuffix(name, filepath.Ext(name))+".cf")); err == nil {
			list = append(list, optionLines(text)...)
		}
		options = append(options, list)
	}
	if !found {
		return false
	}
	g.Engine = "KiriKiri"
	for _, dir := range []string{"", "plugin"} {
		if list := withEnding(filepath.Join(g.Folder, dir), ".tpm"); len(list) > 0 {
			g.note("The game brings a start-up plug-in (%s). Such plug-ins are often there to lock the game's files.", strings.Join(list, ", "))
		}
	}
	if len(options) == 0 {
		options = [][]string{nil}
	}
	folder := `$(exepath)\savedata`
	if files, err := krOpen(g.Folder); err == nil {
		if _, named := files.settings(); named != "" {
			folder = named
		}
		files.Close()
	}
	for _, list := range options {
		path := folder
		for _, line := range list {
			if v, ok := strings.CutPrefix(line, "-datapath="); ok {
				path = unquote(v)
			}
		}
		for _, documents := range s.documents() {
			dir, ok := s.krPath(g, path, documents)
			if !ok {
				g.note("The game's save folder is written in a way this tool cannot read.")
				break
			}
			s.saves(g, dir)
		}
	}
	return true
}

func hasXP3(data []byte) bool {
	for at := 16; at+len(xp3) <= len(data); at += 16 {
		if string(data[at:at+len(xp3)]) == xp3 {
			return true
		}
	}
	return false
}

// krPath fills in the names KiriKiri puts in a save folder.
func (s System) krPath(g *Game, path, documents string) (string, bool) {
	saved := s.Env("USERPROFILE")
	if saved != "" {
		saved = filepath.Join(saved, "Saved Games")
	}
	for name, dir := range map[string]string{
		"$(exepath)": g.Folder, "$(personalpath)": documents, "$(appdatapath)": s.Env("APPDATA"),
		"$(vistapath)": s.Env("APPDATA"), "$(savedgamespath)": saved,
	} {
		if strings.Contains(path, name) && dir == "" {
			return "", false
		}
		path = strings.ReplaceAll(path, name, dir)
	}
	path = filepath.FromSlash(strings.ReplaceAll(path, `\`, "/"))
	return path, filepath.IsAbs(path) && utf8.ValidString(path)
}

// krEmbedded reads the options inside the program: an area of its own in
// KiriKiri 2, a text resource in KiriKiri Z.
func krEmbedded(exe []byte) []string {
	mark := []byte("XOPT_EMBED_AREA_")
	for at := 16; at+20 <= len(exe); at += 16 {
		if bytes.Equal(exe[at:at+16], mark) {
			return optionLines(exe[at+20:])
		}
	}
	return optionLines(textResource(exe, 139))
}

func optionLines(text []byte) []string {
	text, _, _ = bytes.Cut(text, []byte{0})
	var out []string
	for _, line := range strings.FieldsFunc(strings.TrimPrefix(string(text), "\ufeff"), func(r rune) bool { return r == '\r' || r == '\n' }) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "-") {
			out = append(out, line)
		}
	}
	return out
}

// unquote takes the quotes and the doubled backslashes off a value.
func unquote(v string) string {
	if len(v) < 2 || v[0] != '"' && v[0] != '\'' || v[len(v)-1] != v[0] {
		return v
	}
	var b strings.Builder
	v = v[1 : len(v)-1]
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) {
			i++
		}
		b.WriteByte(v[i])
	}
	return b.String()
}

func wide(s string) []byte {
	var b []byte
	for _, c := range []byte(s) {
		b = append(b, c, 0)
	}
	return b
}

func readStart(file string, n int) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, int64(n)))
}

// textResource finds the "TEXT" resource with a number in a Windows program,
// in the first language it has. It gives nothing for a file that is broken.
func textResource(exe []byte, id uint32) []byte {
	le := binary.LittleEndian
	u16 := func(at uint32) uint32 {
		if uint64(at)+2 > uint64(len(exe)) {
			return 0
		}
		return uint32(le.Uint16(exe[at:]))
	}
	u32 := func(at uint32) uint32 {
		if uint64(at)+4 > uint64(len(exe)) {
			return 0
		}
		return le.Uint32(exe[at:])
	}
	pe := u32(0x3c)
	if u32(pe) != 0x4550 {
		return nil
	}
	dirs := pe + 24 + 96 // the data directories of a 32-bit program
	if u16(pe+24) == 0x20b {
		dirs += 16
	}
	va := u32(dirs + 2*8)
	var base uint32 // where the resources are in the file
	for i := range u16(pe + 6) {
		at := pe + 24 + u16(pe+20) + i*40
		if start := u32(at + 12); va >= start && va < start+max(u32(at+8), u32(at+16)) {
			base = va - start + u32(at+20)
		}
	}
	if va == 0 || base == 0 {
		return nil
	}
	// child looks in one level of the tree: want is a number, or 0 for the
	// first entry; name is a name to look for instead.
	child := func(at, want uint32, name string) uint32 {
		for i := range u16(at+12) + u16(at+14) {
			key, to := u32(at+16+i*8), u32(at+20+i*8)
			hit := want == 0 && name == "" || name == "" && key == want
			if name != "" && key>>31 == 1 {
				p := base + key&^(1<<31)
				end := min(uint64(p)+2+uint64(u16(p))*2, uint64(len(exe)))
				hit = uint64(p)+2 <= end && slices.Equal(exe[p+2:end], wide(name))
			}
			if hit {
				return base + to&^(1<<31)
			}
		}
		return 0
	}
	at := child(base, 0, "TEXT")
	if at != 0 {
		at = child(at, id, "")
	}
	if at != 0 {
		at = child(at, 0, "")
	}
	if at == 0 {
		return nil
	}
	start, size := uint64(u32(at))-uint64(va)+uint64(base), uint64(u32(at+4))
	if start > uint64(len(exe)) || size > uint64(len(exe))-start {
		return nil
	}
	return exe[start : start+size]
}
