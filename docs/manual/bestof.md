[Manual](README.md) › Best of mode · [← GOAT mode](goat.md) · Next: [M82 mode →](m82.md)

# 🏆 Best of mode

**The best games of every system, and nothing else.** Your library may hold thousands of
games per system, most of which nobody remembers. Best of mode plays only each system's
top games: *Super Metroid* and *Chrono Trigger* on the SNES, *Gunstar Heroes* on the
Genesis, *Snatcher* on the Mega CD, *Metal Slug 3* on the Neo Geo.

## Turn it on

In the [SAM menu](menu.md), open **Game Modes** and choose **Play the best games of each
system**. SAM asks whether to show the best games that have no attract mode (more below),
downloads the lists the first time and starts.

(Or set `mode="bestof"` in `MiSTer_SAM.ini`.)

## How many games per system

The size of a system's list follows the size of its library:

| List | Systems |
|---|---|
| Top 100 | NES, SNES, Genesis, Game Boy, Game Boy Color, GBA, Super Game Boy, PlayStation, Saturn, Arcade, Amiga, C64, DOS |
| Top 50 | N64, Master System, Game Gear, TurboGrafx-16, TurboGrafx-CD, Atari 2600, X68000 |
| Top 20 | Famicom Disk System, Mega CD, Neo Geo, Neo Geo CD, ColecoVision, Intellivision, 3DO, CD-i, CD32, WonderSwan |
| Top 10 | 32X, Jaguar, Atari 5200, Atari 7800, Lynx, Vectrex, WonderSwan Color, ST-V, CoCo 2 |

Systems with longer lists come up more often: a system with a top 100 comes up about ten
times as often as one with a top 10, so the big libraries get the screen time they
deserve. The same system never plays twice in a row. A system where you own only a few
of its top games comes up only as often as the games you have that can play (not
blacklisted or filtered out).

## Where the lists come from

- **NES, SNES, Genesis, 32X, Master System, Game Gear, TurboGrafx-16, Game Boy, GBC, GBA,
  N64, Atari 2600 / 5200 / 7800, ColecoVision:** the *Best-Of Lists* folders of the
  EverDrive packs: ranked Top 100 lists (Retro-Sanctuary, GameFAQs, AtariAge), RacketBoy's
  *Games That Defined the System*, IGN and more. A game ranks higher the more lists name
  it, and the higher they rank it.
- **Every other system:** ranked by hand from public rankings (Time Extension's reader
  votes, RacketBoy, Lemon Amiga and Lemon64, the Killer List of Videogames and others).
  Each list file names its sources at the top.

## Your settings still apply

Best of mode plays only the systems in your [core list](games-and-filters.md), and your
rating filter ([Kids Safe](kids-safe.md)), exclusions, game categories, blacklists and
path filters still apply. With Kids Safe on, you get the best all-ages games.

## Games without an attract mode

Some of the best games never start an attract mode: they sit on their title screen
(*Snatcher* on the Mega CD, for example). SAM normally keeps such games out: they are on
its blacklists, and the static screen check skips one that stays still for a minute and
adds it to your blacklist.

When you switch Best of on, SAM asks whether to show them:

- **Skip them** (the default): the blacklists and the static screen check apply as in
  every other mode. A title whose copy is blacklisted is left out, not replaced by another
  region's copy (which most likely sits on the same title screen).
- **Show them**: in Best of mode the blacklists don't apply, and the static screen check
  neither skips nor blacklists games. Other modes still use the blacklists.

Change it later in **Settings** (*Best of: show games without attract mode*), or with
`bestof_noattract="Yes"` in `MiSTer_SAM.ini`.

SAM plays the games you have: each title on a list is matched to your files by its exact
name (*Contra* never picks *Contra Force*), one copy each, the USA release first, then
World, Europe and Japan, never a beta or a hack when the release is there. Titles you
don't own are skipped.

## Make your own list

The lists live in:

```
/media/fat/Scripts/.MiSTer_SAM/SAM_Bestof/<core>_bestof.txt
```

One title per line, best first: the file name before ` (` or ` [`. To use your own list
for a system, save it beside the shipped one as `<core>_bestof_custom.txt`, for example
`snes_bestof_custom.txt`. Your file wins, and *Update SAM* never touches it. ` | `
separates other names for the same game:

```
# my SNES favourites
Super Metroid
Legend of Zelda, The - A Link to the Past
Street Fighter II Turbo | Street Fighter II Turbo - Hyper Fighting
```

Think a game is missing from a list?
[Suggest it in an issue](https://github.com/mrchrisster/MiSTer_SAM/issues/new/choose).

---
[Manual](README.md) · [← GOAT mode](goat.md) · Next: [M82 mode →](m82.md)
