package kirikiri

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// A value of a script is nil when nothing is known about it, void{}, int64,
// float64, string, *object, or *expr: a function, or an expression left over
// because it hangs on what the shared save holds.

type void struct{}

type object struct {
	list  bool
	items []any
	m     map[string]any
	// open: something may be in it that this tool does not know of.
	open bool
}

func dict(open bool) *object { return &object{m: map[string]any{}, open: open} }

const (
	maxLoop  = 5000   // rounds of one loop
	maxDeep  = 24     // calls inside calls
	maxSteps = 400000 // statements of one script
	maxLater = 1500   // letters of an expression left over
)

type machine struct {
	exists func(name string) bool
	load   func(name string) *expr    // a script file of the game
	wrote  func(path []string, v any) // something was put in the shared save
	asked  func(v any)                // a script branched on something left over
	jump   func(storage, target any)  // a script sent the story elsewhere
	funcs  map[string]*expr
	vars   *object
	local  *call
	deep   int
	steps  int
}

type call struct {
	vars    map[string]any
	pending []early
	result  any
}

// early is a return that may or may not have happened.
type early struct {
	cond any
	not  bool
	val  any
}

func newMachine(exists func(string) bool) *machine {
	m := &machine{exists: exists, funcs: map[string]*expr{}, vars: dict(true),
		load: func(string) *expr { return nil }, wrote: func([]string, any) {}, asked: func(any) {}, jump: func(any, any) {}}
	m.vars.m["f"], m.vars.m["tf"] = dict(true), dict(true)
	return m
}

func (m *machine) run(e *expr) {
	m.steps = 0
	if e != nil {
		m.do(e)
	}
}

// --- what is left over

func join(path ...string) string { return strings.Join(path, "\x00") }

// vague tells whether a part of the way into the save is not known.
func vague(path string) bool { return strings.Contains(path, "\x01") }

func later(v any) bool {
	e, ok := v.(*expr)
	return ok && e.op != "function"
}

func kept(path string) *expr { return &expr{op: "kept", name: path, text: "<" + path + ">"} }

func leave(op, name string, args ...any) any {
	e := &expr{op: op, name: name, text: op + name + "("}
	for _, a := range args {
		x, ok := a.(*expr)
		if !ok {
			if _, is := a.(*object); is {
				a = nil
			}
			x = &expr{op: "val", val: a, text: fmt.Sprintf("%T %v", a, a)}
		} else if x.op == "function" {
			return nil
		}
		e.text += x.text + ","
		e.list = append(e.list, x)
	}
	if len(e.text) > maxLater {
		return nil
	}
	return e
}

// paths lists what an expression left over asks of the shared save.
func paths(v any) []string {
	e, ok := v.(*expr)
	if !ok || e.op == "function" {
		return nil
	}
	if e.op == "kept" {
		return []string{e.name}
	}
	var out []string
	for _, x := range e.list {
		out = append(out, paths(x)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// resolve works out what was left over, given what the save holds.
func resolve(v any, holds func(path string) any) any {
	e, ok := v.(*expr)
	if !ok || e.op == "function" {
		return v
	}
	switch e.op {
	case "kept":
		return holds(e.name)
	case "val":
		return e.val
	}
	args := make([]any, len(e.list))
	for i, x := range e.list {
		args[i] = resolve(x, holds)
	}
	switch e.op {
	case "op":
		return reckon(e.name, args[0], args[1])
	case "one":
		return turn(e.name, args[0])
	case "?":
		return choose(args[0], args[1], args[2])
	case "method":
		return method(args[0], e.name, args[1:])
	}
	return nil
}

func (m *machine) settle(v any) any {
	if later(v) {
		return nil
	}
	return v
}

// --- the rules of the language

func truth(v any) (yes, known bool) {
	switch v := v.(type) {
	case void:
		return false, true
	case int64:
		return v != 0, true
	case float64:
		return v != 0, true
	case string:
		n := toNumber(v)
		f, isReal := n.(float64)
		return n != int64(0) && !(isReal && f == 0), true
	case *object:
		return true, true
	case *expr:
		return true, v.op == "function"
	}
	return false, false
}

func yesNo(b bool) any {
	if b {
		return int64(1)
	}
	return int64(0)
}

func toNumber(v any) any {
	switch v := v.(type) {
	case void:
		return int64(0)
	case string:
		s := strings.TrimSpace(v)
		sign := int64(1)
		if s != "" && (s[0] == '-' || s[0] == '+') {
			if s[0] == '-' {
				sign = -1
			}
			s = strings.TrimSpace(s[1:])
		}
		if s == "" || s[0] != '.' && (s[0] < '0' || s[0] > '9') {
			if strings.HasPrefix(s, "true") {
				return sign
			}
			return int64(0)
		}
		end := strings.IndexFunc(s, func(r rune) bool { return r > 'z' || r == ' ' || r == ',' || r == '/' })
		if end >= 0 {
			s = s[:end]
		}
		for ; s != ""; s = s[:len(s)-1] {
			if n, val := number(s); n == len(s) {
				if f, ok := val.(float64); ok {
					return f * float64(sign)
				}
				return val.(int64) * sign
			}
		}
		return int64(0)
	case int64, float64:
		return v
	}
	return nil
}

func toInt(v any) (int64, bool) {
	switch n := toNumber(v).(type) {
	case int64:
		return n, true
	case float64:
		if math.Abs(n) < 1<<62 {
			return int64(n), true
		}
	}
	return 0, false
}

func toReal(v any) float64 {
	switch n := toNumber(v).(type) {
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return 0
}

func toText(v any) (string, bool) {
	switch v := v.(type) {
	case void:
		return "", true
	case int64:
		return strconv.FormatInt(v, 10), true
	case float64:
		return strconv.FormatFloat(v, 'g', 15, 64), true
	case string:
		return v, true
	}
	return "", false
}

func simple(v any) bool {
	switch v.(type) {
	case void, int64, float64, string:
		return true
	}
	return false
}

func reckon(op string, a, b any) any {
	switch op {
	case "&&", "||":
		x, okA := truth(a)
		y, okB := truth(b)
		stop := op == "||"
		if okA && x == stop || okB && y == stop {
			return yesNo(stop)
		}
		if okA && okB {
			return yesNo(!stop)
		}
	}
	if later(a) || later(b) {
		return leave("op", op, a, b)
	}
	if op == "&&" || op == "||" {
		return nil
	}
	x, isX := a.(*object)
	y, isY := b.(*object)
	if isX || isY {
		if a == nil || b == nil {
			return nil
		}
		switch op {
		case "==", "===":
			return yesNo(isX && isY && x == y)
		case "!=", "!==":
			return yesNo(!(isX && isY && x == y))
		}
		return nil
	}
	if !simple(a) || !simple(b) {
		return nil
	}
	s, isS := a.(string)
	t, isT := b.(string)
	switch op {
	case "===", "!==":
		return yesNo((a == b) == (op == "==="))
	case "==", "!=":
		var same bool
		if isS || isT {
			s, _ = toText(a)
			t, _ = toText(b)
			same = s == t
		} else {
			same = toReal(a) == toReal(b)
		}
		return yesNo(same == (op == "=="))
	case "<", ">", "<=", ">=":
		var c int
		if isS && isT {
			c = strings.Compare(s, t)
		} else if p, q := toReal(a), toReal(b); p < q {
			c = -1
		} else if p > q {
			c = 1
		}
		return yesNo(op[0] == '<' && c < 0 || op[0] == '>' && c > 0 || len(op) == 2 && c == 0)
	case "+":
		if isS || isT {
			s, _ = toText(a)
			t, _ = toText(b)
			if len(s)+len(t) > 1<<16 {
				return nil
			}
			return s + t
		}
		if a == any(void{}) {
			return b
		}
	case "/":
		if q := toReal(b); q != 0 {
			return toReal(a) / q
		}
		return nil
	}
	a, b = toNumber(a), toNumber(b)
	p, isP := a.(int64)
	q, isQ := b.(int64)
	if isP && isQ {
		switch op {
		case "+":
			return p + q
		case "-":
			return p - q
		case "*":
			return p * q
		}
	} else {
		switch op {
		case "+":
			return toReal(a) + toReal(b)
		case "-":
			return toReal(a) - toReal(b)
		case "*":
			return toReal(a) * toReal(b)
		}
		var okP, okQ bool
		p, okP = toInt(a)
		q, okQ = toInt(b)
		if !okP || !okQ {
			return nil
		}
	}
	switch op {
	case `\`, "%":
		if q == 0 || q == -1 {
			return nil
		}
		if op == "%" {
			return p % q
		}
		return p / q
	case "&":
		return p & q
	case "|":
		return p | q
	case "^":
		return p ^ q
	case "<<":
		return p << (uint64(q) & 63)
	case ">>":
		return p >> (uint64(q) & 63)
	case ">>>":
		return int64(uint64(p) >> (uint64(q) & 63))
	}
	return nil
}

func turn(op string, a any) any {
	if op == "typeof" {
		switch a.(type) {
		case void:
			return "undefined"
		case int64:
			return "Integer"
		case float64:
			return "Real"
		case string:
			return "String"
		case *object:
			return "Object"
		}
	}
	if later(a) {
		return leave("one", op, a)
	}
	if op == "!" {
		if yes, known := truth(a); known {
			return yesNo(!yes)
		}
		return nil
	}
	if !simple(a) {
		return nil
	}
	switch op {
	case "+", "real":
		n := toNumber(a)
		if op == "real" {
			return toReal(n)
		}
		return n
	case "-":
		return reckon("-", int64(0), a)
	case "~", "int":
		n, ok := toInt(a)
		if !ok {
			return nil
		}
		if op == "~" {
			return ^n
		}
		return n
	case "string":
		s, _ := toText(a)
		return s
	case "#":
		if s, _ := toText(a); s != "" {
			return int64(utf16.Encode([]rune(s))[0])
		}
		return int64(0)
	case "$":
		n, _ := toInt(a)
		return string(rune(n))
	}
	return nil
}

func choose(cond, a, b any) any {
	if yes, known := truth(cond); known {
		if yes {
			return a
		}
		return b
	}
	if same(a, b, 0) {
		return a
	}
	if !later(cond) || a == nil && b == nil {
		return nil
	}
	return leave("?", "", cond, a, b)
}

func same(a, b any, deep int) bool {
	x, isX := a.(*object)
	y, isY := b.(*object)
	if !isX || !isY {
		p, isP := a.(*expr)
		q, isQ := b.(*expr)
		if isP && isQ && p.text != "" {
			return p.text == q.text
		}
		return a == b
	}
	if x == y || deep > 20 {
		return true
	}
	if x.list != y.list || x.open != y.open || len(x.items) != len(y.items) || len(x.m) != len(y.m) {
		return false
	}
	for i := range x.items {
		if !same(x.items[i], y.items[i], deep+1) {
			return false
		}
	}
	for k, v := range x.m {
		if w, ok := y.m[k]; !ok || !same(v, w, deep+1) {
			return false
		}
	}
	return true
}

// --- several ways the story can go

func (m *machine) copy() (*object, *call) {
	done := map[*object]*object{}
	vars := copyValue(m.vars, done).(*object)
	if m.local == nil {
		return vars, nil
	}
	c := &call{vars: map[string]any{}, pending: slices.Clone(m.local.pending), result: m.local.result}
	for k, v := range m.local.vars {
		c.vars[k] = copyValue(v, done)
	}
	return vars, c
}

func copyValue(v any, done map[*object]*object) any {
	o, ok := v.(*object)
	if !ok {
		return v
	}
	if n := done[o]; n != nil {
		return n
	}
	n := &object{list: o.list, open: o.open}
	done[o] = n
	if o.list {
		n.items = make([]any, len(o.items))
		for i, v := range o.items {
			n.items[i] = copyValue(v, done)
		}
		return n
	}
	n.m = make(map[string]any, len(o.m))
	for k, v := range o.m {
		n.m[k] = copyValue(v, done)
	}
	return n
}

// merge puts what the other way made of things into this one.
func merge(cond any, a, b *object, done map[*object]bool) {
	if done[b] {
		return
	}
	done[b] = true
	one := func(x, y any) any {
		p, isP := x.(*object)
		q, isQ := y.(*object)
		if isP && isQ && p.list == q.list {
			merge(cond, p, q, done)
			return q
		}
		return choose(cond, x, y)
	}
	if b.list {
		if len(a.items) != len(b.items) {
			b.open = true
		}
		for i := range b.items {
			if i < len(a.items) {
				b.items[i] = one(a.items[i], b.items[i])
			} else {
				b.items[i] = nil
			}
		}
		return
	}
	b.open = b.open || a.open
	mergeMap(a.m, b.m, one, b.open)
}

func mergeMap(a, b map[string]any, one func(x, y any) any, open bool) {
	missing := any(void{})
	if open {
		missing = nil
	}
	for k, y := range b {
		x, ok := a[k]
		if !ok {
			x = missing
		}
		b[k] = one(x, y)
	}
	for k, x := range a {
		if _, ok := b[k]; !ok {
			b[k] = one(x, missing)
		}
	}
}

// both runs two ways when nobody knows which is right.
func (m *machine) both(cond any, yes, no func() byte) byte {
	vars, local := m.copy()
	a := yes()
	varsA, localA := m.vars, m.local
	m.vars, m.local = vars, local
	b := no()
	done := map[*object]bool{}
	merge(cond, varsA, m.vars, done)
	if local == nil {
		if a == b {
			return a
		}
		return 0
	}
	mergeMap(localA.vars, local.vars, func(x, y any) any {
		p, isP := x.(*object)
		q, isQ := y.(*object)
		if isP && isQ && p.list == q.list {
			merge(cond, p, q, done)
			return q
		}
		return choose(cond, x, y)
	}, true)
	switch {
	case a == 'r' && b == 'r':
		local.result = choose(cond, localA.result, local.result)
		return 'r'
	case a == 'r':
		local.pending = append(local.pending, early{cond, false, localA.result})
	case b == 'r':
		local.pending = append(local.pending, early{cond, true, local.result})
	case a == b:
		return a
	}
	return 0
}

// --- statements

// do runs a statement and tells whether it left: 'r' for return, 'b' for
// break, 'c' for continue.
func (m *machine) do(e *expr) byte {
	if m.steps++; m.steps > maxSteps {
		return 'r'
	}
	switch e.op {
	case "{":
		for _, s := range e.list {
			if s.op == "define" {
				m.funcs[s.name] = s.list[0]
			}
		}
		for _, s := range e.list {
			if left := m.do(s); left != 0 {
				return left
			}
		}
	case "define":
		m.funcs[e.name] = e.list[0]
	case "if":
		cond := m.eval(e.list[0])
		if yes, known := truth(cond); known {
			if yes {
				return m.do(e.list[1])
			} else if len(e.list) > 2 {
				return m.do(e.list[2])
			}
			return 0
		}
		m.asked(cond)
		return m.both(cond, func() byte { return m.do(e.list[1]) }, func() byte {
			if len(e.list) > 2 {
				return m.do(e.list[2])
			}
			return 0
		})
	case "var":
		for _, one := range e.list {
			var v any = void{}
			if len(one.list) > 0 {
				v = m.eval(one.list[0])
			}
			if m.local != nil {
				m.local.vars[one.name] = v
			} else {
				m.vars.m[one.name] = v
			}
		}
	case "for", "do":
		if e.list[0] != nil {
			m.do(e.list[0])
		}
		for round := 0; round < maxLoop && m.steps <= maxSteps; round++ {
			if e.list[1] != nil && (e.op == "for" || round > 0) {
				cond := m.eval(e.list[1])
				yes, known := truth(cond)
				if !known {
					// Once is enough to see what it does.
					m.asked(cond)
					return m.both(nil, func() byte {
						left := m.do(e.list[3])
						if left != 'r' {
							left = 0
						}
						return left
					}, func() byte { return 0 })
				}
				if !yes {
					return 0
				}
			}
			switch m.do(e.list[3]) {
			case 'r':
				return 'r'
			case 'b':
				return 0
			}
			if e.list[2] != nil {
				m.eval(e.list[2])
			}
		}
	case "return":
		var v any = void{}
		if len(e.list) > 0 {
			v = m.eval(e.list[0])
		}
		if m.local != nil {
			m.local.result = v
		}
		return 'r'
	case "break":
		return 'b'
	case "continue":
		return 'c'
	case "switch":
		return m.pick(e)
	default:
		m.eval(e)
	}
	return 0
}

func (m *machine) pick(e *expr) byte {
	v := m.eval(e.list[0])
	from := len(e.list)
	for i := 1; i < len(e.list); i += 2 {
		if e.list[i] == nil {
			if from == len(e.list) {
				from = i
			}
			continue
		}
		yes, known := truth(reckon("==", v, m.eval(e.list[i])))
		if !known {
			// Any of the cases may be the one.
			for j := 2; j < len(e.list); j += 2 {
				m.both(nil, func() byte { m.do(e.list[j]); return 0 }, func() byte { return 0 })
			}
			return 0
		}
		if yes {
			from = i
			break
		}
	}
	for i := from; i < len(e.list); i += 2 {
		switch left := m.do(e.list[i+1]); left {
		case 'b':
			return 0
		case 'r', 'c':
			return left
		}
	}
	return 0
}

// --- expressions

func (m *machine) eval(e *expr) any {
	if e == nil {
		return nil
	}
	if m.steps++; m.steps > maxSteps {
		return nil
	}
	switch e.op {
	case "val":
		return e.val
	case "kept", "function":
		return e
	case "name":
		return m.look(e.name)
	case ",":
		m.eval(e.list[0])
		return m.eval(e.list[1])
	case "if", "{", "var", "for", "do", "switch":
		m.do(e)
		return void{}
	case "op":
		a := m.eval(e.list[0])
		if yes, known := truth(a); known && (e.name == "&&" && !yes || e.name == "||" && yes) {
			return yesNo(yes)
		}
		return reckon(e.name, a, m.eval(e.list[1]))
	case "?":
		cond := m.eval(e.list[0])
		if yes, known := truth(cond); known {
			if yes {
				return m.eval(e.list[1])
			}
			return m.eval(e.list[2])
		}
		return choose(cond, m.eval(e.list[1]), m.eval(e.list[2]))
	case "one":
		switch e.name {
		case "delete", "invalidate":
			if e.name == "delete" {
				m.store(e.list[0], void{})
			}
			return yesNo(true)
		case "&", "*":
			return m.eval(e.list[0])
		}
		return turn(e.name, m.eval(e.list[0]))
	case ".":
		key := m.eval(e.list[1])
		if e.list[0].name == "kag" {
			// The engine's own names for the three lists of flags.
			switch key {
			case "sflags":
				return kept("")
			case "flags":
				return m.look("f")
			case "tflags":
				return m.look("tf")
			}
		}
		return m.member(m.eval(e.list[0]), key)
	case "=":
		v := m.eval(e.list[1])
		if e.name == "<-" {
			old := m.eval(e.list[0])
			m.store(e.list[1], old)
		} else if e.name != "" {
			v = reckon(e.name, m.eval(e.list[0]), v)
		}
		m.store(e.list[0], v)
		return v
	case "after":
		old := m.eval(e.list[0])
		m.store(e.list[0], reckon(e.name, old, int64(1)))
		return turn("+", old)
	case "[":
		o := &object{list: true}
		for _, x := range e.list {
			o.items = append(o.items, m.eval(x))
		}
		return o
	case "%":
		o := dict(false)
		for i := 0; i+1 < len(e.list); i += 2 {
			if key, ok := toText(m.eval(e.list[i])); ok {
				o.m[key] = m.eval(e.list[i+1])
			} else {
				o.open = true
			}
		}
		return o
	case "new":
		return m.make(e.list[0])
	case "eval":
		if s, ok := m.eval(e.list[0]).(string); ok {
			return m.evalText(s)
		}
	case "call":
		return m.callOf(e)
	}
	return nil
}

func (m *machine) evalText(s string) any {
	if m.deep >= maxDeep {
		return nil
	}
	m.deep++
	defer func() { m.deep-- }()
	return m.eval(parseExpr(s))
}

func (m *machine) look(name string) any {
	if m.local != nil {
		if v, ok := m.local.vars[name]; ok {
			return v
		}
	}
	switch name {
	case "sf":
		return kept("")
	case "global":
		return m.vars
	}
	if v, ok := m.vars.m[name]; ok {
		return v
	}
	if f := m.funcs[name]; f != nil {
		return f
	}
	return nil
}

func (m *machine) member(base, key any) any {
	switch base := base.(type) {
	case *object:
		if base == m.vars {
			if s, ok := key.(string); ok {
				return m.look(s)
			}
			return nil
		}
		if base.list {
			if s, ok := key.(string); ok && (s == "count" || s == "length") {
				if base.open {
					return nil
				}
				return int64(len(base.items))
			}
			i, ok := toInt(key)
			if !ok {
				return nil
			}
			if i < 0 {
				i += int64(len(base.items))
			}
			if i >= 0 && i < int64(len(base.items)) {
				return base.items[i]
			}
		} else {
			s, ok := toText(key)
			if !ok {
				return nil
			}
			if v, ok := base.m[s]; ok {
				return v
			}
		}
		if base.open {
			return nil
		}
		return void{}
	case string:
		if key == any("length") {
			return int64(len(utf16.Encode([]rune(base))))
		}
		if i, ok := toInt(key); ok {
			return method(base, "charAt", []any{i})
		}
	case *expr:
		if base.op == "kept" {
			return kept(below(base.name, key))
		}
	}
	return nil
}

// below is the way to something inside a part of the save.
func below(path string, key any) string {
	s, ok := toText(key)
	if !ok {
		s = "\x01"
	}
	if path == "" {
		return s
	}
	return path + "\x00" + s
}

func (m *machine) store(to *expr, v any) {
	switch to.op {
	case "name":
		if m.local != nil {
			if _, ok := m.local.vars[to.name]; ok {
				m.local.vars[to.name] = v
				return
			}
		}
		m.vars.m[to.name] = v
	case ".":
		m.put(m.eval(to.list[0]), m.eval(to.list[1]), v)
	}
}

func (m *machine) put(base, key, v any) {
	switch base := base.(type) {
	case *object:
		if base.list {
			i, ok := toInt(key)
			if !ok || i < 0 || i > 1<<16 {
				base.open = true
				return
			}
			for int64(len(base.items)) <= i {
				base.items = append(base.items, void{})
			}
			base.items[i] = v
		} else if s, ok := toText(key); ok {
			base.m[s] = v
		} else {
			base.open = true
		}
	case *expr:
		if base.op == "kept" {
			m.keep(below(base.name, key), v, 0)
		}
	}
}

func (m *machine) keep(path string, v any, deep int) {
	o, ok := v.(*object)
	if !ok || deep > 6 {
		m.wrote(strings.Split(path, "\x00"), v)
		return
	}
	for i, x := range o.items {
		m.keep(below(path, int64(i)), x, deep+1)
	}
	for _, k := range slices.Sorted(maps.Keys(o.m)) {
		m.keep(below(path, k), o.m[k], deep+1)
	}
}

func (m *machine) make(e *expr) any {
	if e.op == "call" {
		e = e.list[0]
	}
	switch e.name {
	case "Array":
		return &object{list: true}
	case "Dictionary":
		return dict(false)
	}
	return nil
}

func (m *machine) callOf(e *expr) any {
	to := e.list[0]
	var base any
	var name string
	owner := ""
	if to.op == "." {
		name, _ = to.list[1].val.(string)
		if to.list[0].op == "name" {
			owner = to.list[0].name
		}
		base = m.eval(to.list[0])
	}
	args := make([]any, len(e.list)-1)
	for i, x := range e.list[1:] {
		args[i] = m.eval(x)
	}
	if to.op == "name" {
		if f, ok := m.look(to.name).(*expr); ok && f.op == "function" {
			return m.invoke(f, args)
		}
		return nil
	}
	if name == "" {
		f, ok := m.eval(to).(*expr)
		if ok && f.op == "function" {
			return m.invoke(f, args)
		}
		return nil
	}
	if v, ok := m.known(owner, name, args); ok {
		return v
	}
	switch b := base.(type) {
	case *object:
		if f, ok := m.member(b, name).(*expr); ok && f.op == "function" {
			return m.invoke(f, args)
		}
		if b.list {
			return b.do(name, args)
		}
	case *expr:
		if b.op == "kept" {
			if name == "add" || name == "push" || name == "assign" || name == "insert" || name == "remove" || name == "erase" || name == "clear" {
				m.wrote(strings.Split(below(b.name, nil), "\x00"), nil)
			}
			return kept(below(b.name, nil))
		}
		return leave("method", name, append([]any{b}, args...)...)
	case string:
		for _, a := range args {
			if later(a) {
				return leave("method", name, append([]any{b}, args...)...)
			}
		}
		return method(b, name, args)
	}
	return nil
}

func (m *machine) invoke(f *expr, args []any) any {
	if m.deep >= maxDeep {
		return nil
	}
	c := &call{vars: map[string]any{}, result: void{}}
	for i, name := range f.val.([]string) {
		if i < len(args) && args[i] != any(void{}) {
			c.vars[name] = args[i]
		} else if usual := f.list[i+1]; usual != nil {
			c.vars[name] = m.eval(usual)
		} else {
			c.vars[name] = void{}
		}
	}
	old := m.local
	m.local = c
	m.deep++
	if m.do(f.list[0]) != 'r' {
		m.local.result = void{}
	}
	c = m.local
	m.deep--
	m.local = old
	v := c.result
	for _, p := range slices.Backward(c.pending) {
		if p.not {
			v = choose(p.cond, v, p.val)
		} else {
			v = choose(p.cond, p.val, v)
		}
	}
	return v
}

// known answers what the engine itself offers.
func (m *machine) known(owner, name string, args []any) (any, bool) {
	text := func(i int) (string, bool) {
		if i >= len(args) {
			return "", false
		}
		s, ok := args[i].(string)
		return s, ok
	}
	switch owner + "." + name {
	case "Storages.isExistentStorage":
		if s, ok := text(0); ok {
			return yesNo(m.exists(s)), true
		}
		return nil, true
	case "Storages.chopStorageExt":
		if s, ok := text(0); ok {
			if i := strings.LastIndexByte(s, '.'); i > strings.LastIndexAny(s, "/>") {
				s = s[:i]
			}
			return s, true
		}
		return nil, true
	case "Storages.extractStorageName":
		if s, ok := text(0); ok {
			return s[strings.LastIndexAny(s, "/>")+1:], true
		}
		return nil, true
	case "Scripts.execStorage", "Scripts.evalStorage", "KAGLoadScript.call":
		if s, ok := text(0); ok && m.deep < maxDeep {
			if script := m.load(s); script != nil {
				old := m.local
				m.local = nil
				m.deep++
				m.do(script)
				m.deep--
				m.local = old
			}
		}
		return nil, true
	case "Scripts.exec":
		if s, ok := text(0); ok && m.deep < maxDeep {
			m.deep++
			m.do(parseScript(s))
			m.deep--
		}
		return nil, true
	case "Scripts.eval":
		if s, ok := text(0); ok {
			return m.evalText(s), true
		}
		return nil, true
	case "kag.process", "kag.callExtraConductor":
		var target any
		if len(args) > 1 {
			target = args[1]
		}
		if len(args) > 0 {
			m.jump(args[0], target)
		}
		return nil, true
	case "Math.min", "Math.max", "Math.abs", "Math.floor", "Math.ceil", "Math.round":
		if len(args) == 0 {
			return nil, true
		}
		best := math.NaN()
		for _, a := range args {
			if !simple(a) {
				return nil, true
			}
			f := toReal(a)
			if best != best || name == "min" && f < best || name == "max" && f > best {
				best = f
			}
		}
		switch name {
		case "abs":
			best = math.Abs(best)
		case "floor":
			best = math.Floor(best)
		case "ceil":
			best = math.Ceil(best)
		case "round":
			best = math.Floor(best + 0.5)
		}
		return best, true
	}
	return nil, false
}

// do is what a list can do.
func (o *object) do(name string, args []any) any {
	switch name {
	case "add", "push":
		o.items = append(o.items, args...)
		return int64(len(o.items) - 1)
	case "clear":
		o.items, o.open = nil, false
	case "find":
		if len(args) == 0 || o.open {
			return nil
		}
		for i, x := range o.items {
			if x == nil || later(x) || args[0] == nil || later(args[0]) {
				return nil
			}
			if same(x, args[0], 0) {
				return int64(i)
			}
		}
		return int64(-1)
	case "assign":
		if len(args) > 0 {
			if from, ok := args[0].(*object); ok && from.list {
				o.items, o.open = slices.Clone(from.items), from.open
				return void{}
			}
		}
		o.items, o.open = nil, true
	case "join":
		if o.open || len(args) == 0 {
			return nil
		}
		by, ok := toText(args[0])
		var parts []string
		for _, x := range o.items {
			s, isText := toText(x)
			ok = ok && isText
			parts = append(parts, s)
		}
		if !ok {
			return nil
		}
		return strings.Join(parts, by)
	case "split":
		// The list becomes the pieces of a text.
		if len(args) > 1 {
			by, ok := args[0].(string)
			s, isText := args[1].(string)
			if ok && isText {
				o.items = pieces(s, by, len(args) > 3 && args[3] == any(int64(1)))
				return o
			}
		}
		o.items, o.open = nil, true
		return o
	case "erase", "remove", "insert", "reverse", "sort", "load", "pop", "shift", "unshift":
		if name == "erase" && len(args) > 0 {
			if i, ok := toInt(args[0]); ok && i >= 0 && i < int64(len(o.items)) {
				o.items = slices.Delete(o.items, int(i), int(i)+1)
				return void{}
			}
		}
		if name == "reverse" {
			slices.Reverse(o.items)
			return void{}
		}
		o.items, o.open = nil, true
		return nil
	}
	return void{}
}

// pieces cuts at any of the letters of by.
func pieces(s, by string, noEmpty bool) []any {
	var out []any
	for {
		i := strings.IndexAny(s, by)
		part := s
		if i >= 0 {
			part = s[:i]
		}
		if part != "" || !noEmpty {
			out = append(out, part)
		}
		if i < 0 {
			return out
		}
		_, n := utf8.DecodeRuneInString(s[i:])
		s = s[i+n:]
	}
}

// method is what a text can do.
func method(v any, name string, args []any) any {
	s, ok := toText(v)
	if !ok {
		return nil
	}
	for _, a := range args {
		if !simple(a) {
			return nil
		}
	}
	at := func(i int, usual int64) int64 {
		if i < len(args) && args[i] != any(void{}) {
			n, _ := toInt(args[i])
			return n
		}
		return usual
	}
	r := utf16.Encode([]rune(s))
	n := int64(len(r))
	cut := func(from, to int64) any {
		from, to = min(max(from, 0), n), min(max(to, 0), n)
		if from > to {
			return ""
		}
		return string(utf16.Decode(r[from:to]))
	}
	switch name {
	case "toLowerCase":
		return strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				r += 32
			}
			return r
		}, s)
	case "toUpperCase":
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' {
				r -= 32
			}
			return r
		}, s)
	case "charAt":
		return cut(at(0, 0), at(0, 0)+1)
	case "substr":
		count := min(max(at(1, n), 0), n)
		return cut(at(0, 0), min(max(at(0, 0), 0), n)+count)
	case "substring":
		return cut(at(0, 0), at(1, n))
	case "trim":
		return strings.Trim(s, " \t\r\n")
	case "indexOf":
		if len(args) == 0 {
			return nil
		}
		what, _ := toText(args[0])
		from := min(max(at(1, 0), 0), n)
		rest := string(utf16.Decode(r[from:]))
		i := strings.Index(rest, what)
		if i < 0 {
			return int64(-1)
		}
		return from + int64(len(utf16.Encode([]rune(rest[:i]))))
	case "split":
		if len(args) == 0 {
			return nil
		}
		by, isText := args[0].(string)
		if !isText {
			return nil
		}
		return &object{list: true, items: pieces(s, by, len(args) > 2 && args[2] == any(int64(1)))}
	case "sprintf":
		return format(s, args)
	}
	return nil
}

func format(s string, args []any) any {
	var out strings.Builder
	for len(s) > 0 {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			break
		}
		out.WriteString(s[:i])
		s = s[i+1:]
		end := strings.IndexFunc(s, func(r rune) bool { return strings.ContainsRune("dixXscfgeEGu%", r) })
		if end < 0 || end > 6 || strings.Trim(s[:end], "0123456789.-+ #") != "" {
			return nil
		}
		flags, kind := s[:end], s[end]
		s = s[end+1:]
		if kind == '%' {
			out.WriteByte('%')
			continue
		}
		if len(args) == 0 {
			return nil
		}
		a := args[0]
		args = args[1:]
		switch kind {
		case 'd', 'i', 'u', 'x', 'X':
			n, ok := toInt(a)
			if !ok {
				return nil
			}
			if kind == 'i' || kind == 'u' {
				kind = 'd'
			}
			fmt.Fprintf(&out, "%"+flags+string(kind), n)
		case 's':
			t, _ := toText(a)
			fmt.Fprintf(&out, "%"+flags+"s", t)
		default:
			fmt.Fprintf(&out, "%"+flags+string(kind), toReal(a))
		}
	}
	if out.Len()+len(s) > 1<<16 {
		return nil
	}
	return out.String() + s
}

// literal is a value as the save writes it.
func literal(v any) (string, bool) {
	switch v := v.(type) {
	case void:
		return "void", true
	case int64:
		return strconv.FormatInt(v, 10), true
	case string:
		return `"` + escape(v) + `"`, true
	}
	return "", false
}
