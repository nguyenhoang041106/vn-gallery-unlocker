# VN Gallery Unlocker

A small program that will unlock the gallery (pictures, scenes, replays) of
visual novels you own, on your own PC, by changing only the save data. It is
the sister of the Ren'Py Gallery Unlocker and is for the other engines.

**Version 0.1 unlocks nothing yet.** It recognises the engine, finds the
saves, backs them up and puts them back exactly.

| Engine | Recognised | Saves found | Unlock |
|---|---|---|---|
| TyranoScript, TyranoBuilder | yes | yes | not yet |
| NScripter, ONScripter | yes | yes | not yet |
| KiriKiri 2 and Z | yes | yes | not yet |
| Unity | yes | yes, not the ones in the registry | to be looked at |
| Ren'Py | yes | use the Ren'Py Gallery Unlocker | |

## Use

    VNGalleryUnlocker check  GAME
    VNGalleryUnlocker backup GAME
    VNGalleryUnlocker list   GAME
    VNGalleryUnlocker undo   GAME

GAME is the folder of the game or the program in it. Dropping a game folder on
the program is the same as `check`, which only looks and changes nothing.

Backups are in `%APPDATA%\VNGalleryUnlocker\backups`.

## What it promises

- Nothing is changed without a backup that was read back and compared first.
- Undo gives back every byte and date. If the game has saved since, undo stops
  and says so; `undo -full` goes back all the same and keeps the newer saves.
- If a change fails halfway, everything already changed is put back.
- It does nothing while the game is open.
- It opens no locked or encrypted files, gets around no payment, licence or
  activation, and adds nothing that is not already in the game.

## Not certain

- It was tried on made-up games, on the real ONScripter, and on the real
  program files of KiriKiri 2, KiriKiri Z and TyranoScript, not on a shop-bought
  game. The Windows program was tried under Wine, not on a real Windows PC.
- Where the browser part of a Tyrano game keeps its saves differs between
  versions. The program tries the known folders and lists where it looked.
- A game can be changed by its maker so that it saves elsewhere.

## Build and test

Go 1.27.5, nothing else.

    go test ./...
    GOOS=windows go build -o dist/VNGalleryUnlocker.exe .
