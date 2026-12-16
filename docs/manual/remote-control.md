[Manual](README.md) › Remote control · [← Buttons and controllers](controls.md)

# Remote control

SAM can be driven from anywhere on your network: a terminal over SSH, a script, a
home-automation app, or a small screen next to the MiSTer.

## SSH commands

Run `MiSTer_SAM_on.sh sshconfig` once. It adds the shortcut `m`, so instead of
`/media/fat/Scripts/MiSTer_SAM_on.sh start` you type `m start`.

| Command | What it does |
|---|---|
| `m` | Count down, then start SAM (press Up for the menu) |
| `m menu` | The [SAM menu](menu.md) |
| `m monitor` | The [SAM controller](controller.md) |
| `m start` | Start SAM (a running SAM restarts with fresh settings) |
| `m stop` | Stop SAM, load the MiSTer menu, give the sound back |
| `m next` / `m skip` | Next game |
| `m prev` | Back to the game before (again for one more) |
| `m playcurrent` | Keep the current game, end SAM |
| `m ignore` | Never show this game again, and skip it |
| `m pause` | Pause or resume the game timer |
| `m status` | What SAM is doing, as JSON |
| `m snes` (any core name) | Play only that system, until `m stop` or a restart |
| `m update` | Update SAM |
| `m enable` / `m disable` | Autoplay at boot on or off |

The engine takes commands directly too
(`/media/fat/Scripts/.MiSTer_SAM/samd ...`):

```
samd start [core]       samd stop        samd next [core]     samd prev
samd play               samd ignore      samd pause           samd status
samd reload             (re-read MiSTer_SAM.ini after the current game)
samd find WORDS         (search your games: core, name, path)
samd launch CORE PATH   (play this game next, or start SAM on it)
samd controller         samd version
```

`samd next snes` plays an SNES game next.

## The samd socket (for apps)

Programs on the MiSTer can talk to SAM without starting a shell. samd listens on a
local Unix socket:

```
/tmp/.SAM_tmp/samd.sock
```

Send one line of JSON, get one line of JSON back:

```
-> {"cmd":"status"}
<- {"ok":true,"data":{"active":true,"core":"snes","system":"Super Nintendo",
     "game":"Super Mario World (USA)","path":"/media/fat/games/SNES/...","remaining":87,
     "paused":false,"mode":"normal", ...}}

-> {"cmd":"next"}
<- {"ok":true}
```

| `cmd` | Extra fields | Does |
|---|---|---|
| `status` | | What SAM is doing (below) |
| `next` | `core` (optional) | Next game (on that system) |
| `prev` | | Back to the game before |
| `play` | | Keep this game, end SAM |
| `ignore` | | Ignore this game for good, and skip it |
| `pause` | | Pause or resume the timer |
| `sound` | | Mute or unmute the games until SAM stops (`mute` / `unmute` set it) |
| `volume` | `core`: `up`, `down` or `0` to `7` | The MiSTer's volume; answers `{"volume":N}` |
| `start` | `core` (optional) | Start SAM |
| `stop` | | Stop SAM (answers once everything is put back) |
| `launch` | `core`, `path` | Play this game next, or start SAM on it |
| `find` | `text` | Up to 50 matching games |
| `reload` | | Re-read the settings after the current game |
| `ping` / `version` | | Is samd there? |

`status` reports `active`, `core`, `system`, `game`, `path`, `started`, `remaining`,
`paused`, the `mode` and `rating`, the cores in play, the `music` playing, the
`volume` (`volume_off` when MiSTer is muted) and `core_muted`, what `prev` would go back to
(`prev_game`), and while SAM waits, how long until it starts by itself (`idle_in`).
Empty fields are left out. `{"ok":true}` means the command was queued: poll `status`
to see the new game. No socket means samd isn't running.

A ready-made Python client (Python 3 ships on the MiSTer):

```python
import json, socket

def samd(cmd, **fields):
    s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    s.settimeout(30)
    s.connect("/tmp/.SAM_tmp/samd.sock")
    s.sendall((json.dumps(dict(cmd=cmd, **fields)) + "\n").encode())
    reply = b""
    while not reply.endswith(b"\n"):
        chunk = s.recv(65536)
        if not chunk:
            break
        reply += chunk
    s.close()
    return json.loads(reply)

print(samd("status")["data"].get("game"))
samd("next")
```

## Files other tools can read

| File | Holds |
|---|---|
| `/tmp/SAM_Game.txt` | The game on screen, as "Name (core)". Great for OBS overlays |
| `/tmp/SAM_Games.log` | Every game SAM launched since boot, with the time |
| `/tmp/SAM_state` | `key=value` lines: active, mode, game, path, core, timer, start time |
| `/tmp/samd.log` | SAM's log, in plain words |

## A now-playing screen on an Echo Show

SAM pairs well with a small "now playing" screen beside the MiSTer. The
[MiSTer Monitor for Echo Show](https://github.com/mrchrisster/MiSTer_Monitor_EchoShow)
app turns an Echo Show 5 running LineageOS into one. It reads chipster6502's
[MiSTer Monitor](https://github.com/chipster6502/MiSTer_monitor) server and shows the
current game's cover, year, genre and description, the system logo, and SAM's state.
While SAM runs, the bottom row shows the Super Attract Mode logo, a countdown to the next
game, and buttons to go back, pause and skip. Commercials get their own screen, and in M82
mode the screen shows the twelve slots and the game that comes up next.

| SAM on the Mega CD | SAM on the Saturn |
|---|---|
| ![SAM playing Ecco: The Tides of Time on the Mega CD, with the cover, details, countdown and skip buttons](../../Media/echo_show_megacd.jpg) | ![SAM playing Cotton Boomerang on the Saturn](../../Media/echo_show_saturn.jpg) |

| An Amiga game, described from Wikipedia | In the menu |
|---|---|
| ![SAM playing Banshee on the Amiga, with a Wikipedia summary](../../Media/echo_show_amiga.jpg) | ![The menu screen: clock, MiSTer status and the last game played](../../Media/echo_show_menu.jpg) |

Covers come from chipster6502's artwork packs, the MiSTer's own artwork, then
libretro-thumbnails (also for DOS games, matched by title) and, optionally,
ScreenScraper. When the MiSTer sits in the menu, the screen shows a clock, the
MiSTer's status and the last game played.

---
[Manual](README.md) · [← Buttons and controllers](controls.md)
