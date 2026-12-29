package engine

import (
	"os"
	"path/filepath"
	"strings"
)

func unity(s System, g *Game) bool {
	list, _ := os.ReadDir(g.Folder)
	for _, d := range list {
		data := filepath.Join(g.Folder, d.Name())
		if !d.IsDir() || !strings.HasSuffix(d.Name(), "_Data") ||
			!isFile(data, "globalgamemanagers") && !isFile(data, "data.unity3d") && !isFile(data, "mainData") {
			continue
		}
		g.Engine, g.Name = "Unity", strings.TrimSuffix(d.Name(), "_Data")
		g.note("Every Unity game has a gallery of its own. How far this tool can help is looked at last.")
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
