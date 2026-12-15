[Manual](README.md) › tty2oled · [Remote control →](remote-control.md)

# 📟 tty2oled

[tty2oled](https://github.com/venice1200/MiSTer_tty2oled/) adds a small OLED screen to
your MiSTer. On its own it shows the name of the core that's loaded. With SAM it also
shows the game: each system's logo, then the game's name scrolling by.

![A tty2oled display scrolling the core and game name](../../Media/tty2oled-moving.gif)

## Set it up

1. Install and set up tty2oled itself, following
   [its instructions](https://github.com/venice1200/MiSTer_tty2oled/) (update_all can
   install it). Check that it shows the core name on its own.
2. In the [SAM menu](menu.md), open **Add-ons** and choose **Enable TTY2OLED**
   (`ttyenable="Yes"` in `MiSTer_SAM.ini`).

That's it: from the next game, SAM starts its tty2oled helper and sends it every game it
shows. A missing or unplugged display never stops SAM; the log in `/tmp/samd.log` says
what went wrong.

## Fine-tuning

These settings are in `/media/fat/Scripts/MiSTer_SAM.ini`:

| Setting | Default | What it does |
|---|---|---|
| `ttycoresleep` | `10` | Seconds the system logo shows before the game's name |
| `ttycoreshow` | game time / 3 | Seconds until the logo shows again |
| `ttydisplayswitch` | `2` | How often the logo comes back |
| `ttybig` | `no` | `yes`: a bigger scrolling font, without the system line |
| `ttyscroll_speed` | `normal` | `slower`, `normal` or `faster` |
| `ttyname_cleanup` | `no` | `yes`: drop the `(USA)`-style tags from the end of names |

Everything else (the display's device, its contrast, screensaver and so on) comes from
tty2oled's own settings in `/media/fat/tty2oled/`.

---
[Manual](README.md) · [Remote control →](remote-control.md)
