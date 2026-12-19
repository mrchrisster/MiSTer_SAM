# File formats

All lists are plain text, one entry per line, UTF-8, `\n` line ends (a trailing
`\r` is ignored). Paths are absolute MiSTer paths. Unless noted, the folder is
`/media/fat/Scripts/.MiSTer_SAM/SAM_Gamelists/` (`gamelistpath`).

## Game lists

### `<core>_gamelist.txt`

The full list of a core's games, one path per line. Games inside a zip are
written as the zip path plus the member path:

```
/media/fat/games/NES/Super Mario Bros. (World).nes
/media/usb0/games/NES/Everdrive.zip/USA/Metroid (USA).nes
/media/fat/_Arcade/1942 (Revision B).mra
/media/fat/_DOS Games/Doom.mgl
```

For `amiga`, lines are AmigaVision titles (demos prefixed `Demo: `), not paths.
Written only by `index.WriteList` (temp file, fsync, rename, folder fsync).
Rejected on read (and rebuilt) when empty, not ending in `\n`, or holding a NUL
byte. Generic (non-arcade) lists are sorted and de-duplicated; CD cores have no
zip entries.

### `<core>_gamelist_custom.txt`

The user's own list (favourites), one game per line. Blank lines and lines
starting with `#` are skipped; CRLF and a missing final newline are fine. A line
with a `/` is a path, used as is; otherwise it matches the full list's games
whose file name equals it (with or without extension, any case), or failing
that whose file name contains it (any case); for `amiga` the names are titles.
Unmatched lines are logged; a list that matches nothing drops the core.
`example_gamelist_custom.txt` (instructions only; no core is named `example`)
is written by samd at start when missing. Never written, rebuilt or deleted by
SAM (*Delete all Game Lists* removes only `*_gamelist.txt`; uninstall backs it
up). When it has an entry, `picker.CustomSources` makes it the core's session
source: the full list is not used for picking (it is still kept up to date for
search and the menus), the filters still apply, and a game whose file is
missing is skipped (`Config.Custom`) instead of rebuilding the full list. A
`/tmp/.SAM_List/<core>_gamelist.txt` (category include) and GOAT mode win over
it. The full `<core>_gamelist.txt` is a cache: hand edits to it are lost on the
next rebuild.

### `.<core>_gamelist.src`

Hidden, beside each list. Head: the source folders that existed at build time,
one per line. Then a line `--`. Then one stamp per line:
`<mtime in ns> <size in bytes> <path>`, sorted. See
[architecture.md](architecture.md#change-detection-for-game-lists). A list without
a matching `.src` is rescanned once (lists from the old samindex have none).

Temporary files `.<core>_gamelist.txt.tmp-*` older than 10 minutes are cleaned up
by the next `samd index`.

## Filter lists

| File | Line format | Match |
|---|---|---|
| `<core>_excludelist.txt` | a game path (or name for Amiga). Appended by *Ignore* | exact path, or same file name without folder and extension |
| `<core>_blacklist.txt` | a file name without folder and extension. Shipped; Update SAM replaces it | same file name without extension. Skipped if it would empty the list |
| `<core>_blacklist_custom.txt` | same format. Yours: the static screen check appends, you can edit it; updates never touch it | read together with `<core>_blacklist.txt` |
| `.excludetags` | a category name switched off in *Game categories* (`Hack`, `Beta`, `Prototype`, `Demo`, `Unlicensed`, `Bootleg`, `Homebrew`, `Translations`, `USA`, `Japan`, `Europe`; any case) | samd matches the category in `( )` / `[ ]` tags, GoodTools codes and folder names (`lists/category.go`). Unknown names are skipped |
| `<core>_gamelist_exclude.txt` | a full path. Written by menus before December 2026; the menu now deletes them | exact path, read only when `.excludetags` does not exist |
| `SAM_Rated/<core>_rated.txt` | a title fragment (ESRB all-ages) | `rating=kids`: path contains the line; one file per title (name before ` (`) |
| `SAM_Rated/<core>_mature.txt` | a title fragment | `rating=mature`: file name contains it, ignoring case |

## Mode lists

### `sam_goat_list.txt`

Sections by core, then one title fragment per line. The first game in that
core's full list whose path contains the fragment (ignoring case) is used.

```
[NEOGEO]
garou
kof98
[NES]
Legend of Zelda
```

### `SAM_Seasonal/<core>_<season>.txt`

The seasonal modes' lists (`mode=halloween`, `mode=christmas`), in the best-of lists'
format below and played the same way (samd's `bestofLists`, kind = the season; the ini's
`sam_season` underneath `mode=`). Hand-picked in `tools/seasonal_lists/<season>/<core>.txt`
and written here, with `index.txt`, by `tools/seasonal_lists/build_seasonal_lists.py`
(`--dats` checks the titles against No-Intro / Redump). `<core>_<season>_custom.txt`
beside it, the user's own, wins. A line starting with `~` is an extra (the Christmas
lists' wintry games): each refill of a system's shuffle list takes about one in three of
them (`bestofLists.extraShare`), all of them if the list has nothing else.

### `SAM_Bestof/<core>_bestof.txt`

Best of mode's lists, one per core, best first; `index.txt` names them for Update SAM.
Generated by `tools/bestof_lists/build_bestof_lists.py` (its README). `#` starts a
comment. Each line is an exact title, the file name before ` (` or ` [`; ` | `
separates other names of one game (a Neo Geo romset, a Redump name). samd compares
titles by `modes.TitleKey`: case, punctuation, `&` / `and` and an article No-Intro
moved to the end (`Legend of Zelda, The`) don't matter. `<core>_bestof_custom.txt`
beside it, the user's own, wins; updates never touch it.

```
Super Metroid
Legend of Zelda, The - A Link to the Past
Garou - Mark of the Wolves | garou
```

### `m82_list.txt`

One NES title fragment per line, in kiosk order (12 slots on a real M82). Each
takes the first NES game whose path contains it (case-sensitive). The kiosk's
menu ROM is the first NES game whose name contains `m82 game` (any case).

### Arcade orientation

`arcade_orientation.txt` (shipped) and `arcade_orientation_local.txt` (samd's
cache). Lines starting with `#` are comments. Otherwise `<C> <file name>.mra`:
`H` horizontal, `V` vertical, `-` no `<rotation>` tag (local list only). Matched
on the file name, ignoring case.

```
H 1942 (Revision B).mra
V Galaga (Namco rev. B).mra
```

### Commercials: `<core>_tvc.txt` / `tvc/<core>_tvc.json`

A JSON object: commercial file name to the game title it advertises. Keys are
matched without their extension, ignoring case, with "TV Commercial" read as
"TVC" (the `... TVC.avi` names match the MP4 collection's `... TV Commercial.mp4`
files). The title is matched against the core's game list (contains, ignoring
case, `:` treated as `-`); `\|` separates other titles, the first that finds a
game wins.

```json
{
  "Dr.Mario \"He's Got The Cure!\" NES.avi": "Dr. Mario"
}
```

`SAM_Gamelists/<core>_tvc.txt` (installed by the updater; 23 systems including
`3do`, `arcade`, `atari2600`, `atari5200`, `atari7800`, `cdi`, and `jaguar`)
wins over `.MiSTer_SAM/tvc/<core>_tvc.json`. `*_tvc_vcd.json` files are the old
engine's.

## Controller maps: `sam_controllers.json`

In `.MiSTer_SAM/`. `sam_controllers.custom.json`, if present, is used instead
(made by hand; the old gamepad setup menu created it). A pad defined in
MiSTer's menu takes Start and Next from that definition (Start, Select) over
the shipped file; the custom file wins over both. Keyed by the pad's
`vendor_product` id (lowercase hex, as `samd joy id` prints), plus `default`:

```json
{
  "054c_05c4": {
    "name": "Sony DualShock 4",
    "button": { "start": 9, "next": 8 },
    "axis": { "next": { "code": 5, "value": 32767 } }
  },
  "default": { "name": "Generic Controller", "button": { "start": 9, "next": 8 }, "axis": {} }
}
```

Axis entries may also be a bare number (`"next": 5`: any movement of axis 5).
Without a `default` entry, start 9 / next 8 is assumed.

An optional `"prev"` (button or axis, like `next`) goes back to the previous
game. No pad has one by default, since any unmapped button stops SAM; add it to
`sam_controllers.custom.json`, e.g. `"button": { "start": 9, "next": 8, "prev": 4 }`.

## Session overrides in `/tmp`

| File | Written by | Content |
|---|---|---|
| `/tmp/.SAM_List/corelist.single` | `MiSTer_SAM_on.sh <core>`, *Only play one core* | one core |
| `/tmp/.SAM_List/corelist` | category include | one core per line |
| `/tmp/.SAM_List/<core>_gamelist.txt` | category include | replaces the core's full list this session |
| `/tmp/.SAM_tmp/gameroulette.ini` | Game Roulette | ini lines laid over `MiSTer_SAM.ini`, e.g. `gametimer=300`, `mute=no`, `listenjoy=No` |

`corelist.single` wins over `corelist`; both win over the ini's `corelist`.

## Runtime state for other tools

### `/tmp/SAM_state`

Replaced atomically. While playing:

```
active=yes
mode=normal            normal, roulette, goat, bestof, favorites, halloween, christmas, m82
timer=180
start_time=1733650000
owner_pid=1234         samd's pid; with owner_start, tells a live samd from a stale file
owner_start=5678       samd's start time in clock ticks after boot
game=Super Mario Bros. (World)
rom_path=/media/fat/games/NES/Super Mario Bros. (World).nes
core=nes
setname=NES            tty2oled picture / MRA setname
game_kept=no
playing=game           game, commercial or video
system=Nintendo Entertainment System   the core's pretty name
```

While a SAM video plays (a TV commercial, or another video):

```
active=yes
mode=normal
timer=16               the video's length in s; 0 when it can't be read (then no end_time)
start_time=1733650000
owner_pid=1234
owner_start=5678
game=Mario Party 3 Rest in Pieces     the title, from the file name
rom_path=/tmp/.SAM_tmp/SAMvideos/N64-Mario Party 3 Rest in Pieces.mp4
core=n64               the system it advertises (commercial lists); empty when unknown
setname=
game_kept=no
playing=commercial     commercial (in the commercial lists, or the name says so) or video
system=Nintendo N64    the core's pretty name, else the file name's prefix ("N64"); may be empty
length=16              as timer
ad_game=Mario Party 3  the game it advertises, from the commercial lists; may be empty
end_time=1733650016    start_time + length
```

The length is read from the file's header (MP4 `mvhd`, AVI `avih`); `.mkv` has none.
The `status` socket command gives the same: `playing`, `length`, `ad_game`, and
`remaining` counted from the length.

After a session: `active=no`, `mode=normal`, the last game, and `game_kept=yes`
if the user kept playing it.

### Other files

| File | Format |
|---|---|
| `/tmp/SAM_Game.txt` | `Name (core)` |
| `/tmp/SAM_Games.log` | `HH:MM:SS - core - path` per launch |
| `/tmp/ACTIVEGAME` | the path (or Amiga title) playing; emptied when SAM stops unless the game was kept |
| `/tmp/SAM_Game.mgl` | the MGL sent to Main (previous one in `SAM_game.previous.mgl`) |
| `/tmp/.SAM_tmp/SAM_*_Activity` | the last input's text; emptied after it is read. The file's mtime is the idle clock |
| `/tmp/.SAM_tmp/volume-restore` | `path=<file>` and `byte=<hex>`: what to put back |
| `/tmp/.SAM_played_videos.json` | `{"names": [...]}` JSON list of played commercial file names (newest last, max 2,000) used by `norepeat` across sessions and restarts |

## The MGL SAM writes

For ROM cores (byte-identical to main's):

```xml
<mistergamedescription>
    <rbf>_Console/NES</rbf>
    <file delay="2" type="f" index="0" path="../../../../../media/fat/games/NES/Mario.nes"/>
</mistergamedescription>
```

`<setname>` is added for cores that need one; the path is XML-escaped;
SuperGrafx (`.sgx`) uses index 1 on the TurboGrafx core.

## The ini

See [settings.md](settings.md). It is also sourced by bash, so keep values
quoted and lines simple.
