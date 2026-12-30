package kirikiri

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// expr is a piece of a TJS script: an expression or a statement.
type expr struct {
	op   string
	val  any
	name string
	list []*expr
	text string // what tells one left over expression from another
}

type token struct {
	kind byte // 'n' a value, 'i' a name, 'o' an operator, 0 the end
	text string
	val  any
}

type tjsParser struct {
	s     string
	at    int
	tok   token
	prev  token
	depth int
	bad   bool
}

var operators = []string{">>>=", "<<=", ">>=", ">>>", "===", "!==", "&&=", "||=", "...", "<->",
	"++", "--", "&&", "||", "==", "!=", "<=", ">=", "<<", ">>", "+=", "-=", "*=", "/=", `\=`, "%=", "&=", "|=", "^=", "=>"}

// parseExpr gives nil for what is not one expression.
func parseExpr(s string) *expr {
	p := &tjsParser{s: s}
	p.next()
	e := p.comma()
	for p.is(";") {
		p.next()
	}
	if p.bad || p.tok.kind != 0 {
		return nil
	}
	return e
}

// parseScript gives the statements. After one that is not understood it goes
// on with the next function.
func parseScript(s string) *expr {
	p := &tjsParser{s: s}
	p.next()
	out := &expr{op: "{"}
	for p.tok.kind != 0 {
		e := p.statement()
		if p.bad {
			i := strings.Index(s[p.at:], "\nfunction ")
			if i < 0 {
				break
			}
			p = &tjsParser{s: s, at: p.at + i + 1}
			p.next()
			continue
		}
		out.list = append(out.list, e)
	}
	return out
}

func (p *tjsParser) fail() *expr {
	p.bad, p.tok = true, token{}
	return &expr{op: "?"}
}

func (p *tjsParser) space() {
	for p.at < len(p.s) {
		rest := p.s[p.at:]
		switch {
		case strings.HasPrefix(rest, "//"):
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				end = len(rest)
			}
			p.at += end
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest[2:], "*/")
			if end < 0 {
				p.at = len(p.s)
				return
			}
			p.at += end + 4
		case strings.HasPrefix(rest, "@if"), strings.HasPrefix(rest, "@set"):
			// Notes to the compiler; what they guard is read all the same.
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				end = len(rest)
			}
			p.at += end
		case strings.HasPrefix(rest, "@endif"):
			p.at += 6
		default:
			r, n := utf8.DecodeRuneInString(rest)
			if !unicode.IsSpace(r) && r != 0 {
				return
			}
			p.at += n
		}
	}
}

func letter(r rune) bool { return r == '_' || unicode.IsLetter(r) || r >= 0x80 && r != utf8.RuneError }

func word(s string) string {
	end := strings.IndexFunc(s, func(r rune) bool { return !letter(r) && !unicode.IsDigit(r) })
	if end < 0 {
		return s
	}
	return s[:end]
}

func (p *tjsParser) next() {
	if p.bad {
		return
	}
	p.prev = p.tok
	p.space()
	rest := p.s[p.at:]
	if rest == "" {
		p.tok = token{}
		return
	}
	c := rest[0]
	r, _ := utf8.DecodeRuneInString(rest)
	switch {
	case c == '"' || c == '\'':
		s, n := quoted(rest)
		if n == 0 {
			p.fail()
			return
		}
		p.at += n
		p.tok = token{kind: 'n', val: s}
	case c == '@' && len(rest) > 1 && (rest[1] == '"' || rest[1] == '\''):
		// A string with expressions in it.
		s, n := quoted(rest[1:])
		if n == 0 {
			p.fail()
			return
		}
		p.at += n + 1
		p.tok = token{kind: 'n', val: any(s)}
		if strings.Contains(s, "${") || strings.Contains(s, "&") {
			p.tok.val = nil
		}
	case c >= '0' && c <= '9' || c == '.' && len(rest) > 1 && rest[1] >= '0' && rest[1] <= '9':
		n, v := number(rest)
		if n == 0 {
			p.fail()
			return
		}
		p.at += n
		p.tok = token{kind: 'n', val: v}
	case letter(r):
		w := word(rest)
		p.at += len(w)
		p.tok = token{kind: 'i', text: w}
	case strings.HasPrefix(rest, "<%"):
		end := strings.Index(rest, "%>")
		if end < 0 {
			p.fail()
			return
		}
		p.at += end + 2
		p.tok = token{kind: 'n'}
	case c == '/' && (p.prev.kind == 0 || p.prev.kind == 'o' && p.prev.text != ")" && p.prev.text != "]" || p.prev.text == "return"):
		// A pattern to search with.
		i := 1
		for i < len(rest) && rest[i] != '/' && rest[i] != '\n' {
			if rest[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(rest) || rest[i] != '/' {
			p.fail()
			return
		}
		for i++; i < len(rest) && rest[i] >= 'a' && rest[i] <= 'z'; i++ {
		}
		p.at += i
		p.tok = token{kind: 'n'}
	default:
		for _, op := range operators {
			if strings.HasPrefix(rest, op) {
				p.at += len(op)
				p.tok = token{kind: 'o', text: op}
				return
			}
		}
		p.at++
		p.tok = token{kind: 'o', text: rest[:1]}
	}
}

// quoted reads a string and tells how long it was in the script.
func quoted(s string) (string, int) {
	var out strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == s[0] {
			return out.String(), i + 1
		}
		if c != '\\' || i+1 == len(s) {
			out.WriteByte(c)
			continue
		}
		i++
		c = s[i]
		if j := strings.IndexByte("abfnrtv", c); j >= 0 {
			out.WriteByte("\a\b\f\n\r\t\v"[j])
		} else if c == 'x' || c == 'X' {
			end := i + 1
			for end < len(s) && end < i+5 && strings.IndexByte("0123456789abcdefABCDEF", s[end]) >= 0 {
				end++
			}
			v, _ := strconv.ParseUint(s[i+1:end], 16, 32)
			out.WriteRune(rune(v))
			i = end - 1
		} else {
			out.WriteByte(c)
		}
	}
	return "", 0
}

func number(s string) (int, any) {
	n := 0
	for n < len(s) && (s[n] == '.' || s[n] == '_' || s[n] >= '0' && s[n] <= '9' || s[n]|0x20 >= 'a' && s[n]|0x20 <= 'z' ||
		(s[n] == '-' || s[n] == '+') && (s[n-1]|0x20 == 'e' && !strings.HasPrefix(s, "0x") || s[n-1]|0x20 == 'p')) {
		n++
	}
	if v, err := strconv.ParseInt(s[:n], 0, 64); err == nil {
		return n, v
	}
	if v, err := strconv.ParseInt(strings.TrimLeft(s[:n], "0"), 10, 64); err == nil {
		return n, v
	}
	if v, err := strconv.ParseFloat(s[:n], 64); err == nil {
		return n, v
	}
	return 0, nil
}

func (p *tjsParser) is(text string) bool {
	return p.tok.kind != 'n' && p.tok.kind != 0 && p.tok.text == text
}

func (p *tjsParser) take(text string) bool {
	if !p.is(text) {
		return false
	}
	p.next()
	return true
}

func (p *tjsParser) want(text string) {
	if !p.take(text) {
		p.fail()
	}
}

func (p *tjsParser) name() string {
	w := p.tok.text
	if p.tok.kind != 'i' {
		p.fail()
	}
	p.next()
	return w
}

// --- statements

func (p *tjsParser) statement() *expr {
	if p.depth++; p.depth > 300 {
		return p.fail()
	}
	defer func() { p.depth-- }()
	if p.tok.kind == 'o' && p.tok.text == "{" {
		return p.block()
	}
	if p.take(";") {
		return &expr{op: "{"}
	}
	if p.tok.kind == 'i' {
		switch w := p.tok.text; w {
		case "if":
			p.next()
			p.want("(")
			e := &expr{op: "if", list: []*expr{p.comma()}}
			p.want(")")
			e.list = append(e.list, p.statement())
			if p.take("else") {
				e.list = append(e.list, p.statement())
			}
			return e
		case "while":
			p.next()
			p.want("(")
			c := p.comma()
			p.want(")")
			return &expr{op: "for", list: []*expr{nil, c, nil, p.statement()}}
		case "do":
			p.next()
			body := p.statement()
			p.want("while")
			p.want("(")
			c := p.comma()
			p.want(")")
			p.take(";")
			return &expr{op: "do", list: []*expr{nil, c, nil, body}}
		case "for":
			p.next()
			p.want("(")
			e := &expr{op: "for", list: make([]*expr, 4)}
			if p.is("var") {
				e.list[0] = p.variables()
			} else if !p.is(";") {
				e.list[0] = p.comma()
			}
			p.want(";")
			if !p.is(";") {
				e.list[1] = p.comma()
			}
			p.want(";")
			if !p.is(")") {
				e.list[2] = p.comma()
			}
			p.want(")")
			e.list[3] = p.statement()
			return e
		case "var", "const":
			e := p.variables()
			p.end()
			return e
		case "return":
			p.next()
			e := &expr{op: "return"}
			if !p.is(";") && !p.is("}") {
				e.list = []*expr{p.comma()}
			}
			p.end()
			return e
		case "break", "continue":
			p.next()
			p.end()
			return &expr{op: w}
		case "function":
			f := p.function()
			return &expr{op: "define", name: f.name, list: []*expr{f}}
		case "class", "property":
			for !p.is("{") && !p.bad && p.tok.kind != 0 {
				p.next()
			}
			// What is inside belongs to a thing this tool does not follow.
			p.skipBlock()
			return &expr{op: "{"}
		case "switch":
			return p.choice()
		case "try":
			p.next()
			e := p.statement()
			p.want("catch")
			if p.take("(") {
				if !p.is(")") {
					p.name()
				}
				p.want(")")
			}
			p.statement()
			return e
		case "with":
			p.next()
			p.want("(")
			p.comma()
			p.want(")")
			p.statement()
			return &expr{op: "{"}
		case "throw":
			p.next()
			p.comma()
			p.end()
			return &expr{op: "return"}
		}
	}
	e := p.comma()
	p.end()
	return e
}

func (p *tjsParser) end() {
	if p.tok.kind != 0 && !p.is("}") {
		p.want(";")
	}
}

func (p *tjsParser) block() *expr {
	p.want("{")
	e := &expr{op: "{"}
	for !p.bad && !p.is("}") {
		if p.tok.kind == 0 {
			return p.fail()
		}
		e.list = append(e.list, p.statement())
	}
	p.next()
	return e
}

func (p *tjsParser) skipBlock() {
	deep := 0
	for !p.bad && p.tok.kind != 0 {
		if p.is("{") {
			deep++
		} else if p.is("}") {
			if deep--; deep == 0 {
				p.next()
				return
			}
		}
		p.next()
	}
	p.fail()
}

func (p *tjsParser) variables() *expr {
	p.next()
	e := &expr{op: "var"}
	for {
		one := &expr{op: "=", name: p.name()}
		if p.take("=") {
			one.list = []*expr{p.assign()}
		}
		if e.list = append(e.list, one); !p.take(",") {
			return e
		}
	}
}

// function reads one with or without a name. Its list holds the body and
// then what each argument is if it was not given.
func (p *tjsParser) function() *expr {
	p.next()
	f := &expr{op: "function", val: []string(nil)}
	if p.tok.kind == 'i' {
		f.name = p.name()
	}
	var names []string
	f.list = []*expr{nil}
	if p.take("(") {
		for !p.bad && !p.is(")") {
			if p.take("...") || p.take("*") {
				continue
			}
			names = append(names, p.name())
			var usual *expr
			if p.take("=") {
				usual = p.assign()
			}
			p.take("*")
			f.list = append(f.list, usual)
			if !p.take(",") {
				break
			}
		}
		p.want(")")
	}
	f.val = names
	f.list[0] = p.block()
	return f
}

// choice reads a switch: the value, then cases as pairs of a value (none for
// the default) and what follows it.
func (p *tjsParser) choice() *expr {
	p.next()
	p.want("(")
	e := &expr{op: "switch", list: []*expr{p.comma()}}
	p.want(")")
	p.want("{")
	for !p.bad && !p.is("}") {
		if p.take("case") {
			e.list = append(e.list, p.comma(), &expr{op: "{"})
			p.want(":")
		} else if p.take("default") {
			e.list = append(e.list, nil, &expr{op: "{"})
			p.want(":")
		} else if len(e.list) == 1 {
			return p.fail()
		} else {
			body := e.list[len(e.list)-1]
			body.list = append(body.list, p.statement())
		}
	}
	p.next()
	return e
}

// --- expressions

func (p *tjsParser) comma() *expr {
	e := p.assign()
	for p.is(",") {
		p.next()
		e = &expr{op: ",", list: []*expr{e, p.assign()}}
	}
	if p.depth++; p.depth > 300 {
		return p.fail()
	}
	defer func() { p.depth-- }()
	for p.is("if") {
		p.next()
		e = &expr{op: "if", list: []*expr{p.comma(), e}}
	}
	return e
}

func (p *tjsParser) assign() *expr {
	if p.depth++; p.depth > 300 {
		return p.fail()
	}
	defer func() { p.depth-- }()
	e := p.binary(0)
	if p.is("?") {
		p.next()
		a := p.assign()
		p.want(":")
		e = &expr{op: "?", list: []*expr{e, a, p.assign()}}
	}
	if p.tok.kind == 'o' {
		switch op := p.tok.text; op {
		case "=", "+=", "-=", "*=", "/=", `\=`, "%=", "&=", "|=", "^=", "<<=", ">>=", ">>>=", "&&=", "||=", "<->":
			p.next()
			return &expr{op: "=", name: op[:len(op)-1], list: []*expr{e, p.assign()}}
		}
	}
	return e
}

var levels = [][]string{{"||"}, {"&&"}, {"|"}, {"^"}, {"&"}, {"==", "!=", "===", "!=="}, {"<", ">", "<=", ">="},
	{"<<", ">>", ">>>"}, {"+", "-"}, {"*", "/", `\`, "%"}}

func (p *tjsParser) binary(level int) *expr {
	if level == len(levels) {
		return p.unary()
	}
	e := p.binary(level + 1)
again:
	for _, op := range levels[level] {
		if p.tok.kind == 'o' && p.tok.text == op && !p.spread() {
			p.next()
			e = &expr{op: "op", name: op, list: []*expr{e, p.binary(level + 1)}}
			goto again
		}
	}
	return e
}

// spread tells a star that hands over a whole list from one that multiplies.
func (p *tjsParser) spread() bool {
	rest := strings.TrimLeft(p.s[p.at:], " \t\r\n")
	return p.tok.text == "*" && rest != "" && strings.IndexByte("),]", rest[0]) >= 0
}

func (p *tjsParser) unary() *expr {
	if p.depth++; p.depth > 300 {
		return p.fail()
	}
	defer func() { p.depth-- }()
	if p.tok.kind == 'o' {
		switch op := p.tok.text; op {
		case "!", "~", "+", "-", "#", "$", "&", "*":
			p.next()
			return &expr{op: "one", name: op, list: []*expr{p.unary()}}
		case "++", "--":
			p.next()
			return &expr{op: "=", name: op[:1], list: []*expr{p.unary(), {op: "val", val: int64(1)}}}
		case "(":
			// A type in brackets in front of a value.
			at, tok, prev := p.at, p.tok, p.prev
			p.next()
			if w := p.tok.text; p.tok.kind == 'i' && (w == "int" || w == "string" || w == "real" || w == "const") {
				if p.next(); p.take(")") {
					return &expr{op: "one", name: w, list: []*expr{p.unary()}}
				}
			}
			p.at, p.tok, p.prev = at, tok, prev
		}
	}
	if p.tok.kind == 'i' {
		switch op := p.tok.text; op {
		case "typeof", "int", "string", "real", "delete", "invalidate", "isvalid":
			p.next()
			return &expr{op: "one", name: op, list: []*expr{p.unary()}}
		case "new":
			p.next()
			e := p.postfix()
			return &expr{op: "new", list: []*expr{e}}
		}
	}
	e := p.postfix()
	for p.is("incontextof") || p.is("instanceof") || p.is("isvalid") {
		op := p.tok.text
		if p.next(); op != "isvalid" {
			p.unary()
		}
		if op != "incontextof" {
			e = &expr{op: "?!", list: []*expr{e}}
		}
	}
	return e
}

func (p *tjsParser) postfix() *expr {
	e := p.primary()
	for !p.bad && p.tok.kind == 'o' {
		switch p.tok.text {
		case "[":
			p.next()
			e = &expr{op: ".", list: []*expr{e, p.comma()}}
			p.want("]")
		case ".":
			p.next()
			e = &expr{op: ".", list: []*expr{e, {op: "val", val: p.name()}}}
		case "(":
			p.next()
			e = &expr{op: "call", list: []*expr{e}}
			for !p.bad && !p.is(")") {
				if p.take("...") || p.take("*") {
					break
				}
				if p.take(",") {
					e.list = append(e.list, &expr{op: "val", val: void{}})
					continue
				}
				arg := p.assign()
				p.take("*")
				if e.list = append(e.list, arg); !p.take(",") {
					break
				}
			}
			p.want(")")
		case "++", "--":
			op := p.tok.text[:1]
			p.next()
			e = &expr{op: "after", name: op, list: []*expr{e}}
		case "!":
			p.next()
			e = &expr{op: "eval", list: []*expr{e}}
		default:
			return e
		}
	}
	return e
}

func (p *tjsParser) primary() *expr {
	tok := p.tok
	switch {
	case tok.kind == 'n':
		p.next()
		// Strings that stand side by side are one.
		for s, ok := tok.val.(string); ok && p.tok.kind == 'n'; {
			more, isText := p.tok.val.(string)
			if !isText {
				return p.fail()
			}
			s += more
			tok.val = s
			p.next()
		}
		return &expr{op: "val", val: tok.val}
	case tok.kind == 'i':
		switch tok.text {
		case "function":
			return p.function()
		case "true":
			p.next()
			return &expr{op: "val", val: int64(1)}
		case "false":
			p.next()
			return &expr{op: "val", val: int64(0)}
		case "void":
			p.next()
			return &expr{op: "val", val: void{}}
		case "null", "NaN", "Infinity", "this", "super":
			p.next()
			return &expr{op: "val"}
		case "if", "else", "for", "while", "do", "var", "return", "case", "default", "class", "in":
			return p.fail()
		}
		p.next()
		return &expr{op: "name", name: tok.text}
	case p.is("("):
		p.next()
		e := p.comma()
		p.want(")")
		return e
	case p.is("["):
		p.next()
		e := &expr{op: "["}
		for !p.bad && !p.is("]") {
			if p.take(",") {
				e.list = append(e.list, &expr{op: "val", val: void{}})
				continue
			}
			if e.list = append(e.list, p.assign()); !p.take(",") && !p.take("=>") {
				break
			}
		}
		p.want("]")
		return e
	case p.is("%"):
		p.next()
		p.want("[")
		e := &expr{op: "%"}
		for !p.bad && !p.is("]") {
			if p.take(",") {
				continue
			}
			key := p.assign()
			if p.take(":") {
				if key.op != "name" && key.op != "val" {
					return p.fail()
				}
				if key.op == "name" {
					key = &expr{op: "val", val: key.name}
				}
			} else if !p.take(",") && !p.take("=>") {
				return p.fail()
			}
			e.list = append(e.list, key, p.assign())
			if !p.take(",") {
				break
			}
		}
		p.want("]")
		return e
	case p.is("."):
		p.next()
		p.name()
		return &expr{op: "val"}
	}
	return p.fail()
}
