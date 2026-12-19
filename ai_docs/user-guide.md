# SAM user guide (samd engine)

> The illustrated user manual is in [docs/manual](../docs/manual/README.md). This page is
> the compact reference it was written from.

Super Attract Mode (SAM) turns an idle MiSTer into a showcase of your library:
after a while without input it loads a random game, lets its attract mode run,
then moves on to the next one. Touch a controller and SAM gets out of the way.

This guide covers the rewrite on `sam-rewrite-2027`, where SAM runs on the
**samd** engine. Every ini key is listed in [settings.md](settings.md); problems
are in [troubleshooting.md](troubleshooting.md).

## Contents

1. [What you need](#what-you-need)
2. [Install](#install)
3. [What happens after installing](#what-happens-after-installing)
4. [Starting and stopping SAM](#starting-and-stopping-sam)
5. [What a button press does](#what-a-button-press-does)
6. [The menu](#the-menu)
7. [Game modes](#game-modes)
8. [SAM video and TV commercials](#sam-video-and-tv-commercials)
9. [Choosing cores and filtering games](#choosing-cores-and-filtering-games)
10. [Sound](#sound)
11. [Static screen detection](#static-screen-detection)
12. [Background music and tty2oled](#background-music-and-tty2oled)
13. [The SAM controller and game search](#the-sam-controller-and-game-search)
14. [Command line (SSH)](#command-line-ssh)
15. [New games, USB drives and network shares](#new-games-usb-drives-and-network-shares)
16. [Updating, resetting and uninstalling](#updating-resetting-and-uninstalling)

## What you need

- A MiSTer with its cores installed the usual way (update_all). SAM finds games
  in the standard folders: `games/<System>` on the SD card, on USB drives
  (`/media/usb0` to `usb5`), on network mounts (`/media/network`) and on CIFS
  mounts (`/media/fat/cifs`). Arcade games come from `/media/fat/_Arcade`
  (`.mra` files).
- An internet connection for the first install, for SAM video from archive.org
  and for updates. SAM itself plays offline once installed.
- Optional: update_all's *Arcade Organizer*. SAM no longer needs it for
  horizontal / vertical arcade filtering (it ships its own orientation list),
  and it skips the organizer's `_Organized` links so arcade games are not
  counted several times.

## Install

**From update_all:** enable *MiSTer Super Attract Mode* under *Tools & Scripts*,
run update_all, then run `MiSTer_SAM_on.sh` from the Scripts menu once.

**By hand:** copy `MiSTer_SAM_on.sh` to `/media/fat/Scripts/` and run it from
the Scripts menu (or over SSH:
`cd /media/fat/Scripts && curl -kLO https://raw.githubusercontent.com/mrchrisster/MiSTer_SAM/main/MiSTer_SAM_on.sh`).

The first run downloads everything else into `/media/fat/Scripts/.MiSTer_SAM/`:
the samd engine, the menu, the boot hook, the key presser (`mbc`), controller
maps, blacklists, rating lists, the GOAT / M82 / arcade orientation lists, and
`MiSTer_SAM.ini` next to the script. It then adds one line to
`/media/fat/linux/user-startup.sh` so SAM starts at every boot ("autoplay"),
right below its `#!` line, and records the choice as `autoplay="Yes"` in the ini.
If another program later drops the line, SAM puts it back the next time it starts
or its menu opens; after Disable (`autoplay="No"`) it never does.

**Offline:** copy `MiSTer_SAM_on.sh` and `MiSTer_SAM.ini` to
`/media/fat/Scripts/`, and the whole `.MiSTer_SAM` folder to
`/media/fat/Scripts/.MiSTer_SAM`. Then enable autoplay from the menu
(Settings > Autoplay configuration).

To try this branch on a MiSTer that already runs SAM, set `branch="sam-rewrite-2027"`
in `MiSTer_SAM.ini` and choose *Maintenance > Update SAM*.

## What happens after installing

- At boot, `user-startup.sh` runs `MiSTer_SAM_init start`, which runs
  `MiSTer_SAM_on.sh bootstart`, which starts **samd** in the background. samd
  is one small process (no tmux, no Python) that watches your controllers,
  keyboards and mouse and starts SAM when the MiSTer has been idle.
- **When SAM starts by itself:** with the default `menuonly="Yes"`, only while
  the MiSTer menu is showing; the menu (or core) must have been up for more
  than a minute, and there must have been no input for `samtimeout` seconds
  (default 60). So the default is roughly two minutes on the menu.
  With `menuonly="No"` SAM also starts from inside a core you left alone.
- SAM does not start while `MiSTer_SAM_on.sh` itself or an updater
  (any process with "update" in its command line) is running.
- The first time a core comes up SAM has to scan its games. A big folder takes a
  few seconds (9,522 NES games took 13 s on a test MiSTer). After that SAM keeps
  a list on the SD card and only scans again when something changed (see
  [New games](#new-games-usb-drives-and-network-shares)).
- While SAM runs, nothing is written to the SD card except new game lists: the
  mute, the boot ROM hiding, the current game and all logs live in RAM (`/tmp`).

## Starting and stopping SAM

| You want to | Do |
|---|---|
| Set up (first run) | Run `Super_Attract_Mode_Setup.sh` from Scripts (`MiSTer_SAM_on.sh setup`: finishes the install and opens the menu, which asks once about autoplay when nothing is recorded; it never turns autoplay on by itself) |
| Start now | Run `Super_Attract_Mode_Start.sh` from Scripts (`MiSTer_SAM_on.sh start`), or *Start SAM* at the top of the menu |
| Open the menu | Run `MiSTer_SAM_on.sh` from Scripts. Where MiSTer can't show the console (a CRT without the scaler), running it starts SAM instead |
| Stop | Press any button (see below), or choose *Stop SAM* in the menu, or `MiSTer_SAM_on.sh stop` |
| Skip a game | The *Next* button on your pad (default Select), `n` in the SAM controller, or `MiSTer_SAM_on.sh next` |
| Go back to the game before | `b` in the SAM controller, `MiSTer_SAM_on.sh prev`, or a *Prev* button if you map one (below) |
| Keep playing this game | The *Start* button on your pad, or `MiSTer_SAM_on.sh playcurrent` |
| Never see this game again | `i` in the SAM controller, or `MiSTer_SAM_on.sh ignore` |
| Hold this game (stop the timer) | `MiSTer_SAM_on.sh pause`, or space in the SAM controller. Again to resume |
| Turn autoplay off | Settings > Autoplay configuration > Disable, or `MiSTer_SAM_on.sh disable` |

The menu stays usable while SAM plays: start, skip, stop and setting changes are
instant commands to samd, and **changed settings apply from the next game**
without stopping SAM.

## What a button press does

| Input | Effect |
|---|---|
| *Start* button (mapped per controller, default button 9) | SAM ends and you keep playing the game on screen, with its sound |
| *Next* button (default button 8, usually Select) | Skip to the next game. With `ignore_when_skip="Yes"` the skipped game is also ignored for good |
| *Prev* button (none by default: add `"prev": N` to a pad's `button` in `sam_controllers.custom.json`) | Go back to the game before. Pressed again, one more game back (up to 20). With nothing to go back to, nothing happens |
| Any other button or stick | SAM stops and the MiSTer menu loads. With `playcurrentgame="Yes"` you keep the game instead |
| *Ignore* button (none by default, never from MiSTer's definition: add `"ignore": N` in `sam_controllers.custom.json`) | Ignore the game for good and skip it |
| Keyboard: Enter or P / N / B / I | Play / next / back / ignore and skip, as the SAM controller's keys (only with `listenkeyboard`) |
| Any other key, or MiSTer Remote's keyboard | As "any other button" |
| Mouse movement or click | As "any other button" (if `listenmouse="Yes"`) |
| Loading a core yourself (OSD, a script, MiSTer Remote, Zaparoo) | SAM notices that MiSTer restarted into something it did not load, steps aside and leaves it running |

Notes:

- Input that arrives while a game is still loading counts; you never have to
  press twice. Only on the very first game after you chose *Start* in the menu is
  the key that chose it ignored.
- Which devices count is set in *Controls > Which devices stop SAM*
  (`listenjoy`, `listenkeyboard`, `listenmouse`).
- Controllers wired through SNAC, and some Bluetooth or LLAPI pads, are not
  visible to Linux and cannot stop SAM.
- Hotplugging works: a pad or keyboard plugged in while SAM runs is picked up
  within a second or two.
- *Start* and *Next* are the buttons your pad is defined with as Start and
  Select in MiSTer's own menu. Pads never defined there use
  `sam_controllers.json` (shipped) or a guess; a `sam_controllers.custom.json`
  of your own wins over all of these.

## The menu

Run `MiSTer_SAM_on.sh` from Scripts, or type `m menu` (or just `m`) over SSH after
`MiSTer_SAM_on.sh sshconfig`. The top line says what SAM is doing now.

```
Start SAM
SAM controller: watch, skip, search (SSH)
Stop SAM
-----------------------------
Game Modes          normal, TV commercials, GOAT, Best of, 80s, mature TGFX-CD, kids, M82, Game Roulette
Cores               which systems SAM picks from
Game categories     switch hacks, betas, prototypes, demos, unlicensed... on or off
Filters             category include, horizontal / vertical arcade
Controls            gamepad buttons, exit behavior, which devices stop SAM
Add-ons             SAM video, background music, tty2oled
Settings            All settings page, timers, mute, autoplay, rating filter, advanced
Maintenance         update, beta, game lists, reset, reinstall, uninstall, ini editor
```

### Game Modes

Each preset first resets the ini to defaults (your path filters, corelist edits
and similar are replaced) and then starts SAM:

| Entry | What it sets |
|---|---|
| TV commercials | `mode=commercials`: a commercial, then the advertised game. Installs the H264 video core if needed |
| GOAT | `mode=goat`: only the curated *Greatest Of All Time attract modes* list |
| Best of | `mode=bestof`: only each system's top games (`SAM_Bestof`) |
| 80s | 80s-era corelist, horizontal arcade only, background music on |
| Mature TGFX | `rating=mature`, TurboGrafx-16 CD only, blacklist off |
| Kids | `rating=kids` and a corelist of every core that has a rated list |
| M82 | `mode=m82`: the NES M82 store kiosk |
| Game Roulette | Pick a time per game (2 to 30 minutes, or `roulettetimer`). For one session SAM ignores all input and shuffles to a new game when the time is up, with sound on. You play each game until the timer moves on |
| Default Setting | `mode=normal`: all cores, muted |

### Cores

- *Presets for Core List*: arcade and consoles only, arcade and Neo Geo,
  handhelds, computers, 1990s cores, and a few more.
- *Enable/Disable cores*: every core as `[ on ]` / `[ OFF ]`, A switches one and saves (gamepad friendly).
- *Only play games from one core*: one system until SAM is stopped from the
  menu or command line (which clears `/tmp/.SAM_List`), or the next reboot.

### Settings

- *All settings*: one line per setting with its current value. Pick a line to
  toggle it (yes / no), choose from a list, or type a number. A note appears
  where a mode overrides a value (for example "M82 uses its own timers").
- *Select Timers*: `samtimeout` (idle before SAM starts) and `gametimer` (time
  per game).
- *Mute*: see [Sound](#sound).
- *Autoplay configuration*: start at boot or not; start only from the menu or
  also from a core.
- *Rating filter*: off, kids (ESRB all-ages lists) or mature.
- *Advanced*: core weighting, which devices to listen to, debug switches.

### Maintenance

- *Update SAM* downloads the newest files from the branch in `branch=` and
  returns to the new menu. *Update to Beta* switches to the `test` branch.
- *Game lists, reset, reinstall, uninstall*: delete or rebuild all game lists,
  reset `MiSTer_SAM.ini` to defaults, reinstall (your ini and lists are kept),
  or remove SAM entirely (a backup is made first).
- *Edit MiSTer_SAM.ini by hand*: the ini in a text editor.

## Game modes

The `mode=` key picks one way of playing. It replaces the older separate
switches (`m82`, `sam_goat_list`, `samvideo`, `samvideo_tvc`), so two modes can
never be on at once. An ini from before `mode=` existed is converted once, the
first time samd starts (or by Update SAM), with a backup at
`MiSTer_SAM.ini.before-mode`; the update then drops the old switches from the ini.

| `mode=` | Behaviour |
|---|---|
| `normal` | Random games from every core in `corelist`, filtered as you set |
| `goat` | Only the games in `SAM_Gamelists/sam_goat_list.txt` that you own |
| `bestof` | Only the games on each core's best-of list (`SAM_Bestof/<core>_bestof.txt`, or your `<core>_bestof_custom.txt`) that you own, from the cores in `corelist`; cores weighted by their list's size, never one twice in a row |
| `m82` | The NES M82 kiosk: the M82 menu ROM, then one game from `m82_list.txt`, then the menu ROM again, in order, 21 seconds each. Press a button (Start too) on a game to play it for `m82_game_timer` seconds; Next is the cabinet's Game Select and goes straight to the next game; Start on the M82 menu ROM quits. With `m82_muted="Yes"` the kiosk is silent until you press a button. Needs an NES ROM whose name contains "M82 Game" |
| `video` | Videos between games (see below) |
| `commercials` | A TV commercial, then the game it advertises |
| `commercialsonly` | TV commercials back to back, no games (Game Modes > Commercials > Commercials only) |

Notes:

- GOAT: each title in the list is matched (case-insensitively) against your
  game list for that core; the first file containing the title is used. Titles
  you do not own are skipped.
- Best of: each line is an exact title (the file name before ` (` or ` [`, ignoring
  case, punctuation and a No-Intro article moved to the end); ` | ` separates other
  names. One copy per title: release before beta or hack, then USA, World, Europe,
  Japan. Ratings, exclusions, categories, blacklists and path filters still apply.
  A core with no list sits the mode out.
- M82: Start on the M82 menu quits (or open the OSD); other presses on the M82
  menu do nothing, `ignore_when_skip` does not apply to Game Select. Static screen
  detection, ratings, arcade orientation and video are not used in M82. The
  old engine's behaviour, which this matches, is in `m82.md`.
- To change the GOAT or M82 games, edit `sam_goat_list.txt` or `m82_list.txt`.
  samd reads only those names (the old `sam_goat_list_custom.txt` is not read),
  and *Update SAM* replaces either file when the shipped one differs in size, so
  keep a copy of your edits.
- If the GOAT or M82 list is missing (a fresh install or reset), it is
  downloaded when SAM starts.

## SAM video and TV commercials

SAM video plays old video game TV commercials (or your own videos) between
games. On this branch it runs on the **MiSTer H264 core** by owenb321
(`github.com/owenb321/MiSTer_h264_decoder`): the FPGA decodes the video, with
sound, on HDMI and on a 15 kHz CRT. mplayer, yt-dlp and MiSTer.ini video modes
are no longer used.

**Zero setup.** Choose *TV commercials* in Game Modes, or *Video on* under
Add-ons, or set `mode=video` / `mode=commercials` (by the menu, Settings or by
hand). SAM downloads the H264 core and its player (release v1.1.0, only
`_Other/` and `h264player/` from the release zip) and the commercial lists
without asking. If you edit the ini by hand, the next start (or the next boot)
fetches whatever is missing.

The only change SAM makes to `MiSTer.ini`: if it contains `fb_terminal=2`
(a CRT-sized console), SAM adds an `[H264]` section with `fb_terminal=1`, once,
after backing the file up to `MiSTer.ini.before_sam_video`. The player needs a
full-size frame buffer; every other core keeps your settings.

**Where videos come from** (`samvideo_source`):

- `archive` (default): the archive.org collection
  `640x480-retro-game-commercials`, every commercial as a 640x480 H.264 MP4
  that the H264 core decodes itself, and only its `.mp4` files (since
  2026-12-17). The older items (`640x480_videogame_commercials`'s
  XviD AVIs, decoded on the ARM, and `640x480_videogame_commercials-mp4`,
  mostly 1280x960) are no longer used: their commercials stalled.
  The file list is cached in `/tmp` for a day. Videos are downloaded in the
  background, two at a time (in commercials mode the next commercial and the
  one after it), into `/tmp/.SAM_tmp/SAMvideos` (RAM, kept across SAM
  stop/start resets; at most 4 videos there, downloads included, and videos over
  40 MB are left out, since the MiSTer has only 491 MB). Already-saved files in
  `samvideo_path` (`/media/fat/video`) are also reused read-only before
  downloading, even when `keep_local_copy="No"`. On startup, **Commercials** and
  **Commercials only** modes start with a commercial: if a matching unplayed
  commercial is already available locally (in `samvideo_path` or
  `/tmp/.SAM_tmp/SAMvideos`), playback starts right away without downloading;
  otherwise SAM waits up to 3 minutes for the first commercial to download
  (while the menu shows *"Downloading first commercial..."*). On subsequent
  turns in Commercials mode, SAM never blocks on a download: an unplayed local
  commercial stands in while the queued one finishes, or a game plays if none is
  ready. A dropped download resumes where it stopped; one slower than 50 KB/s
  for a minute, or over 30 minutes, is given up, and so is a commercial waited
  for over three turns (its download stops, freeing the slot for the next).
- `local`: your own `.mp4`, `.m4v`, `.mov`, `.mkv` or `.avi` files in `samvideo_path`
  (default `/media/fat/video`).
- With `keep_local_copy="Yes"`, archive.org downloads are saved to
  `samvideo_path` on the SD card, and large videos play too. No download
  leaves less than 1 GB free on the card: once it is that full SAM downloads
  nothing more, deletes nothing, and plays the videos already there.

`youtube` is no longer supported; it falls back to archive.org.

**How often** (`samvideo_freq`):

| Value | Meaning |
|---|---|
| `alternate` | A video, then a game, then a video... (default) |
| `core` | Videos take a turn like one more core in the rotation |
| `only` | Videos only, no games |

**Commercials mode** (`mode=commercials`): each video turn picks a commercial
whose game you own on an enabled core, plays it, then launches that game. Game
lists are matched lazily one system at a time (preferring locally saved unplayed
commercials first) so startup stays fast even with all 23 TVC systems enabled
(the *TV commercials* menu preset sets `corelist` to all 23 TVC systems,
including `3do`, `atari2600`, `atari5200`, `atari7800`, `cdi`, and `jaguar`).
With `norepeat="Yes"` (default), played commercials are remembered across
sessions and `samd` restarts in `/tmp/.SAM_played_videos.json` (up to 2,000
entries), and systems whose commercials have all played step aside until every
other system's matching commercials have had a turn before the pool wraps
around; with `norepeat="No"`, only the last 20 played commercials wait. The
commercial-to-game lists are `SAM_Gamelists/<core>_tvc.txt`. If no commercial
matches a game you have, a plain video plays.

**During a video:** the *Next* button skips to the advertised game (or the next
pick); *Start* plays the advertised game and ends SAM; any other input ends SAM.
`h264player` always plays with sound and SAM applies the session's mute state
using MiSTer's global mute, so live mute / unmute (SAM controller `m`, Mr.
Monitor, or `samd mute` / `unmute`) takes effect immediately during a commercial
for the rest of the session (temporary; resets on the next SAM run). Background
music pauses during videos and resumes after.

**Limits:** the player plays up to 720p; larger files are skipped. A file the
player refuses (codec, size) is skipped for the rest of the session. With no
player installed or no videos found, SAM plays games only and says why in
`/tmp/samd.log`.

## Choosing cores and filtering games

SAM picks a core, then a game on it, then the next core, so that **every core
plays once before any repeats**, and never the same core twice in a row. With
`coreweight="Yes"` cores are picked by how many games they have instead. With
`norepeat="Yes"` (default) no game repeats until the core's list is used up.

Supported cores (`corelist` names): 3do, amiga, amigacd32, ao486, arcade,
atari2600, atari5200, atari7800, atarilynx, c64, cdi, coco2, colecovision,
fds, gb, gba, gbc, genesis, gg, intellivision, jaguar, laserdisc, megacd, mgls, n64,
neogeo, neogeocd, nes, psx, s32x, saturn, sgb, sms, snes, stv, tgfx16,
tgfx16cd, vectrex, wonderswan, wonderswancolor, x68k.

`laserdisc` is the LaserdiscGames arcade core (Dragon's Lair, Space Ace, ...): its
games are the launchers its `laserdisc_setup.sh` writes to `_Arcade/_Laserdisc Games`
(an MRA with a `<file type="s" ... path="LaserdiscGames/X.tar"/>` line), kept only
while the `.tar` is on the SD card or a USB drive's `games` folder. Every MRA whose
`<rbf>` is LaserdiscGames is left out of `arcade` (only MRAs named after a laserdisc
game are read, so big `_Arcade` folders scan as fast as before).

A core that cannot run (its game folder is empty, a needed core file or config
is missing, every pick fails) is dropped for the rest of the session and the
others carry on.

Filters, applied in this order to each core's list:

1. **Path filter** (`<core>pathfilter="text"`): keep only paths containing the
   text, for example `nespathfilter="(Japan)"`.
2. **CD cores** never play from zip files.
3. **Arcade orientation** (`arcadeorient="horizontal"` or `"vertical"`, or the
   Filters menu). SAM ships `arcade_orientation.txt`, built from every MRA's
   `<rotation>` tag in the official and jotego sets. MRAs not in it are read in
   the background and remembered in `arcade_orientation_local.txt`; until then
   the folder name decides (`_Horizontal`, `_Vertical`). If the filter would
   leave nothing, it is ignored.
4. **Game categories** (main menu > Game categories: hack, beta, prototype,
   demo, unlicensed, bootleg, homebrew, translations, USA, Japan, Europe). samd
   matches them in the file name's `( )` / `[ ]` tags, GoodTools codes
   (`[h1]`, `[p1]`, `[T+Eng]`) and folder names, never in the title.
5. **Duplicates** (`dupe_mode`): `normal` keeps one file per file name;
   `strict` also drops hacks, betas and prototypes and keeps one file per title.
6. **Your ignored games** (`<core>_excludelist.txt`, filled by *Ignore*).
7. **Rating** (`rating=kids` or `mature`), from `SAM_Rated/`.
8. **Excluded words** (`exclude=( readme unsupported bios )`): whole words,
   any case.
9. **Blacklist** (`<core>_blacklist.txt`): games known to sit on a static
   screen. Turn off with `disable_blacklist="Yes"`. If it would leave nothing,
   it is ignored.

**Your own list**: `SAM_Gamelists/<core>_gamelist_custom.txt`, one game per
line: a full path as in `<core>_gamelist.txt`, a file name (with or without the
extension, any case) or part of a name (every game containing it); lines
starting with `#` are notes. `example_gamelist_custom.txt` beside it holds the
instructions. It makes
that core play only those games, through the filters above. SAM never writes,
rebuilds or deletes it; missing games are skipped; new games are not added to
it. Delete it to play every game again. Category include and GOAT mode take
precedence while on. Don't edit `<core>_gamelist.txt` itself: it is SAM's
cache of everything you own and is rebuilt when your games change.

**Category include** (Filters > Include single category) builds one-session
lists from your game lists of games whose path contains the category (USA,
shoot-em, rpg, ...), and plays only those until SAM is stopped from the menu or
command line, or the next reboot.

## Sound

`mute=` decides what happens to sound while SAM shows games:

| Value | Effect |
|---|---|
| `Yes` (default) | MiSTer's global mute is on while SAM plays; it comes back when you keep a game or SAM stops |
| `Core` | Each core's own volume setting is muted instead, one core at a time; the system volume is left alone. Keeping a game reloads it once so it picks up its real volume |
| `No` | Games play with sound |

The mute never writes the SD card: SAM puts a muted copy of the volume file in
RAM over the real one. If the MiSTer loses power or samd is killed mid-session,
the next samd start (at boot, or any command) puts your sound back. Background
music forces `Core` (games silent, music audible). Game Roulette plays with
sound. Videos follow the session's live mute state through MiSTer's global mute
(even when games use `Core` mute, e.g. with background music, since music pauses
during videos), so live mute / unmute works immediately during commercials
without reloading the H264 core.

## Static screen detection

On by default (`static_skip="No"` turns it off). SAM watches the picture (a 32 x 24 grid
of pixels from MiSTer's scaler, every 2 seconds). Watching starts after a grace
period for the core's BIOS and loading: 10 s for simple cartridge systems, 20 s
for SNES / Genesis / N64 / arcade, 30 s for FDS and NeoGeo, 60 s for CD systems
(PSX, Saturn, Mega CD, PC Engine CD, NeoGeo CD, CD-i, CD32), Amiga and ao486.
A game that then shows the same picture for 60 seconds (long enough for an
attract mode to start; advanced: `static_timeout`, at least 45) is skipped: a title screen with no attract mode, a "press
start" prompt, a black screen. Small blinking (a flashing "PRESS START") does
not count as motion. The game is also added (advanced: `static_blacklist="No"`
turns that off) to
`SAM_Gamelists/<core>_blacklist_custom.txt` so it is never picked again. When
the game time is shorter than the core's grace plus the static check (for CD-i
60 + 60 = 120 s), that core's games are not checked at all: a shorter look can't
tell a slow title screen from a stuck one. The log says so once per core. That
file is yours: Update SAM replaces the shipped `<core>_blacklist.txt` but never
touches the custom one, and you can add or remove lines by hand.

It is off in M82 and during videos. If the scaler can't be read the log says
"static screen detection is off" and SAM plays normally.

## Background music and tty2oled

**Music** (`music="Yes"`, the older `bgm=` still read): enable under Add-ons.
samd plays the files in `/media/fat/music` itself (mpg123, ogg123, aplay,
aplaymidi, vgmplay), shuffled, pauses for videos and stops with SAM.
`music_playlist`: empty, `all` or a subfolder. Games are muted per core
(`mute` ignored). N64 and PSX are left out of
the corelist while music is on. wizzomafizzo's bgm.sh is only asked `status`,
told `stop` if it was playing, and `play` at the end.

**tty2oled** (an OLED display add-on): `ttyenable="Yes"`. SAM starts its
helper, shows the core logo and scrolls the game name for each game. Device and
display options are the `tty*` keys in the ini and tty2oled's own ini files.

Both are best effort: a missing or broken add-on is logged and never stops SAM.

## The SAM controller and game search

*SAM controller* in the main menu (or `MiSTer_SAM_on.sh monitor`, or `m monitor`
over SSH) opens a full-screen view: the game and system playing, the time left,
the games played before and the last start or stop. `d` switches to the full
samd log. It starts samd if
needed. Keys:

| Key | Action |
|---|---|
| `n` | next game |
| `b` | back to the previous game |
| `p` | play this game (SAM ends, game stays) |
| `i` | ignore this game for good and skip |
| `x` | stop SAM (menu loads), or start it when it isn't running |
| space | pause / resume the game timer |
| `m` | mute / unmute the games for this session (the ini is not changed; a core-muted game reloads) |
| `+` / `-` | global volume up / down (MiSTer_cmd `volume N`) |
| `d` | debug: simple view / full log |
| `s` (or `/`) | search your games: type words, up / down to choose, Enter to play it next (or start SAM on it), Esc to leave |
| `q` | leave the controller; SAM keeps running |

Search matches words in any order, ignoring case and punctuation ("mario bros 3"
finds "Super Mario Bros. 3"), across every game list.

## Command line (SSH)

`MiSTer_SAM_on.sh sshconfig` adds the alias `m` for the script.

| Command | What it does |
|---|---|
| `m` | countdown, then start (UP for the menu) |
| `m start` | start SAM (a running session restarts with fresh settings) |
| `m stop` | stop SAM, load the menu, give the sound back |
| `m next` / `m skip` | next game |
| `m prev` | back to the game before (again for one more back) |
| `m playcurrent` | keep the current game, end SAM |
| `m ignore` | never show this game again, skip it |
| `m pause` | pause / resume the game timer |
| `m status` | JSON: active, core, system name, game, path, seconds remaining, paused, engine version |
| `m monitor` | the SAM controller |
| `m snes` (any core name) | play only that core, until `m stop`, a reset or a reboot |
| `m menu` | the dialog menu |
| `m update` | update SAM |
| `m enable` / `m disable` | autoplay at boot on / off |

samd itself (`/media/fat/Scripts/.MiSTer_SAM/samd`) also takes commands:

```
samd start [core]          samd stop      samd next [core]   samd play
samd prev                  samd ignore    samd pause         samd status
samd reload
samd find WORDS            list matching games (core, name, path; tab separated)
samd launch CORE PATH      play this game next, or start SAM on it
samd controller            the SAM controller
samd version
```

`samd next snes` plays an SNES game next. Other tools can drive SAM the same way.

### Files other tools can read

- `/tmp/SAM_Game.txt`: the game showing now, as "Name (core)" (handy for OBS).
- `/tmp/SAM_Games.log`: every game SAM launched this boot, with the time.
- `/tmp/SAM_state`: key=value state (active, mode, playing (game, commercial or video), game, path, core, system, timer, start time; for a video its length and end time).
- `/tmp/samd.log`: the engine's log.

## New games, USB drives and network shares

SAM keeps one list per core in `.MiSTer_SAM/SAM_Gamelists/<core>_gamelist.txt`.
Beside each list a hidden `.<core>_gamelist.src` file records which game folders
existed when it was built, and a fingerprint (time stamp and size) of every
folder and zip the games are in.

Every time SAM is about to use a list it checks those fingerprints: a few hundred
quick file checks, no scan. Adding, removing or renaming a game changes its
folder's fingerprint, so **SAM notices new games by itself and rescans only that
core**. The log says why: "games changed in /media/fat/games/NES; scanning".

- This works even though most MiSTers have no clock module and start in 1970:
  SAM only compares fingerprints for equality, never asks "newer than".
- A USB drive or network share that was not mounted yet when a list was built
  changes the recorded folder set, so that list is rebuilt once the drive is
  there, instead of missing those games for good.
- A list cut off by a power cut is detected and rebuilt.
- A folder that cannot be read during a scan (a slow card, a USB hiccup) is
  retried; if it still fails, SAM plays what it found but does not save the
  incomplete list.

You can still force a rebuild from *Maintenance > Game lists > Delete all Game
Lists* (rebuilt on demand) or *Create all Game Lists*.

## Updating, resetting and uninstalling

- **Update**: *Maintenance > Update SAM* or `m update`. The updater downloads the
  newest script and files from `branch=` (main, test, or another branch), checks
  that the new samd runs before replacing the old one, and restarts the engine
  if it was running. Your ini is merged: your values are kept, new keys are
  added, a backup is saved as `MiSTer_SAM.ini.bak`.
- **Reset the ini**: *Maintenance > Game lists, reset... > Reset MiSTer_SAM.ini*.
- **Reinstall**: stops SAM, downloads everything again, keeps your ini and lists.
- **Uninstall**: *Completely uninstall SAM* removes SAM's files and the boot
  line, after a backup.

