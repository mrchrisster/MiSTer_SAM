#!/bin/bash
# Runs MiSTer_SAM_on.sh against samd in a fake /media/fat (as root, in a
# throwaway container, never on a MiSTer): start, single core, next,
# ignore, stop; then checks that no bind mount is left, Volume.dat is
# untouched and the engine's socket survived tmp_reset. It leaves the fake
# /media/fat behind.
# Usage: samd/test/bridge.sh   (from the repository root)
set -u
[ "$(id -u)" = 0 ] || { echo "run as root in a container"; exit 1; }
[ -e /media/fat/MiSTer ] && { echo "this looks like a MiSTer; refusing"; exit 1; }
M=/media/fat
reader=
cleanup() {
	killall -q samd; sleep 1
	[ -n "$reader" ] && kill "$reader" 2>/dev/null
	for m in $(grep -o " $M[^ ]*" /proc/mounts); do umount -l "$m"; done
	rm -f /dev/MiSTer_cmd /tmp/SAM_* /tmp/samd.log /tmp/CORENAME /tmp/mister_cmd.log
	rm -rf /tmp/.SAM_List /tmp/.SAM_tmp
}
fail() { echo "FAIL: $*"; tail -20 /tmp/samd.log; cleanup; exit 1; }
cleanup
mkdir -p $M/Scripts/.MiSTer_SAM/inputs $M/Scripts/.MiSTer_SAM/SAM_Gamelists $M/games/NES $M/games/SNES $M/config $M/Bootrom
rm -f $M/Scripts/.MiSTer_SAM/SAM_Gamelists/*
(cd samd && go build -o $M/Scripts/.MiSTer_SAM/samd ./cmd/samd) || exit 1
cp MiSTer_SAM_on.sh $M/Scripts/
cp .MiSTer_SAM/MiSTer_SAM.default.ini $M/Scripts/MiSTer_SAM.ini
cp .MiSTer_SAM/inputs/* $M/Scripts/.MiSTer_SAM/inputs/ 2>/dev/null
touch $M/Scripts/.MiSTer_SAM/samindex $M/Scripts/.MiSTer_SAM/MiSTer_SAM_MCP $M/menu.rbf
sed -i 's/^corelist=.*/corelist="nes,snes"/; s/^gametimer=.*/gametimer=30/; s/^samtimeout=.*/samtimeout=600/' $M/Scripts/MiSTer_SAM.ini
for g in Mario Zelda Metroid; do echo x >"$M/games/NES/$g.nes"; done
echo x >"$M/games/SNES/F-Zero.sfc"
printf '\x02' >$M/config/Volume.dat
echo x >$M/Bootrom/boot.rom
mkfifo /dev/MiSTer_cmd
# A fake Main: logs commands and, like Main restarting into a core,
# rewrites CORENAME on load_core (samd checks that every launch happened).
(while true; do
	while IFS= read -r l; do
		echo "$l" >>/tmp/mister_cmd.log
		case $l in
		"load_core "*menu.rbf) echo MENU >/tmp/CORENAME ;;
		"load_core "*) echo GAME >/tmp/CORENAME ;;
		esac
	done </dev/MiSTer_cmd
done) </dev/null >/dev/null 2>&1 &
reader=$!
echo MENU >/tmp/CORENAME
S=$M/Scripts/.MiSTer_SAM/samd
sam() { (cd $M/Scripts && bash ./MiSTer_SAM_on.sh "$@" >/dev/null 2>&1); }
field() { $S status | sed -n "s/.*\"$1\":\"\{0,1\}\([^\",}]*\).*/\1/p"; }

sam start; sleep 1
[ "$(field active)" = true ] || fail "start: not running"
[ "$(grep -c " $M" /proc/mounts)" = 2 ] || fail "start: expected the mute and boot ROM binds"
sam nes; sleep 1
[ "$(field core)" = nes ] || fail "single core: $(field core)"
first=$(field path)
sam next; sleep 1
{ [ "$(field core)" = nes ] && [ "$(field path)" != "$first" ]; } || fail "next on single core"
sam ignore; sleep 1
grep -q . $M/Scripts/.MiSTer_SAM/SAM_Gamelists/nes_excludelist.txt || fail "ignore"
# Game Roulette: the menu writes the overlay and runs start while SAM runs.
printf 'gametimer=300\nmute=no\nlistenjoy=No\n' >/tmp/.SAM_tmp/gameroulette.ini
sam start; sleep 1
[ "$(field remaining)" -gt 250 ] || fail "roulette start did not restart with its timer: $(field remaining)"
grep -q " $M/config/Volume.dat" /proc/mounts && fail "roulette muted"
sam stop
[ -e /tmp/.SAM_tmp/gameroulette.ini ] && fail "roulette overlay left after stop"
sam start; sleep 1
[ "$(field remaining)" -le 30 ] || fail "back to normal after roulette: $(field remaining)"
sam stop
[ "$(field active)" = false ] || fail "stop: still running"
grep -q " $M" /proc/mounts && fail "stop: binds left: $(grep " $M" /proc/mounts)"
[ "$(od -An -tx1 $M/config/Volume.dat | tr -d ' ')" = 02 ] || fail "Volume.dat changed"
[ -S /tmp/.SAM_tmp/samd.sock ] || fail "tmp_reset removed the engine's socket"
grep -q "load_core /media/fat/menu.rbf" /tmp/mister_cmd.log || fail "menu not loaded"
echo PASS
cleanup
