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

## Themed modes

Under **Game Modes > Themed** (Saturday Morning is under **Commercials**, Hidden Gems under
**Best of**). Each plays its own list of each system's games, from the
systems in your core list that have one; your rating and exclusion settings still apply. The
lists are `.MiSTer_SAM/SAM_Themes/<core>_<mode>.txt`; for your own, write
`<core>_<mode>_custom.txt` beside them and it wins over SAM's.

### ⏳ Time Machine

`mode="timemachine"`. The games of one year on every system, then on to the next year: 5
games a year (`timemachine_games`), around again after the last. `timemachine_years` picks
the years: empty for every year (starting from a random one), a decade (`1980s`), a range
(`1985-1995`) or one year for a "1991 Night" (`1991`). The years come from
[libretro-database](https://github.com/libretro/libretro-database) for the cartridge systems
and the [MiSTer Arcade Database](https://github.com/MiSTer-devel/ArcadeDatabase_MiSTer) for
the arcade; the CD systems and the Neo Geo have hand-picked years. A game counts in the year
it first came out anywhere. Each year is a `[1991]` line in the lists.

### ⚔️ Console Wars

`mode="consolewars"`. Two rival systems in turn, game for game: Genesis vs Super Nintendo,
NES vs Master System, Game Boy vs Game Gear, TurboGrafx-16 vs Genesis, PlayStation vs
Saturn, Nintendo 64 vs PlayStation and more. Each side plays its [Best of](bestof.md) games
where SAM has a list for it. 6 games a match (`consolewars_games`), then the next rivalry
whose two systems are both in your core list. `consolewars_match="genesis,snes"` keeps one.

### 🔁 Same Game, Every System

`mode="samegame"`. One game on every system that had it, back to back: Pac-Man on the
arcade, the NES, the Atari 2600 and the Game Boy, then Street Fighter II, Prince of Persia,
OutRun... Only games you have on two systems or more come up. The games are in one
hand-made file, `tools/theme_lists/samegame.txt` in SAM's repository; each is a `[Pac-Man]`
line in the lists.

### 📺 Saturday Morning

`mode="saturday"`. Cartoon and licensed kids' games (DuckTales, the Turtles, Tiny Toons,
Animaniacs, the Simpsons, Pokemon...) with an old TV commercial between them, as SAM video
plays them on the H264 core (the menu installs it). Without the core, just the games.
Only the systems older than the N64 and the PlayStation play, games and commercials alike:
Game Boy, SNES, Genesis and before.

### 🌃 Arcade Night

`mode="arcadenight"`. The arcade's fighters, beat'em ups and shooters (from the MiSTer Arcade
Database's categories) and the Neo Geo's: Street Fighter, Final Fight, 1942, King of
Fighters, Metal Slug...

### 🏟️ Sports Bar

`mode="sportsbar"`. Sports games on every system, the ones with a US or European release:
football, basketball, baseball, hockey, soccer, golf, tennis, boxing and wrestling. Good for
a TV on in the background.

### 💎 Hidden Gems

`mode="hiddengems"`. Great games few people played, many of them Japan-only, hand-picked for
each system: Little Samson, Wild Guns, Alien Soldier, Mischief Makers, Radiant Silvergun...

## Holidays and seasons

Under **Game Modes > Holidays and seasons**.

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

The other seasons play the same way:

- **Valentine's** (`mode="valentine"`): love is in the air: sweethearts to rescue (Donkey
  Kong, Ms. Pac-Man, Popeye), romance (Tokimeki Memorial, Harvest Moon) and all things pink
  (Kirby).
- **Lunar New Year** (`mode="lunarnewyear"`): dragons, kung fu, mahjong and the Three
  Kingdoms (Kung-Fu Master, Yie Ar Kung-Fu, Shanghai, Dragon Spirit, Dynasty Warriors).
- **Summer** (`mode="summer"`): beaches and surfing (California Games, Wave Race), dolphins
  (Ecco) and the Summer Games (Track & Field).

**Holidays** (`mode="holidays"`) follows the calendar: Christmas from Dec 1 to Jan 6, the
Lunar New Year from three days before it to its Lantern Festival, Valentine's from Feb 8 to
14, Summer from Jun 21 to Aug 31 and Halloween in October; Best of between them. SAM checks
the date each time it starts.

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
