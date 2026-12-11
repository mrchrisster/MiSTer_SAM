[Manual](README.md) › Music · [← Kids Safe](kids-safe.md) · Next: [Cores, filters and sound →](games-and-filters.md)

# 🎵 Music

Put on a soundtrack while SAM shows your games: your own music, a folder of game
soundtracks, or an internet radio station. The games go quiet and the music plays over
them, from one game to the next.

![The SAM controller with music playing](../images/ctl_music.png)

## Turn it on

- **Add-ons → Music on (plays /media/fat/music)**, or
- **Game Modes → Play 80s Music...**: the [80s mode](game-modes.md#80s), with an 80s radio
  station, or
- `music="Yes"` in `MiSTer_SAM.ini`.

![Add-ons, with the music options](../images/menu_addons_music.png)

SAM plays the music itself: there is nothing else to install. If the music folder is
empty when you turn music on, SAM puts an 80s radio station in it so there is something
to hear right away.

## What plays

Everything comes from **`/media/fat/music`**:

| Put in the folder | SAM plays |
|---|---|
| `.mp3`, `.ogg`, `.wav` | Your music |
| `.mid`, `.vgm`, `.vgz` | MIDI and video game music files |
| `.pls` | An internet **radio station**. Further stations in the same file are backups, tried when the first doesn't answer |
| Subfolders | Playlists you can pick one of (below) |

Tracks shuffle: a new random track each time. While a radio station plays, the
[SAM controller](controller.md) shows the song on the air.

## Music: what to play, and loop

**Add-ons → Music: what to play, and loop** picks what plays, then asks **Loop** or
**Shuffle**.

![Choosing what the music plays](../images/menu_music.png)

| Choice | Plays |
|---|---|
| The files in /media/fat/music | The folder's own files (every subfolder, when the folder has no files of its own). The default |
| Everything, subfolders too (no radio) | Every file in the folder and all its subfolders; no stations |
| Folder: ... | One subfolder only, such as a folder of SNES soundtracks |
| Station: ... | One radio station |

**Loop** plays one random track over and over; **Shuffle** picks a new track each time.
In the ini these are `music_playlist` (empty, `all`, a subfolder's name or a `.pls`
file's name) and `music_loop` (`Yes` or `No`).

## The 80s station

The 80s mode plays **181.fm Awesome 80s**, with **RADIO fresh80s** as the backup if
181.fm doesn't answer. It lives in `/media/fat/music/80s.pls`; edit it to use another
station, or add your own `.pls` files beside it.

## The games go quiet

While music plays, every game is silenced at the core: SAM points the core's audio
filter at a silent one, so not even a whisper of the game gets through, and the music
plays at the MiSTer's normal volume. Your own filter and volume are back the moment you
keep a game (**Start**). A few older cores have no audio filter; on those the game's
sound plays quietly under the music.

- N64 and PlayStation sit out while music is on.
- The music pauses during [commercials](commercials.md) and picks up again after.
- It stops when SAM stops.

## Sound from the SAM controller

| Key | Does |
|---|---|
| `m` | Mute or unmute the games, until SAM stops (your settings stay as they are) |
| `+` / `-` | The MiSTer's volume up or down |

The corner of the [SAM controller](controller.md) shows the sound as MiSTer has it:
**Music** (what plays), **Volume** (`0/7` to `7/7`, or **Off** when MiSTer is muted)
and **Core volume** (**Muted** while SAM keeps each game silent, **Normal** when not).
The result of a key shows under **\* running**.

## Coming from BGM

SAM used to play music through wizzomafizzo's
[MiSTer BGM](https://github.com/wizzomafizzo/MiSTer_BGM). Now it plays it itself, and
your setup carries over:

- **Background music** is now called **Music**. An older ini's `bgm="Yes"` still turns
  it on (the menu changes it to `music=` the next time you use it).
- What you chose in BGM's own menu still applies: its **playlist** and its **loop**
  playback (from `bgm.ini`), unless you pick something under *Music: what to play*. BGM's
  `X03_`-style names (play this track three times) work too, and its boot sounds (names
  starting with `_`, the `boot` folder) are never played.
- If you use BGM for music on the MiSTer menu, SAM leaves it alone: it pauses BGM's
  music while SAM plays and resumes it after. Nothing in BGM's settings is changed.

---
[Manual](README.md) · [← Kids Safe](kids-safe.md) · Next: [Cores, filters and sound →](games-and-filters.md)
