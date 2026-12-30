# VN Gallery Unlocker

A small Windows program that opens the gallery (pictures, scenes, replays) of
visual novels you own, on your own PC, by changing only the save data. It is the
sister of the Ren'Py Gallery Unlocker and is for the other engines.

| Engine | Unlock | Backup and undo |
|---|---|---|
| TyranoScript, TyranoBuilder | yes | yes |
| NScripter, ONScripter | yes | yes |
| KiriKiri 2 and Z, with KAG | yes, if the archives are not encrypted | yes |
| Unity with the Naninovel add-on | yes | yes, but not what is in the registry |
| Other Unity games | no | yes, but not what is in the registry |
| Ren'Py | use the Ren'Py Gallery Unlocker | |

## First run

1. Start the game itself once, save, and close it. Without a save there is
   nothing to change.
2. Double-click `VNGalleryUnlocker.exe`. Windows may say that it does not know
   the program, because it is not signed. **More info**, then **Run anyway**,
   starts it. If a black window stays open behind it, leave it: closing it stops
   the program.
3. Pick the game under **Games found**. It looks in Steam, itch, Downloads,
   Desktop, Documents and Games. For any other place use **Browse** or paste the
   folder. Dropping the folder of a game on the program works too.
4. Read what it found. Nothing has been changed so far.
5. Press **Unlock**. It backs up the saves, compares the copy byte by byte, and
   only then opens the gallery.
6. Start the game and look at its gallery.

**Undo** puts the saves back as they were. If you have played on since, it asks
first, because that play goes back too; it is kept as a backup.
**Back up saves** makes a copy at any time, and every copy is listed under
"backups of this game" with a **Put back** button.

Backups are in `%APPDATA%\VNGalleryUnlocker\backups`. The program never deletes
one. The window is a page that the program shows on your own PC only
(127.0.0.1); it uses no internet. The program ends by itself a few seconds after
the window is closed.

## When it does not unlock

| It says | What it means |
|---|---|
| No saves were found yet | Start the game once, save, close it, look again. |
| The game is open | Close the game first. |
| Locked, encrypted or protected | The maker closed these files. The program does not open them, and changes nothing. |
| Windows keeps its saves apart | An old game in Program Files may not write there, so its saves lie in a hidden folder. Copy the game and those saves to a folder of your own and use that copy. |
| No gallery that it understands | The maker wrote a gallery of its own kind. The program does not guess. |
| Left alone because of its name | The name looks like something paid, a code or an age check. |

## As commands

    VNGalleryUnlocker check  GAME
    VNGalleryUnlocker unlock GAME
    VNGalleryUnlocker backup GAME
    VNGalleryUnlocker list   GAME
    VNGalleryUnlocker undo   GAME

GAME is the folder of the game or the program in it. `check` only looks.

The rest of this page says how each engine is handled, and what is not certain.

## Tyrano games

The standard gallery of Tyrano opens a picture when its name is in the list
`cg_view` of the shared save, and a scene when it is in `replay_view`. The
program reads the gallery pages of the game, looks which of their pictures and
scenes the game really holds, and adds only those to the two lists. Everything
else in the save stays letter for letter.

- Saves in files (`file`) and in the built-in browser (`webstorage`,
  `webstorage_compress`) both work. For the browser it adds one small file to
  the storage and changes none of the files that are there.
- After you have played on, the browser has rewritten its storage, so the undo
  asks first (`-full` as a command). That also takes back what you saved since; those newer saves
  are kept as a backup.
- Two games whose makers gave them the same inner name share one browser storage.
  The program says so; an undo then puts back the saves of both.
- A gallery the maker wrote in another way is not understood. The program then
  says so and changes nothing.
- Old games that keep saves in `.localstorage` files can be backed up but not
  unlocked. Versions 2 and 3 of the engine had no standard gallery.

## NScripter and ONScripter games

These engines have no standard gallery: every maker writes one in the script of
the game. The program follows that script, without running the game, and looks
what its gallery asks for. There are three kinds of answers, and it adds only
those that the gallery asks for:

- pictures that were seen (`NScrflog.dat`),
- scenes that were seen (`NScrllog.dat`),
- numbers that the story sets, such as "ending 2 was reached" (`gloval.sav` or
  `global.sav`). It calls these numbered marks.

A number counts as a mark only if all of this is true: the story sets it to one
single value, the page that asks for it does not set it, and that page shows
something of its own for at least three such numbers. The number that shows the
way to the gallery is set too. Everything else, such as text speed, is left
alone.

- A picture that is not in the game's files is left out and counted.
- A number that is set right after a password was typed in, or after a look in
  the Windows registry, stays as it is. A way to the gallery behind a password
  stays closed.
- Scripts that the maker locked (`nscr_sec.dat`, `nscript.___`) are not opened.
  The program says so and changes nothing.
- Names that the game works out only while it is played are counted and left out.
- The number that says "the story was finished" can open more than the gallery,
  for example an extra chapter in the title menu.
- A gallery with fewer than three numbered marks looks like settings and is left
  alone.

## KiriKiri games

Most KiriKiri games are written with KAG, which has no standard gallery either:
the maker writes one, and keeps what was seen as named marks in one shared save
(`datasu.ksd`, or another name before `su.ksd`). The program reads the scripts
in the game's archives, patches included, follows them without running the game,
and looks which marks the gallery asks for. The same rules hold as for
NScripter: a mark counts only if the story sets it to one single value, the page
that asks for it does not set it, and the page shows something of its own for at
least three such marks. The mark that shows the way to the gallery is set too.

It also knows two ready-made galleries: the CGMode add-on, and the picture list
(`cglist.csv`) of KAGEX.

- Archives that are encrypted or marked as protected are not opened. The program
  says so and changes nothing. Many games from a shop are like this. The same goes
  for games whose story was compiled. Compiled system scripts (`.tjs`) next to
  a readable story are passed over, so what they do is not looked at.
- A mark that is set right after something was typed in stays as it is.
- Scenes that KAGEX counts as played stay closed; only its pictures open.
- A gallery where every question stands in a part of its own, or with fewer than
  three marks, is not recognised.
- Marks with names that the game works out only while it is played are counted
  and left out.
- The mark that says "the story was finished" can open more than the gallery.
- If the game keeps its marks in a list that it makes on its first start, start
  the story or the gallery once before the unlock.

## Unity games

Unity has no standard gallery. The program can open one kind, that of the add-on
Naninovel. Its shared save (`GlobalSave.nson` or `GlobalSave.json`) lists every
item that can be unlocked with yes or no next to it. The program turns "no" into
"yes" for the items whose name starts with `CG/`, which is how Naninovel names
its gallery pictures. The rest stays letter for letter.

- Items with other names, such as tips or a maker's own, are counted and left
  alone.
- Naninovel before release 1.18 listed only what was already open, so there is
  nothing to turn on there. A maker can also use a name other than `CG`.
- A save that was encrypted by the maker is not opened.
- Two other known add-ons cannot be done. Nova writes down only what was already
  seen, and Fungus has no gallery. What UTAGE writes could not be confirmed, so it
  is left alone.
- Many Unity games keep settings and marks in the Windows registry. The program
  neither changes nor backs up the registry.

## Names that are left alone

In every engine, a picture, scene or mark stays closed when its name looks like
something paid: patreon, premium, dlc, vip, bought, licensed and the like. Marks
of KiriKiri games also stay closed when they look like a password, a code, a demo
or an age check. NScripter marks are numbers without names, so for them only the
picture files and the names of the scenes can be looked at.

## What it promises

- Nothing is changed without a backup that was read back and compared first.
- Undo gives back every byte and date. If the game has saved since, undo stops
  and says so. On your word (`undo -full`) it goes back all the same and
  keeps the newer saves.
- If a change fails halfway, everything already changed is put back. Every change
  and every undo is read back afterwards.
- It does nothing while the game is open. It looks at the start and once more
  right before the change.
- It opens no locked or encrypted files, gets around no payment, licence or
  activation, and adds nothing that is not already in the game.

## Not certain

- It was tried on made-up games and with real engines: TyranoScript 6 with its
  own sample game, ONScripter and KiriKiri 2 with small made-up games. It was
  not tried on a shop-bought game. The Windows program was tried under Wine, not
  on a real Windows PC.
- The Naninovel part was never tried with that add-on or with a real game, only
  on made-up saves. Naninovel is not open source, so the form of its save was
  taken from its documentation and from three open source tools of other people
  that read such saves. Look closely at the first game you try, and use undo if
  its gallery looks wrong.
- KiriKiri Z was only used to check how the game and its saves are found. It
  runs the same KAG scripts and writes the same saves, but no game was unlocked
  in it. The CGMode add-on was unlocked in the real KiriKiri 2; the KAGEX list
  was only checked against the files of its template.
- NScripter itself, the older Windows engine, was not at hand. ONScripter was
  written to read and write the same saves.
- The way an NScripter or KiriKiri gallery is recognised was built from the rules
  of the script language, not from many real games. Look at the counts before the
  unlock.
- TyranoBuilder is taken to write the same scripts as TyranoScript; no game made
  with it was at hand.
- Where the browser part of a Tyrano game keeps its saves differs between
  versions. The program tries the known folders and lists where it looked.
- A game can be changed by its maker so that it saves elsewhere.

## Build and test

Go 1.27.5, nothing else.

    go test ./...
    GOOS=windows go build -trimpath -ldflags "-s -w" -o dist/VNGalleryUnlocker.exe .
