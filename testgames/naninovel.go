package testgames

import (
	"bytes"
	"compress/flate"
	"encoding/json"
	"slices"
)

type table struct {
	Keys   []string `json:"keys"`
	Values []any    `json:"values"`
}

// NaniSave is a shared save of Naninovel: all names, and which are open.
func NaniSave(names, open []string) string {
	list := table{Keys: names, Values: []any{}}
	if names == nil {
		list.Keys = []string{}
	}
	for _, n := range names {
		list.Values = append(list.Values, slices.Contains(open, n))
	}
	inner, _ := json.Marshal(map[string]any{"UnlockablesMap": list})
	outer, _ := json.Marshal(map[string]any{"objectJsonMap": table{
		Keys:   []string{"Naninovel.CustomVariableManager+GlobalState, Elringus.Naninovel.Runtime", "Naninovel.UnlockableManager+GlobalState, Elringus.Naninovel.Runtime"},
		Values: []any{`{"GlobalVariableMap":{"keys":["g_end"],"values":["false"]}}`, string(inner)},
	}})
	return "\ufeff" + string(outer)
}

var tramItems = []string{"CG/Stop_1", "CG/Stop_2", "CG/Depot", "CG/Night Rain", "CG/Patreon_Extra", "Tips/Depot", "FirstRide"}

// Tram is the save of Last Tram with these pictures open.
func Tram(open ...string) string { return NaniPack(NaniSave(tramItems, open)) }

// TramText is the same save unpacked and with nothing open.
func TramText() string { return NaniSave(tramItems, nil) }

// NaniPack packs a text the way Naninovel does.
func NaniPack(text string) string {
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestSpeed)
	w.Write([]byte(text))
	w.Close()
	return b.String()
}
