package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"vngalleryunlocker/testgames"
)

func TestFindsGamesInTheUsualPlaces(t *testing.T) {
	d := newDesk(t)
	home := t.TempDir()
	env := testgames.Player{Home: home}.Env
	if err := os.Rename(d.games, filepath.Join(home, "Downloads")); err != nil {
		t.Fatal(err)
	}
	os.Mkdir(filepath.Join(home, "Downloads", "holiday.pictures"), 0o755)
	os.MkdirAll(filepath.Join(home, "Downloads", "0"), 0o755)
	os.WriteFile(filepath.Join(home, "Downloads", "0", "0.txt"), []byte("shopping list"), 0o644)
	var names []string
	for _, p := range findGames(commonPlaces("linux", env)) {
		names = append(names, filepath.Base(p))
	}
	// Not the Ren'Py game, and not the Unity game that this tool cannot open.
	want := []string{"Glass Garden", "Last Tram", "Night Bus", "Old Harbour", "Paper Moon", "Rain Diary", "Sealed Box", "Snow Letter", "Tea House"}
	if !slices.Equal(names, want) {
		t.Errorf("%q", names)
	}
}

func TestSteamLibraries(t *testing.T) {
	got := steamLibraries("\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"D:\\\\Steam Games\"\n\t}\n}\n")
	if len(got) != 1 || got[0] != `D:\Steam Games` {
		t.Errorf("%q", got)
	}
}
