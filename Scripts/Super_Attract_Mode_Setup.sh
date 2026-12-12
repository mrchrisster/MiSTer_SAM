#!/bin/bash
# Super Attract Mode: setup.
# For new users who installed SAM with update_all and never opened Scripts.
# - Autoplay off (no SAM line in user-startup.sh, as the menu checks): one
#   run finishes the install (anything update_all doesn't ship, such as
#   MiSTer_SAM.ini and the controller maps; a full download if SAM's engine
#   is missing), turns on autoplay (SAM starts by itself after a while idle
#   on the MiSTer menu) and starts SAM once to show it works. Same as
#   MiSTer_SAM_on.sh enable.
# - Autoplay already on: SAM is set up, so this opens SAM's menu.
sam=/media/fat/Scripts/MiSTer_SAM_on.sh
if [ ! -x "${sam}" ]; then
	echo "Super Attract Mode is not installed: ${sam} is missing."
	echo "Enable MiSTer Super Attract Mode in update_all and run it again."
	sleep 10
	exit 1
fi
# On: an active line that starts SAM's init (a comment naming SAM is not).
if tr -d '\r' < /media/fat/linux/user-startup.sh 2>/dev/null | grep -qiE '^[^#]*mister_sam_init'; then
	exec "${sam}"
fi
exec "${sam}" enable
