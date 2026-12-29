package kirikiri

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// scan reads a game made of these files; names without a text are pictures.
func scan(t *testing.T, files map[string]string) *Gallery {
	t.Helper()
	g, err := Scan(slices.Sorted(maps.Keys(files)), func(name string) ([]byte, error) { return []byte(files[name]), nil })
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func show(marks []Mark) string {
	var out []string
	for _, m := range marks {
		out = append(out, strings.Join(m.Path, ".")+"="+m.Value)
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func (g *Gallery) check(t *testing.T, marks string) {
	t.Helper()
	if got := show(g.Marks); got != marks {
		t.Errorf("marks %q, want %q", got, marks)
	}
}

const first = "[wait time=200]\n*start|start\n[link storage=\"story.ks\"]Play[endlink][r]\n[link storage=gallery.ks target=*top]Gallery[endlink]\n[s]\n"

func TestMarksAskedOneByOne(t *testing.T) {
	story := `*ch1|Chapter 1
[image storage="ev01" layer=base page=fore]
@eval exp="sf.ev01 = true"
Some text.[l][r]
*ch2|Chapter 2
[eval exp="sf.ev02=true"][eval exp="f.met = 1"]
More text.[p]
[iscript]
sf.ev03 = 1;
sf.ending['good'] = "yes"; // a comment
[endscript]
[jump storage=first.ks]
`
	for name, page := range map[string]string{
		"if":     "[if exp=\"sf.ev01\"][image storage=ev01 layer=0][endif]\n@if exp=\"sf.ev02 == true\"\n[image storage=ev02 layer=0]\n@endif\n[if exp='sf[\"ev03\"] > 0'][button graphic=a target=*v][else][image storage=no layer=0][endif]\n[if exp=\"sf.ending.good=='yes'\"][image storage=x layer=0][endif]",
		"cond":   "[button graphic=1 target=*v cond=\"sf.ev01\"][button graphic=1 target=*v cond=sf.ev02][button graphic=1 target=*v cond=sf.ev03!=0]\n@button graphic=1 target=*v cond=\"sf.ending.good != ''\"",
		"entity": "[button graphic=&\"sf.ev01 ? 'ev01' : 'no'\" target=*v][button graphic=\"&sf.ev02 ? 'ev02' : 'no'\" target=*v][button graphic=\"&'ev' + (sf.ev03 ? 3 : 0)\" target=*v][button graphic=1 target=*v enabled=\"&sf.ending.good=='yes'\"]",
		"script": "[iscript]\ntf.a = sf.ev01 ? 'ev01' : 'no';\nif (sf.ev02) tf.b = 'ev02'; else tf.b = 'no';\nfunction pic(n) { if (sf['ev0' + n]) return 'ev0' + n; return 'no'; }\ntf.d = 'no';\ntf.d = 'x' if sf.ending.good == 'yes';\n[endscript]\n[button graphic=&tf.a target=*v][button graphic=&tf.b target=*v][button graphic=\"&pic(3)\" target=*v][button graphic=&tf.d target=*v]",
	} {
		t.Run(name, func(t *testing.T) {
			g := scan(t, map[string]string{"first.ks": first, "story.ks": story,
				"gallery.ks": "*top\n" + page + "\n[link storage=first.ks]Back[endlink]\n[s]\n*v\n[jump target=*top]\n"})
			g.check(t, `ending.good="yes" ev01=1 ev02=1 ev03=1`)
			if g.Unclear != 0 {
				t.Error(g.Unclear)
			}
		})
	}
}

func TestMarksThroughMacros(t *testing.T) {
	macros := `[macro name=cg][image storage=%storage layer=base page=%page|fore][eval exp="sf['cg_' + mp.storage] = true"][endmacro]
[macro name="thumb"]
[if exp="sf['cg_' + mp.file]"]
[button graphic=&"'s_' + mp.file" target=*view exp="&'tf.now = \'' + mp.file + '\''"]
[else]
[button graphic="none"]
[endif]
[endmacro]
[macro name=both][cg *][eval exp="f.last=mp.storage"][endmacro]
`
	g := scan(t, map[string]string{
		"macro.ks":   macros + "[return]\n",
		"first.ks":   "[call storage=macro.ks]\n" + first,
		"story.ks":   "[cg storage=a01]Text[p]\n*two|\n@cg storage=\"a02\" time=100\n[both storage=a03]\n*three\n[both storage='a04' page=back][gotostart]\n",
		"gallery.ks": "*top\n[thumb file=a01][thumb file=a02]\n@thumb file=a03\n[thumb file=a04][thumb file=never]\n[s]\n*view\n[image storage=&tf.now layer=0][p][jump target=*top]\n",
	})
	g.check(t, "cg_a01=1 cg_a02=1 cg_a03=1 cg_a04=1")
}

func TestMarksInLoops(t *testing.T) {
	story := ""
	for i := range 30 {
		story += fmt.Sprintf("*s%d|\nText.[p]\n[eval exp=\"sf.cg[%d] = true\"]\n", i, i)
	}
	for name, page := range map[string]string{
		"labels": `*top
[eval exp="tf.page = 0"]
*draw
[eval exp="tf.i = 0"]
*loop
[if exp="sf.cg[tf.page * 10 + tf.i]"]
[locate x="&tf.i % 5 * 100" y="&tf.i \ 5 * 100"]
[button graphic="&'s' + (tf.page * 10 + tf.i)" target=*view exp="&'tf.see = ' + tf.i"]
[endif]
[jump target=*loop cond="++tf.i < 10"]
[link target=*draw exp="tf.page++" cond="tf.page < 2"]Next[endlink]
[link target=*draw exp="tf.page--" cond="tf.page > 0"]Back[endlink]
[s]
*view
[p][jump target=*draw]
`,
		"a jump past": `*top
[eval exp="tf.i = 0"]
*loop
[jump target=*next cond="!sf.cg[tf.i]"]
[button graphic="&'s' + tf.i" target=*top]
*next
[jump target=*loop cond="++tf.i < 30"]
[s]
`,
		"script": `*top
[iscript]
tf.show = [];
for (var i = 0; i < 30; i++) {
	if (sf.cg[i]) tf.show.add('s' + i);
}
[endscript]
[s]
`,
	} {
		t.Run(name, func(t *testing.T) {
			var want []string
			for i := range 30 {
				want = append(want, fmt.Sprintf("cg.%d=1", i))
			}
			slices.Sort(want)
			scan(t, map[string]string{"first.ks": first, "story.ks": story, "gallery.ks": page}).check(t, strings.Join(want, " "))
		})
	}
}

func TestListsMadeAtTheStart(t *testing.T) {
	g := scan(t, map[string]string{
		"first.ks": "[iscript]\nScripts.execStorage('list.tjs');\n[endscript]\n[macro name=ev][image storage=%storage layer=base][eval exp=\"seen(mp.storage)\"][endmacro]\n" + first,
		"list.tjs": "var pictures = ['ev1', 'ev2', 'ev3', 'ev4'];\nfunction seen(name) { var i = pictures.find(name); if (i >= 0) sf.gallery[i] = true; }\n",
		"story.ks": "*a|\n[ev storage=ev1][p]\n*b|\n[ev storage=ev2][p]\n*c|\n[ev storage=bg3][ev storage=ev3][p]\n*d|\n[p]\n[s]\n",
		"gallery.ks": "*top\n[iscript]\nfor (var i = 0; i < pictures.count; i++) tf['p' + i] = sf.gallery[i] ? pictures[i] : 'none';\n[endscript]\n" +
			"[button graphic=&tf.p0][button graphic=&tf.p1][button graphic=&tf.p2][button graphic=&tf.p3]\n[s]\n",
	})
	g.check(t, "gallery.0=1 gallery.1=1 gallery.2=1")
}

func TestSettingsAreLeftAlone(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"on one page": {"config.ks": "*top\n" +
			"[if exp=sf.auto][image storage=on layer=0][endif][if exp=sf.wide][image storage=on layer=0][endif][if exp=sf.voice][image storage=on layer=0][endif]\n" +
			"[link target=*top exp=\"sf.auto=1\"]On[endlink][link target=*top exp=\"sf.auto=0\"]Off[endlink]" +
			"[link target=*top exp=\"sf.wide=1\"]On[endlink][link target=*top exp=\"sf.wide=0\"]Off[endlink]" +
			"[link target=*top exp=\"sf.voice=1\"]On[endlink][link target=*top exp=\"sf.voice=0\"]Off[endlink]\n[s]\n"},
		"switched": {"config.ks": "*top\n[button graphic=\"&sf.a ? 'on' : 'off'\" target=*a][button graphic=\"&sf.b ? 'on' : 'off'\" target=*b][button graphic=\"&sf.c ? 'on' : 'off'\" target=*c]\n[s]\n" +
			"*a\n[eval exp=\"sf.a = !sf.a\"][jump target=*top]\n*b\n[eval exp=\"sf.b = !sf.b\"][jump target=*top]\n*c\n[eval exp=\"sf.c ^= 1\"][jump target=*top]\n"},
		"in parts": {"config.ks": "*top\n[if exp=sf.a][image storage=on layer=0][endif][if exp=sf.b][image storage=on layer=0][endif][if exp=sf.c][image storage=on layer=0][endif]\n" +
			"[link target=*a1][link target=*a0][link target=*b1][link target=*b0][link target=*c1][link target=*c0]\n[s]\n" +
			"*a1\n[eval exp=\"sf.a=1\"][jump target=*top]\n*a0\n[eval exp=\"sf.a=0\"][jump target=*top]\n*b1\n[eval exp=\"sf.b=1\"][jump target=*top]\n*b0\n[eval exp=\"sf.b=0\"][jump target=*top]\n" +
			"*c1\n[eval exp=\"sf.c=1\"][jump target=*top]\n*c0\n[eval exp=\"sf.c=0\"][jump target=*top]\n"},
		"by a number": {"config.ks": "*top\n[button graphic=\"&sf.vol > 50 ? 1 : 2\"][button graphic=\"&sf.speed ? 1 : 2\"][button graphic=\"&sf.size ? 1 : 2\"]\n[s]\n",
			"set.ks": "*a\n[eval exp=\"sf.vol = 100\"]\n*b\n[eval exp=\"sf.vol = 60\"]\n*c\n[eval exp=\"sf.speed = f.x\"]\n*d\n[eval exp=\"sf.size=1\"]\n*e\n[eval exp=\"sf.size=2\"]\n"},
		"a password": {"config.ks": "*top\n[if exp=sf.a][image storage=on layer=0][endif][if exp=sf.b][image storage=on layer=0][endif][if exp=sf.c][image storage=on layer=0][endif]\n[s]\n",
			"word.ks": "*top\n[edit name=tf.word][link target=*ok]Go[endlink]\n[s]\n*ok\n[commit]\n[if exp=\"tf.word == 'rosebud'\"][eval exp=\"sf.a=1\"][eval exp=\"sf.b=1\"][eval exp=\"sf.c=1\"][endif]\n[s]\n"},
		"two values": {"config.ks": "*top\n[if exp=sf.a][image storage=on layer=0][endif][if exp=sf.b][image storage=on layer=0][endif][if exp=sf.c][image storage=on layer=0][endif]\n[s]\n",
			"set.ks": "*a\n[eval exp=\"sf.a=1\"]\n*b\n[eval exp=\"sf.b=1\"]\n*c\n[eval exp=\"sf.c=1\"]\n*d\n[eval exp=\"sf.a=2\"]\n*e\n[eval exp=\"sf.b=2\"]\n*f\n[eval exp=\"sf.c=2\"]\n"},
		"a value from elsewhere": {"config.ks": "*top\n[if exp=sf.a][image storage=on layer=0][endif][if exp=sf.b][image storage=on layer=0][endif][if exp=sf.c][image storage=on layer=0][endif]\n[s]\n",
			"set.ks": "*a\n[eval exp=\"sf.a=1\"]\n*b\n[eval exp=\"sf.b=1\"]\n*c\n[eval exp=\"sf.c=1\"]\n*d\n[eval exp=\"sf.a=f.x\"]\n*e\n[eval exp=\"sf.b=f.x\"]\n*f\n[eval exp=\"sf.c=f.x\"]\n"},
		"a password checked further on": {"config.ks": "*top\n[if exp=sf.a][image storage=on layer=0][endif][if exp=sf.b][image storage=on layer=0][endif][if exp=sf.c][image storage=on layer=0][endif]\n[s]\n",
			"word.ks": "*ok\n[commit]\n[jump target=*look]\n*look\n[if exp=\"tf.word == 'rosebud'\"][eval exp=\"sf.a=1\"][eval exp=\"sf.b=1\"][eval exp=\"sf.c=1\"][endif]\n[s]\n"},
		"a password checked below": {"config.ks": "*top\n[if exp=sf.a][image storage=on layer=0][endif][if exp=sf.b][image storage=on layer=0][endif][if exp=sf.c][image storage=on layer=0][endif]\n[s]\n",
			"word.ks": "*ok\n[commit]\n*look\n[if exp=\"tf.word == 'rosebud'\"][eval exp=\"sf.a=1\"][eval exp=\"sf.b=1\"][eval exp=\"sf.c=1\"][endif]\n[s]\n"},
		"hints shown once": {"config.ks": "*top\n[if exp=!sf.a][image storage=on layer=0][eval exp=sf.a=1][endif][if exp=!sf.b][image storage=on layer=0][eval exp=sf.b=1][endif][if exp=!sf.c][image storage=on layer=0][eval exp=sf.c=1][endif]\n[s]\n"},
		"marks that change nothing": {"config.ks": "*top\n[button graphic=1 cond=\"sf.a > 5\"][button graphic=1 cond=\"sf.b > 5\"][button graphic=1 cond=\"sf.c > 5\"]\n[s]\n",
			"set.ks": "*a\n[eval exp=\"sf.a=1\"]\n*b\n[eval exp=\"sf.b=1\"]\n*c\n[eval exp=\"sf.c=1\"]\n"},
		"one mark asked often": {"config.ks": "*top\n[button graphic=1 cond=sf.a][button graphic=\"&sf.a ? 1 : 2\"][button graphic=3 cond=\"sf.a == 1\"]\n[s]\n",
			"set.ks": "*a\n[eval exp=\"sf.a=1\"]\n*b\n[eval exp=\"sf.b=1\"]\n*c\n[eval exp=\"sf.c=1\"]\n"},
		"one mark with many ways out": {"config.ks": "*top\n[jump target=*x cond=sf.a][jump target=*y cond=sf.a][jump target=*z cond=sf.a]\n[s]\n*x\n[s]\n*y\n[s]\n*z\n[s]\n",
			"set.ks": "*a\n[eval exp=\"sf.a=1\"]\n"},
		"a story that remembers": {"config.ks": "*top\n[if exp=sf.a]She smiles.[r][endif][if exp=sf.b]He nods.[endif][if exp=sf.c]Again?[endif]\n[s]\n",
			"set.ks": "*a\n[eval exp=\"sf.a=1\"]\n*b\n[eval exp=\"sf.b=1\"]\n*c\n[eval exp=\"sf.c=1\"]\n"},
		"an ending that needs all": {"config.ks": "*top\n[jump target=*no cond=!sf.a][jump target=*no cond=!sf.b][jump target=*no cond=!sf.c]\n[image storage=true layer=0][s]\n*no\n[s]\n",
			"set.ks": "*a\n[eval exp=\"sf.a=1\"]\n*b\n[eval exp=\"sf.b=1\"]\n*c\n[eval exp=\"sf.c=1\"]\n"},
	} {
		t.Run(name, func(t *testing.T) {
			files["first.ks"] = "[jump storage=config.ks]\n"
			scan(t, files).check(t, "")
		})
	}
}

func TestResettingTheGalleryIsNoSetting(t *testing.T) {
	scan(t, map[string]string{
		"first.ks": first,
		"story.ks": "*a\n[eval exp=\"sf.a=1\"]\n*b\n[eval exp=\"sf.b=1\"]\n*c\n[eval exp=\"sf.c++\"]\n*d\n[eval exp=\"sf.d=(sf.d|1)\"]\n[s]\n" +
			"*wipe\n[eval exp=\"sf.a=0\"][eval exp=\"sf.b=0\"][eval exp=\"sf.c=0\"][eval exp=\"sf.d=0\"]\n[jump storage=first.ks]\n",
		"gallery.ks": "*top\n[eval exp=\"sf.a=0\" cond=\"sf.a === void\"]\n[button graphic=1 cond=sf.a][button graphic=1 cond=sf.b][button graphic=1 cond=sf.c][button graphic=1 cond=sf.d]\n[s]\n",
	}).check(t, "a=1 b=1 c=1 d=1")
}

func TestTheWayIntoTheGallery(t *testing.T) {
	g := scan(t, map[string]string{
		"first.ks": "[jump storage=title.ks]\n",
		"title.ks": "*title\n[link storage=story.ks]Play[endlink]\n[if exp=\"sf.clear\"][button graphic=extra storage=gallery.ks][endif]\n[if exp=\"sf.good && sf.bad\"][button graphic=more storage=more.ks][endif]\n[s]\n",
		"story.ks": "*a\n[eval exp=\"sf.a=1\"]\n*b\n[eval exp=\"sf.b=1\"]\n*c\n[eval exp=\"sf.c=1\"][eval exp=\"sf.d=1\"]\n*e1\n[eval exp=\"sf.good=1\"][eval exp=\"sf.clear=1\"][s]\n*e2\n[eval exp=\"sf.bad=1\"][eval exp=\"sf.clear=1\"][s]\n",
		"gallery.ks": "[if exp=sf.a][button graphic=1][endif][if exp=sf.b][button graphic=1][endif][if exp=sf.c][button graphic=1][endif]\n[link target=*two]2[endlink][link storage=title.ks]back[endlink]\n[s]\n" +
			"*two\n[if exp=sf.d][button graphic=1][endif]\n[link storage=gallery.ks]1[endlink]\n[s]\n",
		"more.ks": "[s]\n",
	})
	// The second page asks for one mark only, but it hangs on the first.
	g.check(t, "a=1 b=1 bad=1 c=1 clear=1 d=1 good=1")
}

// The page makes itself ready first and asks in a later block.
func TestTheWayIntoAGalleryThatCountsFirst(t *testing.T) {
	scan(t, map[string]string{
		"first.ks":   "*title\n[link storage=story.ks]Play[endlink][button graphic=extra storage=gallery.ks cond=sf.clear]\n[s]\n",
		"story.ks":   "*a\n[eval exp=\"sf.seen[0]=1\"]\n*b\n[eval exp=\"sf.seen[1]=1\"]\n*c\n[eval exp=\"sf.seen[2]=1\"][eval exp=\"sf.clear=1\"]\n[s]\n",
		"gallery.ks": "*page\n[cm][eval exp=\"tf.n=0\"]\n*next\n[button graphic=\"&'ev'+tf.n\" cond=\"sf.seen[tf.n]\"][eval exp=\"tf.n++\"][jump target=*next cond=\"tf.n<3\"]\n[s]\n",
	}).check(t, "clear=1 seen.0=1 seen.1=1 seen.2=1")
}

func TestPassedLabels(t *testing.T) {
	files := map[string]string{
		"first.ks":   first,
		"story.ks":   "*scene1|One\nText[p]\n*scene2|Two\nText[p]\n*scene3|\nText[p]\n[s]\n",
		"gallery.ks": "*top\n[link storage=story.ks target=*scene1 cond=\"sf.trail_story_scene1\"]1[endlink][link storage=story.ks target=*scene2 cond=\"sf.trail_story_scene2 > 0\"]2[endlink][link storage=story.ks target=*scene3 cond=\"sf.trail_story_scene3\"]3[endlink][link storage=story.ks target=*gone cond=\"sf.trail_story_gone\"]3[endlink]\n[s]\n",
	}
	scan(t, files).check(t, "")
	files["config.tjs"] = ";autoRecordPageShowing = true;\n"
	scan(t, files).check(t, "trail_story_scene1=1 trail_story_scene2=1 trail_story_scene3=1")
}

func TestUnclearNames(t *testing.T) {
	g := scan(t, map[string]string{"first.ks": first, "story.ks": "[s]\n",
		"gallery.ks": "*top\n[button graphic=1 cond=\"sf[System.getArgument('-x') + 'a']\"][button graphic=1 cond=\"sf.list.find('ev01') >= 0\"]\n[s]\n"})
	if g.Unclear != 2 || len(g.Marks) != 0 {
		t.Errorf("%+v", g)
	}
}

func TestTheCGModeAddOn(t *testing.T) {
	g := scan(t, map[string]string{
		"first.ks":        "[call storage=cg_mode_init.ks]\n" + first,
		"cg_mode_init.ks": "[iscript]\nvar cg = %[];\ncg.line = 4;\ncg.cg_storage = [\n['ev01a', 'ev01b', 'gone'],\n'EV02',\n'ev03'\n];\nif (sf.cg_mode_init === void) {\nsf.cg_flag = %[];\nfor (var i = 0; i < cg.cg_storage.count; i++) sf.cg_flag[i] = false;\nsf.cg_mode_init = 1;\n}\n[endscript]\n[return]\n",
		"story.ks":        "*a\n[eval exp=\"sf.cg_flag[0][0]=1\"]\n*b\n[eval exp=\"sf.cg_flag[1]=1\"]\n*c\n[eval exp=\"sf.cg_flag[2]=1\"]\n[s]\n",
		"gallery.ks":      "*top\n[button graphic=1 cond=\"sf.cg_flag[0][0]\"][button graphic=2 cond=\"sf.cg_flag[1]\"][button graphic=3 cond=\"sf.cg_flag[2]\"]\n[s]\n", "ev01a.png": "", "ev01b.png": "", "ev02.jpg": "", "ev03.tlg": "",
	})
	g.check(t, "")
	if got := show(g.Pictures); got != "cg_flag.0.0=1 cg_flag.0.1=1 cg_flag.1=1 cg_flag.2=1" || g.Missing != 1 {
		t.Errorf("%q, %d missing", got, g.Missing)
	}
}

func TestTheKAGEXGallery(t *testing.T) {
	files := map[string]string{
		"first.ks": "[s]\n", "cgmode.tjs": "class CgMode { function seen(n) { return sf[\"cg_\" + n.toUpperCase()]; } }",
		"cglist.csv": "#page,name\n1,ev01,ev01b\n2,ev02,gone\n\n", "ev01.png": "", "ev01b.png": "", "ev02.tlg": "",
	}
	g := scan(t, files)
	if got := show(g.Pictures); got != "cg_EV01=1 cg_EV01B=1 cg_EV02=1" || g.Missing != 1 {
		t.Errorf("%q, %d missing", got, g.Missing)
	}
	// Another tool's list of the same name says nothing.
	files["cgmode.tjs"] = "// nothing"
	if g := scan(t, files); len(g.Pictures) != 0 {
		t.Error(g.Pictures)
	}
}

func TestScriptsThatCannotBeRead(t *testing.T) {
	for want, read := range map[error]func(string) ([]byte, error){
		ErrLocked:   func(string) ([]byte, error) { return nil, ErrLocked },
		ErrCompiled: func(string) ([]byte, error) { return []byte("TJS2100\x00"), nil },
	} {
		if _, err := Scan([]string{"first.ks"}, read); !errors.Is(err, want) {
			t.Errorf("%v, want %v", err, want)
		}
	}
}

func TestBrokenScriptsEnd(t *testing.T) {
	for _, s := range []string{"[", "[if", "[if exp=\"", "@", "[macro name=a][a][endmacro][a]", "[macro name=a]", "[iscript]\nfor(;;)", "*a\n[jump target=*a]",
		"*a\n[eval exp=\"tf.i++\"][jump target=*a]", "[else]", "[endif][endif]", "[call target=*a]\n*a\n[call target=*a]", "[link target=*none]", "[if exp=sf.a][jump storage=none.ks]", "[button target=* cond=]", "\x00\xff[\xfe]"} {
		scan(t, map[string]string{"first.ks": s})
	}
}

// A long story must not keep the player waiting.
func TestLongStory(t *testing.T) {
	files := map[string]string{"first.ks": first}
	var story strings.Builder
	for i := range 20000 {
		fmt.Fprintf(&story, "*p%d|\n[if exp=\"f.love%d > %d\"][eval exp=\"f.mood = %d\"][else][eval exp=\"f.mood = f.old\"][endif]\nShe said something long.[l][r]\n[link target=*p%d]Yes[endlink][link target=*p%d exp=\"f.love%d++\"]No[endlink]\n[s]\n",
			i, i%9, i%7, i%5, (i+7)%20000, (i+13)%20000, i%9)
	}
	files["story.ks"] = story.String() + "*z1\n[eval exp=sf.a=1]\n*z2\n[eval exp=sf.b=1]\n*z3\n[eval exp=sf.c=1]\n[s]\n"
	files["gallery.ks"] = "*top\n[button graphic=1 cond=sf.a][button graphic=1 cond=sf.b][button graphic=1 cond=sf.c]\n[s]\n"
	start := time.Now()
	scan(t, files).check(t, "a=1 b=1 c=1")
	if took := time.Since(start); took > 20*time.Second {
		t.Error(took)
	}
}
