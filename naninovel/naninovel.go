// Package naninovel reads and changes the global save of games made with
// Naninovel, an add-on for Unity. The save is a JSON text, usually packed
// with raw deflate. In it stands a list of every item that can be unlocked,
// each with true or false. Pictures of the gallery have names that begin
// with CG/.
package naninovel

import (
	"bytes"
	"compress/flate"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"vngalleryunlocker/names"
)

var (
	ErrLocked = errors.New("the game's shared save is scrambled or damaged, and this tool does not open such saves")
	ErrNoList = errors.New("the game's shared save has no list of gallery items yet")
	ErrForm   = errors.New("the game's shared save is not in the form this tool knows, so it changes nothing")
)

const limit = 64 << 20

// Found says what the list of a save holds.
type Found struct {
	Pictures int // of the gallery
	New      int // of these, how many are still closed
	Paid     int // closed pictures with a name that looks like something paid
	Other    int // closed items that are not called pictures
}

// Unlock opens the closed gallery pictures of a save and leaves every other
// letter as it is.
func Unlock(data []byte, packed bool) ([]byte, Found, error) {
	var f Found
	text := data
	if packed {
		in := bytes.NewReader(data)
		var err error
		if text, err = io.ReadAll(io.LimitReader(flate.NewReader(in), limit+1)); err != nil {
			return nil, f, ErrLocked
		}
		if len(text) > limit {
			return nil, f, ErrForm
		}
		if in.Len() > 0 {
			return nil, f, ErrLocked
		}
	}
	bom := len(text) - len(bytes.TrimPrefix(text, []byte("\ufeff")))
	if !utf8.Valid(text) || !json.Valid(text[bom:]) {
		return nil, f, ErrLocked
	}
	outer, err := values(text[bom:])
	if err != nil {
		return nil, f, ErrForm
	}
	types, states, ok := pairs(outer, "objectJsonMap")
	if !ok {
		return nil, f, ErrForm
	}
	at := -1
	for i, t := range types {
		if name, _ := t.is.(string); strings.HasPrefix(name, "Naninovel.UnlockableManager+GlobalState") {
			if at >= 0 {
				return nil, f, ErrForm
			}
			at = i
		}
	}
	if at < 0 {
		return nil, f, ErrNoList
	}
	inner, isText := states[at].is.(string)
	from := bom + states[at].from + 1
	plain, where := unescape(text[from : bom+states[at].to-1])
	if !isText || string(plain) != inner {
		return nil, f, ErrForm
	}
	list, err := values(plain)
	if err != nil {
		return nil, f, ErrForm
	}
	items, open, ok := pairs(list, "UnlockablesMap")
	if !ok {
		return nil, f, ErrForm
	}
	var out []byte
	done := 0
	for i := range items {
		name, isName := items[i].is.(string)
		seen, isSeen := open[i].is.(bool)
		if !isName || !isSeen {
			return nil, f, ErrForm
		}
		picture := len(name) > 3 && strings.EqualFold(name[:3], "CG/")
		switch {
		case !picture && !seen:
			f.Other++
		case picture && !seen && names.Paid(name[3:]):
			f.Paid++
		case picture:
			f.Pictures++
			if !seen {
				f.New++
				start := from + where[open[i].from]
				out = append(append(out, text[done:start]...), "true"...)
				done = start + len("false")
			}
		}
	}
	if f.New == 0 {
		return data, f, nil
	}
	out = append(out, text[done:]...)
	if packed {
		var b bytes.Buffer
		w, err := flate.NewWriter(&b, flate.DefaultCompression)
		if err != nil {
			return nil, f, err
		}
		w.Write(out)
		w.Close()
		out = b.Bytes()
	}
	return out, f, nil
}

// value is a text, a number, true, false or null of a JSON text and where it
// stands.
type value struct {
	is       any
	from, to int
}

// pairs gives the two lists by which Naninovel writes a table.
func pairs(all map[string]value, table string) (keys, vals []value, ok bool) {
	list := func(name string) (out []value) {
		for {
			v, ok := all[table+"/"+name+"/"+strconv.Itoa(len(out))]
			if !ok {
				return out
			}
			out = append(out, v)
		}
	}
	keys, vals = list("keys"), list("values")
	return keys, vals, all[table].is != nil && len(keys) == len(vals)
}

// values lists everything in a JSON text by its way, such as a/b/0.
func values(text []byte) (map[string]value, error) {
	d := json.NewDecoder(bytes.NewReader(text))
	d.UseNumber()
	out := map[string]value{}
	var walk func(way string) error
	walk = func(way string) error {
		from := int(d.InputOffset())
		tok, err := d.Token()
		if err != nil {
			return err
		}
		for from < len(text) && strings.IndexByte(" \t\r\n:,", text[from]) >= 0 {
			from++
		}
		if _, twice := out[way]; twice {
			return fmt.Errorf("%s stands there twice", way)
		}
		if tok != json.Delim('{') && tok != json.Delim('[') {
			out[way] = value{tok, from, int(d.InputOffset())}
			return nil
		}
		for i := 0; d.More(); i++ {
			name := strconv.Itoa(i)
			if tok == json.Delim('{') {
				key, err := d.Token()
				if err != nil {
					return err
				}
				name = key.(string)
			}
			if err := walk(strings.TrimPrefix(way+"/"+name, "/")); err != nil {
				return err
			}
		}
		out[way] = value{tok, from, 0}
		_, err = d.Token()
		return err
	}
	return out, walk("")
}

// unescape turns the inside of a JSON text value into what it means and
// tells for every byte where it came from.
func unescape(raw []byte) (out []byte, where []int) {
	for i := 0; i < len(raw); {
		from := i
		var piece []byte
		if raw[i] != '\\' || i+1 == len(raw) {
			piece = raw[i : i+1]
			i++
		} else if raw[i+1] == 'u' {
			r := hex(raw, i)
			i += 6
			if utf16.IsSurrogate(r) {
				if both := utf16.DecodeRune(r, hex(raw, i)); both != utf8.RuneError {
					r = both
					i += 6
				}
			}
			piece = utf8.AppendRune(nil, r)
		} else {
			c := raw[i+1]
			if k := strings.IndexByte("bfnrt", c); k >= 0 {
				c = "\b\f\n\r\t"[k]
			}
			piece = []byte{c}
			i += 2
		}
		for range piece {
			where = append(where, from)
		}
		out = append(out, piece...)
	}
	return out, append(where, len(raw))
}

func hex(raw []byte, i int) rune {
	if i+6 > len(raw) || raw[i] != '\\' || raw[i+1] != 'u' {
		return utf8.RuneError
	}
	n, err := strconv.ParseUint(string(raw[i+2:i+6]), 16, 16)
	if err != nil {
		return utf8.RuneError
	}
	return rune(n)
}
