[Manual](README.md) › Cores, filters and sound · [← Music](music.md) · Next: [Buttons and controllers →](controls.md)

# Cores, filters and sound

## Which systems play

SAM picks a system, then a game on it, then the next system: **every system plays once
before any repeats**, and never the same one twice in a row. With **No repeats**
(`norepeat`, on by default) no game repeats until that system's list is used up. Prefer
systems with big libraries to come up more often? Turn on **Weight cores by number of
games** (`coreweight`).

Choose the systems under **Cores** in the [menu](menu.md): presets, a checklist of every
system, or **Only play games from one core** (until SAM stops or the MiSTer restarts).
In the ini it is `corelist`, comma separated:

3do, amiga, amigacd32, ao486, arcade, atari2600, atari5200, atari7800, atarilynx, c64,
cdi, coco2, colecovision, fds, gb, gba, gbc, genesis, gg, intellivision, jaguar, megacd,
mgls, n64, neogeo, neogeocd, nes, psx, s32x, saturn, sgb, sms, snes, stv, tgfx16,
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

**Your own MGL files** play as the `mgls` system: list their folders in `mgls_dirs`, e.g.
`mgls_dirs="/media/fat/_MGLs,/media/usb0/MGLs"` (subfolders included). SAM loads each MGL
as it is.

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
   `disable_blacklist="Yes"`.

A filter that would leave a system with nothing is ignored for orientation and the
blacklist, so SAM never goes dark.

**Include single category** (**Filters** menu) does the opposite: only USA games, only
shoot 'em ups, only RPGs and so on, until SAM stops.

## Your own game list (favourites)

Want a system to show only the games you pick? Make a text file
`SAM_Gamelists/<core>_gamelist_custom.txt` (in `/media/fat/Scripts/.MiSTer_SAM/`), for
example `snes_gamelist_custom.txt`, with one game per line. SAM leaves
`example_gamelist_custom.txt` in that folder with these instructions: copy it, rename the
copy, and add your games below the notes. A line can be:

- a full path, as in that system's `<core>_gamelist.txt`:
  `/media/fat/games/SNES/Super Metroid (USA).sfc`
- a file name, with or without the extension, any case: `Super Metroid (USA)`
- part of a name: every game whose file name contains it, any case (`Zelda` picks
  every Zelda game)

Lines starting with `#` are notes. Another quick start: copy `snes_gamelist.txt` to
`snes_gamelist_custom.txt` and delete the lines you don't want.

While the file is there, SAM plays only those games on that system; the filters above
still apply. SAM never changes or replaces it, and **Delete all Game Lists** and
**Update SAM** leave it alone. A game in it that is no longer on your card is skipped.
New games you add later are not put in it: add their lines yourself. Delete the file to
go back to every game. A line that matches nothing is named in `/tmp/samd.log`. GOAT mode and **Include single category** use their own lists
instead while they are on.

Want every game except a few instead (new games still added automatically)? Put the
ones to leave out in `<core>_excludelist.txt`, the list **Ignore** fills: one game per
line, as a full path or a file name (with or without the extension; this one matches
upper / lower case exactly).

Don't edit `<core>_gamelist.txt` itself: that is SAM's own list of everything you own,
and it is rebuilt whenever your games change.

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
  **Add-ons → Enable TTY2OLED** shows the system logo and scrolls each game's name.

## New games, USB drives and network shares

SAM finds games on the SD card, USB drives (`usb0` to `usb5`), network mounts and CIFS
shares. It keeps a list per system and **notices new games by itself**: each time it uses
a list it checks the folders' fingerprints and rescans only a system whose games changed.
A USB drive or share plugged in later is picked up too. These lists are SAM's: an edit
to one is lost at the next rebuild, so put your picks in a
[custom list](#your-own-game-list-favourites) instead. To rebuild everything anyway:
**Maintenance → Game lists → Delete all Game Lists**.

---
[Manual](README.md) · [← Music](music.md) · Next: [Buttons and controllers →](controls.md)
