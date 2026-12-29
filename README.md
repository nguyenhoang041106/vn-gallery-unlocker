# VN Gallery Unlocker

A small program that unlocks the gallery (pictures, scenes, replays) of
visual novels you own, on your own PC, by changing only the save data. It is
the sister of the Ren'Py Gallery Unlocker and is for the other engines.

**Version 0.4 unlocks TyranoScript, NScripter and KiriKiri games.** For Unity
it so far recognises the game, finds the saves, backs them up and puts them back
exactly.

| Engine | Recognised | Saves found | Unlock |
|---|---|---|---|
| TyranoScript, TyranoBuilder | yes | yes | yes, see below |
| NScripter, ONScripter | yes | yes | yes, see below |
| KiriKiri 2 and Z, with KAG | yes | yes | yes, see below |
| Unity | yes | yes, not the ones in the registry | to be looked at |
| Ren'Py | yes | use the Ren'Py Gallery Unlocker | |

## Use

    VNGalleryUnlocker check  GAME
    VNGalleryUnlocker unlock GAME
    VNGalleryUnlocker backup GAME
    VNGalleryUnlocker list   GAME
    VNGalleryUnlocker undo   GAME

GAME is the folder of the game or the program in it. `check` only looks and
changes nothing. Dropping a game folder on the program is a check too; then type
`unlock`, or later `undo`, and press Enter.

Start the game once and close it before the first unlock, so that it has a save.

Backups are in `%APPDATA%\VNGalleryUnlocker\backups`.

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
  asks for `-full`. That also takes back what you saved since; those newer saves
  are kept as a backup.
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

- Archives that are encrypted or marked as protected, and scripts that were
  compiled, are not opened. The program says so and changes nothing. Many games
  from a shop are like this.
- A mark that is set right after something was typed in stays as it is.
- Scenes that KAGEX counts as played stay closed; only its pictures open.
- A gallery where every question stands in a part of its own, or with fewer than
  three marks, is not recognised.
- Marks with names that the game works out only while it is played are counted
  and left out.
- The mark that says "the story was finished" can open more than the gallery.
- If the game keeps its marks in a list that it makes on its first start, start
  the story or the gallery once before the unlock.

## What it promises

- Nothing is changed without a backup that was read back and compared first.
- Undo gives back every byte and date. If the game has saved since, undo stops
  and says so; `undo -full` goes back all the same and keeps the newer saves.
- If a change fails halfway, everything already changed is put back.
- It does nothing while the game is open.
- It opens no locked or encrypted files, gets around no payment, licence or
  activation, and adds nothing that is not already in the game.

## Not certain

- It was tried on made-up games and with real engines: TyranoScript 6 with its
  own sample game, ONScripter and KiriKiri 2 with small made-up games. It was
  not tried on a shop-bought game. The Windows program was tried under Wine, not
  on a real Windows PC.
- KiriKiri Z was only used to check how the game and its saves are found. It
  runs the same KAG scripts and writes the same saves, but no game was unlocked
  in it. The CGMode add-on was unlocked in the real KiriKiri 2; the KAGEX list
  was only checked against the files of its template.
- NScripter itself, the older Windows engine, was not at hand. ONScripter was
  written to read and write the same saves.
- The way an NScripter or KiriKiri gallery is recognised was built from the rules
  of the script language, not from many real games. Look at the counts that `check`
  gives before the unlock.
- TyranoBuilder is taken to write the same scripts as TyranoScript; no game made
  with it was at hand.
- Where the browser part of a Tyrano game keeps its saves differs between
  versions. The program tries the known folders and lists where it looked.
- A game can be changed by its maker so that it saves elsewhere.

## Build and test

Go 1.27.5, nothing else.

    go test ./...
    GOOS=windows go build -o dist/VNGalleryUnlocker.exe .
