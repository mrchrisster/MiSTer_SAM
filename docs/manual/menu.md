[Manual](README.md) › The SAM menu · [← Install](getting-started.md) · Next: [The SAM controller →](controller.md)

# The SAM menu

Run `MiSTer_SAM_on.sh` from the MiSTer's **Scripts** menu. Use the d-pad (or arrow
keys) to move, **A** (or Enter) to select, **B** (or Esc) to go back. Over SSH, type
`m` after setting up the [`m` shortcut](remote-control.md#ssh-commands).

![The SAM main menu](../images/menu_main.png)

The three lines at the top always say what SAM is doing:

- **SAM IS PLAYING** and the game on screen (or *SAM IS STOPPED*).
- **AUTOPLAY ON / OFF**: whether SAM starts by itself, and after how long.
- The current **Mode**, **Game time** and **Mute** setting.

SAM keeps playing while the menu is open. **Changes apply from the next game**: no
need to stop and start SAM.

## The main menu

| Entry | What it does |
|---|---|
| **Start SAM** | Start showing games now |
| **SAM controller** | Open the full-screen [SAM controller](controller.md) |
| **Stop SAM** | Stop and go back to the MiSTer menu, sound restored |
| **Next game** | Skip to the next game |
| **Previous game** | Go back to the game before (again for one more, up to 20) |
| **Ignore current game** | Never show this game again, and skip it |
| **Game Modes** | Pick how SAM plays: [Commercials](commercials.md), [GOAT](goat.md) and [more](game-modes.md) |
| **Cores** | Which systems SAM picks from |
| **Filters** | Categories, regions, horizontal or vertical arcade games |
| **Controls** | What a button press does, which devices stop SAM |
| **Add-ons** | SAM video and commercials, background music, tty2oled |
| **Settings** | All settings on one page, timers, mute, autoplay, rating filter |
| **Maintenance** | Update, beta, game lists, reset, reinstall, uninstall, edit the ini |

## Game Modes

The quickest way to change SAM's personality. Picking a mode resets your settings to
the defaults for that mode, then starts SAM.

![Game Modes, with TV commercials selected](../images/menu_modes.png)

| Entry | Mode |
|---|---|
| Default Setting | Every core, muted |
| Play TV commercials... | [TV Commercials](commercials.md): a commercial, then its game |
| Play the Greatest of All Time... | [GOAT](goat.md): only the best attract modes |
| Play 80s Music... | 80s systems, horizontal arcade, background music |
| Play Games rated mature for TurboGrafx-CD | Mature-rated TurboGrafx-16 CD games |
| All-Ages ESRB games only | [Kids Safe](kids-safe.md) |
| Turn your MiSTer into a NES M82 unit | The [M82 store kiosk](game-modes.md#m82-kiosk) |
| Game Roulette | [Timed random games](game-modes.md#game-roulette) to actually play |

## Cores

- **Presets for Core List**: arcade and consoles, arcade and Neo Geo, handhelds,
  computers, 1990s systems and more.
- **Enable/Disable cores**: a checklist of every system.
- **Only play games from one core**: one system, until SAM is stopped or the MiSTer
  restarts.

## Filters

- **Include single category**: only USA, Japan or Europe games, or only shoot 'em ups,
  beat 'em ups, RPGs, platformers, fighting, sports and more.
- **Exclude categories**: leave out betas, hacks, homebrew, prototypes, unlicensed
  games, translations or a region.
- **Arcade**: horizontal only, vertical only, or all.

See [Cores, filters and sound](games-and-filters.md) for how filters combine.

## Controls

- **Exit behavior**: whether any button keeps the game on screen or returns to the menu.
- **Which devices stop SAM**: gamepad, keyboard and mouse, each on or off.

More in [Buttons and controllers](controls.md).

## Add-ons

SAM video (commercials), background music and tty2oled, each one switch away.

![Add-ons: SAM video, BGM and tty2oled](../images/menu_addons.png)

The video entries are explained under [Video settings](commercials.md#video-settings).

## Settings

- **All settings** lists every setting with its current value on one page. Pick a line
  to toggle it, choose a value or type a number. A note appears where a mode overrides
  a setting (for example "M82 uses its own timers").

  ![All settings](../images/menu_allsettings.png)

- **Select Timers**: how long to wait before SAM starts, and how long each game shows.
- **Mute**: see [Sound](games-and-filters.md#sound).
- **Autoplay configuration**: start at boot or not; only from the MiSTer menu, or also
  from a core left alone.
- **Rating filter**: off, [Kids](kids-safe.md) or Mature.
- **Advanced Settings**: core weighting, debug switches and more.

## Maintenance

- **Update SAM** gets the newest version from your branch (`main` unless you changed it).
- **Update to Beta** switches to the `test` branch for the newest features.
- **Game lists, reset, reinstall, uninstall**: rebuild game lists, reset the ini,
  reinstall (keeping your settings), or remove SAM.
- **Edit MiSTer_SAM.ini by hand** opens the [settings file](../../ai_docs/settings.md)
  in a text editor.

## The menu on a CRT

The menu runs on the MiSTer's Linux console, which needs a video mode your CRT can
show. Add this to `/media/fat/MiSTer.ini`:

```
[Menu]
direct_video=1
video_mode=640,30,60,70,240,4,4,14,12587
```

Where MiSTer can't show the console at all, running `MiSTer_SAM_on.sh` simply starts
SAM; use SSH and `m menu` to change settings.

---
[Manual](README.md) · [← Install](getting-started.md) · Next: [The SAM controller →](controller.md)
