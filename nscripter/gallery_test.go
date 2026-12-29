package nscripter

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// scan reads a script that comes with settings for all three lists.
func scan(t *testing.T, script string, files ...string) *Gallery {
	t.Helper()
	return Scan([]byte("*define\nglobalon\nfilelog\nlabellog\n"+script+"\n"), files)
}

func (g *Gallery) check(t *testing.T, files, labels string, flags ...int) {
	t.Helper()
	if got := strings.Join(slices.Sorted(slices.Values(g.Files)), " "); got != files {
		t.Errorf("files %q, want %q", got, files)
	}
	if got := strings.Join(slices.Sorted(slices.Values(g.Labels)), " "); got != labels {
		t.Errorf("labels %q, want %q", got, labels)
	}
	if got := slices.Sorted(maps.Keys(g.Flags)); !slices.Equal(got, flags) {
		t.Errorf("flags %v, want %v", got, flags)
	}
}

func TestPicturesAndScenesNamedOneByOne(t *testing.T) {
	g := scan(t, `game
*start
bg "cg\a.jpg",1
goto *cgmode
*cgmode
if fchk "cg\a.jpg" lsp 1,"cg\a.jpg",0,0
notif fchk "cg/B.jpg" goto *next
if fchk "cg\gone.jpg" lsp 1,"cg\gone.jpg",0,0
*next
if lchk *scene1 & %5=0 lsp 3,"s1.bmp",0,0
if lchk "*Scene2" lsp 4,"s2.bmp",0,0
if lchk *nowhere lsp 4,"s2.bmp",0,0
end
*scene1
return
*scene2
return`, `CG\A.JPG`, `cg\b.jpg`)
	g.check(t, `CG\A.JPG CG\B.JPG`, "SCENE1 SCENE2")
	if g.Missing != 2 || g.Unclear != 0 {
		t.Errorf("%d missing, %d unclear", g.Missing, g.Unclear)
	}
}

// The loop of a gallery that a maker published as an example: names are put
// together, a string in brackets asks too, and pages turn on a click.
func TestPicturesNamedInALoopWithPages(t *testing.T) {
	var files []string
	for i := range 12 {
		files = append(files, fmt.Sprintf(`3\%d.jpg`, i))
	}
	g := scan(t, `numalias loop,20
numalias page,21
stralias dir,"3\"
game
*start
mov %page,0
*gallery
csp -1:mov %lsp,10
for %loop =0 to 5
itoa $0,%loop+%page*6
mov $1,dir+$0 +".jpg"
mov $2,":c;3\"+$0 +"_s.jpg"
lsp %30,($1)$2":c;6\non_disp.jpg",%x,%y
if %loop==2 mov %40,50:add %41,%42 +%43
inc %30
next
*wait
btnwait %1
if %1=0 goto *wait
if %1=31 & %page<1 inc %page:goto *gallery
if %1=32 && %page>0 dec %page:goto *gallery
goto *wait`, files...)
	slices.Sort(files)
	g.check(t, strings.ToUpper(strings.Join(files, " ")), "")
}

func TestNumberedFlags(t *testing.T) {
	story := ""
	for i := range 4 {
		story += fmt.Sprintf("*scene%d\nbg \"%d.jpg\",1\n`Some text.\\\nmov %%%d,1\n", i, i, 210+i)
	}
	for name, page := range map[string]string{
		"one by one": "if %210=1 lsp 1,\"0.jpg\",0,0\nif %211>0 lsp 2,\"1.jpg\",0,0\nnotif %212=0 lsp 3,\"2.jpg\",0,0\nif %213<>1 lsp 4,\"no.jpg\",0,0",
		"in a loop":  "for %1=0 to 9\nitoa $1,%1\nif %(210+%1)=1 lsp %1,$1+\".jpg\",0,0\nnext",
		"by pointer": "mov %5,209\nfor %1=1 to 4\nadd %5,1\nif %%5=0 lsp %1,\"no.jpg\",0,0\nif %%5=1 lsp %1,\"yes.jpg\",0,0\nnext",
		"by copy":    "for %1=0 to 3\nmov %6,%(%1+210)\nif %6=1 lsp %1,\"yes.jpg\",0,0\nnext",
		"by skip":    "for %1=0 to 3\nif %(%1+210)=0 skip 2\nlsp %1,\"yes.jpg\",0,0\nnext",
	} {
		t.Run(name, func(t *testing.T) {
			g := scan(t, "game\n*start\nclick\n"+story+"goto *start\n*cgmode\n"+page+"\nbtnwait %0\nreturn")
			g.check(t, "", "", 210, 211, 212, 213)
			if g.Flags[210] != 1 {
				t.Error(g.Flags)
			}
		})
	}
}

func TestFlagsSetThroughASubroutine(t *testing.T) {
	page := "*cgmode\nfor %1=0 to 3\nif %(300+%1)=2 lsp %1,\"yes.jpg\",0,0\nnext\nreturn\n"
	scan(t, "defsub cgon\ngame\n*start\ncgon 0:cgon 1\n`text\ncgon 2\ncgon 3\nend\n*cgon\ngetparam %9\nmov %(300+%9),2\nreturn\n"+page).check(t, "", "", 300, 301, 302, 303)
	scan(t, "game\n*start\nmov %9,300:gosub *on\nmov %9,301:gosub *on\nmov %9,302:gosub *on\nend\n*on\nmov %%9,2\nreturn\n"+page).check(t, "", "", 300, 301, 302)
}

func TestSettingsAreNotTakenForAGallery(t *testing.T) {
	for name, script := range map[string]string{
		"switched in one place": `*config
if %201=1 lsp 1,"on.bmp",0,0
if %202=1 lsp 2,"on.bmp",0,0
if %203=1 lsp 3,"on.bmp",0,0
btnwait %0
if %0=1 mov %201,1
if %0=2 mov %201,0
if %0=3 mov %202,1
if %0=4 mov %202,0
if %0=5 mov %203,1
if %0=6 mov %203,0
goto *config`,
		"switched in many places": `*config
if %201=1 lsp 1,"on.bmp",0,0
if %202=1 lsp 2,"on.bmp",0,0
if %203=1 lsp 3,"on.bmp",0,0
goto *config
*a1
mov %201,1:return
*a0
mov %201,0:return
*b1
mov %202,1:return
*b0
mov %202,0:return
*c1
mov %203,1:return
*c0
mov %203,0:return`,
		"more than one value": `*a
mov %201,1:mov %202,1:mov %203,1:return
*b
mov %201,2:mov %202,2:mov %203,2:return
*page
if %201=1 lsp 1,"on.bmp",0,0
if %202=1 lsp 2,"on.bmp",0,0
if %203=1 lsp 3,"on.bmp",0,0`,
		"counted": `*a
inc %201:add %202,1:mov %203,%203+1:return
*page
if %201=1 lsp 1,"on.bmp",0,0
if %202=1 lsp 2,"on.bmp",0,0
if %203=1 lsp 3,"on.bmp",0,0`,
		"only two": `*a
mov %201,1:mov %202,1:return
*page
if %201=1 lsp 1,"on.bmp",0,0
if %202=1 lsp 2,"on.bmp",0,0`,
		"never set": `*page
if %201=1 lsp 1,"on.bmp",0,0
if %202=1 lsp 2,"on.bmp",0,0
if %203=1 lsp 3,"on.bmp",0,0`,
		"needed together": `*a
mov %201,1:mov %202,1:mov %203,1:return
*page
if %201=1 & %202=1 & %203=1 lsp 1,"true route.bmp",0,0`,
		"no pictures": `*a
mov %201,1:mov %202,1:mov %203,1:return
*page
if %201=1 mov %1,1
if %202=1 mov %1,2
if %203=1 mov %1,3`,
		"not kept": `*a
mov %101,1:mov %102,1:mov %103,1:return
*page
if %101=1 lsp 1,"on.bmp",0,0
if %102=1 lsp 2,"on.bmp",0,0
if %103=1 lsp 3,"on.bmp",0,0`,
	} {
		if g := scan(t, "game\n*start\nend\n"+script); len(g.Flags) != 0 {
			t.Errorf("%s: %v", name, g.Flags)
		}
	}
}

// The gallery is found, and what only looks like a part of it stays closed.
func TestAGalleryNextToOtherNumbers(t *testing.T) {
	scan(t, `game
*start
end
*a
mov %201,1:mov %202,1:mov %203,1
mov %204,1:mov %205,1:mov %206,1:return
*b
inc %205:mov %206,2:return
*page
if %201=1 lsp 1,"a.bmp",0,0
if %202=1 lsp 2,"b.bmp",0,0
if %203=1 lsp 3,"c.bmp",0,0
if %204>=0 lsp 4,"always.bmp",0,0
if %205>0 lsp 5,"counted.bmp",0,0
if %206>0 lsp 6,"two values.bmp",0,0
if %207>0 lsp 7,"set here.bmp",0,0
click
mov %207,1
return`).check(t, "", "", 201, 202, 203)
	// A story that needs them all is no gallery.
	scan(t, `game
*start
end
*a
mov %201,1:mov %202,1:mov %203,1:return
*last
if %201=0 goto *bad
if %202=0 goto *bad
if %203=0 goto *bad
end
*bad
end`).check(t, "", "")
}

func TestAResetOfEverythingIsFine(t *testing.T) {
	scan(t, `game
*start
end
*reset
for %1=200 to 230:mov %%1,0:next
return
*s
mov %201,1:mov %202,1:mov %203,1:return
*page
if %201=1 lsp 1,"on.bmp",0,0
if %202=1 lsp 2,"on.bmp",0,0
if %203=1 lsp 3,"on.bmp",0,0`).check(t, "", "", 201, 202, 203)
}

func TestTheListsMustBeSwitchedOn(t *testing.T) {
	body := `
game
*start
if fchk "a.jpg" lsp 1,"a.jpg",0,0
if lchk *start lsp 1,"a.jpg",0,0
*a
mov %401,1:mov %402,1:mov %403,1
*c
if %401=1 lsp 1,"on.bmp",0,0
if %402=1 lsp 2,"on.bmp",0,0
if %403=1 lsp 3,"on.bmp",0,0
if %303=1 lsp 3,"on.bmp",0,0
end
*b
mov %301,1:mov %302,1:mov %303,1`
	Scan([]byte("*define\n;globalon"+body), []string{"a.jpg"}).check(t, "", "")
	Scan([]byte("*define\nfilelog"+body), []string{"a.jpg"}).check(t, "A.JPG", "")
	Scan([]byte("*define\nlabellog"+body), []string{"a.jpg"}).check(t, "", "START")
	Scan([]byte(";mode800,value400\n*define\nglobalon"+body), nil).check(t, "", "", 401, 402, 403)
	Scan([]byte(";value 500\n*define\nglobalon"+body), nil).check(t, "", "")
	Scan([]byte(";$V600G400S640,480L10\n*define\nglobalon"+body), nil).check(t, "", "", 401, 402, 403)
}

func TestNamesThatCannotBeWorkedOut(t *testing.T) {
	g := scan(t, "game\n*start\ngetreg $3,\"a\",\"b\"\ninput $1,\"x\",\"y\",3,4\nif fchk $1 lsp 1,$1,0,0\nend", "a.jpg")
	g.check(t, "", "")
	if g.Unclear != 1 {
		t.Error(g.Unclear)
	}
}

func TestOddScriptsEnd(t *testing.T) {
	defer func(at time.Time) {
		if took := time.Since(at); took > 30*time.Second {
			t.Error(took)
		}
	}(time.Now())
	for _, script := range []string{
		"", "*", "*start", "if", "if %", "if fchk", "if fchk \"a", "for", "for %1=0 to 5", "next", "next\nbreak\nreturn",
		"*a\ngoto *a", "*a\ngosub *a", "*a\nif lchk *a goto *a\ngoto *a", "*a\ninc %1\nif lchk *a & %1=5 goto *a\ngoto *a",
		"mov", "mov %", "mov %%%%%", "mov ?", "mov ?1[", "mov $", "mov %1,((((", "mov %1,1/0", "mov %1,1 mod 0", "skip -1", "skip 99999", "jumpf", "jumpb",
		"defsub x\n*x\nx x x\n", "*x\ngetparam %1,\nif fchk (", "select", "select \"a\",*b,\n\n\"b\",", "~\njumpb",
		"*a\nbtnwait %1\nif %1=1 & %2=%200 | lchk *a inc %3\ngoto *a", "for %1=0 to 5 step 0\nif lchk *a next",
		"*a\nfor %1=0 to 99\nif %(%1+200)=1 mov ?9[%1],1\nif lchk *a inc %2\nnext\ngoto *a",
		"*a\nmov $1,$1+$1+\"xxxxxxxxxxx\"\nif fchk $1 bg $1,1\ngoto *a",
		"\x81\"\\\xff\n:::;;\nlsp 1,\"\x81", strings.Repeat("if lchk *a ", 3000), strings.Repeat("(", 100000), "mov %1," + strings.Repeat("(", 100000), "mov " + strings.Repeat("%", 100000),
	} {
		scan(t, script)
		scan(t, "game\n*start\n"+script, "a")
	}
}

func TestTheFlagThatShowsTheWayToTheGallery(t *testing.T) {
	story := `game
*start
goto *title
*end1
%s:return
*end2
if %%251=1 lsp 1,"other.bmp",0,0
mov %%252,1:return
*title
if %%250=1 lsp 1,"extra.bmp",0,0
*title2
btnwait %%0
if %%0=1 & %%250=1 goto *cgmode
goto *title2
*cgmode
%s
return`
	pictures := "if fchk \"a.jpg\" lsp 1,\"a.jpg\",0,0\nif fchk \"b.jpg\" lsp 1,\"b.jpg\",0,0"
	scan(t, fmt.Sprintf(story, "mov %250,1:mov %251,1", pictures), "a.jpg", "b.jpg").check(t, "A.JPG B.JPG", "", 250)
	scan(t, fmt.Sprintf(story, "mov %250,1:mov %250,2", pictures), "a.jpg", "b.jpg").check(t, "A.JPG B.JPG", "")
	scan(t, fmt.Sprintf(story, "mov %250,1", "click")).check(t, "", "")
}

// Every way in which a script can move on leads the search along.
func TestWaysThroughAScript(t *testing.T) {
	for name, script := range map[string]string{
		"table":        "tablegoto %1,*no,*yes\n*no\nend\n*yes\nmov $1,\"a\":goto *ask",
		"known table":  "mov %1,1:tablegoto %1,*no,*yes\n*no\nend\n*yes\nmov $1,\"a\":goto *ask",
		"table sub":    "tablegosub %1,*yes,*yes\ngoto *ask\n*yes\nmov $1,\"a\":return",
		"select":       "select \"x\",*no,\n \"y\",*yes\n*no\nend\n*yes\nmov $1,\"a\":goto *ask",
		"selgosub":     "selgosub \"x\",*yes,\"y\",*yes\ngoto *ask\n*yes\nmov $1,\"a\":return",
		"named goto":   "mov $2,\"*yes\":goto $2\n*yes\nmov $1,\"a\":goto *ask",
		"jumpf":        "mov $1,\"a\":jumpf\nend\n~\ngoto *ask",
		"skip":         "mov $1,\"a\":skip 2\nend\ngoto *ask",
		"skip back":    "goto *b\nmov $1,\"a\":goto *ask\n*b\nskip -2",
		"break":        "for %1=0 to 5:for %2=0 to 5:next:if %1=3 break\nnext\nif %1=3 mov $1,\"a\":goto *ask\nend",
		"break to":     "for %1=0 to 5:break *yes\nnext\nend\n*yes\nmov $1,\"a\":goto *ask",
		"empty loop":   "mov $1,\"a\":for %1=1 to 0:mov $1,\"b\":next:goto *ask",
		"down":         "mov $1,\"b\":for %1=3 to 1 step -1:next:if %1=0 mov $1,\"a\":goto *ask\nend",
		"return to":    "gosub *yes\nend\n*yes\nmov $1,\"a\":return *ask",
		"underscore":   "defsub mov\n_mov $1,\"a\":goto *ask\n*mov\nend",
		"parameters":   "defsub show\nshow 1,\"a\",%7:goto *ask\n*show\ngetparam %2,$1,i%3\nif %2=1 & %3=7 return\nend",
		"numbers":      "mov %1,2:add %1,3*2:sub %1,1:mul %1,3:div %1,2:mod %1,7:dec %1\nif %1=2 mov $1,\"a\":goto *ask\nend",
		"many at once": "mov3 $1,\"a\",\"b\",\"c\":movl ?1[2],5,6\nif ?1[3]=6 & $3=\"c\" goto *ask\nend",
		"or":           "mov $1,\"a\"\nif %1=0 | %2=5 goto *ask\nend",
		"notif":        "mov $1,\"a\"\nnotif %1=1 & %1=2 goto *ask\nend",
	} {
		g := scan(t, "game\n*start\n"+script+"\n*ask\nif fchk $1+\".jpg\" click\nend", "a.jpg", "b.jpg")
		if !slices.Equal(g.Files, []string{"A.JPG"}) || g.Missing > 1 {
			t.Errorf("%s: %q, %d missing", name, g.Files, g.Missing)
		}
	}
}

// A mark that a game gives only for a typed password or a registered copy is
// a lock and stays as it is; a name asked at the start of a story is not.
func TestLeavesWhatAPasswordOpens(t *testing.T) {
	const page = `globalon
game
*start
if %200=1 goto *gallery
if %0=1 goto *code
goto *story
*gallery
if %201=1 lsp 1,"a",0,0
if %202=1 lsp 2,"b",0,0
if %203=1 lsp 3,"c",0,0
click
goto *start
*story
WRITE
goto *chapter
*chapter
click
goto *finish
*finish
mov %201,1:mov %202,1:mov %203,1
goto *start
*code
LOCK
goto *start
`
	at := func(write, lock string) map[int]int {
		return scan(t, strings.NewReplacer("WRITE", write, "LOCK", lock).Replace(page)).Flags
	}
	open := map[int]int{200: 1, 201: 1, 202: 1, 203: 1}
	if got := at(`input $1,"name","",20,0:mov %200,1`+"\n*on\nclick", "click"); len(got) != 3 {
		t.Errorf("typed next to the mark: %v", got)
	}
	if got := at("input $1,\"name\",\"\",20,0\n*one\nclick\n*two\nmov %200,1", "click"); !maps.Equal(got, open) {
		t.Errorf("a name typed long before: %v", got)
	}
	for _, lock := range []string{
		`input $1,"password","",20,0:if $1="tea" mov %200,1`,
		"inputstr $1,\"password\",20,0,1,1,1,1,1,1:if $1=\"tea\" goto *right\ngoto *start\n*right\nmov %200,1",
		"getreg $1,\"Software\\Maker\",\"key\"\nif $1=\"tea\" gosub *right\ngoto *start\n*right\nmov %200,1:return",
	} {
		if got := at("click", lock); len(got) != 3 || got[200] != 0 {
			t.Errorf("%s: %v", lock, got)
		}
	}
}
