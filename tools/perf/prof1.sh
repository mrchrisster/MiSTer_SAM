#!/bin/bash
# SAM read-only baseline profile. Does not start/stop SAM or touch any game.
S=/media/fat/Scripts; R=$S/.MiSTer_SAM
t() { local a=$EPOCHREALTIME; "$@" >/dev/null 2>&1; local rc=$?; local b=$EPOCHREALTIME; printf '%-70s rc=%s %6.0f ms\n' "$*" $rc "$(awk -v a=$a -v b=$b 'BEGIN{print (b-a)*1000}')"; }
echo "== system"; uname -a; uptime; free -m; python3 --version; bash --version | head -1; date
echo "== top cpu"; top -b -n 1 | head -25
echo "== sam state"; ls -la /tmp/.SAM_tmp/ 2>&1 | head -40; cat /tmp/.SAM_tmp/session-owner 2>&1; tmux ls 2>&1
cat $R/release-branch 2>/dev/null; ls -la --time-style=full-iso $R | head -60
echo "== md5 of installed files"; (cd $R && find . -type f \( -name '*.sh' -o -name '*.py' -o -name '*.json' \) ! -name '*.bak*' | sort | xargs md5sum) ; md5sum $S/MiSTer_SAM_on.sh
echo "== python startup"
for i in 1 2 3; do
t python3 -c pass
t python3 -S -c pass
t python3 -I -S -c pass
done
cd $R
for i in 1 2 3; do
t python3 -c 'import sam.commands'
t python3 -c 'import json'
t python3 -c 'import subprocess'
t python3 samctl.py
done
echo "== python import time samctl status"; python3 -X importtime samctl.py status 2>&1 >/dev/null | sort -t'|' -k2 -n | tail -25
echo "== CLI status"
for i in 1 2 3; do t bash $S/MiSTer_SAM_on.sh status; done
echo "== bash runtime load (no dispatch)"
for i in 1 2 3; do t bash -c "SAM_ROOT=$R bash $S/MiSTer_SAM_on.sh --source-only"; done
echo "== bash ui load"
for i in 1 2; do t bash -c "export SAM_ROOT=$R; sam_root=$R; source $R/lib/caller.sh; sam_caller_paths; sam_caller_ui"; done
echo "== xtrace runtime load"
PS4='+ $EPOCHREALTIME ${BASH_SOURCE[0]##*/}:${LINENO} ' SAM_ROOT=$R bash -x $S/MiSTer_SAM_on.sh --source-only 2>/tmp/samperf_xtrace.txt >/dev/null
wc -l /tmp/samperf_xtrace.txt
echo "== MCP / processes"; ps -eo pid,ppid,etime,time,args | grep -Ei 'sam|mcp|tmux|python|zaparoo' | grep -v grep
echo "== samwatch tail"; tail -5 $S/.config/samwatch.log 2>&1
echo DONE
