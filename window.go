package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"vngalleryunlocker/engine"
	"vngalleryunlocker/vault"
)

//go:embed web
var web embed.FS

// view is one game as the page shows it.
type view struct {
	Path, Name, Engine, Form string
	Pictures, Scenes, Marks  int
	New                      int      // still closed
	Found                    string   // the same in words, with what was left out
	Files                    []string // that an unlock would change
	Saves                    []saves
	Looked                   []string // when there are no saves
	Notes                    []string
	Backups                  []backup
	CanUndo, SavedSince      bool
	Problem                  string  // why nothing can be unlocked
	Done                     string  // what was just done
	Several                  []place // the games, when the folder holds more than one
}

type saves struct {
	Path  string
	Files int
}

type backup struct {
	ID, Kind string
	Made     time.Time
	Files    int
}

type place struct {
	Name, Path string
	Game       bool
}

type request struct {
	Path, ID string
	Full     bool
}

type server struct {
	mu      sync.Mutex // one change at a time
	app     *app
	handler http.Handler
	stay    stay
}

const policy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; " +
	"img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// serve opens the window and returns when it was closed.
func (a *app) serve(path string) error {
	// 127.0.0.1 can only be reached from this computer.
	l, err := net.Listen("tcp", "127.0.0.1:"+os.Getenv("VNGU_PORT"))
	if err != nil {
		return fmt.Errorf("the window could not be opened: %w", err)
	}
	if a.first = path; path != "" {
		if a.first, err = filepath.Abs(path); err != nil {
			return err
		}
	}
	address := "http://" + l.Addr().String() + "/"
	s := newServer(l.Addr().String(), a)
	a.say("VN Gallery Unlocker is running. It stops when its window is closed.")
	a.say("If no window opens, open this address in your browser: %s", address)
	closed := make(chan error, 2)
	s.stopWhenUnused(5*time.Minute, 15*time.Second, func() {
		s.mu.Lock() // let a change finish first
		closed <- nil
	})
	go func() { closed <- http.Serve(l, s) }()
	if err := showWindow(address); err != nil {
		a.say("No window could be opened: %v", err)
	} else {
		leaveConsole()
	}
	return <-closed
}

// newServer serves the page and does its work. host is the only address it
// answers to, so another website cannot reach it through the browser.
func newServer(host string, a *app) *server {
	s := &server{app: a}
	pages, _ := fs.Sub(web, "web")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(pages))
	mux.HandleFunc("GET /api/stay", s.stay.serve)
	mux.HandleFunc("GET /api/games", func(w http.ResponseWriter, _ *http.Request) {
		games := []place{}
		for _, p := range a.find() {
			games = append(games, place{filepath.Base(p), p, true})
		}
		send(w, http.StatusOK, map[string]any{"Games": games, "First": a.first, "Version": version})
	})
	mux.HandleFunc("GET /api/folder", folder)
	mux.HandleFunc("POST /api/backups", func(w http.ResponseWriter, _ *http.Request) {
		err := os.MkdirAll(a.vault.Dir, 0o700)
		if err == nil {
			err = showFolder(a.vault.Dir)
		}
		reply(w, map[string]string{"Path": a.vault.Dir}, err)
	})
	do := func(act func(*app, *engine.Game, request) error) http.HandlerFunc { return s.game(act) }
	mux.HandleFunc("POST /api/open", do(func(*app, *engine.Game, request) error { return nil }))
	mux.HandleFunc("POST /api/unlock", do(func(a *app, g *engine.Game, _ request) error { return a.unlock(g) }))
	mux.HandleFunc("POST /api/backup", do(func(a *app, g *engine.Game, _ request) error { return a.backup(g) }))
	mux.HandleFunc("POST /api/undo", do(func(a *app, g *engine.Game, r request) error {
		err := a.undo(g, r.ID, r.Full)
		if errors.Is(err, vault.ErrChanged) {
			return errors.New("the game has saved since, so nothing was changed. Press the button again to go back all the same")
		}
		return err
	}))
	s.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		api := strings.HasPrefix(r.URL.Path, "/api/")
		if r.Host != host || api && r.Header.Get("X-Unlocker") != "1" {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
	return s
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

func send(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(value)
}

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		send(w, http.StatusBadRequest, map[string]string{"Error": sentence(err) + "."})
		return
	}
	send(w, http.StatusOK, value)
}

// game opens the game that a request names, does the work with the same
// steps as the command line and shows the game as it is after that.
func (s *server) game(act func(*app, *engine.Game, request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var ask request
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&ask); err != nil {
			reply(w, nil, errors.New("the request could not be read"))
			return
		}
		// Windows copies a path with quotes around it.
		path := strings.TrimSpace(strings.Trim(strings.TrimSpace(ask.Path), `"`))
		if path == "" {
			reply(w, nil, errors.New("first give the folder of a game"))
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		g, err := s.app.sys.Open(path)
		var many *engine.Several
		if errors.As(err, &many) {
			v := view{Path: path}
			for _, f := range many.Folders {
				v.Several = append(v.Several, place{filepath.Base(f), f, true})
			}
			reply(w, v, nil)
			return
		}
		if errors.Is(err, fs.ErrNotExist) {
			err = errors.New("there is no such folder")
		}
		said := &strings.Builder{}
		work := *s.app
		work.out = said
		if err == nil {
			err = act(&work, g, ask)
		}
		if err != nil {
			reply(w, nil, err)
			return
		}
		if g, err = s.app.sys.Open(g.Folder); err != nil {
			reply(w, nil, err)
			return
		}
		v, err := s.app.view(g)
		if err == nil {
			v.Done = strings.TrimSpace(said.String())
		}
		reply(w, v, err)
	}
}

func (a *app) view(g *engine.Game) (*view, error) {
	v := &view{Path: g.Folder, Name: g.Name, Engine: g.Engine, Form: g.Form, Notes: g.Notes}
	for _, p := range g.Places {
		n, err := vault.Count(p)
		if err != nil {
			return nil, err
		}
		v.Saves = append(v.Saves, saves{p.Path, n})
	}
	if len(g.Places) == 0 && g.Protected == "" && len(g.Looked) > 0 {
		v.Looked = g.Looked
		v.Problem = "No saves were found yet. Start the game once, save, close it and look again."
	} else if g.Protected != "" {
		v.Problem = g.Protected
	} else if p, err := g.Plan(); err != nil {
		v.Problem = sentence(err) + "."
	} else {
		v.Pictures, v.Scenes, v.Marks, v.New, v.Found = p.Pictures, p.Scenes, p.Marks, p.New, p.String()
		if p.Note != "" {
			v.Notes = append(slices.Clone(v.Notes), p.Note)
		}
		v.Files = slices.Sorted(maps.Keys(p.Files))
	}
	list, err := a.vault.List(g.Folder)
	if err != nil {
		return nil, err
	}
	for _, b := range list {
		v.Backups = append(v.Backups, backup{b.ID, kind(b), b.Made, b.Files()})
	}
	if b, err := a.vault.Latest(g.Folder); err == nil {
		same, since, err := a.vault.State(b)
		if err != nil {
			return nil, err
		}
		v.CanUndo, v.SavedSince = !same, since
	}
	return v, nil
}

// folder lists the folders in a folder, for choosing a game by hand.
func folder(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Path, Parent string
		Folders      []place
	}{Folders: []place{}}
	dir := r.URL.Query().Get("path")
	if dir == "" {
		home, _ := os.UserHomeDir()
		places := []string{home}
		if runtime.GOOS == "windows" {
			places = append(places, drives()...)
		} else {
			places = append(places, "/")
		}
		for _, p := range places {
			if p != "" {
				out.Folders = append(out.Folders, place{p, p, false})
			}
		}
		reply(w, out, nil)
		return
	}
	dir, err := filepath.Abs(dir)
	if err == nil {
		var list []os.DirEntry
		if list, err = os.ReadDir(dir); err == nil {
			out.Path = dir
			if up := filepath.Dir(dir); up != dir {
				out.Parent = up
			}
			for _, e := range list {
				full := filepath.Join(dir, e.Name())
				if st, err := os.Stat(full); err == nil && st.IsDir() && !strings.HasPrefix(e.Name(), ".") {
					out.Folders = append(out.Folders, place{e.Name(), full, engine.Likely(full)})
				}
			}
		}
	}
	if err != nil {
		err = errors.New("this folder could not be opened")
	}
	reply(w, out, err)
}
