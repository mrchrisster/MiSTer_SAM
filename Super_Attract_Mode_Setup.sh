#!/bin/bash
# Super Attract Mode: setup.
# For new users who installed SAM with update_all and never opened Scripts.
# Finishes the install (anything update_all doesn't ship, such as
# MiSTer_SAM.ini and the controller maps; a full download if SAM's engine is
# missing) and opens SAM's menu. The menu asks once whether to turn Autoplay
# on, only when no choice is recorded yet; it never turns Autoplay on by
# itself. (It ran "enable" when Autoplay was off, which turned Autoplay back
# on for users who had turned it off and used this to start SAM: 2026-12-17.)
sam=/media/fat/Scripts/MiSTer_SAM_on.sh
if [ ! -x "${sam}" ]; then
	echo "Super Attract Mode is not installed: ${sam} is missing."
	echo "Enable MiSTer Super Attract Mode in update_all and run it again."
	sleep 10
	exit 1
fi
exec "${sam}" setup
