package leveldb

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func folder(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range list {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = data
	}
	return out
}

func all(t *testing.T, files map[string][]byte) map[string]string {
	t.Helper()
	db, err := Open(files)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range db.All() {
		out[k] = string(v)
	}
	return out
}

// testdata/real was written by the real LevelDB: packed tables, a log,
// deleted and overwritten entries, and one bigger than a block.
func real(t *testing.T) (map[string][]byte, map[string]string) {
	t.Helper()
	data, err := os.ReadFile("testdata/real.json")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	if err := json.Unmarshal(data, &want); err != nil || len(want) < 200 {
		t.Fatal(err, len(want))
	}
	return folder(t, "testdata/real"), want
}

func TestReadsARealDatabase(t *testing.T) {
	files, want := real(t)
	if got := all(t, files); !maps.Equal(got, want) {
		t.Errorf("%d entries, want %d", len(got), len(want))
	}
}

func TestAddsEntriesInAFileOfItsOwn(t *testing.T) {
	files, want := real(t)
	db, err := Open(files)
	if err != nil {
		t.Fatal(err)
	}
	add := []Entry{{Key: "big", Value: []byte(strings.Repeat("new", 30000))}, {Key: "key0001", Value: []byte("one")}, {Key: "\x00\xff", Value: nil}}
	name, log := db.Add(add)
	if files[name] != nil {
		t.Fatalf("%s is there already", name)
	}
	if name != "000014.log" {
		t.Errorf("name %s", name)
	}
	files[name] = log
	for _, e := range add {
		want[e.Key] = string(e.Value)
	}
	if got := all(t, files); !maps.Equal(got, want) {
		t.Error("not what was added")
	}
	// And once more on top.
	db, _ = Open(files)
	name, log = db.Add([]Entry{{Key: "big", Value: []byte("small")}})
	files[name] = log
	want["big"] = "small"
	if got := all(t, files); name != "000015.log" || !maps.Equal(got, want) {
		t.Errorf("%s: the newest entry does not win", name)
	}
}

func TestLogBlocksEndRight(t *testing.T) {
	files, _ := real(t)
	db, err := Open(files)
	if err != nil {
		t.Fatal(err)
	}
	// Records that end in the last bytes of a block, where no header fits.
	for n := 32768 - 60; n < 32768+20; n++ {
		value := bytes.Repeat([]byte{7}, n)
		name, log := db.Add([]Entry{{Key: "k", Value: value}})
		with := maps.Clone(files)
		with[name] = log
		if got := all(t, with)["k"]; got != string(value) {
			t.Fatalf("%d bytes were not read back", n)
		}
	}
}

func TestDamageIsAnErrorAndNeverACrash(t *testing.T) {
	files, _ := real(t)
	for name, data := range files {
		without := maps.Clone(files)
		delete(without, name)
		if _, err := Open(without); err == nil && !strings.HasSuffix(name, ".log") {
			t.Errorf("no error without %s", name)
		}
		step := max(1, len(data)/150)
		for at := 0; at < len(data); at += step {
			bad := maps.Clone(files)
			bad[name] = bytes.Clone(data)
			bad[name][at] ^= 0x41
			_, err := Open(bad)
			if err == nil && !harmless(name) {
				t.Errorf("%s with a wrong byte at %d was taken", name, at)
			}
			bad[name] = data[:at]
			Open(bad)
		}
	}
}

// The tables have parts that are not read: the filter and its list.
func harmless(name string) bool { return strings.HasSuffix(name, ".ldb") }

func TestATornEndOfALogIsNotTaken(t *testing.T) {
	files, _ := real(t)
	files["000012.log"] = files["000012.log"][:len(files["000012.log"])-3]
	if _, err := Open(files); !errors.Is(err, ErrDamaged) {
		t.Error(err)
	}
}

func TestOtherOrdersAreNotTaken(t *testing.T) {
	files, _ := real(t)
	m := files[strings.TrimSpace(string(files["CURRENT"]))]
	i := bytes.Index(m, []byte("BytewiseComparator"))
	if i < 0 {
		t.Fatal("no comparator")
	}
	name := "MANIFEST-000001"
	files["CURRENT"] = []byte(name + "\n")
	files[name] = record([]byte("\x01\x07unknown\x02\x00\x03\x05\x04\x00"))
	if _, err := Open(files); !errors.Is(err, ErrUnknown) {
		t.Error(err)
	}
}

func TestUnpacksSnappy(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"\x00", ""},
		{"\x03\x08abc", "abc"},
		{"\x0a\x04ab\x1e\x02\x00", "ababababab"},      // a copy that overlaps itself
		{"\x06\x08abc\x0b\x03\x00\x00\x00", "abcabc"}, // a long distance
		{"\x07\x08abc\x01\x03", "abcabca"},            // a short one
	} {
		if got, err := unsnappy([]byte(c.in)); err != nil || string(got) != c.want {
			t.Errorf("%q: %q %v", c.in, got, err)
		}
	}
	for _, in := range []string{"", "\x05\x08abc", "\x03\x08ab", "\x06\x08abc\x0b\x04\x00\x00\x00", "\xff\xff\xff\xff\xff\xff", "\x03\x01\x00", "\x02\x08abc"} {
		if got, err := unsnappy([]byte(in)); err == nil {
			t.Errorf("%q gave %q", in, got)
		}
	}
}
