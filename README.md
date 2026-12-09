# MiSTer Super Attract Mode (SAM), rewrite 2027

https://github.com/user-attachments/assets/b6f267fc-cf3d-45da-8d48-3d6ad1f1732e

The pages in [ai_docs/](ai_docs/) describe the `sam-rewrite-2027` branch of MiSTer Super Attract Mode
(SAM): the Go engine **samd**, the bash menu and installer that sit on top of it,
and the files they share. They were written from the code on the branch
(December 2026). Where the code and these pages disagree, the code wins; please
fix the page.

| Page | For | What it covers |
|---|---|---|
| [user-guide.md](ai_docs/user-guide.md) | Users | Install, first run, the menu, game modes, SAM video and commercials, filters, controls, the SAM controller, SSH commands |
| [settings.md](ai_docs/settings.md) | Users | Every `MiSTer_SAM.ini` key: what it does, its default, whether samd reads it |
| [troubleshooting.md](ai_docs/troubleshooting.md) | Users | Symptoms, causes, where to look (logs, state files), how to reset |
| [architecture.md](ai_docs/architecture.md) | Developers | Processes, boot and startup, the session lifecycle, the command socket, mute and boot ROM handling, change detection, the bash bridge |
| [go-packages.md](ai_docs/go-packages.md) | Developers | Each package under `samd/internal/` and `samd/cmd/samd/` |
| [file-formats.md](ai_docs/file-formats.md) | Developers | Game lists and their stamps, filter lists, orientation lists, commercial lists, controller maps, runtime files in `/tmp` |
| [development.md](ai_docs/development.md) | Developers | Building, tests, CI, the bridge test, testing on a MiSTer, shipping a new samd |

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

## Now playing on an Echo Show

SAM pairs well with a small "now playing" screen next to the MiSTer. The
[MiSTer Monitor for Echo Show](https://github.com/mrchrisster/MiSTer_Monitor_EchoShow)
app turns an Echo Show 5 running LineageOS into one: it reads chipster6502's
[MiSTer Monitor](https://github.com/chipster6502/MiSTer_monitor) server and shows
the current game's cover, year, genre and description, the system logo, and
SAM's state. While SAM runs, a green bar and a timer count down to the next game.
In SAM video mode the bar turns orange.

| SAM running | A DOS game | In the menu |
|---|---|---|
| ![SAM playing Switch on the Mega CD, with cover, description and the countdown bar](Media/echo_show_sam.jpg) | ![SAM playing Secret of the Silver Blades on the ao486 core](Media/echo_show_dos.jpg) | ![The menu screen: clock, MiSTer status and the last game played](Media/echo_show_menu.jpg) |

Covers come from chipster6502's artwork packs, the MiSTer's own artwork, then
libretro-thumbnails (also for DOS games, matched by title) and, optionally,
ScreenScraper. When the MiSTer sits in the menu, the screen shows a clock, the
MiSTer's status and the last game played.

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
  tvc/                           commercial lists (JSON)
  mbc                            key presser used to skip BIOS screens
samd/                            Go source of the engine (module github.com/mrchrisster/MiSTer_SAM/samd)
  cmd/samd/                      main, the SAM controller (TUI), device checks
  internal/...                   one package per job (see go-packages.md)
  test/bridge.sh                 MiSTer_SAM_on.sh + samd in a fake /media/fat (CI)
  PROGRESS.md                    the rewrite's running to-do and findings
.github/workflows/samd.yml       CI: format, vet, tests, bridge test, ARM build
```
