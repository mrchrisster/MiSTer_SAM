[Manual](README.md) › GOAT mode · [← TV Commercials](commercials.md) · Next: [All game modes →](game-modes.md)

# 🐐 GOAT mode

**The Greatest Of All Time attract modes.** Not every game has an attract mode worth
watching: some sit on a title screen, some flash "PRESS START" forever. GOAT mode
plays only a hand-picked list of games whose attract sequences are a show in their own
right: intros, story scenes, demo play, the works.

If you just want your MiSTer to look amazing on a shelf, a party or a shop window,
this is the mode.

![GOAT mode in the SAM controller](../images/ctl_goat.png)

## Turn it on

In the [SAM menu](menu.md), open **Game Modes** and choose **Play the Greatest of All
Time Attract modes**. SAM prepares the list and starts.

![Game Modes, GOAT selected](../images/menu_modes_goat.png)

(Or set `mode="goat"` in `MiSTer_SAM.ini`.)

## What's on the list

The list holds about 160 titles from the systems where attract modes shine the
brightest:

- **Neo Geo** (48 games): *Garou: Mark of the Wolves*, *Metal Slug 3*, *The King of
  Fighters '98*, *Blazing Star*, *Pulstar*, *Windjammers*, *The Last Blade 2*,
  *Samurai Shodown II*, *Sonic Wings 2* and more.
- **Arcade** (111 games): *Cadillacs and Dinosaurs*, *Alien vs. Predator*,
  *Darkstalkers*, *Ghouls'n Ghosts*, *Marvel vs. Capcom*, *Metal Black*,
  *Captain Commando*, *Carrier Air Wing*, *Dimahoo*, *Puzz Loop 2* and more.

SAM plays the ones you have: each title is matched against your game lists, and titles
you don't own are skipped. GOAT uses the normal timers, sound and controls; **Start**
plays the game on screen as always.

## Make your own GOAT list

The list is a plain text file:

```
/media/fat/Scripts/.MiSTer_SAM/SAM_Gamelists/sam_goat_list.txt
```

It has a `[CORE]` header for each system, then one title per line:

```
[NEOGEO]
garou
mslug3

[ARCADE]
Cadillacs and Dinosaurs (
Alien vs. Predator (
```

- A line matches the **first game** of that system whose name contains it, ignoring
  case. Neo Geo lines are set names (`garou`, `mslug3`); arcade lines are the start of
  the MRA name. The trailing ` (` keeps *Cotton* from also matching *Cotton 2*.
- Any core name works as a header (`[SNES]`, `[GENESIS]`, `[MEGACD]` ...), so you can
  build a GOAT list for any system.

⚠️ **Keep a copy of your edits.** *Update SAM* replaces `sam_goat_list.txt` when the
shipped list changes. (The old `sam_goat_list_custom.txt` is no longer read.) If the
file is missing, SAM downloads the shipped one when it starts.

Have a favourite that belongs on the list?
[Suggest it in an issue](https://github.com/mrchrisster/MiSTer_SAM/issues/new/choose).

---
[Manual](README.md) · [← TV Commercials](commercials.md) · Next: [All game modes →](game-modes.md)
