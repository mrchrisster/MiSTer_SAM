#!/bin/bash
# Compare the installed samindex with samd's indexer, core by core.
# Writes only under /tmp/samindex-compare; changes nothing else.
# Usage: compare-samindex.sh /path/to/samd [old samindex]
samd="${1:?path to samd}"
old="${2:-/media/fat/Scripts/.MiSTer_SAM/samindex}"
cores="3do amigacd32 atari2600 atari5200 atari7800 atarilynx c64 cdi coco2 colecovision intellivision fds gb gbc gba genesis gg jaguar megacd n64 neogeo neogeocd nes s32x saturn sgb sms snes tgfx16 tgfx16cd vectrex wonderswan wonderswancolor psx"
base=/tmp/samindex-compare
rm -rf "$base"; mkdir -p "$base/old" "$base/new"
printf "%-16s %8s %8s %8s %8s  %s\n" core old new only-old only-new "time old/new (s)"
for c in $cores; do
  t0=$(date +%s.%N); "$old" -q -s "$c" -o "$base/old" >/dev/null 2>&1; ro=$?
  t1=$(date +%s.%N); "$samd" index -q -s "$c" -o "$base/new" >/dev/null 2>"$base/$c.err"; rn=$?
  t2=$(date +%s.%N)
  fo="$base/old/${c}_gamelist.txt"; fn="$base/new/${c}_gamelist.txt"
  touch "$fo" "$fn"
  sort -u "$fo" -o "$fo.s"; sort -u "$fn" -o "$fn.s"
  comm -23 "$fo.s" "$fn.s" > "$base/$c.only-old"; comm -13 "$fo.s" "$fn.s" > "$base/$c.only-new"
  printf "%-16s %8d %8d %8d %8d  %s/%s rc %s/%s\n" "$c" "$(wc -l <"$fo.s")" "$(wc -l <"$fn.s")" \
    "$(wc -l <"$base/$c.only-old")" "$(wc -l <"$base/$c.only-new")" \
    "$(echo "$t1 - $t0" | bc 2>/dev/null || echo ?)" "$(echo "$t2 - $t1" | bc 2>/dev/null || echo ?)" "$ro" "$rn"
done
echo "Details: $base/<core>.only-old and .only-new"
echo -n "detect amiga: old "; "$old" -q -s amiga -d; echo -n "              new "; "$samd" index -q -s amiga -d
