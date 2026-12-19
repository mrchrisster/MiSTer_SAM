# Architecture

How SAM works on `sam-rewrite-2027`. Package-by-package detail is in
[go-packages.md](go-packages.md); file layouts are in [file-formats.md](file-formats.md).

## Goals the design follows

These come from `samd/PROGRESS.md` and the rewrite's design notes:

- **One process, one session, one cleanup path.** main ran an MCP watcher in
  one tmux session, the attract loop in another, Python readers per input type,
  and killed processes between them. samd runs all of it in one daemon; a
  session ends in exactly one function (`session.finish`) whatever stopped it.
- **No SD card writes during attract mode.** Mute, boot ROM hiding, state files
  and logs live in `/tmp` (RAM) and bind mounts. Only game lists (when rebuilt),
  the ignore list, the static blacklist and orientation cache are written to the
  card.
- **Crash safe.** Anything a killed samd leaves behind lives in `/tmp` and the
  mount table, and is repaired on the next start.
- **Behaviour matches main** (`MiSTer_SAM_on.sh` on main is the behavioural
  spec) unless a difference is deliberate; deliberate differences are commented
  in the code ("unlike main ...").
- **No tmux.** samd is started detached with `setsid`.
- **Static binary.** `CGO_ENABLED=0 GOARCH=arm GOARM=7`; no dependencies on the
  MiSTer beyond BusyBox and the kernel.

## The pieces

```mermaid
graph LR
  subgraph boot
    US[linux/user-startup.sh] --> INIT[.MiSTer_SAM/MiSTer_SAM_init start]
    INIT --> ON1[MiSTer_SAM_on.sh bootstart]
  end
  ON1 -->|setsid samd daemon -v| D
  subgraph samd daemon
    D[daemon] --> W[watch: idle watcher + input readers]
    D --> S[session: attract loop]
    D --> SOCK[(control socket /tmp/.SAM_tmp/samd.sock)]
    S --> P[picker + lists + index]
    S --> L[launch]
    L --> A[audio / mounts]
    S --> V[video: H264 player]
    S --> X[extras: music, tty2oled]
    S --> SC[screen: static detection]
  end
  MENU[MiSTer_SAM_on.sh / menu] -->|samd start, stop, next, reload ...| SOCK
  CTRL[samd controller] --> SOCK
  W -->|activity files /tmp/.SAM_tmp/SAM_*_Activity| S
  L -->|load_core via /dev/MiSTer_cmd| MAIN[MiSTer Main]
  S -->|/proc: Main's pid and args| MAIN
```

| Part | Where | Job |
|---|---|---|
| `MiSTer_SAM_on.sh` | repo root | Installer, updater, dialog menu loader, command line. Under samd it forwards session commands to the daemon (`use_samd` / `samd_cmd`) |
| `Super_Attract_Mode_Setup.sh`, `Super_Attract_Mode_Start.sh` | repo root | The Scripts entries for new users: `MiSTer_SAM_on.sh setup` (finish the install, open the menu; autoplay only by the user's answer, 2026-12-17), and `exec MiSTer_SAM_on.sh start`. They replaced `MiSTer_SAM_start.sh` (2026-12); Update SAM deletes that file |
| `MiSTer_SAM_menu.sh` | `.MiSTer_SAM/` | The dialog menu. Writes the ini through `samini_mod`, which then calls `samd reload` |
| `MiSTer_SAM_init` | `.MiSTer_SAM/` | Boot hook: `start` runs `MiSTer_SAM_on.sh bootstart`; `stop` SIGTERMs samd |
| `samd daemon` | `samd/` | The long-lived engine |
| `samd <command>` | `samd/` | Thin clients that send one request to the socket |
| `samd index` / `samindex` | `samd/internal/index` | Game list builder, command-line compatible with the old `samindex` |

## Boot and startup

1. `/media/fat/linux/user-startup.sh` (written by `sam_enable`) runs
   `MiSTer_SAM_init start &`.
2. `MiSTer_SAM_init` waits for `/media/fat`, kills leftover bash-engine readers
   and runs `MiSTer_SAM_on.sh bootstart`.
3. `bootstart` runs `env_check`, `boot_sleep` (kills other `MiSTer_SAM_on.sh`
   instances) and `mcp_start`, which is `samd_daemon`.
4. `samd_daemon` returns at once if `samd ping` answers. Otherwise it runs the
   one-time `mode=` migration (`samd_migrate_mode`), kills an old bash engine's MCP
   and Python readers an update may have left running, rotates `/tmp/samd.log` past 1 MB, starts
   `setsid samd daemon -v >> /tmp/samd.log` and waits up to 5 s for the socket.
   Once up it fetches SAM video's player in the background if a video mode is on
   and it's missing (`samd_video_setup`).
5. `daemon.Run` opens the socket, runs `repair()` (undo a leftover mute and
   boot ROM binds), starts the activity-file watcher and the idle watcher, and
   serves commands until SIGTERM / SIGINT / SIGHUP.

`MiSTer_SAM_on.sh start` (menu or command line) goes through the same
`samd_daemon`, then `samd_video_setup`, `samd_mode_lists` (fetch a missing GOAT,
M82 or best-of list), `samd stop` (start means restart, as on main) and `samd start`.

There is no real-time clock on most MiSTers: the clock may say 1970 until NTP.
Nothing in samd compares wall-clock times across a boot (see
[change detection](#change-detection-for-game-lists)); the idle logic uses the
age of Main's process from `/proc`, which is relative to boot.

## Knowing what MiSTer Main is doing

samd never reads `/tmp/CORENAME` (Main writes it only after the core's BIOS and
ROMs are loaded, seconds late on big games). It reads `/proc` instead
(`mister.Proc.State`): every process whose `comm` is `MiSTer`, not a zombie,
newest first. Main re-executes itself (a double fork) for every core load, so:

- a **new pid** is a core load;
- **more than one** live Main means a load is in progress (`Settled()` is false);
- `argv[1]` is the core's rbf (`menu.rbf` or none means the menu);
- the process start time (`/proc/PID/stat` field 22 + `btime`) says how long the
  core has been up.

This is used in four places: the idle check (menu, and loaded for over a
minute), the launch check (the load really happened), takeover detection (a load
SAM did not make) and the stop (the menu really loaded).

## The command FIFO

Commands to Main go through `/dev/MiSTer_cmd` (`mister.Cmd`):

- opened non-blocking, so a missing reader is an error, not a hang; while Main
  restarts (no reader) a write waits up to 20 s for one;
- each write first waits until the FIFO is empty: Main reads up to 1023 bytes as
  **one** command, so two commands written together become one garbled command
  (seen on the device: `volume mute` + `load_core` skipped the launch);
- `Replaced()` reports that the FIFO the last command went into has since been
  replaced (each Main makes a new FIFO), i.e. the command was lost.

## The command socket

`/tmp/.SAM_tmp/samd.sock`, a Unix socket. One JSON request line and one JSON
reply line per connection:

```json
{"cmd":"next","core":"snes"}
{"ok":true}
{"ok":false,"error":"SAM is not running"}
```

| `cmd` | Fields | Reply / effect |
|---|---|---|
| `ping`, `version` | | `{"version":...}` |
| `status` | | `{"active", "core", "system", "game", "path", "started", "remaining", "paused", "version"}`, plus `prev_game` / `prev_core` while there is a game to go back to, `idle_in` / `idle_note` while SAM waits, and `mode` (normal, roulette, goat, bestof, m82, video, commercials) and `rating` (kids, mature; absent without a filter), the session's while one runs, the ini's otherwise (the controller shows them in its top right corner); `corelist` (the controller's Cores section) (after the rating filter; absent in M82 mode), and while a session runs `cores`, those of it still in play (a core with no playable game drops out the first time it is picked) ; `next` / `next_core` / `next_system` / `next_game`, what plays next when samd already knows it (a commercial's game; in commercials mode the next commercial once downloaded; nothing is picked ahead for it) ; `stopped_error` / `stopped_at`, why SAM last stopped on an error, while no session runs and until a game launches (`samd start` waits up to 20 s for the first game and prints this, exiting 1) |
| `start` | `core` optional | Start a session; with a core while running, play that core next |
| `launch` | `core`, `path` | Play that game next, or start a session on it |
| `find` | `text` | Up to 50 search results `[{"core","name","path"}]` |
| `next` / `skip` | `core` optional | Next game (on that core) |
| `prev` / `previous` / `back` | | Back to the game before (again: one more back, up to 20 games); `{"ok":false,"error":"no previous game"}` when there is none |
| `play` / `playcurrent` | | Keep the game, end SAM |
| `ignore` | | Add to `<core>_excludelist.txt`, then next |
| `pause` | | Toggle the game timer |
| `stop` | | End the session; replies after cleanup (menu loaded, sound and boot ROMs back), or fails after 25 s |
| `reload` | | Re-read the ini after the current game; restart the idle watcher if its settings changed. Replies `{"running":bool}` |

Clients that send nothing within the deadline are dropped. Requests are capped
at 64 KB. The same socket serves the CLI, the bash bridge, the SAM controller
and any other tool.

## The idle watcher and input

`watch.Watcher` replaces main's `MiSTer_SAM_MCP` and its `joy.py`,
`keyboard.py`, `mouse.py`. Main grabs evdev devices while a core runs, so the
watcher reads devices that keep working:

| Source | How it is read |
|---|---|
| Gamepads | `/dev/input/jsN`, opened non-blocking every 50 ms; joydev returns the full button / axis state on open (a snapshot), compared with the previous one. A button fires on press. An axis fires when it jumps more than 2000 and stays away for two reads (no drift). Start / Next by `sam_controllers(.custom).json` for the pad's `vendor_product` id |
| Keyboards | `/dev/hidrawN` nodes that belong to a device with keys 1-31 (udev's keyboard rule); any data is a key press (rate-limited to one report per 300 ms) |
| Mouse | `/dev/input/mice` if `listenmouse`; any data (one report per 400 ms) |
| MiSTer Remote | lines with `kbd` appended to `/tmp/remote.log` count as a key |
| Zaparoo | writes `zaparoo` into `SAM_Joy_Activity` itself |

Skipped devices: virtual (software) devices except Bluetooth pads, and the
motion-sensor half of Sony pads. Hotplug: inotify on `/dev/input` and `/dev`;
after a change and a 1 s settle the reader set is rebuilt, but only if a
controller or keyboard really came or went (every core load adds and removes
Main's own virtual inputs).

Readers report by writing the activity files `/tmp/.SAM_tmp/SAM_Joy_Activity`,
`SAM_Keyboard_Activity`, `SAM_Mouse_Activity` (text `Start`, `Next`,
`Button pushed`, `Mouse moved`, `zaparoo`), the same files main used, so other
tools keep working. The daemon follows them with inotify, turns each into a
session event and empties the file.

**Idle start** (`watch.ShouldStart`, checked once a second): Main is running;
with `menuonly`, it runs the menu; the core has been up for more than a minute;
and the newest activity file is older than `samtimeout`. A missing activity
file counts as fresh input. Then, unless a session runs or is starting, or a
process with `mister_sam_on` / `update` in its command line runs, the watcher
calls `daemon.startGame(idle=true)`. The idle clock starts when the watcher
starts, so a restarted watcher waits the full timeout.

## A session

`daemon.build()` makes a `session.Session` from a fresh read of the ini:

1. `applyMode`: `mode=` sets `m82`, `sam_goat_list`, `sam_bestof`, `samvideo`, `samvideo_tvc`.
2. Game Roulette: if `/tmp/.SAM_tmp/gameroulette.ini` exists its keys override
   the ini and the mode is `roulette`.
3. Picker: corelist (ini, or `/tmp/.SAM_List/corelist.single` / `corelist`),
   rating narrowing, session sources (category include), GOAT lists, best-of
   lists (a Transform on each core's full list, cores weighted by list size), minus
   n64/psx with music. Filters per core from the ini and list files.
4. Mute mode (`mute`, forced to `core` by music, M82's own rule), boot ROM hiding,
   launcher options.
5. M82 replaces the picker and the timer; SAM video wraps the picker.
6. Extras (music, tty2oled), static screen watch, hooks for `SAM_state`.

`Session.RunGame` then loops:

```mermaid
graph TD
  A[Prepare: start extras, settle mute, hide boot ROMs] --> B{stopped? reload pending?}
  B -->|stop| Z[finish EndMenu]
  B -->|reload, after a game| R[finish EndReload: daemon rebuilds, same game keeps showing]
  B --> C[launchNext: pick; play video first if any; launch]
  C -->|launch failed| C2{ErrUnavailable?}
  C2 -->|yes| D[drop core] --> C
  C2 -->|no, 3 in a row| E[finish EndError]
  C --> F[countdown: game timer, events, takeover check]
  F -->|timer| B
  F -->|Next / ignore| B
  F -->|Start / play| G[finish EndPlay: sound back; mute=core reloads the game]
  F -->|other input| H{playcurrentgame?}
  H -->|yes| G
  H -->|no| Z
  F -->|Main restarted into something else| T[finish EndZaparoo: leave it]
```

Details worth knowing:

- **Launch** (`launch.Launcher.Launch`): write `/tmp/SAM_Game.mgl` (or use the
  MRA / MGL as is; Amiga writes `ags_boot`; CD32 loads the
  game's own AmigaVision launcher, or on the legacy layout patches `AmigaCD32.cfg`), mute,
  record `/tmp/SAM_Game.txt`, `SAM_Games.log`, `ACTIVEGAME`, send
  `load_core`, then **verify**: a new Main pid seen on two polls in a row within
  15 s. A Main that never restarts gives `ErrNotLoaded` (found on the device:
  Main hung at 100 % CPU while SAM "launched" all night). Then BIOS-skip key
  presses run in the background through `mbc`, cancelled when the game ends.
- **Input during a load counts** (main dropped it). Only on the first game of a
  session started from the menu is queued input dropped: that is the key that
  chose *Start*. Commands and Zaparoo taps are never dropped.
- **Takeover** (`Config.Takeover`): every 2 s during a countdown, a settled Main
  with a pid other than the one SAM loaded, seen twice in a row, means the user
  (OSD), a script or Zaparoo loaded something. SAM ends with `EndZaparoo` and
  leaves the core alone.
- **Pause** stops the timer and keeps the time left; status shows it.
- **Stop** jumps every queued event and works while a game is being picked or
  launched (the launch's context is cancelled).
- **finish** order: for a stop, load the menu *first* and restore sound *second*,
  so a game never plays loud on its way out. The menu load waits up to 20 s for a
  new settled Main on `menu.rbf`; if the command was lost because Main replaced its
  FIFO while restarting, it is sent again (at most 3 times).
- **Reload**: `samd reload` sets a flag; at the next game boundary the session
  ends with `EndReload` (no menu, mute and boot ROM binds kept), and the daemon
  builds a new session from the new ini and carries on. `Prepare` of the new
  session drops binds the new settings don't use (`audio.Settle`).
- **OnEnd**: stop extras, delete the roulette overlay, write `SAM_state`
  (`active=no`, `game_kept`), and empty `/tmp/ACTIVEGAME` unless the game was
  kept.

## Mute and boot ROMs without SD writes

`audio` and `mounts` keep runtime state off the card with bind mounts from
`/tmp/.SAM_tmp`:

- **Global** (`mute=yes`): copy `config/Volume.dat` to `/tmp/.SAM_tmp/Volume.dat`
  with the mute bit (0x10) set, bind it over the real file, record the original
  byte in `/tmp/.SAM_tmp/volume-restore`, and send `volume mute` to Main. Restore
  unbinds and sends `volume unmute`. SAM never waits for Main's own save: since
  Oct 2026 Main saves by writing a temp file and renaming it over the target,
  which fails on a bind mount. If the user had muted already, nothing is touched.
  If `Volume.dat` doesn't exist it is created once (00), the only SD write.
- **Core** (`mute=core`, music): a RAM `<core>_volume.cfg` (0x06) bound over the
  core's own file, one core at a time (the name is the core's launch name,
  `MuteTarget`). Main holds that at about -36 dB, so SAM also binds a RAM
  `<core>_afilter.cfg` (`\x01.SAM_silent.txt\0`) selecting a silent audio filter
  (`filters_audio/.SAM_silent.txt`, v1, gain 0, written once; the dot hides it
  in the OSD). Main applies the filter to the core's audio only, before the mix,
  so the game is silent and Linux audio (music) still plays. A core without
  filter support ignores the filter and falls back to the volume byte. With
  music (`Audio.FilterOnly`) only the filter is bound: on such a core Main
  folds the core volume into the global one, which quieted the music for
  that game, so that core plays its sound under the music instead. Main
  reads both files only when a core loads: keeping the game reloads it so the
  core reads its real volume and filter. Both binds go on every way out
  (`Restore`, `Settle`, repair at start; a reboot drops them).
- **Boot ROMs** (`disablebootrom`): an empty folder bound over
  `/media/fat/Bootrom` and an empty file over `Games/NES/boot1-3.rom`
  (`boot0.rom`, the FDS BIOS, stays).
- SAM only removes a bind it can prove it owns (the target is a mount point of
  SAM's own source file; `/proc/self/mountinfo` recognises binds whose `/tmp`
  source was already deleted).
- **Repair**: `daemon.repair()` runs `audio.Restore` and `BootROMs.Show` at
  every daemon start, and when a reload fails.

## Picking

`picker.Picker` follows main's `pick_core` / `pick_rom`:

- Round-robin over active cores: the last core leaves the round, so every core
  plays once before any repeats; a new round never opens with the core that just
  played. `coreweight` picks by number of games instead.
- Per core, a **session list** (the filtered shuffle list) is built on first use
  from the full list (or a session source) with `lists.Apply`; with `norepeat`
  each pick is removed from it until it's empty, then it refills.
- Each pick passes main's `check_rom`: the file (or its zip) exists, CD games
  are not in zips, the extension fits the core. A missing file means the list is
  stale: the core's list is rebuilt. Three failed picks in a row drop the core
  for the session.

## Change detection for game lists

Full lists live in `SAM_Gamelists/<core>_gamelist.txt`, written atomically
(temp file, fsync, rename, fsync of the folder) and rejected on read if empty,
not newline-terminated or containing NUL bytes (what a power cut leaves on FAT).

Beside each, `.<core>_gamelist.src` describes how it was built:

```
/media/fat/games/NES          <- the source folders that existed
/media/usb0/games/NES
--
1733650000123456789 4096 /media/fat/games/NES                 <- stamps
1733650000123456789 4096 /media/fat/games/NES/USA
1733650000987654321 81234567 /media/fat/games/NES/Pack.zip
```

The stamp set holds every folder a game is in, its parents up to the source
folder, the direct subfolders of those (a new empty folder later filled), and
every zip games come from, each with modification time (ns) and size.

`FileStore.Load` trusts a list only if: it reads whole; the source folders that
exist now are the same as recorded (a USB drive or share mounted after the list
was built changes this); and every stamp still matches. Adding, removing or
renaming a file changes its folder's mtime (and on FAT / exFAT / ext4 often its
size). Anything else rebuilds that core only, and the log says why
(`index.StampChanged`): "nes: games changed in /media/fat/games/NES; scanning".

Stamps are compared for **equality only**. A MiSTer without an RTC boots in 1970
until NTP sets the clock, so "newer than" would be meaningless; "different"
still works. That is what replaces main's `check_for_new_games`,
`update_gamelists_during_play` and zip rescans.

Scans retry each folder / zip read 3 times with backoff (200 ms doubling). A read
that still fails makes the scan *incomplete*: the games found are played but the
list is not saved (and `samd index` keeps the previous list), so a USB hiccup
never leaves a short list that looks complete. The old samindex ignored such
errors, which is why main ran it twice.

## Arcade orientation

`SAM_Gamelists/arcade_orientation.txt` ships with SAM: `H name.mra` /
`V name.mra` for every MRA in MiSTer-devel's Distribution and jotego's jtbin,
taken from each MRA's `<rotation>` tag. With `arcadeorient` set, an MRA not in it
is queued and read in the background (first 64 KB, `<rotation>` classified as
horizontal / vertical / degrees) and appended to `arcade_orientation_local.txt`
in one write per batch (`-` for "no tag", so it isn't read again). Until known,
the path decides (`_Horizontal` / `_Vertical` from the Arcade Organizer). The
updater refreshes the shipped list.

## SAM video

`daemon.withVideo` wraps the picker in `video.Picker` when `samvideo` is on (from `mode=video` / `commercials`) and
`/media/fat/h264player/h264player` exists. The H264 core's player
(`h264player play FILE`) loads the H264 core itself, plays the file through the
FPGA decoder with sound, and exits when it ends; SAM stops it with SIGTERM (kill
after 3 s). During video playback SAM pauses background music, disables static
detection, and controls video sound via MiSTer's global mute
(`session.VideoSound` / `daemon.applyVideoSound`) according to the session's live
mute state (`l.MuteMode()`), restoring the session's mute mode (`l.Settle`) when
the video ends. Because `h264player` plays with sound and mute goes through
global mute, live `mute` / `unmute` commands toggle commercial audio immediately
for the current session without reloading the core or editing `MiSTer_SAM.ini`.

A refused file ("cannot play", "larger than") is dropped for the session. The
archive.org listing (`_files.xml`) is cached in `/tmp/.SAM_tmp` for 24 h; files
wider than 1280 or taller than 720 are left out. `Fetcher.ExtraDir` checks
`samvideo_path` (`/media/fat/video`) read-only for already-saved files before
downloading to `/tmp/.SAM_tmp/SAMvideos`. In commercials mode, `video.Picker`
matches game lists lazily one system at a time (and `picker.Picker.Playable`
caches empty core results per session so cores without ROMs are not rescanned),
prefers locally cached unplayed commercials first, and starts with a commercial
(waiting up to `OnlyWait` = 3 min on `FirstWait` only when no local commercial
is available). With `norepeat`, played commercials persist across sessions and
restarts in `/tmp/.SAM_played_videos.json` (up to 2,000 entries), and systems
whose commercials have all played step aside until the full matching pool has
cycled once.

## Static screen detection

`screen.Scaler` maps MiSTer's scaler frame buffer (`/dev/mem` at `0x20000000`,
the buffer Main's screenshot code reads: a header with width, height and line
length, then RGB rows) and samples a 32 x 24 grid plus the frame size. After a
a per-core grace (10-60 s: BIOS and loading), every 2 s it compares with the last sample: a pixel changed if any
channel moved more than 24, the frame changed if more than 1 % of pixels did.
60 s without change (`static_timeout`, at least 45) sends a `next` event and
appends the game to `<core>_blacklist_custom.txt` (`static_blacklist`). Both keys
sit in the ini's advanced section: sensible defaults for everyone, control for
power users (the maintainer).

## The bash bridge

`MiSTer_SAM_on.sh` decides per call with `use_samd` (samd binary executable and
`samd != no`). Under samd:

| Script call | Becomes |
|---|---|
| `start` | `samd_daemon; samd_video_setup; samd_mode_lists; samd stop; samd start [core]` |
| `stop` | `samd stop; tmp_reset` |
| `next`, `playcurrent`, `ignore`, `pause`, `status` | `samd <same>` |
| `monitor`, `startmonitor` | `samd controller` |
| `<core>` | `samd stop; tmp_reset; echo core > /tmp/.SAM_List/corelist.single; start` |
| `bootstart`, `mcp_start` | `samd_daemon` |
| `samindex ...` | `samd index ...` |
| `disable` | `samd stop; killall samd`, remove the boot line |

`tmp_reset` keeps `samd.sock`, `volume-restore`, and `SAMvideos/` in
`/tmp/.SAM_tmp` so the running engine, its sound record, and already-downloaded
commercials survive a reset (the bridge test caught main's version wiping
`samd.sock` / `volume-restore` mid-stop). Settings changed through `samini_mod`
call `samd_reload`. While a start is waiting on its first pick,
`samd_building_box` displays *"Downloading first commercial..."* in
`commercials` / `commercialsonly` modes and *"Building game lists..."* otherwise.
The menu stays open after start / stop / skip because those are instant socket
commands.

## Updates

`sam_update` downloads `MiSTer_SAM_on.sh` from `raw.githubusercontent.com/
mrchrisster/MiSTer_SAM/${branch}` to `/tmp`, runs it from there, and that copy
fetches every other file. `get_samd` downloads `.MiSTer_SAM/samd` to
`/tmp/samd.new`, refuses it unless `samd.new version` runs, stops a running
engine (SIGTERM, which restores sound), swaps the binary and restarts the engine.
The ini is merged (user values kept, new keys added, `.bak` saved).

## Runtime files

All in RAM unless marked SD.

| Path | Written by | Purpose |
|---|---|---|
| `/tmp/samd.log` (+ `.1`) | daemon | log |
| `/tmp/.SAM_tmp/samd.sock` | daemon | command socket |
| `/tmp/.SAM_tmp/samd_watch.lock` | `samd watch` | one standalone watcher |
| `/tmp/.SAM_tmp/SAM_{Joy,Keyboard,Mouse}_Activity` | watcher, Zaparoo | input events / idle clock |
| `/tmp/.SAM_tmp/Volume.dat`, `volume-restore`, `SAM_config/` | audio | mute copies and restore record |
| `/tmp/.SAM_tmp/Bootrom/`, `brfake` | mounts | boot ROM blockers |
| `/tmp/.SAM_tmp/gameroulette.ini` | menu | one-session overlay |
| `/tmp/.SAM_tmp/SAMvideos/` | video | downloads (newest 4; kept across `tmp_reset`) |
| `/tmp/.SAM_played_videos.json` | video | played commercials history for `norepeat` (up to 2,000) |
| `/tmp/.SAM_tmp/sv_<item>_files.xml` | video | archive.org listing cache |
| `/tmp/.SAM_tmp/tty_currentinfo`, `TTY_cmd_pipe` | extras | tty2oled |
| `/tmp/.SAM_List/` | menu | session corelist and lists |
| `/tmp/SAM_Game.mgl`, `SAM_game.previous.mgl` | launch | MGL sent to Main |
| `/tmp/SAM_Game.txt`, `SAM_Games.log`, `ACTIVEGAME` | launch | what plays, for other tools |
| `/tmp/SAM_state` | daemon | key=value state |
| `SAM_Gamelists/<core>_gamelist.txt`, `.src` (SD) | picker, index | full lists + stamps |
| `SAM_Gamelists/<core>_excludelist.txt` (SD) | ignore | user's ignored games |
| `SAM_Gamelists/<core>_gamelist_custom.txt` (SD) | user only | user's own list: the core's source when present |
| `SAM_Gamelists/<core>_blacklist_custom.txt` (SD) | static_skip | appended |
| `SAM_Gamelists/arcade_orientation_local.txt` (SD) | lists | orientation cache |
| `MiSTer_SAM.ini.before-mode` (SD) | bash | backup before the mode migration |
| `MiSTer.ini.before_sam_video` (SD) | bash | backup before adding `[H264]` |
