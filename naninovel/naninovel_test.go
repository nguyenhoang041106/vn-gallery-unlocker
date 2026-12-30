package naninovel

import (
	"bytes"
	"compress/flate"
	"errors"
	"io"
	"strings"
	"testing"
)

const manager = `Naninovel.UnlockableManager+GlobalState, Elringus.Naninovel.Runtime, Version=0.0.0.0, Culture=neutral, PublicKeyToken=null`

func save(names, open string) string {
	return "\ufeff" + `{"objectJsonMap":{"keys":["Naninovel.CustomVariableManager+GlobalState, X","` + manager + `"],"values":["{\"GlobalVariableMap\":{\"keys\":[\"false\"],\"values\":[\"false\"]}}",` +
		`"{\"UnlockablesMap\":{\"keys\":[` + names + `],\"values\":[` + open + `]},\"Note\":\"caf\u00e9 \ud83d\ude00 false\"}"]}}`
}

func pack(s string) []byte {
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.DefaultCompression)
	io.WriteString(w, s)
	w.Close()
	return b.Bytes()
}

func unpack(t *testing.T, b []byte) string {
	t.Helper()
	out, err := io.ReadAll(flate.NewReader(bytes.NewReader(b)))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestOpensOnlyTheClosedPictures(t *testing.T) {
	names := `\"CG\/Pier_1\",\"cg/Pier_2\",\"Tips/Tram\",\"CG/Patreon_1\",\"CG/caf\u00e9\"`
	was := save(names, "true,false,false,false,false")
	want := save(names, "true,true,false,false,true")
	for _, packed := range []bool{true, false} {
		data := []byte(was)
		if packed {
			data = pack(was)
		}
		out, f, err := Unlock(data, packed)
		if err != nil {
			t.Fatal(err)
		}
		if f != (Found{Pictures: 3, New: 2, Paid: 1, Other: 1}) {
			t.Errorf("%+v", f)
		}
		got := string(out)
		if packed {
			got = unpack(t, out)
		}
		if got != want {
			t.Errorf("packed %v:\n%s\nwant\n%s", packed, got, want)
		}
		if again, f, err := Unlock(out, packed); err != nil || f.New != 0 || !bytes.Equal(again, out) {
			t.Error("a second time:", f, err)
		}
	}
}

func TestSavesItCannotUse(t *testing.T) {
	good := save(`\"CG/1\"`, "false")
	for name, c := range map[string]struct {
		data   []byte
		packed bool
		want   error
	}{
		"scrambled":           {[]byte("\x07\x99 not a stream"), true, ErrLocked},
		"scrambled text":      {[]byte("kj3h45kjh=="), false, ErrLocked},
		"packed, not json":    {pack("AAAAAAAA"), true, ErrLocked},
		"something behind":    {append(pack(good), "tail"...), true, ErrLocked},
		"cut":                 {pack(good)[:60], true, ErrLocked},
		"no list yet":         {pack(strings.Replace(good, "UnlockableManager", "Other", 1)), true, ErrNoList},
		"another list":        {pack(strings.Replace(good, "UnlockablesMap", "Unlocked", 1)), true, ErrForm},
		"lists do not match":  {pack(save(`\"CG/1\",\"CG/2\"`, "false")), true, ErrForm},
		"keys do not match":   {pack(strings.Replace(good, `"keys":["Naninovel.C`, `"keys":["x","Naninovel.C`, 1)), true, ErrForm},
		"not true or false":   {pack(save(`\"CG/1\"`, "0")), true, ErrForm},
		"not a name":          {pack(save(`1`, "false")), true, ErrForm},
		"the same list twice": {pack(strings.Replace(good, "Naninovel.CustomVariableManager+GlobalState, X", manager, 1)), true, ErrForm},
	} {
		out, _, err := Unlock(c.data, c.packed)
		if !errors.Is(err, c.want) || out != nil {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}

func TestAHugeFileIsNotUnpacked(t *testing.T) {
	if _, _, err := Unlock(pack(strings.Repeat(" ", limit+1)), true); !errors.Is(err, ErrForm) {
		t.Error(err)
	}
}
