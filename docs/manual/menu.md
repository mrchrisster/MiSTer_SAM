[Manual](README.md) › The SAM menu · [← Install](getting-started.md) · Next: [The SAM controller →](controller.md)

# The SAM menu

Run `MiSTer_SAM_on.sh` from the MiSTer's **Scripts** menu. Use the d-pad (or arrow
keys) to move, **A** (or Enter) to select, **B** (or Esc) to go back. Over SSH, type
`m` after setting up the [`m` shortcut](remote-control.md#ssh-commands).

![The SAM main menu](../images/menu_main.png)

The three lines at the top always say what SAM is doing:

- **SAM IS PLAYING** and the game on screen (or *SAM IS STOPPED*).
- **AUTOPLAY ON / OFF**: whether SAM starts by itself, and after how long. If autoplay
  is off and you never chose that (another program removed it), the menu asks once
  whether to turn it back on.
- The current **Mode**, **Game time** and **Mute** setting.

SAM keeps playing while the menu is open. **Changes apply from the next game**: no
need to stop and start SAM.

## The main menu

| Entry | What it does |
|---|---|
| **Start SAM** | Start showing games now |
| **SAM controller** | Open the full-screen [SAM controller](controller.md) |
| **Stop SAM** | Stop and go back to the MiSTer menu, sound restored |
| **Game Modes** | Pick how SAM plays: [Commercials](commercials.md), [GOAT](goat.md) and [more](game-modes.md) |
| **Cores** | Which systems SAM picks from |
| **Game categories** | Switch hacks, betas, prototypes, demos, unlicensed games and more [on or off](#game-categories) |
| **Filters** | One category only, horizontal or vertical arcade games |
| **Controls** | Your gamepad's SAM buttons, what a button press does, which devices stop SAM |
| **Add-ons** | SAM video and commercials, music, tty2oled |
| **Settings** | All settings on one page, timers, mute, autoplay, rating filter |
| **Maintenance** | Update, beta, game lists, reset, reinstall, uninstall, edit the ini |

## Game Modes

The quickest way to change SAM's personality. Picking a mode resets your settings to
the defaults for that mode, then starts SAM.

![Game Modes, with TV commercials selected](../images/menu_modes.png)

The modes come in groups: an entry ending in `>` opens a submenu of its modes, and Back
there returns to Game Modes.

| Entry | Modes |
|---|---|
| Commercials > | [All commercials](commercials.md) (a commercial, then its game), [Commercials only](commercials.md#commercials-only) (commercials back to back, no games), or [Saturday Morning](game-modes.md#themed-modes) (cartoon games with commercials between them) |
| Best of > | [Top 100](bestof.md) (each system's top games), [GOAT](goat.md) (only the best attract modes), [Hidden Gems](game-modes.md#themed-modes) |
| Favorites | [Favorites](games-and-filters.md#neo-geo-romsets-and-your-own-mgl-files): the Favorites script's list (needs saved favorites) |
| Holidays and seasons > | [Holidays, Christmas, Halloween, Valentine's, Lunar New Year, Summer](game-modes.md#holidays-and-seasons): only the games that fit the season |
| Themed > | [Time Machine, Console Wars, Same Game, Arcade Night, Sports Bar](game-modes.md#themed-modes) |
| Kids Safe | [All-Ages ESRB games only](kids-safe.md) |
| More > | [80s](game-modes.md#80s), [Mature TurboGrafx-CD](game-modes.md#mature-turbografx-cd), the [M82 store kiosk](m82.md), [Game Roulette](game-modes.md#game-roulette) |
| Default Setting | Every core, muted |

## Cores

The top of the menu lists the cores SAM picks from now, and a one-core or
one-category choice when one is active, updated as you change them.

- **Presets for Core List**: arcade and consoles, arcade and Neo Geo, handhelds,
  computers, 1990s systems and more. **Only my Favorites** switches SAM to
  [Favorites mode](games-and-filters.md#neo-geo-romsets-and-your-own-mgl-files): it works only once
  you have saved favorites with the Favorites script, and the menu says so if it finds none.
- **Enable/Disable cores**: every system with `[ on ]` or `[ OFF ]`; press A on one to
  switch it (a gamepad works), **Done** when finished.
- **Only play games from one core**: one system, until SAM is stopped or the MiSTer
  restarts.

## Game categories

A list you can work with a gamepad: move with the d-pad, press **A** to switch the
category under the cursor on or off, **B** (or **Done**) when finished. A category
marked `[ OFF ]` is never shown.

![Game categories](../images/menu_categories.png)

| Category | What it leaves out when off |
|---|---|
| Hacks | `(Hack)`, `(Zelda Hack)`, GoodTools `[h1]`, a `Hacks` folder |
| Betas | `(Beta)`, `(Beta 2)`, a `Betas` folder |
| Prototypes | `(Proto)`, `(Prototype)`, a `Prototypes` folder |
| Demos, samples and kiosk versions | `(Demo)`, `(Sample)`, `(Kiosk)` |
| Unlicensed games | `(Unl)`, `(Unlicensed)`, an `Unlicensed` folder |
| Bootlegs and pirates | `(bootleg)` arcade sets, `(Pirate)`, GoodTools `[p1]` |
| Homebrew | `(Homebrew)`, `(Aftermarket)`, a `Homebrew` folder |
| Fan translations | `(Translated)`, GoodTools `[T+Eng]`, a `Translations` folder |
| USA, Japanese, European games | `(USA)`, `(U)`, `(Japan)`, `(J)`, `(Europe)`, `(E)`, or that folder |

Only the tags in brackets and folder names count, never a word in the title (Hack
Attack stays). Games added to the card later are left out too. **Switch every
category on** clears the list. Changes apply from the next game.

## Filters

- **Include single category**: only USA, Japan or Europe games, or only shoot 'em ups,
  beat 'em ups, RPGs, platformers, fighting, sports and more.
- **Arcade**: horizontal only, vertical only, or all.

See [Cores, filters and sound](games-and-filters.md) for how filters combine.

## Controls

- **Exit behavior**: whether any button keeps the game on screen or returns to the menu.
- **Buttons and keys for SAM**: the gamepads' buttons for Start, Next, Back, Ignore, Mute
  and Favorite (the last four optional), set once for all gamepads or for one pad on its
  own, each chosen by name; and the keyboard's keys for the same six (Enter or P, N, B, I,
  M and F by default).
- **Which devices stop SAM**: gamepad, keyboard and mouse, each on or off.

More in [Buttons and controllers](controls.md).

## Add-ons

SAM video (commercials), music and tty2oled, each one switch away.

![Add-ons: SAM video, music and tty2oled](../images/menu_addons.png)

The video entries are explained under [Video settings](commercials.md#video-settings),
the music entries on the [Music](music.md) page: **Music on**, **Music off**, and
**Music: what to play, and loop** to pick the folder, a subfolder or a radio station.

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
- **Choose the update branch** picks `main` (the release), `test` (the beta with the
  newest features) or `main-pre-samd` (main from before samd).
  SAM checks the branch has SAM in it, saves it as `branch` in the ini and updates from it.
- **Game lists, reset, reinstall, uninstall**: rebuild game lists, reset the ini,
  reinstall (keeping your settings), or remove SAM.
- **Edit MiSTer_SAM.ini by hand** opens the [settings file](../../ai_docs/settings.md)
  in a text editor.

## The menu on a CRT

The menu runs on the MiSTer's Linux console, which needs a video mode your CRT can
show.

**Best: `fb_terminal=2`.** In the `[MiSTer]` section of `/media/fat/MiSTer.ini`, set:

```
fb_terminal=2
```

This sizes the Linux console for a VGA / analog output without the scaler, at 15 or
31 kHz (MiSTer.ini's own note: "enabled, sized for VGA without scaler"), so the SAM menu
fits on a CRT without setting up a separate video mode.
SAM keeps its commercials working with it: it adds an `[H264]` section with
`fb_terminal=1` to `MiSTer.ini` for the video player only
([more](commercials.md#good-to-know)).

**Alternative:** if you'd rather leave `fb_terminal` alone, give the menu core a
CRT-friendly mode instead:

```
[Menu]
direct_video=1
video_mode=640,30,60,70,240,4,4,14,12587
```

Where MiSTer can't show the console at all, running `MiSTer_SAM_on.sh` simply starts
SAM; use SSH and `m menu` to change settings.

---
[Manual](README.md) · [← Install](getting-started.md) · Next: [The SAM controller →](controller.md)
