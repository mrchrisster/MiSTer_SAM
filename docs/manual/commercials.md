[Manual](README.md) › TV Commercials · [← The SAM controller](controller.md) · Next: [GOAT mode →](goat.md)

# 📺 TV Commercials

Remember sitting through Saturday morning cartoons for the game ads? Commercials mode
brings them back. SAM plays a real video game TV commercial from back in the day, and
when it ends, **the game it advertised starts on your MiSTer**. Like what you see?
Pick up the controller and play it.

![A commercial playing, seen in the SAM controller](../images/ctl_commercials.png)

## Turn it on

In the [SAM menu](menu.md), open **Game Modes** and choose **Play TV commercials and
then show the advertised game**.

![Game Modes, TV commercials selected](../images/menu_modes.png)

That's all. **There is nothing to set up**: SAM downloads what it needs the first time,
without asking.

- The videos play on the **MiSTer H264 core**
  ([owenb321/MiSTer_h264_decoder](https://github.com/owenb321/MiSTer_h264_decoder)):
  the FPGA decodes them, with sound, **on HDMI and on a 15 kHz CRT alike**. No mplayer,
  no video modes to configure.
- SAM installs the H264 core and its player into `_Other/` and `h264player/` if they
  aren't there yet (its own builds: a commercial opens on black, with no menu or test
  pattern over it), and fetches the lists that match each commercial to its game.
- The commercials come from archive.org, as 640x480 videos the H264 core decodes
  itself, matched to their games by SAM's commercial lists.

## What you'll see

1. Right after SAM starts, the first turns are **games**: SAM downloads the first
   commercial in the background and never makes you wait for one.
2. Then **a commercial**, followed by **the game it advertises**, played from your own
   library. Then the next commercial, and its game, and so on.
3. **Systems take turns**: an N64 ad, then a Genesis ad, then an SNES ad. Every system
   gets one before any repeats, and the last 20 commercials (remembered across
   sessions) wait until the others have had a turn.
4. Only commercials for **games you own**, on **systems you play**, are picked. When no
   commercial is ready yet, a game fills the turn while the next one downloads.

The Commercials preset plays from these systems: Arcade, Atari Lynx, Game Boy, Game Boy
Color, Super Game Boy, Genesis, Game Gear, Mega CD, Master System, 32X, N64, NES,
PlayStation, Saturn, SNES, TurboGrafx-16 and TurboGrafx-16 CD. Change them under
**Cores** as usual.

## Commercials only

Just the ads, no games: **Game Modes → Commercials → Commercials only** plays the
commercials back to back, every system's, whether you own the games or not. The very
first one takes a moment to download; after that, the next is always ready.

## Your controller during a commercial

| Button | What happens |
|---|---|
| **Select** (Next) | Skip the commercial and go straight to its game |
| **Start** | Play the advertised game now: SAM ends and the game is yours |
| Anything else | SAM stops and the MiSTer menu comes back |

Previous game waits until the game is on. Commercials follow your **mute**
setting, like games (muted by default; set Mute to *No* to hear the jingles).
Background music pauses during a commercial and resumes after.

## Video settings

Find these in **Add-ons**, under *SAM video*, or in **Settings → All settings**.

![Add-ons: SAM video](../images/menu_addons.png)

| Menu entry | Setting | What it does |
|---|---|---|
| TV commercials, then the advertised game | `mode="commercials"` | Commercials mode, as above |
| Any video, no game after it | `mode="video"` | Videos between games, no link between them |
| A video between every game | `samvideo_freq="alternate"` | A video, then a game, then a video (default) |
| Videos as one more core in the rotation | `samvideo_freq="core"` | Videos take a turn like any system |
| Only videos | `samvideo_freq="only"` | No games at all: a commercial marathon |
| Videos from archive.org | `samvideo_source="archive"` | The commercial collection (default) |
| Videos from /media/fat/video | `samvideo_source="local"` | Your own `.mp4`, `.m4v`, `.mov`, `.mkv` or `.avi` files from `samvideo_path` |
| Keep downloaded videos on the SD card | `keep_local_copy="Yes"` | See below |
| Keep downloads in RAM only (default) | `keep_local_copy="No"` | See below |

### Where downloads go: RAM or the SD card

**By default, downloads go to RAM** (`/tmp`) and nothing touches your SD card. The
MiSTer has only about 491 MB of memory, so SAM keeps just the two newest videos there
and leaves out any video over 40 MB. Everything in RAM is gone after a restart, so
commercials are downloaded again.

**With Keep downloaded videos on the SD card** (`keep_local_copy="Yes"`), downloads
are saved to `samvideo_path` (`/media/fat/video` by default) and played from there the
next time, with no download. Large videos play too.

SAM guards your card's free space while it does this: **no download leaves less than
1 GB free** on the card. Once the card is that full, SAM downloads nothing more and
plays the videos already there. **It never deletes anything**: to make room, delete
videos from that folder yourself.

### Downloads on a slow connection

SAM never waits for a download. A slow link only means commercials come less often
at first. A dropped download picks up where it stopped; one that stalls (under 4 KB/s
for a minute) or takes over 30 minutes is given up and tried another time.

### Kids Safe and commercials

With the [Kids Safe](kids-safe.md) rating filter on, only commercials for games the
kids lists allow play, so a mature game is never advertised (or launched after its
ad). Your own local videos play as they are: you chose them.

## Your own videos

Set the source to `/media/fat/video` (or set `samvideo_path`) and drop your files in
that folder. Videos up to 720p play; larger ones, or ones the player can't decode, are
skipped. A file name like `SNES-Super Mario Kart.mp4` shows as *SNES commercial: Super
Mario Kart* in the [SAM controller](controller.md).

## Good to know

- **The one change SAM makes to `MiSTer.ini`**: if it contains `fb_terminal=2`, SAM
  adds an `[H264]` section with `fb_terminal=1` (after backing the file up to
  `MiSTer.ini.before_sam_video`). Every other core keeps your settings.
- **Picture flickers or drops out on HDMI?** The H264 core sends each video in its own
  mode. Load the H264 core by hand from `_Other`, open its OSD and set **Video Output**
  to *Progressive* (and if needed **Refresh Rate** to *60*). See
  [Troubleshooting](../../ai_docs/troubleshooting.md#videos-flicker-or-drop-out-on-an-hdmi-screen).
- **No videos?** `/tmp/samd.log` says why in plain words (no network, player missing,
  nothing found). Meanwhile SAM plays games.

---
[Manual](README.md) · [← The SAM controller](controller.md) · Next: [GOAT mode →](goat.md)
