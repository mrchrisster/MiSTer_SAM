[← Back to SAM](../../README.md)

# The SAM manual

Super Attract Mode turns an idle MiSTer into a showcase of your whole library. This
manual covers everything you can do with it, from the first install to driving SAM
from your phone.

![The SAM main menu](../images/menu_main.png)

## Contents

| | Page | What you'll find |
|---|---|---|
| 🚀 | [Install and first run](getting-started.md) | Install, what happens next, starting and stopping, updating, resetting |
| 🧭 | [The SAM menu](menu.md) | Every part of the menu, with screenshots; the menu on a CRT |
| 🎮 | [The SAM controller](controller.md) | The full-screen "now playing" view: skip, go back, ignore, favorite, search |
| 📺 | [TV Commercials](commercials.md) | Commercials, then the game they advertise. Video settings, downloads, the SD card |
| 🐐 | [GOAT mode](goat.md) | The Greatest Of All Time attract modes, and your own list |
| 🏆 | [Best of mode](bestof.md) | Only the top games of each system: top 100, 50, 20 or 10 by library size |
| 🏪 | [M82 mode](m82.md) | Your MiSTer as a Nintendo M82 store kiosk: the list, timers, buttons and sound |
| 🎲 | [All game modes](game-modes.md) | Normal, 80s, Kids, Mature, M82 kiosk, Game Roulette, video only |
| 👪 | [Kids Safe](kids-safe.md) | All-ages games only, from ESRB ratings, commercials included |
| 🎵 | [Music](music.md) | Your music, game soundtracks or 80s radio over the games; volume and mute keys |
| 🗂️ | [Cores, filters and sound](games-and-filters.md) | Which systems and games play, custom game lists (favourites or exclusions), static screens, mute, new games, USB and network |
| 🕹️ | [Buttons and controllers](controls.md) | What each button does, mapping Start / Next / Prev, which devices stop SAM |
| 📟 | [tty2oled](tty2oled.md) | The system logo and game name on a small OLED display |
| 📡 | [Remote control](remote-control.md) | SSH commands, the samd socket for apps, files to read, the Echo Show screen |

### Reference

- [Every `MiSTer_SAM.ini` setting](../../ai_docs/settings.md)
- [Troubleshooting](../../ai_docs/troubleshooting.md)
- [How SAM works inside (developers)](../../ai_docs/README.md)

## SAM in one minute

1. Install SAM with update_all and run `Super_Attract_Mode_Setup.sh` from Scripts once
   (or copy one script and run `MiSTer_SAM_on.sh`).
2. Leave the MiSTer on its menu. About two minutes later SAM starts showing games.
3. **Start** on your pad plays the game on screen. **Select** skips to the next one.
   Anything else brings back the MiSTer menu.
4. Run `MiSTer_SAM_on.sh` from Scripts to open the menu and pick a
   [game mode](game-modes.md). Try [TV Commercials](commercials.md) and
   [GOAT](goat.md) first.
