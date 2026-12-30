package tyrano

import "strings"

// tag is one tag of a script. Text has the name "text", a label "label".
type tag struct {
	name  string
	attr  map[string]string
	order []string // the attributes as they came
	text  string
}

func (t *tag) set(name, value string) {
	if _, ok := t.attr[name]; !ok {
		t.order = append(t.order, name)
	}
	t.attr[name] = value
}

// parse splits a script the way the engine's own parser does, with its
// habits: a comment mark counts only at the start of a line, and a block
// comment only on lines of its own.
//
// It stops at a number of tags that no game comes near: a small packed file
// can hold a script that would fill the memory.
func parse(text string) []*tag {
	var out []*tag
	comment, code := false, false
	add := func(s string) {
		t := parseTag(s)
		switch t.name {
		case "iscript":
			code = true
		case "endscript":
			code = false
		}
		out = append(out, t)
	}
	for line := range strings.SplitSeq(strings.TrimPrefix(text, "\ufeff"), "\n") {
		if len(out) > most {
			break
		}
		line = strings.TrimSpace(line)
		if strings.Contains(line, "endscript") {
			code = false
		}
		switch {
		case comment && line == "*/":
			comment = false
		case line == "/*":
			comment = true
		case comment, line == "", line[0] == ';', line[0] == '#':
		case line[0] == '*':
			label, _, _ := strings.Cut(line[1:], "|")
			out = append(out, &tag{name: "label", text: strings.TrimSpace(label)})
		case line[0] == '@':
			add(line[1:])
		default:
			line = strings.TrimPrefix(line, "_")
			var plain, inside strings.Builder
			flush := func() {
				if plain.Len() > 0 {
					out = append(out, &tag{name: "text", text: plain.String()})
					plain.Reset()
				}
			}
			depth, quoted, skip := 0, byte(0), false
			for i := 0; i < len(line) && len(out) <= most; i++ {
				c := line[i]
				switch {
				case code:
					plain.WriteByte(c)
				case depth > 0:
					switch {
					case c == ']' && quoted == 0:
						if depth--; depth == 0 {
							add(inside.String())
							inside.Reset()
							continue
						}
					case c == '[' && quoted == 0:
						depth++
					case c == '"' || c == '\'' || c == '`':
						if quoted == c {
							quoted = 0
						} else if quoted == 0 {
							quoted = c
						}
					}
					inside.WriteByte(c)
				case skip:
					plain.WriteByte(c)
					skip = false
				case c == '[':
					depth = 1
					flush()
				case c == '\\':
					skip = true
				default:
					plain.WriteByte(c)
				}
			}
			if inside.Len() > 0 {
				add(strings.TrimSuffix(inside.String(), "]"))
			}
			flush()
		}
	}
	return out
}

func parseTag(s string) *tag {
	t := &tag{attr: map[string]string{}}
	s = strings.TrimLeft(s, " ")
	t.name, s, _ = strings.Cut(s, " ")
	for {
		s = strings.TrimLeft(s, " ")
		if s == "" {
			return t
		}
		n := strings.IndexAny(s, " =")
		if n < 0 {
			// The engine keeps a last name without a value as empty.
			t.set(s, "")
			return t
		}
		name := s[:n]
		s = strings.TrimLeft(s[n:], " ")
		if !strings.HasPrefix(s, "=") {
			t.set(name, "")
			continue
		}
		s = strings.TrimLeft(s[1:], " ")
		end := byte(' ')
		if s != "" && (s[0] == '"' || s[0] == '\'' || s[0] == '`') {
			end = s[0]
			s = s[1:]
		}
		var value strings.Builder
		escaped := false
		i := 0
		for ; i < len(s); i++ {
			c := s[i]
			if c == end && !escaped {
				i++
				break
			}
			if c == '\\' && !escaped {
				escaped = true
				continue
			}
			if c == end {
				escaped = false
			}
			value.WriteByte(c)
		}
		s = s[i:]
		v := strings.TrimSpace(value.String())
		if v == "undefined" {
			v = ""
		}
		t.set(name, v)
	}
}
