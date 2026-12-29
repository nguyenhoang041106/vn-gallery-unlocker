package tyrano

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"unicode/utf16"
)

func u(s string) []uint16 { return utf16.Encode([]rune(s)) }
func s(u []uint16) string { return string(utf16.Decode(u)) }

func TestEscapesLikeABrowser(t *testing.T) {
	for plain, want := range map[string]string{
		`{"a b":"é"}`:      "%7B%22a%20b%22%3A%22%E9%22%7D",
		"あ":                "%u3042",
		"AZaz09@*_+-./":    "AZaz09@*_+-./",
		"😀":                "%uD83D%uDE00",
		"100%\n":           "100%25%0A",
		"~'()!,;:&=$#[]\\": "%7E%27%28%29%21%2C%3B%3A%26%3D%24%23%5B%5D%5C",
	} {
		if got := s(escape(u(plain))); got != want {
			t.Errorf("escape(%q) = %q, want %q", plain, got, want)
		}
		if got := s(unescape(u(want))); got != plain {
			t.Errorf("unescape(%q) = %q, want %q", want, got, plain)
		}
	}
	// What is no escape stays as it is, and small letters count too.
	if got := s(unescape(u("%zz%u12%7b%u30a2%"))); got != "%zz%u12{ア%" {
		t.Errorf("got %q", got)
	}
	half := []uint16{0xd83d}
	if !slices.Equal(unescape(escape(half)), half) {
		t.Error("half a letter pair was lost")
	}
}

// The samples were written by the engine's own copy of LZString.
func TestCompressesLikeTheEngine(t *testing.T) {
	data, err := os.ReadFile("testdata/lzstring.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples [][2]string
	if err := json.Unmarshal(data, &samples); err != nil || len(samples) < 6 {
		t.Fatal(err, len(samples))
	}
	for i, sample := range samples {
		raw, _ := base64.StdEncoding.DecodeString(sample[1])
		packed := make([]uint16, len(raw)/2)
		for i := range packed {
			packed[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
		}
		if !slices.Equal(compress(u(sample[0])), packed) {
			t.Errorf("sample %d: packed otherwise than the engine", i)
		}
		plain, ok := decompress(packed)
		if !ok || s(plain) != sample[0] {
			t.Errorf("sample %d: not unpacked right", i)
		}
		// A cut or damaged save must never crash the tool.
		for n := range packed[:min(len(packed), 200)] {
			decompress(packed[:n])
			broken := slices.Clone(packed)
			broken[n] ^= 0x5555
			decompress(broken)
		}
	}
}

func marks() []Mark {
	return []Mark{
		{List: "cg_view", Name: "room.jpg", Value: `"on"`},
		{List: "cg_view", Name: `a"b.jpg`, Value: `"on"`},
		{List: "replay_view", Name: "first", Value: `{"storage":"scene1.ks","target":"*day"}`},
	}
}

func TestAddsMarksAndTouchesNothingElse(t *testing.T) {
	for _, c := range []struct {
		was, want string
		added     int
	}{
		{`{"x":1.50,"cg_view":{"old.jpg":"on"},"replay_view":{},"z":[{"cg_view":{}}]}`,
			`{"x":1.50,"cg_view":{"old.jpg":"on","room.jpg":"on","a\"b.jpg":"on"},"replay_view":{"first":{"storage":"scene1.ks","target":"*day"}},"z":[{"cg_view":{}}]}`, 3},
		{`{}`, `{"cg_view":{"room.jpg":"on","a\"b.jpg":"on"},"replay_view":{"first":{"storage":"scene1.ks","target":"*day"}}}`, 3},
		{`{"cg_view":{"room.jpg":"on","a\u0022b.jpg":"on"},"replay_view":{"first":{"storage":"other.ks"}}}`,
			`{"cg_view":{"room.jpg":"on","a\u0022b.jpg":"on"},"replay_view":{"first":{"storage":"other.ks"}}}`, 0},
		// The engine takes these as not seen.
		{`{"cg_view":{"room.jpg":"","a\"b.jpg":false},"replay_view":{"first":null}}`,
			`{"cg_view":{"room.jpg":"on","a\"b.jpg":"on"},"replay_view":{"first":{"storage":"scene1.ks","target":"*day"}}}`, 3},
		{`{"cg_view":0,"k":"\\\"]}","replay_view":null}`,
			`{"cg_view":{"room.jpg":"on","a\"b.jpg":"on"},"k":"\\\"]}","replay_view":{"first":{"storage":"scene1.ks","target":"*day"}}}`, 3},
	} {
		got, added, err := addMarks(u(c.was), marks())
		if err != nil || s(got) != c.want || added != c.added {
			t.Errorf("%s\n got %s %d %v\nwant %s %d", c.was, s(got), added, err, c.want, c.added)
		}
	}
}

func TestKeepsAwayFromSavesItDoesNotUnderstand(t *testing.T) {
	for _, was := range []string{``, `null`, `[]`, `{"cg_view":[1]}`, `{"cg_view":"yes"}`, `{"a":1`, `{"a":1}x`, `{"cg_view":{"a" "b"}}`, `{a:1}`, `{"replay_view":7}`, `{"a":"\`, `{"a":{"b":[}`} {
		if got, _, err := addMarks(u(was), marks()); err == nil {
			t.Errorf("%s was changed into %s", was, s(got))
		}
	}
	deep := make([]uint16, 0, 1<<20)
	for range 1 << 20 {
		deep = append(deep, '[')
	}
	if _, _, err := addMarks(append(u(`{"a":`), deep...), marks()); err == nil {
		t.Error("a bottomless save was taken")
	}
}

func TestUnlocksASaveInAllThreeForms(t *testing.T) {
	plain := `{"name":"あ","cg_view":{}}`
	want := `{"name":"あ","cg_view":{"room.jpg":"on","a\"b.jpg":"on"},"replay_view":{"first":{"storage":"scene1.ks","target":"*day"}}}`
	for mode, pack := range map[string]func([]uint16) []uint16{
		"file": escape, "webstorage": escape,
		"webstorage_compress": func(x []uint16) []uint16 { return compress(escape(x)) },
	} {
		got, added, err := Unlock(pack(u(plain)), mode, marks())
		if err != nil || added != 3 || !slices.Equal(got, pack(u(want))) {
			t.Errorf("%s: %d %v", mode, added, err)
		}
	}
	// The engine also reads a plain save where it expects a packed one.
	got, added, err := Unlock(escape(u(plain)), "webstorage_compress", marks())
	if err != nil || added != 3 || !slices.Equal(got, compress(escape(u(want)))) {
		t.Error("plain save in the packed mode:", added, err)
	}
	if _, _, err := Unlock(u("garbage"), "webstorage_compress", marks()); err == nil {
		t.Error("garbage was taken")
	}
}
