// VN Gallery Unlocker recognises the engine of a visual novel, finds its
// saves, backs them up and opens the gallery. Undo puts the saves back.
// Started by itself it opens a window; every step works as a command too.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"vngalleryunlocker/engine"
	"vngalleryunlocker/procs"
	"vngalleryunlocker/vault"
)

const version = "1.0"

const usage = `VN Gallery Unlocker ` + version + `

Start it without anything, or drop a game folder on it, to open its window.
The same steps as commands:

  check  GAME     tell the engine, the saves and the gallery; changes nothing
  unlock GAME     back up the saves, then open the gallery
  backup GAME     copy all saves of the game
  list   GAME     show the backups
  undo   GAME     put the saves back as they were in the last backup

GAME is the folder of the game or the program in it.

undo -full GAME     also when the game has saved since
undo -id ID GAME    one certain backup out of the list
`

type app struct {
	sys     engine.System
	vault   *vault.Vault
	running func(folder string) ([]string, error)
	out     io.Writer
	window  func(path string) error // opens the window, with a game or without
	find    func() []string         // looks for games on this PC
	first   string                  // the game to begin with
}

func main() {
	settings, err := os.UserConfigDir()
	if err != nil {
		fmt.Println("The folder for backups could not be found:", err)
		os.Exit(1)
	}
	a := &app{
		sys:     engine.System{GOOS: runtime.GOOS, Env: os.Getenv},
		vault:   &vault.Vault{Dir: filepath.Join(settings, "VNGalleryUnlocker", "backups")},
		running: procs.In,
		out:     os.Stdout,
		find:    func() []string { return findGames(commonPlaces(runtime.GOOS, os.Getenv)) },
	}
	a.window = a.serve
	os.Exit(a.run(os.Args[1:]))
}

func (a *app) say(format string, args ...any) { fmt.Fprintf(a.out, format+"\n", args...) }

// run does one command. It returns 0 when that went well, 1 when it could
// not be done and 2 when the command was not understood.
func (a *app) run(args []string) int {
	if len(args) == 0 {
		return a.show("")
	}
	if args[0] == "version" {
		a.say("%s", version)
		return 0
	}
	set := flag.NewFlagSet(args[0], flag.ContinueOnError)
	set.SetOutput(io.Discard)
	full := set.Bool("full", false, "")
	id := set.String("id", "", "")
	do := map[string]func(*engine.Game) error{
		"check":  a.check,
		"unlock": a.unlock,
		"backup": a.backup,
		"list":   a.list,
		"undo":   func(g *engine.Game) error { return a.undo(g, *id, *full) },
	}[args[0]]
	if do == nil {
		if _, err := os.Stat(args[0]); err == nil && len(args) == 1 {
			return a.show(args[0])
		}
		a.say(usage)
		return 2
	}
	if set.Parse(args[1:]) != nil || set.NArg() != 1 {
		a.say(usage)
		return 2
	}
	return a.open(set.Arg(0), do)
}

func (a *app) show(path string) int {
	if err := a.window(path); err != nil {
		a.say("%s.", sentence(err))
		return 1
	}
	return 0
}

func (a *app) open(path string, do func(*engine.Game) error) int {
	g, err := a.sys.Open(path)
	if err == nil {
		err = do(g)
	}
	var many *engine.Several
	if errors.As(err, &many) {
		a.say("There are %d games in this folder. Pick one of them:", len(many.Folders))
		for _, f := range many.Folders {
			a.say("  %s", f)
		}
		return 1
	}
	if err != nil {
		a.say("%s.", sentence(err))
		return 1
	}
	return 0
}

func sentence(err error) string {
	s := err.Error()
	return strings.ToUpper(s[:1]) + s[1:]
}

func (a *app) check(g *engine.Game) error {
	a.say("Game:    %s", g.Name)
	a.say("Engine:  %s", g.Engine)
	a.say("Folder:  %s", g.Folder)
	if g.Form != "" {
		a.say("Files:   in %s", g.Form)
	}
	for _, p := range g.Places {
		n, err := vault.Count(p)
		if err != nil {
			return err
		}
		a.say("Saves:   %s in %s", files(n), p.Path)
	}
	if len(g.Places) == 0 && len(g.Looked) > 0 {
		a.say("Saves:   No saves yet. Looked in:")
		for _, d := range g.Looked {
			a.say("           %s", d)
		}
		a.say("         Start the game once, save, close it and check again.")
	}
	if g.Protected != "" {
		a.say("\n%s", g.Protected)
	}
	for _, n := range g.Notes {
		a.say("\n%s", n)
	}
	next := ""
	if len(g.Places) > 0 {
		p, err := g.Plan()
		switch {
		case err != nil:
			a.say("Gallery: %s.", sentence(err))
		case p.New == 0:
			a.say("Gallery: all open. Found: %s.", p)
		default:
			a.say("Gallery: %d still closed. Found: %s.", p.New, p)
			next = " To open the gallery use unlock."
		}
		if err == nil && p.Note != "" {
			a.say("%s", p.Note)
		}
	}
	a.say("\nNothing was changed.%s", next)
	return nil
}

// unlock opens the gallery: first a checked backup, then the change.
func (a *app) unlock(g *engine.Game) error {
	if err := a.closed(g); err != nil {
		return err
	}
	p, err := g.Plan()
	if err != nil {
		return err
	}
	if p.New == 0 {
		a.say("The gallery of %s is open already. Nothing was changed. Found: %s.", g.Name, p)
		return nil
	}
	b, err := a.create(g)
	if err != nil {
		return err
	}
	// The plan is made again from the saves that are now in the backup.
	if p, err = g.Plan(); err != nil {
		return err
	}
	if err := a.careful(g).Apply(b.ID, p.Files); err != nil {
		return err
	}
	if now, err := g.Plan(); err != nil || now.New > 0 {
		_, back := a.vault.Undo(b.ID, true)
		return errors.Join(errors.New("the unlock did not hold, so the saves were put back"), err, back)
	}
	a.say("The gallery of %s is open, %d new. Found: %s.", g.Name, p.New, p)
	a.say("The undo step puts the saves back as they were.")
	return nil
}

func files(n int) string {
	if n == 1 {
		return "1 save file"
	}
	return fmt.Sprintf("%d save files", n)
}

func (a *app) closed(g *engine.Game) error {
	open, err := a.running(g.Folder)
	if err != nil {
		return fmt.Errorf("could not tell whether the game is open: %w", err)
	}
	if len(open) > 0 {
		return fmt.Errorf("Close the game first (%s is open)", strings.Join(open, ", "))
	}
	return nil
}

// careful is the vault with one more look, right before a change, whether the
// game was started meanwhile.
func (a *app) careful(g *engine.Game) *vault.Vault {
	v := *a.vault
	v.Ready = func() error { return a.closed(g) }
	return &v
}

func (a *app) backup(g *engine.Game) error {
	if len(g.Places) == 0 {
		return errors.New("No saves were found, so there is nothing to back up")
	}
	if err := a.closed(g); err != nil {
		return err
	}
	_, err := a.create(g)
	return err
}

func (a *app) create(g *engine.Game) (*vault.Backup, error) {
	b, err := a.vault.Create(g.Name, g.Folder, g.Places)
	if err != nil {
		return nil, err
	}
	a.say("Backed up %s of %s as %s.", files(b.Files()), g.Name, b.ID)
	a.say("The copy was read back and compared: every byte is right.")
	return b, nil
}

func (a *app) list(g *engine.Game) error {
	list, err := a.vault.List(g.Folder)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		a.say("No backups of %s yet.", g.Name)
	}
	for _, b := range list {
		a.say("%s  %s, %s", b.ID, files(b.Files()), kind(b))
	}
	return nil
}

func kind(b *vault.Backup) string {
	s := "made by hand"
	switch {
	case b.Safety:
		s = "made just before an undo"
	case b.After != nil:
		s = "made before an unlock"
	}
	if b.Undone {
		s += ", put back since"
	}
	return s
}

func (a *app) undo(g *engine.Game, id string, full bool) error {
	if err := a.closed(g); err != nil {
		return err
	}
	if id == "" {
		b, err := a.vault.Latest(g.Folder)
		if err != nil {
			return err
		}
		id = b.ID
	} else if list, err := a.vault.List(g.Folder); err != nil {
		return err
	} else if !inList(list, id) {
		return errors.New("there is no such backup, or it is damaged or of another game")
	}
	kept, err := a.careful(g).Undo(id, full)
	if errors.Is(err, vault.ErrSame) {
		a.say("%s.", sentence(vault.ErrSame))
		return nil
	}
	if errors.Is(err, vault.ErrChanged) {
		return fmt.Errorf("%w. Nothing was changed. With undo -full the saves go back all the same, and what you have now is kept as a backup", err)
	}
	if err != nil {
		return err
	}
	a.say("The saves of %s are exactly as they were in %s.", g.Name, id)
	a.say("What was there until now is kept as %s.", kept.ID)
	return nil
}

func inList(list []*vault.Backup, id string) bool {
	for _, b := range list {
		if b.ID == id {
			return true
		}
	}
	return false
}
