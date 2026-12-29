package nscripter

import (
	"bytes"
	"hash/maphash"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Gallery is what the scripts of a game ask when they draw a gallery.
type Gallery struct {
	Files   []string    // pictures that must have been seen
	Labels  []string    // scenes that must have been seen
	Flags   map[int]int // numbers that the story sets, and to what
	Border  int         // the first number that is kept between games
	Range   int         // and where they end
	Missing int         // names that the game does not hold
	Unclear int         // questions with a name that could not be worked out
}

const (
	usual      = 200        // where kept variables begin if a script does not say
	lastFlag   = 4096       // the engines keep variables below this
	turn       = 5_000      // commands before another way gets its turn
	perLabel   = 30_000     // commands tried from every label
	total      = 30_000_000 // commands tried in all
	patience   = 12         // labels passed without a question before a way is left
	mostWays   = 500        // ways that wait for their turn
	fewest     = 3          // flags on one page that make a gallery
	mostNested = 50
)

// state is one way through the script: where it is and what is known.
type state struct {
	pos    int
	fresh  bool // started where the game does, with every variable at 0
	nums   map[int]value
	strs   map[int]text
	arrays map[string]value
	nest   []frame
	left   int // labels it may still pass; not part of what is known
}

// frame is a loop or a subroutine that is not done yet.
type frame struct {
	loop     bool
	back     int // where a loop goes on
	v        int
	to, step int
	open     bool // the bounds are not known
	args     int  // what a subroutine was given, and
	after    int  // where the command that called it ends
}

// test is one question about a kept number.
type test struct {
	op      string
	n       int
	flipped bool // the number stands on the right
}

func (t test) holds(v int) bool {
	if t.flipped {
		return compare(t.n, t.op, v)
	}
	return compare(v, t.op, t.n)
}

func compare(a int, op string, b int) bool {
	switch op {
	case ">=":
		return a >= b
	case "<=":
		return a <= b
	case "!=", "<>":
		return a != b
	case "<":
		return a < b
	case ">":
		return a > b
	}
	return a == b
}

// proof is a kept number that decides what a page shows.
type proof struct {
	flag int
	test test
	key  string // tells apart what it decides
	pos  int
}

type key struct {
	pos  int
	hash uint64
}

type scanner struct {
	reader
	files, labels           map[string]bool // what the game holds
	foreign                 bool            // some of it in letters unlike the script's
	fileLog, labelLog, kept bool
	border, size            int

	at     map[string]int // labels
	starts []int          // the same, in order
	names  []string
	marks  []int // where a ~ stands
	subs   map[string]bool

	st     *state
	queue  []*state
	been   map[key]bool
	joins  map[int]bool
	steps  int
	seed   maphash.Seed
	halted bool

	foundFiles, foundLabels map[string]bool
	missing, unsure         map[string]bool
	clear, unclear          map[int]bool                 // questions by where they stand
	asked                   map[int]map[string]bool      // names by block
	writes                  map[int]map[int]map[int]bool // number, block, values
	vague                   map[int]bool                 // numbers set to what is not known
	proofs                  map[int]map[proof]bool       // by block
	jumps, falls            map[int]map[int]bool
	asks                    map[int]bool // blocks that have something typed in or read the registry
}

var firstKept = regexp.MustCompile(`(?i)[;,]value[ \t]*(\d+)|^;\$[^\n]*?g[ \t]*(\d+)`)

var howMany = regexp.MustCompile(`(?i)^;\$[^\n]*?v[ \t]*(\d+)`)

// Scan reads a decoded script, given the names of the game's own files.
func Scan(script []byte, files []string) *Gallery {
	s := &scanner{
		files: map[string]bool{}, labels: map[string]bool{}, border: usual, size: lastFlag,
		at: map[string]int{}, subs: map[string]bool{},
		been: map[key]bool{}, joins: map[int]bool{}, seed: maphash.MakeSeed(),
		foundFiles: map[string]bool{}, foundLabels: map[string]bool{}, missing: map[string]bool{}, unsure: map[string]bool{},
		clear: map[int]bool{}, unclear: map[int]bool{}, asked: map[int]map[string]bool{},
		writes: map[int]map[int]map[int]bool{}, vague: map[int]bool{}, proofs: map[int]map[proof]bool{},
		jumps: map[int]map[int]bool{}, falls: map[int]map[int]bool{}, asks: map[int]bool{},
	}
	s.src = script
	s.reader.nums, s.reader.strs = map[string]value{}, map[string]value{}
	for _, f := range files {
		s.files[logName(f)] = true
		s.foreign = s.foreign || !plain(f) && utf8.ValidString(f)
	}
	for line := range strings.SplitSeq(strings.TrimLeft(string(script[:min(len(script), 4096)]), " \t\r\n"), "\n") {
		if !strings.HasPrefix(line, ";") {
			break
		}
		if m := firstKept.FindStringSubmatch(line); m != nil {
			s.border, _ = strconv.Atoi(m[1] + m[2])
		}
		if m := howMany.FindStringSubmatch(line); m != nil {
			s.size, _ = strconv.Atoi(m[1])
		}
	}
	s.outline()
	s.num, s.str, s.seen = s.readNum, s.readStr, func(name text) { s.ask(s.pos, "file", name) }
	for i, pos := range s.starts {
		s.explore(&state{pos: pos, fresh: s.names[i] == "start"})
	}
	return s.result()
}

// outline goes over the whole script once for names that hold everywhere.
func (s *scanner) outline() {
	s.num = func(target) value { return value{} }
	s.str = func(target) text { return text{} }
	s.seen = func(text) {}
	for s.pos < len(s.src) {
		s.space()
		s.bad, s.depth = false, 0
		switch c := s.peek(); {
		case c == '\n' || c == ':':
			s.pos++
		case c == '*':
			pos := s.pos
			for s.peek() == '*' {
				s.pos++
			}
			name := s.label()
			if _, ok := s.at[name]; !ok {
				s.at[name] = pos
				s.labels[logName(name)] = true
				s.starts = append(s.starts, pos)
				s.names = append(s.names, name)
			}
			s.line()
		case c == '~':
			s.marks = append(s.marks, s.pos)
			s.pos++
		case letter(c):
			switch s.word() {
			case "filelog":
				s.fileLog = true
			case "labellog":
				s.labelLog = true
			case "globalon":
				s.kept = true
			case "defsub":
				s.subs[s.word()] = true
			case "numalias":
				if name := s.word(); s.comma() {
					s.reader.nums[name] = s.number()
				}
			case "stralias":
				if name := s.word(); s.comma() {
					s.texts = append(s.texts, s.string().s)
					s.reader.strs[name] = value{n: len(s.texts) - 1}
				}
			case "if", "notif":
				s.line()
			}
			s.end()
			if s.peek() == ';' {
				s.line()
			}
		default:
			s.line()
		}
	}
	s.bad = false
}

// line moves to the end of the line.
func (s *scanner) line() {
	if i := bytes.IndexByte(s.src[min(s.pos, len(s.src)):], '\n'); i >= 0 {
		s.pos += i
	} else {
		s.pos = len(s.src)
	}
}

func (s *scanner) block(pos int) int { return sort.SearchInts(s.starts, pos+1) - 1 }

// --- what is known

func (s *scanner) readNum(t target) value {
	if t.kind == '?' {
		return s.st.arrays[strconv.Itoa(t.n)+t.index]
	}
	if !t.known || t.kind != '%' {
		return value{}
	}
	v, ok := s.st.nums[t.n]
	if !ok && s.st.fresh && (t.n < s.border || !s.kept) {
		v = value{known: true}
	}
	if s.isKept(t.n) {
		v.from = t.n
	}
	return v
}

func (s *scanner) isKept(n int) bool { return s.kept && n >= s.border && n < lastFlag && n > 0 }

func (s *scanner) readStr(t target) text {
	if !t.known || t.kind != '$' {
		return text{}
	}
	v, ok := s.st.strs[t.n]
	if !ok && s.st.fresh && (t.n < s.border || !s.kept) {
		v.known = true
	}
	return v
}

func (s *scanner) setNum(t target, v value) {
	if !t.known {
		return
	}
	switch t.kind {
	case '?':
		s.st.arrays[strconv.Itoa(t.n)+t.index] = v
	case '%':
		s.st.nums[t.n] = v
		if !s.isKept(t.n) {
			return
		}
		if !v.known {
			s.vague[t.n] = true
			return
		}
		b := s.block(s.pos)
		if s.writes[t.n] == nil {
			s.writes[t.n] = map[int]map[int]bool{}
		}
		if s.writes[t.n][b] == nil {
			s.writes[t.n][b] = map[int]bool{}
		}
		s.writes[t.n][b][v.n] = true
	}
}

func (s *scanner) setStr(t target, v text) {
	if t.known && t.kind == '$' {
		s.st.strs[t.n] = v
	}
}

// ask writes down a question for a name that was or was not seen.
func (s *scanner) ask(pos int, kind string, name text) {
	if kind == "file" && !s.fileLog || kind == "label" && !s.labelLog {
		return
	}
	if !name.known {
		s.unclear[pos] = true
		return
	}
	s.clear[pos] = true
	if name.s == "" {
		return
	}
	s.st.left = patience
	n, have, found := logName(name.s), s.files, s.foundFiles
	if kind == "label" {
		n, have, found = strings.TrimPrefix(n, "*"), s.labels, s.foundLabels
	}
	if !have[n] && kind == "file" && s.foreign && !plain(n) {
		s.unsure[n] = true
		return
	}
	if !have[n] || !usable(n) {
		s.missing[kind+n] = true
		return
	}
	found[n] = true
	add(s.asked, s.block(pos), kind+n)
}

// plain reports whether a name has only letters that are written the same
// way everywhere.
func plain(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r >= 0x80 })
}

func add[K, V comparable](m map[K]map[V]bool, k K, v V) {
	if m[k] == nil {
		m[k] = map[V]bool{}
	}
	m[k][v] = true
}

// --- ways through the script

func (s *scanner) hash() uint64 {
	var h uint64
	if s.st.fresh {
		h = 1
	}
	num := func(v value) uint64 {
		if v.known {
			return uint64(uint32(v.n))<<16 | uint64(v.from)
		}
		return 1<<63 | uint64(v.from)
	}
	for k, v := range s.st.nums {
		h += maphash.Comparable(s.seed, [3]uint64{1, uint64(k), num(v)})
	}
	for k, v := range s.st.strs {
		h += maphash.Comparable(s.seed, struct {
			k int
			v text
		}{k, v})
	}
	for k, v := range s.st.arrays {
		h += maphash.Comparable(s.seed, struct {
			k string
			v uint64
		}{k, num(v)})
	}
	for i, f := range s.st.nest {
		h += maphash.Comparable(s.seed, struct {
			i int
			f frame
		}{i, f})
	}
	return h
}

// new reports whether this place was not reached before with the same
// things known.
func (s *scanner) new(pos int) bool {
	if s.src[min(pos, len(s.src)-1)] == '*' {
		if s.st.left--; s.st.left < 0 {
			return false
		}
	}
	k := key{pos, s.hash()}
	if s.been[k] {
		return false
	}
	s.been[k] = true
	return true
}

// fork lets the game also go on somewhere else.
func (s *scanner) fork(pos int) {
	s.joins[pos] = true
	if len(s.queue) >= mostWays || !s.new(pos) {
		return
	}
	c := *s.st
	c.pos = pos
	c.nums, c.strs, c.arrays = maps.Clone(c.nums), maps.Clone(c.strs), maps.Clone(c.arrays)
	c.nest = slices.Clone(c.nest)
	s.queue = append(s.queue, &c)
}

func (s *scanner) explore(st *state) {
	st.nums, st.strs, st.arrays = map[int]value{}, map[int]text{}, map[string]value{}
	st.left = patience
	s.queue = append(s.queue[:0], st)
	for left := perLabel; left > 0 && len(s.queue) > 0 && s.steps < total; {
		s.st, s.queue = s.queue[0], s.queue[1:]
		s.pos, s.halted = s.st.pos, false
		n := 0
		for first := true; n < turn && !s.halted; first = false {
			n++
			s.step(first)
		}
		left -= n
		s.steps += n
		if !s.halted {
			s.st.pos = s.pos
			s.queue = append(s.queue, s.st)
		}
	}
}

// step runs one command. A place where ways meet is left if it was reached
// before, unless this way has only just begun there.
func (s *scanner) step(first bool) {
	s.bad, s.depth = false, 0
	s.space()
	if s.pos >= len(s.src) {
		s.halted = true
		return
	}
	c := s.src[s.pos]
	if (c == '*' || s.joins[s.pos]) && !first {
		if c == '*' {
			if b := s.block(s.pos); b > 0 {
				add(s.falls, b-1, b)
			}
		}
		if !s.new(s.pos) {
			s.halted = true
			return
		}
	}
	switch {
	case c == '\n' || c == ':' || c == '~':
		s.pos++
	case letter(c):
		s.command()
	default: // a label, a comment or text
		s.line()
	}
}

func (s *scanner) command() {
	name := s.word()
	from := s.pos
	if plain := strings.TrimPrefix(name, "_"); plain != name {
		name = plain
	} else if s.subs[name] {
		s.end()
		s.call(name, from, s.pos)
		return
	}
	if !s.known(name) && !s.halted {
		// Any other command only gets read for (name)a b.
		for more := true; more && !s.bad; more = s.comma() {
			if s.textual() {
				s.string()
			} else if !s.wordless() {
				s.number()
			}
		}
		s.bad = true
	}
	if s.bad {
		s.pos = from
		s.end()
	}
}

// wordless skips what is neither a number nor a string.
func (s *scanner) wordless() bool {
	s.space()
	c := s.peek()
	return c == '\n' || c == ':' || c == ';' || c == ','
}

// jump goes to a label.
func (s *scanner) jump(name text) {
	pos, ok := s.at[strings.TrimPrefix(strings.ToLower(name.s), "*")]
	if !name.known || !ok {
		s.halted = true
		return
	}
	add(s.jumps, s.block(s.pos), s.block(pos))
	s.pos = pos
	if !s.new(pos) {
		s.halted = true
		return
	}
	s.line()
}

func (s *scanner) call(name string, args, after int) {
	if len(s.st.nest) >= mostNested {
		s.halted = true
		return
	}
	s.st.nest = append(s.st.nest, frame{args: args, after: after})
	s.jump(text{name, true})
}

// also lets the game go to a label as well as on from here.
func (s *scanner) also(name text) {
	pos, ok := s.at[strings.TrimPrefix(strings.ToLower(name.s), "*")]
	if name.known && ok {
		add(s.jumps, s.block(s.pos), s.block(pos))
		s.fork(pos)
	}
}

// writers are commands that put something the script cannot tell into the
// variables they name; so do those whose names begin with get.
var writers = map[string]bool{
	"btnwait": true, "btnwait2": true, "textbtnwait": true, "selnum": true, "rnd": true, "rnd2": true,
	"input": true, "inputstr": true, "inputnum": true, "cmp": true, "len": true, "mid": true, "isfull": true, "isskip": true,
	"ispage": true, "isdown": true, "fileexist": true, "savefileexist": true, "savetime": true, "date": true,
	"time": true, "split": true, "splitstring": true, "sin": true, "cos": true, "tan": true, "itoa2": true,
	"atoi": true, "intlimit": true, "checkpage": true, "csvread": true, "readfile": true, "cselbtn": true,
}

// known runs the commands that matter here.
func (s *scanner) known(name string) bool {
	switch name {
	case "if", "notif":
		s.condition(name == "notif")
	case "goto":
		s.jump(s.string())
	case "gosub":
		to := s.string()
		s.call(strings.TrimPrefix(to.s, "*"), s.pos, s.pos)
		s.halted = s.halted || !to.known
	case "return":
		s.back()
	case "tablegoto", "tablegosub":
		s.table(name == "tablegosub")
	case "select", "selgosub", "csel":
		for !s.bad {
			s.string()
			if !s.comma() {
				break
			}
			to := s.string()
			if name == "selgosub" {
				s.st.nest = append(s.st.nest, frame{args: s.pos, after: s.pos})
			}
			s.also(to)
			if name == "selgosub" {
				s.st.nest = s.st.nest[:len(s.st.nest)-1]
			}
			if !s.comma() {
				break
			}
		}
		s.halted = name != "selgosub"
	case "skip":
		if n := s.number(); !s.bad {
			s.skip(n)
		}
	case "jumpf", "jumpb":
		i := sort.SearchInts(s.marks, s.pos)
		if name == "jumpb" {
			i--
		}
		if i < 0 || i >= len(s.marks) {
			s.halted = true
			return true
		}
		if s.pos = s.marks[i]; !s.new(s.pos) {
			s.halted = true
		}
	case "for":
		s.loop()
	case "next":
		s.next()
	case "break":
		s.leave()
	case "end", "reset", "game":
		s.halted = true
	case "getparam":
		s.params()
	case "mov", "mov3", "mov4", "mov5", "mov6", "mov7", "mov8", "mov9", "mov10", "movl":
		s.move()
	case "inc", "dec":
		t := s.target()
		op := byte('+')
		if name == "dec" {
			op = '-'
		}
		s.setNum(t, calc(s.readNum(t), op, value{n: 1, known: true}))
	case "add", "sub", "mul", "div", "mod":
		t := s.target()
		if !s.comma() {
			s.bad = true
		} else if t.kind == '$' {
			s.setStr(t, join(s.readStr(t), s.string()))
		} else {
			op := map[string]byte{"add": '+', "sub": '-', "mul": '*', "div": '/', "mod": 'm'}[name]
			a := s.readNum(t)
			s.setNum(t, calc(a, op, s.number()))
		}
	case "itoa":
		t := s.target()
		if !s.comma() {
			s.bad = true
			break
		}
		v := s.number()
		s.setStr(t, text{strconv.Itoa(v.n), v.known})
	default:
		if !writers[name] && !strings.HasPrefix(name, "get") {
			return false
		}
		switch name {
		case "input", "inputstr", "inputnum", "getreg":
			s.asks[s.block(s.pos)] = true
		}
		for !s.bad {
			if c := s.look(); c == '%' || c == '$' || c == '?' {
				t := s.target()
				s.setNum(t, value{})
				s.setStr(t, text{})
			} else if s.textual() {
				s.string()
			} else {
				s.number()
			}
			if !s.comma() {
				break
			}
		}
	}
	return true
}

func (s *scanner) look() byte {
	s.space()
	return s.peek()
}

// move is mov, with as many values as were given.
func (s *scanner) move() {
	t := s.target()
	for i := 0; !s.bad && s.comma(); i++ {
		to := t
		if t.kind != '?' {
			to.n += i
		} else if i > 0 {
			at := strings.LastIndexByte(t.index, ',') + 1
			n, _ := strconv.Atoi(t.index[at:])
			to.index = t.index[:at] + strconv.Itoa(n+i)
		}
		if t.kind == '$' {
			s.setStr(to, s.string())
		} else if v := s.number(); !s.bad {
			v.from = max(v.from, 0)
			s.setNum(to, v)
		}
	}
}

func (s *scanner) table(comeBack bool) {
	if comeBack {
		here := s.pos
		s.end()
		s.st.nest = append(s.st.nest, frame{args: s.pos, after: s.pos})
		s.pos = here
	}
	v := s.number()
	for i := 0; !s.bad && s.comma(); i++ {
		to := s.string()
		if v.known && v.n == i {
			s.jump(to)
			return
		}
		if !v.known {
			s.also(to)
		}
	}
	if comeBack {
		s.st.nest = s.st.nest[:len(s.st.nest)-1]
	}
}

// skip goes a number of lines on or back.
func (s *scanner) skip(n value) {
	if !n.known {
		s.halted = true
		return
	}
	s.pos = s.lines(n.n)
	if s.pos < 0 || !s.new(s.pos) {
		s.halted = true
	}
}

// lines finds the start of a line, counted from this one.
func (s *scanner) lines(n int) int {
	pos := bytes.LastIndexByte(s.src[:min(s.pos, len(s.src))], '\n') + 1
	for ; n > 0; n-- {
		i := bytes.IndexByte(s.src[pos:], '\n')
		if i < 0 {
			return -1
		}
		pos += i + 1
	}
	for ; n < 0; n++ {
		if pos == 0 {
			return -1
		}
		pos = bytes.LastIndexByte(s.src[:pos-1], '\n') + 1
	}
	return pos
}

func (s *scanner) back() {
	nest := s.st.nest
	for len(nest) > 0 && nest[len(nest)-1].loop {
		nest = nest[:len(nest)-1]
	}
	if len(nest) == 0 {
		s.halted = true
		return
	}
	f := nest[len(nest)-1]
	s.st.nest = nest[:len(nest)-1]
	if s.look() == '*' {
		s.jump(s.string())
		return
	}
	s.pos = f.after
}

// params hands a subroutine what stands behind the command that called it.
func (s *scanner) params() {
	i := len(s.st.nest) - 1
	for i >= 0 && s.st.nest[i].loop {
		i--
	}
	for !s.bad {
		c := s.look()
		if pointer := c == 'i' || c == 's'; pointer {
			s.pos++
		}
		t := s.target()
		here := s.pos
		num, str := value{}, text{}
		if i >= 0 && !s.bad {
			f := s.st.nest[i]
			s.pos = f.args
			if c == 'i' || c == 's' {
				v := s.target()
				num = value{n: v.n, known: v.known}
			} else if t.kind == '$' {
				str = s.string()
			} else {
				num = s.number()
			}
			s.comma()
			f.args, s.bad = s.pos, false
			s.st.nest[i] = f
			s.pos = here
		}
		s.setNum(t, num)
		s.setStr(t, str)
		if !s.comma() {
			return
		}
	}
}

func (s *scanner) loop() {
	t := s.target()
	if !s.take("=") {
		s.bad = true
		return
	}
	from := s.number()
	if !s.keyword("to") {
		s.bad = true
		return
	}
	to, step := s.number(), value{n: 1, known: true}
	if s.keyword("step") {
		step = s.number()
	}
	if s.bad {
		return
	}
	f := frame{loop: true, back: s.pos, v: t.n, to: to.n, step: step.n}
	f.open = !t.known || !from.known || !to.known || !step.known || step.n == 0
	if f.open {
		f.to, f.step, from = 0, 0, value{}
	}
	s.setNum(t, value{n: from.n, known: from.known})
	// Coming here again after a goto starts the same loop afresh.
	for i := len(s.st.nest) - 1; i >= 0 && s.st.nest[i].loop; i-- {
		if s.st.nest[i].back == f.back {
			s.st.nest = s.st.nest[:i]
			break
		}
	}
	if len(s.st.nest) >= mostNested {
		s.halted = true
		return
	}
	s.st.nest = append(s.st.nest, f)
	if !f.open && (f.step > 0 && from.n > f.to || f.step < 0 && from.n < f.to) {
		s.leave()
	}
}

func (s *scanner) next() {
	i := len(s.st.nest) - 1
	if i < 0 || !s.st.nest[i].loop {
		return
	}
	f := s.st.nest[i]
	t := target{kind: '%', n: f.v, known: true}
	v := calc(s.readNum(t), '+', value{n: f.step, known: true})
	if f.open || !v.known {
		s.st.nest = s.st.nest[:i]
		return
	}
	s.setNum(t, v)
	if f.step > 0 && v.n > f.to || f.step < 0 && v.n < f.to {
		s.st.nest = s.st.nest[:i]
		return
	}
	s.pos = f.back
}

// leave goes on after the end of the loop.
func (s *scanner) leave() {
	i := len(s.st.nest) - 1
	inside := i >= 0 && s.st.nest[i].loop
	if inside {
		s.st.nest = s.st.nest[:i]
	}
	if s.look() == '*' {
		s.jump(s.string())
		return
	}
	for deep := 0; s.pos < len(s.src); {
		switch c := s.look(); {
		case letter(c):
			switch s.word() {
			case "for":
				deep++
			case "next":
				if deep == 0 {
					return
				}
				deep--
			}
		case c == '"' || c == '`':
			for s.pos++; s.peek() != c && s.peek() != '\n'; s.pos++ {
			}
			if s.peek() == c {
				s.pos++
			}
		case c == ';' || c >= 0x80:
			s.line()
		default:
			s.pos++
		}
	}
	s.halted = true
}

// --- if

// term is one part of a condition: a name that must have been seen, or a
// comparison.
type term struct {
	pos       int
	kind      string
	name      text
	flag      int
	test      test
	yes, open bool // open: it cannot be told
}

func (s *scanner) condition(not bool) {
	var terms []term
	or := false
	for {
		t := s.term()
		if s.bad {
			s.line()
			s.bad = false
			return
		}
		if not {
			t.yes = !t.yes
		}
		terms = append(terms, t)
		if s.take("&") {
			for s.take("&") {
			}
		} else if s.take("|") {
			or = true
			for s.take("|") {
			}
		} else {
			break
		}
	}
	yes, open, flags := !or, false, 0
	for _, t := range terms {
		if t.flag > 0 {
			flags++
		}
		open = open || t.open
		if !t.open && t.yes == or {
			yes = or
		}
	}
	decided := yes == or
	for i, t := range terms {
		if !or && slices.ContainsFunc(slices.Concat(terms[:i], terms[i+1:]), func(o term) bool { return !o.open && !o.yes }) {
			continue // the game does not ask this now
		}
		if t.kind != "" {
			s.ask(t.pos, t.kind, t.name)
		}
		if t.flag > 0 && flags == 1 {
			s.st.left = patience
			for _, k := range s.shows(t.flag) {
				add(s.proofs, s.block(t.pos), proof{t.flag, t.test, k, t.pos})
			}
		}
	}
	if open && !decided {
		here := s.pos
		s.line()
		s.fork(s.pos)
		s.pos = here
	} else if !yes {
		s.line()
	}
}

func (s *scanner) term() term {
	s.space()
	t := term{pos: s.pos}
	from := s.pos
	switch s.word() {
	case "fchk":
		t.kind, t.name, t.open = "file", s.string(), true
		return t
	case "lchk":
		t.kind, t.name, t.open = "label", s.string(), true
		return t
	}
	s.pos = from
	op := func() string {
		s.space()
		for _, op := range []string{">=", "<=", "==", "!=", "<>", "<", ">", "="} {
			if s.take(op) {
				return op
			}
		}
		s.bad = true
		return ""
	}
	if s.textual() {
		a := s.string()
		o := op()
		b := s.string()
		t.open = !a.known || !b.known
		t.yes = compare(strings.Compare(a.s, b.s), o, 0)
		return t
	}
	a := s.number()
	o := op()
	b := s.number()
	t.open = !a.known || !b.known
	t.yes = compare(a.n, o, b.n)
	if a.from > 0 && b.known && b.from == 0 {
		t.flag, t.test = a.from, test{op: o, n: b.n}
	} else if b.from > 0 && a.known && a.from == 0 {
		t.flag, t.test = b.from, test{op: o, n: a.n, flipped: true}
	}
	return t
}

var pictures = regexp.MustCompile(`^(lsp|lsph|lsp2|lsph2|vsp|vsp2|csp|csp2|ld|bg|btn|bsp|spbtn|exbtn|cellcheckspbtn|cellcheckexbtn|strsp|gosub)$`)

// shows tells what the rest of the line does with the pages of a game: it
// draws something for this flag, or goes to some place.
func (s *scanner) shows(flag int) []string {
	here, bad := s.pos, s.bad
	defer func() { s.pos, s.bad = here, bad }()
	var out []string
	own := "flag " + strconv.Itoa(flag)
	for n := 0; n < 50 && s.pos < len(s.src); n++ {
		c := s.look()
		if c == ':' {
			s.pos++
			continue
		}
		if !letter(c) {
			break
		}
		name := s.word()
		switch {
		case s.subs[name] || pictures.MatchString(name):
			out = append(out, own)
		case name == "mov" && s.look() == '$':
			out = append(out, own)
		case name == "goto":
			if to := s.string(); to.known {
				out = append(out, to.s)
			}
		case name == "skip":
			if n := s.number(); n.known {
				out = append(out, "line "+strconv.Itoa(s.lines(n.n)))
			}
		}
		s.end()
	}
	return out
}

// --- what was found

func (s *scanner) result() *Gallery {
	g := &Gallery{
		Files: slices.Sorted(maps.Keys(s.foundFiles)), Labels: slices.Sorted(maps.Keys(s.foundLabels)),
		Flags: map[int]int{}, Border: s.border, Range: s.size, Missing: len(s.missing), Unclear: len(s.unsure),
	}
	for pos := range s.unclear {
		if !s.clear[pos] {
			g.Unclear++
		}
	}
	// How many numbers each block sets back to 0: many at once is a reset.
	zeros := map[int]int{}
	for _, blocks := range s.writes {
		for b, values := range blocks {
			if values[0] {
				zeros[b]++
			}
		}
	}
	// A number set right after something was typed in may stand for a password.
	locked := maps.Clone(s.asks)
	for b := range s.asks {
		for to := range s.jumps[b] {
			locked[to] = true
		}
		for to := range s.falls[b] {
			locked[to] = true
		}
	}
	// set is the one value the story gives a number, or 0.
	set := func(flag int) int {
		if s.vague[flag] {
			return 0
		}
		one := 0
		for b, values := range s.writes[flag] {
			if locked[b] {
				return 0
			}
			for v := range values {
				if v == 0 && (len(values) > 1 || zeros[b] < fewest) || v != 0 && one != 0 && v != one {
					return 0
				}
				if v != 0 {
					one = v
				}
			}
		}
		return one
	}
	// decides gives the flags that a block asks for and does not set, with
	// the value they get, and whether that makes a gallery: each decides
	// something of its own, or one line asks for all of them in a loop. Many
	// lines that lead to the same place are a story that needs them all.
	decides := func(b int) (map[int]int, bool) {
		flags, keys, sites := map[int]int{}, map[string]bool{}, map[int]map[int]bool{}
		for p := range s.proofs[b] {
			v := set(p.flag)
			if v == 0 || p.test.holds(v) == p.test.holds(0) || s.writes[p.flag][b] != nil {
				continue
			}
			flags[p.flag] = v
			keys[p.key] = true
			add(sites, p.pos, p.flag)
		}
		many := len(keys) >= fewest
		for _, asked := range sites {
			many = many || len(asked) >= fewest
		}
		return flags, many
	}
	pages := map[int]bool{}
	for b, names := range s.asked {
		pages[b] = len(names) > 1
	}
	for b := range s.proofs {
		if flags, many := decides(b); many && len(flags) >= fewest {
			maps.Copy(g.Flags, flags)
			pages[b] = true
		}
	}
	// A flag that decides something on the page with the way to a gallery
	// is what hides that way until the game was finished.
	for b := range s.proofs {
		for at, n := b, 0; n < 5; n++ {
			for to := range s.jumps[at] {
				if pages[to] && to != b {
					flags, _ := decides(b)
					maps.Copy(g.Flags, flags)
				}
			}
			if !s.falls[at][at+1] {
				break
			}
			at++
		}
	}
	return g
}
