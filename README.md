![MiSTer Super Attract Mode](https://github.com/mrchrisster/attract_mode/blob/main/Media/mister-sam-logo02.jpg)

https://github.com/user-attachments/assets/b6f267fc-cf3d-45da-8d48-3d6ad1f1732e

# MiSTer Super Attract Mode (SAM)

<table>
<tr>
<td valign="top" width="250">

### 📖 Manual

**[Manual home](docs/manual/README.md)**

**Start here**
- [Install and first run](docs/manual/getting-started.md)
- [The SAM menu](docs/manual/menu.md)
- [The SAM controller](docs/manual/controller.md)

**Showcase modes**
- 📺 [TV Commercials](docs/manual/commercials.md)
- 🐐 [GOAT mode](docs/manual/goat.md)
- 🏆 [Best of mode](docs/manual/bestof.md)
- 🏪 [M82 mode](docs/manual/m82.md)
- [All game modes](docs/manual/game-modes.md)

**Make it yours**
- [Kids Safe ratings](docs/manual/kids-safe.md)
- 🎵 [Music](docs/manual/music.md)
- [Video settings](docs/manual/commercials.md#video-settings)
- [Cores, filters, sound](docs/manual/games-and-filters.md)
- [Custom game lists](docs/manual/games-and-filters.md#custom-lists)
- [Buttons and controllers](docs/manual/controls.md)

**Beyond the TV**
- 📟 [tty2oled display](docs/manual/tty2oled.md)
- 📱 [Echo Show now playing](docs/manual/remote-control.md#a-now-playing-screen-on-an-echo-show)
- [Remote control (SSH, socket)](docs/manual/remote-control.md)

**Reference**
- [Every ini setting](ai_docs/settings.md)
- [Troubleshooting](ai_docs/troubleshooting.md)
- [For developers](ai_docs/README.md)

</td>
<td valign="top">

### What is it?

**Super Attract Mode puts all your games on display whenever your MiSTer is idle.**

Like a screen saver, SAM comes on when nobody is playing. Leave the MiSTer on its
menu for a couple of minutes and SAM loads a random game from your library and
lets its attract mode run. Every few minutes it moves on to another game, on
another system. See something you like? Press **Start** and the game is yours to
play. Press anything else and you are back on the MiSTer menu.

### 📺 TV Commercials mode

Watch a real video game TV commercial from back in the day, then play the very
game it advertised, on your own MiSTer. The videos play on the MiSTer H264 core,
on HDMI and on a 15 kHz CRT alike, with nothing to set up.
**[Read more](docs/manual/commercials.md)**

### 🐐 GOAT mode

Only the **G**reatest **O**f **A**ll **T**ime attract modes: a hand-picked list of
Neo Geo and arcade games whose attract sequences are worth watching from start to
finish. **[Read more](docs/manual/goat.md)**

### 🏆 Best of mode

Only the best games of each system: the top 100 for the big libraries, the top 10 or
20 for small ones, from the EverDrive packs' best-of lists and public rankings.
**[Read more](docs/manual/bestof.md)**

### ⭐ Favorites mode

Only the games you picked. Add games with the
[Favorites script](https://github.com/wizzomafizzo/mrext) (Scripts > favorites; console
and arcade games, kept in `/media/fat/_@Favorites`), then choose **Play only your
Favorites** in the SAM menu's game modes, or set `mode="favorites"` in `MiSTer_SAM.ini`.
Keep your Favorites somewhere else? List the folders in `favorites_dir`.
**[Read more](docs/manual/game-modes.md#favorites)**

### 🎃 Holidays and seasons

Only the games that fit the season, hand-picked for each system: Christmas, Halloween,
Valentine's, the Lunar New Year and Summer, or **Holidays**, which follows the calendar.
**[Read more](docs/manual/game-modes.md#holidays-and-seasons)**

### ⏳ Themed modes

**Time Machine** (one year at a time, then the next), **Console Wars** (Genesis vs SNES,
game for game), **Same Game, Every System**, **Saturday Morning** (cartoon games and
commercials), **Arcade Night**, **Sports Bar** and **Hidden Gems**.
**[Read more](docs/manual/game-modes.md#themed-modes)**

![The SAM main menu](docs/images/menu_main.png)

</td>
</tr>
</table>

## What's new: SAM, rebuilt

SAM now runs on **samd**, one small engine that replaces the old collection of
bash, Python and tmux helpers. You get the same SAM, with a lot more polish:

- **Faster and lighter**: one process, a fraction of a percent of the ARM CPU,
  nothing written to the SD card while SAM plays.
- **The SAM controller**: a full-screen view of what is playing, with keys to skip,
  go back, ignore, favorite and search your whole library ([more](docs/manual/controller.md)).
- **Previous game**: went past something good? Go back to it, up to 20 games.
- **Music, built in**: your own files, soundtrack folders or internet radio over the
  games, with volume and mute keys in the controller ([more](docs/manual/music.md)).
- **TV Commercials on the H264 core**: no mplayer, no video modes to set up, works on
  CRTs ([more](docs/manual/commercials.md)).
- **Kids Safe**, rebuilt from ESRB ratings, matched by exact title, commercials
  included ([more](docs/manual/kids-safe.md)).
- **Static screen detection**: a game stuck on a black screen or a "press start"
  prompt is skipped and never picked again.
- **Settings apply right away**: change anything in the menu while SAM plays; it
  takes effect from the next game.
- **Remote control**: SSH commands, a local socket for apps, and the
  [Echo Show monitor](docs/manual/remote-control.md#a-now-playing-screen-on-an-echo-show).

![The SAM controller in Commercials mode](docs/images/ctl_commercials.png)

## Prerequisites

- A MiSTer, set up the usual way with [update_all](https://github.com/theypsilon/Update_All_MiSTer).
- An internet connection for the first install, for updates and for TV commercials.
  SAM itself plays offline.

## Installation

- The easiest way: run `update_all.sh`, open its menu, select **Tools & Scripts** and enable
  **MiSTer Super Attract Mode**. After update_all runs, run `Super_Attract_Mode_Setup.sh`
  from the **Scripts** menu once: it finishes the install and opens the SAM menu, which asks
  once whether SAM should start by itself when the MiSTer is idle (autoplay). To start SAM
  by hand, run `Super_Attract_Mode_Start.sh` whenever you want it.

or

- Copy [`MiSTer_SAM_on.sh`](MiSTer_SAM_on.sh) to `/media/fat/Scripts` on your MiSTer
  and run it from the **Scripts** menu.

or

- Over SSH:
  `cd /media/fat/Scripts && curl -kLO https://raw.githubusercontent.com/mrchrisster/MiSTer_SAM/main/MiSTer_SAM_on.sh`,
  then run `/media/fat/Scripts/MiSTer_SAM_on.sh`.

No internet on your MiSTer? See [offline installation](docs/manual/getting-started.md#offline-installation).

## Usage

Leave your MiSTer on its main menu for about two minutes without touching anything,
and SAM starts. Want it now? Run `Super_Attract_Mode_Start.sh` from the Scripts menu.

| On your controller | What happens |
|---|---|
| **Start** | SAM ends and you keep playing the game on screen |
| **Select** | Next game |
| Anything else | SAM stops and the MiSTer menu comes back |

To change settings, run `MiSTer_SAM_on.sh` from the Scripts menu: it opens the
[SAM menu](docs/manual/menu.md). On a CRT, the best way to see the menu is
`fb_terminal=2` in `MiSTer.ini`, which sizes MiSTer's Linux console for a 15/31 kHz
analog screen ([details](docs/manual/menu.md#the-menu-on-a-crt)).

## M82 mode

![A Nintendo M82 store demo unit: a grey cabinet with twelve numbered game slots, two NES controllers and a Game Select button](docs/images/m82_unit.png)

Turn your MiSTer into a **Nintendo M82**, the demo unit that sat in toy stores in the
1980s. SAM plays the M82 menu, then each kiosk game in turn; press a button and that
game is yours to play for a few minutes, just like in the store; Select is the
Game Select button. You need an NES ROM
whose name contains "M82 Game". **[Read more](docs/manual/m82.md)**

## Features

- **Autoplay**: SAM starts by itself when the MiSTer is idle on the menu, or also
  inside a core you left alone, if you like.
- **Game modes**: Normal, [TV Commercials](docs/manual/commercials.md),
  [GOAT](docs/manual/goat.md), [Best of](docs/manual/bestof.md), [Favorites](docs/manual/game-modes.md#favorites), [Time Machine, Console Wars and more themes](docs/manual/game-modes.md#themed-modes), [Holidays and seasons](docs/manual/game-modes.md#holidays-and-seasons), 80s, [Kids Safe](docs/manual/kids-safe.md), Mature
  TurboGrafx-CD, the NES **M82** store kiosk and **Game Roulette**
  ([all modes](docs/manual/game-modes.md)).
- **Every core plays in turn**: each system gets a turn before any repeats, and no
  game repeats until a core's list is used up.
- **Controller detection and mapping**: Start and Select do the right thing on most
  pads out of the box; map your own buttons, including a **Prev** button.
- **Your games, wherever they are**: SD card, USB drives, network and CIFS shares.
  New games are noticed by themselves.
- **Filters**: by core, region, category, horizontal or vertical arcade, words in the
  path; ignore any game for good with one key.
- **Curated blacklists** of games that sit on a static screen, plus your own,
  filled in automatically by static screen detection.
- **Sound your way**: muted (default), muted per core, or with sound;
  [music](docs/manual/music.md) from `/media/fat/music` or an internet radio station
  (an 80s station built in), with the games silenced underneath.
- **tty2oled**: the core and game name on a small OLED display ([more](docs/manual/tty2oled.md)).
- **DOS games past their setup screens**: for ao486 (0MHz) games SAM presses the keys
  that get through the usual setup and selection prompts. Custom per-game skips, for
  games whose menus need other keys, are in the works.
- **Game search**: find any game in your library from the SAM controller and play it next.

## Supported systems

3DO, Amiga (MegaAGS / AmigaVision), Amiga CD32, ao486 (screensaver VHDs), Arcade
(all `.mra`), Atari 2600 / 5200 / 7800, Atari Jaguar, Atari Lynx, C64, CD-i,
ColecoVision, CoCo2, Famicom Disk System, Game Boy, Game Boy Color, Game Boy
Advance, Game Gear, Genesis / Mega Drive, Intellivision, Mega CD, N64, Neo Geo,
Neo Geo CD, NES, PlayStation, Sega 32X, Saturn, ST-V, Master System, Super Game
Boy, SNES, TurboGrafx-16 / PC Engine, TurboGrafx-16 CD / PC Engine CD, Vectrex,
WonderSwan, WonderSwan Color, X68000, and your own `.mgl` files.

## FAQs

### Will this wear out my MiSTer or my SD card?
No. FPGAs [don't wear out](https://www.youtube.com/watch?v=gtxNu_BUL-w) from being
configured, and while SAM plays it writes nothing to the SD card except game lists
when your library changes. Everything else lives in RAM.

### Do you support SNAC?
SNAC controllers are not visible to Linux, so they can't stop SAM. The same goes for LLAPI pads.

### How do I know what game is on?
Open the [SAM controller](docs/manual/controller.md), read `/tmp/SAM_Game.txt` (handy
for OBS), or put an [Echo Show](docs/manual/remote-control.md#a-now-playing-screen-on-an-echo-show)
next to your MiSTer.

### I don't like how SAM does something!
SAM is very configurable: see the [manual](docs/manual/README.md) and
[every setting](ai_docs/settings.md). If what you want isn't there,
[open an issue](https://github.com/mrchrisster/MiSTer_SAM/issues/new/choose). We love
feedback and feature requests.

### Where did this come from?
The great work began with mrchrisster building a MiSTer Attract feature for the NES
core. This begat Attract_Arcade after Mellified ~~kept opening issues~~ started
helping. Once mrchrisster worked with mbc it unlocked the power to load ROMs for more
MiSTer cores, resulting in Attract_Mode. From this collaboration and passion was born
SAM, Super Attract Mode!

## Credits

SAM has been a joint effort from the start. Huge thanks to Mellified and all other supporters!
- Original concept and implementation: mrchrisster
- Script layout & watchdog functionality: Mellified
- tty2oled submodule: Paradox
- Indexing tool & input detection: wizzomafizzo
- TV commercials on the FPGA: the [MiSTer H264 core](https://github.com/owenb321/MiSTer_h264_decoder) by owenb321
- Now-playing server: [MiSTer Monitor](https://github.com/chipster6502/MiSTer_monitor) by chipster6502
- Thanks to [@HendrixTrog](https://twitter.com/HendrixTrog) for the original SAM video

## Release History
- Dec 2026 - SAM rebuilt on the samd engine: the SAM controller with game search, previous game, TV commercials on the H264 core, Kids Safe from ESRB ratings, static screen detection, settings that apply while SAM plays
- 1 Aug 2025 - Refactored and cleaned up a lot of the code.
- 4 Feb 2025 - Added amigacd32, neogeocd and various bugfixes
- 26 Feb 2024 - Saturn, N64 and video mode implemented. Watch game commercials from back in the day and then play those games.
- 02 Feb 2023 - ao486 integration, Kids Safe Mode, Dynamically finding new roms, Adjust global volume for BGM
- 10 Aug 2022 - tty2oled and gamelist updates. Default blacklists now filter out static screens.
- 24 Jun 2022 - Added category exclusion mode, atari core support and BGM support
- 25 Apr 2022 - Added gb,gbc,gg and s32x support. SAM now uses game lists for faster load times and better exclusion options.
- 22 Mar 2022 - Added support for Famicom Disk System and `MiSTer_SAM_on.sh favorite`
- 17 Mar 2022 - SAM is now using MGL to launch games. Also added PSX support
- 30 Nov 2021 - @InquisitiveCoder added Whitelist support
- 16 May 2021 - Fixed hotplug detection, added ini editing feature through menu
- 10 May 2021 - "2.0" release! Menu, per-core exclusions, directory exclusion, timer until next game (ssh), custom game dir support (usb0), expanded controller detection, NeoGeo compatiblity improvements
- 28 Apr 2021 - Test branch support, added reboot to on to improve reliability, fixed confusing messages in on, fixed monitoring with no js devices
- 24 Apr 2021 - Controller detection and removal, launch SAM only from the main menu (configurable), allow controller/keyboard/mouse interrupts (configurable), fixed INI parsing, added SAM now to launch instantly, more bugs squashed.
- 23 Apr 2021 - Updated INI and data directory
- 21 Apr 2021 - Initial version
