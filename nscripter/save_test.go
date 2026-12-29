package nscripter

import (
	"bytes"
	"errors"
	"testing"
)

func TestAddsToALog(t *testing.T) {
	log := []byte("1\n\"\xc5\"") // the letter A
	out, added, err := AddNames(log, []string{"A", `CG\B.JPG`})
	if err != nil || added != 1 || string(out) != "2\n\"\xc5\"\"\xc7\xc3\xd8\xc6\xaa\xce\xd4\xc3\"" {
		t.Errorf("%q %d %v", out, added, err)
	}
	if again, added, err := AddNames(out, []string{"A", `CG\B.JPG`}); err != nil || added != 0 || !bytes.Equal(again, out) {
		t.Errorf("%q %d %v", again, added, err)
	}
	// The engine compares capitals and backslashes.
	if _, added, _ := AddNames([]byte("1\n\"\xe5\xab\xe6\""), []string{`A\B`}); added != 0 {
		t.Error("a name in small letters was added again")
	}
	if out, added, err := AddNames([]byte("0\n"), []string{"A"}); err != nil || added != 1 || string(out) != string(log) {
		t.Errorf("%q %d %v", out, added, err)
	}
}

func TestALogTheEngineCouldNotReadIsNeverWritten(t *testing.T) {
	// A quote mark after the change of letters ends the name too early,
	// and the engine has room for 99 letters.
	long := string(bytes.Repeat([]byte("X"), 100))
	if out, added, err := AddNames([]byte("0\n"), []string{"\xb1\xa6", long, ""}); err != nil || added != 0 || string(out) != "0\n" {
		t.Errorf("%q %d %v", out, added, err)
	}
	for _, bad := range []string{"", "\n", "1", "x\n", "1\n", "2\n\"\xc5\"", "1\n\"\xc5\"\"\xc5\"", "1\n\"\xc5", "-1\n", "99999999999999999999\n", "0\nx"} {
		if _, _, err := AddNames([]byte(bad), []string{"A"}); !errors.Is(err, ErrSave) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestSetsNumbers(t *testing.T) {
	rest := string(make([]byte, 5*(4096-203)))
	save := []byte("\x07\x00\x00\x00\x00" + "\x00\x00\x00\x00hi\x00" + "\x00\x00\x00\x00\x00" + rest)
	want := []byte("\x07\x00\x00\x00\x00" + "\x01\x00\x00\x00hi\x00" + "\x00\x01\x00\x00\x00" + rest)
	was := bytes.Clone(save)
	g := &Gallery{Flags: map[int]int{201: 1, 202: 256}, Border: 200, Range: 4096}
	out, added, err := g.SetFlags(save)
	if err != nil || added != 2 || !bytes.Equal(out, want) || !bytes.Equal(save, was) {
		t.Errorf("%d %v", added, err)
	}
	if again, added, err := g.SetFlags(out); err != nil || added != 0 || !bytes.Equal(again, out) {
		t.Errorf("%d %v", added, err)
	}
	// An engine that kept to the usual start although the script says 201,
	// and a script that asks for more variables.
	g.Border = 201
	if out, _, err := g.SetFlags(save); err != nil || !bytes.Equal(out, want) {
		t.Error(err)
	}
	g.Border, g.Range = 200, 4097
	if out, _, err := g.SetFlags(append(bytes.Clone(save), 0, 0, 0, 0, 0)); err != nil || !bytes.Equal(out[:len(want)], want) {
		t.Error(err)
	}
	g.Range = 4096
	for name, bad := range map[string][]byte{"empty": nil, "short": save[:len(save)-5], "cut": save[:len(save)-1], "long": append(bytes.Clone(save), 0, 0, 0, 0, 0)} {
		if _, _, err := g.SetFlags(bad); !errors.Is(err, ErrSave) {
			t.Error(name, err)
		}
	}
	for _, flags := range []map[int]int{{200: 1}, {199: 1}, {4096: 1}} {
		g.Flags = flags
		if _, _, err := g.SetFlags(save); !errors.Is(err, ErrSave) {
			t.Errorf("%v: %v", flags, err)
		}
	}
}
