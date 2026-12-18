[Manual](README.md) › The SAM controller · [← The SAM menu](menu.md) · Next: [TV Commercials →](commercials.md)

# The SAM controller

The SAM controller is a full-screen "now playing" view with a key for everything you
might want to do while SAM runs. It works on the MiSTer's own console (F9) and over
SSH, so you can drive SAM from a laptop on the couch.

![The SAM controller in GOAT mode](../images/ctl_goat.png)

## Opening it

- **SAM controller** in the [SAM menu](menu.md), or
- `MiSTer_SAM_on.sh monitor` (or `m monitor`) over SSH, or
- `/media/fat/Scripts/.MiSTer_SAM/samd controller`.

It starts samd if it isn't running. Leaving the controller (`q`) leaves SAM running.

## What it shows

- **Top right**: the **Mode** SAM plays in, the **Rating** filter when one is on, the
  **Music** playing (the song, for a radio station), the MiSTer's **Volume** (`0/7` to
  `7/7`, or **Off** when muted) and, while SAM plays with music on, the games' **Core volume**
  (**Muted** when SAM holds each game silent, **Normal** when not).
- **Under "\* running"**: the result of the last key you pressed, such as
  `[volume: ok]`.
- **Middle**: the game **Now playing**, its **System**, and when the **Next game**
  comes. While a commercial plays, a **Commercial** line above it says so, with the game
  it advertises.
- After the system, how many of its games SAM can play: `1 of 273 games in play` when
  filters (Kids Safe, a path filter, exclusions, the blacklist) leave out some of the
  list, `273 games in play` when they leave out none. It turns yellow under 10 games and
  red at 1, so a filter that leaves a system almost empty shows up right away.
- **Input**: the last controllers connected or disconnected, and the last presses.
- The last start or stop of SAM, and why.
- **Earlier**: the last three games, newest first. A game skipped by
  [static screen detection](games-and-filters.md#static-screen-detection) is tagged.
- **Cores**, at the bottom: the systems SAM plays from, and how many are still in play.
  A system with nothing to play (for example after a rating filter) has dropped out and
  shows in red with a `-` before it.

## Keys

| Key | Action |
|---|---|
| `n` | **Next** game |
| `b` | **Back** to the previous game. Again for one more, up to 20 games |
| `p` | **Play** this game: SAM ends and the game stays on, with sound |
| `i` | **Ignore** this game for good, and skip it |
| `s` or `/` | **Search** your games (below) |
| `m` | **Mute** or **unmute** the games, until SAM stops (your settings stay as they are) |
| `f` | Add this game to **Favorites**; SAM keeps going |
| `+` / `-` | The MiSTer's **volume** up or down |
| `x` | **Stop** SAM (the MiSTer menu loads), or **start** it when it isn't running |
| `d` | **Debug**: switch between this view and SAM's full log |
| `q` | **Quit** the controller. SAM keeps running |

## Searching your games

Press `s` (or `/`), type a few words, and press **Enter**. Words match in any order,
ignoring case and punctuation: `mario 3` finds *Super Mario Bros. 3*. Search covers
every system's game list at once.

![Searching for "mario 3"](../images/ctl_search.png)

Use **up / down** to choose a game and **Enter** to play it next. If SAM isn't running,
it starts on that game. **Esc** goes back.

## While SAM waits

When SAM isn't running, the controller counts down to the moment it starts by itself
(or says why it won't, for example when it is set to start only from the menu). The
top right corner shows the mode and the cores the next session will use. Press `x` to
start SAM now.

![The controller while SAM waits](../images/ctl_waiting.png)

## Music and volume

With [music](music.md) on, the corner names what plays and shows the volume. `+` and `-`
turn the MiSTer's volume up and down; `m` mutes or unmutes the games until SAM stops.

![Music playing, the volume just turned up](../images/ctl_music.png)

## Commercials and Kids Safe in the controller

During a commercial the controller names the commercial and the system it is for. When
it ends, SAM plays the game it advertised.

![A commercial playing](../images/ctl_commercials.png)

With a rating filter on, **Rating** shows in the corner, and a system without rated
games is marked dropped (red, `-psx`) in the **Cores** list at the bottom.

![Kids Safe in the controller](../images/ctl_kids.png)

## Tips

- The controller always opens on its own view; `d` switches to the full log and back.
- The same actions are available as [SSH commands](remote-control.md#ssh-commands) and
  through [the samd socket](remote-control.md#the-samd-socket-for-apps), for scripts
  and apps.

---
[Manual](README.md) · [← The SAM menu](menu.md) · Next: [TV Commercials →](commercials.md)
