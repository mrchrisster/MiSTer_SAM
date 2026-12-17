#!/bin/bash
# Autoplay (SAM's line in user-startup.sh) against a fake /media/fat (as
# root, in a throwaway container, never on a MiSTer): Enable and Disable,
# the menu's status, the Setup script's check, and autoplay_check, which
# puts the line back only when the ini says autoplay="Yes".
# Usage: samd/test/autoplay.sh   (from the repository root)
set -u
[ "$(id -u)" = 0 ] || { echo "run as root in a container"; exit 1; }
[ -e /media/fat/MiSTer ] && { echo "this looks like a MiSTer; refusing"; exit 1; }
REPO=$(pwd)
M=/media/fat
US=$M/linux/user-startup.sh
LINE='[[ -e /media/fat/Scripts/.MiSTer_SAM/MiSTer_SAM_init ]] && /media/fat/Scripts/.MiSTer_SAM/MiSTer_SAM_init $1 &'
fails=0
fail() { echo "FAIL: $*"; fails=$((fails + 1)); }
ok() { echo "ok:   $*"; }

setup() {
	rm -rf $M /tmp/samd.log
	mkdir -p $M/Scripts/.MiSTer_SAM $M/linux $M/bin
	cp "$REPO/.MiSTer_SAM/MiSTer_SAM.default.ini" $M/Scripts/MiSTer_SAM.ini
	cp "$REPO/.MiSTer_SAM/MiSTer_SAM.default.ini" $M/Scripts/.MiSTer_SAM/
	cp "$REPO/Super_Attract_Mode_Setup.sh" $M/Scripts/
	# Enable ends by starting SAM through the installed script: a stub that
	# records how it was called.
	printf '#!/bin/sh\necho "$*" >> /tmp/sam_stub.calls\n' > $M/Scripts/MiSTer_SAM_on.sh
	chmod +x $M/Scripts/*.sh
	rm -f /tmp/sam_stub.calls
}
ini_autoplay() { sed -n 's/^autoplay="\{0,1\}\([^"]*\).*/\1/p' $M/Scripts/MiSTer_SAM.ini | head -1; }
set_ini() { sed -i "s/^autoplay=.*/autoplay=\"$1\"/" $M/Scripts/MiSTer_SAM.ini; }
# sam FUNCTION...: runs SAM's own functions from the repository's script.
sam() { (cd $M/Scripts && bash -c 'source "$0" --source-only >/dev/null 2>&1; "$@"' "$REPO/MiSTer_SAM_on.sh" "$@"); }
active() { tr -d '\r' < $US | grep -c '^\[\[ -e /media/fat/Scripts/.MiSTer_SAM/MiSTer_SAM_init \]\]'; }

# --- Enable ---
setup
rm -f $US
sam sam_enable >/dev/null 2>&1
[ "$(head -1 $US 2>/dev/null)" = '#!/bin/sh' ] && [ "$(active)" = 1 ] && ok "enable makes a missing file, with #!/bin/sh and the line" || fail "enable on a missing file: $(cat $US 2>&1)"
[ "$(ini_autoplay)" = Yes ] && ok "enable records autoplay=Yes" || fail "enable recorded '$(ini_autoplay)'"
grep -q '^start' /tmp/sam_stub.calls 2>/dev/null && ok "enable starts SAM" || fail "enable did not start SAM"

setup
printf '#!/bin/sh\n\n# Startup MiSTer_SAM - Super Attract Mode\n\necho hi\n' > $US
sam sam_enable >/dev/null 2>&1
[ "$(active)" = 1 ] && [ "$(grep -ci 'Startup MiSTer_SAM' $US)" = 1 ] && grep -q '^echo hi$' $US && ok "a comment alone is not Autoplay: enable adds the line, once" || fail "comment-only file: $(cat $US)"

setup
printf '#!/bin/sh\r\necho "***" $1 "***"\r\n# MiSTer Monitor\r\nbash /media/fat/Scripts/MiSTer_Monitor.sh start\r\n' > $US
sam sam_enable >/dev/null 2>&1
grep -q $'\r' $US && fail "Windows line endings left" || ok "enable takes Windows line endings out"
[ "$(sed -n 4p $US)" = "$LINE" ] && [ "$(grep -n 'MiSTer_Monitor.sh start' $US | cut -d: -f1)" -gt 4 ] && ok "the line goes first, above a command that may not return" || fail "line placement: $(cat -A $US)"
grep -q '^echo "\*\*\*" \$1 "\*\*\*"$' $US && ok "other lines kept" || fail "other lines lost: $(cat $US)"

setup
printf '\357\273\277#!/bin/sh\necho hi\n' > $US
sam sam_enable >/dev/null 2>&1
[ "$(head -c 9 $US)" = '#!/bin/sh' ] && [ "$(active)" = 1 ] && ok "enable takes a byte order mark out" || fail "BOM: $(head -c 20 $US | od -c | head -2)"

setup
printf '#!/bin/sh\necho hi\n' > $US
mkdir -p "$US.sam"   # the rewrite's temp file cannot be written
out=$(sam sam_enable 2>&1); rc=$?
rmdir "$US.sam"
{ [ $rc != 0 ] && [[ "$out" == *"Autoplay is NOT on"* ]] && ! grep -q '^start' /tmp/sam_stub.calls 2>/dev/null; } && ok "an unwritable file: enable says so and fails" || fail "unwritable: rc $rc, $out"
[ "$(ini_autoplay)" = "" ] && ok "...and records nothing" || fail "unwritable recorded '$(ini_autoplay)'"

setup
printf '#!/bin/sh\n\n# Startup MiSTer_SAM - Super Attract Mode\n%s\n' "$LINE" > $US
cp $US /tmp/us.before
sam sam_enable >/dev/null 2>&1
cmp -s $US /tmp/us.before && ok "enable leaves a working file alone" || fail "enable rewrote a working file"

# --- Disable ---
setup
printf '#!/bin/sh\n%s\n\n# Startup MiSTer_SAM - Super Attract Mode\n%s\n[[ -e /x/mister_sam_init ]] && /x/mister_sam_init &\n' "zaparoo -service \$1" "$LINE" > $US
sam sam_disable >/dev/null 2>&1
! grep -qi mister_sam $US && grep -q '^zaparoo -service' $US && ok "disable takes every SAM line out, in any case, and keeps the rest" || fail "disable: $(cat $US)"
[ "$(ini_autoplay)" = No ] && ok "disable records autoplay=No" || fail "disable recorded '$(ini_autoplay)'"

# --- autoplay_check ---
setup
printf '#!/bin/sh\necho "***" $1 "***"\n' > $US
set_ini Yes
sam autoplay_check
[ "$(active)" = 1 ] && ok "line missing, autoplay=Yes: put back" || fail "not put back: $(cat $US)"
grep -q 'another program took it out' /tmp/samd.log 2>/dev/null && ok "...and logged" || fail "restore not logged"

setup
printf '#!/bin/sh\necho "***" $1 "***"\n' > $US
cp $US /tmp/us.before
set_ini No
sam autoplay_check
cmp -s $US /tmp/us.before && ok "line missing, autoplay=No: left off" || fail "turned on against the user's choice"

setup
printf '#!/bin/sh\necho "***" $1 "***"\n' > $US
cp $US /tmp/us.before
sam autoplay_check
{ cmp -s $US /tmp/us.before && [ "$(ini_autoplay)" = "" ]; } && ok "line missing, nothing recorded, no menu: left off, nothing recorded" || fail "unrecorded install changed: $(cat $US), autoplay='$(ini_autoplay)'"

setup
printf '#!/bin/sh\n\n# Startup MiSTer_SAM - Super Attract Mode\n%s\n' "$LINE" > $US
cp $US /tmp/us.before
sam autoplay_check
{ cmp -s $US /tmp/us.before && [ "$(ini_autoplay)" = Yes ]; } && ok "line there, nothing recorded: recorded Yes, file untouched" || fail "on + empty: autoplay='$(ini_autoplay)'"

setup
printf '#!/bin/sh\r\n%s\r\n' "$LINE" > $US
sam autoplay_check
{ ! grep -q $'\r' $US && [ "$(active)" = 1 ] && [ "$(ini_autoplay)" = Yes ]; } && ok "a line the boot cannot run (CRLF): repaired" || fail "CRLF not repaired: $(cat -A $US)"

setup
printf '#!/bin/sh\r\n%s\r\n' "$LINE" > $US
cp $US /tmp/us.before
set_ini No
sam autoplay_check
cmp -s $US /tmp/us.before && ok "CRLF with autoplay=No: left alone" || fail "CRLF + No rewritten"

# The menu's one question (a terminal and dialog; a stub dialog answers).
for answer in 0 1; do
	setup
	printf '#!/bin/sh\necho hi\n' > $US
	printf '#!/bin/sh\nexit %s\n' $answer > $M/bin/dialog; chmod +x $M/bin/dialog
	PATH=$M/bin:$PATH script -qec "bash -c 'cd $M/Scripts; source $REPO/MiSTer_SAM_on.sh --source-only >/dev/null 2>&1; autoplay_check ask'" /dev/null >/dev/null 2>&1
	if [ $answer = 0 ]; then
		{ [ "$(active)" = 1 ] && [ "$(ini_autoplay)" = Yes ]; } && ok "asked once, Yes: on and recorded" || fail "ask Yes: autoplay='$(ini_autoplay)', $(cat $US)"
	else
		{ [ "$(active)" = 0 ] && [ "$(ini_autoplay)" = No ]; } && ok "asked once, No: off and recorded (not asked again)" || fail "ask No: autoplay='$(ini_autoplay)'"
	fi
done

# The line there but autoplay="No" (the ini edited, or an old line left
# behind): the user's choice wins, the line goes (2026-12-17: it was
# recorded Yes instead, turning Autoplay back on).
setup
printf '#!/bin/sh\n%s\n' "$LINE" > $US
set_ini No
sam autoplay_check
{ [ "$(active)" = 0 ] && [ "$(ini_autoplay)" = No ]; } && ok "line there, autoplay=No: taken out, No kept" || fail "on + No: active=$(active) autoplay='$(ini_autoplay)'"

# --- The menu's status and the Setup script's check ---
setup
status() { sam sam_menu_status 2>/dev/null | sed -n 2p; }
printf '#!/bin/sh\n# Startup MiSTer_SAM - Super Attract Mode\n#%s\n' "$LINE" > $US
[[ "$(status)" == *"AUTOPLAY OFF"* ]] && ok "menu: a commented-out line shows OFF" || fail "menu shows '$(status)' for a commented-out line"
printf '#!/bin/sh\n%s\n' "$LINE" > $US
[[ "$(status)" == *"AUTOPLAY ON"* ]] && ok "menu: an active line shows ON" || fail "menu shows '$(status)' for an active line"

# Setup never turns Autoplay on by itself: it runs "setup" (finish the
# install, open the menu, which asks only when nothing is recorded), with
# the line or without (2026-12-17: it ran enable, against a user's Off).
for us in '#!/bin/sh\n# Startup MiSTer_SAM - Super Attract Mode\n' "#!/bin/sh\n${LINE}\n"; do
	printf "${us}" > $US
	rm -f /tmp/sam_stub.calls
	bash $M/Scripts/Super_Attract_Mode_Setup.sh </dev/null >/dev/null 2>&1
	[ "$(cat /tmp/sam_stub.calls 2>/dev/null)" = setup ] && ok "Setup runs setup, never enable" || fail "Setup ran '$(cat /tmp/sam_stub.calls 2>/dev/null)'"
done

rm -rf $M /tmp/sam_stub.calls /tmp/us.before
if [ $fails = 0 ]; then echo PASS; else echo "FAILED: $fails"; exit 1; fi
