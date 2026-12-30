package engine

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"vngalleryunlocker/naninovel"
)

func unity(s System, g *Game) bool {
	list, _ := os.ReadDir(g.Folder)
	for _, d := range list {
		data := filepath.Join(g.Folder, d.Name())
		if !d.IsDir() || !strings.HasSuffix(d.Name(), "_Data") ||
			!isFile(data, "globalgamemanagers") && !isFile(data, "data.unity3d") && !isFile(data, "mainData") {
			continue
		}
		g.data = data
		g.Engine, g.Name = "Unity", strings.TrimSuffix(d.Name(), "_Data")
		g.note("Unity has no standard gallery. This tool can open one kind, that of the Naninovel add-on. What a Unity game keeps in the Windows registry is not backed up and not changed.")
		info, _ := os.ReadFile(filepath.Join(data, "app.info"))
		company, product, _ := strings.Cut(strings.ReplaceAll(string(info), "\r", ""), "\n")
		product, _, _ = strings.Cut(product, "\n")
		if !plain(company) || !plain(product) {
			g.note("The game does not say in which folder it saves.")
			return true
		}
		g.Name = product
		s.saves(g, filepath.Join(s.localLow(), company, product))
		return true
	}
	return false
}

// planUnity opens the picture gallery of Naninovel, the one add-on whose
// save lists all its pictures by name.
func (g *Game) planUnity() (*Plan, error) {
	p := &Plan{Files: map[string][]byte{}}
	seen, listed := false, false
	for _, place := range g.Places {
		for _, file := range sharedSaves(place.Path, 3) {
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			seen = true
			save, found, err := naninovel.Unlock(data, strings.EqualFold(filepath.Ext(file), ".nson"))
			if errors.Is(err, naninovel.ErrNoList) {
				continue
			} else if err != nil {
				return nil, err
			}
			listed = true
			p.Pictures, p.New = max(p.Pictures, found.Pictures), max(p.New, found.New)
			p.Aside, p.Other = max(p.Aside, found.Paid), max(p.Other, found.Other)
			if found.New > 0 {
				p.Files[file] = save
			}
		}
	}
	switch {
	case listed && p.Pictures > 0:
		return p, nil
	case listed && p.Aside > 0:
		return nil, ErrAside
	case listed && p.Other == 0:
		return nil, ErrNoGallery
	case !listed && (seen || g.naninovel()):
		return nil, ErrNotPlayed
	case !listed:
		return nil, ErrUnity
	}
	return nil, ErrCustom
}

// sharedSaves finds the global save of Naninovel. It lies in a folder of its
// own, which some games split by player.
func sharedSaves(dir string, deep int) (out []string) {
	list, _ := os.ReadDir(dir)
	for _, d := range list {
		name := strings.ToLower(d.Name())
		if d.IsDir() && deep > 1 {
			out = append(out, sharedSaves(filepath.Join(dir, d.Name()), deep-1)...)
		} else if d.Type().IsRegular() && (name == "globalsave.nson" || name == "globalsave.json") {
			out = append(out, filepath.Join(dir, d.Name()))
		}
	}
	return out
}

// naninovel reports whether the game was built with that add-on.
func (g *Game) naninovel() bool {
	for _, name := range withEnding(filepath.Join(g.data, "Managed"), ".dll") {
		if strings.Contains(name, "Naninovel") {
			return true
		}
	}
	code, _ := os.ReadFile(filepath.Join(g.data, "il2cpp_data", "Metadata", "global-metadata.dat"))
	return bytes.Contains(code, []byte("Naninovel"))
}
