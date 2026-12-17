[Manual](README.md) › All game modes · [← M82 mode](m82.md) · Next: [Kids Safe →](kids-safe.md)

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

## 🏆 Best of

`mode="bestof"`. Only the top games of each system in your core list: the top 100 for big
libraries, the top 50, 20 or 10 for smaller ones, the bigger lists coming up more often.
**[Its own page](bestof.md).**

## ⭐ Favorites

`mode="favorites"`. Only the games you added with the
[Favorites script](https://github.com/wizzomafizzo/mrext): its console games and arcade games,
from `/media/fat/_@Favorites` (or the folders in `favorites_dir`). Your core list doesn't
matter in this mode. **[More](games-and-filters.md#neo-geo-romsets-and-your-own-mgl-files).**

## Halloween and Christmas

`mode="halloween"` or `mode="christmas"`. Only the games that fit the season, hand-picked for
each system: for Halloween horror, monsters, ghosts, vampires and zombies (Castlevania,
Ghouls'n Ghosts, Splatterhouse, Resident Evil, Zombies Ate My Neighbors...); for Christmas
Christmas, Santa, toys and snowmen (Daze Before Christmas, Home Alone, Christmas NiGHTS,
The Grinch, Christmas Lemmings and homebrew Christmas carts), with a few wintry games
(Snow Bros., Ice Climber, winter sports) mixed in about a third as often. They play as
[Best of](bestof.md) plays its lists: from the systems in your core list that have a list,
the systems with more of the season's games coming up more often; your rating and exclusion
settings still apply. The lists are `.MiSTer_SAM/SAM_Seasonal/<core>_halloween.txt` and
`<core>_christmas.txt`; for your own, write `<core>_halloween_custom.txt` (or
`_christmas_custom.txt`) beside them, one exact title a line, and it wins over SAM's; a `~`
before a title makes it an extra that comes up about a third as often.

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

`mode="m82"`. Your MiSTer as a **Nintendo M82** store demo unit: the M82 menu, then
each game from the kiosk list in turn; press a button and the game is yours for a few
minutes; Start on the M82 menu quits. **[Its own page](m82.md).**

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
[Manual](README.md) · [← M82 mode](m82.md) · Next: [Kids Safe →](kids-safe.md)
