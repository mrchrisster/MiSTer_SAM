#!/bin/bash
# SAM active latency profile. Issues next/stop/start to SAM and times them.
S=/media/fat/Scripts; R=$S/.MiSTer_SAM; O=/tmp/samperf; mkdir -p $O
ms() { awk -v a=$1 -v b=$2 'BEGIN{printf "%.0f", (b-a)*1000}'; }
now() { echo $EPOCHREALTIME; }
echo "== date"; date; uptime
echo "== xtrace of runtime load (correct PS4)"
bash -c "PS4='+ \$EPOCHREALTIME \${BASH_SOURCE[0]##*/}:\${LINENO} '; set -x; SAM_ROOT=$R; source $S/MiSTer_SAM_on.sh --source-only" > /dev/null 2> $O/xtrace_runtime.txt
wc -l $O/xtrace_runtime.txt
echo "== per-process CPU over 20s (jiffies, 100/s)"
snap() { for d in /proc/[0-9]*; do read -r l < $d/stat 2>/dev/null || continue; p=${l%% *}; r=${l##*) }; set -- $r; echo "$p ${12} ${13} $(tr '\0' ' ' < $d/cmdline 2>/dev/null | cut -c1-110)"; done; }
snap > $O/cpu_a; read -r c1 < /proc/stat; sleep 20; snap > $O/cpu_b; read -r c2 < /proc/stat
echo "total /proc/stat a: $c1"; echo "total /proc/stat b: $c2"
awk 'NR==FNR{u[$1]=$2+$3; next} ($1 in u){d=$2+$3-u[$1]; if(d>0){$2="";$3=""; printf "%5d %s\n", d, $0}}' $O/cpu_a $O/cpu_b | sort -rn | head -15
echo "== watcher + command latency"
# watcher logs any change of these files with timestamps
watch() {
  local f last=() i v
  local files=(/tmp/.SAM_tmp/session-owner /tmp/SAM_Game.txt /tmp/CORENAME /tmp/FULLPATH /tmp/STARTPATH /tmp/CURRENTPATH)
  while [[ -e $O/watch.on ]]; do
    for i in "${!files[@]}"; do
      v=$(tr '\n' ' ' < "${files[$i]}" 2>/dev/null)
      if [[ "$v" != "${last[$i]}" ]]; then last[$i]=$v; echo "$EPOCHREALTIME ${files[$i]##*/} $v"; fi
    done
    sleep 0.02
  done
}
: > $O/watch.on; watch > $O/watch.log 2>&1 & WP=$!
waitplaying() { local t=0; while ! grep -q phase=playing /tmp/.SAM_tmp/session-owner 2>/dev/null; do sleep 0.1; t=$((t+1)); ((t<600)) || { echo "timeout waiting playing"; return 1; }; done; }
cmd() { local a=$(now); echo "$a CMD $*" >> $O/watch.log; SAM_EXIT_TRACE=$O/exit_trace.txt bash $S/MiSTer_SAM_on.sh "$@" > $O/cmd_out.txt 2>&1; local rc=$?; local b=$(now); echo "$b RET rc=$rc $*" >> $O/watch.log; echo "CMD $* rc=$rc $(ms $a $b) ms  out: $(tr '\n' '|' < $O/cmd_out.txt | cut -c1-200)"; }
sleep 1
cat /tmp/.SAM_tmp/session-owner
cmd status
for i in 1 2 3; do waitplaying; sleep 8; cmd next; done
waitplaying; sleep 8; cmd stop
sleep 5; cat /tmp/.SAM_tmp/session-owner 2>&1
cmd start
waitplaying; sleep 8; cmd next
waitplaying; sleep 8; cmd skip
waitplaying; sleep 3
rm -f $O/watch.on; wait $WP
echo "== watch log"; cat $O/watch.log
echo "== exit trace"; cat $O/exit_trace.txt 2>&1 | tail -80
echo "== SAM game log"; tail -15 /tmp/SAM_Games.log 2>/dev/null
echo "== tmux SAM pane"; tmux capture-pane -p -t SAM 2>&1 | tail -30
echo DONE
