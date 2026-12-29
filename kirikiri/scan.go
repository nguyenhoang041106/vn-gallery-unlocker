package kirikiri

import (
	"errors"
	"hash/maphash"
	"maps"
	"math"
	"slices"
	"strings"
)

// Gallery is what a game's own files ask for and its story sets.
type Gallery struct {
	Marks    []Mark // set by the story, asked for by a gallery
	Pictures []Mark // listed by a gallery add-on this tool knows
	Missing  int    // listed pictures that are not in the game
	Unclear  int    // questions this tool could not follow
}

const (
	fewest   = 3  // marks asked in one place that make it a gallery
	maxCalls = 40 // calls and macros inside each other

	// How many labels a way may pass without a question.
	shortPatience, patience, longPatience = 2, 12, 60

	// How many tags to follow: at a time, from each label, and in all.
	share, perLook, perStart, total = 300, 600, 30000, 8000000

	mostWays = 3000
)

// way is one way the story can go.
type way struct {
	code   *script
	at     int
	block  int
	vars   *object
	frames []frame
	left   int // labels it may still pass without a question
}

type frame struct {
	code  *script
	at    int
	args  *object // of a macro, or nil for a call
	block int
}

type place struct {
	code int
	hash uint64
}

type question struct {
	at    int
	key   string
	about *expr
}

type scanner struct {
	kagReader
	files  map[string]bool // what the game holds
	texts  map[string]string
	kag    map[string]*script
	tjs    map[string]*expr
	m      *machine
	now    *way
	queue  []*way
	been   map[place]bool
	joins  map[int]bool
	steps  int
	halted bool
	seed   maphash.Seed

	first   map[*script]int             // the first block of each file
	asked   map[int]map[string]question // by block
	writes  map[string]map[int]map[string]bool
	vagueTo map[string]bool
	falls   map[int]map[int]bool
	jumps   map[int]map[int]bool
	asks    map[int]bool // blocks that have something typed in
	clear   map[int]bool
	unclear map[int]bool
	tables  map[string]any // lists made when the game starts

	addOn *object // the list of the CGMode add-on
}

// Scan reads the scripts of a game, given the names of all its files.
func Scan(names []string, read func(name string) ([]byte, error)) (*Gallery, error) {
	s := &scanner{
		kagReader: kagReader{macros: map[string]*script{}},
		files:     map[string]bool{}, texts: map[string]string{}, kag: map[string]*script{}, tjs: map[string]*expr{},
		been: map[place]bool{}, joins: map[int]bool{}, seed: maphash.MakeSeed(), first: map[*script]int{},
		asked: map[int]map[string]question{}, writes: map[string]map[int]map[string]bool{}, vagueTo: map[string]bool{},
		falls: map[int]map[int]bool{}, jumps: map[int]map[int]bool{}, asks: map[int]bool{},
		clear: map[int]bool{}, unclear: map[int]bool{}, tables: map[string]any{},
	}
	var compiled error
	for _, name := range names {
		name = Base(name)
		s.files[name] = true
		ending := name[strings.LastIndexByte(name, '.')+1:]
		if ending != "ks" && ending != "tjs" && name != "cglist.csv" {
			continue
		}
		data, err := read(name)
		if err != nil {
			return nil, err
		}
		text, err := Script(data)
		if errors.Is(err, ErrCompiled) && ending == "tjs" {
			continue
		} else if errors.Is(err, ErrCompiled) {
			compiled = err
			continue
		} else if err != nil {
			return nil, err
		}
		s.texts[name] = text
	}
	s.m = newMachine(s.exists)
	s.m.load = func(name string) *expr { return s.tjs[Base(name)] }
	order := slices.Sorted(maps.Keys(s.texts))
	for _, name := range order {
		if strings.HasSuffix(name, ".tjs") {
			s.tjs[name] = parseScript(s.texts[name])
		} else if strings.HasSuffix(name, ".ks") {
			s.kag[name] = s.read(name, s.texts[name])
		}
	}
	if len(s.kag) == 0 && compiled != nil {
		return nil, compiled
	}
	for _, name := range order {
		s.collect(s.tjs[name])
	}
	block := 0
	for _, name := range order {
		if code := s.kag[name]; code != nil {
			s.first[code] = block
			block = code.finish(block)
			for _, c := range code.cmds {
				s.collect(c.code)
			}
		}
	}
	for _, code := range s.macros {
		code.finish(0)
		for _, c := range code.cmds {
			s.collect(c.code)
		}
	}
	s.m.wrote, s.m.asked, s.m.jump = s.wrote, func(v any) { s.question(v, 0, true) }, s.sent
	if code := s.kag["first.ks"]; code != nil {
		s.explore(code, 0, longPatience, 10*perStart)
	}
	// A short look from every label first, then a long one, where the marks
	// are asked for before anywhere else.
	var all []*script
	for _, name := range order {
		if code := s.kag[name]; code != nil {
			all = append(all, code)
		}
	}
	for _, long := range []bool{false, true} {
		s.been = map[place]bool{}
		for _, code := range all {
			s.exploreAll(code, long)
		}
		asks := map[*script]int{}
		for _, code := range all {
			for b := s.first[code]; b <= s.first[code]+len(code.names); b++ {
				asks[code] -= len(s.asked[b])
			}
		}
		slices.SortStableFunc(all, func(a, b *script) int { return asks[a] - asks[b] })
	}
	return s.result(), nil
}

func (s *scanner) exploreAll(code *script, long bool) {
	left, most := shortPatience, perLook
	if long {
		left, most = patience, perStart
	}
	s.explore(code, 0, left, most)
	for _, label := range code.names {
		s.explore(code, code.labels[label], left, most)
	}
}

// collect keeps the functions of a script, wherever they are made.
func (s *scanner) collect(e *expr) {
	if e == nil {
		return
	}
	for _, x := range e.list {
		if x != nil && x.op == "define" {
			s.m.funcs[x.name] = x.list[0]
		}
		if x != nil && x.op == "{" {
			s.collect(x)
		}
	}
}

func (s *scanner) exists(name string) bool { return s.files[Base(name)] }

// picture tells whether the game holds a picture of this name.
func (s *scanner) picture(name string) bool {
	if s.exists(name) {
		return true
	}
	for _, ending := range []string{".png", ".jpg", ".jpeg", ".tlg", ".tlg5", ".tlg6", ".bmp", ".eri", ".jif", ".dib", ".jxr", ".pimg", ".psd", ".stand", ".event", ".webp"} {
		if s.exists(name + ending) {
			return true
		}
	}
	return false
}

// --- following the story

func (s *scanner) explore(code *script, at, patience, left int) {
	start := patience == longPatience
	w := &way{code: code, at: at, vars: dict(!start), left: patience}
	if len(code.cmds) == 0 {
		return
	}
	w.block = s.first[code]
	if at < len(code.blocks) {
		w.block = code.blocks[at]
	}
	w.vars.m["f"], w.vars.m["tf"] = dict(!start), dict(!start)
	if !start {
		done := map[*object]*object{}
		for name, v := range s.tables {
			w.vars.m[name] = copyValue(v, done)
		}
	}
	s.queue = append(s.queue[:0], w)
	for left > 0 && len(s.queue) > 0 && s.steps < total {
		s.now, s.queue = s.queue[0], s.queue[1:]
		s.halted = false
		s.m.vars, s.m.local = s.now.vars, nil
		n := 0
		for first := true; n < share && !s.halted; first = false {
			s.m.steps = 0
			s.step(first)
			n += 1 + s.m.steps/8
		}
		s.now.vars = s.m.vars
		if start {
			s.remember()
		}
		left -= n
		s.steps += n
		if !s.halted {
			s.queue = append(s.queue, s.now)
		}
	}
}

// remember keeps the lists that the game makes when it starts, because the
// rest of the story leans on them.
func (s *scanner) remember() {
	for name, v := range s.m.vars.m {
		if o, ok := v.(*object); ok && s.tables[name] == nil && name != "f" && name != "tf" && name != "mp" {
			s.tables[name] = copyValue(o, map[*object]*object{})
		}
	}
}

func (s *scanner) step(first bool) {
	w := s.now
	for w.at >= len(w.code.cmds) {
		if len(w.frames) == 0 || w.frames[len(w.frames)-1].args == nil {
			s.halted = true
			return
		}
		s.pop()
	}
	c := &w.code.cmds[w.at]
	if c.name == "*" {
		if to := w.code.blocks[w.at]; len(w.frames) == 0 || w.frames[len(w.frames)-1].args == nil {
			if to != w.block {
				put(s.falls, w.block, to)
			}
			w.block = to
		}
	}
	if (c.name == "*" || s.joins[c.at]) && !first && !s.fresh(w) {
		s.halted = true
		return
	}
	w.at++
	s.tag(c)
}

func (s *scanner) pop() {
	w := s.now
	f := w.frames[len(w.frames)-1]
	w.frames = w.frames[:len(w.frames)-1]
	w.code, w.at, w.block = f.code, f.at, f.block
	s.args()
}

// args puts the arguments of the macro the story is in where scripts look.
func (s *scanner) args() {
	w := s.now
	for i := len(w.frames) - 1; i >= 0; i-- {
		if w.frames[i].args != nil {
			s.m.vars.m["mp"] = w.frames[i].args
			return
		}
	}
	s.m.vars.m["mp"] = dict(false)
}

// fresh tells whether the story comes here in a new way.
func (s *scanner) fresh(w *way) bool {
	c := w.code.cmds[min(w.at, len(w.code.cmds)-1)]
	if c.name == "*" {
		if w.left--; w.left < 0 {
			return false
		}
	}
	h := newHash(s.seed)
	h.value(w.vars, 0)
	for _, f := range w.frames {
		h.number(uint64(f.at))
		if f.at < len(f.code.cmds) {
			h.number(uint64(f.code.cmds[f.at].at))
		}
	}
	p := place{c.at*2 + yesInt(w.at < len(w.code.cmds)), h.sum}
	if s.been[p] {
		return false
	}
	s.been[p] = true
	return true
}

func yesInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// also lets the story go on in a second way, from after this tag.
func (s *scanner) also() *way {
	w := *s.now
	w.vars, _ = s.m.copy()
	w.frames = slices.Clone(w.frames)
	return &w
}

func (s *scanner) send(w *way) {
	if w.at < len(w.code.cmds) {
		s.joins[w.code.cmds[w.at].at] = true
	}
	if len(s.queue) < mostWays && s.fresh(w) {
		s.queue = append(s.queue, w)
	}
}

// in does something on another way and comes back.
func (s *scanner) in(w *way, do func()) {
	now, vars, halted := s.now, s.m.vars, s.halted
	s.now, s.m.vars, s.halted = w, w.vars, false
	s.args()
	do()
	w.vars = s.m.vars
	halt := s.halted
	s.now, s.m.vars, s.halted = now, vars, halted
	if !halt {
		s.send(w)
	}
}

func put[K, V comparable](m map[K]map[V]bool, k K, v V) {
	if m[k] == nil {
		m[k] = map[V]bool{}
	}
	m[k][v] = true
}

// --- tags

func (s *scanner) tag(c *command) {
	w := s.now
	switch c.name {
	case "*", "":
		return
	case "iscript":
		s.m.run(c.code)
		s.addOnList()
		return
	case "else", "elsif":
		// Reached from above: the part before it was the right one.
		s.toEnd()
		return
	case "endif", "endignore":
		return
	}
	args := s.values(c)
	if cond, ok := args.m["cond"]; ok {
		v := s.reckon(cond)
		yes, known := truth(v)
		if !known {
			key := ""
			if c.name == "jump" {
				key = join("jump", texts(args.m["storage"]), texts(args.m["target"]))
			}
			s.questionAt(v, c.at, key, true)
			// The way that leaves the tag out.
			other := s.also()
			s.send(other)
		} else if !yes {
			return
		}
		delete(args.m, "cond")
	}
	if code := s.macros[c.name]; code != nil {
		if len(w.frames) < maxCalls {
			w.frames = append(w.frames, frame{w.code, w.at, args, w.block})
			w.code, w.at = code, 0
			s.args()
		}
		return
	}
	switch c.name {
	case "if", "ignore":
		s.branch(w.at-1, args.m["exp"], c.name == "ignore")
	case "eval", "emb", "trace":
		v := s.reckon(args.m["exp"])
		if c.name == "emb" {
			s.questionAt(v, c.at, "", false)
		}
		s.addOnList()
	case "jump":
		s.leave(args.m["storage"], args.m["target"], false)
	case "call":
		s.leave(args.m["storage"], args.m["target"], true)
	case "return":
		for len(w.frames) > 0 {
			call := w.frames[len(w.frames)-1].args == nil
			s.pop()
			if call {
				if args.m["storage"] != nil || args.m["target"] != nil {
					s.leave(args.m["storage"], args.m["target"], false)
				}
				return
			}
		}
		s.halted = true
	case "s", "gotostart", "close":
		s.halted = true
	case "edit", "input", "commit":
		s.asks[w.block] = true
	default:
		s.link(args)
	}
}

func texts(v any) string {
	t, ok := toText(v)
	if v == nil || !ok {
		return ""
	}
	return strings.ToLower(t)
}

// link follows what the player can press.
func (s *scanner) link(args *object) {
	storage, target := args.m["storage"], args.m["target"]
	goes := target != nil
	if t := texts(storage); t != "" && s.file(t) != nil {
		goes = true
	}
	if !goes && args.m["exp"] == nil {
		return
	}
	s.in(s.also(), func() {
		if args.m["exp"] != nil {
			s.reckon(args.m["exp"])
		}
		if !goes {
			s.halted = true
			return
		}
		s.leave(storage, target, false)
	})
}

func (s *scanner) file(name string) *script {
	name = Base(name)
	if code := s.kag[name]; code != nil {
		return code
	}
	return s.kag[name+".ks"]
}

// leave goes to a label of this file or another.
func (s *scanner) leave(storage, target any, call bool) {
	w := s.now
	code := w.code
	for i := len(w.frames) - 1; i >= 0 && w.frames[i].args != nil; i-- {
		code = w.frames[i].code
	}
	if t, ok := toText(storage); storage != nil && ok && t != "" {
		code = s.file(t)
	} else if later(storage) {
		s.halted = true
		return
	}
	at := 0
	if t, ok := toText(target); target != nil && ok && t != "" && code != nil {
		if t[0] != '*' {
			t = "*" + t
		}
		if at, ok = code.labels[t]; !ok {
			code = nil
		}
	} else if target != nil && !ok {
		code = nil
	}
	if code == nil {
		// Nobody knows where to, or it is not there.
		s.halted = !call
		return
	}
	to := s.first[code]
	if at < len(code.blocks) {
		to = code.blocks[at]
	}
	if call {
		if len(w.frames) >= maxCalls {
			s.halted = true
			return
		}
		w.frames = append(w.frames, frame{w.code, w.at, nil, w.block})
	} else {
		for len(w.frames) > 0 && w.frames[len(w.frames)-1].args != nil {
			w.block = w.frames[len(w.frames)-1].block
			w.frames = w.frames[:len(w.frames)-1]
		}
	}
	put(s.jumps, w.block, to)
	w.code, w.at, w.block = code, at, to
	s.args()
	if at < len(code.cmds) && at == 0 {
		s.joins[code.cmds[0].at] = true
	}
}

// sent is a script that sends the story elsewhere.
func (s *scanner) sent(storage, target any) {
	s.in(s.also(), func() { s.leave(storage, target, false) })
}

// branch goes into a condition, past it, or both ways.
func (s *scanner) branch(at int, exp any, not bool) {
	w := s.now
	for {
		c := w.code.cmds[at]
		v := s.reckon(exp)
		yes, known := truth(v)
		if known && yes != not {
			w.at = at + 1
			return
		}
		next, ok := w.code.ends[at]
		if !ok {
			next = len(w.code.cmds) - 1
		}
		if !known {
			s.questionAt(v, c.at, "", s.matters(w.code, at+1))
			into := s.also()
			into.at = at + 1
			s.send(into)
		}
		w.at = next + 1
		if w.code.cmds[next].name != "elsif" {
			break
		}
		at, not = next, false
		exp = s.values(&w.code.cmds[next]).m["exp"]
	}
	if w.at < len(w.code.cmds) {
		s.joins[w.code.cmds[w.at].at] = true
	}
}

// toEnd goes past the parts of a condition that are left.
func (s *scanner) toEnd() {
	w := s.now
	at := w.at - 1
	for {
		next, ok := w.code.ends[at]
		if !ok {
			return
		}
		at = next
		w.at = next + 1
	}
}

// matters tells whether a condition holds more than words to read.
func (s *scanner) matters(code *script, at int) bool {
	for deep := 0; at < len(code.cmds); at++ {
		switch code.cmds[at].name {
		case "if", "ignore":
			deep++
		case "endif", "endignore":
			if deep--; deep < 0 {
				return false
			}
		case "", "*", "r", "l", "p", "cm", "er", "ct", "else", "elsif", "font", "resetfont", "ruby", "ch", "wait", "style", "resetstyle", "emb", "eval", "nowait", "endnowait":
		default:
			return true
		}
	}
	return false
}

// values works out the attributes of a tag.
func (s *scanner) values(c *command) *object {
	out := dict(false)
	var outer *object
	for i := len(s.now.frames) - 1; i >= 0; i-- {
		if outer = s.now.frames[i].args; outer != nil {
			break
		}
	}
	for _, a := range c.attrs {
		if a.name == "*" {
			if outer != nil {
				for k, v := range outer.m {
					out.m[k] = v
				}
			}
			continue
		}
		var v any = a.value
		switch a.kind {
		case '&':
			v = s.reckon(a.value)
			s.questionAt(v, c.at, "", true)
		case '%':
			name, usual, has := strings.Cut(a.value, "|")
			v = nil
			if outer != nil {
				v = outer.m[strings.ToLower(name)]
				if v == nil && !has {
					if _, given := outer.m[strings.ToLower(name)]; !given {
						continue
					}
				} else if v == nil || v == any(void{}) {
					v = usual
				}
			}
		}
		out.m[a.name] = v
	}
	return out
}

// reckon works out an expression that stands in a text.
func (s *scanner) reckon(v any) any {
	switch v := v.(type) {
	case string:
		return s.m.eval(parseExpr(v))
	case int64, float64, void:
		return v
	}
	return nil
}

// --- what is asked and what is set

func (s *scanner) question(v any, at int, matters bool) {
	if at == 0 && s.now.at > 0 && s.now.at <= len(s.now.code.cmds) {
		at = s.now.code.cmds[s.now.at-1].at
	}
	s.questionAt(v, at, "", matters)
}

func (s *scanner) questionAt(v any, at int, key string, matters bool) {
	if !later(v) {
		return
	}
	s.now.left = max(s.now.left, patience)
	e := v.(*expr)
	for _, p := range paths(e) {
		if vague(p) {
			s.unclear[at] = true
			return
		}
	}
	s.clear[at] = true
	if !matters {
		return
	}
	if s.asked[s.now.block] == nil {
		s.asked[s.now.block] = map[string]question{}
	}
	s.asked[s.now.block][join(key, e.text, string(rune(at)))] = question{at, key, e}
}

func (s *scanner) wrote(path []string, v any) {
	name := join(path...)
	if vague(name) {
		return
	}
	if later(v) {
		// Something like a count: what does it make of a mark not set yet?
		one := resolve(v, func(p string) any {
			if p == name {
				return void{}
			}
			return nil
		})
		again := resolve(v, func(p string) any {
			if p == name {
				return one
			}
			return nil
		})
		a, okA := truth(one)
		b, okB := truth(again)
		if !okA || !okB || a != b {
			v = nil
		} else {
			v = one
		}
	}
	text, ok := literal(v)
	if !ok {
		s.vagueTo[name] = true
		return
	}
	if v == any(void{}) || v == any("") || v == any(int64(0)) {
		text = ""
	}
	if s.writes[name] == nil {
		s.writes[name] = map[int]map[string]bool{}
	}
	put(s.writes[name], s.now.block, text)
}

// addOnList looks for the list of the CGMode add-on.
func (s *scanner) addOnList() {
	cg, _ := s.m.vars.m["cg"].(*object)
	if s.addOn != nil || cg == nil || cg.list {
		return
	}
	if list, ok := cg.m["cg_storage"].(*object); ok && list.list && !list.open {
		s.addOn = copyValue(list, map[*object]*object{}).(*object)
	}
}

// --- the result

func (s *scanner) result() *Gallery {
	g := &Gallery{}
	for at := range s.unclear {
		if !s.clear[at] {
			g.Unclear++
		}
	}
	found := map[string]string{}
	pages := map[int]bool{}
	set := s.set()
	for b := range s.asked {
		if marks, many := s.decides(b, set); many {
			maps.Copy(found, marks)
			pages[b] = true
		}
	}
	// onward goes on from a block to those the story falls into.
	onward := func(b int, do func(b int)) {
		for range 5 {
			do(b)
			next := slices.Collect(maps.Keys(s.falls[b]))
			if len(next) == 0 {
				break
			}
			b = slices.Min(next)
		}
	}
	reach := func(b int) map[int]bool {
		out := map[int]bool{}
		onward(b, func(b int) {
			for to := range s.jumps[b] {
				onward(to, func(b int) { out[b] = true })
			}
		})
		return out
	}
	// More pages of the same file, and what hides the way to a page until
	// the story was finished.
	galleries := maps.Clone(pages)
	for b := range s.asked {
		if pages[b] {
			continue
		}
		for to := range reach(b) {
			if !galleries[to] || to == b {
				continue
			}
			marks, _ := s.decides(b, set)
			maps.Copy(found, marks)
		}
	}
	s.lists(g)
	for _, m := range g.Pictures {
		delete(found, join(m.Path...))
	}
	for path, value := range found {
		g.Marks = append(g.Marks, Mark{strings.Split(path, "\x00"), value})
	}
	slices.SortFunc(g.Marks, func(a, b Mark) int { return slices.Compare(a.Path, b.Path) })
	return g
}

// set gives the one value the story gives a mark, or "".
func (s *scanner) set() func(path string) string {
	// How many marks each block takes back: many at once is a reset.
	wiped := map[int]int{}
	for _, blocks := range s.writes {
		for b, values := range blocks {
			if values[""] {
				wiped[b]++
			}
		}
	}
	// A mark set right after something was typed in may stand for a password.
	locked := maps.Clone(s.asks)
	for b := range s.asks {
		maps.Copy(locked, s.jumps[b])
		maps.Copy(locked, s.falls[b])
	}
	passed := s.passed()
	return func(path string) string {
		if passed[path] {
			return "1"
		}
		if s.vagueTo[path] {
			return ""
		}
		one := ""
		for b, values := range s.writes[path] {
			if locked[b] {
				return ""
			}
			for v := range values {
				if v == "" && (len(values) > 1 || wiped[b] < fewest && !s.once(path, b)) || v != "" && one != "" && v != one {
					return ""
				}
				if v != "" {
					one = v
				}
			}
		}
		return one
	}
}

// once tells a block that only gives a mark its first value: it asks whether
// there is none yet.
func (s *scanner) once(path string, b int) bool {
	for _, q := range s.asked[b] {
		if ps := paths(q.about); len(ps) == 1 && ps[0] == path && (strings.Contains(q.about.text, "void") || strings.Contains(q.about.text, "typeof")) {
			return true
		}
	}
	return false
}

// passed gives the marks the engine itself makes for each label.
func (s *scanner) passed() map[string]bool {
	out := map[string]bool{}
	on := false
	for line := range strings.Lines(s.texts["config.tjs"]) {
		name, value, ok := strings.Cut(strings.TrimLeft(line, "; \t"), "=")
		if ok && strings.TrimSpace(name) == "autoRecordPageShowing" {
			on = strings.HasPrefix(strings.TrimSpace(value), "true")
		}
	}
	if on {
		for file, code := range s.kag {
			for _, label := range code.names {
				out["trail_"+strings.TrimSuffix(file, ".ks")+"_"+strings.TrimPrefix(label, "*")] = true
			}
		}
	}
	return out
}

// decides gives the marks that a block asks for and does not set, and whether
// that makes a gallery: each decides something of its own, or one line asks
// for all of them in a loop. Many lines that lead to the same place are a
// story that needs them all.
func (s *scanner) decides(b int, set func(string) string) (map[string]string, bool) {
	marks, keys, sites := map[string]string{}, map[string]bool{}, map[int]map[string]bool{}
	alone := map[string]bool{}
	for _, q := range s.asked[b] {
		asked := paths(q.about)
		values := map[string]any{}
		for _, p := range asked {
			if text := set(p); text != "" {
				values[p] = value(text)
			}
		}
		for p := range values {
			written := false
			for v := range s.writes[p][b] {
				written = written || v != ""
			}
			if written || !changes(q.about, p, values) {
				continue
			}
			text := set(p)
			marks[p] = text
			if len(asked) == 1 {
				alone[p] = true
				if q.key == "" {
					keys[p] = true
				} else {
					keys[q.key] = true
				}
				put(sites, q.at, p)
			}
		}
	}
	many := len(keys) >= fewest
	for _, asked := range sites {
		many = many || len(asked) >= fewest
	}
	return marks, many && len(alone) >= fewest
}

// changes tells whether one mark makes a difference to a question, with all
// the others set or none.
func changes(about *expr, path string, values map[string]any) bool {
	for _, others := range []bool{false, true} {
		with := func(on bool) any {
			return resolve(about, func(p string) any {
				if p == path && !on || p != path && !others {
					return void{}
				}
				if v, ok := values[p]; ok {
					return v
				}
				return void{}
			})
		}
		if !same(with(true), with(false), 0) {
			return true
		}
	}
	return false
}

// value reads back what literal wrote.
func value(text string) any {
	if e := parseExpr(text); e != nil && e.op == "val" {
		return e.val
	}
	e := parseExpr(text)
	return newMachine(nil).eval(e)
}

// lists adds what the add-ons this tool knows list.
func (s *scanner) lists(g *Gallery) {
	if s.addOn != nil {
		s.addOnPictures(g, s.addOn, []string{"cg_flag"})
	}
	list, ok := s.texts["cglist.csv"]
	if !ok {
		return
	}
	uses := false
	for name, text := range s.texts {
		uses = uses || strings.HasSuffix(name, ".tjs") && (strings.Contains(text, `"cg_"`) || strings.Contains(text, "'cg_'"))
	}
	if !uses {
		return
	}
	done := map[string]bool{}
	for line := range strings.Lines(list) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		cells := strings.Split(line, ",")
		for _, name := range cells[1:] {
			if name = strings.Trim(strings.TrimSpace(name), `"`); name == "" || done[strings.ToUpper(name)] {
				continue
			}
			done[strings.ToUpper(name)] = true
			if s.picture(name) {
				g.Pictures = append(g.Pictures, Mark{[]string{"cg_" + method(name, "toUpperCase", nil).(string)}, "1"})
			} else {
				g.Missing++
			}
		}
	}
}

func (s *scanner) addOnPictures(g *Gallery, list *object, path []string) {
	for i, x := range list.items {
		here := append(slices.Clone(path), literalKey(i))
		switch x := x.(type) {
		case string:
			if s.picture(x) {
				g.Pictures = append(g.Pictures, Mark{here, "1"})
			} else {
				g.Missing++
			}
		case *object:
			if x.list && len(path) < 3 {
				s.addOnPictures(g, x, here)
			}
		}
	}
}

func literalKey(i int) string {
	s, _ := toText(int64(i))
	return s
}

// --- telling two states of a story apart

type hasher struct {
	seed maphash.Seed
	sum  uint64
}

func newHash(seed maphash.Seed) *hasher { return &hasher{seed: seed, sum: 1469598103934665603} }

func (h *hasher) number(n uint64) {
	h.sum = (h.sum ^ n) * 1099511628211
	h.sum ^= h.sum >> 29
}

func (h *hasher) value(v any, deep int) {
	switch v := v.(type) {
	case nil:
		h.number(1)
	case void:
		h.number(2)
	case int64:
		h.number(3)
		h.number(uint64(v))
	case float64:
		h.number(4)
		h.number(math.Float64bits(v))
	case string:
		h.number(5)
		h.number(maphash.String(h.seed, v))
	case *expr:
		h.number(6)
		h.number(maphash.String(h.seed, v.op+v.name+v.text))
	case *object:
		h.number(7)
		if deep > 8 {
			return
		}
		if v.list {
			for _, x := range v.items {
				h.value(x, deep+1)
			}
			return
		}
		sum := uint64(0)
		for k, x := range v.m {
			one := newHash(h.seed)
			one.number(maphash.String(h.seed, k))
			one.value(x, deep+1)
			sum += one.sum
		}
		h.number(sum)
	}
}
