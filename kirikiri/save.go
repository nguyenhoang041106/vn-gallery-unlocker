package kirikiri

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

var (
	ErrSave     = errors.New("the save is damaged or of an unknown kind")
	ErrNotSetUp = errors.New("the game has not set up its gallery list yet: open its gallery or start its story once, close it and try again")
)

// Mark is something the shared save holds once it was seen: the way to it,
// and the value the story gives it, as the save writes it.
type Mark struct {
	Path  []string
	Value string
}

// node is one value of a save and where it stands.
type node struct {
	from, to int
	kind     byte // '%' for a dictionary, '[' for a list, 0 for the rest
	keys     []string
	items    []*node
	indent   string
}

type saveReader struct {
	s  string
	at int
}

// Set puts marks into a save that are not there yet, and leaves everything
// else letter for letter. A mark that has any other value than none is there.
func Set(save string, marks []Mark) (string, int, error) {
	n := 0
	for _, m := range marks {
		r := &saveReader{s: save}
		root := r.value("", 0)
		if root == nil || root.kind != '%' || r.skip() || r.at != len(save) {
			return "", 0, ErrSave
		}
		at := root
		for _, key := range m.Path[:len(m.Path)-1] {
			i := at.find(key)
			if i < 0 || at.items[i].kind == 0 {
				return "", 0, ErrNotSetUp
			}
			at = at.items[i]
		}
		key := m.Path[len(m.Path)-1]
		i := at.find(key)
		if i >= 0 {
			old := at.items[i]
			if old.kind != 0 {
				return "", 0, ErrNotSetUp
			}
			if v := save[old.from:old.to]; v != "0" && v != "void" && v != `""` {
				continue
			}
			save = save[:old.from] + m.Value + save[old.to:]
			n++
			continue
		}
		line := m.Value
		more := 1
		if at.kind == '%' {
			line = `"` + escape(key) + `" => ` + line
		} else {
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index > len(at.items)+10_000 {
				return "", 0, ErrNotSetUp
			}
			more = index - len(at.items) + 1
		}
		eol := "\r\n"
		if !strings.Contains(save, eol) && strings.Contains(save, "\n") {
			eol = "\n"
		}
		// Behind the last item, or behind the opening bracket.
		from := at.to - 1
		for from > at.from && strings.IndexByte(" \t\r\n", save[from-1]) >= 0 {
			from--
		}
		add := ""
		for j := range more {
			if len(at.items) > 0 || j > 0 {
				add += ","
			}
			add += eol + at.indent + " "
			if j == more-1 {
				add += line
			} else {
				add += "void"
			}
		}
		save = save[:from] + add + eol + at.indent + save[at.to-1:]
		n++
	}
	return save, n, nil
}

func (n *node) find(key string) int {
	if n.kind == '%' {
		return slices.Index(n.keys, key)
	}
	if i, err := strconv.Atoi(key); err == nil && i >= 0 && i < len(n.items) {
		return i
	}
	return -1
}

// skip passes what is between the words. It reports a comment without end.
func (r *saveReader) skip() bool {
	for r.at < len(r.s) {
		if strings.IndexByte(" \t\r\n", r.s[r.at]) >= 0 {
			r.at++
		} else if strings.HasPrefix(r.s[r.at:], "/*") {
			end := strings.Index(r.s[r.at+2:], "*/")
			if end < 0 {
				return true
			}
			r.at += end + 4
		} else {
			break
		}
	}
	return false
}

func (r *saveReader) take(word string) bool {
	if r.skip() || !strings.HasPrefix(r.s[r.at:], word) {
		return false
	}
	r.at += len(word)
	return true
}

func (r *saveReader) text() (string, bool) {
	if !r.take(`"`) {
		return "", false
	}
	var out strings.Builder
	for r.at < len(r.s) {
		c := r.s[r.at]
		r.at++
		if c == '"' {
			return out.String(), true
		}
		if c != '\\' || r.at == len(r.s) {
			out.WriteByte(c)
			continue
		}
		c = r.s[r.at]
		r.at++
		switch i := strings.IndexByte("abfnrtv", c); {
		case i >= 0:
			out.WriteByte("\a\b\f\n\r\t\v"[i])
		case c == 'x':
			start := r.at
			for r.at < len(r.s) && r.at < start+4 && strings.IndexByte("0123456789abcdefABCDEF", r.s[r.at]) >= 0 {
				r.at++
			}
			v, _ := strconv.ParseUint(r.s[start:r.at], 16, 32)
			out.WriteRune(rune(v))
		default:
			out.WriteByte(c)
		}
	}
	return "", false
}

func (r *saveReader) value(indent string, depth int) *node {
	if depth > 200 {
		return nil
	}
	if r.skip() {
		return nil
	}
	n := &node{from: r.at, indent: indent}
	boxed := r.take("(const)")
	switch {
	case r.take("%["):
		n.kind = '%'
	case r.take("["):
		n.kind = '['
	case boxed:
		return nil
	case r.take("<%"):
		end := strings.Index(r.s[r.at:], "%>")
		if end < 0 {
			return nil
		}
		r.at += end + 2
	case strings.HasPrefix(r.s[r.at:], `"`):
		if _, ok := r.text(); !ok {
			return nil
		}
	default:
		// A number, void or null.
		for r.at < len(r.s) && strings.IndexByte(" \t\r\n,]", r.s[r.at]) < 0 {
			r.at++
		}
		if n.from == r.at {
			return nil
		}
	}
	for n.kind != 0 && !r.take("]") {
		if len(n.items) > 0 && !r.take(",") {
			return nil
		}
		if n.kind == '%' {
			key, ok := r.text()
			if !ok || !r.take("=>") {
				return nil
			}
			n.keys = append(n.keys, key)
		}
		item := r.value(indent+" ", depth+1)
		if item == nil {
			return nil
		}
		n.items = append(n.items, item)
		if r.skip() || r.at == len(r.s) {
			return nil
		}
	}
	n.to = r.at
	return n
}

// escape writes a name the way the engine writes it into a save.
func escape(s string) string {
	var out strings.Builder
	for _, c := range s {
		if i := strings.IndexRune("\a\b\f\n\r\t\v\\'\"", c); i >= 0 {
			out.WriteByte('\\')
			out.WriteByte(`abfnrtv\'"`[i])
		} else {
			out.WriteRune(c)
		}
	}
	return out.String()
}
