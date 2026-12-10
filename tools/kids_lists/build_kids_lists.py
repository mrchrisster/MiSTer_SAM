#!/usr/bin/env python3
"""Build SAM's kids lists (.MiSTer_SAM/SAM_Rated/<core>_rated.txt).

Each list is a set of exact game titles: the file name before " (" or " [",
as No-Intro, Redump and the MRA files name them. samd keeps a game in kids
mode only when its title equals a line of its core's list (case and "_"
versus " " ignored).

Inputs, merged per core:

  1. Ratings: libretro-database's metadat/esrb (ESRB, CC BY-SA 4.0). A title
     goes in when every ROM of it that carries a rating is E or EC (K-A is
     ignored: libretro rates Mortal Kombat II K-A).
  2. The hand-kept lists in tools/kids_lists/manual/<core>.txt (the lists SAM
     shipped before this script). An entry names a title, or the start of
     several ("Mega Man" for Mega Man 2, 3, ...): it is expanded against the
     core's DAT titles, at a word boundary, from the start of the title.
  3. Vetoes. Any title a source rates above the bar (E10+, T, M, AO) stays
     out, whichever input brought it, and so does any title in
     tools/kids_lists/veto/<core>.txt (titles we know are not for kids but no
     source here rates), or containing a word of veto/_all.txt.

Usage:
  build_kids_lists.py --libretro <libretro-database checkout> [--out DIR]
"""
import argparse
import collections
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))

# SAM core -> (libretro system name for ratings, DAT folder, DAT system name)
CORES = {
    "nes": ("Nintendo - Nintendo Entertainment System", "no-intro", None),
    "fds": ("Nintendo - Family Computer Disk System", "no-intro", None),
    "snes": ("Nintendo - Super Nintendo Entertainment System", "no-intro", None),
    "n64": ("Nintendo - Nintendo 64 (BigEndian)", "no-intro", "Nintendo - Nintendo 64"),
    "gb": ("Nintendo - Game Boy", "no-intro", None),
    "gbc": ("Nintendo - Game Boy Color", "no-intro", None),
    "gba": ("Nintendo - Game Boy Advance", "no-intro", None),
    "genesis": ("Sega - Mega Drive - Genesis", "no-intro", None),
    "sms": ("Sega - Master System - Mark III", "no-intro", None),
    "gg": ("Sega - Game Gear", "no-intro", None),
    "s32x": ("Sega - 32X", "no-intro", None),
    "tgfx16": ("NEC - PC Engine - TurboGrafx 16", "no-intro", None),
    "atari2600": ("Atari - 2600", "no-intro", None),
    "atari5200": ("Atari - 5200", "no-intro", None),
    "atari7800": ("Atari - 7800", "no-intro", None),
    "atarilynx": ("Atari - Lynx", "no-intro", None),
    "jaguar": ("Atari - Jaguar", "no-intro", None),
    "colecovision": ("Coleco - ColecoVision", "no-intro", None),
    "intellivision": ("Mattel - Intellivision", "no-intro", None),
    "vectrex": ("GCE - Vectrex", "no-intro", None),
    "wonderswan": ("Bandai - WonderSwan", "no-intro", None),
    "psx": (None, "redump", "Sony - PlayStation"),
    "saturn": (None, "redump", "Sega - Saturn"),
    "megacd": (None, "redump", "Sega - Mega-CD - Sega CD"),
    "tgfx16cd": (None, "redump", "NEC - PC Engine CD - TurboGrafx-CD"),
    "arcade": (None, "mra", None),
    # No title source: the hand list is written as it is.
    "amiga": (None, None, None),
    "ao486": (None, None, None),
    "neogeo": (None, None, None),
}
# Cores that play another core's games.
SAME_AS = {"sgb": "gb"}

SAFE = {"E", "EC"}                # ESRB Everyone, Early Childhood
# libretro-database's K-A (Kids to Adults) is not to be trusted: it rates
# Mortal Kombat II and 3, Splatterhouse 2 and Duke Nukem 3D on Genesis K-A.
# K-A neither adds a title nor keeps one out.
UNRATED = {"NOT RATED", "RP", "", "KA"}


def title_of(name):
    """The title of a file or DAT name: before " (" or " [", no extension."""
    name = re.sub(r"\.[A-Za-z0-9]{1,5}$", "", os.path.basename(name))
    return re.split(r" [(\[]", name, maxsplit=1)[0].strip()


def norm(s):
    """Compare titles ignoring case, "_" for " " and ": " for " - "."""
    s = s.replace("_", " ").replace(": ", " - ")
    return " ".join(s.split()).casefold()


def read_lines(path):
    if not os.path.exists(path):
        return []
    with open(path, encoding="utf-8", errors="replace") as f:
        return [l.strip() for l in f if l.strip() and not l.startswith("#")]


def dat_names(path):
    """Game and ROM names of a clrmamepro DAT."""
    if not os.path.exists(path):
        return []
    text = open(path, encoding="utf-8", errors="replace").read()
    return re.findall(r'^\s*(?:name|comment)\s+"([^"]+)"', text, re.M)


def esrb_by_title(path):
    """Title -> set of ESRB ratings over every ROM of it."""
    out = collections.defaultdict(set)
    cur = {}
    if not os.path.exists(path):
        return out
    for line in open(path, encoding="utf-8", errors="replace"):
        m = re.match(r'\s*(comment|name|esrb_rating)\s+"(.*)"', line)
        if m:
            cur[m.group(1)] = m.group(2)
        if line.startswith(")"):
            n = cur.get("comment") or cur.get("name")
            if n and "esrb_rating" in cur:
                out[title_of(n)].add(cur["esrb_rating"].strip().upper())
            cur = {}
    return out


def expand(entry, titles_by_norm):
    """Titles an entry names: the title itself, or titles starting with it
    at a word boundary ("Mega Man" -> "Mega Man 2", not "Mega Mania")."""
    e = norm(title_of(entry) if " (" in entry else entry)
    hits = set()
    for n, t in titles_by_norm.items():
        if n == e or (n.startswith(e) and not n[len(e)].isalnum()):
            hits |= t
    return hits, e


def build(core, libretro, mra_titles, report):
    rate_sys, kind, dat_sys = CORES[core]
    meta = os.path.join(libretro, "metadat")
    ratings = esrb_by_title(os.path.join(meta, "esrb", f"{rate_sys}.dat")) if rate_sys else {}
    if kind in ("no-intro", "redump"):
        names = dat_names(os.path.join(meta, kind, f"{dat_sys or rate_sys}.dat"))
        titles = {title_of(n) for n in names} | set(ratings)
    elif kind == "mra":
        titles = {title_of(m) for m in mra_titles}
    else:
        titles = set()
    titles_by_norm = collections.defaultdict(set)
    for t in titles:
        titles_by_norm[norm(t)].add(t)

    rated_ok = {t for t, r in ratings.items() if (r - UNRATED) and (r - UNRATED) <= SAFE}
    above_bar = {norm(t) for t, r in ratings.items() if (r - UNRATED) - SAFE}
    # A veto line names a title and every title starting with it ("Street
    # Fighter Zero" vetoes Zero 2 and 3).
    vetoes = [norm(v) for v in read_lines(os.path.join(HERE, "veto", f"{core}.txt"))]

    # veto/_all.txt: words that keep a title out on every core, wherever in
    # the title they appear (source errors like the K-A above, and E ratings
    # on re-releases of violent games).
    words = [norm(w) for w in read_lines(os.path.join(HERE, "veto", "_all.txt"))]

    def vetoed(t):
        n = norm(t)
        if any(re.search(r"(^|[^a-z0-9])" + re.escape(w) + r"($|[^a-z0-9])", n) for w in words):
            return True
        return n in above_bar or any(n == v or (n.startswith(v) and not n[len(v)].isalnum()) for v in vetoes)


    out = set(rated_ok)
    manual = read_lines(os.path.join(HERE, "manual", f"{core}.txt"))
    unmatched = 0
    for e in manual:
        hits, n = expand(e, titles_by_norm) if titles else (set(), norm(e))
        if not hits:
            unmatched += 1
            # Not in the DAT (a hack, a different naming): keep the entry
            # itself as an exact title.
            hits = {title_of(e) if " (" in e else e.strip()}
        out |= hits
    dropped = sorted(t for t in out if vetoed(t))
    out = {t for t in out if not vetoed(t)}
    # One line per title, whatever its spelling in the sources.
    final = {}
    for t in sorted(out, key=str.casefold):
        final.setdefault(norm(t), t)
    report.append((core, len(manual), len(rated_ok), len(final), dropped, unmatched))
    return sorted(final.values(), key=str.casefold)


HEADER = """# SAM kids list for {core}: exact game titles, one per line.
# Generated by tools/kids_lists/build_kids_lists.py; edit
# tools/kids_lists/manual/{core}.txt or veto/{core}.txt, not this file.
# ESRB ratings from libretro-database (CC BY-SA 4.0,
# https://github.com/libretro/libretro-database).
"""


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--libretro", required=True, help="libretro-database checkout (needs metadat/)")
    ap.add_argument("--out", default=os.path.join(REPO, ".MiSTer_SAM", "SAM_Rated"))
    args = ap.parse_args()
    mra = read_lines(os.path.join(HERE, "arcade_titles.txt"))
    report, lists = [], {}
    for core in CORES:
        lists[core] = build(core, args.libretro, mra, report)
    for core, src in SAME_AS.items():
        lists[core] = lists[src]
    for core, titles in lists.items():
        path = os.path.join(args.out, f"{core}_rated.txt")
        if not titles:
            # No list at all, not an empty one: samd's session corelist takes
            # the cores that have a list.
            if os.path.exists(path):
                os.remove(path)
            continue
        with open(path, "w", encoding="utf-8") as f:
            f.write(HEADER.format(core=core))
            f.write("".join(t + "\n" for t in titles))
    print(f"{'core':14} {'manual':>6} {'esrb ok':>7} {'list':>5} {'vetoed':>6} {'manual not in DAT':>17}")
    for core, man, ok, n, dropped, unm in report:
        print(f"{core:14} {man:6} {ok:7} {n:5} {len(dropped):6} {unm:17}")
        for d in dropped:
            print(f"    vetoed: {d}")


if __name__ == "__main__":
    sys.exit(main())
