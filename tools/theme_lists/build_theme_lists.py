#!/usr/bin/env python3
"""Build SAM's themed lists (.MiSTer_SAM/SAM_Themes/<core>_<theme>.txt).

The themed modes (Christoph, 2026-12-17) play each system's list for the
theme as Best of plays its lists: one exact title a line (the file name
before " (" or " ["), " | " before other names of one game. Time Machine's
and Same Game's lists are grouped: a "[1991]" or "[Pac-Man]" line opens each
group.

    timemachine  every game with its first release year: libretro-database's
                 metadat/releaseyear (No-Intro systems) and the MiSTer Arcade
                 Database's year (arcade); timemachine/<core>.txt by hand
                 (Neo Geo, the CD systems) adds to them
    sportsbar    the sports games with a USA, Europe or World release:
                 metadat/genre "Sports", the MiSTer Arcade Database's "Sports"
                 categories; sportsbar/<core>.txt by hand for the rest
    arcadenight  arcade fighters, beat'em ups and shooters (the MiSTer Arcade
                 Database's categories); arcadenight/neogeo.txt by hand
    samegame     samegame.txt: one game ("[Pac-Man]") and its title on each
                 system, split into one list a system
    saturday, hiddengems
                 hand-picked: <theme>/<core>.txt

Data (read-only clones, not committed):

    git clone --depth 1 --filter=blob:none --sparse https://github.com/libretro/libretro-database /tmp/lrdb
    git -C /tmp/lrdb sparse-checkout set metadat/no-intro metadat/redump metadat/releaseyear metadat/genre
    git clone --depth 1 https://github.com/MiSTer-devel/ArcadeDatabase_MiSTer /tmp/mad
    python3 tools/theme_lists/build_theme_lists.py --dats /tmp/lrdb/metadat --mad /tmp/mad/mad_db.json

Every hand-picked line none of whose names is in the system's No-Intro /
Redump DAT (arcade: the MiSTer Arcade Database) is reported.
"""
import argparse
import collections
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))
sys.path.insert(0, os.path.join(REPO, "tools", "bestof_lists"))
import build_bestof_lists as bestof  # noqa: E402  (DATS, dat_keys, key, title)

OUT = os.path.join(REPO, ".MiSTer_SAM", "SAM_Themes")
SHARE = {"sgb": "gb"}
WHAT = {
    "timemachine": "every game under the year it first came out, a \"[1991]\" line opening each year",
    "sportsbar": "sports games",
    "arcadenight": "arcade fighters, beat'em ups and shooters",
    "samegame": "games that came out on several systems, a \"[Pac-Man]\" line opening each",
    "saturday": "cartoon and licensed kids' games, hand-picked",
    "hiddengems": "great games few people played (obscure and Japan-only), hand-picked",
}
SKIP = re.compile(r"\((?:Beta|Proto|Demo|Sample|Pirate|Program|Test|Kiosk|Aftermarket|Unl)\b|\[BIOS\]|\[b\]", re.I)
WESTERN = re.compile(r"\((?:[^)]*\b(?:USA|World|Europe)\b[^)]*)\)")
SPORTS_ARCADE = ("Sports - ",)
NIGHT_ARCADE = ("Fighter - Versus", "Fighter - 2.5D", "Fighter - 2D", "Fighter - Vertical", "Platform - Fighter Scrolling",
                "Platform - Shooter Scrolling", "Shooter - Flying", "Shooter - Walking", "Shooter - Gallery",
                "Shooter - Misc.")


def metadat(dats, kind, core):
    """{title: [(field value, comment)]} from metadat/<kind> for a core."""
    out = collections.defaultdict(list)
    for rel in bestof.DATS.get(core, []):
        if not rel.startswith("no-intro/"):
            continue
        p = os.path.join(dats, kind, os.path.basename(rel))
        if not os.path.exists(p):
            continue
        text = open(p, encoding="utf-8", errors="replace").read()
        for m in re.finditer(r'comment "(.*?)"\s*\n\s*%s "(.*?)"' % kind.replace("releaseyear", "releaseyear"), text):
            comment, val = m.group(1), m.group(2)
            if SKIP.search(comment):
                continue
            out[bestof.title(comment)].append((val, comment))
    return out


def mad_games(path):
    """[(title, year, categories)] of the MiSTer Arcade Database, no homebrew or bootlegs."""
    d = json.load(open(path, encoding="utf-8"))
    out = []
    for v in d.values():
        if v.get("homebrew") or v.get("bootleg") or not v.get("file"):
            continue
        out.append((bestof.title(v["file"][:-4]), v.get("year"), v.get("category") or []))
    return out


def dedupe(titles):
    seen, out = set(), []
    for t in titles:
        k = bestof.key(t.split("|")[0])
        if k and k not in seen:
            seen.add(k)
            out.append(t)
    return out


def read(path):
    return bestof.read_lines(path) if os.path.exists(path) else []


def years_text(by_year):
    lines = []
    for y in sorted(by_year):
        lines.append("[%d]" % y)
        lines += sorted(dedupe(by_year[y]), key=str.lower)
    return lines


def hand_years(path):
    by = collections.defaultdict(list)
    cur = None
    for l in read(path):
        if l.startswith("[") and l.endswith("]"):
            cur = int(l[1:-1])
        elif cur:
            by[cur].append(l)
    return by


def samegame_split(path):
    """{core: [lines]} from samegame.txt: "[Game]" then "core: Title | other name" lines."""
    per = collections.defaultdict(list)
    game = None
    for l in read(path):
        if l.startswith("[") and l.endswith("]"):
            game = l
            continue
        core, _, t = l.partition(":")
        core, t = core.strip(), t.strip()
        if not game or not t:
            sys.exit("samegame.txt: %r is not \"core: Title\" under a [Game]" % l)
        if not per[core] or per[core][-1] != game and game not in per[core]:
            per[core].append(game)
        elif per[core][-1] != game:
            per[core].append(game)
        per[core].append(t)
    return per


def check(core, lines, dats, mad_keys):
    if core in SHARE:
        return []
    if core == "arcade":
        have = mad_keys | bestof.dat_keys(dats, "arcade")
    elif core in bestof.DATS:
        have = bestof.dat_keys(dats, core)
    else:
        return []
    return [l for l in lines if not (l.startswith("[") and l.endswith("]")) and not any(k in have for k in bestof.entry_keys(l))]


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--dats", required=True, help="libretro-database's metadat folder")
    ap.add_argument("--mad", required=True, help="the MiSTer Arcade Database's mad_db.json")
    a = ap.parse_args()
    mad = mad_games(a.mad)
    mad_keys = {bestof.key(t) for t, _, _ in mad}
    lists = collections.defaultdict(dict)  # theme -> core -> lines

    # Time Machine
    for core in bestof.DATS:
        by_year = collections.defaultdict(list)
        for t, rows in metadat(a.dats, "releaseyear", core).items():
            ys = [int(y) for y, _ in rows if y.isdigit() and 1970 <= int(y) <= 2010]
            if ys:
                by_year[min(ys)].append(t)
        for y, ts in hand_years(os.path.join(HERE, "timemachine", core + ".txt")).items():
            by_year[y] += ts
        if sum(len(v) for v in by_year.values()) >= 10:
            lists["timemachine"][core] = years_text(by_year)
    by_year = collections.defaultdict(list)
    for t, y, _ in mad:
        if isinstance(y, int) and 1970 <= y <= 2010:
            by_year[y].append(t)
    first = {}
    for y in sorted(by_year):
        for t in by_year[y]:
            first.setdefault(bestof.key(t), (y, t))
    by_year = collections.defaultdict(list)
    for y, t in first.values():
        by_year[y].append(t)
    lists["timemachine"]["arcade"] = years_text(by_year)
    for f in os.listdir(os.path.join(HERE, "timemachine")):
        core = f[:-4]
        if core not in lists["timemachine"]:
            lists["timemachine"][core] = years_text(hand_years(os.path.join(HERE, "timemachine", f)))

    # Sports Bar
    for core in bestof.DATS:
        ts = [t for t, rows in metadat(a.dats, "genre", core).items()
              if any(g == "Sports" for g, _ in rows) and any(WESTERN.search(c) for _, c in rows)]
        ts = sorted(dedupe(ts), key=str.lower) + read(os.path.join(HERE, "sportsbar", core + ".txt"))
        if ts:
            lists["sportsbar"][core] = dedupe(ts)
    lists["sportsbar"]["arcade"] = sorted(dedupe([t for t, _, cs in mad if any(c.startswith(SPORTS_ARCADE) and "[Mature]" not in c for c in cs)]), key=str.lower)
    for f in os.listdir(os.path.join(HERE, "sportsbar")):
        core = f[:-4]
        if core not in lists["sportsbar"]:
            lists["sportsbar"][core] = dedupe(read(os.path.join(HERE, "sportsbar", f)))

    # Arcade Night
    lists["arcadenight"]["arcade"] = sorted(dedupe([t for t, _, cs in mad if any(c.startswith(NIGHT_ARCADE) and "[Mature]" not in c for c in cs)]), key=str.lower)
    for f in os.listdir(os.path.join(HERE, "arcadenight")):
        lists["arcadenight"][f[:-4]] = dedupe(read(os.path.join(HERE, "arcadenight", f)))

    # Same Game, Every System
    for core, lines in samegame_split(os.path.join(HERE, "samegame.txt")).items():
        lists["samegame"][core] = lines

    # Hand-picked
    for theme in ("saturday", "hiddengems"):
        d = os.path.join(HERE, theme)
        for f in os.listdir(d):
            if f.endswith(".txt"):
                lists[theme][f[:-4]] = dedupe(read(os.path.join(d, f)))

    os.makedirs(OUT, exist_ok=True)
    written, missing = [], 0
    for theme in sorted(lists):
        for core, share in SHARE.items():
            # not Same Game: the Super Game Boy would play the Game Boy's copy
            # of a game right after the Game Boy did
            if share in lists[theme] and core not in lists[theme] and theme != "samegame":
                lists[theme][core] = lists[theme][share]
        for core in sorted(lists[theme]):
            lines = lists[theme][core]
            if not lines:
                continue
            src = "generated" if theme in ("timemachine", "sportsbar", "arcadenight") else "hand-picked"
            name = "%s_%s.txt" % (core, theme)
            with open(os.path.join(OUT, name), "w", encoding="utf-8") as f:
                f.write("# SAM %s list for %s: %s (%s).\n" % (theme, core, WHAT[theme], src))
                f.write("# One exact title per line (the file name before \" (\" or \" [\"); \" | \" separates other\n")
                f.write("# names of one game. Generated by tools/theme_lists/build_theme_lists.py: don't edit;\n")
                f.write("# for your own list, write %s_%s_custom.txt beside this file.\n" % (core, theme))
                f.write("\n".join(lines) + "\n")
            written.append(name)
            hand = lines if src == "hand-picked" else (
                read(os.path.join(HERE, theme, core + ".txt")) if theme != "timemachine" else
                [l for ls in hand_years(os.path.join(HERE, "timemachine", core + ".txt")).values() for l in ls])
            bad = check(core, hand, a.dats, mad_keys)
            if bad:
                missing += len(bad)
                print("%s %s: not in the DAT: %s" % (theme, core, "; ".join(bad)))
    with open(os.path.join(OUT, "index.txt"), "w", encoding="utf-8") as f:
        f.write("\n".join(sorted(written)) + "\n")
    print("%d lists written to %s; %d hand-picked titles not in a DAT" % (len(written), os.path.relpath(OUT, REPO), missing))


if __name__ == "__main__":
    main()
