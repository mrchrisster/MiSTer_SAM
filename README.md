# MiSTer Super Attract Mode — modular test branch

SAM selects and launches games while MiSTer is idle. This `test` branch contains the modular refactor: normal mode prepares two eligible selections while the current game runs, so Next consumes a ready selection. One foreground session owns launches and at most one background preparation worker. Optional features load only when their existing INI switches enable them.

The [coordinator architecture](docs/ARCHITECTURE.md) now separates input lifecycle
decisions, local command routing and foreground session ownership. CLI, menu and
MCP commands share a gateway. The test branch now uses a Python session owner
with one persistent Bash adapter for existing selection, launch and cleanup.
Normal, roulette, M82 and commercial modes share that owner. See
[the session engine](docs/SESSION_ENGINE.md) for its protocol and rollback.

For the baseline core/ROM/input/filter audit and proposed module
contracts, see the [SAM functionality overview](docs/SAM_FUNCTIONAL_OVERVIEW.md).
It distinguishes current behavior from the proposed shared-engine design.
The [session-engine research](docs/SESSION_ENGINE_RESEARCH_2026-10-11.md) records
the isolated prototype, native measurements and implementation gates.

The HID keyboard and mouse readers and repeated joystick startup snapshots are retained. MCP resolves supported saved MiSTer controller definitions automatically, then controllerdb, then generic activity. Owner validation, startup cancellation and cleanup prevent stopped sessions from surviving or starting late. There is no Unix socket or additional control daemon. `partun` has been removed; archive discovery uses the bundled Python `samindex` and pinned catalog in one scan.

## Installation and update

MiSTer needs Bash, Python 3.9 or newer, tmux, flock, timeout and its usual SAM tools. These utilities are present on the tested MiSTer. The release includes the standard-library Python scanner and controller assets. Regular GitHub archives exclude the optional mplayer binary and obsolete partun. Existing mplayer installations are retained; video mode downloads it separately when missing. Normal SAM does not need mplayer.

For an online installation, run through SSH:

```sh
curl -fL https://raw.githubusercontent.com/mrchrisster/MiSTer_SAM/test/MiSTer_SAM_install.py -o /tmp/MiSTer_SAM_install.py
python3 /tmp/MiSTer_SAM_install.py --download --branch test
/media/fat/Scripts/MiSTer_SAM_on.sh
```

The installer validates the complete release before changing installed files. It backs up only the existing `MiSTer_SAM.ini` under `/media/fat/Scripts/.SAM_refactor_backups/install-*/MiSTer_SAM.ini`, then stops active SAM/MCP sessions for the update. It preserves the user INI, custom controller mappings, plug-ins and ignore lists. Unchanged payload files are not rewritten; changed payload files are staged before replacement. It records `branch="test"` as the installed release channel. An existing MCP is restarted; SAM starts again through its normal idle or Start path. First installations have no existing INI to back up. Caches, generated lists, binaries and historical backups are not copied into a new backup.

Online updates run the installer included in the downloaded release, using that staged source without a second download. When updating from an older installer that lacks this handoff, that one update still follows its old backup behavior; subsequent updates use the new installer.

Updates show download, validation, installation and finishing stages, including
received size/time, the INI backup path and changed/unchanged file counts. TTYs
get a compact animated indicator; redirected output stays plain. Network, TLS,
validation and installation errors produce concise guidance instead of Python
tracebacks. Certificate errors show the device's UTC time and keep verification
enabled. Failed downloads/validation leave installed files and running sessions
alone; partial installation failures are reported as incomplete.

To update an installed modular release:

```sh
/media/fat/Scripts/MiSTer_SAM_on.sh update
```

Offline: download this branch's ZIP, extract it, copy the extracted folder to MiSTer, and run `python3 MiSTer_SAM_install.py` from that folder. The installer uses the bundled files. Copying only `MiSTer_SAM_on.sh` still bootstraps the full release when its modules are missing; Internet access is required for that path.

## Watching SAM over SSH

Over SSH, use the full path until you set up the short `m` command:

```sh
/media/fat/Scripts/MiSTer_SAM_on.sh monitor        # watch a running SAM
/media/fat/Scripts/MiSTer_SAM_on.sh startmonitor   # start SAM and watch it
/media/fat/Scripts/MiSTer_SAM_on.sh sshconfig      # add the m shortcut
```

`sshconfig` adds `m` to `~/.bash_profile`. Open a new SSH session (or run
`source ~/.bash_profile`) and `m monitor`, `m start` and `m menu` work. SAM's own
messages show the full path until the shortcut is set up.

The main menu's **Start + Monitor (SSH)** entry does the same from `m menu` or the
Scripts menu: it attaches to the running session, or starts SAM first when idle.
Press Q to detach; SAM keeps running.

## Configuration and lists

Edit `/media/fat/Scripts/MiSTer_SAM.ini` or use the existing configuration menu. There is no user-facing module-list setting. Artwork and Monitor are optional and disabled in the distribution defaults.

Lists are accessible under `/media/fat/SAM/`:

| Folder | Contents |
| --- | --- |
| Gamelists | Generated core lists, M82 slots and curated attract lists |
| Rated | Age/rating lists |
| Blacklists | Shipped exclusions |
| Ignore | User exclusions; updates preserve these |

Legacy custom ignore and M82 lists migrate into these folders during installation. Remove an exclusion's line to undo it. Cached candidates are checked against current exclusions at launch.

Core eligibility is shared across normal, M82 and video selection. Enabled modules register core rules; all must approve a system, including explicit single-core requests and Previous. Empty allowed lists stop with an explanation. Temporary exclusions preserve the configured list. Timer and input settings refresh live; selection filters and mode/module changes apply at the next game boundary through the validated session handoff. See [core-rule API](docs/MODULE_API.md#core-rules) to add a module's restrictions without editing the shared picker.

Smart category presets include pinball, horizontal/vertical arcade, shoot 'em ups,
fighting, puzzle and racing. Save a choice permanently or keep it until reboot.
Genre folders provide membership when available; conservative exact-title lists
provide a fallback. A missing match never enables unrestricted selection. See
[category presets](docs/CATEGORY_PRESETS.md) and [Kids whitelists](docs/KIDS_WHITELISTS.md).

A confirmed empty eligible catalogue suspends automatic starts with a clear
error. Changed configuration/catalogue metadata or an explicit start allows a
fresh attempt; it does not repeatedly scan and relaunch an empty selection.

Normal mode starts with a small eligible arcade batch on a cold installation when arcade is configured and permitted. It builds the remaining catalogs in the background. Enabled cores, mode and filters are respected. Repeated Next presses during loading coalesce into one pending skip.

## Commands and integrations

Commands live in `/media/fat/Scripts/`; after `sshconfig`, `m` replaces `MiSTer_SAM_on.sh`.

```sh
MiSTer_SAM_on.sh start             # configured cores/mode
MiSTer_SAM_on.sh start snes        # one system
MiSTer_SAM_on.sh next
MiSTer_SAM_on.sh previous
MiSTer_SAM_on.sh stop
MiSTer_SAM_on.sh exit_to_game
MiSTer_SAM_on.sh status
MiSTer_SAM_on.sh monitor           # SAM output and game controls
MiSTer_SAM_on.sh startmonitor      # start SAM, then monitor it
MiSTer_SAM_on.sh mcp_monitor       # physical input diagnostics and toggles
MiSTer_SAM_on.sh diagnostics       # retained exits, failures and recent decisions
MiSTer_SAM_on.sh control pause
MiSTer_SAM_on.sh control resume
MiSTer_SAM_on.sh control ignore
```

The local `control` API accepts only supported actions, validates selection and process ownership, waits for acceptance and deduplicates supplied request IDs. It is suitable for Monitor and Zaparoo integrations without a new daemon. See [CONTROL_API.md](docs/CONTROL_API.md). The optional [Monitor adapter](adapters/monitor/README.md) preserves existing HTTP routes and publishes fresh SAM status/timestamps even on unchanged snapshots; SAM installation does not modify Monitor or Android.

Both monitor views show their hotkeys in a persistent bottom help bar. Q detaches
the current view while SAM/MCP keep running. SAM uses N/P for next/previous, M for
mute and Y for M82 play. MCP uses K/J/M to toggle keyboard/joystick/mouse detection,
D for debug, R to restore current INI settings and H/? for help. MCP toggles are
temporary and do not rewrite the INI. S opens tmux history; q leaves
history, and another q detaches from the ordinary view.

Debug reports observed physical joystick presses with Linux/js codes, MiSTer and
controller-DB labels, mapping source and action. Software virtual devices are
excluded. Snapshot sampling can miss very short taps; raw keyboard reports are
not claimed to be decoded key names. See [MCP input details](docs/MCP_INPUT.md).

## Optional modes

M82 retains BIOS/game order and phase-aware input. A game starts as a demo; first input activates `m82_game_timer`, and later input does not restart that timer. Next skips the BIOS interlude between games. Customize `/media/fat/SAM/Gamelists/m82_list.txt`.

Explicit single-core commands such as `m amiga` announce startup and report the
first launch or failure in the calling terminal. They retain all configured
filters, including `Artwork_only`; title-based Amiga and custom-MGL systems
currently report an unsupported-artwork-catalog error when that setting is on.
Long preparation prints progress; after 180 seconds the command returns with a
message to follow `m monitor`, while SAM continues preparing. Normal automatic
starts remain asynchronous.

The installer seeds missing virtual-keyboard input maps, including the separate
FDS profile selected by its catalog MGL, and preserves existing mappings. Delayed
BIOS-skip sequences start after launch and are cancelled on Next or Stop.

Commercial mode retains CD-i CHD and mplayer playback. `samvideo_tvc="yes"` selects a commercial and then its mapped game; `samvideo_tvc_cdi="yes"` selects CHD/CD-i playback. Display overrides are temporary bind mounts. `mute="Yes"` also mutes commercials; use `mute="No"` for sound.

M82 and commercial mode automatically disable artwork-only filtering for their
session; the saved `Artwork_only` preference is preserved for ordinary SAM.
M82/video retain their specialized transition loops inside modules; the prepared
queue applies to normal mode. Android controls are advertised only for supported
normal/roulette states. Physical joystick, CRT and AVI playback still need broader
hardware testing.

Diagnostics retain a bounded history in RAM across subsequent runs in the same
boot. `m diagnostics` shows the latest exit, latest failure, and recent lifecycle
and input decisions with timestamps and owner IDs. A successful later run does
not erase the last failure. `samdebuglog="Yes"` enables additional bounded SAM
debug history; view it with `m diagnostics --verbose`.

`m diagnostics --preview` shows the filtered log that would be shared.
`m diagnostics --upload` uploads it to the free 0x0.st service and prints a link.
Uploads occur only when requested; anyone with the link can read the log. Full
INI contents are omitted and mounted storage paths/credential-like values are
filtered. A longer random link and one-week expiry are requested. A custom
multipart upload endpoint can be passed after `--upload`. All local history is
lost at reboot; collect it while the problem is still observable.

Artwork-only normal mode uses small catalogs and downloads/validates selected covers during preparation. It does not need complete local artwork packs; uncached images require Internet access and download failures are reported explicitly.

The main menu prioritizes Start, Stop, Next, Keep playing and Exclude. Game modes,
games/filters, and everyday settings are grouped below those actions. Controller
actions inherit MiSTer global definitions; no separate SAM mapping is needed.

## Development and validation

[MODULE_API.md](docs/MODULE_API.md) describes plug-in hooks and services. Add a manifest and module with its own enable switch; no edits to the main entry are needed. [MCP_INPUT.md](docs/MCP_INPUT.md) covers lifecycle, input-access constraints and mapping/debug behavior. [CHANGELOG.md](docs/CHANGELOG.md) records recent changes and validation limits. [LIVE_MODE_TESTS.md](docs/LIVE_MODE_TESTS.md) records actual M82 and commercial checks and their limits.

Run on Linux/MiSTer:

```sh
python3 -m unittest discover -s tests -p 'test_*.py' -v
```

Tests isolate their game lists, state, configuration and control files. Hardware effects are replaced in fixtures; the separate `live_*.py` scripts operate a real MiSTer and require intentional use.

To restore settings, copy a selected saved `MiSTer_SAM.ini` back to `/media/fat/Scripts/MiSTer_SAM.ini` and restart SAM. New update backups contain configuration only; reverting scripts requires reinstalling the desired release. Existing full `before.tar` backups remain untouched and can still be restored through ordinary copies from a temporary extraction directory; do not restore tar ownership directly onto FAT.

## Credits

Original concept and implementation: mrchrisster. Script layout and watchdog functionality: Mellified. tty2oled: Paradox. Indexing and input tools: wizzomafizzo. Thanks to the SAM contributors and testers.
