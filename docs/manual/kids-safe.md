[Manual](README.md) › Kids Safe · [← All game modes](game-modes.md) · Next: [Cores, filters and sound →](games-and-filters.md)

# 👪 Kids Safe

Leaving the MiSTer running in a room where your kid is watching? With the **Kids** rating filter,
SAM shows only games rated for all ages.

![Kids Safe in the SAM controller](../images/ctl_kids.png)

## Turn it on

Either:

- **Game Modes → All-Ages ESRB games only (Kids Safe)**: resets your settings, turns
  the filter on with every system that has a rated list, and starts SAM; or
- **Settings → Rating filter → Kids**: keeps your other settings and mode. Kids Safe
  works with [TV Commercials](commercials.md) and [GOAT](goat.md) too.

![The rating filter](../images/menu_rating.png)

In `MiSTer_SAM.ini` it is `rating="kids"`. (The older `kids_safe="yes"` still means the
same.)

## How games are chosen

Each system has a list of allowed titles in
`/media/fat/Scripts/.MiSTer_SAM/SAM_Rated/<core>_rated.txt`, about 5,000 titles over
30 systems.

- The lists are built from **ESRB ratings**: a game is in when it is rated **E** (Everyone)
  or **EC** (Early Childhood). **E10+, T, M and AO** keep it out.
- Hand-picked titles fill in for games ESRB never rated (older systems, imports), and a
  veto list keeps out titles that slipped through.
- A game is matched by its **exact title** (ignoring case, `_` versus space and `: `
  versus ` - `), so a short entry can't let in a different game with a longer name.
- A system with no rated list plays nothing in Kids mode. The
  [SAM controller](controller.md) shows such systems under **Dropped**.

## Commercials stay kid-friendly too

In [TV Commercials](commercials.md) mode with Kids on, only commercials for games the
Kids lists allow are played, so a mature game is never advertised and never launched
after its ad. Videos from your own folder play as they are.

## Mature

The opposite filter, `rating="mature"`, plays only games rated mature, from the
`*_mature.txt` lists (N64, Saturn, TurboGrafx-16 CD). The
[Mature TurboGrafx-CD](game-modes.md#mature-turbografx-cd) mode uses it.

## Fixing a list

A game missing, or one that shouldn't be there? Edit the system's `_rated.txt` (one title
per line) and SAM uses it from the next game. Note that *Update SAM* replaces the shipped
lists; suggest your fix in an
[issue](https://github.com/mrchrisster/MiSTer_SAM/issues/new/choose) so everyone gets it.
How the lists are built is in
[`tools/kids_lists`](../../tools/kids_lists/README.md).

---
[Manual](README.md) · [← All game modes](game-modes.md) · Next: [Cores, filters and sound →](games-and-filters.md)
