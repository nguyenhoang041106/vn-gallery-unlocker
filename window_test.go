package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testHost = "127.0.0.1:1"

func ask(t *testing.T, s http.Handler, method, path string, body any, into any) int {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "http://"+testHost+path, bytes.NewReader(b))
	r.Header.Set("X-Unlocker", "1")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			t.Fatalf("%s: %v: %s", path, err, w.Body)
		}
	}
	return w.Code
}

type failure struct{ Error string }

func TestTheWindowUnlocksAndUndoes(t *testing.T) {
	d := newDesk(t)
	game := filepath.Join(d.games, "Old Harbour")
	s := newServer(testHost, d.app)
	all := []string{d.games, filepath.Join(d.games, "..", "Player")}
	was := tree(t, all...)
	var v view
	// Windows copies a path with quotes around it.
	if code := ask(t, s, "POST", "/api/open", request{Path: ` "` + game + `" `}, &v); code != 200 {
		t.Fatalf("open: %d %+v", code, v)
	}
	if v.Name != "Old Harbour" || v.Engine != "NScripter" || v.Pictures != 4 || v.Scenes != 2 || v.Marks != 4 || v.New != 9 ||
		len(v.Saves) != 1 || v.Saves[0].Files != 5 || len(v.Files) != 3 || v.CanUndo || v.Problem != "" || v.Done != "" || len(v.Backups) != 0 {
		t.Errorf("open: %+v", v)
	}
	if n := changes(was, tree(t, all...)); n != 0 {
		t.Errorf("looking changed %d files", n)
	}
	v = view{}
	ask(t, s, "POST", "/api/unlock", request{Path: game}, &v)
	if v.New != 0 || !v.CanUndo || v.SavedSince || len(v.Files) != 0 || len(v.Backups) != 1 || !strings.Contains(v.Done, "is open") {
		t.Errorf("unlock: %+v", v)
	}
	v = view{}
	ask(t, s, "POST", "/api/undo", request{Path: game}, &v)
	if v.New != 9 || v.CanUndo || len(v.Backups) != 2 || !strings.Contains(v.Done, "exactly as they were") {
		t.Errorf("undo: %+v", v)
	}
	if n := changes(was, tree(t, all...)); n != 0 {
		t.Errorf("%d files are different after the undo", n)
	}
}

func TestTheWindowAsksWhenTheGameHasSavedSince(t *testing.T) {
	d := newDesk(t)
	game := filepath.Join(d.games, "Tea House")
	s := newServer(testHost, d.app)
	was := tree(t, d.games)
	var v view
	ask(t, s, "POST", "/api/unlock", request{Path: game}, &v)
	file := filepath.Join(game, "teahouse_tyrano_data.sav")
	os.WriteFile(file, []byte("played on"), 0o644)
	v = view{}
	ask(t, s, "POST", "/api/open", request{Path: game}, &v)
	if !v.CanUndo || !v.SavedSince {
		t.Errorf("%+v", v)
	}
	var e failure
	if code := ask(t, s, "POST", "/api/undo", request{Path: game}, &e); code != 400 || !strings.Contains(e.Error, "saved since") || strings.Contains(e.Error, "-full") {
		t.Errorf("%d %+v", code, e)
	}
	v = view{}
	if ask(t, s, "POST", "/api/undo", request{Path: game, Full: true}, &v); v.CanUndo {
		t.Errorf("%+v", v)
	}
	if n := changes(was, tree(t, d.games)); n != 0 {
		t.Errorf("%d files are different", n)
	}
	// What was there just before is in the list and can be put back too.
	newest := v.Backups[0]
	if !strings.Contains(newest.Kind, "before an undo") || newest.Files != v.Saves[0].Files {
		t.Errorf("%+v", newest)
	}
	v = view{}
	ask(t, s, "POST", "/api/undo", request{Path: game, ID: newest.ID, Full: true}, &v)
	if data, _ := os.ReadFile(file); string(data) != "played on" || v.Done == "" {
		t.Errorf("%q %+v", data, v)
	}
	if code := ask(t, s, "POST", "/api/undo", request{Path: game, ID: "../x", Full: true}, &e); code != 400 {
		t.Error("took a wrong name")
	}
}

func TestTheWindowBacksUpAndSaysWhatStopsIt(t *testing.T) {
	d := newDesk(t)
	s := newServer(testHost, d.app)
	ferry := filepath.Join(d.games, "Star Ferry")
	var v view
	ask(t, s, "POST", "/api/backup", request{Path: ferry}, &v)
	if !strings.Contains(v.Problem, "made with Naninovel") || !strings.Contains(v.Done, "every byte is right") || len(v.Backups) != 1 || v.CanUndo || v.New != 0 {
		t.Errorf("%+v", v)
	}
	var e failure
	if code := ask(t, s, "POST", "/api/unlock", request{Path: ferry}, &e); code != 400 || !strings.HasSuffix(e.Error, ".") {
		t.Errorf("%d %+v", code, e)
	}
	if code := ask(t, s, "POST", "/api/open", request{Path: t.TempDir()}, &e); code != 400 || !strings.Contains(e.Error, "does not look like a game") {
		t.Errorf("%d %+v", code, e)
	}
	if code := ask(t, s, "POST", "/api/open", request{Path: " "}, &e); code != 400 || !strings.Contains(e.Error, "folder") {
		t.Errorf("%d %+v", code, e)
	}
	d.running = func(string) ([]string, error) { return []string{"nightbus.exe"}, nil }
	was := tree(t, d.games)
	for _, act := range []string{"unlock", "backup", "undo"} {
		if code := ask(t, s, "POST", "/api/"+act, request{Path: filepath.Join(d.games, "Night Bus")}, &e); code != 400 || !strings.Contains(e.Error, "Close the game first") {
			t.Errorf("%s: %d %+v", act, code, e)
		}
	}
	if n := changes(was, tree(t, d.games)); n != 0 {
		t.Error("changed something")
	}
	os.RemoveAll(filepath.Join(d.games, "Night Bus", "savedata"))
	v = view{}
	ask(t, s, "POST", "/api/open", request{Path: filepath.Join(d.games, "Night Bus")}, &v)
	if !strings.Contains(v.Problem, "Start the game once") || len(v.Looked) == 0 || len(v.Saves) != 0 {
		t.Errorf("%+v", v)
	}
	v = view{}
	ask(t, s, "POST", "/api/open", request{Path: d.games}, &v)
	if len(v.Several) != 11 || v.Several[0].Name == "" || v.Several[0].Path == "" {
		t.Errorf("%+v", v)
	}
}

func TestTheWindowListsGamesAndFolders(t *testing.T) {
	d := newDesk(t)
	d.find = func() []string { return []string{filepath.Join(d.games, "Night Bus")} }
	d.first = filepath.Join(d.games, "Tea House")
	s := newServer(testHost, d.app)
	var list struct {
		Games          []place
		First, Version string
	}
	ask(t, s, "GET", "/api/games", nil, &list)
	if len(list.Games) != 1 || list.Games[0].Name != "Night Bus" || list.First != d.first || list.Version != version {
		t.Errorf("%+v", list)
	}
	var f struct {
		Path, Parent string
		Folders      []place
	}
	ask(t, s, "GET", "/api/folder?path="+strings.ReplaceAll(d.games, " ", "%20"), nil, &f)
	games := 0
	for _, x := range f.Folders {
		if x.Game {
			games++
		}
	}
	if f.Path != d.games || f.Parent != filepath.Dir(d.games) || len(f.Folders) != 12 || games != 9 {
		t.Errorf("%d games, %+v", games, f)
	}
	if ask(t, s, "GET", "/api/folder?path=", nil, &f); len(f.Folders) == 0 {
		t.Error("no place to begin")
	}
	var e failure
	if code := ask(t, s, "GET", "/api/folder?path=/no/such/folder", nil, &e); code != 400 || e.Error == "" {
		t.Error(code, e)
	}
}

func TestOnlyItsOwnPageIsAnswered(t *testing.T) {
	d := newDesk(t)
	s := newServer(testHost, d.app)
	for name, change := range map[string]func(*http.Request){
		"another site by name": func(r *http.Request) { r.Host = "evil.example:1" },
		"a form of a website":  func(r *http.Request) { r.Header.Del("X-Unlocker") },
	} {
		r := httptest.NewRequest("POST", "http://"+testHost+"/api/unlock", strings.NewReader(`{"Path":"x"}`))
		r.Header.Set("X-Unlocker", "1")
		change(r)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	for _, name := range []string{"/", "/app.js", "/style.css", "/icon.svg"} {
		r := httptest.NewRequest("GET", "http://"+testHost+name, nil)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.Len() == 0 || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
}
