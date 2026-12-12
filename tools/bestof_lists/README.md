# Best-of lists

`build_bestof_lists.py` writes `.MiSTer_SAM/SAM_Bestof/<core>_bestof.txt` (and
`index.txt`), the lists samd plays in Best of mode (`mode=bestof`). Rebuild after
editing anything here:

```sh
git clone --depth 1 https://github.com/Aleyr/EverDrive-Packs-Lists-Database /tmp/edp
git clone --depth 1 --filter=blob:none --sparse https://github.com/libretro/libretro-database /tmp/lrdb
git -C /tmp/lrdb sparse-checkout set metadat/no-intro metadat/redump
python3 tools/bestof_lists/build_bestof_lists.py --smdb "/tmp/edp/EverDrive Pack SMDBs" --dats /tmp/lrdb/metadat
```

- **List size** by library size (Christoph, 2026-12-12): 100 for libraries over
  ~700 games, 50 for 300-700, 20 for 100-300, 10 under 100 (`SIZES`).
- **EverDrive packs** (NES, SNES, Genesis, 32X, SMS, Game Gear, TG16, GB, GBC, GBA,
  N64, Atari 2600/5200/7800, ColecoVision): the packs' *Best-Of Lists* folders, as the
  EverDrive Packs Lists Database's SMDB files list them. A title scores in every
  general list it is on, more the higher it ranks; genre lists and honourable mentions
  count half, games with no English release half, and lists about rarity, price,
  difficulty, obscurity, hardware tricks, hacks or multiplayer not at all. A name not
  in No-Intro is looked up by the file's CRC, and left out (reported) if that fails
  too: hacks, restorations and typos.
- **`manual/<core>.txt`**: ranked by hand for the systems no pack covers, its header
  naming the public rankings it follows. A manual list for a pack system replaces the
  pack ranking.
- **`add/<core>.txt`** puts titles at the top of a pack list, **`extra/<core>.txt`**
  fills one the packs leave short (GBC), **`veto/<core>.txt`** keeps titles out (a line
  also vetoes titles starting with it).
- `sgb` shares `gb`'s list. A No-Intro title with two names (`Combat ~ Tank-Plus`) is
  written with each name after ` | ` too.
- `--dats` reports every title not in the system's No-Intro / Redump DAT (arcade: the
  MRA names in `../kids_lists/arcade_titles.txt`, a partial list). C64 tape names,
  arcade MRAs and systems without a DAT (Amiga, DOS, X68000, CoCo) are checked by hand.
