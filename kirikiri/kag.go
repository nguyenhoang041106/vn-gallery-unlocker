package kirikiri

import "strings"

// command is one piece of a KAG script: a tag, a label ("*"), some text ("")
// or a script inside it ("iscript").
type command struct {
	name  string
	attrs []attr
	code  *expr // of an iscript
	at    int   // the same place in every copy of the scan
}

// attr is one attribute of a tag. Its value may be an expression (&), or an
// argument of the macro it stands in (%).
type attr struct {
	name, value string
	kind        byte
}

// script is a file, or what a macro stands for.
type script struct {
	name   string // the file, in small letters
	cmds   []command
	labels map[string]int
	names  []string    // of the labels, in order
	blocks []int       // the block each command stands in
	ends   map[int]int // where the [else], [elsif] or [endif] of each [if] is
}

type kagReader struct {
	macros map[string]*script
	count  int
}

func (r *kagReader) add(s *script, c command) {
	r.count++
	c.at = r.count
	s.cmds = append(s.cmds, c)
}

// read takes a file apart. The macros in it are kept aside.
func (r *kagReader) read(name, text string) *script {
	s := &script{name: name, labels: map[string]int{}}
	into := s
	macro := ""
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimLeft(lines[i], "\t")
		switch {
		case line == "" || line[0] == ';':
			continue
		case line[0] == '*':
			label, _, _ := strings.Cut(line, "|")
			label = strings.TrimRight(label, " \t\r")
			if _, ok := into.labels[label]; !ok && macro == "" {
				into.labels[label] = len(into.cmds)
			}
			r.add(into, command{name: "*", attrs: []attr{{value: label}}})
			continue
		}
		if bare := strings.TrimRight(line, "\\ \t\r"); bare == "[iscript]" || bare == "@iscript" {
			from := i + 1
			for i++; i < len(lines); i++ {
				if end := strings.Trim(lines[i], "\\ \t\r"); end == "[endscript]" || end == "@endscript" {
					break
				}
			}
			r.add(into, command{name: "iscript", code: parseScript(strings.Join(lines[from:min(i, len(lines))], "\n"))})
			continue
		}
		text := false
		for line != "" {
			var c command
			var ok bool
			if line[0] == '@' && !text && len(line) == len(strings.TrimLeft(lines[i], "\t")) {
				c, _, ok = tag(line[1:], 0)
				line = ""
			} else if line[0] == '[' && !strings.HasPrefix(line, "[[") {
				c, line, ok = tag(line[1:], ']')
			} else {
				end := strings.IndexByte(line[1:], '[') + 1
				if strings.HasPrefix(line, "[[") {
					end = 2
				} else if end == 0 {
					end = len(line)
				}
				if !text && strings.Trim(line[:end], " \\\t\r") != "" {
					r.add(into, command{})
					text = true
				}
				line = line[end:]
				continue
			}
			if !ok {
				break
			}
			switch c.name {
			case "macro":
				macro = strings.ToLower(c.get("name"))
				into = &script{name: name, labels: map[string]int{}}
			case "endmacro":
				if macro != "" {
					r.macros[macro] = into
				}
				macro, into = "", s
			default:
				r.add(into, c)
			}
		}
	}
	return s
}

func (c command) get(name string) string {
	for _, a := range c.attrs {
		if a.name == name {
			return a.value
		}
	}
	return ""
}

// tag reads one, up to the bracket that ends it or to the end of the line.
func tag(s string, end byte) (command, string, bool) {
	at := 0
	space := func() {
		for at < len(s) && strings.IndexByte(" \t\r", s[at]) >= 0 {
			at++
		}
	}
	till := func(stop string) string {
		from := at
		for at < len(s) && (s[at] != end || end == 0) && strings.IndexByte(stop, s[at]) < 0 {
			at++
		}
		return strings.ToLower(s[from:at])
	}
	space()
	c := command{name: till(" \t\r")}
	if c.name == "" {
		return c, "", false
	}
	for {
		space()
		if at >= len(s) {
			return c, "", end == 0
		}
		if end != 0 && s[at] == end {
			return c, s[at+1:], true
		}
		a := attr{name: till(" \t\r="), value: "true"}
		space()
		if at < len(s) && s[at] == '=' {
			at++
			space()
			var quote byte
			var val strings.Builder
			sign := func() {
				if a.kind == 0 && val.Len() == 0 && at < len(s) && (s[at] == '&' || s[at] == '%') {
					a.kind = s[at]
					at++
				}
			}
			sign()
			if at < len(s) && (s[at] == '"' || s[at] == '\'') {
				quote = s[at]
				at++
				sign()
			}
			for ; at < len(s); at++ {
				if s[at] == quote && quote != 0 || quote == 0 && (s[at] == end && end != 0 || strings.IndexByte(" \t\r", s[at]) >= 0) {
					break
				}
				if s[at] == '`' && at+1 < len(s) {
					at++
				}
				val.WriteByte(s[at])
			}
			if quote != 0 {
				if at >= len(s) {
					return c, "", false
				}
				at++
			}
			a.value = val.String()
		} else if a.name == "" {
			return c, "", false
		}
		c.attrs = append(c.attrs, a)
	}
}

// finish works out the blocks and where each condition goes on.
func (s *script) finish(first int) int {
	s.blocks, s.ends = make([]int, len(s.cmds)), map[int]int{}
	block := first
	var open []int
	link := func(i int) {
		if len(open) > 0 {
			s.ends[open[len(open)-1]] = i
			open = open[:len(open)-1]
		}
	}
	for i, c := range s.cmds {
		switch c.name {
		case "*":
			block++
			s.names = append(s.names, c.attrs[0].value)
		case "if", "ignore":
			open = append(open, i)
		case "elsif", "else":
			link(i)
			open = append(open, i)
		case "endif", "endignore":
			link(i)
		}
		s.blocks[i] = block
	}
	return block + 1
}
