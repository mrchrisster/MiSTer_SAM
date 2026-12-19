# Go packages

Module `github.com/mrchrisster/MiSTer_SAM/samd` (Go 1.24, `samd/go.mod`). One
external dependency: `github.com/ZaparooProject/zaparoo-core/mister` (pinned),
for its catalog of MiSTer systems, folders and extensions.

Every package that touches the filesystem takes a `Root` prefix (or `Root` in
its options) so tests can run against a fake `/media/fat` in a temp folder.
Hooks that talk to Main (`mister.Commander`, `Main func() mister.MainState`,
`mounts.Mounter`, `launch.Keys`) are interfaces with test doubles.

Dependency order (lower depends on nothing above it):

```
ini  input  mister  mounts  cores  index  screen  control  search
  audio (mister, mounts)    lists     watch (input, mister)
  launch (audio, cores, mister)       picker (cores, index, lists, ini)
  modes (launch, picker, session)     video (picker, session)
  session (launch, mister, picker)    extras
  daemon (everything)       cmd/samd (daemon, control, index, ini, input, search, watch, screen)
```

## cmd/samd

`main.go` dispatches sub-commands:

| Command | Function |
|---|---|
| `daemon [-v] [-lists DIR]` | `cmdDaemon`: runs `daemon.Daemon`. `-v` logs to stdout (the bridge redirects it to `/tmp/samd.log`); `-lists` uses another game list folder (trial runs on a live MiSTer use `/tmp`) |
| `start stop next skip play playcurrent ignore pause status ping reload [core]` | `cmdClient`: one socket request, prints the reply's data. `stop` waits `StopWait + 5 s` |
| `find WORDS` | search results, tab separated; exit 1 if none |
| `launch CORE PATH` | play one game |
| `legacy-mode` | prints the `mode=` an old ini means (used by `samd_migrate_mode`) |
| `controller` / `c` | the SAM controller (`controller.go`) |
| `watch [-dry-run] [-v]` | the watcher alone, with a flock in `/tmp/.SAM_tmp/samd_watch.lock`; dry run touches nothing and never starts SAM |
| `joy id NODE` / `joy button NODE` | pad id / wait for a button (to write a custom map by hand) |
| `index ...` | `index.Main`; the binary also behaves as `samindex` when called by that name (`exec -a samindex samd`) |
| `diag screen` / `diag tls URL` | device checks (`diag.go`) |
| `version` | the `-X main.version` build stamp |

`controller.go` is a small full-screen terminal UI: raw mode via `ioctl`,
refreshes status once a second, and handles keys (`n b p i`, `x` stop or
start, space, `d` debug, `s` or `/` search with arrows / Enter / Esc, `q`).
The top right corner shows the mode and the rating filter; a Cores section at the bottom the corelist, dropped cores marked. Its simple view picks from
`/tmp/samd.log` the games played and the last start, stop or failure; `d` shows the raw log. It talks to the
daemon only through the socket (`caller`), so `controller_test.go` drives it with
a fake.

## internal/ini

Parses `MiSTer_SAM.ini`. `Values` is a `map[string]string`; `Bool`, `Int`,
`Lower`, `List` with defaults. Understands `key="v"`, `key='v'`, `key=v`,
`declare -g key=...`, bash arrays `( a b )`. Anything else is ignored.

## internal/input

- `devices.go`: parses `/proc/bus/input/devices`; `Device.ID()` is
  `vendor_product`; filters `Virtual()`, `MotionSensor()`, `Keyboard()` (keys
  1-31 present); `Pads()` (js handlers) and `KeyboardHidraw()` (hidraw nodes of
  keyboards, matched through `HID_PHYS` in sysfs); `DeviceForNode`.
- `js.go`: `ReadSnapshot` (non-blocking open of `jsN`, joydev init events),
  `Detector.Feed` (press edges, axis jump > deadzone held for N reads),
  `WaitButton`.
- `mapping.go`: `sam_controllers.json` / `.custom.json`; both axis forms
  (`"next": 5` and `{"code": 5, "value": 32767}`); `Action` and its activity text.

## internal/watch

The idle watcher (`Watcher.Run`): device readers, hotplug inotify, MiSTer
Remote's log, and `idleLoop`. `IdleRules` / `ShouldStart` hold the start rule;
`blockingProcess` scans `/proc/*/cmdline`. `Activity` has two implementations:
`Files` (the activity files) and `Memory` (dry runs, tests). `StartSAM` defaults
to running `MiSTer_SAM_on.sh start` (standalone `samd watch`); the daemon passes
its own.

## internal/mister

- `cmd.go`: `Cmd` writes `/dev/MiSTer_cmd` non-blocking, waits for a reader
  (20 s) and for the FIFO to drain before each write; `Replaced()` compares the
  FIFO inode; `Recorder` for tests.
- `proc.go`: `Proc.State()` finds Main in `/proc` (`MainState`: pid, args,
  start time, live count; `Settled`, `Menu`, `Core`).

## internal/mounts

`Mounter` interface and `Linux` implementation (`mount --bind` via syscalls,
`MNT_DETACH` unmount, `/proc/mounts` + `/proc/self/mountinfo` for ownership,
which also recognises a bind whose source was deleted). `BootROMs.Hide/Show`.

## internal/audio

`Audio.Mute(mode, core)`, `MuteGlobal`, `MuteCore` (volume byte plus the silent
filter, `SilentFilter`), `Restore`, `RestoreGlobal`,
`Settle(mode)` (drop binds the new mode doesn't use), `Muted()`. Restore record
in `/tmp/.SAM_tmp/volume-restore` (`path=`, `byte=` hex). `ParseMode` reads the
ini value. Tests with real bind mounts (`linux_test.go`, `-run RealBind`) need
root.

## internal/cores

`table.go`: every core SAM knows (generated from main's `init_vars` /
`init_data`, then edited by hand): display name, ROM extensions, BIOS skip,
launch name (mute and input maps), tty2oled picture, rbf folder and name, MGL
setname / delay / index / type. `Core.Kind()` picks the launcher
(`KindROM`, `KindMRA`, `KindOwnMGL`, `KindAmiga`, `KindAmigaCD32`), `Disc()`
the CD cores, `MGL(rompath)` the MGL text (byte-identical to main's; the test
compares with `testdata/main_mgl.txt`, generated by `testdata/gen_main_mgl.sh`).
`catalog_test.go` checks the table against the Zaparoo catalog. `Core.WithRBF`
applies per-core `<core>pathrbf` / `<core>rbf` (and `pathrbf_<core>` /
`rbf_<core>`) overrides from `MiSTer_SAM.ini`.

## internal/index

The game list builder.

- `sam_compat.json` (embedded): maps SAM core names to Zaparoo catalog ids
  (`aliases`), narrows extensions to real ROMs (`extensions`), launch groups
  (`tgfx16`, `sms`), and the **storage roots in priority order**: `usb0-5` (with
  and without `games/`), `/media/network`, `/media/fat/cifs`, `/media/fat/games`,
  `/media/fat`.
- `Lookup`, `All`, `System` (`SamID`, `Folders`, `Extensions`).
- `Scanner`: `Folders` (case-insensitive last component, as mrext), `Files`
  (walks folders and zip central directories, follows symlinked folders once,
  skips hidden entries and `bootN.rom`), retries with backoff,
  `IncompleteError` / `ErrIncomplete`.
- `WriteList` / `ReadList` / `CleanTemps` / `WriteFileAtomic`: power-cut safe
  lists.
- `stamps.go`: `SourcesWithStamps`, `StampsHold`, `StampChanged` (change
  detection, see [architecture.md](architecture.md#change-detection-for-game-lists)).
- `cli.go`: `Main`, the `samindex` command line: `-o DIR`, `-s systems|all`,
  `-p` (dialog gauge progress), `-q`, `-d` (print `core:folder`), `-nodupes`,
  `-version`. Exit codes: 0 games found, 8 clean scan with nothing, 2 failure.
  Keeps the previous list when a scan is incomplete; never replaces a list with
  an empty one; writes the `.src` stamps for complete scans.

`scripts/compare-samindex.sh` compares its output with the old samindex binary.

## internal/lists

- `filter.go`: `Filters` and `Apply`, main's `filter_list` in main's order
  (path filter, CD zips, arcade orientation, dupes normal / strict, category
  exclusions, user excludes, rating kids / mature, excluded words, blacklist).
  `filter_test.go` runs main's awk commands through BusyBox and compares.
- `mra.go`: `OrientTable` (shipped + local orientation lists, background reads of
  unknown MRAs, one append per batch), `MRAOrientation`, `rotation()`.

## internal/picker

- `picker.go`: `Picker` (`Next`, `NextOn`, `Drop`, `Exclude`, `Playable`), core
  rotation, weighting, session lists, `check` (main's `check_rom`). `Playable`
  caches each core's filtered list per session, including empty results, so
  cores with no ROMs or surviving games are scanned at most once per session.
- `config.go`: `Rating`, `FiltersFromIni`, `SessionCorelist`
  (`corelist.single`, `corelist`, rating narrowing), `SessionSources`.
- `builders.go`: `Builder.Build` per kind: MRAs under `_Arcade` (or
  `_Arcade/_ST-V`, skipping links and `_Organized`), MGL folders (ao486, x68k,
  `mgls_dirs`), AmigaVision listings (`listings/games.txt`, `demos.txt`), or
  the indexer; `Sources` (the folder set for the `.src` head); `AmigaPath`.
- `store.go`: `FileStore` (lists + `.src` checks, logs why a list is rescanned),
  `MemStore`.

## internal/launch

`Launcher.Prepare` (game name, command, mute target, tty picture, per kind),
`Launch` (stage, mute, record, send, verify, BIOS skip keys), `Relaunch`,
`Skip` (key sequences: N twice by default; Intellivision, ao486 and CD32 have
their own), `NeoGeoTitle` (`neogeo_titles.go`: set name to English title),
`Mbc` (presses through `.MiSTer_SAM/mbc raw_seq :XX`). `ErrUnavailable` drops a
core; `ErrGame` leaves out one game (a CD32 disc with no launcher); `ErrNotLoaded`
is a launch Main never performed (two in a row drop the core: session's
`CoreFailed`). CD32 (`cores/cd32.go`): `DetectCD32` picks the per-game launcher
layout (`_Console/_Amiga CD32 Games/*.mgl`, paired with discs by file name, the
setname read from the MGL for the mute target, nothing written, no keys) over
the legacy `_Console/Amiga CD32.mgl` (cfg patch + B key); the picker's
`Builder` lists only paired discs.

## internal/session

`Session.RunGame` (the loop), `launchNext`, `playVideo` (with `VideoSound` hook
for live global mute/unmute during commercials), `countdown` (timer,
events, pause, a mode's input hook (M82's Extend), takeover check), `react`, `finish`, `loadMenu`.
`activity.go`: `ParseActivity`, `WatchActivity` (inotify on the activity files).
Event kinds and endings are listed at the top of `session.go`.
`history.go`: `History`, the last 20 games launched (owned by the daemon, so it
outlives a reload or a new session); `prev` / the *Prev* button pop the game on
screen and launch the one before. Amiga games (no path) are passed over.

## internal/modes

`GOAT(text, master)` turns `sam_goat_list.txt` into a corelist and per-core
lists. `BestOf(text, games)` matches a best-of list against a core's full list
(exact titles by `TitleKey`, one copy each by `copyScore`); the daemon's
`bestofLists` passes it to the picker as `Transform` (the chosen copies then go
through the session's filters: a filtered-out copy drops its title, no other region
instead, and the weight counts playable games), with `Weight` (matched games, or the list's titles before the core's list is
built) and `WeightNoRepeat`. `bestof_noattract=Yes` drops the blacklists from the
session's filters and turns the static check off. `M82` (`BuildM82`, `Next`, `Extend`, `Skip`): the kiosk sequence, implementing
`session.Picker`; the old behaviour it matches is in `m82.md`.

## internal/video

`player.go` (`H264`: run / stop `h264player play`), `listing.go` (archive.org
`_files.xml`, cached 24 h), `catalog.go` (`ParseArchiveFiles`, `Fits` 1280x720,
`LocalVideos`, `LoadTVC`, `Commercials`, `FindGame`), `fetch.go` (`Fetcher`:
download to a temp name then rename; `ExtraDir` checks `samvideo_path` read-only
before downloading; prune `/tmp` to the newest 4 unless `Keep`), `picker.go`
(`Picker`: alternate / core / only, commercials, lazy per-system + local-first
`choose` / `cachedOther`, `FirstWait` / `OnlyWait`, `Norepeat`, `Recent`
persisted to `/tmp/.SAM_played_videos.json`, `Unplayable`).

## internal/screen

`Scaler` (`/dev/mem` mmap at `ScalerBase`), `SampleFrame` (32 x 24 grid + size),
`Detector.Watch` (grace, interval, delta, changed fraction).

## internal/extras

`Music` (SAM's own music player: a random track from `/media/fat/music` at a
time through mpg123 / ogg123 / aplay / aplaymidi / vgmplay in its own process
group, pause / resume for videos, stop; `Playing()` for the controller and
tty2oled, a radio's ICY title from mpg123's output; a pid file so the crash
repair stops a leftover player; wizzo's bgm.sh paused and resumed, nothing else), `TTY` (start
`MiSTer_SAM_tty2oled` with `setpgid`, write `tty_currentinfo` bash-safe, commands
over `TTY_cmd_pipe` without blocking, sleep file), `Procs` (find / signal by
command line).

## internal/control

`Server` (listen, serve, per-connection deadlines, stale socket removal),
`Call` (client), `Request` / `Reply` / `OK` / `Fail`.

## internal/search

`Catalog` (all `*_gamelist.txt` in the list folder, kept in memory, reloaded when
a file changes), `Normalize`, `Find` (all words must match; ranked).

## internal/daemon

`Daemon` (`New`, `Run`, `Start`, `StartGame`, `handle`), `build` (session from
ini), `repair`, `startWatcher`, `master` (load or build a core's full list),
`m82`, `minimig`, `ignore`; `mode.go` (`Modes`, `applyMode`, `ModeFromLegacy`),
`state.go` (`StateFile` for `/tmp/SAM_state`), `video.go` (`withVideo`,
`Player`), `static.go` (`staticWatch`), `extras.go` (`sessionExtras`).
`Options` exposes every device dependency for tests (`daemon_test.go` runs whole
sessions against a fake tree, a `mister.Recorder` and a fake Main).
