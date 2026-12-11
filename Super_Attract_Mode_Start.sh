#!/bin/bash
# Super Attract Mode: start now.
# Starts SAM once, for those who run it by hand. Turns on no autoplay and
# changes no setting. (It replaced MiSTer_SAM_start.sh, 2026-12.)
sam=/media/fat/Scripts/MiSTer_SAM_on.sh
if [ ! -x "${sam}" ]; then
	echo "Super Attract Mode is not installed: ${sam} is missing."
	echo "Enable MiSTer Super Attract Mode in update_all and run it again."
	sleep 10
	exit 1
fi
exec "${sam}" start
