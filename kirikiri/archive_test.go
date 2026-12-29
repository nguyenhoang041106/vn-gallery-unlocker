package kirikiri

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"vngalleryunlocker/testgames"
)

func open(t *testing.T, data string) (*Archive, error) {
	t.Helper()
	return Open(bytes.NewReader([]byte(data)), int64(len(data)))
}

func TestArchive(t *testing.T) {
	long := strings.Repeat("Hello, night bus. ", 500)
	files := map[string]string{"scenario/first.ks": long, "image/夜.png": "png", "empty.txt": ""}
	for name, data := range map[string]string{
		"plain":      testgames.Pack(files, testgames.XP3Options{}),
		"compressed": testgames.Pack(files, testgames.XP3Options{Compress: true}),
		"in a program": testgames.KiriKiri2("") + strings.Repeat("\x00", 16-len(testgames.KiriKiri2(""))%16) +
			testgames.Pack(files, testgames.XP3Options{Compress: true}),
	} {
		a, err := open(t, data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(a.Names()) != 3 {
			t.Errorf("%s: names %q", name, a.Names())
		}
		for file, want := range files {
			if got, err := a.Read(file); err != nil || string(got) != want {
				t.Errorf("%s: %s gave %d bytes, %v", name, file, len(got), err)
			}
		}
	}
}

func TestLockedArchives(t *testing.T) {
	files := map[string]string{"first.ks": "[cm]Hello"}
	if _, err := open(t, testgames.Pack(files, testgames.XP3Options{Protected: true})); !errors.Is(err, ErrLocked) {
		t.Errorf("an archive marked as protected: %v", err)
	}
	a, err := open(t, testgames.Pack(files, testgames.XP3Options{Scramble: true}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Read("first.ks"); !errors.Is(err, ErrLocked) {
		t.Errorf("a file that was encrypted: %v", err)
	}
}

func TestBrokenArchives(t *testing.T) {
	good := testgames.Pack(map[string]string{"first.ks": strings.Repeat("[cm]Hello", 50)}, testgames.XP3Options{Compress: true})
	for cut := range len(good) {
		if a, err := open(t, good[:cut]); err == nil {
			a.Read("first.ks")
		}
	}
	for i := range len(good) {
		for _, x := range []byte{1, 0x80, 0xff} {
			b := []byte(good)
			b[i] ^= x
			if a, err := open(t, string(b)); err == nil {
				for _, n := range a.Names() {
					a.Read(n)
				}
			}
		}
	}
	if _, err := open(t, "not an archive at all"); err == nil {
		t.Error("something else was taken for an archive")
	}
}
