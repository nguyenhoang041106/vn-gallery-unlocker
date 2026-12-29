package kirikiri

import (
	"strings"
	"testing"
)

const save = "(const) %[\r\n" +
	" \"name\" => \"a \\\"]\\\" \\x01b\",\r\n" +
	" \"speed\" => 0x1.8p0 /* 1.5 ], */,\r\n" +
	" \"data\" => <% 01 ff %>,\r\n" +
	" \"nothing\" => void,\r\n" +
	" \"cg\" => (const) [\r\n  0,\r\n  1,\r\n  (const) %[\r\n  ]\r\n ],\r\n" +
	" \"flag\" => (const) %[\r\n  \"0\" => 0,\r\n  \"3\" => (const) %[\r\n   \"1\" => 0\r\n  ]\r\n ],\r\n" +
	" \"no\" => 0,\r\n" +
	" \"twice\" => 2\r\n]"

func TestSetMarks(t *testing.T) {
	set := func(marks ...Mark) (string, int) {
		t.Helper()
		got, n, err := Set(save, marks)
		if err != nil {
			t.Fatal(err)
		}
		return got, n
	}
	one := func(path ...string) Mark { return Mark{path, "1"} }
	if got, n := set(one("new"), one("no"), one("twice"), one("nothing")); n != 3 ||
		got != strings.Replace(strings.Replace(strings.Replace(save, "\"no\" => 0", "\"no\" => 1", 1), "=> void", "=> 1", 1), "=> 2\r\n]", "=> 2,\r\n \"new\" => 1\r\n]", 1) {
		t.Errorf("%d %s", n, got)
	}
	if got, n := set(one("cg", "0"), one("cg", "1"), one("flag", "0"), one("flag", "3", "1"), one("flag", "3", "2")); n != 4 ||
		got != strings.Replace(strings.Replace(strings.Replace(save, "[\r\n  0,", "[\r\n  1,", 1), "\"0\" => 0", "\"0\" => 1", 1), "\"1\" => 0\r\n", "\"1\" => 1,\r\n   \"2\" => 1\r\n", 1) {
		t.Errorf("%d %s", n, got)
	}
	// A list grows only at its end, with nothing for what is between.
	if got, n := set(one("cg", "2", "x"), one("cg", "5")); n != 2 || !strings.Contains(got, "  (const) %[\r\n   \"x\" => 1\r\n  ],\r\n  void,\r\n  void,\r\n  1\r\n ],") {
		t.Errorf("%d %s", n, got)
	}
	if got, n, err := Set("(const) %[\r\n]", []Mark{one("a"), {[]string{"b c"}, `"x"`}}); err != nil || n != 2 || got != "(const) %[\r\n \"a\" => 1,\r\n \"b c\" => \"x\"\r\n]" {
		t.Errorf("%q %d %v", got, n, err)
	}
	if got, n, err := Set("%[]", []Mark{one("a")}); err != nil || n != 1 || got != "%[\r\n \"a\" => 1\r\n]" {
		t.Errorf("%q %d %v", got, n, err)
	}
	for _, m := range []Mark{one("list", "1"), one("name", "1"), one("cg", "x"), one("cg")} {
		if _, _, err := Set(save, []Mark{m}); err != ErrNotSetUp {
			t.Errorf("%v: %v", m, err)
		}
	}
	for _, bad := range []string{"", "%[", "%[] x", "[]", "%[\"a\" => ]", "%[\"a\" 1]", "%[\"a\" => 1", "%[\"a => 1]", "%[\"a\" => (const) 3]", "%[\"a\" => /* ]"} {
		if _, _, err := Set(bad, []Mark{one("b")}); err != ErrSave {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
