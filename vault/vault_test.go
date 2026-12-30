package vault

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var old = time.Date(2020, 5, 4, 3, 2, 1, 0, time.UTC)

// put writes a file with an old date.
func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(path, old, old)
}

// tree reads everything below a folder, with dates.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			b.WriteString(rel + "/\n")
			return nil
		}
		data, _ := os.ReadFile(p)
		st, _ := d.Info()
		b.WriteString(rel + "=" + string(data) + "@" + st.ModTime().UTC().Format(time.RFC3339) + "\n")
		return nil
	})
	return b.String()
}

type world struct {
	v     *Vault
	home  string // everything of the player
	saves string
	game  string
	at    []Place
}

func newWorld(t *testing.T) *world {
	dir := t.TempDir()
	w := &world{v: &Vault{Dir: filepath.Join(dir, "backups")}, home: filepath.Join(dir, "Người chơi 夏")}
	w.saves = filepath.Join(w.home, "saves")
	w.game = filepath.Join(w.home, "game")
	put(t, filepath.Join(w.saves, "one.dat"), "first")
	put(t, filepath.Join(w.saves, "deep", "two.dat"), "second")
	os.MkdirAll(filepath.Join(w.saves, "empty"), 0o755)
	put(t, filepath.Join(w.game, "game.exe"), "the game itself")
	put(t, filepath.Join(w.game, "save1.dat"), "in the game folder")
	w.at = []Place{{Path: w.saves}, {Path: w.game, Match: []string{"save*.dat", "gloval.sav"}}, {Path: filepath.Join(w.home, "later")}}
	return w
}

func (w *world) backup(t *testing.T) *Backup {
	t.Helper()
	b, err := w.v.Create("Game", w.game, w.at)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBackupCopiesOnlyTheSavesAndChangesNothing(t *testing.T) {
	w := newWorld(t)
	before := tree(t, w.home)
	b := w.backup(t)
	if tree(t, w.home) != before {
		t.Error("the backup changed the player's files")
	}
	if b.Files() != 3 {
		t.Errorf("%d files, want 3", b.Files())
	}
	if err := w.v.Check(b.ID); err != nil {
		t.Error(err)
	}
	all := tree(t, w.v.Dir)
	if strings.Contains(all, "the game itself") || !strings.Contains(all, "second") {
		t.Error("wrong files copied: " + all)
	}
}

func TestApplyThenUndoGivesEveryByteAndDateBack(t *testing.T) {
	w := newWorld(t)
	before := tree(t, w.home)
	b := w.backup(t)
	err := w.v.Apply(b.ID, map[string][]byte{
		filepath.Join(w.saves, "one.dat"):       []byte("unlocked"),
		filepath.Join(w.saves, "new", "n.dat"):  []byte("made by the tool"),
		filepath.Join(w.game, "gloval.sav"):     []byte("made by the tool"),
		filepath.Join(w.home, "later", "x.dat"): []byte("a folder that was not there"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := tree(t, w.home); !strings.Contains(got, "unlocked") || strings.Count(got, "made by the tool") != 2 || !strings.Contains(got, "not there") {
		t.Fatal("not applied: " + got)
	}
	kept, err := w.v.Undo(b.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := tree(t, w.home); got != before {
		t.Errorf("got\n%s\nwant\n%s", got, before)
	}
	if err := w.v.Check(kept.ID); err != nil {
		t.Error("what was there before the undo is not kept: ", err)
	}
}

func TestUndoStopsWhenTheGameSavedSince(t *testing.T) {
	w := newWorld(t)
	before := tree(t, w.home)
	b := w.backup(t)
	w.v.Apply(b.ID, map[string][]byte{filepath.Join(w.saves, "one.dat"): []byte("unlocked")})
	put(t, filepath.Join(w.saves, "three.dat"), "played since")
	now := tree(t, w.home)
	_, err := w.v.Undo(b.ID, false)
	if !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	if tree(t, w.home) != now {
		t.Error("changed something all the same")
	}
	kept, err := w.v.Undo(b.ID, true)
	if err != nil || tree(t, w.home) != before {
		t.Fatal("full undo: ", err)
	}
	// Even a full undo can itself be taken back.
	if _, err := w.v.Undo(kept.ID, true); err != nil || tree(t, w.home) != now {
		t.Errorf("undo of the undo: %v\n%s", err, tree(t, w.home))
	}
}

func TestUndoOfAHalfDoneChange(t *testing.T) {
	// The PC went off between two files: one is new, one is old.
	w := newWorld(t)
	before := tree(t, w.home)
	b := w.backup(t)
	w.v.Apply(b.ID, map[string][]byte{filepath.Join(w.saves, "one.dat"): []byte("u1"), filepath.Join(w.saves, "deep", "two.dat"): []byte("u2")})
	put(t, filepath.Join(w.saves, "one.dat"), "first")
	if _, err := w.v.Undo(b.ID, false); err != nil || tree(t, w.home) != before {
		t.Error(err, tree(t, w.home))
	}
}

func TestApplyRefuses(t *testing.T) {
	cases := map[string]struct {
		spoil func(w *world, b *Backup) string // gives the file to change
		want  error
	}{
		"a file outside the backup": {func(w *world, b *Backup) string { return filepath.Join(w.home, "other.txt") }, ErrOutside},
		"a game file":               {func(w *world, b *Backup) string { return filepath.Join(w.game, "game.exe") }, ErrOutside},
		"a way out of the folder":   {func(w *world, b *Backup) string { return w.saves + "/../game/game.exe" }, ErrOutside},
		"saves changed since the backup": {func(w *world, b *Backup) string {
			os.WriteFile(filepath.Join(w.saves, "deep", "two.dat"), []byte("newer"), 0o644)
			return filepath.Join(w.saves, "one.dat")
		}, ErrChanged},
		"a damaged backup": {func(w *world, b *Backup) string {
			copies, _ := filepath.Glob(filepath.Join(w.v.Dir, b.ID, "*.bin"))
			os.WriteFile(copies[len(copies)-1], []byte("rot"), 0o644)
			return filepath.Join(w.saves, "one.dat")
		}, ErrDamaged},
		"no backup": {func(w *world, b *Backup) string {
			os.RemoveAll(filepath.Join(w.v.Dir, b.ID))
			return filepath.Join(w.saves, "one.dat")
		}, ErrDamaged},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			b := w.backup(t)
			file := c.spoil(w, b)
			before := tree(t, w.home)
			if err := w.v.Apply(b.ID, map[string][]byte{file: []byte("x")}); !errors.Is(err, c.want) {
				t.Errorf("got %v, want %v", err, c.want)
			}
			if tree(t, w.home) != before {
				t.Error("changed something")
			}
		})
	}
}

func TestFailureHalfwayPutsAllBack(t *testing.T) {
	for _, step := range []string{"apply", "undo"} {
		t.Run(step, func(t *testing.T) {
			w := newWorld(t)
			b := w.backup(t)
			change := map[string][]byte{filepath.Join(w.saves, "deep", "two.dat"): []byte("u2"), filepath.Join(w.saves, "one.dat"): []byte("u1"), filepath.Join(w.home, "later", "x"): []byte("u3")}
			if step == "undo" {
				if err := w.v.Apply(b.ID, change); err != nil {
					t.Fatal(err)
				}
			}
			before := tree(t, w.home)
			n := 0
			w.v.replace = func(path string, data []byte, at time.Time) error {
				if n++; n == 2 {
					return errors.New("disk full")
				}
				return replaceFile(path, data, at)
			}
			var err error
			if step == "undo" {
				_, err = w.v.Undo(b.ID, false)
			} else {
				err = w.v.Apply(b.ID, change)
			}
			if err == nil || !strings.Contains(err.Error(), "disk full") {
				t.Fatal(err)
			}
			if got := tree(t, w.home); got != before {
				t.Errorf("got\n%s\nwant\n%s", got, before)
			}
		})
	}
}

func TestDamagedBackupIsNeverPutBack(t *testing.T) {
	w := newWorld(t)
	b := w.backup(t)
	w.v.Apply(b.ID, map[string][]byte{filepath.Join(w.saves, "one.dat"): []byte("unlocked")})
	copies, _ := filepath.Glob(filepath.Join(w.v.Dir, b.ID, "*.bin"))
	os.WriteFile(copies[0], []byte("rot"), 0o644)
	before := tree(t, w.home)
	if _, err := w.v.Undo(b.ID, true); !errors.Is(err, ErrDamaged) || tree(t, w.home) != before {
		t.Error(err)
	}
}

func TestManifestCannotPointElsewhere(t *testing.T) {
	w := newWorld(t)
	b := w.backup(t)
	file := filepath.Join(w.v.Dir, b.ID, "backup.json")
	data, _ := os.ReadFile(file)
	for _, name := range []string{"../../evil", "/evil"} {
		os.WriteFile(file, []byte(strings.Replace(string(data), "one.dat", name, 1)), 0o644)
		if _, err := w.v.Undo(b.ID, true); !errors.Is(err, ErrDamaged) {
			t.Error(name, err)
		}
	}
	if err := w.v.Check("../" + filepath.Base(w.home)); !errors.Is(err, ErrDamaged) {
		t.Error(err)
	}
}

func TestBackupRefuses(t *testing.T) {
	w := newWorld(t)
	w.v.Limit = 10
	if _, err := w.v.Create("Game", w.game, w.at); !errors.Is(err, ErrTooBig) {
		t.Error("too big: ", err)
	}
	w.v.Limit = 0
	if _, err := w.v.Create("Game", w.game, []Place{{Path: filepath.Dir(w.v.Dir)}}); !errors.Is(err, ErrTooWide) {
		t.Error("a folder with the backups in it: ", err)
	}
	root := filepath.VolumeName(w.home) + string(filepath.Separator)
	if _, err := w.v.Create("Game", w.game, []Place{{Path: root}}); !errors.Is(err, ErrTooWide) {
		t.Error("a whole disk: ", err)
	}
	if _, err := w.v.Create("Game", w.game, []Place{{Path: w.saves}, {Path: filepath.Join(w.saves, "deep")}}); !errors.Is(err, ErrTooWide) {
		t.Error("places inside each other: ", err)
	}
	if _, err := w.v.Create("Game", w.game, []Place{{Path: "saves"}}); err == nil {
		t.Error("took a relative folder")
	}
	if runtime.GOOS != "windows" {
		os.Symlink(w.game, filepath.Join(w.saves, "link"))
		if _, err := w.v.Create("Game", w.game, w.at); !errors.Is(err, ErrLink) {
			t.Error("link: ", err)
		}
	}
	if list, _ := os.ReadDir(w.v.Dir); len(list) != 0 {
		t.Error("left half a backup behind: ", list)
	}
}

func TestListShowsTheNewestFirstAndOnlyThisGame(t *testing.T) {
	w := newWorld(t)
	a, b := w.backup(t), w.backup(t)
	if _, err := w.v.Create("Other", filepath.Join(w.home, "other"), w.at[:1]); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(w.v.Dir, "holiday.txt"), "not a backup")
	os.MkdirAll(filepath.Join(w.v.Dir, "broken"), 0o755)
	list, err := w.v.List(w.game)
	if err != nil || len(list) != 2 || list[0].ID != b.ID || list[1].ID != a.ID {
		t.Errorf("%v %v", list, err)
	}
}

func TestLatestSkipsWhatIsUndone(t *testing.T) {
	w := newWorld(t)
	if _, err := w.v.Latest(w.game); !errors.Is(err, ErrNothing) {
		t.Error(err)
	}
	a := w.backup(t)
	w.v.Apply(a.ID, map[string][]byte{filepath.Join(w.saves, "one.dat"): []byte("1")})
	b := w.backup(t)
	w.v.Apply(b.ID, map[string][]byte{filepath.Join(w.saves, "one.dat"): []byte("2")})
	for _, want := range []string{b.ID, a.ID} {
		got, err := w.v.Latest(w.game)
		if err != nil || got.ID != want {
			t.Fatalf("got %v %v, want %s", got, err, want)
		}
		if _, err := w.v.Undo(got.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.v.Latest(w.game); !errors.Is(err, ErrNothing) {
		t.Error(err)
	}
}

func TestUndoGoesForTheToolsOwnChangeFirst(t *testing.T) {
	w := newWorld(t)
	a := w.backup(t)
	w.v.Apply(a.ID, map[string][]byte{filepath.Join(w.saves, "one.dat"): []byte("1")})
	w.backup(t) // by hand, later
	if got, err := w.v.Latest(w.game); err != nil || got.ID != a.ID {
		t.Error(got, err)
	}
}

func TestTellsWhatAnUndoWouldMeet(t *testing.T) {
	w := newWorld(t)
	b, err := w.v.Create("Game", w.game, w.at)
	if err != nil {
		t.Fatal(err)
	}
	look := func(wantSame, wantSince bool) {
		t.Helper()
		same, since, err := w.v.State(b)
		if err != nil || same != wantSame || since != wantSince {
			t.Errorf("same %v, since %v, %v", same, since, err)
		}
	}
	look(true, false)
	var file string
	for name := range contents(b.Roots) {
		file = name
		break
	}
	if err := w.v.Apply(b.ID, map[string][]byte{file: []byte("opened")}); err != nil {
		t.Fatal(err)
	}
	if b, err = w.v.Latest(w.game); err != nil {
		t.Fatal(err)
	}
	look(false, false)
	put(t, file, "played on")
	look(false, true)
}

// On Windows Save.dat and save.dat are one file.
func TestAFileWhoseNameChangedItsCase(t *testing.T) {
	defer func(was bool) { fold = was }(fold)
	fold = true
	w := newWorld(t)
	before := tree(t, w.saves)
	b := w.backup(t)
	if err := w.v.Apply(b.ID, map[string][]byte{filepath.Join(w.saves, "one.dat"): []byte("opened")}); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(w.saves, "one.dat"))
	put(t, filepath.Join(w.saves, "ONE.DAT"), "opened")
	if b, _ = w.v.Latest(w.game); b == nil {
		t.Fatal("no backup")
	}
	if same, since, err := w.v.State(b); same || since || err != nil {
		t.Error(same, since, err)
	}
	if _, err := w.v.Undo(b.ID, false); err != nil {
		t.Fatal(err)
	}
	if same, _, err := w.v.State(b); !same || err != nil {
		t.Error("not put back: ", err)
	}
	// Windows is free to keep the name in the letters it has now.
	if now := tree(t, w.saves); now != before && runtime.GOOS != "windows" {
		t.Errorf("%s\nnot\n%s", now, before)
	}
}

func TestAnUndoIsReadBack(t *testing.T) {
	w := newWorld(t)
	b := w.backup(t)
	file := filepath.Join(w.saves, "one.dat")
	put(t, file, "played")
	broken := true
	w.v.replace = func(f string, data []byte, at time.Time) error {
		if broken && f == file {
			data, broken = []byte("half"), false
		}
		return replaceFile(f, data, at)
	}
	if _, err := w.v.Undo(b.ID, true); err == nil {
		t.Error("a bad undo was called good")
	}
	if data, _ := os.ReadFile(file); string(data) != "played" {
		t.Errorf("left %q", data)
	}
}

func TestLooksOnceMoreRightBeforeAChange(t *testing.T) {
	w := newWorld(t)
	b := w.backup(t)
	before := tree(t, w.home)
	no := errors.New("the game was started")
	w.v.Ready = func() error { return no }
	if err := w.v.Apply(b.ID, map[string][]byte{filepath.Join(w.saves, "one.dat"): []byte("1")}); !errors.Is(err, no) {
		t.Error(err)
	}
	if tree(t, w.home) != before {
		t.Error("changed")
	}
	put(t, filepath.Join(w.saves, "one.dat"), "played")
	before = tree(t, w.home)
	if _, err := w.v.Undo(b.ID, true); !errors.Is(err, no) {
		t.Error(err)
	}
	if tree(t, w.home) != before {
		t.Error("changed")
	}
}

func TestAfterAnOlderBackupNothingNewerIsUndone(t *testing.T) {
	w := newWorld(t)
	file := filepath.Join(w.saves, "one.dat")
	first := w.backup(t)
	put(t, file, "played")
	second := w.backup(t)
	w.v.Apply(second.ID, map[string][]byte{file: []byte("opened")})
	if _, err := w.v.Undo(first.ID, true); err != nil {
		t.Fatal(err)
	}
	if b, err := w.v.Latest(w.game); !errors.Is(err, ErrNothing) {
		t.Error("undo would go forward: ", b, err)
	}
	third := w.backup(t)
	w.v.Apply(third.ID, map[string][]byte{file: []byte("opened again")})
	if b, err := w.v.Latest(w.game); err != nil || b.ID != third.ID {
		t.Error(b, err)
	}
}
