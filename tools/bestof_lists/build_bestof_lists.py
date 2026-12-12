#!/usr/bin/env python3
"""Build SAM's best-of lists (.MiSTer_SAM/SAM_Bestof/<core>_bestof.txt).

Each list holds a system's best games, best first: one exact title per line
(the file name before " (" or " ["), as samd's best-of mode matches them.

Two kinds of source:

* EverDrive packs. Smokemonster's packs keep "Best-Of Lists" folders: ranked
  Top 100 lists (Retro-Sanctuary, GameFAQs, AtariAge), RacketBoy's "Games
  That Defined the System", IGN, 4chan's /v/ recommendations and more. The
  EverDrive Packs Lists Database publishes every pack's file list (SMDB).
  A title scores in each general list it is on, more the higher it ranks;
  genre lists count half, honourable mentions half, and lists about rarity,
  price, difficulty, obscurity or hardware tricks not at all. Games with no
  English release count half (most SAM sets are USA/Europe).
* manual/<core>.txt: a ranked list written by hand from public rankings for
  the systems no pack covers (Mega CD, Saturn, PlayStation, arcade...). Its
  header names its sources. A manual list for a pack system replaces the
  pack's ranking.

add/<core>.txt puts titles at the top of a pack list, extra/<core>.txt fills
a pack list the packs leave short, veto/<core>.txt keeps titles out (a line
also vetoes titles starting with it). A No-Intro title with two names
("Combat ~ Tank-Plus") also answers to each name.

    git clone --depth 1 https://github.com/Aleyr/EverDrive-Packs-Lists-Database /tmp/edp
    python3 tools/bestof_lists/build_bestof_lists.py --smdb "/tmp/edp/EverDrive Pack SMDBs"

--dats DIR (libretro-database's metadat/no-intro and metadat/redump) checks
every title against the system's No-Intro / Redump names and reports the
ones not found (a typo, or a name the user's files won't have).
"""
import argparse
import glob
import os
import re
import sys
from collections import defaultdict

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))

# List size by library size (Christoph, 2026-12-12): 100 for libraries over
# ~700 games, 50 for 300-700, 20 for 100-300, 10 under 100.
SIZES = {
    "nes": 100, "snes": 100, "genesis": 100, "gb": 100, "gbc": 100, "gba": 100,
    "sgb": 100, "psx": 100, "saturn": 100, "arcade": 100, "amiga": 100, "c64": 100,
    "ao486": 100,
    "n64": 50, "sms": 50, "gg": 50, "tgfx16": 50, "tgfx16cd": 50, "atari2600": 50,
    "x68k": 50,
    "fds": 20, "megacd": 20, "neogeo": 20, "neogeocd": 20, "colecovision": 20,
    "intellivision": 20, "3do": 20, "cdi": 20, "amigacd32": 20, "wonderswan": 20,
    "s32x": 10, "jaguar": 10, "atari5200": 10, "atari7800": 10, "atarilynx": 10,
    "vectrex": 10, "wonderswancolor": 10, "stv": 10, "coco2": 10,
}

# File extension -> core, for the packs' best-of folders.
EXT = {
    "nes": "nes", "fds": "fds", "sfc": "snes", "smc": "snes", "md": "genesis",
    "gen": "genesis", "smd": "genesis", "32x": "s32x", "sms": "sms", "gg": "gg",
    "pce": "tgfx16", "gb": "gb", "gbc": "gbc", "gba": "gba", "z64": "n64",
    "n64": "n64", "v64": "n64", "a26": "atari2600", "a52": "atari5200",
    "a78": "atari7800", "lnx": "atarilynx", "col": "colecovision",
}
# .bin and .rom by pack.
PACK_DEFAULT = {"Mega EverDrive": "genesis", "Atari 2600": "atari2600",
                "Colecovision Atarimax": "colecovision", "Atari 5200": "atari5200"}

# A system that plays another's games shares its list.
SHARE = {"sgb": "gb"}

SKIP_LIST = re.compile(
    r"rare|expensive|cheapest|valuable|underrated|obscure|hidden|under the radar|"
    r"hardest|halloween|pack.?ins|japan|non-us|translated|paddle|mouse|undiscovered|"
    r"better on|lesser known|pushed|limits|hack|homebrew|supercharger|xante|64dd|"
    r"multiplayer|2-player|4 player|co-op", re.I)
GENRE = re.compile(
    r"platform|puzzle|run 'n|shmup|shoot|rpg|sports|racing|fighting|beat 'em|"
    r"strategy|action|baseball|basketball|boxing|football|golf|hockey|tennis|"
    r"wrestling|soccer|adventure", re.I)
# "001 - ", "01. ", "01.": a rank; "001 " only in a ranked list.
RANK = re.compile(r"^(\d{1,3})(?:\.\s*|\s+-\s+)")
RANK_SPACE = re.compile(r"^(\d{2,3})\s+")
TIE = re.compile(r"^\[Tie[\]}]\s*", re.I)
ENGLISH = re.compile(r"\((?:[^)]*\b(?:USA|World|Europe|UK|Australia|En)\b[^)]*)\)")


def title(name, ranked=False):
    """The file name before " (" or " [", without a rank prefix in a
    ranked list ("001 - ", "01. ", "001 ")."""
    name = TIE.sub("", name)
    name = RANK.sub("", name)
    if ranked:
        name = RANK_SPACE.sub("", name)
    for sep in (" (", " ["):
        i = name.find(sep)
        if i > 0:
            name = name[:i]
    return name.strip()


def key(s):
    """samd's TitleKey: an article No-Intro moved to the end put back, then
    letters and digits only, lower case."""
    s = s.replace("_", " ").strip().replace(": ", " - ")
    parts = []
    for p in s.split(" - "):
        for a in ("The", "A", "An"):
            if p.lower().endswith(", " + a.lower()):
                p = a + " " + p[: -len(a) - 2].strip()
        parts.append(p)
    s = " ".join(parts).lower().replace("&", "and")
    return "".join(c for c in s if c.isalnum())


def read_lines(path):
    if not os.path.exists(path):
        return []
    out = []
    with open(path, encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if line and not line.startswith("#"):
                out.append(line)
    return out


def header_lines(path):
    with open(path, encoding="utf-8") as f:
        return [l.rstrip("\n") for l in f if l.startswith("#")]


def pack_lists(smdb_dir):
    """{core: {list name: [(rank or None, file name, honourable)]}}"""
    out = defaultdict(lambda: defaultdict(list))
    for path in sorted(glob.glob(os.path.join(smdb_dir, "*SMDB.txt"))):
        with open(path, encoding="utf-8", errors="replace") as f:
            for line in f:
                cols = line.rstrip("\r\n").split("\t")
                if len(cols) < 2:
                    continue
                parts = cols[1].split("/")
                low = [p.lower() for p in parts]
                at = next((i for i, p in enumerate(low) if re.fullmatch(r"best.of lists", p)), None)
                if at is None or at + 2 >= len(parts):
                    continue
                folders, fname = parts[at + 1:-1], parts[-1]
                if fname.startswith("._"):  # macOS metadata
                    continue
                hon = any("honorable" in p.lower() for p in folders)
                lname = parts[0] + ": " + "/".join(p for p in folders if "honorable" not in p.lower())
                ext = fname.rsplit(".", 1)[-1].lower() if "." in fname else ""
                core = EXT.get(ext) or (PACK_DEFAULT.get(parts[0]) if ext in ("bin", "rom") else None)
                if not core:
                    continue
                crc = cols[4].strip().lower() if len(cols) > 4 else ""
                out[core][lname].append((fname, hon, crc))
    return out


def rank_pack(core, lists, used, have, by_crc):
    score = defaultdict(float)
    dropped = set()
    best_rank = {}
    names = {}
    for lname, entries in sorted(lists.items()):
        if SKIP_LIST.search(lname.split(": ", 1)[1]):
            continue
        w = 0.5 if GENRE.search(lname.split(": ", 1)[1]) else 1.0
        # A ranked list numbers (nearly) every file.
        def rank_of(f):
            f = TIE.sub("", f)
            m = RANK.match(f) or RANK_SPACE.match(f)
            return int(m.group(1)) if m else None
        ranked = sum(1 for f, _, _ in entries if rank_of(f)) >= 0.5 * len(entries)
        entries = [(rank_of(f) if ranked else None, f, h, c) for f, h, c in entries]
        n = max((r for r, _, _, _ in entries if r), default=0) or len(entries)
        seen = set()
        for rank, fname, hon, crc in entries:
            t = title(fname, ranked)
            if have and key(t) not in have and crc in by_crc:
                t = by_crc[crc]  # the file's No-Intro name, by its CRC
            k = key(t)
            if not k or k in seen:
                continue
            if have and k not in have:
                # a hack, a restoration, a typo: not a name users' files have
                dropped.add(t)
                continue
            seen.add(k)
            bonus = (n - rank + 1) / n if rank and n else 0.5
            s = w * (1 + bonus) * (0.5 if hon else 1.0)
            if not ENGLISH.search(fname):
                s *= 0.5
            score[k] += s
            if rank and not hon:
                best_rank[k] = min(best_rank.get(k, 999), rank)
            # the English name when there is one
            if k not in names or (ENGLISH.search(fname) and not names[k][1]):
                names[k] = (t, bool(ENGLISH.search(fname)))
            used.add(lname)
    order = sorted(score, key=lambda k: (-score[k], best_rank.get(k, 999), names[k][0].lower()))
    return [names[k][0] for k in order], sorted(dropped)


DATS = {
    "nes": ["no-intro/Nintendo - Nintendo Entertainment System.dat"],
    "fds": ["no-intro/Nintendo - Family Computer Disk System.dat"],
    "snes": ["no-intro/Nintendo - Super Nintendo Entertainment System.dat"],
    "genesis": ["no-intro/Sega - Mega Drive - Genesis.dat"],
    "s32x": ["no-intro/Sega - 32X.dat"],
    "sms": ["no-intro/Sega - Master System - Mark III.dat"],
    "gg": ["no-intro/Sega - Game Gear.dat"],
    "tgfx16": ["no-intro/NEC - PC Engine - TurboGrafx 16.dat", "no-intro/NEC - PC Engine SuperGrafx.dat"],
    "gb": ["no-intro/Nintendo - Game Boy.dat"],
    "gbc": ["no-intro/Nintendo - Game Boy Color.dat"],
    "gba": ["no-intro/Nintendo - Game Boy Advance.dat"],
    "n64": ["no-intro/Nintendo - Nintendo 64.dat"],
    "atari2600": ["no-intro/Atari - 2600.dat"],
    "atari5200": ["no-intro/Atari - 5200.dat"],
    "atari7800": ["no-intro/Atari - 7800.dat"],
    "atarilynx": ["no-intro/Atari - Lynx.dat"],
    "jaguar": ["no-intro/Atari - Jaguar.dat"],
    "colecovision": ["no-intro/Coleco - ColecoVision.dat"],
    "intellivision": ["no-intro/Mattel - Intellivision.dat"],
    "vectrex": ["no-intro/GCE - Vectrex.dat"],
    "wonderswan": ["no-intro/Bandai - WonderSwan.dat"],
    "wonderswancolor": ["no-intro/Bandai - WonderSwan Color.dat"],
    "c64": ["no-intro/Commodore - 64.dat"],
    "megacd": ["redump/Sega - Mega-CD - Sega CD.dat"],
    "saturn": ["redump/Sega - Saturn.dat"],
    "psx": ["redump/Sony - PlayStation.dat"],
    "tgfx16cd": ["redump/NEC - PC Engine CD - TurboGrafx-CD.dat"],
    "neogeocd": ["redump/SNK - Neo Geo CD.dat"],
    "3do": ["redump/The 3DO Company - 3DO.dat"],
    "cdi": ["redump/Philips - CD-i.dat"],
    "amigacd32": ["redump/Commodore - CD32.dat"],
}
# arcade: MiSTer's MRA names (a partial list: a miss is only reported)
ARCADE_TITLES = os.path.join(REPO, "tools", "kids_lists", "arcade_titles.txt")


def dat_keys(dats_dir, core):
    return dat_index(dats_dir, core)[0]


def dat_index(dats_dir, core):
    """The DAT's title keys, and its titles by ROM CRC32."""
    keys, by_crc = set(), {}
    if core == "arcade":
        return {key(title(l)) for l in read_lines(ARCADE_TITLES)}, by_crc
    for rel in DATS.get(core, []):
        p = os.path.join(dats_dir, rel)
        if not os.path.exists(p):
            continue
        with open(p, encoding="utf-8", errors="replace") as f:
            for line in f:
                m = re.match(r'\s*name "(.*)"', line)
                if m and not line.startswith("\t"):
                    keys.add(key(title(m.group(1))))
                m = re.match(r'\s*rom \( name "(.*?)"', line)
                if m:
                    t = title(m.group(1).rsplit(".", 1)[0])
                    keys.add(key(t))
                    c = re.search(r'crc ([0-9A-Fa-f]{8})', line)
                    if c:
                        by_crc.setdefault(c.group(1).lower(), t)
    return keys, by_crc


def entry_keys(line):
    return [key(n) for n in line.split("|") if key(n)]


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--smdb", help="the EverDrive Packs Lists Database's 'EverDrive Pack SMDBs' folder")
    ap.add_argument("--dats", help="libretro-database's metadat folder, to check the titles")
    ap.add_argument("--out", default=os.path.join(REPO, ".MiSTer_SAM", "SAM_Bestof"))
    a = ap.parse_args()

    packs = pack_lists(a.smdb) if a.smdb else {}
    if not packs:
        sys.exit("no pack lists: give --smdb (see --help)")
    os.makedirs(a.out, exist_ok=True)
    written = []
    for core in sorted(SIZES):
        n = SIZES[core]
        src = SHARE.get(core, core)
        manual = os.path.join(HERE, "manual", src + ".txt")
        veto = [key(v) for v in read_lines(os.path.join(HERE, "veto", src + ".txt"))]
        def vetoed(line):
            return any(k.startswith(v) for k in entry_keys(line) for v in veto)
        if os.path.exists(manual):
            entries = read_lines(manual)
            hl = header_lines(manual)
            at = next((i for i, l in enumerate(hl) if l.lower().startswith("# source")), len(hl))
            sources = hl[at:] or ["# Sources: see tools/bestof_lists/manual/%s.txt" % src]
            how = "hand-ranked from public rankings (tools/bestof_lists/manual/%s.txt)" % src
        elif src in packs:
            used = set()
            have, by_crc = dat_index(a.dats, src) if a.dats else (set(), {})
            ranked, dropped = rank_pack(src, packs[src], used, have, by_crc)
            if dropped:
                print(f"{core}: left out, not a No-Intro title: " + "; ".join(dropped))
            entries = read_lines(os.path.join(HERE, "add", src + ".txt")) + ranked + \
                read_lines(os.path.join(HERE, "extra", src + ".txt"))
            sources = ["# Sources: the Best-Of Lists folders of Smokemonster's EverDrive packs, as the",
                       "# EverDrive Packs Lists Database lists them (github.com/Aleyr/EverDrive-Packs-Lists-Database):"]
            sources += ["#   " + u for u in sorted(used)]
            how = "ranked by how many best-of lists name each game, and how high"
        else:
            print(f"{core}: no source, no list")
            continue
        out, seen = [], set()
        for e in entries:
            if " | " not in e and " ~ " in e:
                e = " | ".join([e] + [p.strip() for p in e.split(" ~ ")])
            ks = entry_keys(e)
            if not ks or vetoed(e) or any(k in seen for k in ks):
                continue
            seen.update(ks)
            out.append(e)
            if len(out) == n:
                break
        if a.dats and (core in DATS or core == "arcade"):
            have = dat_keys(a.dats, core)
            missing = [e for e in out if not any(k in have for k in entry_keys(e))]
            if missing:
                print(f"{core}: not in the DAT: " + "; ".join(missing))
        if len(out) < n:
            print(f"{core}: {len(out)} of {n} titles")
        with open(os.path.join(a.out, core + "_bestof.txt"), "w", encoding="utf-8", newline="\n") as f:
            f.write(f"# SAM best-of list for {core}: its top {n} games, best first, {how}.\n")
            f.write("# One exact title per line (the file name before \" (\" or \" [\"); \" | \" separates other\n")
            f.write("# names of one game. Generated by tools/bestof_lists/build_bestof_lists.py: don't edit;\n")
            f.write(f"# for your own list, write {core}_bestof_custom.txt beside this file.\n")
            for s in sources:
                f.write(s + "\n")
            for e in out:
                f.write(e + "\n")
        written.append(core + "_bestof.txt")
    with open(os.path.join(a.out, "index.txt"), "w", encoding="utf-8", newline="\n") as f:
        f.write("\n".join(written) + "\n")
    print(f"{len(written)} lists in {a.out}")


if __name__ == "__main__":
    main()
