package testgames

import (
	"encoding/binary"
	"strings"
	"sync"
)

// nightBus is a small game that can be played with the real KAG 3. Its story
// has two ways; its gallery has four pictures and two scenes. The way there
// opens after the first ending. sf.speed and sf.frame are settings.
var nightBus = map[string]string{
	"scenario/first.ks": `; Night Bus, a made-up game
[macro name=still]
[image storage=%file|bus0 layer=base page=fore]
[eval exp="sf.seen[+mp.no] = 1"]
[endmacro]
[macro name=place]
[locate x=%x y=%y|160]
[endmacro]
[if exp="sf.seen === void"]
[eval exp="sf.seen = [], sf.endings = %[], sf.speed = 1"]
[endif]
[position layer=message0 page=fore left=0 top=0 width=640 height=480 marginl=0 margint=0 marginr=0 marginb=0 opacity=0 visible=true]
[wait time=100]
*title|
[cm]
[image storage=title layer=base page=fore]
[place x=0]
[button graphic=start storage=story.ks target=*start]
[if exp="sf.finished"]
[place x=80]
[button graphic=gallery storage=gallery.ks]
[endif]
[place x=160]
[button graphic=fast exp="sf.speed = 2" target=*title cond="sf.speed == 1"]
[button graphic=slow exp="sf.speed = 1" target=*title cond="sf.speed == 2"]
[place x=240]
[button graphic=end target=*end]
[s]

*end
[close ask=false]
[s]
`,
	"scenario/story.ks": `*start|The stop
[cm]
[still no=0 file=bus0]
The last bus is late.[l]
[place x=0]
[button graphic=sea target=*sea]
[place x=80]
[button graphic=hill target=*hill]
[s]

*sea|The sea
[cm]
[still no=1 file=bus1]
It stops at the sea.[l][cm]
[still no=2 file=bus2]
You wait for the sun.[l][cm]
[eval exp="sf.endings.sea = 1"]
[jump target=*over]

*hill|The hill
[cm]
[still no=3 file=bus3]
It climbs the hill.[l][cm]
[eval exp="sf.endings.hill = 1"]

*over
[if exp="tf.again"]
[eval exp="tf.again = 0"]
[jump storage=gallery.ks]
[endif]
[eval exp="sf.finished = 1"]
[jump storage=first.ks target=*title]
`,
	// The first edition had no scenes in its gallery; the patch adds them.
	"scenario/gallery.ks": `*page
[cm]
[s]
`,
}

const nightBusGallery = `*page|
[cm]
[image storage=title layer=base page=fore]
[eval exp="tf.no = 0"]
*next
[locate x="&tf.no * 80" y=160]
[button graphic="&'small' + tf.no" target="&'*show' + tf.no" cond="sf.seen[tf.no]"]
[button graphic=locked cond="!sf.seen[tf.no]"]
[eval exp="tf.no++"]
[jump target=*next cond="tf.no < 4"]
[place x=0 y=200]
[button graphic=sea exp="tf.again = 1" storage=story.ks target=*sea cond="sf.endings.sea"]
[button graphic=locked cond="!sf.endings.sea"]
[place x=80 y=200]
[button graphic=hill exp="tf.again = 1" storage=story.ks target=*hill cond="sf.endings.hill"]
[button graphic=locked cond="!sf.endings.hill"]
[place x=160 y=200]
[button graphic=end storage=first.ks target=*title]
[s]

*show0
[show file=bus0]
*show1
[show file=bus1]
*show2
[show file=bus2]
*show3
[show file=bus3]
`

// NightBus gives the files of Night Bus: those of its archive and those of
// the patch that came later.
var NightBus = sync.OnceValues(func() (data, patch map[string]string) {
	data = map[string]string{"system/Config.tjs": "// made up\r\n;saveDataMode = \"\"; // plain\r\n;dataName = \"data\";\r\n;autoRecordPageShowing = true;\r\n"}
	for name, text := range nightBus {
		data[name] = strings.ReplaceAll(text, "\n", "\r\n")
	}
	page := strings.Replace(nightBusGallery, "*page|\n", "*page|\n[macro name=show]\n[cm]\n[image storage=%file layer=base page=fore]\n[l]\n[jump target=*page]\n[endmacro]\n", 1)
	patch = map[string]string{"gallery.ks": strings.ReplaceAll(page, "\n", "\r\n")}
	button := func(name string, colour uint32) { data["image/"+name+".bmp"] = bmp(240, 40, colour) }
	for i, colour := range []uint32{0x2040c0, 0x3060d0, 0x4080e0, 0x50a0f0} {
		n := itoa(i)
		data["bgimage/bus"+n+".bmp"] = bmp(320, 240, colour)
		button("small"+n, colour)
	}
	data["bgimage/title.bmp"] = bmp(320, 240, 0x202020)
	for name, colour := range map[string]uint32{"start": 0xffffff, "gallery": 0xe000e0, "slow": 0x00a0a0, "fast": 0x00ffff, "end": 0xff0000,
		"sea": 0x008000, "hill": 0x00c000, "locked": 0x808080} {
		button(name, colour)
	}
	return data, patch
})

// glassGarden lists its pictures as KAGEX games do, in a table, and its
// scripts and save are written the way such games often are.
var glassGarden = map[string]string{
	"main/first.ks":   "*start\n[title name=\"Glass Garden\"]\n[s]\n",
	"main/Config.tjs": ";dataName = \"garden\";\n;saveDataMode = \"z\";\n",
	"main/list.tjs":   "function seenPicture(name)\n{\n\treturn sf[\"cg_\" + name.toUpperCase()];\n}\n",
	"main/cglist.csv": "#thumb,pictures\nthumb1,ev_rose,ev_rose_night\nthumb2,ev_pond\nthumb3,ev_lost\n",
}

// GlassGarden gives the files of the archive of Glass Garden.
func GlassGarden() map[string]string {
	out := map[string]string{"evimage/ev_rose.png": "made up", "evimage/ev_rose_night.png": "made up", "evimage/ev_pond.tlg": "made up"}
	for name, text := range glassGarden {
		out[name] = "\xff\xfe" + Wide(strings.ReplaceAll(text, "\n", "\r\n"))
	}
	return out
}

// KAGSave is a shared save as KAG writes it, plain or packed.
func KAGSave(packed bool, lines ...string) string {
	text := Wide(strings.Join(lines, "\r\n"))
	if !packed {
		return "\xff\xfe" + text
	}
	small := squeeze([]byte(text))
	out := binary.LittleEndian.AppendUint64([]byte("\xfe\xfe\x02\xff\xfe"), uint64(len(small)))
	return string(append(binary.LittleEndian.AppendUint64(out, uint64(len(text))), small...))
}

// busSave is what the real engine wrote after the short way to the hill.
var busSave = []string{"(const) %[",
	` "trail_story_over" => 1,`, ` "seen" => (const) [`, "  1,", "  void,", "  void,", "  1", " ],", ` "speed" => 1,`,
	` "trail_story_hill" => 1,`, ` "trail_story_start" => 1,`, ` "trail_first_title" => 2,`,
	` "endings" => (const) %[`, `  "hill" => 1`, " ],", ` "finished" => 1`, "]"}

func busFiles() files {
	data, patch := NightBus()
	return files{"nightbus.exe": KiriKiri2(""), "data.xp3": Pack(data, XP3Options{Compress: true}), "patch.xp3": Pack(patch, XP3Options{})}
}

func gardenFiles() files {
	return files{"garden.exe": KiriKiriZ("; options\r\n-datapath=\"$(personalpath)\\\\GlassGarden\"\r\n"), "data.xp3": Pack(GlassGarden(), XP3Options{Compress: true})}
}
