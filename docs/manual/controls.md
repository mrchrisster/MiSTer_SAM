[Manual](README.md) › Buttons and controllers · [← Cores, filters and sound](games-and-filters.md) · Next: [Remote control →](remote-control.md)

# Buttons and controllers

## What a press does

| Input | While SAM shows a game |
|---|---|
| **Start** | SAM ends and you keep playing the game on screen, with its sound |
| **Select** (Next) | Next game |
| **Prev** (if you map one) | Back to the game before. Again for one more, up to 20 |
| **Mute** (if you map one) | Sound off, or on again, for the rest of the session |
| **Favorite** (if you map one) | Adds the game to Favorites; SAM keeps going |
| Any other button or stick | SAM stops and the MiSTer menu loads |
| **Enter** or **P** on a keyboard | Play this game, as Start |
| **N** on a keyboard | Next game, as Select |
| **B** on a keyboard | Back to the game before |
| **I** on a keyboard | Ignore this game for good, and skip it |
| **M** on a keyboard | Sound off, or on again |
| **F** on a keyboard | Add this game to Favorites |
| Any other key, or MiSTer Remote's keyboard | As any other button |

The keyboard's keys can be changed in the menu (below).
| Moving or clicking the mouse | As any other button |
| Loading a core yourself (OSD, MiSTer Remote, Zaparoo) | SAM steps aside and leaves it running |

During a [commercial](commercials.md#your-controller-during-a-commercial), Select skips
to the advertised game and Start plays it.

- Prefer any button to keep the game on screen? **Controls → Exit behavior**
  (`playcurrentgame="Yes"`).
- Want Next to also ignore the game for good? `ignore_when_skip="Yes"`.
- A press while a game is still loading counts: you never have to press twice.
- Plug in a pad or keyboard while SAM runs and it is picked up within a second or two.

## Which devices stop SAM

**Controls → Which devices stop SAM** turns gamepads, keyboards and the mouse on or off
(`listenjoy`, `listenkeyboard`, `listenmouse`).

Controllers on **SNAC**, and some Bluetooth or LLAPI pads, are invisible to Linux and
can't stop SAM.

## Ignoring a device

A device that sends input all the time, such as a light gun that reports its aim, keeps
SAM from ever starting on its own. **Controls → Ignore input devices** lists what is
plugged in (name and USB ID); tick a device and SAM never reads it, so it neither starts
nor stops SAM. It still works in games as before. The list is saved as
`ignore_input_devices="2341_8046,0f0d_00c1"` (USB vendor_product IDs, comma separated;
`2341:8046` works too).

GUN4IR light guns are always ignored, without being listed.

## Adding a game to Favorites

Map a **Favorite** button (below), or press **F** on the keyboard, and the game on screen
goes into `/media/fat/_@Favorites` (or the first `favorites_dir`), the folder the
Favorites script keeps and [Favorites mode](game-modes.md#-favorites) plays: a game as an `.mgl` named
after it, an arcade game as a link to its MRA. SAM keeps showing games. Pressing it again
for the same game does nothing. Amiga games picked by title (MegaAGS / AmigaVision) have
no file to keep and are left out. The SSH monitor's **f** does the same.

If [Zaparoo](https://zaparoo.org) runs on your MiSTer, the game is also marked a favorite in
Zaparoo's own Favorites (the Zaparoo app and launcher), so you find it there too. SAM's log
(`/tmp/samd.log`) says whether Zaparoo took it.

## Mapping Start, Next, Prev, Ignore, Mute and Favorite

Start and Next are your pad's **Start** and **Select**, as defined in MiSTer's own
controller setup. Pads never set up there use SAM's built-in list of controllers
(`sam_controllers.json`).

To choose other buttons, or add a **Back**, **Ignore**, **Mute** or **Favorite** button, open the SAM
menu's **Controls → Buttons and keys for SAM → Gamepad buttons**:

- **All gamepads** sets the buttons once for every pad, by their names in MiSTer's
  controller setup (A, B, X, Y, L, R, Select, Start). It lists SAM's functions with the
  button each has: pick a function, then its button. A button another function had swaps
  over to it. A pad without that button (no L on a small pad) keeps its Start and Select
  for play and next. **Back to the defaults** undoes it.
- Pick **one pad** to give it its own buttons, chosen the same way from that pad's
  buttons (as printed on a PlayStation pad when it was never set up in MiSTer). Its own
  buttons win over the setup for all gamepads; a function it has no button for (Mute or
  Favorite on a pad set up before they existed) comes from the setup for all gamepads.
  **Use the setup for all gamepads again** undoes it.

SAM uses them within a few seconds.

**Keyboard keys**, in the same place, changes the keyboard's keys: type one or more keys
for each action (`Enter, P`), or leave it empty for none.

The menu writes them to
`/media/fat/Scripts/.MiSTer_SAM/sam_controllers.custom.json`. It wins over everything
else and Update SAM never overwrites it. The setup for all gamepads is `all`, by button
name; a pad of its own is listed by its USB id (`vendor_product`), with button numbers as
Linux counts them:

```json
{
  "all": {
    "name": "All gamepads",
    "label": { "start": "Start", "next": "R", "prev": "L", "mute": "Y" }
  },
  "2dc8_6006": {
    "name": "8BitDo Pro 2",
    "button": { "start": 11, "next": 10, "prev": 4, "ignore": 3 }
  }
}
```

No pad has an Ignore, Mute or Favorite button unless you set one here, so nobody ignores a game by accident.
(`ignore_when_skip="Yes"` makes Next ignore too.)

Over SSH, SAM tells you both numbers (`js0` is your first pad):

```
/media/fat/Scripts/.MiSTer_SAM/samd joy id /dev/input/js0       # prints e.g. 2dc8_6006
/media/fat/Scripts/.MiSTer_SAM/samd joy button /dev/input/js0   # press a button, see its number
```

Copy `sam_controllers.json` as a starting point; its `default` entry is used for any pad
not listed.

---
[Manual](README.md) · [← Cores, filters and sound](games-and-filters.md) · Next: [Remote control →](remote-control.md)
