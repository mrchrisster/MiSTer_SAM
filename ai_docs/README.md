# SAM rewrite 2027: documentation

These pages describe the `sam-rewrite-2027` branch of MiSTer Super Attract Mode
(SAM): the Go engine **samd**, the bash menu and installer that sit on top of it,
and the files they share. They were written from the code on the branch
(December 2026). Where the code and these pages disagree, the code wins; please
fix the page.

**Users:** start with the illustrated manual in [docs/manual](../docs/manual/README.md).
The pages here are the engineering reference behind it.

| Page | For | What it covers |
|---|---|---|
| [user-guide.md](user-guide.md) | Users | Install, first run, the menu, game modes, SAM video and commercials, filters, controls, the SAM controller, SSH commands |
| [settings.md](settings.md) | Users | Every `MiSTer_SAM.ini` key: what it does, its default, whether samd reads it |
| [troubleshooting.md](troubleshooting.md) | Users | Symptoms, causes, where to look (logs, state files), how to reset |
| [architecture.md](architecture.md) | Developers | Processes, boot and startup, the session lifecycle, the command socket, mute and boot ROM handling, change detection, the bash bridge |
| [go-packages.md](go-packages.md) | Developers | Each package under `samd/internal/` and `samd/cmd/samd/` |
| [file-formats.md](file-formats.md) | Developers | Game lists and their stamps, filter lists, orientation lists, commercial lists, controller maps, runtime files in `/tmp` |
| [development.md](development.md) | Developers | Building, tests, CI, the bridge test, testing on a MiSTer, shipping a new samd |
| [m82.md](m82.md) | Developers | M82 mode as the bash SAM ran it (list, order, timers, buttons, mute) and how samd matches it |

## In one paragraph

SAM is a screen saver for the MiSTer: when the MiSTer sits idle, it loads random
games and shows their attract modes, one after another, until someone touches a
controller. On this branch the attract loop, the idle watcher, input reading,
muting, game list building, SAM video and the add-on hooks run in one static
ARM binary, `samd` (`/media/fat/Scripts/.MiSTer_SAM/samd`). The familiar
`MiSTer_SAM_on.sh` is still the entry point: it installs and updates SAM, shows
the dialog menu, and hands every session command (`start`, `stop`, `next`, ...)
to samd over a Unix socket. samd is the only engine: the old bash engine, its MCP
watcher and the Python input readers were removed.

## Where things live in the repository

```
MiSTer_SAM_on.sh                 entry point: installer, updater, menu loader, bridge to samd
MiSTer_SAM.ini                   the ini a fresh install downloads (must equal the default ini)
.MiSTer_SAM/
  samd                           the engine (ARMv7, static), rebuilt by "samd: rebuild" commits
  MiSTer_SAM_menu.sh             the dialog menu (sourced by MiSTer_SAM_on.sh)
  MiSTer_SAM_init                boot hook called from linux/user-startup.sh
  MiSTer_SAM.default.ini         the ini Reset uses
  MiSTer_SAM_tty2oled            tty2oled helper, started by samd when ttyenable=yes
  sam_controllers.json           gamepad maps (Start / Next buttons) by USB id
  SAM_Gamelists/                 shipped lists: blacklists, GOAT, M82, arcade orientation, commercials
  SAM_Rated/                     ESRB lists for the kids / mature rating filter
  SAM_Bestof/                    Best of mode's per-core lists (tools/bestof_lists builds them)
  tvc/                           commercial lists (JSON)
  mbc                            key presser used to skip BIOS screens
samd/                            Go source of the engine (module github.com/mrchrisster/MiSTer_SAM/samd)
  cmd/samd/                      main, the SAM controller (TUI), device checks
  internal/...                   one package per job (see go-packages.md)
  test/bridge.sh                 MiSTer_SAM_on.sh + samd in a fake /media/fat (CI)
  PROGRESS.md                    the rewrite's running to-do and findings
.github/workflows/samd.yml       CI: format, vet, tests, bridge test, ARM build
```

## Where things live in the repository

```
MiSTer_SAM_on.sh                 entry point: installer, updater, menu loader, bridge to samd
MiSTer_SAM.ini                   the ini a fresh install downloads (must equal the default ini)
.MiSTer_SAM/
  samd                           the engine (ARMv7, static), rebuilt by "samd: rebuild" commits
  MiSTer_SAM_menu.sh             the dialog menu (sourced by MiSTer_SAM_on.sh)
  MiSTer_SAM_init                boot hook called from linux/user-startup.sh
  MiSTer_SAM.default.ini         the ini Reset uses
  MiSTer_SAM_tty2oled            tty2oled helper, started by samd when ttyenable=yes
  sam_controllers.json           gamepad maps (Start / Next buttons) by USB id
  SAM_Gamelists/                 shipped lists: blacklists, GOAT, M82, arcade orientation, commercials
  SAM_Rated/                     ESRB lists for the kids / mature rating filter
  SAM_Bestof/                    Best of mode's per-core lists (tools/bestof_lists builds them)
  tvc/                           commercial lists (JSON)
  mbc                            key presser used to skip BIOS screens
samd/                            Go source of the engine (module github.com/mrchrisster/MiSTer_SAM/samd)
  cmd/samd/                      main, the SAM controller (TUI), device checks
  internal/...                   one package per job (see go-packages.md)
  test/bridge.sh                 MiSTer_SAM_on.sh + samd in a fake /media/fat (CI)
  PROGRESS.md                    the rewrite's running to-do and findings
docs/manual/                     the user manual (README links it); docs/images its screenshots
.github/workflows/samd.yml       CI: format, vet, tests, bridge test, ARM build
```
