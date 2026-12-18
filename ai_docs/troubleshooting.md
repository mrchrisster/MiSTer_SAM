# Troubleshooting

## Where to look first

| File | What it tells you |
|---|---|
| `/tmp/samd.log` | The engine's log: idle start, every pick and launch, filters applied, why a list was rescanned, video downloads, errors. Rotated to `samd.log.1` past 1 MB. Gone at reboot |
| `samd status` (or `m status`) | Is SAM active, which game, seconds left, paused, engine version. "samd: ... connect" means the engine isn't running |
| `/tmp/SAM_Games.log` | Every game launched this boot, with the time |
| `/tmp/SAM_state` | The current game and mode, key=value |
| `samd version` | The engine build (a git commit) |
| `samd diag screen` | Reads MiSTer's scaler twice, 2 s apart, and says how many sampled pixels changed (static screen detection check) |
| `samd diag tls URL` | Fetches a URL with curl, certificates verified (SAM video download check; samd downloads through curl) |
| `samd watch -dry-run -v` | Runs the input watcher alone and logs every press and device change, without starting SAM. Stop the daemon first if you want it to see the devices alone |

The SAM controller (`m monitor`) shows the status and the end of the log live.

## SAM never starts by itself

- Is autoplay on? `grep -i mister_sam /media/fat/linux/user-startup.sh` must show
  the `MiSTer_SAM_init` line. If not: Settings > Autoplay > Enable, or `m enable`.
- Is samd running? `samd status`. If not, `m start` starts it; check
  `/tmp/samd.log` for why it stopped.
- `menuonly="Yes"` (default) only starts from the MiSTer menu. Sitting in a core
  never counts unless you set it to `No`.
- The menu (or core) must have been loaded for **over a minute** and there must
  be no input for `samtimeout` seconds. A pad with stick drift or a constantly
  reporting device can keep resetting the clock: run
  `samd watch -dry-run -v` and see what reports input. Sony motion sensors and
  software (virtual) input devices are ignored already.
- SAM does not start while a process with `update` or `mister_sam_on` in its
  command line runs. An update script left hanging blocks it; the log says
  "idle, but not starting SAM while this runs: ...".

## A button doesn't stop SAM

- SNAC controllers, LLAPI (BlisSTer) and some Bluetooth pads are not visible to
  Linux. Try `samd watch -dry-run -v` and press buttons: nothing logged means
  SAM can't see that pad.
- Check *Controls > Which devices stop SAM*.
- During Game Roulette all input is ignored on purpose.

## Start / Next do the wrong thing

SAM takes Start and Next from the pad's own MiSTer definition: the buttons
defined as Start and Select in MiSTer's menu (Define joystick buttons). Define
the pad there, or redefine those two buttons. Pads never defined in MiSTer use
`sam_controllers.json`, then a guess (button 9 Start, 8 Next). A
`sam_controllers.custom.json` you made still wins for its pads. To find a pad's
id: `samd joy id /dev/input/js0`; a button's number:
`samd joy button /dev/input/js0` and press it.

## No sound after SAM, or SAM is loud

- samd puts the sound back at every stop and also when it starts (a crash or
  power loss mid-session left a mute in place). Running `m stop` or rebooting
  fixes a stuck mute.
- `mount | grep -E 'Volume.dat|_volume.cfg'` shows SAM's mute binds while SAM
  runs; none should be left when it is stopped.
- With music on, games are muted per core and `mute` is ignored. On cores with the audio filter (most), SAM selects a silent filter (`filters_audio/.SAM_silent.txt`) through a RAM `<core>_afilter.cfg`, so the game is fully silent. With music on, that filter is the only mute: an old core without filter support plays its own sound under the music (the core volume would be folded into the global volume by Main and take the music down with it). With `mute=core` and no music, the core volume (about -36 dB) is also held as the fallback. If a game you load yourself is silent, check `mount | grep afilter`: a leftover bind is removed the next time samd starts.

## A game shows the MiSTer OSD, a BIOS screen or "press start" forever

- Turn on *static screen detection* (`static_skip="Yes"`): the game is skipped
  and not picked again.
- Add it to the ignore list: `m ignore` while it shows.
- CD games (Mega CD, PC Engine CD, PSX, Saturn) must be `.chd` or `.cue`, not in
  zips. Mega CD works best with a region-free BIOS.
- If BIOS skipping misbehaves, raise `skiptime` or set `skipmessage="No"`.

## A core is never shown

The log says why, for example "nes: no games after filters; dropping it for this
session", "core unavailable", or "unknown core in corelist". Usual causes:

- The games are not in a folder SAM knows (`games/<System>` on the SD, USB or
  network). `samd index -s nes -o /tmp` builds a list in `/tmp` to check.
- A filter removed everything (path filter, rating, category include).
- Amiga needs MegaAGS or AmigaVision (`MegaAGS.hdf` / `AmigaVision.hdf`) and a
  Minimig core. Amiga CD32 needs AmigaVision's CD32 package: with its per-game
  launchers (`_Console/_Amiga CD32 Games/<Name (Year)>.mgl`, 2026.05.20 and
  later) a disc plays only if a launcher has the same name (the log names the
  discs without one, and launchers without a disc are not listed); with the
  older single `_Console/Amiga CD32.mgl`, also `config/AmigaCD32.cfg`. With
  neither, CD32 drops out with "AmigaVision CD32 not installed".
- A core that fails to launch twice in a row (Main never loads it) leaves the
  session; the other cores play on.

## A core plays that is not in the corelist

A one-off list wins over the ini's `corelist`: `/tmp/.SAM_List/corelist.single`
(*Only play games from one core*, or `MiSTer_SAM_on.sh <core>`) or
`/tmp/.SAM_List/corelist` (a category or preset choice from the menu). It stays
until SAM is stopped through `MiSTer_SAM_on.sh stop` or the menu, or the MiSTer
restarts; stopping from the controller or a pad keeps it. The log says so at
each start ("corelist from /tmp/.SAM_List/corelist.single, not the ini ..."), and
`samd status` shows it as `corelist_from`. If nothing in such a list can play,
SAM plays the ini's corelist for that session instead of stopping.
- Music drops n64 and psx on purpose.

## New games don't show up

They should be noticed automatically (the log says "games changed in FOLDER;
scanning"). If not, *Maintenance > Game lists > Delete all Game Lists* forces a
full rescan. Note the *session* list: with `norepeat` a core's shuffle list is
made once per session, so a new game appears from the next SAM start (or after a
settings change).

## SAM video doesn't play

- The log line after start says why: "the MiSTer H264 video player is not
  installed", "archive.org listing: ...", "no videos found (local)".
- The player is `/media/fat/h264player/h264player`; the core is under
  `/media/fat/_Other/`. Re-select a video mode to download them again.
  SAM puts its own builds over the release's (`.MiSTer_SAM/h264player.SOURCE.txt`):
  the player draws nothing on `/dev/fb0` in `play FILE`, and the core
  (`_Other/H264_20261218.rbf`, picked over the release's `H264_20261014.rbf` by
  name) shows black instead of colour bars while a commercial starts.
- `samd diag tls https://archive.org` checks certificates and network.
- "ui: the framebuffer: too small" means MiSTer.ini's `fb_terminal=2` is
  shrinking the frame buffer; SAM adds an `[H264]` section with `fb_terminal=1`
  automatically. Check it is there.
- Videos above 720p are skipped.

## Videos flicker or drop out on an HDMI screen

SAM video plays on the H264 core. Its Video Output setting, Auto, means
"Native (HDMI)" on an HDMI-only setup: the core sends each video's own mode
(640x480, 720x576...) and, with Refresh Rate on Auto, its own rate (50 Hz for a
PAL commercial). Some screens re-sync on every change or can't hold a mode.
Load the core by hand (`_Other/H264_*.rbf`), open its OSD and set Video Output
to **Progressive** (the picture then goes through MiSTer's scaler at your
`video_mode`), and if needed Refresh Rate to **60**. The core keeps the setting
for SAM's videos. On a CRT leave Auto: it picks Interlaced for a 15 kHz TV and
Progressive for a 31 kHz monitor from MiSTer.ini. SAM changes neither
MiSTer.ini nor the core's settings.

## The menu doesn't show on a CRT

The dialog menu needs a video mode for the Menu core that your CRT can show.
Add to `/media/fat/MiSTer.ini`:

```
[Menu]
direct_video=1
video_mode=640,30,60,70,240,4,4,14,12587
```

or use SSH and `m menu`.

## Something is stuck

1. `m stop` (waits up to 25 s for the session to clean up).
2. `killall samd` (SIGTERM: the session cleans up and the sound comes back).
3. `m start` starts a fresh engine (it repairs whatever a killed engine left).
4. A reboot clears every runtime file; nothing SAM keeps in RAM survives it.

## Reporting a problem

Include `/tmp/samd.log`, `samd version`, the output of `samd status`, and your
`MiSTer_SAM.ini`.
