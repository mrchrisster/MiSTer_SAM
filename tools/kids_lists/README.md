# Kids lists

`build_kids_lists.py` writes `.MiSTer_SAM/SAM_Rated/<core>_rated.txt`, the titles
samd plays in kids mode (`rating=kids`). Rebuild after editing anything here:

```sh
git clone --depth 1 https://github.com/libretro/libretro-database /tmp/libretro-database
python3 tools/kids_lists/build_kids_lists.py --libretro /tmp/libretro-database
```

- A list line is an exact game title: the file name before ` (` or ` [`.
  samd ignores case, `_` versus space and `: ` versus ` - `.
- **Ratings**: libretro-database `metadat/esrb` (CC BY-SA 4.0). A title goes in
  when its ESRB ratings are E or EC; E10+, T, M or AO keep it out. libretro's K-A is ignored (it rates Mortal Kombat II K-A), and the words in `veto/_all.txt` keep a title out on every core.
- **`manual/<core>.txt`**: hand-picked titles (the lists SAM shipped before).
  An entry also names titles that start with it ("Mega Man" -> "Mega Man 2"),
  unless a rating or a veto keeps them out.
- **`veto/<core>.txt`**: titles that must stay out though no source here rates
  them; a line also vetoes titles starting with it.
- **`arcade_titles.txt`**: the MRA names in MiSTer's Distribution `_Arcade`
  folder, used to expand arcade entries.

Not yet used: Wikidata (CC0; ratings for PlayStation, Saturn, 3DO, CD-i, C64,
DOS and arcade) and IGDB. `*_mature.txt` lists are not touched.
