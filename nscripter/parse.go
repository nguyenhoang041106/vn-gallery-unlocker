package nscripter

import (
	"bytes"
	"strconv"
	"strings"
)

// value is a number as far as it is known. from is the number of the kept
// variable it was read from, if it was.
type value struct {
	n     int
	known bool
	from  int
}

// text is a string as far as it is known.
type text struct {
	s     string
	known bool
}

// target is something a command can write to.
type target struct {
	kind  byte // % or $ or ?
	n     int
	index string // of an array
	known bool
}

// reader reads one place of the script after another.
type reader struct {
	src   []byte
	pos   int
	depth int
	bad   bool // what stands here is not understood

	nums, strs map[string]value // aliases; those of strings point into texts
	texts      []string

	num  func(target) value
	str  func(target) text
	seen func(text) // called for every (name)a b
}

func (r *reader) peek() byte {
	if r.pos < len(r.src) {
		return r.src[r.pos]
	}
	return '\n'
}

func (r *reader) space() {
	for r.pos < len(r.src) && (r.src[r.pos] == ' ' || r.src[r.pos] == '\t') {
		r.pos++
	}
}

func (r *reader) take(s string) bool {
	r.space()
	if bytes.HasPrefix(r.src[min(r.pos, len(r.src)):], []byte(s)) {
		r.pos += len(s)
		return true
	}
	return false
}

func letter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c == '_'
}

func digit(c byte) bool { return '0' <= c && c <= '9' }

// word reads a name, in small letters.
func (r *reader) word() string {
	r.space()
	from := r.pos
	for letter(r.peek()) || r.pos > from && digit(r.peek()) {
		r.pos++
	}
	return strings.ToLower(string(r.src[from:r.pos]))
}

// keyword takes one certain word, and leaves any other where it is.
func (r *reader) keyword(want string) bool {
	from := r.pos
	if r.word() == want {
		return true
	}
	r.pos = from
	return false
}

// label reads a name after a star; labels may begin with a digit.
func (r *reader) label() string {
	r.space()
	from := r.pos
	for letter(r.peek()) || digit(r.peek()) {
		r.pos++
	}
	return strings.ToLower(string(r.src[from:r.pos]))
}

// comma moves on to the next thing a command is given, if there is one.
func (r *reader) comma() bool {
	if !r.take(",") {
		return false
	}
	for r.space(); r.pos < len(r.src) && r.src[r.pos] == '\n'; r.space() {
		r.pos++
	}
	return true
}

func (r *reader) fail() value {
	r.bad = true
	return value{}
}

// deeper guards against scripts that open brackets without an end.
func (r *reader) deeper() bool {
	r.depth++
	if r.depth > 50 {
		r.bad = true
	}
	return !r.bad
}

func (r *reader) number() value {
	defer func() { r.depth-- }()
	if !r.deeper() {
		return value{}
	}
	a := r.product()
	for !r.bad {
		if r.take("+") {
			a = calc(a, '+', r.product())
		} else if r.take("-") {
			a = calc(a, '-', r.product())
		} else {
			break
		}
	}
	return a
}

func (r *reader) product() value {
	a := r.single()
	for !r.bad {
		if r.take("*") {
			a = calc(a, '*', r.single())
		} else if r.take("/") {
			a = calc(a, '/', r.single())
		} else if r.keyword("mod") {
			a = calc(a, 'm', r.single())
		} else {
			break
		}
	}
	return a
}

func calc(a value, op byte, b value) value {
	if !a.known || !b.known || (op == '/' || op == 'm') && b.n == 0 {
		return value{}
	}
	x, y := int32(a.n), int32(b.n)
	switch op {
	case '+':
		x += y
	case '-':
		x -= y
	case '*':
		x *= y
	case '/':
		x /= y
	case 'm':
		x %= y
	}
	return value{n: int(x), known: true}
}

func (r *reader) single() value {
	defer func() { r.depth-- }()
	if !r.deeper() {
		return value{}
	}
	r.space()
	switch c := r.peek(); {
	case c == '-':
		r.pos++
		return calc(value{known: true}, '-', r.single())
	case c == '(':
		r.pos++
		v := r.number()
		if !r.take(")") {
			return r.fail()
		}
		return v
	case c == '%' || c == '?':
		return r.num(r.target())
	case digit(c):
		from := r.pos
		for digit(r.peek()) {
			r.pos++
		}
		n, err := strconv.ParseInt(string(r.src[from:r.pos]), 10, 32)
		if err != nil {
			return value{}
		}
		return value{n: int(n), known: true}
	case letter(c):
		if v, ok := r.nums[r.word()]; ok {
			return v
		}
	}
	return r.fail()
}

// target reads a variable without asking for what it holds.
func (r *reader) target() target {
	r.space()
	c := r.peek()
	if c != '%' && c != '$' && c != '?' {
		r.bad = true
		return target{}
	}
	r.pos++
	v := r.single()
	t := target{kind: c, n: v.n, known: v.known}
	if c != '?' {
		return t
	}
	for r.take("[") {
		i := r.number()
		if !r.take("]") {
			r.bad = true
			return t
		}
		t.index += "," + strconv.Itoa(i.n)
		t.known = t.known && i.known
	}
	return t
}

func (r *reader) string() text {
	defer func() { r.depth-- }()
	if !r.deeper() {
		return text{}
	}
	a := r.part()
	for !r.bad && r.take("+") {
		a = join(a, r.part())
	}
	return a
}

func join(a, b text) text {
	if !a.known || !b.known || len(a.s)+len(b.s) > 4096 {
		return text{}
	}
	return text{a.s + b.s, true}
}

func (r *reader) part() text {
	defer func() { r.depth-- }()
	if !r.deeper() {
		return text{}
	}
	r.space()
	switch c := r.peek(); {
	case c == '(':
		// (name)a b is a if the picture was seen, or else b.
		r.pos++
		name := r.string()
		if !r.take(")") {
			r.bad = true
			return text{}
		}
		r.seen(name)
		a := r.part()
		r.part()
		return a
	case c == '"' || c == '`':
		r.pos++
		from := r.pos
		for r.pos < len(r.src) && r.src[r.pos] != c && r.src[r.pos] != '\n' {
			r.pos++
		}
		s := string(r.src[from:r.pos])
		if r.peek() == c {
			r.pos++
		}
		return text{s, true}
	case c == '$':
		return r.str(r.target())
	case c == '*':
		r.pos++
		return text{"*" + r.label(), true}
	case c == '#':
		r.pos = min(r.pos+7, len(r.src))
		return text{}
	case letter(c):
		if v, ok := r.strs[r.word()]; ok {
			return text{r.texts[v.n], true}
		}
	}
	r.bad = true
	return text{}
}

// textual reports whether a string stands here rather than a number.
func (r *reader) textual() bool {
	r.space()
	switch c := r.peek(); {
	case c == '"' || c == '`' || c == '$' || c == '*' || c == '#':
		return true
	case letter(c):
		from := r.pos
		_, ok := r.strs[r.word()]
		r.pos = from
		return ok
	case c == '(':
		// (name)a b, or a number in brackets
		from := r.pos
		for r.peek() == '(' || r.peek() == ' ' {
			r.pos++
		}
		ok := r.peek() != '(' && r.textual()
		r.pos = from
		return ok
	}
	return false
}

// end moves to the end of a command: a colon, a comment or the end of the line.
func (r *reader) end() {
	for r.pos < len(r.src) {
		switch c := r.src[r.pos]; c {
		case ':', '\n', ';':
			return
		case '"', '`':
			for r.pos++; r.pos < len(r.src) && r.src[r.pos] != c && r.src[r.pos] != '\n'; r.pos++ {
			}
			if r.pos < len(r.src) && r.src[r.pos] == '\n' {
				return
			}
		case ',':
			r.comma()
			continue
		}
		r.pos++
	}
}
