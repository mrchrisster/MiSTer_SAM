[Manual](README.md) › All game modes · [← GOAT mode](goat.md) · Next: [Kids Safe →](kids-safe.md)

# All game modes

Pick a mode in the [SAM menu](menu.md) under **Game Modes**. Each entry first resets
your settings to the defaults (your core list and filters included), sets up the mode
and starts SAM. Only one mode is on at a time; the [SAM controller](controller.md)
shows the current one in its top right corner.

![Game Modes](../images/menu_modes.png)

## Normal

`mode="normal"`. Random games from every system in your core list, one system after
another, muted. Every system gets a turn before any repeats, and no game repeats until
a system's list is used up. Shape it with [cores and filters](games-and-filters.md).

## 📺 TV Commercials

A real commercial from back in the day, then the game it advertised.
**[Its own page](commercials.md).**

## 🐐 GOAT

Only the Greatest Of All Time attract modes. **[Its own page](goat.md).**

## 80s

The 1980s look and sound: systems of the era, horizontal arcade games only, and
music playing: the **181.fm Awesome 80s** radio station (RADIO fresh80s as its backup), or
your own files in `/media/fat/music`. See [Music](music.md).

## Kids Safe

Only games rated for all ages, from ESRB ratings, on every system that has a rated
list. **[Its own page](kids-safe.md).**

## Mature TurboGrafx-CD

TurboGrafx-16 CD / PC Engine CD games rated mature, with the static screen blacklist
turned off.

## M82 kiosk

![A Nintendo M82 store demo unit: a grey cabinet with twelve numbered game slots, two NES controllers and a Game Select button](../images/m82_unit.png)

`mode="m82"`. Turns your MiSTer into a **Nintendo M82** store display unit: the M82
menu, then one game from the kiosk list, then the menu again, in order, 21 seconds each.
Press any button during a game (Start too) to play it, for `m82_game_timer` seconds
(180 by default). **Next** (Select, unless you mapped it elsewhere) is the cabinet's
Game Select button: it goes straight to the next game. Buttons do nothing on the M82
menu, and no button ends SAM: open the OSD to leave.
With `m82_muted="Yes"` the kiosk stays silent until someone presses a button.

You need an NES ROM whose name contains "M82 Game". The kiosk's games are listed in
`SAM_Gamelists/m82_list.txt`.

## Game Roulette

Not a screen saver: a game show. Pick a time per game (2 to 30 minutes, or your own
`roulettetimer`) and SAM loads a random game **with sound**, ignores your controller so
you can play it, and when the time is up, shuffles to the next one. It lasts one
session; stop it from the menu.

## Video only

`mode="video"`. Videos between games, without the link between a commercial and its
game. Combine with **Only videos** for a non-stop commercial reel. See
[Video settings](commercials.md#video-settings).

---
[Manual](README.md) · [← GOAT mode](goat.md) · Next: [Kids Safe →](kids-safe.md)
