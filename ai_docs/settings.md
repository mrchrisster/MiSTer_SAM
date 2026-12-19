# MiSTer_SAM.ini reference

`/media/fat/Scripts/MiSTer_SAM.ini` is a bash file of `key="value"` lines. samd
reads it with its own parser (`samd/internal/ini`): plain assignments only, later
lines win, comments start with `#` or `;`, quotes are optional, and yes / no
values are case-insensitive (`yes`, `y`, `true`, `1`, `on` and `no`, `n`, `false`, `0`, `off`; anything else means the default). Lists
(`corelist`, `mgls_dirs`) are comma separated; `exclude=( a b c )` is a bash
array.

**When changes apply.** samd reads the ini fresh at every session start. Every
change made through the menu also sends `samd reload`: a running SAM finishes
the current game and continues with the new settings (no trip to the menu), and
the idle watcher restarts if `samtimeout`, `menuonly`, `listenmouse` or `ignore_input_devices` changed.
After editing the ini by hand, run `samd reload` (or just stop and start SAM).

**Who reads a key.** "samd" means the Go engine uses it. "menu" / "updater" means
`MiSTer_SAM_on.sh` uses it. "bash" marks keys only the removed bash engine read:
they are ignored now.

The shipped ini (`MiSTer_SAM.ini`, identical to `.MiSTer_SAM/MiSTer_SAM.default.ini`;
CI checks this) sets the values in the *Shipped* column. *If missing* is what
samd assumes when a key is absent.

## Engine and mode

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `mode` | `normal` | old switches | samd, menu | `normal`, `goat`, `bestof`, `favorites`, `halloween`, `christmas`, `m82`, `video` or `commercials`: the only switch for these modes. Empty or missing (an ini from before `mode=`): the old switches decide; samd's first start, and Update SAM before it merges the new ini, fill it in from them, after backing the ini up to `MiSTer_SAM.ini.before-mode` |
| `bestof_noattract` | `No` | no | samd, menu | Best of only. `Yes`: the blacklists don't filter the best-of lists and the static screen check is off. The menu asks when Best of is switched on |
| `branch` | `main` | main | updater | Branch updates come from: `main`, `test`, or another (`sam-rewrite-2027` to try this branch) |

## When SAM starts and how long it shows a game

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `samtimeout` | `60` | 60 | samd | Seconds without input before SAM starts. The current core (or menu) must also have been loaded for over a minute |
| `autoplay` | `""` | not recorded | bash | The user's autoplay choice, set by Enable (`Yes`) and Disable (`No`). The menu, samd's start and Update SAM put SAM's `user-startup.sh` line back when it is `Yes` and the line is gone (another program rewrote the file), take it out for `No` (the user's choice wins over a line left there), and with nothing recorded and no line the menu asks once. The line itself is what starts SAM at boot |
| `menuonly` | `Yes` | yes | samd | Start only while the MiSTer menu shows. `No`: also from a core left alone |
| `gametimer` | `180` | 120 | samd | Seconds per game |
| `roulettetimer` | `500` | | menu | The "Custom" time in Game Roulette, in seconds |
| `playcurrentgame` | `No` | no | samd | `Yes`: any input (not only Start) keeps the game instead of loading the menu |
| `ignore_when_skip` | `no` | no | samd | `Yes`: the Next button also adds the skipped game to the core's ignore list |

## Input

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `listenjoy` | `Yes` | yes | samd | Gamepads stop / control SAM. (Zaparoo taps always count) |
| `listenkeyboard` | `Yes` | yes | samd | Keyboards (and MiSTer Remote key presses) stop SAM |
| `listenmouse` | `Yes` | yes | samd | Mouse movement stops SAM; also whether the idle watcher reads `/dev/input/mice` |
| `ignore_input_devices` | (empty) | yes | samd | USB `vendor_product` IDs (comma/space separated, `:` accepted) the watcher never reads: no pad, keyboard hidraw or mouse reader. GUN4IR guns (2341:8042-8049, or "GUN4IR" in the name) are always skipped. When a skipped device is a mouse the watcher reads each other mouse's `/dev/input/mouseN` instead of `/dev/input/mice`. Menu: Controls > Ignore input devices (`samd devices`) |

Gamepad Start / Next buttons are not ini keys: they are in
`sam_controllers.json` / `sam_controllers.custom.json` ([file-formats.md](file-formats.md)).

## Which games

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `corelist` | every core | | samd | Comma-separated cores SAM picks from (names in [user-guide.md](user-guide.md#choosing-cores-and-filtering-games)). Unknown names are skipped with a log line |
| `coreweight` | `No` | no | samd | Pick cores weighted by their number of games instead of round robin |
| `norepeat` | `Yes` | yes | samd | No game repeats until the core's shuffle list is used up. In commercials mode, also remembers played commercials in `/tmp/.SAM_played_videos.json` (up to 2,000) and skips exhausted systems until all matching commercials have played once |
| `dupe_mode` | `normal` | normal | samd | `normal`: one file per file name. `strict`: also drop hacks, betas, prototypes; one file per title |
| `rating` | `no` | no | samd | `kids` (ESRB all-ages lists) or `mature`. Limits the corelist to cores with a list in `SAM_Rated/`; Amiga is never rated |
| `kids_safe` | `no` | no | samd | Deprecated: `yes` means `rating=kids`. The menu clears it when you set `rating` |
| `disable_blacklist` | `No` | no | samd | `Yes`: ignore `<core>_blacklist.txt` and `<core>_blacklist_custom.txt` |
| `arcadeorient` | `""` | | samd | `horizontal` or `vertical`: arcade only. Uses `arcade_orientation.txt` (+ `_local.txt`), then folder names |
| `<core>pathfilter` | `""` | | samd | Keep only games whose path contains this text (case-sensitive), e.g. `nespathfilter="(Japan)"`. A trailing `/` is ignored |
| `exclude` | `( readme unsupported bios )` | | samd | Drop paths containing any of these whole words, any case |
| `amigaselect` | `All` | all | samd | AmigaVision / MegaAGS content: `All`, `Games` or `Demos` |
| `mgls_dirs` | `""` | | samd | Comma-separated folders of `.mgl` files (and `.mra` files or links to them) for the `mgls` core |
| `favorites_dir` | `""` | `/media/fat/_@Favorites` | samd | Favorites mode's folders, comma separated: played as the `mgls` core instead of the corelist and `mgls_dirs` |
| `useneogeotitles` | | yes | samd | Show Neo Geo games by their English title instead of the set name (romsets: the `altname` in `romsets.xml`) |
| `neogeoromsets` | `Yes` | yes | samd | Neo Geo only: also play MAME-style romset zips (`mslug.zip`) and Darksoft folders named after a game in the core's `romsets.xml` (the nearest one in the folder or above, else `games/NEOGEO/romsets.xml`). BIOS and other zips are never games. Changing it rebuilds the Neo Geo list |

## Launching

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `skipmessage` | `Yes` | yes | samd | Press keys after load to skip BIOS / warning screens on cores that need it (FDS, Saturn, Intellivision, ...) |
| `skiptime` | `10` | 10 | samd | Seconds after load before those key presses (ao486 always uses it; CD32 uses 10) |
| `disablebootrom` | `Yes` | yes | samd | Hide `Bootrom` and the boot ROMs that start a game (NES `boot1`/`boot2.rom`, Game Boy `boot2.rom`; BIOSes and the NES palette `boot3.rom` stay) on the SD card, USB drives (usb0-5) and the network share (where Main looks) for the session (RAM binds, nothing written) so a boot game doesn't flash before SAM's |
| `<core>pathrbf`, `pathrbf_<core>` | (empty) | core default | samd | Override the folder under `/media/fat` where a core's RBF lives (e.g. `snespathrbf="_Console"` or `_Console/Alt`) |
| `<core>rbf`, `rbf_<core>` | (empty) | core default | samd | Override a core's RBF base name (without `.rbf` or date suffix, e.g. `snesrbf="SNES_20250101"` or `saturnrbf="Saturn"`), also updating the core's launch/mute target name |

## Sound

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `mute` | `Yes` | no | samd | `Yes` / `global`: global mute. `Core`: mute each core's own volume. `No`: sound on. Music forces `Core`; Game Roulette sets `No` |
| `unmute_on_boot` | `Yes` | | bash | samd always repairs a leftover mute when it starts, so it ignores this |

## Special modes

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `sam_goat_list`, `m82` | (removed) | no | samd | Old switches for GOAT and M82, read only to fill in an empty `mode=`. Update SAM drops them from the ini |
| `m82_game_timer` | `180` | 180 | samd | Seconds a player gets on an M82 game after pressing a button |
| `m82_muted` | `no` | no | samd | M82 silent until a button is pressed |

## SAM video

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `samvideo`, `samvideo_tvc` | (removed) | no | samd | Old switches for video and commercials, read only to fill in an empty `mode=`. Update SAM drops them from the ini |
| `samvideo_freq` | `alternate` | alternate | samd | `alternate`, `core` or `only` |
| `samvideo_source` | `archive` | archive | samd | `archive` or `local`. Anything else (`youtube`) falls back to archive.org with a log line |
| `samvideo_path` | `/media/fat/video` | /media/fat/video | samd | Local videos, where `keep_local_copy` saves downloads, and checked read-only for already-saved commercials before downloading to `/tmp` |
| `keep_local_copy` | `no` | no | samd | Save archive.org downloads to `samvideo_path` instead of `/tmp` (no download leaves under 1 GB free; nothing is deleted) |
| `samvideo_output`, `samvideo_displaywait`, `download_manager`, `sv_aspectfix_vmode`, `sv_inimod`, `sv_inibackup`, `samvideo_crtmode640`, `samvideo_crtmode320`, `sv_archive_hdmilist`, `sv_archive_crtlist`, `sv_youtube_hdmilist`, `sv_youtube_crtlist` | (removed) | | | mplayer-era settings, gone from the shipped ini (Update SAM drops them). The H264 core handles HDMI and CRT itself |

## Static screen detection (samd only)

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `static_skip` | `Yes` | yes | samd | Skip a game whose picture doesn't change for 60 s after a per-core boot grace (10-60 s), and add it to `<core>_blacklist_custom.txt` |
| `static_timeout` | `60` | 60 | samd | Advanced: seconds of unchanged picture before the skip (at least 45) |
| `static_blacklist` | `Yes` | yes | samd | Advanced: add such games to `<core>_blacklist_custom.txt` |

## Add-ons

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `music` | `No` | no | samd, menu | Music: samd plays `/media/fat/music` itself. Drops n64 and psx from the corelist, mutes games per core (`mute` ignored). The older `bgm` is read when `music` is absent |
| `music_playlist` | empty | yes | samd, menu | Empty: the music folder's own files (its subfolders when it has none), or bgm.ini's playlist; `all` (no .pls); a subfolder's name; or one file (`80s.pls`) |
| `music_loop` | empty | yes | samd, menu | `Yes`: one random track over and over; `No`: shuffle. Empty: bgm.ini's playback |
| `ttyenable` | `No` | no | samd | Start the tty2oled helper and send it each game |
| `ttyname_cleanup` | `no` | no | samd | Drop a trailing `(...)` from names on the display |
| `ttyupdate_pause` | | 10 | samd | Passed to the helper |
| `ttysystemini`, `ttyuserini`, `ttycoresleep`, `ttycoreshow`, `ttydisplayswitch`, `ttybig`, `ttyscroll_speed`, `ttydevice` | | | tty2oled helper | Read by `MiSTer_SAM_tty2oled` itself |

## Game list building

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `check_for_new_games`, `checkzipsondisk`, `force_zip_scan`, `update_gamelists_during_play` | `No` | | bash | The old engine's rescan options. samd checks folder stamps every time it uses a list, so it needs none of them ([architecture.md](architecture.md#change-detection-for-game-lists)) |

## Debugging

| Key | Shipped | If missing | Read by | Meaning |
|---|---|---|---|---|
| `samdebug` | `No` | no | bash, controller | Debug output of the bash script. (The SAM controller always opens on its own view; `d` shows the full log.) samd always logs to `/tmp/samd.log` |
| `samdebuglog` | `No` | | bash | Write the bash script's debug output to `/tmp/samdebug.log` |
| `samquiet` | | yes | samd | Only for `samd watch` run on its own: `No` makes it log |

## Overlays that are not in the ini

- `/tmp/.SAM_tmp/gameroulette.ini`: written by the Game Roulette menu, read on
  top of the ini for one session (`gametimer`, `mute=no`, `listen*=No`), then
  deleted. While it exists the session's mode is `roulette`.
- `/tmp/.SAM_List/corelist.single` (one core until reboot) and
  `/tmp/.SAM_List/corelist` + `<core>_gamelist.txt` (category include):
  replace the corelist and lists for the session. See [file-formats.md](file-formats.md).
