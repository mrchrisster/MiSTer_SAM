[Manual](README.md) › Cores, filters and sound · [← Music](music.md) · Next: [Buttons and controllers →](controls.md)

# Cores, filters and sound

## Which systems play

SAM picks a system, then a game on it, then the next system: **every system plays once
before any repeats**, and never the same one twice in a row. With **No repeats**
(`norepeat`, on by default) no game repeats until that system's list is used up, and SAM
remembers what played when it stops and starts again (a button press, a settings change):
a game that played lately waits until most of its system's list has had a turn, and a new
start opens with a system that hasn't been on for a while. Prefer
systems with big libraries to come up more often? Turn on **Weight cores by number of
games** (`coreweight`).

Choose the systems under **Cores** in the [menu](menu.md): presets, a checklist of every
system, or **Only play games from one core** (until SAM stops or the MiSTer restarts).
In the ini it is `corelist`, comma separated:

3do, amiga, amigacd32, ao486, arcade, atari2600, atari5200, atari7800, atarilynx, c64,
cdi, coco2, colecovision, fds, gb, gba, gbc, genesis, gg, intellivision, jaguar, laserdisc,
megacd, mgls, n64, neogeo, neogeocd, nes, psx, s32x, saturn, sgb, sms, snes, stv, tgfx16,
tgfx16cd, vectrex, wonderswan, wonderswancolor, x68k.

A system that can't play (no games, a missing core, every launch failing) drops out for
the session and the others carry on. The [SAM controller](controller.md) marks it dropped
(red, with a `-`) in its **Cores** list.

### Neo Geo romsets and your own MGL files

**Neo Geo** plays `.neo` files and, with **`neogeoromsets`** (on by default), the
MAME-style romsets the core loads itself: zips with the short arcade names (`mslug.zip`,
`kof98.zip`) and Darksoft folders. A zip or folder counts only when its name is a game in
the core's `romsets.xml` (the one in `games/NEOGEO`, or one in the same folder), the same
list the core's own file browser uses, so the BIOS (`neogeo.zip`) and other zips are never
picked. Games show by their English title from that list. Other systems are unchanged:
there a zip is only a container of games.

### Laserdisc games

**Laserdisc** (`laserdisc`) plays Dragon's Lair, Space Ace, Dragon's Lair II, Cliff Hanger,
Super Don Quix-ote and the other games of the
[LaserdiscGames core](https://github.com/mrchrisster/Arcade-LaserdiscGames_MiSTer). Set the
core up as its readme says (the core, its `.mra` files, the ROMs, your Daphne video sets) and
run its **laserdisc_setup** script: SAM plays the launchers it writes to
`_Arcade/_Laserdisc Games`, each of which loads its game's video. A launcher whose video
`.tar` is gone is left out. The core's own `.mra` files in `_Arcade` load no video, so SAM
never plays them, and the laserdisc games no longer come up as **arcade** games. With
quick boot (the script's default), Dragon's Lair and Space Ace reach their attract mode in
about 5 seconds.

Already had SAM installed? Switch **laserdisc** on under **Cores**: an existing
`corelist` keeps the systems it had.

**Your own MGL files** play as the `mgls` system: list their folders in `mgls_dirs`, e.g.
`mgls_dirs="/media/fat/_MGLs,/media/usb0/MGLs"` (subfolders included). SAM loads each MGL
as it is.

**Only your Favorites.** The Favorites script keeps its list in `/media/fat/_@Favorites`:
games as MGL files, arcade games as links to their MRAs. Choose **Game Modes → Play only
your Favorites** in SAM's menu (or set `mode="favorites"`) and SAM plays only those games,
whatever your core list says. If your Favorites live somewhere else, list the folders in
`favorites_dir`.

SAM plays the MGLs and the arcade favourites (an `.mra` in one of those folders, linked or
not, loads as an arcade game). Core shortcuts are skipped. Each game is shown and logged as its
own system and file (NES and the ROM, not "mgls" and the MGL), so the Monitor and the Echo
Show find its cover. To mix your favourites in with everything else instead, add
`/media/fat/_@Favorites` to `mgls_dirs` and `mgls` to your usual `corelist`.

## Filters

Applied in this order to each system's games:

1. **Path filter**: `<core>pathfilter="text"` keeps only games whose path contains the
   text, for example `nespathfilter="(Japan)"`.
2. CD systems never play from zip files.
3. **Arcade orientation**: horizontal or vertical only (**Filters** menu). SAM ships an
   orientation list for every MRA, so you don't need the Arcade Organizer.
4. **Game categories** you switched off in the main menu's
   [Game categories](menu.md#game-categories): hacks, betas, prototypes, demos,
   unlicensed games, bootlegs, homebrew, fan translations, or a region.
5. **Duplicates**: one file per name; `dupe_mode="strict"` also drops hacks, betas and
   prototypes and keeps one file per title.
6. **Your ignored games**: everything you ignored (`i` in the controller, the menu, or
   `m ignore`), kept in `SAM_Gamelists/<core>_excludelist.txt`.
7. **Rating**: [Kids Safe](kids-safe.md) or Mature.
8. **Excluded words**: `exclude=( readme unsupported bios )`, whole words, any case.
9. **Blacklist**: games known to sit on a static screen. Turn off with
   `disable_blacklist="Yes"`, or for [Best of mode](bestof.md#games-without-an-attract-mode)
   alone with `bestof_noattract="Yes"`.

A filter that would leave a system with nothing is ignored for orientation and the
blacklist, so SAM never goes dark.

**Include single category** (**Filters** menu) does the opposite: only USA games, only
shoot 'em ups, only RPGs and so on, until SAM stops.

## Custom lists

⚠️ **Never edit the `<core>_gamelist.txt` files themselves.** They are SAM's own list of
everything you own, and SAM rebuilds them whenever your games change: your edits would
be lost. To choose which games a system shows, use one of these two files instead, both
in `/media/fat/Scripts/.MiSTer_SAM/SAM_Gamelists/`.

### 1. Everything except some games: an exclude list

1. Copy that system's game list to its exclude list, for example `snes_gamelist.txt` to
   `snes_excludelist.txt`.
2. In `snes_excludelist.txt`, **delete the lines of the games you want to see**.

What's left in the exclude list is never shown. New games you add to your card later
still show up automatically, because they aren't in the exclude list.

This is the same file **Ignore** fills (`i` in the [SAM controller](controller.md)), so
ignoring a game later just adds a line to it. A line is a full path, as in the game
list, or a file name with or without the extension (matched with the exact upper and
lower case). Delete a line to see that game again.

### 2. Only your favourites: a custom list

Create `snes_gamelist_custom.txt` (named after the system: `snes`, `genesis`, `arcade`...)
with one game per line. A line can be:

- the full path, as in that system's game list:
  `/media/fat/games/SNES/Super Metroid (USA).sfc`
- the file name, with or without the extension, any case: `Super Metroid (USA)`
- just part of a name: `Zelda` means every Zelda game

SAM then shows **only those games** on that system, and **never changes the file**. New
games are not added to it: add their lines yourself. Lines starting with `#` are notes.

**`example_gamelist_custom.txt`** in that folder explains it all: copy it, rename the
copy after the system, and add your games under the notes. Delete your custom list to go
back to all games.

Good to know:

- The other filters (ratings, categories, blacklist...) still apply to a custom list.
- A game in the list that is no longer on your card is skipped, and a line that matches
  nothing is named in `/tmp/samd.log`. If nothing in the list matches, that system drops
  out.
- **Delete all Game Lists** and **Update SAM** never touch your custom or exclude lists.
- GOAT mode and **Include single category** use their own lists while they are on.

## Static screen detection

On by default. SAM watches the picture, and a game that shows the same screen for 60
seconds (a title screen with no attract mode, a "press start" prompt, a black screen) is
skipped and added to `SAM_Gamelists/<core>_blacklist_custom.txt`, so it never comes back.
A blinking "PRESS START" doesn't count as motion.

SAM gives each system time to boot first: 10 seconds for cartridge systems, up to 60
for CD systems, Amiga and ao486. The custom blacklist is yours: Update SAM never touches
it, and you can remove a line to give a game another chance. Turn the feature off with
`static_skip="No"`.

## Sound

**Settings → Mute** (`mute=`):

| Setting | While SAM plays |
|---|---|
| **Yes** (default) | The MiSTer is muted. Sound comes back when you keep a game or SAM stops |
| **Core** | Each core's own sound is muted instead; the system volume is left alone |
| **No** | Games play with sound |

The mute never writes to your SD card, and if the power goes out mid-session your sound
is restored the next time SAM starts. With music on, games are always muted per core
(silenced through the core's audio filter), so the music plays over them. A few old
cores have no audio filter: their game sound plays under the music. Your own filter and
volume are back as soon as you keep a game. Game Roulette
plays with sound.

## Music and tty2oled

- **Music**: **Add-ons → Music on**; everything about it is on the [Music](music.md) page.
  SAM plays the files in `/media/fat/music` itself
  (`.mp3`, `.ogg`, `.wav`, `.mid`, `.vgm`, or a `.pls` internet radio station, whose
  further stations are backups for when the first doesn't answer; an 80s station is
  added if the folder is empty), shuffled, while games show. It pauses during
  commercials and stops with SAM. **Add-ons → Music: what to play, and loop** picks the
  folder, every subfolder, one subfolder or one station, and shuffle or loop one track
  (`music_playlist`, `music_loop`). N64 and PSX are left out while music is on. If you
  use wizzomafizzo's [MiSTer BGM](https://github.com/wizzomafizzo/MiSTer_BGM) for menu
  music, SAM leaves it alone (it only pauses its music while SAM plays and resumes it
  after) and plays what you set up there: its playlist, loop playback, and `X03_`-style
  repeat names.
- **tty2oled** ([MiSTer_tty2oled](https://github.com/venice1200/MiSTer_tty2oled/)):
  **Add-ons → Enable TTY2OLED** shows the system logo and scrolls each game's name
  ([setup and settings](tty2oled.md)).

## New games, USB drives and network shares

SAM finds games on the SD card, USB drives (`usb0` to `usb5`), network mounts and CIFS
shares. It keeps a list per system and **notices new games by itself**: each time it uses
a list it checks the folders' fingerprints and rescans only a system whose games changed.
A USB drive or share plugged in later is picked up too. These lists are SAM's: an edit
to one is lost at the next rebuild, so put your picks in an exclude or
[custom list](#custom-lists) instead. To rebuild everything anyway:
**Maintenance → Game lists → Delete all Game Lists**.

---
[Manual](README.md) · [← Music](music.md) · Next: [Buttons and controllers →](controls.md)
