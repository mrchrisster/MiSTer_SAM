#!/bin/bash
# Read-only snapshot of a stuck SAM stop.
T=/tmp/.SAM_tmp
echo "== date"; date
echo "== owner"; cat $T/session-owner; ls -la $T
pid=$(sed -n 's/^pid=//p' $T/session-owner)
echo "== process tree"
for d in /proc/[0-9]*; do p=${d#/proc/}; read -r l < $d/stat 2>/dev/null || continue; r=${l##*) }; set -- $r; echo "$p ppid=$2 st=$1 wchan=$(cat $d/wchan 2>/dev/null) $(tr '\0' ' ' < $d/cmdline 2>/dev/null | cut -c1-160)"; done | grep -Ei 'sam|tmux|dialog|mbc|sleep|timeout|mplayer|python' | grep -v prof3
echo "== session dir"
for s in $T/session-*/; do echo "-- $s"; ls -laR $s | head -60; for f in $s*; do [ -f "$f" ] && [ $(stat -c %s "$f") -lt 2000 ] && { echo "--- $f"; cat "$f"; }; done; done
echo "== small runtime files"
for f in $T/volume-restore $T/menu-audio-complete $T/menu-audio-owner $T/tty_currentinfo /tmp/SAM_state; do echo "--- $f"; cat $f 2>&1; done
echo "== diagnostics"; ls -la $T/diagnostics; for f in $T/diagnostics/*; do echo "--- $f"; tail -40 "$f"; done
echo "== control"; ls -la /tmp/mister_sam_control 2>&1; cat /tmp/mister_sam_control/*.json 2>&1 | head -40
echo "== menu locks"; ls -la /tmp/ | grep -i sam
echo "== mounts"; grep -E 'Volume|Bootrom|boot[0-9]|SAM' /proc/mounts
echo "== tmux"; tmux ls 2>&1
echo "== preparation log"; tail -30 $T/session-*/preparation.log 2>&1
echo DONE
