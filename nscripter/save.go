// Package nscripter reads the scripts of NScripter and ONScripter games, to
// find out what their galleries ask, and writes the answers into the files
// in which both engines remember what was seen.
package nscripter

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"strconv"
)

// ErrSave means that a save is not written the way the engines write it.
var ErrSave = errors.New("the save is damaged or of a kind this tool does not know")

// code is what the engines mix into every letter of a log.
const code = 0x84

// logName is a name the way the engines compare it.
func logName(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'a' <= c && c <= 'z' {
			b[i] = c - 'a' + 'A'
		} else if c == '/' {
			b[i] = '\\'
		}
	}
	return string(b)
}

// usable reports whether the engines could read a name back: they stop at a
// quote mark and have room for 99 letters.
func usable(name string) bool {
	return name != "" && len(name) < 100 && !bytes.ContainsAny([]byte(name), "\x00\"") && bytes.IndexByte([]byte(name), '"'^code) < 0
}

// AddNames adds names to NScrflog.dat or NScrllog.dat: a count, then every
// name in quote marks. It also tells how many were new.
func AddNames(log []byte, names []string) ([]byte, int, error) {
	head, body, ok := bytes.Cut(log, []byte("\n"))
	count, err := strconv.ParseUint(string(head), 10, 31)
	if !ok || err != nil {
		return nil, 0, ErrSave
	}
	have := map[string]bool{}
	rest := body
	for range count {
		if len(rest) == 0 || rest[0] != '"' {
			return nil, 0, ErrSave
		}
		end := bytes.IndexByte(rest[1:], '"')
		if end < 0 {
			return nil, 0, ErrSave
		}
		name := slices.Clone(rest[1 : end+1])
		for i := range name {
			name[i] ^= code
		}
		have[logName(string(name))] = true
		rest = rest[end+2:]
	}
	if len(rest) > 0 {
		return nil, 0, ErrSave
	}
	added := 0
	body = slices.Clone(body)
	for _, name := range names {
		if name = logName(name); have[name] || !usable(name) {
			continue
		}
		have[name] = true
		added++
		body = append(body, '"')
		for _, c := range []byte(name) {
			body = append(body, c^code)
		}
		body = append(body, '"')
	}
	if added == 0 {
		return log, 0, nil
	}
	return slices.Concat([]byte(strconv.FormatUint(count+uint64(added), 10)+"\n"), body), added, nil
}

// SetFlags sets the numbers of a gallery in gloval.sav, which holds a number
// and a text for every variable that is kept. It also tells how many changed.
func (g *Gallery) SetFlags(save []byte) ([]byte, int, error) {
	var at []int
	for pos := 0; pos < len(save); {
		end := -1
		if pos+4 < len(save) {
			end = bytes.IndexByte(save[pos+4:], 0)
		}
		if end < 0 {
			return nil, 0, ErrSave
		}
		at = append(at, pos)
		pos += 4 + end + 1
	}
	// Some of the engines do not read every way to say where they begin.
	border := -1
	for _, b := range []int{usual, g.Border} {
		if n := b + len(at); n == lastFlag || n == g.Range {
			border = b
		}
	}
	if border < 0 {
		return nil, 0, ErrSave
	}
	out, changed := slices.Clone(save), 0
	for flag, want := range g.Flags {
		if flag < border || flag-border >= len(at) {
			return nil, 0, ErrSave
		}
		number := out[at[flag-border]:]
		switch int(int32(binary.LittleEndian.Uint32(number))) {
		case want:
		case 0:
			binary.LittleEndian.PutUint32(number, uint32(want))
			changed++
		default: // the game never writes this
			return nil, 0, ErrSave
		}
	}
	return out, changed, nil
}
