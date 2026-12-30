package tyrano

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
)

type box map[string]string

func (b box) List() ([]string, error) { return slices.Sorted(maps.Keys(b)), nil }
func (b box) Read(name string) ([]byte, error) {
	if s, ok := b[name]; ok {
		return []byte(s), nil
	}
	return nil, fs.ErrNotExist
}

// Written after the engine's own gallery scripts, in fewer words.
const macros = `
[macro name="cg_image_button"]
	[iscript]
		mp.graphic = mp.graphic.split(',');
		if(sf.cg_view[mp.graphic[0]]){ tf.is_cg_open = true; }
	[endscript]
	[button graphic=&mp.tmp_graphic[0] folder="bgimage"]
[endmacro]
[macro name="cg" ]
    [iscript]
        sf.cg_view[mp.storage] = "on";
    [endscript]
[endmacro]
[macro name="replay_image_button"]
	[iscript]
		if(sf.replay_view[mp.name]){ tf.is_replay_open = true; }
	[endscript]
[endmacro]
[macro name="setreplay" ]
    [iscript]
        sf.replay_view[mp.name] = {storage:mp.storage, target:mp.target};
    [endscript]
[endmacro]
[return]
`

func game(more box) box {
	g := box{
		"data/scenario/tyrano.ks": macros,
		"data/bgimage/room.jpg":   "", "data/bgimage/room2.jpg": "", "data/bgimage/ev/sea.png": "", "data/image/cat.jpg": "",
	}
	maps.Copy(g, more)
	return g
}

func scan(t *testing.T, files Files) *Gallery {
	t.Helper()
	g, err := Scan(files)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func names(m []Mark) string {
	var out []string
	for _, x := range m {
		out = append(out, x.Name)
	}
	return strings.Join(out, " ")
}

func TestFindsPicturesAndScenes(t *testing.T) {
	g := scan(t, game(box{
		"data/scenario/cg.ks":         "\ufeff[cg_image_button graphic=\"room.jpg,room2.jpg\" no_graphic='x.png' x=60 ]\r\n@cg_image_button graphic = ev/sea.png\r\n",
		"data/scenario/replay.ks":     "[replay_image_button name=\"one\" graphic=cat.jpg][replay_image_button name=two graphic=cat.jpg]",
		"data/scenario/day/scene1.ks": "text [cg storage=room.jpg][cg storage='cat.jpg'] text\n*day|Day one\n[setreplay name=one storage=\"day/scene1.ks\" target=\"*day\"]\n[setreplay name=two storage=day/scene1.ks]",
	}))
	if got := names(g.Pictures); got != "room.jpg ev/sea.png cat.jpg" {
		t.Errorf("pictures: %s", got)
	}
	if got := names(g.Scenes); got != "one two" {
		t.Errorf("scenes: %s", got)
	}
	if p := g.Pictures[0]; p.List != "cg_view" || p.Value != `"on"` {
		t.Errorf("%+v", p)
	}
	if p := g.Scenes[0]; p.List != "replay_view" || p.Value != `{"storage":"day/scene1.ks","target":"*day"}` {
		t.Errorf("%+v", p)
	}
	if p := g.Scenes[1]; p.Value != `{"storage":"day/scene1.ks"}` {
		t.Errorf("%+v", p)
	}
	if g.Missing != 0 || g.Unclear != 0 || g.Custom {
		t.Errorf("%+v", g)
	}
}

func TestLeavesOutWhatIsNotInTheGame(t *testing.T) {
	g := scan(t, game(box{
		"data/scenario/cg.ks": `
[cg_image_button graphic="gone.jpg"]
[cg_image_button graphic="room.jpg,gone.jpg"]
[cg storage="gone2.jpg"]
[replay_image_button name="never"]
[setreplay name=a storage=gone.ks target=*x]
[setreplay name=b storage=cg.ks target=*nolabel]
[setreplay name=c target=*here]
*here
`}))
	if len(g.Pictures) != 0 || len(g.Scenes) != 0 || g.Missing != 7 {
		t.Errorf("%+v", g)
	}
}

func TestReadsWhatTheEngineWouldRead(t *testing.T) {
	g := scan(t, game(box{"data/scenario/a.ks": `
;[cg storage=room.jpg]
/*
[cg storage=room.jpg]
*/
[iscript]
var s = "[cg storage=room.jpg]";
[endscript]
\[cg storage=room.jpg]
_  [cg storage = " room2.jpg " cond="f.a[0]==1"]
[ptext text="[cg storage=room.jpg]"]
[cg storage="ROOM.JPG" note]
`}))
	if got := names(g.Pictures); got != "room2.jpg ROOM.JPG" || g.Missing+g.Unclear != 0 {
		t.Errorf("%s %+v", got, g)
	}
}

func TestFollowsTheGamesOwnMacros(t *testing.T) {
	g := scan(t, game(box{
		"data/scenario/a.ks": "[ev storage=room.jpg][ev storage=room2.jpg x=1]\n[pass storage=ev/sea.png]\n[both]\n[loop]",
		"data/scenario/m.ks": `
[macro name=ev]
[bg storage=%storage]
[cg storage=%storage]
[endmacro]
[macro name=pass][cg *][endmacro]
[macro name=both][cg storage=%none|cat.jpg][cg storage=&mp.none][endmacro]
[macro name=loop]` + strings.Repeat("[loop]", 20) + `[endmacro]
[macro name=unused][cg storage=%storage][endmacro]
`}))
	if got := names(g.Pictures); got != "room.jpg room2.jpg ev/sea.png cat.jpg" || g.Unclear != 1 || g.Missing != 0 {
		t.Errorf("%s %+v", got, g)
	}
}

func TestSaysWhatIsPutTogetherWhilePlaying(t *testing.T) {
	g := scan(t, game(box{"data/scenario/a.ks": `[cg_image_button graphic=&f.list[0]][cg storage="&'a'+f.n+'.jpg'"][setreplay name=&f.n storage=a.ks][setreplay name=x storage=a.ks target=&f.t]`}))
	if g.Unclear != 4 || len(g.Pictures)+len(g.Scenes) != 0 {
		t.Errorf("%+v", g)
	}
}

func TestAGalleryOfItsOwnIsNotGuessed(t *testing.T) {
	// The tags are there, but the game made something else of them.
	g := scan(t, box{
		"data/bgimage/room.jpg":   "",
		"data/scenario/tyrano.ks": `[macro name=cg][eval exp="sf.my_list.push(mp.storage)"][endmacro][macro name=setreplay][endmacro]`,
		"data/scenario/a.ks":      "[cg storage=room.jpg][setreplay name=a storage=a.ks]",
	})
	if !g.Custom || len(g.Pictures)+len(g.Scenes) != 0 {
		t.Errorf("%+v", g)
	}
	// No such tags at all.
	g = scan(t, game(box{"data/scenario/a.ks": "[eval exp=\"sf.saw_ending=true\"]"}))
	if g.Custom || len(g.Pictures)+len(g.Scenes)+g.Missing+g.Unclear != 0 {
		t.Errorf("%+v", g)
	}
	// Only the gallery's buttons are the game's own.
	g = scan(t, box{
		"data/bgimage/room.jpg": "",
		"data/scenario/t.ks":    `[macro name=cg]` + "\n[iscript]\nsf.cg_view[mp.storage] = 'on';\n[endscript]\n[endmacro]",
		"data/scenario/a.ks":    "[cg storage=room.jpg]",
	})
	if g.Custom || names(g.Pictures) != "room.jpg" {
		t.Errorf("%+v", g)
	}
}

type broken struct{ box }

func (broken) Read(string) ([]byte, error) { return nil, errors.New("unreadable") }

func TestAnUnreadableScriptIsAnError(t *testing.T) {
	if _, err := Scan(broken{game(nil)}); err == nil {
		t.Error("no error")
	}
	for _, text := range []string{"[", "[[", "[cg", "[cg storage=", "@", "@ ", "*", "[macro]", "[macro name=a", "[endmacro]", "[iscript]", "[cg storage='a]", strings.Repeat("[", 5000), "[cg storage=%|]", "[cg storage=&]"} {
		scan(t, game(box{"data/scenario/a.ks": text}))
	}
}

type one string

func (one) List() ([]string, error)       { return []string{"data/scenario/a.ks"}, nil }
func (o one) Read(string) ([]byte, error) { return []byte(o), nil }

func TestAScriptWithNoEnd(t *testing.T) {
	if n := len(parse(strings.Repeat("[a]", 2*most))); n > most+3 {
		t.Error(n, "tags")
	}
	if _, err := Scan(one(strings.Repeat("[a]", most+1))); !errors.Is(err, ErrLarge) {
		t.Error(err)
	}
}
