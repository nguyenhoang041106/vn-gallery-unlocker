package kirikiri

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf16"
)

func wideBytes(s string) []byte {
	var out []byte
	for _, c := range utf16.Encode([]rune(s)) {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

func TestText(t *testing.T) {
	want := "[eval exp=\"sf.見た=1\"]ア①ー"
	sjis := "[eval exp=\"sf.\x8c\xa9\x82\xbd=1\"]\xb1\x87\x40\x81\x5b"
	for name, data := range map[string][]byte{
		"two bytes a letter": append([]byte{0xff, 0xfe}, wideBytes("[eval exp=\"sf.見た=1\"]ア①ー")...),
		"utf-8":              []byte(want),
		"utf-8 with a mark":  []byte("\ufeff" + want),
		"compressed":         Encode(want, 2),
	} {
		if got, err := Script(data); err != nil || got != want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	if got, err := Script([]byte(sjis)); err != nil || got != "[eval exp=\"sf.見た=1\"]ｱ①ー" {
		t.Errorf("japanese windows: %q %v", got, err)
	}
	// A maker who scrambled a script did not want it read.
	if _, err := Script(Encode(want, 1)); !errors.Is(err, ErrLocked) {
		t.Errorf("a scrambled script: %v", err)
	}
	if _, err := Script([]byte("TJS2100\x00\x01\x02\x03\x00\x00")); !errors.Is(err, ErrCompiled) {
		t.Errorf("a compiled script: %v", err)
	}
}

func TestSaveText(t *testing.T) {
	want := "(const) %[\r\n \"見た\" => 1\r\n]"
	for form := range 3 {
		got, back, err := Decode(Encode(want, form))
		if err != nil || got != want || back != form {
			t.Errorf("form %d: %q %d %v", form, got, back, err)
		}
	}
	// What the engine makes of the letters A and B: neighbouring bits change places.
	if got := Encode("AB", 1); string(got) != "\xfe\xfe\x01\xff\xfe\x82\x00\x81\x00" {
		t.Errorf("% x", got)
	}
	for _, bad := range [][]byte{nil, {0xff}, {0xfe, 0xfe, 7, 0xff, 0xfe}, {0xfe, 0xfe, 2, 0xff, 0xfe, 1}, {0xff, 0xfe, 1}, []byte("%[]")} {
		if _, _, err := Decode(bad); err == nil {
			t.Errorf("% x was read", bad)
		}
	}
}

func TestASaveWithHalfALetter(t *testing.T) {
	if _, _, err := Decode([]byte("\xff\xfea\x00\x00\xd8b\x00")); !errors.Is(err, ErrSave) {
		t.Error(err)
	}
}

func TestEndlessConditions(t *testing.T) {
	if parseExpr("1"+strings.Repeat(" if 1", 1000)) != nil || parseExpr("1"+strings.Repeat(" if 1", 20)) == nil {
		t.Error("the depth has no end, or no room")
	}
}
