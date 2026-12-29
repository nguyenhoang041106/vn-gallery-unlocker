package kirikiri

import "testing"

func TestExpressions(t *testing.T) {
	m := newMachine(func(name string) bool { return name == "ev01.png" })
	m.run(parseScript(`
// what a game would set up
var cg = %[], list = ["a", 'b' , "c"]; /* and
more */
cg.count = 3; cg["x" + 1] = [1, [2, 3], %[y:4, "z" => 5]];
function name(i, pad = "_") { var s = "ev"; if (i < 10) s += "0"; return s + pad.substr(0, 0) + i; }
var total = 0, n = 0;
for (var i = 0; i < 5; i++) { if (i == 3) continue; total += i; }
while (true) { if (++n >= 7) break; }
do { n--; } while (n > 5);
list.add("d"); nobody.show(list*, 1); list[5] = "f";
total = 100 if total == 7;
class Thing extends Other { function name() { return "wrong"; } var q; property p { getter() { return 1; } } }
switch (n) { case 5: n = 55; break; default: n = 1; }
try { n++; } catch (e) { n = 0; }
`))
	for text, want := range map[string]any{
		"1 + 2 * 3 - 4":                          int64(3),
		`"a" + 1 + 2`:                            "a12",
		"7 \\ 2 + 7 % 4":                         int64(6),
		"7 / 2":                                  3.5,
		"0x10 | 1 << 2":                          int64(20),
		"1 && 0 || 2 > 1":                        int64(1),
		"!void":                                  int64(1),
		`void == "" && void == 0`:                int64(1),
		"void === 0":                             int64(0),
		`"abc" ? 1 : 2`:                          int64(2),
		`"12" ? 1 : 2`:                           int64(1),
		"cg.count":                               int64(3),
		"cg.x1[1][0]":                            int64(2),
		"cg.x1[2].y + cg.x1[2].z":                int64(9),
		"cg.nothing":                             void{},
		"list.count":                             int64(6),
		"list[4]":                                void{},
		`list.find("d")`:                         int64(3),
		"name(7)":                                "ev07",
		"name(12)":                               "ev12",
		"total":                                  int64(100),
		"n":                                      int64(56),
		"someone.else(3)":                        nil,
		"nobody":                                 nil,
		"nobody && 0":                            int64(0),
		`"%03d_%s".sprintf(5, 2)`:                "005_2",
		`"hello".length`:                         int64(5),
		`"hello".substr(1,3)`:                    "ell",
		`"Hello".toLowerCase()`:                  "hello",
		`"a,b".split(",")[1]`:                    "b",
		`(string)5 + int "07"`:                   "57",
		"(int)3.9":                               int64(3),
		`Storages.isExistentStorage("ev01.png")`: int64(1),
		`Storages.isExistentStorage("gone.png")`: int64(0),
		`Storages.chopStorageExt("a/ev01.png")`:  "a/ev01",
		`typeof 1`:                               "Integer",
		"(1, 2)":                                 int64(2),
		"-3 + +1":                                int64(-2),
		`"\x41\n'"`:                              "A\n'",
		`cg["count"]`:                            int64(3),
		"global.cg.count":                        int64(3),
		"sf.a":                                   nil,
		"5 incontextof cg":                       int64(5),
	} {
		if got := m.settle(m.eval(parseExpr(text))); got != want {
			t.Errorf("%s = %#v, want %#v", text, got, want)
		}
	}
	for _, bad := range []string{"", "1 +", "(1", "[1", `"abc`, "a.", "%[1", "1 2"} {
		if e := parseExpr(bad); e != nil {
			t.Errorf("%q was taken for an expression", bad)
		}
	}
	m.run(parseScript("for (;;) {} function f() { return f(); } f();"))
	m.run(parseScript("for ("))
	m.run(parseScript("var a = ) what;\nfunction after() { return 8; }\nvar b = after();"))
	if v := m.eval(parseExpr("b")); v != int64(8) {
		t.Errorf("after a mistake: %v", v)
	}
}

func TestKeptValues(t *testing.T) {
	m := newMachine(func(string) bool { return false })
	var wrote []string
	m.wrote = func(path []string, v any) {
		s := ""
		for _, p := range path {
			s += "/" + p
		}
		if text, ok := literal(v); ok {
			s += " " + text
		} else {
			s += " ?"
		}
		wrote = append(wrote, s)
	}
	m.run(parseScript(`
sf.a = true; sf.b['x' + 1] = "yes"; sf.n++; sf.t = !sf.t; kag.sflags.c = 1; global.sf.d = void;
sf.list = [0, 1]; f.q = sf.a; sf['cg' + unknown] = 1; delete sf.e; sf.p |= 4;
`))
	want := []string{"/a 1", `/b/x1 "yes"`, "/n ?", "/t ?", "/c 1", "/d void", "/list/0 0", "/list/1 1", "/\x01 1", "/e void", "/p ?"}
	if len(wrote) != len(want) {
		t.Fatalf("%q", wrote)
	}
	for i := range want {
		if wrote[i] != want[i] {
			t.Errorf("%q, want %q", wrote[i], want[i])
		}
	}
	v := m.eval(parseExpr("f.q && sf.b.x1 == 'yes' ? 'open' : 'shut'"))
	asked := paths(v)
	if len(asked) != 2 || asked[0] != join("a") || asked[1] != join("b", "x1") {
		t.Fatalf("%v %q", v, asked)
	}
	answer := func(a, b any) any {
		return resolve(v, func(path string) any {
			if path == join("a") {
				return a
			}
			return b
		})
	}
	if a, b, c := answer(int64(1), "yes"), answer(void{}, "yes"), answer("1", "no"); a != "open" || b != "shut" || c != "shut" {
		t.Errorf("%v %v %v", a, b, c)
	}
	m.run(parseScript(`
function seen(i) { if (sf.cg[i] == 1) return "ev" + i; return "none"; }
if (sf.one) { tf.x = 1; tf.y = 5; } else { tf.x = 2; tf.y = 5; }
if (someone) tf.z = 1;
for (var i = 0; i < sf.count; i++) tf.w = i;
`))
	on := func(text string, on any) any {
		return resolve(m.eval(parseExpr(text)), func(string) any { return on })
	}
	if a, b := on("seen(3)", int64(1)), on("seen(3)", void{}); a != "ev3" || b != "none" {
		t.Errorf("%v %v", a, b)
	}
	if got := paths(m.eval(parseExpr("seen(3)"))); len(got) != 1 || got[0] != join("cg", "3") {
		t.Errorf("%q", got)
	}
	if a, b := on("tf.x", int64(1)), on("tf.x", void{}); a != int64(1) || b != int64(2) {
		t.Errorf("%v %v", a, b)
	}
	if a, b, c := m.eval(parseExpr("tf.y")), m.eval(parseExpr("tf.z")), m.eval(parseExpr("tf.w")); a != int64(5) || b != nil || c != nil {
		t.Errorf("%v %v %v", a, b, c)
	}
	if a, b := on("typeof sf.q == 'undefined'", void{}), on("typeof sf.q == 'undefined'", int64(1)); a != int64(1) || b != int64(0) {
		t.Errorf("%v %v", a, b)
	}
	// A list in the save is asked in a way this tool can't name.
	if got := paths(m.eval(parseExpr("sf.list.find('a') >= 0"))); len(got) != 1 || !vague(got[0]) {
		t.Errorf("%q", got)
	}
}
