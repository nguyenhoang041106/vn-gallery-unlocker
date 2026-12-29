package tyrano

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"unicode/utf16"
)

// Mark is one entry the engine would write itself once the player has seen
// a picture or a scene.
type Mark struct {
	List  string // cg_view or replay_view
	Name  string
	Value string // in JSON
}

// ErrSave means the save is not as the engine writes it.
var ErrSave = errors.New("the game's save is not in the form Tyrano writes, so nothing was changed")

// Unlock adds the marks that are missing to a packed save with the shared
// variables of a game. It answers the new save and how many it added.
func Unlock(save []uint16, mode string, marks []Mark) ([]uint16, int, error) {
	text, err := open(save, mode)
	if err != nil {
		return nil, 0, err
	}
	out, added, err := addMarks(text, marks)
	if err != nil {
		return nil, 0, err
	}
	packed := escape(out)
	if mode == "webstorage_compress" {
		packed = compress(packed)
	}
	// Read back what the engine will read.
	if again, err := open(packed, mode); err != nil || !slices.Equal(again, out) {
		return nil, 0, fmt.Errorf("the new save could not be read back: %w", ErrSave)
	}
	return packed, added, nil
}

func open(save []uint16, mode string) ([]uint16, error) {
	forms := [][]uint16{save}
	if mode == "webstorage_compress" {
		if plain, ok := decompress(save); ok {
			forms = [][]uint16{plain, save}
		}
	}
	for _, f := range forms {
		text := unescape(f)
		if _, err := members(text); err == nil {
			return text, nil
		}
	}
	return nil, ErrSave
}

const hexDigits = "0123456789ABCDEF"

// escape and unescape are the old functions of that name in JavaScript.
func escape(in []uint16) []uint16 {
	out := make([]uint16, 0, len(in)*2)
	for _, c := range in {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '@', c == '*', c == '_', c == '+', c == '-', c == '.', c == '/':
			out = append(out, c)
		case c < 256:
			out = append(out, '%', uint16(hexDigits[c>>4]), uint16(hexDigits[c&15]))
		default:
			out = append(out, '%', 'u', uint16(hexDigits[c>>12]), uint16(hexDigits[c>>8&15]), uint16(hexDigits[c>>4&15]), uint16(hexDigits[c&15]))
		}
	}
	return out
}

func unescape(in []uint16) []uint16 {
	out := make([]uint16, 0, len(in))
	for i := 0; i < len(in); i++ {
		if in[i] == '%' {
			if i+6 <= len(in) && in[i+1] == 'u' {
				if v, ok := hexValue(in[i+2 : i+6]); ok {
					out = append(out, v)
					i += 5
					continue
				}
			}
			if i+3 <= len(in) {
				if v, ok := hexValue(in[i+1 : i+3]); ok {
					out = append(out, v)
					i += 2
					continue
				}
			}
		}
		out = append(out, in[i])
	}
	return out
}

func hexValue(in []uint16) (v uint16, ok bool) {
	for _, c := range in {
		switch {
		case c >= '0' && c <= '9':
			v = v<<4 | (c - '0')
		case c >= 'a' && c <= 'f':
			v = v<<4 | (c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			v = v<<4 | (c - 'A' + 10)
		default:
			return 0, false
		}
	}
	return v, true
}

// member is one entry of a JSON object: its name, and where its value
// stands in the text. Only what must change is changed: everything else in
// a save stays as it was, letter by letter.
type member struct {
	name     string // as UTF-16 bytes, so that half letters stay different
	from, to int
}

func members(text []uint16) ([]member, error) {
	r := &reader{text: text}
	r.space()
	list, err := r.object(0)
	if r.space(); err == nil && r.at != len(text) {
		err = ErrSave
	}
	return list, err
}

func find(list []member, name []uint16) *member {
	// The last one counts when a name is there twice.
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].name == key(name) {
			return &list[i]
		}
	}
	return nil
}

func key(name []uint16) string {
	b := make([]byte, 0, 2*len(name))
	for _, c := range name {
		b = append(b, byte(c>>8), byte(c))
	}
	return string(b)
}

func addMarks(text []uint16, marks []Mark) ([]uint16, int, error) {
	added := 0
	for _, m := range marks {
		top, err := members(text)
		if err != nil {
			return nil, 0, err
		}
		name := utf16.Encode([]rune(m.Name))
		entry := slices.Concat(quote(m.Name), []uint16{':'}, utf16.Encode([]rune(m.Value)))
		list := find(top, utf16.Encode([]rune(m.List)))
		switch {
		case list == nil:
			text = insert(text, len(top), slices.Concat(quote(m.List), []uint16{':', '{'}, entry, []uint16{'}'}))
		case empty(text[list.from:list.to]):
			text = slices.Concat(text[:list.from], []uint16{'{'}, entry, []uint16{'}'}, text[list.to:])
		default:
			inner := text[list.from:list.to]
			seen, err := members(inner)
			if err != nil {
				return nil, 0, err
			}
			old := find(seen, name)
			if old != nil && !empty(inner[old.from:old.to]) {
				continue
			}
			if old != nil {
				inner = slices.Concat(inner[:old.from], utf16.Encode([]rune(m.Value)), inner[old.to:])
			} else {
				inner = insert(inner, len(seen), entry)
			}
			text = slices.Concat(text[:list.from], inner, text[list.to:])
		}
		added++
	}
	return text, added, nil
}

// empty tells whether JavaScript takes a value as no.
func empty(value []uint16) bool {
	switch string(utf16.Decode(value)) {
	case "null", "false", "0", `""`:
		return true
	}
	return false
}

// insert adds an entry at the end of an object that holds some already.
func insert(object []uint16, holds int, entry []uint16) []uint16 {
	end := len(object) - 1
	for object[end] != '}' {
		end--
	}
	comma := []uint16{','}
	if holds == 0 {
		comma = nil
	}
	return slices.Concat(object[:end], comma, entry, object[end:])
}

func quote(s string) []uint16 {
	b, _ := json.Marshal(s)
	return utf16.Encode([]rune(string(b)))
}

type reader struct {
	text []uint16
	at   int
}

func (r *reader) peek() uint16 {
	if r.at < len(r.text) {
		return r.text[r.at]
	}
	return 0
}

func (r *reader) space() {
	for c := r.peek(); c == ' ' || c == '\t' || c == '\n' || c == '\r'; c = r.peek() {
		r.at++
	}
}

func (r *reader) take(c uint16) bool {
	r.space()
	if r.peek() != c {
		return false
	}
	r.at++
	return true
}

func (r *reader) object(depth int) ([]member, error) {
	if depth > 1000 || !r.take('{') {
		return nil, ErrSave
	}
	var list []member
	if r.take('}') {
		return list, nil
	}
	for {
		r.space()
		name, err := r.str()
		if err != nil || !r.take(':') {
			return nil, ErrSave
		}
		r.space()
		from := r.at
		if err := r.value(depth + 1); err != nil {
			return nil, err
		}
		list = append(list, member{key(name), from, r.at})
		if r.take('}') {
			return list, nil
		}
		if !r.take(',') {
			return nil, ErrSave
		}
	}
}

func (r *reader) value(depth int) error {
	switch c := r.peek(); {
	case c == '{':
		_, err := r.object(depth)
		return err
	case c == '[':
		if depth > 1000 {
			return ErrSave
		}
		r.at++
		if r.take(']') {
			return nil
		}
		for {
			r.space()
			if err := r.value(depth + 1); err != nil {
				return err
			}
			if r.take(']') {
				return nil
			}
			if !r.take(',') {
				return ErrSave
			}
		}
	case c == '"':
		_, err := r.str()
		return err
	}
	from := r.at
	for c := r.peek(); c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c == 'E' || c == '+' || c == '-' || c == '.'; c = r.peek() {
		r.at++
	}
	if !json.Valid([]byte(string(utf16.Decode(r.text[from:r.at])))) {
		return ErrSave
	}
	return nil
}

func (r *reader) str() ([]uint16, error) {
	if r.peek() != '"' {
		return nil, ErrSave
	}
	r.at++
	var out []uint16
	for r.at < len(r.text) {
		c := r.text[r.at]
		r.at++
		switch {
		case c == '"':
			return out, nil
		case c < ' ':
			return nil, ErrSave
		case c != '\\':
			out = append(out, c)
			continue
		}
		c = r.peek()
		r.at++
		switch c {
		case '"', '\\', '/':
			out = append(out, c)
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			if r.at+4 > len(r.text) {
				return nil, ErrSave
			}
			v, ok := hexValue(r.text[r.at : r.at+4])
			if !ok {
				return nil, ErrSave
			}
			out = append(out, v)
			r.at += 4
		default:
			return nil, ErrSave
		}
	}
	return nil, ErrSave
}
