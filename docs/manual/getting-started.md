[Manual](README.md) › Install and first run · Next: [The SAM menu →](menu.md)

# Install and first run

## What you need

- A MiSTer with its cores installed the usual way, with
  [update_all](https://github.com/theypsilon/Update_All_MiSTer).
- Games in the standard folders: `games/<System>` on the SD card, on USB drives,
  on network or CIFS shares. Arcade games come from `/media/fat/_Arcade`.
- An internet connection for the first install, for updates and for
  [TV Commercials](commercials.md). SAM itself plays offline.

## Install

**With update_all (recommended).** Open update_all's menu, go to **Tools & Scripts**
and enable **MiSTer Super Attract Mode**. Run update_all, then run
`Super_Attract_Mode_Setup.sh` once from the MiSTer's **Scripts** menu: it finishes the
install, turns on autoplay and starts SAM; once autoplay is on, it opens
[the SAM menu](menu.md) instead. To start SAM only by hand, skip it and run
`Super_Attract_Mode_Start.sh` whenever you want SAM.

**By hand.** Copy `MiSTer_SAM_on.sh` to `/media/fat/Scripts/` and run it from the
Scripts menu. Over SSH:

```
cd /media/fat/Scripts && curl -kLO https://raw.githubusercontent.com/mrchrisster/MiSTer_SAM/main/MiSTer_SAM_on.sh
/media/fat/Scripts/MiSTer_SAM_on.sh
```

The first run downloads the rest into `/media/fat/Scripts/.MiSTer_SAM/` (the samd
engine, the menu, controller maps, game lists and ratings) and puts
`MiSTer_SAM.ini` next to the script. It also adds one line to
`/media/fat/linux/user-startup.sh`, so SAM is ready at every boot. That is
**autoplay**.

SAM remembers whether you turned autoplay on or off (`autoplay=` in
`MiSTer_SAM.ini`). Other programs sometimes rewrite `user-startup.sh` and drop
SAM's line. If autoplay was on, SAM puts the line back the next time it starts or
you open its menu. If you turned it off, it stays off. On an older install that
has no choice recorded yet, the menu asks you once.

### Offline installation

Download the project as a zip (**Code → Download ZIP** on GitHub), then:

1. Copy `MiSTer_SAM_on.sh` and `MiSTer_SAM.ini` to `/media/fat/Scripts/`.
2. Copy the whole `.MiSTer_SAM` folder to `/media/fat/Scripts/.MiSTer_SAM`.
3. Run `MiSTer_SAM_on.sh`, open **Settings → Autoplay configuration** and enable autoplay.

## What happens next

- At boot SAM's engine, **samd**, starts in the background. It is one small
  process that watches your controllers, keyboards and mouse.
- **SAM starts by itself** when the MiSTer menu has been showing for a while and
  nobody has touched anything for `samtimeout` seconds (60 by default). In
  practice: about two minutes on the menu. Set *Start SAM only from the menu* to
  No and SAM also starts inside a core you walked away from.
- The first time SAM visits a system it builds a list of your games for it. A big
  folder takes a few seconds; after that the list is kept and only rebuilt when
  your games change.
- While SAM plays, nothing is written to the SD card except new game lists. The
  mute, the current game and the logs live in RAM.

## Starting and stopping

| You want to | Do this |
|---|---|
| Start SAM now | Run `Super_Attract_Mode_Start.sh` from Scripts, or **Start SAM** in the menu |
| Open the menu | Run `MiSTer_SAM_on.sh` from Scripts ([the menu](menu.md)) |
| Keep playing the game on screen | **Start** on your pad |
| Skip to the next game | **Select** on your pad, or `n` in the [SAM controller](controller.md) |
| Go back to the game before | `b` in the [SAM controller](controller.md), or a Prev button ([mapping](controls.md#mapping-start-next-and-prev)) |
| Stop SAM | Any other button, key or the mouse; or **Stop SAM** in the menu |
| Turn autoplay off | **Settings → Autoplay configuration → Disable** |

The menu stays usable while SAM plays, and **changed settings apply from the next
game** without stopping SAM.

## Updating

Choose **Maintenance → Update SAM** in the menu, or run `MiSTer_SAM_on.sh update`
over SSH (update_all also keeps SAM current). The updater checks the new engine
runs before it replaces the old one. Your `MiSTer_SAM.ini` is merged: your values
stay, new settings are added, and a backup is saved as `MiSTer_SAM.ini.bak`.

Want the newest features first? **Maintenance → Choose the update branch** and pick
`test`, the beta. Any other branch of the repository can be picked there too.

## Resetting and uninstalling

Under **Maintenance → Game lists, reset, reinstall, uninstall**:

- **Reset MiSTer_SAM.ini** puts every setting back to its default.
- **Reinstall** downloads everything again and keeps your ini and game lists.
- **Completely uninstall SAM** removes SAM's files and the boot line, after a backup.

If the menu won't open at all, from SSH or the F9 terminal:

```
rm -fr /media/fat/Scripts/.MiSTer_SAM /media/fat/Scripts/MiSTer_SAM.ini
```

then run `MiSTer_SAM_on.sh` from Scripts again for a fresh install.

---
[Manual](README.md) · Next: [The SAM menu →](menu.md)
