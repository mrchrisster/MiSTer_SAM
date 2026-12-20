#!/bin/bash

# https://github.com/mrchrisster/MiSTer_SAM/
# Copyright (c) 2023 by mrchrisster and Mellified

# This program is free software: you can redistribute it and/or modify
# it under the terms of the GNU General Public License as published by
# the Free Software Foundation, either version 3 of the License, or
# (at your option) any later version.

# This program is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
# GNU General Public License for more details.

# Description
# This cycles through arcade and console cores periodically
# Games are randomly pulled from their respective folders

# ======== Credits ========
# Original concept and implementation: mrchrisster
# Script layout & watchdog functionality: Mellified 
# tty2oled submodule: Paradox
# Indexing tool: wizzomafizzo
#
# Thanks for the contributions and support:
# pocomane, kaloun34, redsteakraw, RetroDriven, woelper, LamerDeluxe, InquisitiveCoder, syntax_x, Sigismond, theypsilon
# tty2oled improvements by venice

# TODO implement playcurrentgame for amiga
# SAM is immune to the signal sent when detaching from tmux
trap '' SIGHUP

# ======== INI VARIABLES ========
# Change these in the INI file
# ini_subfolder VAR KEY: VAR is "/media/fat/config/" plus the first KEY=
# value in MiSTer.ini (quotes removed, // made /, spaces trimmed), or empty.
function ini_subfolder() {
	local -n out="${1}"
	local key="${2}" line v
	out=""
	[ -r "${ini_file}" ] || return 0
	while IFS= read -r line || [ -n "${line}" ]; do
		[[ "${line}" =~ ^${key}[[:space:]]*= ]] || continue
		v="${line#*=}"
		v="${v%%=*}"
		v="/media/fat/config/${v}"
		v="${v//\"/}"
		v="${v//\/\//\/}"
		v="${v#"${v%%[![:space:]]*}"}"
		v="${v%"${v##*[![:space:]]}"}"
		out="${v}"
		return 0
	done < "${ini_file}"
}

function init_vars() {
	declare -g mrsampath="/media/fat/Scripts/.MiSTer_SAM"
	declare -g misterpath="/media/fat"
	declare -g mrsamtmp="/tmp/.SAM_tmp"
	# Save our PID and process
	declare -g sampid="${$}"
	declare -g samprocess
	samprocess="${0##*/}"
	declare -g menuonly="Yes"
	declare -g key_activity_file="/tmp/.SAM_tmp/SAM_Keyboard_Activity"
	declare -g joy_activity_file="/tmp/.SAM_tmp/SAM_Joy_Activity"
	declare -g mouse_activity_file="/tmp/.SAM_tmp/SAM_Mouse_Activity"
	declare -g sam_menu_file="/tmp/.SAMmenu"
	declare -g brfake="/tmp/.SAM_tmp/brfake"
	declare -g samini_file="/media/fat/Scripts/MiSTer_SAM.ini"
	declare -g samini_update_file="${mrsampath}/MiSTer_SAM.default.ini"
	declare -gi inmenu=0
	declare -gi MENU_LOADED=0
	declare -gi sam_bgmmenu=0					  
	declare -gi shown=0
	declare -gi coreretries=3
	declare -gi romloadfails=0
	declare -g gamelistpath="${mrsampath}/SAM_Gamelists"
	declare -g gamelistpathtmp="/tmp/.SAM_List"
	declare -g tmpfile="/tmp/.SAM_List/tmpfile"
	declare -g tmpfile2="/tmp/.SAM_List/tmpfile2"
	declare -g tmpfilefilter="/tmp/.SAM_List/tmpfilefilter"
	declare -g corelistfile="/tmp/.SAM_List/corelist"
	declare -g core_count_file="/tmp/.SAM_tmp/sv_corecount"	
	declare -gi disablecoredel="0"	
	declare -gi gametimer=120
	declare -gl corelist="amiga,3do,amigacd32,ao486,arcade,atari2600,atari5200,atari7800,atarilynx,c64,cdi,coco2,colecovision,intellivision,fds,gb,gbc,gba,genesis,gg,jaguar,laserdisc,megacd,n64,neogeo,neogeocd,nes,s32x,saturn,sgb,sms,snes,stv,tgfx16,tgfx16cd,vectrex,wonderswan,wonderswancolor,psx,x68k,mgls"
	declare -gl corelistall="${corelist}"
	declare -gl skipmessage="Yes"
	declare -gl disablebootrom="no"
	declare -gl skiptime="10"
	declare -gl norepeat="Yes"
	declare -gl disable_blacklist="No"
	declare -gl amigaselect="All"
	declare -gl m82="no"
	declare -gl sam_goat_list="no"
	declare -gl mute="No"
	declare -gi update_done=0
	declare -gl ignore_when_skip="no"
	declare -gl coreweight="No"
	declare -gi gamelists_created=0
	declare -gl playcurrentgame="No"
	declare -gl kids_safe="No"
	declare -gl rating="No"
	declare -gl dupe_mode="normal"
	declare -gl listenmouse="Yes"
	declare -gl listenkeyboard="Yes"
	declare -gl listenjoy="Yes"
 	declare -gl mgls_dirs=""
	declare -g repository_url="https://github.com/mrchrisster/MiSTer_SAM"
	declare -g branch="main"
	declare -g raw_base="https://raw.githubusercontent.com/mrchrisster/MiSTer_SAM/${branch}"
	declare -gi counter=0
	declare -gA corewc
	declare -gA corep
	declare -g userstartup="/media/fat/linux/user-startup.sh"
	declare -g userstartuptpl="/media/fat/linux/_user-startup.sh"
	declare -gl useneogeotitles="Yes"
	declare -gl arcadeorient
	declare -gl checkzipsondisk="No"
 	declare -gl force_zip_scan="No"
  	declare -gl check_for_new_games="Yes"
    declare -gl update_gamelists_during_play="No"
	declare -gi bootsleep="60"
	declare -gi totalgamecount		
	# ======== DEBUG VARIABLES ========
	declare -gl samdebug="No"
	declare -gl samdebuglog="No"						
	# ======== BGM =======
	declare -gl bgm="No"
	declare -gl bgmplay="Yes"
	declare -gl bgmstop="Yes"
	declare -gi gvoladjust="0"
	
	# ======== TTY2OLED =======
	declare -g TTY_cmd_pipe="${mrsamtmp}/TTY_cmd_pipe"
	declare -gl ttyenable="No"
	declare -gi ttyupdate_pause=10
	declare -g tty_currentinfo_file=${mrsamtmp}/tty_currentinfo
	declare -g tty_sleepfile="/tmp/tty2oled_sleep"
	declare -gl ttyname_cleanup="no"
	declare -gA tty_currentinfo=(
		[core_pretty]=""
		[name]=""
		[core]=""
		[date]=0
		[counter]=0
		[name_scroll]=""
		[name_scroll_position]=0
		[name_scroll_direction]=1
		[update_pause]=${ttyupdate_pause}
	)
	
	# ======== SAMVIDEO =======
	declare -gA SV_TVC_CL
	declare -gl samvideo
	declare -gl samvideo_freq
	declare -gl samvideo_output="hdmi"
	declare -gl samvideo_source
	declare -gl samvideo_tvc
	declare -gl download_manager="yes"
	declare -gl sv_aspectfix_vmode
	declare -gl sv_inimod="yes"
	declare -gl sv_inibackup="yes" 
	declare -g sv_inibackup_file="/media/fat/MiSTer.ini.sam_backup"
	declare -g samvideo_crtmode="video_mode=640,16,64,80,240,1,3,14,12380"
	declare -g samvideo_displaywait="2"
	declare -g tmpvideo="/tmp/SAMvideo.mp4"
	declare -g ini_file="/media/fat/MiSTer.ini"
	declare -g sv_ini_temp_file="/tmp/MiSTer.ini.samvideo"
	declare -g sv_core="/tmp/.SAM_tmp/sv_core"
	declare -g sv_gametimer_file="/tmp/.SAM_tmp/sv_gametimer"
	declare -g sv_loadcounter=0
	declare -g samvideo_path="/media/fat/video"
	declare -g sv_archive_hdmilist="https://archive.org/download/640x480_videogame_commercials/640x480_videogame_commercials_files.xml"
	declare -g sv_archive_crtlist="https://archive.org/download/640x240_videogame_commercials/640x240_videogame_commercials_files.xml"
	declare -g sv_youtube_hdmilist="${mrsampath}/sv_yt360_list.txt"
	declare -g sv_youtube_crtlist="${mrsampath}/sv_yt240_list.txt"


	# ======== CORE PATHS RBF ========
	declare -g amigapathrbf="_Computer"
	declare -g amigacd32pathrbf="_Computer"
	declare -g arcadepathrbf="_Arcade"
	declare -g ao486pathrbf="_Computer"
	declare -g atari2600pathrbf="_Console"
	declare -g atari5200pathrbf="_Console"
	declare -g atari7800pathrbf="_Console"
	declare -g atarilynxpathrbf="_Console"
	declare -g c64pathrbf="_Computer"
	declare -g cdipathrbf="_Console"	
	declare -g coco2pathrbf="_Computer"
	declare -g colecovisionpathrbf="_Console"
 	declare -g intellivisionpathrbf="_Console"
	declare -g fdspathrbf="_Console"
	declare -g gbpathrbf="_Console"
	declare -g gbcpathrbf="_Console"
	declare -g gbapathrbf="_Console"
	declare -g genesispathrbf="_Console"
	declare -g ggpathrbf="_Console"
	declare -g jaguarpathrbf="_Console"
	declare -g megacdpathrbf="_Console"
	declare -g n64pathrbf="_Console"
	declare -g neogeopathrbf="_Console"
	declare -g neogeocdpathrbf="_Console"
	declare -g nespathrbf="_Console"
	declare -g s32xpathrbf="_Console"
	declare -g saturnpathrbf="_Console"
	declare -g sgbpathrbf="_Console"
	declare -g smspathrbf="_Console"
	declare -g snespathrbf="_Console"
	declare -g stvpathrbf="_Arcade"
	declare -g laserdiscpathrbf="_Arcade"
	declare -g tgfx16pathrbf="_Console"
	declare -g tgfx16cdpathrbf="_Console"
    declare -g psxpathrbf="_Console"
    declare -g vectrexpathrbf="_Console"
    declare -g wonderswanpathrbf="_Console"
    declare -g wonderswancolorpathrbf="_Console"
    declare -g x68kpathrbf="_Computer"
	
	
	
	
	special_cores=(amiga ao486 x68k) #amigacd32 uses normal gamelists since it's chd files
	
	# ======= MiSTer.ini AITORGOMEZ FORK =======
	# In bash, not two awk | tr | sed pipelines: six forks the menu waited
	# for on every open.
	ini_subfolder cfgcore_configpath cfgcore_subfolder
	ini_subfolder cfgarcade_configpath cfgarcade_subfolder

	if [[ -n "$cfgcore_configpath" ]]; then
		declare -g configpath="$cfgcore_configpath"
	else
		declare -g configpath="/media/fat/config/"
	fi

}

# ======== CORE CONFIG ========
function init_data() {
	# Core to long name mappings
	declare -gA CORE_PRETTY=(
		["amiga"]="Commodore Amiga"
		["3do"]="Panasonic 3DO"
		["arcade"]="MiSTer Arcade"
		["amigacd32"]="Commodore Amiga CD32"
		["ao486"]="PC 486 DX-100"
		["atari2600"]="Atari 2600"
		["atari5200"]="Atari 5200"
		["atari7800"]="Atari 7800"
		["atarilynx"]="Atari Lynx"
		["c64"]="Commodore 64"
		["cdi"]="Philips CD-i"
		["coco2"]="TRS-80 Color Computer 2"
  		["colecovision"]="ColecoVision"
		["intellivision"]="Mattel Intellivision"
		["fds"]="Nintendo Disk System"
		["gb"]="Nintendo Game Boy"
		["gbc"]="Nintendo Game Boy Color"
		["gba"]="Nintendo Game Boy Advance"
		["genesis"]="Sega Genesis / Megadrive"
		["gg"]="Sega Game Gear"
		["jaguar"]="Atari Jaguar"
		["megacd"]="Sega CD / Mega CD"
		["n64"]="Nintendo N64"
		["neogeo"]="SNK NeoGeo"
		["neogeocd"]="SNK NeoGeo CD"
		["nes"]="Nintendo Entertainment System"
		["s32x"]="Sega 32x"
		["saturn"]="Sega Saturn"
		["sgb"]="Super Gameboy"		
		["sms"]="Sega Master System"
		["snes"]="Super Nintendo"
		["stv"]="Sega Titan Video"
		["laserdisc"]="Laserdisc Arcade"
		["tgfx16"]="NEC TurboGrafx-16 "
        ["tgfx16cd"]="NEC TurboGrafx-16 CD"
        ["psx"]="Sony Playstation"
        ["vectrex"]="GCE Vectrex"
        ["wonderswan"]="Bandai WonderSwan"
        ["wonderswancolor"]="Bandai WonderSwan Color"
        ["x68k"]="Sharp X68000"
        ["mgls"]="Custom MGL"
	)

	declare -glA SV_TVC=(
		["3do"]="3do"
		["arcade"]="arcade"
		["atari2600"]="atari vcs"
		["atari5200"]="atari 5200"
		["atari7800"]="atari 7800"
		["atarilynx"]="atari lynx"
		["cdi"]="cdi"
		["gb"]="gb\|game boy"
		["gbc"]="gb\|game boy"
		["genesis"]="genesis"
		["gg"]="sega game"
		["jaguar"]="jaguar"
		["megacd"]="megacd"
		["n64"]="n64-\|n64"
		["nes"]="^nes-\| nes"
		["psx"]="psx\|playstation"
		["s32x"]="sega 32x"
		["saturn"]="sega saturn"
		["sgb"]="super game boy\|gb-super game boy\|snes-super game boy"
		["sms"]="sega master"
		["snes"]="snes"
		["tgfx16"]="turboduo\|turbografx-16"
		["tgfx16cd"]="turboduo"
	)

	RATED_FILES=(
		amiga_rated.txt
		ao486_rated.txt
		arcade_rated.txt
		fds_rated.txt
		gb_rated.txt
		gba_rated.txt
		gbc_rated.txt
		genesis_rated.txt
		gg_rated.txt
		megacd_rated.txt
		n64_mature.txt
		n64_rated.txt
		neogeo_rated.txt
		nes_rated.txt
		psx_rated.txt
		saturn_mature.txt
		saturn_rated.txt
		sms_rated.txt
		snes_rated.txt
		tgfx16_rated.txt
		tgfx16cd_mature.txt
		tgfx16cd_rated.txt
	)

	BLACKLIST_FILES=(
		amiga_blacklist.txt
		ao486_blacklist.txt
		arcade_blacklist.txt
		fds_blacklist.txt
		gb_blacklist.txt
		gba_blacklist.txt
		genesis_blacklist.txt
		megacd_blacklist.txt
		n64_blacklist.txt
		neogeo_blacklist.txt
		nes_blacklist.txt
		psx_blacklist.txt
		s32x_blacklist.txt
		sms_blacklist.txt
		snes_blacklist.txt
		stv_blacklist.txt
		tgfx16_blacklist.txt
		tgfx16cd_blacklist.txt
	)

}

# init_data_cores: the per-core tables the menu never reads (file
# extensions, path filters, launch paths, MGL details, NeoGeo titles, ...),
# for the commands and the tools that source this script. Kept out of the
# menu's start: defining ~700 table entries was a quarter of this
# script's own start-up time.
declare -gi SAM_DATA_CORES=0
function init_data_cores() {
	(( SAM_DATA_CORES )) && return 0
	SAM_DATA_CORES=1
	# Core to file extension mappings
	declare -glA CORE_EXT=(
		["amigacd32"]="chd,cue" 
		["ao486"]="mgl"	
		["arcade"]="mra"
		["laserdisc"]="mra"
		["atari2600"]="a26"     
		["atari5200"]="a52,car" 
		["atari7800"]="a78"     
		["atarilynx"]="lnx"		 
		["c64"]="crt,prg" 		# need to be tested "reu,tap,flt,rom,c1581"
		["cdi"]="chd,cue"	
		["coco2"]="ccc"
  		["colecovision"]="col"
		["intellivision"]="int,bin,rom"
		["fds"]="fds"
		["gb"]="gb"			 		
		["gbc"]="gbc"		 		
		["gba"]="gba"
		["genesis"]="md,gen" 		
		["gg"]="gg"
		["jaguar"]="j64,rom,bin,jag"
		["megacd"]="chd,cue"
		["n64"]="n64,z64"
		["neogeo"]="neo"
		["neogeocd"]="cue,chd"
		["nes"]="nes"
		["s32x"]="32x"
		["saturn"]="cue,chd"
		["sgb"]="gb,gbc" 
		["sms"]="sms,sg"
		["snes"]="sfc,smc" 	 	# Should we include? "bin,bs"
		["tgfx16"]="pce,sgx"		
        ["tgfx16cd"]="chd,cue"
        ["psx"]="chd,cue,exe"
        ["vectrex"]="bin"
        ["wonderswan"]="ws"
        ["wonderswancolor"]="wsc"
        ["x68k"]="mgl"
        ["mgls"]="mgl"
	)
	
	# Core to path mappings
	declare -gA PATHFILTER=(
		["amiga"]="${amigapathfilter}"
		["amigacd32"]="${amigacd32pathfilter}"
		["ao486"]="${ao486pathfilter}"
		["arcade"]="${arcadepathfilter}"
		["atari2600"]="${atari2600pathfilter}"
		["atari5200"]="${atari5200pathfilter}"
		["atari7800"]="${atari7800pathfilter}"
		["atarilynx"]="${atarilynxpathfilter}"				  
		["c64"]="${c64pathfilter}"
		["cdi"]="${cdipathfilter}"
		["coco2"]="${coco2pathfilter}"
  		["colecovision"]="${colecovisionpathfilter}"
		["intellivision"]="${intellivisionpathfilter}"
		["fds"]="${fdspathfilter}"
		["gb"]="${gbpathfilter}"
		["gbc"]="${gbcpathfilter}"
		["gba"]="${gbapathfilter}"
		["genesis"]="${genesispathfilter}"
		["gg"]="${ggpathfilter}"
		["jaguar"]="${jaguarpathfilter}"
		["megacd"]="${megacdpathfilter}"
		["n64"]="${n64pathfilter}"
		["neogeo"]="${neogeopathfilter}"
		["neogeocd"]="${neogeocdpathfilter}"
		["nes"]="${nespathfilter}"
		["s32x"]="${s32xpathfilter}"
		["saturn"]="${saturnpathfilter}"
		["sgb"]="${sgbpathfilter}"
		["sms"]="${smspathfilter}"
		["snes"]="${snespathfilter}"
		["stv"]="${stvpathfilter}"
		["laserdisc"]="${laserdiscpathfilter}"
		["tgfx16"]="${tgfx16pathfilter}"
        ["tgfx16"]="${tgfx16pathfilter}"
        ["tgfx16cd"]="${tgfx16cdpathfilter}"
        ["psx"]="${psxpathfilter}"
        ["vectrex"]="${vectrexpathfilter}"
        ["wonderswan"]="${wonderswanpathfilter}"
        ["wonderswancolor"]="${wonderswancolorpathfilter}"
        ["x68k"]="${x68kpathfilter}"
        ["mgls"]="${mglspathfilter}"
	)


	# Core to path mappings for rbf files
	declare -gA CORE_PATH_RBF=(
		["amiga"]="${amigapathrbf}"
		["amigacd32"]="${amigacd32pathrbf}"
		["ao486"]="${ao486pathrbf}"
		["arcade"]="${arcadepathrbf}"
		["atari2600"]="${atari2600pathrbf}"
		["atari5200"]="${atari5200pathrbf}"
		["atari7800"]="${atari7800pathrbf}"
		["atarilynx"]="${atarilynxpathrbf}"					 
		["c64"]="${c64pathrbf}"
		["cdi"]="${cdipathrbf}"
		["coco2"]="${coco2pathrbf}"
  		["colecovision"]="${colecovisionpathrbf}"
		["intellivision"]="${intellivisionpathrbf}"
		["fds"]="${fdspathrbf}"
		["gb"]="${gbpathrbf}"
		["gbc"]="${gbcpathrbf}"
		["gba"]="${gbapathrbf}"
		["genesis"]="${genesispathrbf}"
		["gg"]="${ggpathrbf}"
		["jaguar"]="${jaguarpathrbf}"
		["megacd"]="${megacdpathrbf}"
		["n64"]="${n64pathrbf}"
		["neogeo"]="${neogeopathrbf}"
		["neogeocd"]="${neogeocdpathrbf}"
		["nes"]="${nespathrbf}"
		["s32x"]="${s32xpathrbf}"
		["saturn"]="${saturnpathrbf}"
		["sgb"]="${sgbpathrbf}"
		["sms"]="${smspathrbf}"
		["snes"]="${snespathrbf}"
        ["stv"]="${stvpathrbf}"
        ["laserdisc"]="${laserdiscpathrbf}"
        ["tgfx16"]="${tgfx16pathrbf}"
        ["tgfx16cd"]="${tgfx16cdpathrbf}"
        ["psx"]="${psxpathrbf}"
        ["vectrex"]="${vectrexpathrbf}"
        ["wonderswan"]="${wonderswanpathrbf}"
        ["wonderswancolor"]="${wonderswancolorpathrbf}"
        ["x68k"]="${x68kpathrbf}"
	)

	# Can this core skip Bios/Safety warning messages
	declare -glA CORE_SKIP=(
		["amiga"]="No"
		["amigacd32"]="Yes"
		["ao486"]="No"
		["arcade"]="No"
		["atari2600"]="No"
		["atari5200"]="No"
		["atari7800"]="No"
		["atarilynx"]="No"		
		["c64"]="No"
		["cdi"]="No"
		["coco2"]="No"
  		["colecovision"]="No"
		["intellivision"]="Yes"
		["fds"]="Yes"
		["gb"]="No"
		["gbc"]="No"
		["gba"]="No"
		["genesis"]="No"
		["gg"]="No"
		["jaguar"]="No"
		["megacd"]="Yes"
		["n64"]="No"
		["neogeo"]="No"
		["neogeocd"]="Yes"
		["nes"]="No"
		["s32x"]="No"
		["saturn"]="Yes"
		["sgb"]="No"
		["sms"]="No"
        ["snes"]="No"
        ["stv"]="No"
        ["laserdisc"]="No"
        ["tgfx16"]="No"
        ["tgfx16cd"]="Yes"
        ["psx"]="No"
        ["vectrex"]="No"
        ["wonderswan"]="No"
        ["wonderswancolor"]="No"
        ["x68k"]="No"
        ["mgls"]="No"
	)
	

	# Core to input maps mapping
	declare -gA CORE_LAUNCH=(
		["amiga"]="Minimig"
		["amigacd32"]="Minimig"
		["ao486"]="ao486"
		["arcade"]="Arcade"
		["atari2600"]="ATARI7800"
		["atari5200"]="ATARI5200"
		["atari7800"]="ATARI7800"
		["atarilynx"]="AtariLynx"
		["c64"]="C64"
		["cdi"]="CDi"
		["coco2"]="CoCo2"
  		["colecovision"]="ColecoVision"
		["intellivision"]="Intellivision"
		["fds"]="NES"
		["gb"]="GAMEBOY"
		["gbc"]="GAMEBOY"
		["gba"]="GBA"
		["genesis"]="MEGADRIVE"
		["gg"]="SMS"
		["jaguar"]="Jaguar"
		["megacd"]="MegaCD"
		["n64"]="N64"
		["neogeo"]="NEOGEO"
		["neogeocd"]="NEOGEO"
		["nes"]="NES"
		["s32x"]="S32X"
		["saturn"]="SATURN"
		["sgb"]="SGB"
		["sms"]="SMS"
		["snes"]="SNES"
		["stv"]="S-TV"
		["laserdisc"]="LaserdiscGames"
		["tgfx16"]="TGFX16"
        ["tgfx16cd"]="TGFX16"
        ["psx"]="PSX"
        ["vectrex"]="Vectrex"
        ["wonderswan"]="WonderSwan"
        ["wonderswancolor"]="WonderSwan"
        ["x68k"]="X68000"
        ["mgls"]="MGL"
	)
	
	# TTY2OLED Core Pic mappings
	declare -gA TTY2OLED_PIC_NAME=(
		["amiga"]="Minimig"
		["amigacd32"]="Minimig"
		["ao486"]="ao486"
		["arcade"]="Arcade"
		["atari2600"]="ATARI2600"
		["atari5200"]="ATARI5200"
		["atari7800"]="ATARI7800"
		["atarilynx"]="AtariLynx"
		["c64"]="C64"
		["cdi"]="CD-i"
		["coco2"]="CoCo2"
  		["colecovision"]="ColecoVision"
		["intellivision"]="Intellivision"
		["fds"]="fds"
		["gb"]="GAMEBOY"
		["gbc"]="GAMEBOY"
		["gba"]="GBA"
		["genesis"]="MegaDrive"
		["gg"]="gamegear"
		["jaguar"]="Jaguar"
		["megacd"]="MegaCD"
		["n64"]="N64"
		["neogeo"]="NEOGEO"
		["neogeocd"]="NEOGEO"
		["nes"]="NES"
		["s32x"]="S32X"
		["saturn"]="SATURN"
		["sgb"]="SGB"
		["sms"]="SMS"
		["snes"]="SNES"
		["stv"]="S-TV"
		["laserdisc"]="Arcade"
        ["tgfx16"]="TGFX16"
        ["tgfx16cd"]="TGFX16"
        ["psx"]="PSX"
        ["vectrex"]="Vectrex"
        ["wonderswan"]="WonderSwan"
        ["wonderswancolor"]="WonderSwan"
        ["x68k"]="X68000"
        ["mgls"]="MGL"
	)

	# MGL core name settings
	declare -gA MGL_CORE=(
		["amiga"]="Minimig"
		["amigacd32"]="Minimig"
		["ao486"]="ao486"
		["arcade"]="Arcade"
		["atari2600"]="ATARI7800"
		["atari5200"]="ATARI5200"
		["atari7800"]="ATARI7800"
		["atarilynx"]="AtariLynx"		   
		["c64"]="C64"
		["cdi"]="CDi"
		["coco2"]="CoCo2"
  		["colecovision"]="ColecoVision"
		["intellivision"]="Intellivision"
		["fds"]="NES"
		["gb"]="GAMEBOY"
		["gbc"]="GAMEBOY"
		["gba"]="GBA"
		["genesis"]="MegaDrive"
		["gg"]="SMS"
		["jaguar"]="Jaguar"
		["megacd"]="MegaCD"
		["n64"]="N64"
		["neogeo"]="NEOGEO"
		["neogeocd"]="NEOGEO"
		["nes"]="NES"
		["s32x"]="S32X"
		["saturn"]="SATURN"
		["sgb"]="SGB"
		["sms"]="SMS"
		["snes"]="SNES"
		["stv"]="S-TV"
		["laserdisc"]="LaserdiscGames"
		["tgfx16"]="TurboGrafx16"
        ["tgfx16cd"]="TurboGrafx16"
        ["psx"]="PSX"
        ["vectrex"]="Vectrex"
        ["wonderswan"]="WonderSwan"
        ["wonderswancolor"]="WonderSwan"
        ["x68k"]="X68000"
	)

	# MGL setname settings
	declare -gA MGL_SETNAME=(
		["amigacd32"]="AmigaCD32"
		["gbc"]="GBC"
		["gg"]="GameGear"
		["wonderswancolor"]="WonderSwanColor"
	)

	# MGL delay settings
	declare -giA MGL_DELAY=(
		["amiga"]="1"
		["amigacd32"]="1"
		["ao486"]="0"
		["arcade"]="2"
		["atari2600"]="1"
		["atari5200"]="1"
		["atari7800"]="1"
		["atarilynx"]="1"
		["c64"]="1"
		["cdi"]="1"
		["coco2"]="1"
  		["colecovision"]="1"
		["intellivision"]="1"
		["fds"]="2"
		["gb"]="2"
		["gbc"]="2"
		["gba"]="2"
		["genesis"]="1"
		["gg"]="1"
		["jaguar"]="1"
		["megacd"]="1"
		["n64"]="1"
		["neogeo"]="1"
		["neogeocd"]="1"
		["nes"]="2"
		["s32x"]="1"
		["saturn"]="1"
		["sgb"]="1"
		["sms"]="1"
		["snes"]="2"
		["stv"]="2"
		["laserdisc"]="2"
        ["tgfx16"]="1"
        ["tgfx16cd"]="1"
        ["psx"]="1"
        ["vectrex"]="1"
        ["wonderswan"]="1"
        ["wonderswancolor"]="1"
        ["x68k"]="1"

	)

	# MGL index settings
	declare -giA MGL_INDEX=(
		["amiga"]="0"
		["amigacd32"]="0"
		["ao486"]="2"
		["arcade"]="0"
		["atari2600"]="1"
		["atari5200"]="1"
		["atari7800"]="1"
		["atarilynx"]="0"   
		["c64"]="1"
		["cdi"]="0"
		["coco2"]="1"
  		["colecovision"]="1"
		["intellivision"]="1"
		["fds"]="0"
		["gb"]="1"
		["gbc"]="1"
		["gba"]="0"
		["genesis"]="1"
		["gg"]="2"
		["jaguar"]="1"
		["megacd"]="0"
		["n64"]="1"
		["neogeo"]="1"
		["neogeocd"]="1"
		["nes"]="0"
		["s32x"]="0"
		["saturn"]="0"
		["sgb"]="1"
		["sms"]="1"
		["snes"]="1"
		["stv"]="0"
		["laserdisc"]="0"
        ["tgfx16"]="0"
        ["tgfx16cd"]="0"
        ["psx"]="1"
        ["vectrex"]="1"
        ["wonderswan"]="1"
        ["wonderswancolor"]="1"
        ["x68k"]="2"
	)

	# MGL type settings
	declare -glA MGL_TYPE=(
		["amiga"]="f"
		["amigacd32"]="f"
		["ao486"]="s"
		["arcade"]="f"
		["atari2600"]="f"
		["atari5200"]="f"
		["atari7800"]="f"
		["atarilynx"]="f"
		["c64"]="f"
		["cdi"]="s"
		["coco2"]="f"
  		["colecovision"]="f"
		["intellivision"]="f"
		["fds"]="f"
		["gb"]="f"
		["gbc"]="f"
		["gba"]="f"
		["genesis"]="f"
		["gg"]="f"
		["jaguar"]="f"
		["megacd"]="s"
		["n64"]="f"
		["neogeo"]="f"
		["neogeocd"]="s"
		["nes"]="f"
		["s32x"]="f"
		["saturn"]="s"
		["sgb"]="f"
		["sms"]="f"
		["snes"]="f"
		["stv"]="f"
		["laserdisc"]="f"
		["tgfx16"]="f"
        ["tgfx16cd"]="s"
        ["psx"]="s"
        ["vectrex"]="f"
        ["wonderswan"]="f"
        ["wonderswancolor"]="f"
        ["x68k"]="s"
	)
	

	# NEOGEO to long name mappings English
	declare -gA NEOGEO_PRETTY_ENGLISH=(
		["3countb"]="3 Count Bout"
		["2020bb"]="2020 Super Baseball"
		["2020bba"]="2020 Super Baseball (set 2)"
		["2020bbh"]="2020 Super Baseball (set 3)"
		["abyssal"]="Abyssal Infants"
		["alpham2"]="Alpha Mission II"
		["alpham2p"]="Alpha Mission II (prototype)"
		["androdun"]="Andro Dunos"
		["aodk"]="Aggressors of Dark Kombat"
		["aof"]="Art of Fighting"
		["aof2"]="Art of Fighting 2"
		["aof2a"]="Art of Fighting 2 (NGH-056)"
		["aof3"]="Art of Fighting 3: The Path of the Warrior"
		["aof3k"]="Art of Fighting 3: The Path of the Warrior (Korean release)"
		["b2b"]="Bang Bang Busters"
		["badapple"]="Bad Apple Demo"
		["bakatono"]="Bakatonosama Mahjong Manyuuki"
		["bangbead"]="Bang Bead"
		["bjourney"]="Blue's Journey"
		["blazstar"]="Blazing Star"
		["breakers"]="Breakers"
		["breakrev"]="Breakers Revenge"
		["brningfh"]="Burning Fight (NGH-018, US)"
		["brningfp"]="Burning Fight (prototype, older)"
		["brnngfpa"]="Burning Fight (prototype, near final, ver 23.3, 910326)"
		["bstars"]="Baseball Stars Professional"
		["bstars2"]="Baseball Stars 2"
		["bstarsh"]="Baseball Stars Professional (NGH-002)"
		["burningf"]="Burning Fight"
		["burningfh"]="Burning Fight (NGH-018, US)"
		["burningfp"]="Burning Fight (prototype, older)"
		["burningfpa"]="Burning Fight (prototype, near final, ver 23.3, 910326)"
		["cabalng"]="Cabal"
		["columnsn"]="Columns"
		["cphd"]="Crouching Pony Hidden Dragon Demo"
		["crswd2bl"]="Crossed Swords 2 (CD conversion)"
		["crsword"]="Crossed Swords"
		["ct2k3sa"]="Crouching Tiger Hidden Dragon 2003 Super Plus (The King of Fighters 2001 bootleg)"
		["ctomaday"]="Captain Tomaday"
		["cyberlip"]="Cyber-Lip"
		["diggerma"]="Digger Man"
		["doubledr"]="Double Dragon"
		["eightman"]="Eight Man"
		["fatfursp"]="Fatal Fury Special"
		["fatfurspa"]="Fatal Fury Special (NGM-058 ~ NGH-058, set 2)"
		["fatfury1"]="Fatal Fury: King of Fighters"
		["fatfury2"]="Fatal Fury 2"
		["fatfury3"]="Fatal Fury 3: Road to the Final Victory"
		["fbfrenzy"]="Football Frenzy"
		["fghtfeva"]="Fight Fever (set 2)"
		["fightfev"]="Fight Fever"
		["fightfeva"]="Fight Fever (set 2)"
		["flipshot"]="Battle Flip Shot"
		["frogfest"]="Frog Feast"
		["froman2b"]="Idol Mahjong Final Romance 2 (CD conversion)"
		["fswords"]="Fighters Swords (Korean release of Samurai Shodown III)"
		["ftfurspa"]="Fatal Fury Special (NGM-058 ~ NGH-058, set 2)"
		["galaxyfg"]="Galaxy Fight: Universal Warriors"
		["ganryu"]="Ganryu"
		["garou"]="Garou: Mark of the Wolves"
		["garoubl"]="Garou: Mark of the Wolves (bootleg)"
		["garouh"]="Garou: Mark of the Wolves (earlier release)"
		["garoup"]="Garou: Mark of the Wolves (prototype)"
		["ghostlop"]="Ghostlop"
		["goalx3"]="Goal! Goal! Goal!"
		["gowcaizr"]="Voltage Fighter Gowcaizer"
		["gpilots"]="Ghost Pilots"
		["gpilotsh"]="Ghost Pilots (NGH-020, US)"
		["gururin"]="Gururin"
		["hyprnoid"]="Hypernoid"
		["irnclado"]="Ironclad (prototype, bootleg)"
		["ironclad"]="Ironclad"
		["ironclado"]="Ironclad (prototype, bootleg)"
		["irrmaze"]="The Irritating Maze"
		["janshin"]="Janshin Densetsu: Quest of Jongmaster"
		["joyjoy"]="Puzzled"
		["kabukikl"]="Far East of Eden: Kabuki Klash"
		["karnovr"]="Karnov's Revenge"
		["kf2k2mp"]="The King of Fighters 2002 Magic Plus (bootleg)"
		["kf2k2mp2"]="The King of Fighters 2002 Magic Plus II (bootleg)"
		["kf2k2pla"]="The King of Fighters 2002 Plus (bootleg set 2)"
		["kf2k2pls"]="The King of Fighters 2002 Plus (bootleg)"
		["kf2k5uni"]="The King of Fighters 10th Anniversary 2005 Unique (The King of Fighters 2002 bootleg)"
		["kf10thep"]="The King of Fighters 10th Anniversary Extra Plus (The King of Fighters 2002 bootleg)"
		["kizuna"]="Kizuna Encounter: Super Tag Battle"
		["kof2k4se"]="The King of Fighters Special Edition 2004 (The King of Fighters 2002 bootleg)"
		["kof94"]="The King of Fighters '94"
		["kof95"]="The King of Fighters '95"
		["kof95a"]="The King of Fighters '95 (NGM-084, alt board)"
		["kof95h"]="The King of Fighters '95 (NGH-084)"
		["kof96"]="The King of Fighters '96"
		["kof96h"]="The King of Fighters '96 (NGH-214)"
		["kof97"]="The King of Fighters '97"
		["kof97h"]="The King of Fighters '97 (NGH-2320)"
		["kof97k"]="The King of Fighters '97 (Korean release)"
		["kof97oro"]="The King of Fighters '97 Chongchu Jianghu Plus 2003 (bootleg)"
		["kof97pls"]="The King of Fighters '97 Plus (bootleg)"
		["kof98"]="The King of Fighters '98: The Slugfest"
		["kof98a"]="The King of Fighters '98: The Slugfest (NGM-2420, alt board)"
		["kof98h"]="The King of Fighters '98: The Slugfest (NGH-2420)"
		["kof98k"]="The King of Fighters '98: The Slugfest (Korean release)"
		["kof98ka"]="The King of Fighters '98: The Slugfest (Korean release, set 2)"
		["kof99"]="The King of Fighters '99: Millennium Battle"
		["kof99e"]="The King of Fighters '99: Millennium Battle (earlier release)"
		["kof99h"]="The King of Fighters '99: Millennium Battle (NGH-2510)"
		["kof99k"]="The King of Fighters '99: Millennium Battle (Korean release)"
		["kof99p"]="The King of Fighters '99: Millennium Battle (prototype)"
		["kof2000"]="The King of Fighters 2000"
		["kof2000n"]="The King of Fighters 2000"
		["kof2001"]="The King of Fighters 2001"
		["kof2001h"]="The King of Fighters 2001 (NGH-2621)"
		["kof2002"]="The King of Fighters 2002"
		["kof2002b"]="The King of Fighters 2002 (bootleg)"
		["kof2003"]="The King of Fighters 2003"
		["kof2003h"]="The King of Fighters 2003 (NGH-2710)"
		["kof2003ps2"]="The King of Fighters 2003 (PS2)"
		["kog"]="King of Gladiators (The King of Fighters '97 bootleg)"
		["kotm"]="King of the Monsters"
		["kotm2"]="King of the Monsters 2: The Next Thing"
		["kotm2p"]="King of the Monsters 2: The Next Thing (prototype)"
		["kotmh"]="King of the Monsters (set 2)"
		["lans2004"]="Lansquenet"
		["lastblad"]="The Last Blade"
		["lastbladh"]="The Last Blade (NGH-2340)"
		["lastbld2"]="The Last Blade 2"
		["lasthope"]="Last Hope"
		["lastsold"]="The Last Soldier"
		["lbowling"]="League Bowling"
		["legendos"]="Legend of Success Joe"
		["lresort"]="Last Resort"
		["lresortp"]="Last Resort (prototype)"
		["lstbladh"]="Last Blade (NGH-2340)"
		["magdrop2"]="Magical Drop II"
		["magdrop3"]="Magical Drop III"
		["maglord"]="Magician Lord"
		["maglordh"]="Magician Lord (NGH-005)"
		["mahretsu"]="Mahjong Kyo Retsuden"
		["marukodq"]="Chibi Marukochan Deluxe Quiz"
		["matrim"]="Power Instinct Matrimelee"
		["miexchng"]="Money Puzzle Exchanger"
		["minasan"]="Minasan no Okagesamadesu! Dai Sugoroku Taikai"
		["montest"]="Monitor Test ROM"
		["moshougi"]="Shougi no Tatsujin: Master of Syougi"
		["ms4plus"]="Metal Slug 4 Plus (bootleg)"
		["mslug"]="Metal Slug: Super Vehicle-001"
		["mslug2"]="Metal Slug 2: Super Vehicle-001/II"
		["mslug2t"]="Metal Slug 2 Turbo (hack)"
		["mslug3"]="Metal Slug 3"
		["mslug3b6"]="Metal Slug 6 (Metal Slug 3 bootleg)"
		["mslug3h"]="Metal Slug 3 (NGH-2560)"
		["mslug4"]="Metal Slug 4"
		["mslug4h"]="Metal Slug 4 (NGH-2630)"
		["mslug5"]="Metal Slug 5"
		["mslug5h"]="Metal Slug 5 (NGH-2680)"
		["mslug6"]="Metal Slug 6 (Metal Slug 3 bootleg)"
		["mslugx"]="Metal Slug X: Super Vehicle-001"
		["mutnat"]="Mutation Nation"
		["nam1975"]="NAM-1975"
		["nblktigr"]="Neo Black Tiger"
		["ncombat"]="Ninja Combat"
		["ncombath"]="Ninja Combat (NGH-009)"
		["ncommand"]="Ninja Commando"
		["neobombe"]="Neo Bomberman"
		["neocup98"]="Neo-Geo Cup 98: The Road to the Victory"
		["neodrift"]="Neo Drift Out: New Technology"
		["neofight"]="Neo Fight"
		["neomrdo"]="Neo Mr. Do!"
		["neothund"]="Neo Thunder"
		["neotris"]="NeoTRIS (free beta version)"
		["ninjamas"]="Ninja Master's"
		["nitd"]="Nightmare in the Dark"
		["nitdbl"]="Nightmare in the Dark (bootleg)"
		["nsmb"]="New Super Mario Bros."
		["overtop"]="OverTop"
		["panicbom"]="Panic Bomber"
		["pbbblenb"]="Puzzle Bobble (bootleg)"
		["pbobbl2n"]="Puzzle Bobble 2"
		["pbobblen"]="Puzzle Bobble"
		["pbobblenb"]="Puzzle Bobble (bootleg)"
		["pgoal"]="Pleasure Goal"
		["pnyaa"]="Pochi and Nyaa"
		["popbounc"]="Pop 'n Bounce"
		["preisle2"]="Prehistoric Isle 2"
		["pspikes2"]="Power Spikes II"
		["pulstar"]="Pulstar"
		["puzzldpr"]="Puzzle De Pon! R!"
		["puzzledp"]="Puzzle De Pon!"
		["quizdai2"]="Quiz Meitantei Neo & Geo: Quiz Daisousa Sen part 2"
		["quizdais"]="Quiz Daisousa Sen: The Last Count Down"
		["quizdask"]="Quiz Salibtamjeong: The Last Count Down (Korean localized Quiz Daisousa Sen)"
		["quizkof"]="Quiz King of Fighters"
		["quizkofk"]="Quiz King of Fighters (Korean release)"
		["ragnagrd"]="Ragnagard"
		["rbff1"]="Real Bout Fatal Fury"
		["rbff1a"]="Real Bout Fatal Fury (bug fix revision)"
		["rbff2"]="Real Bout Fatal Fury 2: The Newcomers"
		["rbff2h"]="Real Bout Fatal Fury 2: The Newcomers (NGH-2400)"
		["rbff2k"]="Real Bout Fatal Fury 2: The Newcomers (Korean release)"
		["rbffspck"]="Real Bout Fatal Fury Special (Korean release)"
		["rbffspec"]="Real Bout Fatal Fury Special"
		["rbffspeck"]="Real Bout Fatal Fury Special (Korean release)"
		["ridhero"]="Riding Hero"
		["ridheroh"]="Riding Hero (set 2)"
		["roboarma"]="Robo Army (NGM-032 ~ NGH-032)"
		["roboarmy"]="Robo Army"
		["roboarmya"]="Robo Army (NGM-032 ~ NGH-032)"
		["rotd"]="Rage of the Dragons"
		["rotdh"]="Rage of the Dragons (NGH-2640?)"
		["s1945p"]="Strikers 1945 Plus"
		["samsh5fe"]="Samurai Shodown V Special Final Edition"
		["samsh5pf"]="Samurai Shodown V Perfect"
		["samsh5sp"]="Samurai Shodown V Special"
		["samsh5sph"]="Samurai Shodown V Special (2nd release, less censored)"
		["samsh5spho"]="Samurai Shodown V Special (1st release, censored)"
		["samsho"]="Samurai Shodown"
		["samsho2"]="Samurai Shodown II"
		["samsho2k"]="Saulabi Spirits (Korean release of Samurai Shodown II)"
		["samsho2ka"]="Saulabi Spirits (Korean release of Samurai Shodown II, set 2)"
		["samsho3"]="Samurai Shodown III"
		["samsho3h"]="Samurai Shodown III (NGH-087)"
		["samsho4"]="Samurai Shodown IV: Amakusa's Revenge"
		["samsho4k"]="Pae Wang Jeon Seol: Legend of a Warrior"
		["samsho5"]="Samurai Shodown V"
		["samsho5b"]="Samurai Shodown V (bootleg)"
		["samsho5h"]="Samurai Shodown V (NGH-2700)"
		["samsho5x"]="Samurai Shodown V (XBOX version hack)"
		["samshoh"]="Samurai Shodown (NGH-045)"
		["savagere"]="Savage Reign"
		["sbp"]="Super Bubble Pop"
		["scbrawlh"]="Soccer Brawl (NGH-031)"
		["sdodgeb"]="Super Dodge Ball"
		["sengoku"]="Sengoku"
		["sengoku2"]="Sengoku 2"
		["sengoku3"]="Sengoku 3"
		["sengokuh"]="Sengoku (NGH-017, US)"
		["shcktroa"]="Shock Troopers (set 2)"
		["shocktr2"]="Shock Troopers: 2nd Squad"
		["shocktro"]="Shock Troopers"
		["shocktroa"]="Shock Troopers (set 2)"
		["smbng"]="New Super Mario Bros. Demo"
		["smsh5sph"]="Samurai Shodown V Special (2nd release, less censored)"
		["smsh5spo"]="Samurai Shodown V Special (1st release, censored)"
		["smsho2k2"]="Saulabi Spirits (Korean release of Samurai Shodown II, set 2)"
		["socbrawl"]="Soccer Brawl"
		["socbrawlh"]="Soccer Brawl (NGH-031)"
		["sonicwi2"]="Aero Fighters 2"
		["sonicwi3"]="Aero Fighters 3"
		["spinmast"]="Spinmaster"
		["ssideki"]="Super Sidekicks"
		["ssideki2"]="Super Sidekicks 2: The World Championship"
		["ssideki3"]="Super Sidekicks 3: The Next Glory"
		["ssideki4"]="The Ultimate 11: The SNK Football Championship"
		["stakwin"]="Stakes Winner"
		["stakwin2"]="Stakes Winner 2"
		["strhoop"]="Street Hoop / Street Slam"
		["superspy"]="The Super Spy"
		["svc"]="SNK vs. Capcom: SVC Chaos"
		["svccpru"]="SNK vs. Capcom Remix Ultra"
		["svcplus"]="SNK vs. Capcom Plus (bootleg)"
		["svcsplus"]="SNK vs. Capcom Super Plus (bootleg)"
		["teot"]="The Eye of Typhoon: Tsunami Edition"
		["tetrismn"]="Tetris"
		["tophuntr"]="Top Hunter: Roddy & Cathy"
		["tophuntrh"]="Top Hunter: Roddy & Cathy (NGH-046)"
		["totc"]="Treasure of the Caribbean"
		["tpgolf"]="Top Player's Golf"
		["tphuntrh"]="Top Hunter: Roddy & Cathy (NGH-046)"
		["trally"]="Thrash Rally"
		["turfmast"]="Neo Turf Masters"
		["twinspri"]="Twinkle Star Sprites"
		["tws96"]="Tecmo World Soccer '96"
		["twsoc96"]="Tecmo World Soccer '96"
		["viewpoin"]="Viewpoint"
		["wakuwak7"]="Waku Waku 7"
		["wh1"]="World Heroes"
		["wh1h"]="World Heroes (ALH-005)"
		["wh1ha"]="World Heroes (set 3)"
		["wh2"]="World Heroes 2"
		["wh2j"]="World Heroes 2 Jet"
		["whp"]="World Heroes Perfect"
		["wjammers"]="Windjammers"
		["wjammss"]="Windjammers Supersonic"
		["xenocrisis"]="Xeno Crisis"
		["zedblade"]="Zed Blade"
		["zintrckb"]="ZinTricK"
		["zintrkcd"]="ZinTricK (CD conversion)"
		["zupapa"]="Zupapa!"
	)
	
}



# ========= SOUCRCE INI & UPDATE =========

# Read INI
function read_samini() {
	# update_all ships SAM's defaults (.MiSTer_SAM/MiSTer_SAM.default.ini,
	# the same file) but not MiSTer_SAM.ini: a first run starts from them,
	# offline too, and downloads the ini only when they are missing.
	if [ ! -f "${samini_file}" ] && [ -s "${samini_update_file}" ]; then
		cp "${samini_update_file}" "${samini_file}"
	fi
	if [ ! -f "${samini_file}" ]; then
		echo "Error: MiSTer_SAM.ini not found. Attempting to update now..."
		get_samstuff MiSTer_SAM.ini /media/fat/Scripts
		if [ $? -ne 0 ]; then 
			echo "Error: Please try again or update MiSTer_SAM.ini manually."
			exit 1
		fi
	fi
	source "${samini_file}"

	declare -g raw_base="https://raw.githubusercontent.com/mrchrisster/MiSTer_SAM/${branch}"

	
	# (A grep | cut | while loop here meant to drop a trailing / from the
	# *pathfilter values; it ran in a pipeline's subshell, so it never
	# changed one, and cost three forks on every menu open. samd applies
	# the path filters itself.)
	
	#corelist=("$(echo "${corelist[@]}" | tr ',' ' ' | tr -s ' ')")
	IFS=',' read -ra corelist <<< "${corelist}"
	IFS=',' read -ra corelistall <<< "${corelistall}"
	
	#BGM mode
	if [ "${bgm}" == "yes" ]; then
		# delete n64 and psx
		# echo "Deleting N64 and PSX from corelist"
		new_corelist=()
		for core in "${corelist[@]}"; do
			if [[ "$core" != "n64" && "$core" != "psx" ]]; then
				new_corelist+=("$core")
			fi
		done

		corelist=("${new_corelist[@]}")
		mute="core"
	fi
	
	#Roulette Mode
	if [ -f /tmp/.SAM_tmp/gameroulette.ini ]; then
		source /tmp/.SAM_tmp/gameroulette.ini
	fi
	
	#GOAT Mode
	if [ "$sam_goat_list" == "yes" ]; then
		build_goat_lists
	fi

	#NES M82 Mode
	if [ "$m82" == "yes" ]; then	
		build_m82_list
	fi
	
}


# ======== samd (the Go engine) ========
# samd runs the attract loop, the idle watcher, input and mute in one
# process. This script keeps the menu and the installer and hands session
# commands to samd, SAM's only engine (the bash engine and its MCP were
# removed in the 2027 rewrite).
declare -g samd_bin="/media/fat/Scripts/.MiSTer_SAM/samd"
declare -g samd_log="/tmp/samd.log"

function samd_running() {
	"${samd_bin}" ping &>/dev/null
}

# samd_playing: a SAM session is running now.
function samd_playing() {
	[[ "$("${samd_bin}" status 2>/dev/null)" == *'"active":true'* ]]
}

# samd_daemon starts the engine if it isn't running, and ends the old bash
# engine's watchers an update may have left running.
# samd_migrate_mode adds the one mode= key to an ini from before it, worked
# out from the old switches (m82, sam_goat_list, samvideo), once, with a
# backup of the ini first.
# music_upgrade carries a BGM setup over to SAM's own music player: the
# 80s station SAM installed with BGM went off the air (2026-12), so an
# 80s.pls that still names it gets the current one: 181.fm Awesome 80s,
# with RADIO fresh80s as the backup. Any other 80s.pls (a later one of
# SAM's, or the user's own) is left alone; safe on every start.
function music_upgrade() {
	local pls=/media/fat/music/80s.pls
	if grep -qs 'radio-streams.net' "${pls}"; then
		printf '%s\n' '[playlist]' 'NumberOfEntries=2' \
			'File1=http://listen.181fm.com/181-awesome80s_128k.mp3' 'Title1=181.fm Awesome 80s' 'Length1=-1' \
			'File2=http://s37.derstream.net:80/128.mp3' 'Title2=RADIO fresh80s' 'Length2=-1' > "${pls}"
		sync
	fi
	return 0
}

function samd_migrate_mode() {
	local ini="/media/fat/Scripts/MiSTer_SAM.ini" m
	[ -f "${ini}" ] || return 0
	[ -n "$(sed -n 's/^mode="\{0,1\}\([^"]*\).*/\1/p' "${ini}" | head -1)" ] && return 0
	m=$("${samd_bin}" legacy-mode 2>/dev/null) || return 0
	[ -f "${ini}.before-mode" ] || cp "${ini}" "${ini}.before-mode"
	if grep -q '^mode=' "${ini}"; then
		samini_mod mode "${m}" "${ini}"
	else
		printf '\n# Game mode: normal, goat, bestof, favorites, a themed mode, a season, m82, video, commercials or commercialsonly (set by the Game Modes menu)\nmode="%s"\n' "${m}" >> "${ini}"
	fi
	sync
}

# samd_stale: the running engine is not the samd on the card. update_all
# and Update SAM replace the file, but the engine started before keeps
# running the old one until a reboot (2026-12-17: a user had the new keys
# on the card and the old engine reading their keyboard).
function samd_stale() {
	local disk run
	disk=$("${samd_bin}" version 2>/dev/null)
	[[ "$("${samd_bin}" status 2>/dev/null)" =~ \"version\":\"([^\"]*)\" ]] && run=${BASH_REMATCH[1]}
	[[ -n "${disk}" && -n "${run}" && "${disk}" != "${run}" ]]
}

function samd_daemon() {
	if samd_running; then
		# An old engine: restart it, unless a session is playing (the next
		# start or the menu does it then).
		if samd_stale && ! samd_playing; then
			echo "$(date +%T) samd: the running engine is not the one on the card: restarting" >> "${samd_log}" 2>/dev/null
			killall -q samd 2>/dev/null
			for _ in $(seq 1 30); do pidof samd >/dev/null || break; sleep 0.1; done
		else
			return 0
		fi
	fi
	autoplay_check
	samd_migrate_mode
	music_upgrade
	tmux kill-session -t MCP &>/dev/null
	killall -q MiSTer_SAM_MCP MiSTer_SAM_joy.py MiSTer_SAM_keyboard.py MiSTer_SAM_mouse.py 2>/dev/null
	# The bash engine's player, which Update All does not remove (it was
	# never in its database): Update SAM removes it too.
	rm -f "${mrsampath}/mplayer" "${mrsampath}/libtinfo.so.6" 2>/dev/null
	# Keep the log in RAM and small.
	[ -f "${samd_log}" ] && [ "$(stat -c %s "${samd_log}" 2>/dev/null || echo 0)" -gt 1048576 ] && mv -f "${samd_log}" "${samd_log}.1"
	setsid "${samd_bin}" daemon -v </dev/null >>"${samd_log}" 2>&1 &
	for _ in $(seq 1 50); do
		if samd_running; then
			# At boot (idle start), fetch the video player in the background.
			(samd_video_setup &>/dev/null &)
			return 0
		fi
		sleep 0.1
	done
	echo "SAM's engine did not start. See ${samd_log}" >&2
	return 1
}

# samd_cmd sends one command (start, stop, next, play, playcurrent,
# ignore, status) to the engine.
function samd_cmd() {
	"${samd_bin}" "$@"
}

# get_h264player installs SAM's build of the MiSTer H264 core and its file
# player (fork of github.com/owenb321/MiSTer_h264_decoder v1.1.0, branch
# sam/small-framebuffer), which SAM video uses under samd instead of mplayer.
# Installing SAM's build directly avoids downloading or unpacking the upstream
# release's OSD-enabled player.
declare -g h264_version="v1.1.0"
declare -g h264_player="/media/fat/h264player/h264player"

function get_h264player() {
	samd_h264_player --install
}

# samindex builds game lists with samd's indexer (the old samindex's options).
function samindex() {
	"${samd_bin}" index "$@"
}

# samd_monitor opens the SAM controller: what SAM plays, its log, keys to
# skip, play, ignore, search and stop. q leaves; SAM keeps running.
# samd_h264_player installs SAM's build of the player and core
# (github.com/mrchrisster/MiSTer_h264_decoder, branch sam/small-framebuffer):
# it plays on a small framebuffer, so fb_terminal=2 (a CRT-sized console)
# needs no MiSTer.ini change, and `play FILE` draws nothing on /dev/fb0 (no
# panel, no menu flashing between commercials). With it comes SAM's build of
# the core, black instead of the colour bars while a commercial starts: it
# goes to _Other/ as H264_<date>.rbf, named above the release's so the
# player's `_Other/H264` loads it. sam_build.txt beside the player says which
# build is in place; a newer SAM replaces both once.
# Without --install, it only upgrades an already-installed h264player.
declare -g h264_sam_build="4931128"
declare -g h264_sam_size="6729112"
declare -g h264_sam_core="H264_20261218.rbf"
function samd_h264_player() {
	local install=0
	[ "$1" == "--install" ] && install=1
	local dir="${h264_player%/*}"
	if (( install == 0 )) && [ ! -x "${h264_player}" ]; then
		return 0
	fi
	if [ -x "${h264_player}" ] && [ "$(stat -c %s "${h264_player}" 2>/dev/null)" == "${h264_sam_size}" ] && [ "$(cat "${dir}/sam_build.txt" 2>/dev/null)" == "${h264_sam_build}" ] && [ -f "/media/fat/_Other/${h264_sam_core}" ]; then
		return 0
	fi
	# One install at a time: an update, sam_start and the daemon's background
	# video setup all call this, and two copies writing the same files could
	# race or corrupt them. Whoever waited re-checks: the other may have
	# installed it already.
	exec 8>/tmp/.sam_h264_install.lock
	flock 8 2>/dev/null
	if [ -x "${h264_player}" ] && [ "$(stat -c %s "${h264_player}" 2>/dev/null)" == "${h264_sam_size}" ] && [ "$(cat "${dir}/sam_build.txt" 2>/dev/null)" == "${h264_sam_build}" ] && [ -f "/media/fat/_Other/${h264_sam_core}" ]; then
		exec 8>&-
		return 0
	fi
	echo "Installing SAM's H264 player and core build ${h264_sam_build}..."
	local tp tc main_base="https://raw.githubusercontent.com/mrchrisster/MiSTer_SAM/main"
	tp="$(mktemp /tmp/h264player.sam.XXXXXX)" && tc="$(mktemp /tmp/H264_sam.rbf.XXXXXX)" || { exec 8>&-; return 1; }
	if ! { curl_download "${tp}" "${raw_base}/.MiSTer_SAM/h264player" && [ "$(stat -c %s "${tp}" 2>/dev/null)" == "${h264_sam_size}" ]; }; then
		if [ "${raw_base}" == "${main_base}" ] || ! curl_download "${tp}" "${main_base}/.MiSTer_SAM/h264player"; then
			echo "Download failed: ${raw_base}/.MiSTer_SAM/h264player" >&2
			rm -f "${tp}" "${tc}"
			exec 8>&-
			return 1
		fi
	fi
	if ! { curl_download "${tc}" "${raw_base}/.MiSTer_SAM/H264_sam.rbf" || { [ "${raw_base}" != "${main_base}" ] && curl_download "${tc}" "${main_base}/.MiSTer_SAM/H264_sam.rbf"; }; }; then
		echo "Download failed: ${raw_base}/.MiSTer_SAM/H264_sam.rbf" >&2
		rm -f "${tp}" "${tc}"
		exec 8>&-
		return 1
	fi
	chmod +x "${tp}"
	mkdir -p "${dir}" /media/fat/_Other
	mv -f "${tp}" "${h264_player}"
	# an earlier SAM core build goes; any release core stays untouched
	local old; old="$(cat "${dir}/sam_core.txt" 2>/dev/null)"
	[ -n "${old}" ] && [ "${old}" != "${h264_sam_core}" ] && rm -f "/media/fat/_Other/${old}"
	mv -f "${tc}" "/media/fat/_Other/${h264_sam_core}"
	echo "${h264_sam_core}" > "${dir}/sam_core.txt"
	echo "${h264_sam_build}" > "${dir}/sam_build.txt"
	echo "${h264_version}" > "${dir}/h264_version.txt"
	sync
	echo "Installed: ${h264_player}"
	exec 8>&-
}

# samd_mode_lists fetches the lists a game mode needs (GOAT, M82, Best of,
# the seasons) if a
# fresh install or a reset left them out.
function samd_mode_lists() {
	local ini="/media/fat/Scripts/MiSTer_SAM.ini" mode f
	mode=$(sed -n 's/^mode="\{0,1\}\([^"]*\).*/\1/p' "${ini}" 2>/dev/null | head -1)
	case "${mode,,}" in
		goat) f=sam_goat_list.txt ;;
		m82)  f=m82_list.txt ;;
		bestof) [ -s "${mrsampath}/SAM_Bestof/index.txt" ] || get_bestof_lists; return 0 ;;
		halloween|christmas|valentine|lunarnewyear|summer)
			ls "${mrsampath}/SAM_Seasonal/"*"_${mode,,}.txt" &>/dev/null || get_seasonal_lists; return 0 ;;
		holidays)
			ls "${mrsampath}/SAM_Seasonal/"*_summer.txt &>/dev/null || get_seasonal_lists
			[ -s "${mrsampath}/SAM_Bestof/index.txt" ] || get_bestof_lists; return 0 ;;
		timemachine|consolewars|samegame|saturday|arcadenight|sportsbar|hiddengems)
			[ -s "${mrsampath}/SAM_Themes/index.txt" ] || get_theme_lists
			[ "${mode,,}" == consolewars ] && { [ -s "${mrsampath}/SAM_Bestof/index.txt" ] || get_bestof_lists; }
			return 0 ;;
		*) return 0 ;;
	esac
	[ -s "${gamelistpath}/${f}" ] || [ -s "${gamelistpath}/${f%.txt}_custom.txt" ] && return 0
	mkdir -p "${gamelistpath}"
	if [ -s "${gamelistpath}/${f%.txt}.default.txt" ]; then
		cp -f "${gamelistpath}/${f%.txt}.default.txt" "${gamelistpath}/${f}"
		sha256sum "${gamelistpath}/${f}" 2>/dev/null | awk '{print $1}' > "${gamelistpath}/.${f%.txt}.sha256"
		return 0
	fi
	echo "Downloading the ${mode} list..."
	update_user_list "${f}"
}

# samd_video_setup fetches the H264 core and player when a video mode is
# on and they are missing (an ini edited by hand, a fresh SD card), so
# SAM video needs no setup.
function samd_video_setup() {
	local ini="/media/fat/Scripts/MiSTer_SAM.ini" mode sv
	[ -x "${h264_player}" ] && [ -f "${mrsampath}/SAM_Gamelists/nes_tvc.txt" ] && { samd_h264_player; return; }
	mode=$(sed -n 's/^mode="\{0,1\}\([^"]*\).*/\1/p' "${ini}" 2>/dev/null | head -1)
	sv=$(sed -n 's/^samvideo="\{0,1\}\([^"]*\).*/\1/p' "${ini}" 2>/dev/null | head -1)
	case "${mode,,}" in
		video|commercials|commercialsonly|saturday) ;;
		"") [[ "${sv,,}" == yes ]] || return 0 ;;
		*) return 0 ;;
	esac
	echo "Setting up SAM video (H264 core)..."
	get_h264player
	[ -f "${mrsampath}/SAM_Gamelists/nes_tvc.txt" ] || get_tvc_lists
}

function samd_monitor() {
	samd_daemon || return 1
	# exec: a MiSTer_SAM_on.sh left waiting behind the controller would hold
	# off SAM's idle start (samd waits while the script runs, as for updates).
	exec "${samd_bin}" controller
}

# ============== PARSE COMMANDS ===============


function parse_cmd() {
  # 1) No args ⇒ the menu (its first item starts SAM;
  #    Super_Attract_Mode_Start.sh in Scripts starts SAM in one click). With no terminal (MiSTer runs
  #    the script where no console can be shown, as on a CRT without the
  #    scaler) there is no menu to use: start SAM, as the old pre-menu
  #    did when its key read failed.
  if (( $# == 0 )); then
    if [ -t 0 ] && [ -t 1 ]; then
      sam_menu
    else
      parse_cmd start
    fi
    return
  fi

  # 2) Normalize
  local first="${1,,}"
  shift
  # The menu needs only init_data's tables; any other command gets them all.
  case "${first}" in
    menu|back|menu_*) ;;
    *) init_data_cores ;;
  esac

  # 3) Single core shorthand
  if [[ -n ${CORE_PRETTY[$first]} ]]; then
    samd_cmd stop &>/dev/null
    tmp_reset
    echo $first > "${corelistfile}.single"
    echo "${CORE_PRETTY[$first]} selected!"
    sam_start "$first"
    return
  fi

  # 4) Built-in commands (now with explicit menu handling)
  case "$first" in
    start|restart)      sam_start "$@" ;;
    startmonitor|sm)    # A running SAM is joined as it is; only a stopped one is started.
                        if [ $# -gt 0 ] || ! samd_playing; then sam_start "$@"; sleep 1; fi
                        sam_monitor ;;
    skip|next)          echo "Skipping…"
                        samd_cmd next ;;
    prev|previous)      samd_cmd prev ;;
    stop|kill)          samd_cmd stop; tmp_reset ;;
    update)             sam_update ;;
    monitor)            sam_monitor ;;
    playcurrent)        samd_cmd playcurrent ;;
    juststop)           samd_cmd stop ;;
    status)             samd_cmd status ;;
    
    enable)             env_check enable; sam_enable ;;
    setup)              env_check; sam_menu ;;
    disable)            sam_cleanup; sam_disable ;;
    ignore)             samd_cmd ignore ;;
    pause)              samd_cmd pause ;;
    
    default)            sam_update autoconfig ;;
    autoconfig|defaultb)
                        tmux kill-session -t MCP &>/dev/null
                        there_can_be_only_one
                        sam_update; mcp_start; sam_enable
                        ;;
    bootstart)          env_check bootstart; boot_sleep; mcp_start ;;
    daemon)             samd_daemon ;;
    
    menu|back)          sam_menu ;;
    help)               sam_help ;;
    sshconfig)          sam_sshconfig ;;
    
    menu_*)
		# Check if the function is actually defined before trying to run it
		if declare -F "$first" > /dev/null; then
		"$first" "$@"
		else
		echo "Error: Unknown menu function '$first'" >&2
		sam_help
		return 1
		fi
		;;   
    *)
		# Otherwise unknown (the old catch-all is now just for errors)
		echo "Unknown command: $first" >&2
		sam_help
		return 1
		;;
  esac
}




# ======== SAM MENU ========
# sam_menu_single closes any other SAM menu on this terminal. Leaving the
# Scripts screen on the MiSTer does not end the script, so each new open
# from the Scripts menu left the last one running on the same console:
# all of them read the keys and redrew their own menu (a corrupted screen
# on Christoph's CRT, 2026-12-09), and each held off the idle start.
function sam_menu_single() {
  local tty d pid ppid line
  tty=$(readlink /proc/$$/fd/0 2>/dev/null)
  [[ "${tty}" == /dev/tty* || "${tty}" == /dev/pts/* ]] || return 0
  # This menu and its parents stay.
  local -A keep=()
  pid=$$
  while [ -n "${pid}" ] && [ "${pid}" != 0 ] && [ -z "${keep[${pid}]}" ]; do
    keep[${pid}]=1
    read -r line < "/proc/${pid}/stat" 2>/dev/null || break
    line=${line##*) }; set -- ${line}; pid=$2
  done
  local -a stale=()
  # Builtins only in this loop: it visits every process, and a readlink /
  # tr / grep per process was most of the menu's opening time on the
  # MiSTer's ARM (three forks for each of ~100 processes). The command line
  # is read first (few processes are SAM's), then the terminal compared by
  # device and inode (-ef) instead of by name.
  local -a args
  for d in /proc/[0-9]*; do
    pid=${d#/proc/}
    [ -n "${keep[${pid}]}" ] && continue
    mapfile -d '' -t args 2>/dev/null < "${d}/cmdline" || continue
    [[ "${args[*]}" == *MiSTer_SAM_on.sh* ]] || continue
    [[ "${d}/fd/0" -ef "${tty}" ]] || continue
    # A subshell of this menu shares its command line: skip our children.
    read -r line < "${d}/stat" 2>/dev/null || continue
    line=${line##*) }; set -- ${line}; ppid=$2
    [ "${ppid}" == "$$" ] && continue
    stale+=("${pid}")
  done
  (( ${#stale[@]} )) || return 0
  # Only a menu sitting in dialog is closed (never one running an update
  # or a command): its dialog and the script, with KILL, which also ends
  # one stopped by the terminal.
  local -a kill=()
  for d in /proc/[0-9]*; do
    read -r line < "${d}/stat" 2>/dev/null || continue
    [[ "${line}" == *"(dialog)"* ]] || continue
    line=${line##*) }; set -- ${line}
    for pid in "${stale[@]}"; do
      [ "$2" == "${pid}" ] && kill+=("${pid}" "${d#/proc/}")
    done
  done
  (( ${#kill[@]} )) && kill -KILL "${kill[@]}" 2>/dev/null
  sleep 0.2
}

function sam_menu() {
  # --- Ensure the menu system is available before showing the menu ---
  load_menu_if_needed
  # One SAM menu per terminal.
  sam_menu_single
  # Autoplay as the user chose it; an install with no choice recorded and
  # no line is asked once.
  autoplay_check ask

  # If you were exporting CORE_PRETTY for the menu script, that logic can stay
  # in your new load_menu_if_needed() function or here. Let's assume
  # it's not needed for this example to keep it simple.

  # --- Then show the main menu dialog ---
  # SAM keeps playing while the menu is open; settings changed here apply
  # from the next game (samini_mod tells samd to reload).

  local -a items=(
              Start              "Start SAM"
              Startmonitor       "SAM controller: watch, skip, search (SSH)"
              Stop               "Stop SAM"
              separator          "-----------------------------"
              menu_presets       "Game Modes"
              menu_coreconfig    "Cores"
              menu_categories    "Game categories: hacks, betas, prototypes..."
              menu_filters       "Filters"
              menu_controls      "Controls: gamepad, keyboard, mouse, exit"
              menu_addons        "Add-ons: video, music, tty2oled"
              menu_settings      "Settings"
              menu_maintenance   "Maintenance: update, game lists, reset"
  )
  local -a opts=(--ascii-lines --no-tags --colors --no-shadow --ok-label "Select" --cancel-label "Exit"
                 --backtitle "Super Attract Mode")
  while true; do
    # The status as the menu's text. A separate status box under the
    # buttons was tried (2026-12-09): the MiSTer's dialog keeps only a
    # background tailbox beside a menu, and on a CRT console that corrupted
    # the screen once items were chosen, so it went back to this.
    dialog --clear "${opts[@]}" --title "[ Main Menu ]" \
           --menu "$(sam_menu_status)" 0 0 0 "${items[@]}" \
           2> "${sam_menu_file}"

    local rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && break
    
    # First, handle UI-only elements like separators.
    # If the user selected the separator, just restart the loop.
    if [[ "${choice,,}" == "separator" ]]; then
        continue
    fi
    
    # Everything dispatches cleanly through parse_cmd
    parse_cmd "${choice,,}"
    # Pick up ini edits made anywhere in a submenu (hand edits, resets).
    [[ "${choice,,}" == menu_* ]] && samd_reload

    # Next, previous and ignore live in the SAM controller (n, b, i).
    # The menu stays open: start and stop are quick commands, and
    # SAM plays on while you change settings.
    case "${choice,,}" in
      startmonitor|update) break ;;
      start|stop|kill|skip|next|previous|ignore) sleep 1 ;;
    esac
  done
}

# sam_menu_status is the main menu's top line: what SAM is doing now.
function sam_menu_status() {
  local st line auto
  # The old pre-menu's facts, in colour at the top (dialog --colors:
  # \Zb bold, \Z2 green, \Z1 red, \Z3 yellow, \Zn back to normal).
  # An active line, not just the name (a commented-out line is off).
  local us=""
  [ -r "${userstartup}" ] && us=$(<"${userstartup}")
  us=${us//$'\r'/}
  if [[ $'\n'"${us,,}" =~ $'\n'[^#$'\n']*mister_sam_init ]]; then
    auto="\Zb\Z2AUTOPLAY ON\Zn  starts after ${samtimeout:-60} s idle"
    [[ "${menuonly,,}" == y* ]] && auto+=" on the menu"
  else
    auto="\Zb\Z1AUTOPLAY OFF\Zn  SAM starts only from here or Super_Attract_Mode_Start.sh"
  fi
  local info="\ZbMode:\Zn ${mode:-normal}    \ZbGame time:\Zn ${gametimer:-180} s    \ZbMute:\Zn ${mute:-yes}"
  # No engine socket, no engine: skip starting samd just to hear so.
  if [ -S /tmp/.SAM_tmp/samd.sock ] && st=$("${samd_bin}" status 2>/dev/null); then
    if [[ "${st}" == *'"active":true'* ]]; then
      local game core
      [[ "${st}" =~ \"game\":\"([^\"]*)\" ]] && game=${BASH_REMATCH[1]}
      [[ "${st}" =~ \"core\":\"([^\"]*)\" ]] && core=${BASH_REMATCH[1]}
      game=${game//\\Z/Z}   # a game name must not carry dialog colour codes
      if [ -z "${core}" ]; then
        line="\Zb\Z3SAM IS STARTING\Zn  picking and loading a game..."
      else
        line="\Zb\Z2SAM IS PLAYING\Zn  ${game:-a game} (${core})"
      fi
    else
      line="\ZbSAM IS STOPPED\Zn"
    fi
  else
    line="\ZbSAM IS STOPPED\Zn"
  fi
  printf '%s\n%s\n%s\n\nChanges apply from the next game.' "${line}" "${auto}" "${info}"
}

# samd_reload tells a running samd to re-read MiSTer_SAM.ini after the
# current game. Nothing happens if SAM is stopped (it reads the ini when it
# starts).
function samd_reload() {
  [ -S /tmp/.SAM_tmp/samd.sock ] && "${samd_bin}" reload &>/dev/null
  return 0
}

function load_menu_if_needed() {
  # If already loaded, do nothing.
  if (( MENU_LOADED == 1 )); then
    return 0
  fi

  local menu_script="${mrsampath}/MiSTer_SAM_menu.sh"

  # Check if the menu script actually exists before trying to source it
  if [[ ! -f "$menu_script" ]]; then
    echo "Error: SAM is not fully installed."
    echo "Menu script not found at: $menu_script" >&2
    # Optionally, exit or show a dialog error
    env_check
    return 1
  fi
  
  # Add a debug message to confirm the source is being attempted
  # echo "Sourcing menu script..." >&2

  # Source the script and set the flag
  source "$menu_script"
  MENU_LOADED=1
}



# ======== SAM OPERATIONAL FUNCTIONS ========







# ──────────────────────────────────────────────────────────────────────────────
# Main core picker
# ──────────────────────────────────────────────────────────────────────────────
function pick_core() {
    # Check if this is a first run by seeing if any gamelists exist.
    local gamelist_count
    gamelist_count=$(find "$gamelistpath" -maxdepth 1 -type f -name '*_gamelist.txt' | wc -l)

    if [ "$gamelist_count" -eq 0 ]; then
        samdebug "First run detected (no gamelists). Prioritizing Arcade core."
        # As a safety check, ensure 'arcade' is an available core.
        if [[ " ${corelistall[*]} " =~ " arcade " ]]; then
            nextcore="arcade"
            samdebug "Selected initial core: arcade"
			create_all_gamelists
            return # Exit the function immediately
        else
            samdebug "Arcade core not available. Falling back to normal selection."
        fi
    fi

    # If it's not a first run, proceed with the standard mode selection.
    if [[ "$coreweight" == "yes" ]]; then
        pick_core_weighted
    elif [[ "$samvideo" == "yes" ]]; then
        pick_core_samvideo "$1"
    else
        pick_core_standard
    fi

    # Fallback in case a selection function failed
    if [[ -z "$nextcore" ]]; then
        samdebug "nextcore empty. Using arcade core as fallback."
        nextcore="arcade"
    fi
}

# 1) Uniform random selection

function pick_core_standard() {
    nextcore=$(printf "%s\n" "${corelisttmp[@]}" \
               | shuf --random-source=/dev/urandom -n1)
    samdebug "Picked core (standard): $nextcore"
}

# 2) SAM-video mode (Weighted by _tvc.txt)

declare -A SAMVC        # tvc counts per core
SAMVTOTAL=0             # sum of all counts
SAMVIDEO_INIT_SENTINEL="/tmp/.SAM_tmp/samvideo_init"


function init_core_samvideo() {
    local arr_name=$1
    local core cnt tvc
    local -n arr_ref=$arr_name

    # always (re)load counts into SAMVC & SAMVTOTAL
    SAMVTOTAL=0
    if [[ -f "$core_count_file" ]]; then
        while IFS="=" read -r core cnt; do
            if [[ "$core" == total_count ]]; then
                SAMVTOTAL=$cnt
            else
                SAMVC["$core"]=$cnt
            fi
        done < "$core_count_file"
    else
        for core in "${arr_ref[@]}"; do
            tvc="${gamelistpath}/${core}_tvc.txt"
            cnt=0
            [[ -f "$tvc" ]] && cnt=$(jq -r 'keys|length' "$tvc" 2>/dev/null || echo 0)
            SAMVC["$core"]=$cnt
            (( SAMVTOTAL += cnt ))
        done

        mkdir -p "$(dirname "$core_count_file")"
        : > "$core_count_file"
        for core in "${!SAMVC[@]}"; do
            echo "$core=${SAMVC[$core]}" >> "$core_count_file"
        done
        echo "total_count=$SAMVTOTAL" >> "$core_count_file"
    fi

    # print table only once, guarded by sentinel
    if [[ ! -f "$SAMVIDEO_INIT_SENTINEL" ]]; then
        echo -e "\nCore      TVC-Entries   Percent"
        printf '%.0s─' {1..34}; echo
        for core in "${!SAMVC[@]}"; do
            cnt=${SAMVC[$core]}
            if (( SAMVTOTAL > 0 )); then
                pct=$(awk "BEGIN{printf \"%.2f\", ($cnt*100)/$SAMVTOTAL}")
            else
                pct="0.00"
            fi
            printf "%-8s %10d   %6s%%\n" "$core" "$cnt" "$pct"
        done | sort -k2 -nr
        echo "─────────────────────────────────────────────────────────────────────────────"

        # ensure sentinel directory exists and create sentinel
        mkdir -p "$(dirname "$SAMVIDEO_INIT_SENTINEL")"
        touch "$SAMVIDEO_INIT_SENTINEL"
    fi
}


function pick_core_samvideo() {
    local arr_name=$1
    local -n array=$arr_name

	init_core_samvideo "$arr_name" 

    # now do the weighted pick
    nextcore=$(pick_weighted_random SAMVC "$SAMVTOTAL")
    [[ -z "$nextcore" ]] && nextcore="${array[0]}"

    # debug likelihood
    local w=${SAMVC[$nextcore]:-0}
    local likelihood
    likelihood=$(awk "BEGIN{printf \"%.2f\", ($w*100)/$SAMVTOTAL}")
    samdebug "Picked core (samvideo): $nextcore (likelihood: ${likelihood}%)"
}


# 3) Core-weight mode (weighted by games per core)

declare -A COREWC    # raw game counts per core
declare -A COREP     # mirror of COREWC for pick_weighted_random
TOTAL_GAME_COUNT=0
COREWEIGHT_INITIALIZED=0


function init_core_weighted() {
    # only run once
    (( COREWEIGHT_INITIALIZED )) && return
    COREWEIGHT_INITIALIZED=1

    echo -n "Please wait while calculating core weights..."

    # a) ensure every core has a gamelist
    for c in "${corelist[@]}"; do
        f="${gamelistpathtmp}/${c}_gamelist.txt"
        [[ -f "$f" ]] || check_list "$c" >/dev/null
    done

    # b) build raw counts & total
    TOTAL_GAME_COUNT=0
    for c in "${corelist[@]}"; do
        f="${gamelistpathtmp}/${c}_gamelist.txt"
        if [[ -f "$f" ]]; then
            COREWC["$c"]=$(wc -l < "$f")
            (( TOTAL_GAME_COUNT += COREWC["$c"] ))
        fi
    done

    # c) fallback to equal if truly empty
    if (( TOTAL_GAME_COUNT == 0 )); then
        for c in "${corelist[@]}"; do
            COREWC["$c"]=1
        done
        TOTAL_GAME_COUNT=${#corelist[@]}
    fi

    # d) mirror COREWC → COREP for picking
    for c in "${!COREWC[@]}"; do
        COREP["$c"]=${COREWC["$c"]}
    done

    # e) print table of counts & percentages
    echo -e "\nCore      Games   Percent"
    printf '%.0s─' {1..28}; echo
    for core in "${!COREWC[@]}"; do
        cnt=${COREWC[$core]}
        pct=$(awk "BEGIN{printf \"%.2f\", ($cnt*100)/${TOTAL_GAME_COUNT}}")
        printf "%-8s %6d   %6s%%\n" "$core" "$cnt" "$pct"
    done | sort -k2 -nr

    echo " Done."
}



function pick_core_weighted() {
    init_core_weighted

    # fast pick from prebuilt COREP/TOTAL_GAME_COUNT
    nextcore=$(pick_weighted_random COREP "$TOTAL_GAME_COUNT")
    [[ -z "$nextcore" ]] && nextcore="${corelist[0]}"

    # debug likelihood
    local w=${COREP[$nextcore]}
    local likelihood=$(awk "BEGIN{printf \"%.2f\", ($w*100)/$TOTAL_GAME_COUNT}")
    samdebug "Picked core (coreweight): $nextcore (likelihood: ${likelihood}%)"
}


function pick_weighted_random() {
    local -n weights=$1
    local total=$2
    (( total<=0 )) && echo "" && return

    local pick sum=0
    pick=$(shuf --random-source=/dev/urandom -i 1-"$total" -n1)
    for key in "${!weights[@]}"; do
        (( sum += weights[$key] ))
        if (( pick <= sum )); then
            echo "$key"
            return
        fi
    done
    echo ""
}


# ──────────────────────────────────────────────────────────────────────────────
# Game Picker and Checker
# ──────────────────────────────────────────────────────────────────────────────



# ──────────────────────────────────────────────────────────────────────────────
# Gamelist Builder
# ──────────────────────────────────────────────────────────────────────────────
function build_mra_list() {
    # Accept core and destination directory arguments
    local core_type="$1"
    local dest_dir="${2:-$gamelistpath}"
    local output_file="${dest_dir}/${core_type}_gamelist.txt"
    local mra_path

    # 1. Determine the correct search path based on the core.
    case "${core_type}" in
        "stv")
            mra_path="/media/fat/_Arcade/_ST-V"
            ;;
        "arcade")
            mra_path="/media/fat/_Arcade"
            ;;
        "laserdisc")
            # laserdisc_setup.sh's launchers (the LaserdiscGames core's MRAs
            # that load a disc); samd also drops those whose disc is gone
            mra_path="/media/fat/_Arcade/_Laserdisc Games"
            ;;
        *)
            samdebug "ERROR: build_mra_list called with unsupported core '${core_type}'"
            return 1
            ;;
    esac

    # 2. Check if the search directory exists.
    if [ ! -d "${mra_path}" ]; then
        echo "The path ${mra_path} does not exist!"
        : > "${output_file}" # Create empty list to prevent re-running
        return 0
    fi

    # Check if the directory contains any MRA files before running a full find.
    if ! find "${mra_path}" -type f -iname "*.mra" -print -quit | grep -q .; then
        echo "The path ${mra_path} contains no MRA files!"
        : > "${output_file}" # Create empty list
        return 0
    fi

    # 3. Build the list directly into the destination file using find.
    if [[ "${core_type}" == "arcade" ]]; then
        # laserdisc games are their own core; the LaserdiscGames core's own
        # MRAs in _Arcade load no disc (samd checks the core, bash the folder)
        find "${mra_path}" -not -path '*/.*' -not -path '*/_Laserdisc Games/*' -type f -iname "*.mra" > "${output_file}"
    else
        find "${mra_path}" -not -path '*/.*' -type f -iname "*.mra" > "${output_file}"
    fi
    
    samdebug "Created ${core_type} MRA gamelist in '${dest_dir}'."
    sync "${output_file}"
}

function build_mgl_list() {
    # Accept core and destination directory arguments
    local core_type="$1"
	local dest_dir="${2:-$gamelistpath}"

    # Define paths, making the output file dynamic
    local search_paths
    local output_file="${dest_dir}/${core_type}_gamelist.txt"
    local game_count
    local existing_paths=()

    # Determine which directories to search based on the core
    case "${core_type}" in
       "ao486")
           search_paths=(
               "/media/fat/_DOS Games"
               "/media/fat/_Computer/_DOS Games"
               "/media/fat/games/ao486/_DOS"
               "/media/usb0/games/ao486/_DOS"
           )
           ;;
       "x68k")
           search_paths=(
               "/media/fat/_X68000 Games"
               "/media/fat/_Computer/_X68000 Games"
           )
           ;;
       "mgls")
           IFS=',' read -ra search_paths <<< "${mgls_dirs}"
           ;;
       *)
           samdebug "No MGL search path defined for ${core_type}."
           return 1
           ;;
    esac

    # Collect only the search paths that actually exist
    for path in "${search_paths[@]}"; do
        [ -d "$path" ] && existing_paths+=("$path")
    done

    # If no valid search directories were found, create an empty list and exit
    if [ ${#existing_paths[@]} -eq 0 ]; then
        samdebug "No valid MGL search directories found for ${core_type}."
        : > "${output_file}" # Create empty list to prevent retry loops
        return 0
    fi

    # Run find on existing paths and write directly to the destination file
    find "${existing_paths[@]}" -type f -iname '*.mgl' 2>/dev/null > "${output_file}"

    # If the resulting list is empty, disable the core
    if [ ! -s "${output_file}" ]; then
        samdebug "No .mgl files found for ${core_type}—disabling core."
        delete_from_corelist "${core_type}"
        delete_from_corelist "${core_type}" tmp
        return 1
    fi

    game_count=$(wc -l < "${output_file}")
    samdebug "Created ${core_type} gamelist in '${dest_dir}' with ${game_count} entries."
}

function build_amiga_list() {
    # Accept core and destination directory arguments for consistency
	local dest_dir="${2:-$gamelistpath}"
	
    # Define paths; the output file is now dynamic based on dest_dir
    local demos_file="${amigapath}/listings/demos.txt"
    local games_file="${amigapath}/listings/games.txt"
    local output_file="${dest_dir}/amiga_gamelist.txt"

    # Check if the source 'games.txt' exists
    if [ ! -f "${games_file}" ]; then
        echo "ERROR: Can't find Amiga games.txt file at '${games_file}'"
        # Create an empty file at the destination to prevent rebuild attempts
        : > "${output_file}"
        return 1
    fi

    # Start with a fresh, empty list directly at the final destination
    > "${output_file}"

    # Append demos to the output file if selected
    if [[ "${amigaselect}" == "demos" ]] || [[ "${amigaselect}" == "all" ]]; then
        if [ -f "${demos_file}" ]; then
            sed 's/^/Demo: /' "${demos_file}" >> "${output_file}"
        else
            samdebug "Demos list not found at ${demos_file}"
        fi
    fi

    # Append games to the output file if selected
    if [[ "${amigaselect}" == "games" ]] || [[ "${amigaselect}" == "all" ]]; then
        cat "${games_file}" >> "${output_file}"
    fi

    # Verify that the final list is not empty
    if [ ! -s "${output_file}" ]; then
        samdebug "No Amiga games or demos matched current selection (${amigaselect})."
        return 1
    fi

    local total_entries
    total_entries="$(wc -l < "${output_file}")"
    samdebug "${total_entries} Amiga Games and/or Demos found for list in '${dest_dir}'."
}

# General Romfinder
function build_gamelist() {
    local core="$1"
	local outdir="${2:-$gamelistpath}"
    local file rc
    local is_initial_build=0

    # Determine if this is an "initial" build by checking the output path.
    # This makes the function's behavior dependent on its direct inputs.
    if [[ "$outdir" == "$gamelistpath" ]]; then
        is_initial_build=1
    fi

    # 1. PRE-FLIGHT CHECK: Only for initial builds, skip if another indexer is running.
    if (( is_initial_build )) && ps | grep -q '[s]amindex'; then
        samdebug "samindex already in flight; skipping full build for ${core}"
        return 0
    fi

    samdebug "Building gamelist for ${core} in ${outdir}"

    # 2. SETUP: Ensure output directory exists and let the filesystem settle.
    mkdir -p "$outdir"
    sync "$outdir"
    sleep 1

    # 3. EXECUTION: Run the indexer to generate the list.
    # The old samindex is run twice because it could miss files on the first
    # pass (it ignored read errors). samd's indexer retries reads and keeps
    # the old list when a scan is incomplete, so once is enough.
    samindex -q -s "$core" -o "$outdir"
    rc=$?

    # 4. POST-PROCESSING: Handle results and cleanup.
    file="${outdir}/${core}_gamelist.txt"

    # Only perform special error handling and seeding for initial builds.
    if (( is_initial_build )); then
        # On initial build, an exit code > 1 means "no games found".
        if (( rc > 1 )); then
            delete_from_corelist "$core"
            echo "Can't find games for ${CORE_PRETTY[$core]}"
            samdebug "build_gamelist returned code $rc for $core"
            return 1 # Return an error
        fi

        mkdir -p "${gamelistpathtmp}"
        cp "${file}" "${gamelistpathtmp}/${core}_gamelist.txt" 2>/dev/null
    fi

    # Always sort and de-duplicate the final output file, regardless of build type.
    if [[ -f "$file" ]]; then
        sort -u "$file" -o "$file"
        if [[ "$core" =~ ^(saturn|psx|megacd|neogeocd|tgfx16cd|cdi|amigacd32|3do)$ ]]; then
            grep -vi "\.zip" "$file" > "${file}.tmp" && mv -f "${file}.tmp" "$file" || true
        fi
    fi

    return 0
}

# Helper to build a gamelist for a core at a specific destination.
# Arg 1: Core type (e.g., "nes")
# Arg 2: Destination directory (e.g., "/path/to/gamelists")
function ensure_list() {
    local core_type="$1"
	local dest_dir="${2:-$gamelistpath}"
    local list_file="${dest_dir}/${core_type}_gamelist.txt"
    local build_func

    # If the list already exists with content, we're done.
    if [ -s "${list_file}" ]; then
        return 0
    fi

    samdebug "Gamelist for '${core_type}' not found in '${dest_dir}'. Building..."

    # Determine which builder to use
    case "${core_type}" in
        "arcade"|"stv"|"laserdisc") build_func="build_mra_list" ;;
        "ao486"|"x68k"|"mgls") build_func="build_mgl_list" ;;
        "amiga")        build_func="build_amiga_list" ;;
        *)              build_func="build_gamelist" ;;
    esac

    # IMPORTANT: Assumes your build functions accept the destination path as an argument.
    # e.g., build_gamelist "nes" "/path/to/gamelists/comp"
    ${build_func} "${core_type}" "${dest_dir}"

    # Final check
    if [ ! -s "${list_file}" ]; then
        samdebug "ERROR: Failed to create or find games for '${core_type}' in '${dest_dir}'." >&2
        return 1
    fi
    return 0
}

# Checks and prepares gamelists for a core.
# Arg 1: Core type (e.g., "nes")
# Arg 2: [mode] - Optional, e.g., "comp" to build a competitive list.
function check_list() {
    local core_type="$1"
    local mode="$2"
    local session_list="${gamelistpathtmp}/${core_type}_gamelist.txt"

    # 1. Ensure we have Master game list if it doesn't exist. Exit if it fails.
    ensure_list "${core_type}" "${gamelistpath}" || return 1

    # 2. Create "comparison" game lists to /tmp to check if we have new games
    if [[ "${mode}" == "comp" ]]; then
        local comp_dir="${gamelistpath}/comp"
        mkdir -p "${comp_dir}" # Ensure the 'comp' subdirectory exists
        ensure_list "${core_type}" "${comp_dir}"
    fi

    # 3. Handle special session lists (GOAT, M82, etc.)
    if [ "${sam_goat_list}" == "yes" ] && [ ! -s "${gamelistpathtmp}/${1}_gamelist.txt" ]; then
        build_goat_lists
        # build_goat_lists only runs once per session; refill a core that ran out of GOAT games
        [ -s "${session_list}" ] || build_goat_core_list "${core_type}"
        return
    fi

    # m82 populate lists 
    if [ "${m82}" == "yes" ]; then
        # --- Find M82 BIOS (once per session) ---
        if [[ -z "$m82_bios_path" ]]; then 
            echo -n "M82 mode active. Finding M82 bios..."
            # Search the master NES list for the BIOS file and store its path globally
            declare -g m82_bios_path
            m82_bios_path="$(fgrep -i "m82 game" "$gamelistpath/nes_gamelist.txt" | head -n 1)"
            echo "Success."
            samdebug "m82 bios found at: $m82_bios_path"
        fi

        # --- Validate BIOS was found ---
        if [[ -z "$m82_bios_path" ]]; then 
            echo "Error: No suitable M82 BIOS found in your nes folder. The file should be named 'M82 Game[...].nes'"
            exit 1
        fi

        # --- Create the special M82 session list if it doesn't exist ---
        if [ ! -s "${session_list}" ]; then
            samdebug "Creating M82 game list from m82_list.txt"
            # Read a predefined list of game titles and build a new gamelist
            while IFS= read -r line; do 
                echo "$m82_bios_path" 
                fgrep "$line" "${gamelistpath}/nes_gamelist.txt" | head -n 1
            done < "${mrsampath}/SAM_Gamelists/m82_list.txt" > "${session_list}"

            samdebug "Found the following games: \n$(cat "${session_list}" | grep -iv m82)"
            samdebug "Found $(cat "${session_list}" | grep -iv m82 | wc -l) games"
        fi
        
        # --- Handle game skipping ---
        # If a button was pushed to skip the current game, remove it from the list
        if [ "${update_done}" -eq 1 ]; then
            sed -i '1d' "${session_list}"
        fi
        
		sync
		
        # --- Finalize M82 state for this cycle ---
        gametimer="21"
        update_done=0
        return
    fi

    # 4. Default action: Copy the master list to the temp session directory if no
    #    special session list (like M82) was created.
    if [ ! -s "${session_list}" ]; then
        cp "${gamelistpath}/${core_type}_gamelist.txt" "${session_list}" 2>/dev/null
    fi
	
	filter_list "${nextcore}"
	if [ $? -ne 0 ]; then 
		samdebug "filter_list encountered an error"
	fi	

    return 0
}

# Create all gamelists in the background
function create_all_gamelists() {
    # This function now only runs once per script invocation.
    if (( gamelists_created )); then
        return 0
    fi
    gamelists_created=1

    # Run the entire process in a subshell in the background (&)
    (
        # Wait a moment before starting the background build to keep resources free.
        sleep 15

        samdebug "Starting background build of standard gamelists..."

        for c in "${corelist[@]}"; do
            # Only process non-special cores
            if [[ ! " ${special_cores[*]} " =~ " ${c} " ]]; then
                # Use the dispatcher to handle the check and call the correct builder.
                # This is cleaner and respects your modular design.
                ensure_list "${c}" "${gamelistpath}"
            fi
        done
        
        samdebug "Background build process complete."
    ) &
}

function schedule_gamelist_updates() {
        local core
		[[ "$check_for_new_games" != "Yes" ]] && return
        for core in ${corelist//,/ }; do
                check_list_update "$core"
        done
}

function check_list_update() {
    [[ "$check_for_new_games" != "Yes" ]] && return
    local core="$1"
    local orig="${gamelistpath}/${core}_gamelist.txt"
    local compdir="${gamelistpathtmp}/comp"
    local comp="${compdir}/${core}_gamelist.txt"
	
	# ── only run this check once per core, per session ──
	local flag_dir="${gamelistpathtmp}/.checked"
	mkdir -p "$flag_dir"
	local flag_file="$flag_dir/$core"
	if [ -e "$flag_file" ]; then
	    return
	fi
	touch "$flag_file"
	
	# Skip for special modes like M82 that have their own list logic
	if [[ "$m82" == "yes" ]]; then
		return 0
	fi

    (
		mkdir -p "$compdir"
		
		#wait before building comparison lists
		sleep 10
		
		ensure_list "$core" "$compdir"
		
		# Now, compare the sorted original list with the new sorted comparison list
		if ! diff -q <(sort "$orig") <(sort "$comp") &>/dev/null; then
			samdebug "[${core}] Gamelist has changed, updating master list…"
		
			# Log up to 10 lines of differences for debugging
			samdebug "[${core}] DIFF:"
			comm -3 <(sort "$orig") <(sort "$comp") | head -n10 | \
				while read -r ln; do samdebug "    $ln"; done
		
			# Overwrite the original list with the sorted new one
			sort "$comp" -o "$orig"
			samdebug "[${core}] Gamelist updated."
		else
			samdebug "[${core}] No changes detected in ${core} gamelist."
		fi
    ) &
}



# Rebuild one core's session list from the GOAT list
function build_goat_core_list() { # args: core
	local core="${1,,}" current_core="" line
	local session_list="${gamelistpathtmp}/${core}_gamelist.txt"
	: > "${session_list}"
	while IFS= read -r line; do
	if [[ "$line" =~ ^\[(.+)\]$ ]]; then
	  current_core="${BASH_REMATCH[1],,}"
	elif [[ "$current_core" == "$core" && "$line" =~ [^[:space:]] ]]; then
	  fgrep -i -m1 -- "$line" "${gamelistpath}/${core}_gamelist.txt" >> "${session_list}"
	fi
	done < "${gamelistpath}/sam_goat_list.txt"
	samdebug "GOAT list for '${core}' refilled with $(wc -l < "${session_list}") games"
}

function build_goat_lists() {
	local goat_flag="/tmp/.SAM_tmp/goatmode.ready"
	local goat_list_path="${gamelistpath}/sam_goat_list.txt"
	
	echo "SAM GOAT Mode active"
	
	# Already built this session?
	[[ -f "$goat_flag" ]] && return
	
	# Ensure working dir
	mkdir -p "${gamelistpathtmp}" /tmp/.SAM_tmp
	
	# Download master list if missing
	if [[ ! -f "$goat_list_path" ]]; then
	samdebug "Downloading GOAT master list..."
	get_samstuff .MiSTer_SAM/SAM_Gamelists/sam_goat_list.txt "$gamelistpath"
	fi
	
	# Parse master list into per-core tmp files
	local current_core=""
	while IFS= read -r line; do
	if [[ "$line" =~ ^\[(.+)\]$ ]]; then
	  current_core="${BASH_REMATCH[1],,}"
	  [[ ! -f "${gamelistpath}/${current_core}_gamelist.txt" ]] && build_gamelist "$current_core"
	elif [[ -n "$current_core" && "$line" =~ [^[:space:]] ]]; then
	  # Skip blank lines: an empty pattern would match the first game in the list
	  fgrep -i -m1 "$line" "${gamelistpath}/${current_core}_gamelist.txt" \
		>> "${gamelistpathtmp}/${current_core}_gamelist.txt"
	fi
	done < "$goat_list_path"
	
	# Gather cores with entries
	readarray -t corelist < <(
	find "${gamelistpathtmp}" -name "*_gamelist.txt" \
	  -exec basename {} \; | cut -d '_' -f1
	)
	printf "%s\n" "${corelist[@]}" > "${corelistfile}"
	
	# Update INI corelist if changed
	local newvalue; newvalue="$(IFS=,; echo "${corelist[*]}")"
	if ! grep -q "^corelist=\"$newvalue\"" "$samini_file"; then
		samini_mod corelist "$newvalue"
	fi
	
	# Enable GOAT flag
	if ! grep -q '^sam_goat_list="yes"' "$samini_file"; then
		samini_mod sam_goat_list yes
	fi
	
	# Mark as built
	touch "$goat_flag"
}

function build_m82_list() {
	[ ! -d "/tmp/.SAM_List" ] && mkdir /tmp/.SAM_List/ 
	[ ! -d "/tmp/.SAM_tmp" ] && mkdir /tmp/.SAM_tmp/

	if [ ! -f "${gamelistpath}"/nes_gamelist.txt ]; then
		samdebug "Creating NES gamelist"
		samindex -q -s "nes" -o "${gamelistpath}" 
		if [ $? -gt 1 ]; then
			echo "Error: NES gamelist missing. Make sure you have NES games." 
		fi
	fi
	if [ -f "${gamelistpathtmp}"/nes_gamelist.txt ]; then
		rm "${gamelistpathtmp}"/nes_gamelist.txt
	fi
	local m82_list_path="${gamelistpath}"/m82_list.txt
	# Check if the M82 list file exists
	if [ ! -f "$m82_list_path" ]; then
		echo "Error: The M82 list file ($m82_list_path) does not exist. Updating SAM now. Please try again."
		repository_url="https://github.com/mrchrisster/MiSTer_SAM"
		get_samstuff .MiSTer_SAM/SAM_Gamelists/m82_list.txt "${gamelistpath}"
	fi

	printf "%s\n" nes > "${corelistfile}"
	if [[ "$m82_muted" == "yes" ]]; then
		mute="global"
	else
		mute="no"
		only_unmute_if_needed
	fi
	gametimer="21"
	listenjoy=no
}


# ========= SAM START AND STOP =========

function sam_start() {
	local core="$1"
	env_check
	samd_daemon || return 1
	samd_video_setup
	# Start means restart: a running session ends first so new settings (a
	# roulette timer, a core) take effect.
	samd_mode_lists
	samd_cmd stop &>/dev/null
	echo "Starting SAM."
	local out
	if (( MENU_LOADED == 1 )); then
		# From the menu: say what SAM is doing until the first game takes
		# the screen. With no game lists yet (a new install) the first game
		# waits for its system's scan, which can take minutes with a mode
		# whose first systems have none of its games (Christoph, 2026-12-17).
		samd_start_from_menu ${core}
		out="$(<"${sam_start_out}")"
	else
		out=$(samd_cmd start ${core} 2>&1)
		(( $? == 0 )) && sam_start_rc=0 || sam_start_rc=1
	fi
	if (( sam_start_rc != 0 )); then
		echo "${out}" >&2
		# From the menu, say why instead of nothing happening.
		if (( MENU_LOADED == 1 )); then
			dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ SAM could not start ]" \
			       --msgbox "${out#samd: }" 0 0
		fi
		return 1
	fi
	# Started from the menu on the MiSTer's own screen (Scripts, not SSH):
	# the game takes the screen, so the menu ends here. Left waiting unseen
	# on tty2 it held off SAM's idle start for good once a button press
	# sent the MiSTer to its menu (2026-12-12). Over SSH it stays open.
	if (( MENU_LOADED == 1 )) && [[ "$(tty 2>/dev/null)" != /dev/pts/* ]]; then
		exit 0
	fi
}


declare -g sam_start_out="/tmp/.sam_start_out"
declare -gi sam_start_rc=0

# samd_status_has KEY: samd's status (JSON) shows the key's value set:
# "game" (a game or video plays), "stopped_error".
function samd_status_has() {
	samd_cmd status 2>/dev/null | grep -q "\"$1\":\""
}

# samd_start_from_menu [core]: samd start, with "Starting SAM..." on the
# screen, then "Building game lists..." until the first game shows (samd
# start itself gives up waiting after 20 s; this waits on, up to 15
# minutes). Sets sam_start_rc; samd start's output is in sam_start_out.
function samd_start_from_menu() {
	local t=0 shown="" since st at
	since=$(date +%s)
	dialog --ascii-lines --backtitle "Super Attract Mode" --title "[ Starting SAM ]" \
	       --infobox "\n  Starting SAM...  \n" 5 30
	samd_cmd start "$@" >"${sam_start_out}" 2>&1 &
	local spid=$!
	while kill -0 "${spid}" 2>/dev/null; do
		sleep 0.5; t=$((t + 1))
		if [[ -z "${shown}" ]] && (( t >= 4 )); then
			samd_building_box; shown=1
		fi
	done
	wait "${spid}" && sam_start_rc=0 || sam_start_rc=1
	(( sam_start_rc == 0 )) || return
	# Started; no game yet while the lists build: wait for it here.
	while (( t < 1800 )) && ! samd_status_has game; do
		if ! samd_cmd status 2>/dev/null | grep -q '"active":true'; then
			# The session ended: an error ("no core has a playable game")
			# or a stop from elsewhere.
			st=$(samd_cmd status 2>/dev/null)
			at=$(sed -n 's/.*"stopped_at":\([0-9]*\).*/\1/p' <<<"${st}")
			if [[ "${st}" == *'"stopped_error":"'* ]] && (( ${at:-0} >= since )); then
				sed -n 's/.*"stopped_error":"\([^"]*\)".*/SAM stopped: \1/p' <<<"${st}" >"${sam_start_out}"
				sam_start_rc=1
			fi
			return
		fi
		[[ -n "${shown}" ]] || { samd_building_box; shown=1; }
		sleep 0.5; t=$((t + 1))
	done
}

function samd_building_box() {
	local st cur_mode
	st=$(samd_cmd status 2>/dev/null)
	cur_mode=$(sed -n 's/.*"mode":"\([^"]*\)".*/\1/p' <<<"${st}")
	[ -z "${cur_mode}" ] && cur_mode=$(sed -n 's/^mode="\{0,1\}\([^"]*\).*/\1/p' "${samini_file}" 2>/dev/null | head -1)
	if [[ "${cur_mode,,}" == "commercials" || "${cur_mode,,}" == "commercialsonly" ]]; then
		dialog --ascii-lines --backtitle "Super Attract Mode" --title "[ Starting SAM ]" \
		       --infobox "\nDownloading first commercial...\n\nSAM is downloading a TV commercial from archive.org. Playback starts as soon as it is ready.\n" 9 52
		return
	fi
	dialog --ascii-lines --backtitle "Super Attract Mode" --title "[ Starting SAM ]" \
	       --infobox "\nBuilding game lists...\n\nSAM is looking for the games on your storage. The first game starts as soon as one is found: on a first start this can take a few minutes.\n" 10 52
}


function boot_sleep() { #Wait for rtc sync
	unset end
	end=$((SECONDS+60))
	while [ $SECONDS -lt $end ]; do
		if [[ "$(date +%Y)" -gt "2020" ]]; then 
			break
		else
			sleep 1
		fi 
	done
}

function there_can_be_only_one() {
  echo "Stopping other running instances of ${samprocess}…"

  # 1) kill any tmux “SAM” session
  tmux kill-session -t SAM 2>/dev/null || true

  # 2) patterns to match in the ps output
  local patterns=(
    "MiSTer_SAM_on.sh initial_start"
    "MiSTer_SAM_on.sh loop_core"
    "MiSTer_SAM_on.sh bootstart"
    "MiSTer_SAM_init start"
  )

  # 3) for each pattern, find and kill all matching PIDs
  local pat pid
  for pat in "${patterns[@]}"; do
    ps -o pid,args \
      | grep "$pat" \
      | grep -v grep \
      | awk '{print $1}' \
      | while read -r pid; do
          [[ -n "$pid" ]] && kill -9 "$pid" 2>/dev/null
        done
  done

  # give it a moment
  sleep 1
}






# ======== UTILITY FUNCTIONS ========

function mcp_start() {
	# MCP monitors when SAM should be launched. 
	# "menuonly" and "samtimeout" determine when MCP launches SAM
	# samd is the watcher.
	samd_daemon
}

function tmp_reset() {
	# Keep the engine's socket and its sound-restore record.
	rm -rf /tmp/.SAM_List /tmp/SAM* /tmp/MiSTer_SAM*
	find /tmp/.SAM_tmp -mindepth 1 -maxdepth 1 ! -name 'samd.sock*' ! -name volume-restore ! -name SAMvideos -exec rm -rf {} + 2>/dev/null
	mkdir -p /tmp/.SAM_List  /tmp/.SAM_tmp 
}

function init_paths() {
	# Create folders if they don't exist
	# Builtins where they do: this runs before every menu open.
	[ -d "${mrsampath}/SAM_Gamelists" ] || mkdir -p "${mrsampath}/SAM_Gamelists"
	[ -d /tmp/.SAM_List ] || mkdir -p /tmp/.SAM_List
	: > "${tmpfile}"
	: > "${tmpfile2}"
}

function sam_cleanup() {
	# Clean up by umounting any mount binds
	#[ -f "${configpath}/Volume.dat" ] && [ ${mute} == "yes" ] && rm "${configpath}/Volume.dat"
	only_unmute_if_needed
	[ "$(mount | grep -ic "${amigapath}"/shared)" == "1" ] && umount -l "${amigapath}/shared"
	[ -d "${misterpath}/Bootrom" ] && [ "$(mount | grep -ic 'bootrom')" == "1" ] && umount "${misterpath}/Bootrom"
	[ -f "${misterpath}/Games/NES/boot1.rom" ] && [ "$(mount | grep -ic 'nes/boot1.rom')" == "1" ] && umount "${misterpath}/Games/NES/boot1.rom"
	[ -f "${misterpath}/Games/NES/boot2.rom" ] && [ "$(mount | grep -ic 'nes/boot2.rom')" == "1" ] && umount "${misterpath}/Games/NES/boot2.rom"
	[ -f "${misterpath}/Games/NES/boot3.rom" ] && [ "$(mount | grep -ic 'nes/boot3.rom')" == "1" ] && umount "${misterpath}/Games/NES/boot3.rom"
	if [ "${mute}" != "no" ]; then
		readarray -t volmount <<< "$(mount | grep -iE "_(volume|afilter)\.cfg" | awk '{print $3}')"
		if [ "${#volmount[@]}" -gt 0 ]; then
			umount -l "${volmount[@]}" >/dev/null 2>&1
		fi
	fi
	if [ "${samvideo}" == "yes" ]; then
		echo 1 > /sys/class/graphics/fbcon/cursor_blink
		echo 'Super Attract Mode Video was used.' > /dev/tty1 
		echo 'Please reboot for proper MiSTer Terminal' > /dev/tty1 
		echo '' > /dev/tty1 
		echo 'Login:' > /dev/tty1 
		[ -f /tmp/.SAM_tmp/sv_corecount ] && rm /tmp/.SAM_tmp/sv_corecount
		misterini_restore
	fi
	samdebug "Cleanup done."
}

function sam_monitor() {
	samd_monitor
}

# ======== Autoplay: SAM's line in user-startup.sh ========
# Autoplay is the line in /media/fat/linux/user-startup.sh that starts
# MiSTer_SAM_init at boot. The user's choice is recorded in the ini
# (autoplay="Yes"/"No", by Enable and Disable), so a line another program
# took out (Pinedra's or other tools' rewrites of the file, 2026-12) is put
# back when the user had it on, and never when they turned it off.
declare -g autoplay_cmt="# Startup MiSTer_SAM - Super Attract Mode"

# autoplay_active: user-startup.sh has an active (not commented-out) line
# that starts SAM's init. A comment naming SAM alone does not count.
function autoplay_active() {
	[ -r "${userstartup}" ] || return 1
	tr -d '\r' < "${userstartup}" | grep -qiE '^[^#]*mister_sam_init'
}

# autoplay_state prints on, off, or broken: the line is there but the file
# has Windows line endings or a byte order mark, so the boot cannot run it.
function autoplay_state() {
	autoplay_active || { echo off; return 0; }
	if grep -q $'\r' "${userstartup}" 2>/dev/null || [ "$(head -c 3 "${userstartup}" 2>/dev/null)" = $'\xef\xbb\xbf' ]; then
		echo broken
	else
		echo on
	fi
}

# autoplay_rewrite add|remove writes user-startup.sh with SAM's lines taken
# out (any line naming mister_sam, in any case) and, for add, put in again
# right below the #! line, so that nothing before them (an exit, a program
# that does not return) keeps SAM from starting. Windows line endings and a
# byte order mark are taken out of every line: the boot cannot run them. A
# missing file is made (from MiSTer's template when there is one). Fails
# when the file cannot be written.
function autoplay_rewrite() {
	local mode="$1" f="${userstartup}" tmp="${userstartup}.sam"
	local line="[[ -e ${mrsampath}/MiSTer_SAM_init ]] && ${mrsampath}/MiSTer_SAM_init \$1 &"
	if [ ! -f "${f}" ]; then
		[ "${mode}" = add ] || return 0
		mkdir -p "${f%/*}" || return 1
		if [ -f "${userstartuptpl}" ]; then
			cp "${userstartuptpl}" "${f}" || return 1
		else
			printf '#!/bin/sh\n' > "${f}" || return 1
		fi
	fi
	# LC_ALL=C: byte-wise, so a byte order mark is three bytes in gawk too.
	LC_ALL=C awk -v mode="${mode}" -v cmt="${autoplay_cmt}" -v line="${line}" '
		{ gsub(/\r/, "") }
		NR == 1 && substr($0, 1, 3) == "\357\273\277" { $0 = substr($0, 4) }
		tolower($0) ~ /mister_sam/ { next }
		mode == "add" && !done && NR == 1 && /^#!/ { print; print ""; print cmt; print line; done = 1; next }
		mode == "add" && !done { print cmt; print line; print ""; done = 1 }
		{ print }
		END { if (mode == "add" && !done) { print cmt; print line } }' "${f}" > "${tmp}" || { rm -f "${tmp}"; return 1; }
	if cmp -s "${f}" "${tmp}"; then
		rm -f "${tmp}"
		return 0
	fi
	# exFAT: remove before the rename, as a rename over a file leaks space.
	rm -f "${f}" && mv "${tmp}" "${f}" || return 1
	sync
}

# autoplay_record Yes|No keeps the user's choice in the ini.
function autoplay_record() {
	[ -f "${samini_file}" ] || return 0
	samini_mod autoplay "$1" "${samini_file}"
}

function autoplay_wanted() {
	local v
	v=$(sed -n 's/^autoplay="\{0,1\}\([^"]*\).*/\1/p' "${samini_file}" 2>/dev/null | head -1)
	echo "${v,,}"
}

function autoplay_log() {
	echo "$(date +%T) autoplay: $*" >> "${samd_log}" 2>/dev/null
}

# autoplay_check makes Autoplay what the user chose. Line there: on, and
# recorded so, unless the ini says No (then the line goes). Missing: put back when the ini says Yes (another program
# took it out), left off for No; with nothing recorded (an install from
# before the ini had autoplay=), the menu (autoplay_check ask) asks once.
# A line the boot cannot run (Windows line endings) is repaired unless the
# user chose No. Runs when the menu opens, when samd starts and after an
# update.
function autoplay_check() {
	local ask="$1" want st
	[ -f "${samini_file}" ] || return 0
	want=$(autoplay_wanted)
	st=$(autoplay_state)
	case "${st}" in
		on)
			# The ini says No (the menu's Disable, or edited by hand): the
			# user's choice wins and the line goes. It used to be recorded
			# Yes here instead, which turned Autoplay back on (2026-12-17).
			if [ "${want}" = no ]; then
				autoplay_rewrite remove && autoplay_log "autoplay=\"No\" in the ini: SAM's line taken out of ${userstartup}"
			else
				[ "${want}" = yes ] || autoplay_record Yes
			fi
			;;
		broken)
			[ "${want}" = no ] && return 0
			if autoplay_rewrite add; then
				autoplay_log "${userstartup} had Windows line endings or a byte order mark: repaired"
				autoplay_record Yes
			fi
			;;
		off)
			case "${want}" in
				yes)
					if autoplay_rewrite add; then
						autoplay_log "SAM's line was missing from ${userstartup} (another program took it out): put back"
					else
						autoplay_log "SAM's line is missing from ${userstartup} and it cannot be written"
					fi
					;;
				no) ;;
				*) [ "${ask}" = ask ] && autoplay_ask ;;
			esac
			;;
	esac
	return 0
}

# autoplay_ask: the menu's one question for an install with no recorded
# choice and no line.
function autoplay_ask() {
	command -v dialog >/dev/null && [ -t 0 ] && [ -t 1 ] || return 0
	if dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Autoplay ]" \
	          --yesno "Autoplay is off: SAM won't start by itself when the MiSTer is idle.\n\nTurn Autoplay on?" 0 0; then
		if autoplay_rewrite add; then
			autoplay_record Yes
		else
			dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Autoplay ]" \
			       --msgbox "Could not write ${userstartup}. Autoplay is still off." 0 0
		fi
	else
		autoplay_record No
	fi
	clear
}

function sam_enable() { # Enable autoplay
	echo -n " Enabling MiSTer SAM Autoplay..."

	# Awaken daemon
	# Check for and delete old fashioned scripts to prefer /media/fat/linux/user-startup.sh
	# (https://misterfpga.org/viewtopic.php?p=32159#p32159)

	if [ -f /etc/init.d/S93mistersam ] || [ -f /etc/init.d/_S93mistersam ]; then
		mount | grep "on / .*[(,]ro[,$]" -q && RO_ROOT="true"
		[ "$RO_ROOT" == "true" ] && mount / -o remount,rw
		sync
		rm /etc/init.d/S93mistersam &>/dev/null
		rm /etc/init.d/_S93mistersam &>/dev/null
		sync
		[ "$RO_ROOT" == "true" ] && mount / -o remount,ro
	fi

	# SAM's line in user-startup.sh, first below the #! line (a file made
	# when there is none, Windows line endings taken out).
	if [ "$(autoplay_state)" != on ]; then
		echo -e "Adding SAM to ${userstartup}\n"
		if ! autoplay_rewrite add || ! autoplay_active; then
			echo " Could not write ${userstartup}: Autoplay is NOT on."
			sleep 10
			exit 1
		fi
	fi
	autoplay_record Yes
	echo "SAM install complete."
	echo -e "\n\n\n"
	source "${samini_file}"
	echo -ne "\e[1m" SAM will start ${samtimeout} sec. after boot"\e[0m"
	if [ "${menuonly,,}" == "yes" ]; then
		echo -ne "\e[1m" in the main menu"\e[0m"
	else
		echo -ne "\e[1m" whenever controller is not in use"\e[0m"
	fi
	echo -e "\e[1m" and show each game for ${gametimer} sec."\e[0m"
	echo -ne "\e[1m" First run will take some time to compile game list... please wait."\e[0m"
	echo -e "\n\n\n"
	sleep 5

	"${misterpath}/Scripts/MiSTer_SAM_on.sh" start

	exit
}

function sam_disable() { # Disable autoplay

	echo -n " Disabling SAM autoplay..."
	# Clean out existing processes to ensure we can update

	if [ -f /etc/init.d/S93mistersam ] || [ -f /etc/init.d/_S93mistersam ]; then
		mount | grep "on / .*[(,]ro[,$]" -q && RO_ROOT="true"
		[ "$RO_ROOT" == "true" ] && mount / -o remount,rw
		sync
		rm /etc/init.d/S93mistersam &>/dev/null
		rm /etc/init.d/_S93mistersam &>/dev/null
		sync
		[ "$RO_ROOT" == "true" ] && mount / -o remount,ro
	fi

	if [ -x "${samd_bin}" ]; then
		# SIGTERM: samd ends its session and gives the sound back first.
		samd_cmd stop &>/dev/null
		killall -q samd 2>/dev/null
	fi
	there_can_be_only_one
	autoplay_rewrite remove
	autoplay_record No
	: > /tmp/ACTIVEGAME
	sync
	echo " Done."
}


function env_check() {
	# Check if we've been installed
	if [ ! -x "${mrsampath}/samd" ]; then
		echo " SAM required files not found."
		echo " Installing now."
		sam_update autoconfig
		echo " Setup complete."
	fi
	#Probably offline or update_all install
	if [ ! -f "${configpath}/inputs/GBA_input_1234_5678_v3.map" ]; then
		if [ -f "${mrsampath}/inputs/GBA_input_1234_5678_v3.map" ]; then
			cp "${mrsampath}/inputs/GBA_input_1234_5678_v3.map" "${configpath}/inputs" >/dev/null
			cp "${mrsampath}/inputs/NES_input_1234_5678_v3.map" "${configpath}/inputs" >/dev/null
			cp "${mrsampath}/inputs/TGFX16_input_1234_5678_v3.map" "${configpath}/inputs" >/dev/null
			cp "${mrsampath}/inputs/SATURN_input_1234_5678_v3.map" "${configpath}/inputs" >/dev/null
			cp "${mrsampath}/inputs/MegaCD_input_1234_5678_v3.map" "${configpath}/inputs" >/dev/null
  			cp "${mrsampath}/inputs/NEOGEO_input_1234_5678_v3.map" "${configpath}/inputs" >/dev/null
		else
			get_inputmap
		fi		
	fi
}



function deletegl() {
	# In case of issues, reset game lists

	there_can_be_only_one
	if [ -d "${mrsampath}/SAM_Gamelists" ]; then
		echo "Deleting MiSTer_SAM Gamelist folder"
		rm  "${mrsampath}"/SAM_Gamelists/*_gamelist.txt
	fi

	if [ -d /tmp/.SAM_List ]; then
		rm -rf /tmp/.SAM_List
	fi

	if [ "${inmenu}" -eq 1 ]; then
		sleep 1
		sam_menu
	else
		echo -e "\nGamelist reset successful. Please start SAM now.\n"
		sleep 1
		parse_cmd stop
	fi
}


function creategl() {
	create_all_gamelists
	echo -e "\nGamelist creation successful. Please start SAM now.\n"
	sleep 1
	parse_cmd stop
}

function skipmessage() {
    local core=${1}

    # Exit immediately if the core argument is missing, for safety.
    if [ -z "${core}" ]; then
        return
    fi

    # Check the global 'skipmessage' setting AND the core-specific setting from the CORE_SKIP array.
    if [ "${skipmessage}" == "yes" ] && [ "${CORE_SKIP[${core}]}" == "yes" ]; then
        # If both are 'yes', wait for the configured time and send the button presses.
        sleep "$skiptime"
        samdebug "Button push sent for '${core}' to skip BIOS"
        if [ "${core}" == "intellivision" ]; then
            "${mrsampath}/mbc" raw_seq :1C
            sleep 1
            "${mrsampath}/mbc" raw_seq :02
            sleep 1
            "${mrsampath}/mbc" raw_seq :1C
            sleep 1
            "${mrsampath}/mbc" raw_seq :02
            sleep 1
            "${mrsampath}/mbc" raw_seq :1C
            sleep 1
            "${mrsampath}/mbc" raw_seq :03
            sleep 1
            "${mrsampath}/mbc" raw_seq :1C
        else
            "${mrsampath}/mbc" raw_seq :31
            sleep 1
            "${mrsampath}/mbc" raw_seq :31
        fi
    fi
}


function delete_from_corelist() { # delete_from_corelist core tmp
	if [ -z "$2" ]; then
		for i in "${!corelist[@]}"; do
			if [[ ${corelist[i]} = "$1" ]]; then
				unset 'corelist[i]'
				samdebug "Deleted $1 from corelist"
			fi
		done
		samdebug "Corelist now ${corelist[@]}"
		printf "%s\n" "${corelist[@]}" > "${corelistfile}"
	else
		for i in "${!corelisttmp[@]}"; do
			if [[ ${corelisttmp[i]} = "$1" ]]; then
				unset 'corelisttmp[i]'
			fi
		done
	fi
}





function mute() {
	if [ "${mute}" == "core" ]; then
		samdebug "mute=core"
		only_unmute_if_needed
		# Create empty volume files. Only SD card write operation necessary for mute to work.
		[ ! -f "${configpath}/${1}_volume.cfg" ] && touch "${configpath}/${1}_volume.cfg"
		[ ! -f "/tmp/.SAM_tmp/SAM_config/${1}_volume.cfg" ] && touch "/tmp/.SAM_tmp/SAM_config/${1}_volume.cfg"		
		for i in {1..3}; do
		  if mount | grep -iq "${configpath}/${1}_volume.cfg"; then
			samdebug "${1}_volume.cfg already mounted"
			break
		  fi

		  mount --bind "/tmp/.SAM_tmp/SAM_config/${1}_volume.cfg" "${configpath}/${1}_volume.cfg"
		  
		  if [ $? -eq 0 ]; then
			samdebug "${1}_volume.cfg mounted successfully"
			break
		  else
			echo "ERROR: Failed to mute ${1} (attempt ${i})"
			if [ $i -eq 3 ]; then
			  echo "ERROR: All attempts to mute ${1} failed... Continuing."
			fi
			sleep 2
		  fi
		done
		[[ "$(mount | grep -ic "${1}"_volume.cfg)" != "0" ]] && echo -e "\0006\c" > "/tmp/.SAM_tmp/SAM_config/${1}_volume.cfg"
		# Only keep one volume.cfg file mounted
		if [ -n "${prevcore}" ] && [ "${prevcore}" != "${1}" ]; then
			umount "${configpath}/${prevcore}_volume.cfg"
			sync
		fi	
		prevcore=${1}
	fi
}


# Helper: write_byte
# Writes a single byte (given as a two-digit hex string) into a file, then syncs.
#
# Arguments:
#   $1 = path to file (e.g. "${configpath}/Volume.dat")
#   $2 = two-digit hex string representing the byte to write (e.g. "05", "15")

function write_byte() {
  local f="$1"; local hex="$2"
  printf '%b' "\\x$hex" > "$f" && sync
}

function global_unmute() {
	local f="${configpath}/Volume.dat"
	local cur hex u
	cur=$(xxd -p -c1 "$f")
	u=$((0x$cur & 0x0F))
	hex=$(printf '%02x' "$u")
	write_byte "$f" "$hex"
	# sent unmute for interactive unmute
	mister_cmd "volume unmute"
	samdebug "WRITE TO SD: Restored Volume.dat"
}



function only_unmute_if_needed() {
  local f="${configpath}/Volume.dat"
  local cur

  # 1) Read the single-byte value, e.g. "15" if muted at level5, or "05" if unmuted
  cur=$(xxd -p -c1 "$f")

  # 2) If bit4 (0x10) *is* set, we’re currently muted → clear it
  if (( (0x$cur & 0x10) != 0 )); then
    samdebug "Volume is muted (Volume.dat=0x$cur) → unmuting now"
    global_unmute
    return 0    # indicate we did an unmute
  else
    samdebug "Volume already unmuted (Volume.dat=0x$cur) → skipping write"
    return 1    # indicate no action taken
  fi
}



function filter_list() { # args: core
    local core=${1}
    local master_list="${gamelistpath}/${core}_gamelist.txt"
    local session_list="${gamelistpathtmp}/${core}_gamelist.txt"
    
    local flag_dir="${gamelistpathtmp}/.checked"
    mkdir -p "$flag_dir"
    local flag_file="$flag_dir/$core.filtered"
    
    if [ -e "$flag_file" ]; then
        samdebug "Filters for '${core}' already applied this session. Skipping."
        return 0
    fi
    # Always start with a fresh copy of the master list in our working file.
    # In GOAT mode, filter the GOAT session list instead of replacing it with the master list.
    if [ "${sam_goat_list}" == "yes" ] && [ -s "${session_list}" ]; then
        cp -f "${session_list}" "${tmpfile}"
    else
        cp -f "${master_list}" "${tmpfile}"
    fi

    # --- Each filter now reads from $tmpfile and writes its output back to $tmpfile ---
    # --- ALL informational 'echo' commands are redirected to stderr (>&2) ---

    if [ -n "${PATHFILTER[${core}]}" ]; then
        echo "Applying path filter for '${core}': ${PATHFILTER[${core}]}" >&2
        grep -F "${PATHFILTER[${core}]}" "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
    fi

    # Disc / CD cores do not support running from inside zip archives
    if [[ "$core" =~ ^(saturn|psx|megacd|neogeocd|tgfx16cd|cdi|amigacd32|3do)$ ]]; then
        grep -vi "\.zip" "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}" || true
    fi

    if [[ "${core}" == "arcade" ]] && [ -n "${arcadeorient}" ]; then
        echo "Applying orientation filter for Arcade: ${arcadeorient}" >&2
        grep -Fi "${arcadeorient}" "${tmpfile}" > "${tmpfile}.filtered"
        if [ -s "${tmpfile}.filtered" ]; then
            mv -f "${tmpfile}.filtered" "${tmpfile}"
        else
            echo "Warning: Orientation filter produced no results." >&2
        fi
    fi

    if [ "$dupe_mode" = "strict" ]; then
        # samdebug already prints to stderr, so it's safe.
        samdebug "Using strict mode to filter duplicates..."
        awk -F'/' '
        {
            full = $0; lowpath = tolower(full)
            if ( lowpath ~ /\/[^\/]*(hack|beta|proto)[^\/]*\// ) next
            fname = $NF; if ( tolower(fname) ~ /\([^)]*(hack|beta|proto)[^)]*\)/ ) next
            name = fname; sub(/\.[^.]+$/, "", name); sub(/\s*\(.*/, "", name)
            sub(/^([0-9]{4}(-[0-9]{2}(-[0-9]{2})?)?|[0-9]+)[^[:alnum:]]*/, "", name)
            key = tolower(name); gsub(/^[ \t]+|[ \t]+$/, "", key)
            if (!seen[key]++) print full
        }' "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
    else
        awk -F'/' '!seen[$NF]++' "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
    fi
	if [ -s "${gamelistpath}/${core}_gamelist_exclude.txt" ]; then
		echo "Applying category excludelist for '${core}'..." >&2
		awk 'FNR==NR{a[$0];next} !($0 in a)' "${gamelistpath}/${core}_gamelist_exclude.txt" "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
	else
		samdebug "Excludelist for '${core}' is empty, skipping filter." >&2
	fi
    if [ -f "${gamelistpath}/${core}_excludelist.txt" ]; then
        echo "Applying standard excludelist for '${core}'..." >&2
        awk -v EXCL="${gamelistpath}/${core}_excludelist.txt" 'BEGIN{while(getline line<EXCL){raw[line]=1;name=line;sub(/\.[^.]*$/,"",name);sub(/^.*\//,"",name);names[name]=1}close(EXCL)}{file=$0;base=file;sub(/\.[^.]*$/,"",base);sub(/^.*\//,"",base);if(file in raw||base in names)next;print}' \
        "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}"
    fi

    if [ "${rating}" != "no" ]; then
        apply_ratings_filter "${core}" "${tmpfile}"
    fi

    if [[ "${exclude[*]}" ]]; then
        for e in "${exclude[@]}"; do
            grep -viw "$e" "${tmpfile}" > "${tmpfile}.filtered" && mv -f "${tmpfile}.filtered" "${tmpfile}" || true
        done
    fi

    if [ "${disable_blacklist}" == "no" ] && [ -f "${gamelistpath}/${core}_blacklist.txt" ]; then
        echo -n "Applying static screen blacklist for '${core}'... " >&2
        awk "BEGIN{while(getline<\"${gamelistpath}/${core}_blacklist.txt\"){a[\$0]=1}} {gamelistfile=\$0;sub(/\\.[^.]*\$/,\"\",gamelistfile);sub(/^.*\\//,\"\",gamelistfile);if(!(gamelistfile in a))print}" \
        "${tmpfile}" > "${tmpfile}.filtered"
        if [ -s "${tmpfile}.filtered" ]; then
            mv -f "${tmpfile}.filtered" "${tmpfile}"
        fi
	else 
		 echo -n "No blacklist filter found for '${core}'... " >&2
    fi

    cp -f "${tmpfile}" "${session_list}"
    echo "$(wc -l <"${session_list}") games are now in the active shuffle list." >&2

    if [ ! -s "${session_list}" ]; then
        echo "Error: All filters combined produced an empty list for '${core}'." >&2
        delete_from_corelist "${core}"
        return 1
    fi
	touch "$flag_file"

    return 0
}


# Helper function for the ratings filter.
function apply_ratings_filter() {
    local core=${1}
    local target_file=${2} # Pass the file to modify ($tmpfile)
		echo "Ratings Mode ${rating} active - Filtering Roms..."	
		if [ "${rating}" == "kids" ]; then
				if [ ${1} == amiga ]; then
					fgrep -f "${mrsampath}/SAM_Rated/amiga_rated.txt" <(fgrep -v "Demo:" "${gamelistpath}/amiga_gamelist.txt") | awk -F'(' '!seen[$1]++ {print $0}' > "${tmpfilefilter}"
				else
					fgrep -f "${mrsampath}/SAM_Rated/${1}_rated.txt" "${gamelistpathtmp}/${1}_gamelist.txt" | awk -F "/" '{split($NF,a," \\("); if (!seen[a[1]]++) print $0}' > "${tmpfilefilter}"
				fi
				if [ -s "${tmpfilefilter}" ]; then 
					samdebug "$(wc -l <"${tmpfilefilter}") games after kids safe filter applied."
					cp -f "${tmpfilefilter}" "${gamelistpathtmp}/${1}_gamelist.txt"
				else
					delete_from_corelist "${1}"
					delete_from_corelist "${1}" tmp
					echo "${1} kids safe filter produced no results and will be disabled."
					echo "List of cores is now: ${corelist[*]}"
					return 1
				fi
		else
			# $1 is the core name
			rated_file="${mrsampath}/SAM_Rated/${1}_mature.txt"
			if [[ ! -f "$rated_file" ]]; then
			  samdebug "No ${1}_mature.txt found—skipping mature filter."
			else
			  # load your mature names
			  mapfile -t rated_list <"$rated_file"

			  # prepare output file
			  : >"$tmpfilefilter"

			  # choose which gamelist to read (and strip Demos for amiga)
			  if [[ "$1" == "amiga" ]]; then
				gamelist_src="${gamelistpath}/amiga_gamelist.txt"
				readarray -t games < <(grep -v '^Demo:' "$gamelist_src")
			  else
				gamelist_src="${gamelistpathtmp}/${1}_gamelist.txt"
				readarray -t games < <(cat "$gamelist_src")
			  fi

			  declare -A seen
			  for line in "${games[@]}"; do
				# strip dir + extension
				name="${line##*/}"
				name="${name%.*}"
				name_lc="${name,,}"

				# loose substring match
				for entry in "${rated_list[@]}"; do
				  entry_lc="${entry,,}"
				  if [[ "$name_lc" == *"$entry_lc"* ]]; then
					if [[ -z "${seen[$name_lc]}" ]]; then
					  seen[$name_lc]=1
					  printf '%s\n' "$line" >>"$tmpfilefilter"
					fi
					break
				  fi
				done
			  done

			  if [[ -s "$tmpfilefilter" ]]; then
				samdebug "$(wc -l <"$tmpfilefilter") games after mature filter applied."
				cp -f "$tmpfilefilter" "${gamelistpathtmp}/${1}_gamelist.txt"
			  else
				delete_from_corelist "$1"
				delete_from_corelist "$1" tmp
				echo "${1} mature filter produced no results and will be disabled."
				echo "List of cores is now: ${corelist[*]}"
				return 1
			  fi
			fi

		fi
}


function samdebug() {
    local ts msg
    ts="$(date '+%Y-%m-%d %H:%M:%S')"
    msg="$*"

    if [[ "${samdebug}" == "yes" ]]; then
        # The '>&2' at the end redirects this message to stderr.
        # This prevents it from being captured by command substitution.
        echo -e "\e[1m\e[31m[${ts}] ${msg}\e[0m" >&2
    fi

    if [[ "${samdebuglog}" == "yes" ]]; then
        # Writing to a log file is already separate and is perfectly fine.
        echo "[${ts}] ${msg}" >> /tmp/samdebug.log
    fi
}

samini_mod() {
  local key="$1"
  local value="$2"
  local file="${3:-/media/fat/Scripts/MiSTer_SAM.ini}"
  local formatted="${key}=\"${value}\""

  if grep -q "^${key}=" "$file"; then
    sed -i "/^${key}=/c\\${formatted}" "$file"
  else
    echo "$formatted" >> "$file"
  fi
  # A running SAM picks up the change after the current game, so the menu
  # can be used while SAM plays.
  [ -z "${3}" ] && samd_reload
  return 0
}


function sam_sshconfig() {
	# Alias to be added
	alias_m='alias m="/media/fat/Scripts/MiSTer_SAM_on.sh"'
	alias_ms='alias ms="source /media/fat/Scripts/MiSTer_SAM_on.sh --source-only"'
	alias_u='alias u="/media/fat/Scripts/update_all.sh"'

	# Path to the .bash_profile
	bash_profile="${HOME}/.bash_profile"
	# Check if .bash_profile exists
	if [ ! -f "$bash_profile" ]; then
		touch "$bash_profile"
	fi
	   # Check if the alias already exists in the file
    if grep -Fxq "$alias_m" "$bash_profile"; then
        echo "Alias already exists in $bash_profile"
    else
        # Add the alias to .bash_profile
        echo "$alias_m" >> "$bash_profile"
		echo "$alias_ms" >> "$bash_profile"
		echo "$alias_u" >> "$bash_profile"
        echo "Alias added to $bash_profile. Please relaunch terminal. Type 'm' to start MiSTer_SAM_on.sh"
    fi
	source ~/.bash_profile
}

function sam_help() { # sam_help
	echo " start - start immediately"
	echo " skip - skip to the next game"
	echo " stop - stop immediately"
	echo ""
	echo " update - self-update"
	echo " monitor - monitor SAM output"
	echo ""
	echo " enable - enable autoplay"
	echo " disable - disable autoplay"
	echo ""
	echo " deletegl - delete all game lists"
	echo " creategl - create all game lists" 
	echo ""
	echo " menu - load to menu"
	echo ""
	echo " arcade, genesis, gba..."
	echo " games from one system only"
	exit 2
}

# ======== tty2oled FUNCTIONS ========

# --- Function to restore MiSTer.ini from backup ---
# Reverts the entire MiSTer.ini file from the backup, if enabled.
function misterini_restore() {
    # If we never planned to modify, there's nothing to restore.
    if [ "$sv_inimod" == "no" ]; then
        return 0
    fi

    echo "Restoring original MiSTer.ini..."

    # Check if our file is currently a mount point
    if mountpoint -q "$ini_file"; then
        echo "Unmounting temporary MiSTer.ini..."
        if ! sudo umount "$ini_file"; then
            echo "Error: Failed to unmount $ini_file."
            echo "You may need to unmount it manually: sudo umount $ini_fsile"
            return 1
        fi
        echo "Original MiSTer.ini restored."
    else
        echo "MiSTer.ini was not mounted. No restore needed."
    fi

    # Clean up our temporary file
    rm -f "$sv_ini_temp_file"
    
    return 0
}



function samvideo_tvc() {
    if [ ! -f "${gamelistpath}/nes_tvc.txt" ]; then
        get_samvideo
    fi

    # Setting corelist to available commercials
    unset TVC_LIST
    unset SV_TVC_CL
    for g in "${!SV_TVC[@]}"; do 
        for c in "${corelist[@]}"; do 
            if [[ "$c" == "$g" ]]; then 
                SV_TVC_CL+=("$c")
            fi
        done 
    done
    samdebug "samvideo corelist: ${SV_TVC_CL[@]}"
    pick_core SV_TVC_CL
    samdebug "nextcore = $nextcore"

    # Initialize variables
    count=0
    local gamelist_tmp="${gamelistpathtmp}/${nextcore}_tvc.txt"
    local gamelist_original="${gamelistpath}/${nextcore}_tvc.txt"

    # Ensure a local temporary copy exists or reset it if empty
	if [ ! -f "$gamelist_tmp" ] || [ ! -s "$gamelist_tmp" ] || [ "$(cat "$gamelist_tmp")" = "{}" ]; then
        samdebug "Copying original gamelist to temporary file: $gamelist_tmp"
        cp "$gamelist_original" "$gamelist_tmp"
    fi

    while [ $count -lt 15 ]; do
        if [ -f "$gamelist_tmp" ]; then
            samdebug "$gamelist_tmp found."

            # Select a random game and its corresponding entry
            sv_selected=$(jq -r 'keys[]' "$gamelist_tmp" | shuf -n 1)
            tvc_selected=$(jq -r --arg key "$sv_selected" '.[$key]' "$gamelist_tmp")

            # Remove the selected entry from the temporary file
            samdebug "Removing $sv_selected from $gamelist_tmp"
            jq --arg key "$sv_selected" 'del(.[$key])' "$gamelist_tmp" > "${gamelist_tmp}.tmp" && mv "${gamelist_tmp}.tmp" "$gamelist_tmp"
            # Save the selected game information
            echo "${tvc_selected}" > /tmp/.SAM_tmp/sv_gamename
            break
        else
            # If the file is not found, select a new core randomly
            pick_core SV_TVC_CL
            samdebug "${nextcore}_tvc.txt not found, selecting new core."
        fi

        ((count++))
    done

    echo $nextcore > /tmp/.SAM_tmp/sv_core
    samdebug "Searching for ${SV_TVC[$nextcore]}"
    if [ -z "${tvc_selected}" ]; then
        echo "Couldn't find TVC list. Selecting random game from system"
        sv_selected="$(cat ${samvideo_list} | grep -i "${SV_TVC[$nextcore]}" | shuf --random-source=/dev/urandom | head -1)"
    fi
    samdebug "Picked $sv_selected"
}





# ======== SAM UPDATE ========


# ======== The update bundle ========
# A GitHub Action (.github/workflows/bundle.yml) packs everything Update SAM
# installs (scripts, samd, mbc, lists, input maps) into one archive per
# branch, a release asset. Update SAM downloads that one file and copies
# from it: one request, and a consistent set of files (GitHub's raw file
# cache could mix old and new ones). Without a bundle it downloads file by
# file as before.
declare -g sam_bundle="/tmp/sam_bundle"

function sam_bundle_fetch() {
	local url="https://github.com/mrchrisster/MiSTer_SAM/releases/download/bundle-${branch}/SAM_${branch}.tar.gz"
	local tag="https://github.com/mrchrisster/MiSTer_SAM/releases/tag/bundle-${branch}"
	rm -rf "${sam_bundle}" /tmp/sam_bundle.tgz
	local ca=() try
	# The MiSTer's curl finds no roots unless told its bundle file.
	[ -s /etc/ssl/certs/cacert.pem ] && ca=(--cacert /etc/ssl/certs/cacert.pem)
	echo -n " Downloading the ${branch} update bundle..."
	# A 404 can be the minute the bundle is being replaced after a push:
	# try a few times before giving up.
	for try in 1 2 3 4 5; do
		if curl "${ca[@]}" --connect-timeout 15 --max-time 300 --retry 3 --retry-delay 5 --silent --show-error --fail --location \
				-o /tmp/sam_bundle.tgz "${url}" && mkdir -p "${sam_bundle}" && tar -xzf /tmp/sam_bundle.tgz -C "${sam_bundle}" \
				&& [ -s "${sam_bundle}/MiSTer_SAM_on.sh" ] && [ -s "${sam_bundle}/.MiSTer_SAM/samd" ]; then
			rm -f /tmp/sam_bundle.tgz
			echo " $(cat "${sam_bundle}/VERSION" 2>/dev/null)"
			return 0
		fi
		rm -rf "${sam_bundle}" /tmp/sam_bundle.tgz
		# A branch with no bundle at all (no bundle-<branch> release) updates
		# file by file; one that has a bundle never falls back to that,
		# which could install an older samd.
		curl "${ca[@]}" --connect-timeout 15 --max-time 30 --silent --fail --location -o /dev/null "${tag}" || {
			echo " none for ${branch}; downloading file by file."
			return 1
		}
		(( try < 5 )) && { echo -n " retrying in 15 s..."; sleep 15; }
	done
	echo ""
	echo " SAM update FAILED: the ${branch} update bundle could not be downloaded."
	echo " Nothing was changed. Try again in a minute."
	return 2
}

# replace_file puts a new copy in place as a new file (copied beside it,
# then renamed over it), never by rewriting the old one: bash reads a
# script as it runs, so a menu or monitor still open from the old
# MiSTer_SAM_on.sh read the new file's bytes at its old offset and printed
# "syntax error near unexpected token" when it went on (Christoph,
# 2026-12-09). A renamed-over file leaves the old one to whoever has it open.
function replace_file() { # replace_file SRC DEST
	cp -f "${1}" "${2}.new" && mv -f "${2}.new" "${2}" || { rm -f "${2}.new"; return 1; }
}

# bundle_file prints the bundle's copy of a raw_base URL, if it has one.
function bundle_file() { # bundle_file URL
	local rel="${1#"${raw_base}/"}"
	[ "${rel}" != "${1}" ] && [ -f "${sam_bundle}/${rel}" ] && echo "${sam_bundle}/${rel}"
}

function curl_download() { # curl_download ${filepath} ${URL}
	local b
	if b=$(bundle_file "${2}"); then
		cp -f "${b}" "${1}"
		return
	fi

	curl \
		--connect-timeout 15 --max-time 600 --retry 3 --retry-delay 5 --silent --show-error \
		--insecure \
		--fail \
		--location \
		-o "${1}" \
		"${2}"
}


function check_and_update() {
    local url="$1"
    local tmp_file="$2"
    local local_file="$3"
    local description="$4"

    local b
    if b=$(bundle_file "$url"); then
        # Up to date says nothing: an update listed every list file it
        # left alone (Christoph, 2026-12-10). Only changes are printed.
        if cmp -s "$b" "$local_file"; then
            samdebug "$description is up-to-date."
            return 0
        fi
        cp -f "$b" "$local_file" || { echo "Error: Unable to write $local_file" >&2; return 1; }
        echo "$description updated successfully."
        return 2
    fi

    # Fetch the remote file size (follow redirects)
    remote_size=$(curl -sI --location --insecure "$url" | awk '/^Content-Length:/ {size=$2} END {print size}' | tr -d '\r')
    if [ -z "$remote_size" ]; then
        echo "Error: Unable to determine the size of $description at $url" >&2
        return 1
    fi

    # Get the local file size, if it exists
    if [ -f "$local_file" ]; then
        local_size=$(stat --format="%s" "$local_file")
    else
        local_size=0
    fi

    # Debugging output
    samdebug "Remote size: $remote_size"
    samdebug "Local size: $local_size"

    # Compare sizes and update if needed
    if [ "$remote_size" -eq "$local_size" ]; then
        samdebug "$description is up-to-date."
        return 0  # File is up-to-date
    else
        echo "Updating $description..."
        curl_download "$tmp_file" "$url" || return 1  # Download failed
        mv "$tmp_file" "$local_file" || { echo "Error: Unable to move $tmp_file to $local_file" >&2; return 1; }
        echo "$description updated successfully."
        return 2  # File was updated
    fi
}




# get_samd downloads the engine. A running engine is stopped first (it
# gives the sound back as it exits) and started again afterwards. A
# download that does not run is not installed.
function get_samd() {
	local tmp="/tmp/samd.new" was_running=0
	if bundle_file "${raw_base}/.MiSTer_SAM/samd" >/dev/null; then
		echo -n " Installing samd from the update bundle..."
	else
		echo -n " Downloading samd from ${raw_base}/.MiSTer_SAM/samd..."
	fi
	if ! curl_download "${tmp}" "${raw_base}/.MiSTer_SAM/samd"; then
		echo " failed."
		rm -f "${tmp}"
		return 1
	fi
	chmod +x "${tmp}"
	if ! "${tmp}" version &>/dev/null; then
		echo " the download does not run; keeping the installed samd."
		rm -f "${tmp}"
		return 1
	fi
	if pidof samd &>/dev/null; then
		was_running=1
		killall -q samd
		for _ in $(seq 1 20); do pidof samd &>/dev/null || break; sleep 0.5; done
	fi
	mv -f "${tmp}" "${mrsampath}/samd" && chmod +x "${mrsampath}/samd"
	sync
	echo " Done."
	(( was_running )) && samd_daemon
	return 0
}

function get_samstuff() { #get_samstuff file (path)
	
	if [ -z "${1}" ]; then
		return 1
	fi

	filepath="${2}"
	if [ -z "${filepath}" ]; then
		filepath="${mrsampath}"
	fi

	if bundle_file "${raw_base}/${1}" >/dev/null; then
		echo -n " Installing ${1##*/} from the update bundle to ${filepath}/..."
	else
		echo -n " Downloading from ${raw_base}/${1} to ${filepath}/..."
	fi
	curl_download "/tmp/${1##*/}" "${raw_base}/${1}"


	if [ ! "${filepath}" == "/tmp" ]; then
		replace_file "/tmp/${1##*/}" "${filepath}/${1##*/}"
		rm -f "/tmp/${1##*/}"
	fi

	if [ "${1##*.}" == "sh" ]; then
		chmod +x "${filepath}/${1##*/}"
	fi

	echo " Done."
}

# get_tvc_lists fetches the commercial-to-game lists (SAM_Gamelists/
# <core>_tvc.txt) that TV commercial mode needs, under either engine.
function get_tvc_lists() {
	local key
	echo "Checking and updating the TV commercial lists..."
	mkdir -p "${mrsampath}/SAM_Gamelists"
	for key in "${!SV_TVC[@]}"; do
		check_and_update "${raw_base}/.MiSTer_SAM/SAM_Gamelists/${key}_tvc.txt" "/tmp/${key}_tvc.txt" \
			"${mrsampath}/SAM_Gamelists/${key}_tvc.txt" "${key}_tvc gamelist" >/dev/null
	done
}

function get_samvideo() {
	# SAM video is the H264 core: no mplayer, no yt-dlp.
	get_h264player
	get_tvc_lists
}



function get_mbc() {
    echo "Downloading mbc - Control MiSTer from cmd..."
    echo "Created for MiSTer by pocomane"
    remote_url="${raw_base}/.MiSTer_SAM/mbc"
    tmp_file="/tmp/mbc"
    local_file="${mrsampath}/mbc"

    check_and_update "$remote_url" "$tmp_file" "$local_file" "mbc"
	
}


function get_inputmap() {
    echo "Downloading input maps - needed to skip past BIOS for some systems..."
    [ ! -d "${configpath}/inputs" ] && mkdir -p "${configpath}/inputs"

    for input_file in \
        "GBA_input_1234_5678_v3.map" \
        "MegaCD_input_1234_5678_v3.map" \
        "NES_input_1234_5678_v3.map" \
        "TGFX16_input_1234_5678_v3.map" \
	"NEOGEO_input_1234_5678_v3.map" \
        "SATURN_input_1234_5678_v3.map"; do
        remote_url="${raw_base}/.MiSTer_SAM/inputs/$input_file"
        tmp_file="/tmp/$input_file"
        local_file="${configpath}/inputs/$input_file"

        check_and_update "$remote_url" "$tmp_file" "$local_file" "$input_file"
    done
    echo "Input maps updated."
}


function get_blacklist() {
    echo "Downloading blacklist files - SAM can auto-detect games with static screens and filter them out..."

    for blacklist_file in "${BLACKLIST_FILES[@]}"; do
        remote_url="${raw_base}/.MiSTer_SAM/SAM_Gamelists/$blacklist_file"
        tmp_file="/tmp/$blacklist_file"
        local_file="${mrsampath}/SAM_Gamelists/$blacklist_file"
        check_and_update "$remote_url" "$tmp_file" "$local_file" "$blacklist_file"
    done
    echo "Blacklist files updated."
}


# get_bestof_lists fetches Best of mode's lists: SAM_Bestof/index.txt names
# them, one <core>_bestof.txt a system. The user's own
# <core>_bestof_custom.txt files beside them are never touched.
function get_bestof_lists() {
	local dir="${mrsampath}/SAM_Bestof" f
	echo "Checking the best-of lists..."
	mkdir -p "${dir}"
	check_and_update "${raw_base}/.MiSTer_SAM/SAM_Bestof/index.txt" /tmp/bestof_index.txt "${dir}/index.txt" "best-of index" >/dev/null
	[ -s "${dir}/index.txt" ] || { echo "Error: could not fetch the best-of lists." >&2; return 1; }
	while IFS= read -r f; do
		f=${f%$'\r'}
		[[ "${f}" =~ ^[a-z0-9]+_bestof\.txt$ ]] || continue
		check_and_update "${raw_base}/.MiSTer_SAM/SAM_Bestof/${f}" "/tmp/${f}" "${dir}/${f}" "${f}" >/dev/null
	done < "${dir}/index.txt"
}

# get_seasonal_lists fetches the seasonal modes' lists (Halloween,
# Christmas): SAM_Seasonal/index.txt names them, <core>_<season>.txt. The
# user's own <core>_<season>_custom.txt files are never touched.
function get_seasonal_lists() {
	local dir="${mrsampath}/SAM_Seasonal" f
	echo "Checking the seasonal lists..."
	# Santa checks his twice (Christoph, 2026-12-17): said when the check
	# takes a while, never on a quick one.
	( sleep 3; echo "Checking them twice..." ) &
	local twice=$!
	mkdir -p "${dir}"
	check_and_update "${raw_base}/.MiSTer_SAM/SAM_Seasonal/index.txt" /tmp/seasonal_index.txt "${dir}/index.txt" "seasonal index" >/dev/null
	if [ ! -s "${dir}/index.txt" ]; then
		kill "${twice}" 2>/dev/null; wait "${twice}" 2>/dev/null
		echo "Error: could not fetch the seasonal lists." >&2
		return 1
	fi
	while IFS= read -r f; do
		f=${f%$'\r'}
		[[ "${f}" =~ ^[a-z0-9]+_(halloween|christmas|valentine|lunarnewyear|summer)\.txt$ ]] || continue
		check_and_update "${raw_base}/.MiSTer_SAM/SAM_Seasonal/${f}" "/tmp/${f}" "${dir}/${f}" "${f}" >/dev/null
	done < "${dir}/index.txt"
	kill "${twice}" 2>/dev/null; wait "${twice}" 2>/dev/null
	return 0
}

# get_theme_lists fetches the themed modes' lists (Time Machine, Sports
# Bar...): SAM_Themes/index.txt names them, <core>_<theme>.txt. The user's
# own <core>_<theme>_custom.txt files are never touched.
function get_theme_lists() {
	local dir="${mrsampath}/SAM_Themes" f
	echo "Checking the themed mode lists..."
	mkdir -p "${dir}"
	check_and_update "${raw_base}/.MiSTer_SAM/SAM_Themes/index.txt" /tmp/themes_index.txt "${dir}/index.txt" "themes index" >/dev/null
	[ -s "${dir}/index.txt" ] || { echo "Error: could not fetch the themed mode lists." >&2; return 1; }
	while IFS= read -r f; do
		f=${f%$'\r'}
		[[ "${f}" =~ ^[a-z0-9]+_(timemachine|samegame|saturday|arcadenight|sportsbar|hiddengems)\.txt$ ]] || continue
		check_and_update "${raw_base}/.MiSTer_SAM/SAM_Themes/${f}" "/tmp/${f}" "${dir}/${f}" "${f}" >/dev/null
	done < "${dir}/index.txt"
}

function get_ratedlist() {
	echo "Checking the kids and mature rating lists..."

	for rated_file in "${RATED_FILES[@]}"; do
		remote_url="${raw_base}/.MiSTer_SAM/SAM_Rated/$rated_file"
		tmp_file="/tmp/$rated_file"
		local_file="${mrsampath}/SAM_Rated/$rated_file"
		check_and_update "$remote_url" "$tmp_file" "$local_file" "$rated_file"
	done
	echo "Rated lists updated."
}



# mister_cmd sends one command to Main. Writing to its FIFO blocks until
# Main reads it, forever if Main is not reading (main's SAM video was
# playing: an update from it hung for 15 minutes at "Unmuting"). Give it
# two seconds.
function mister_cmd() { # mister_cmd "command"
	[ -p /dev/MiSTer_cmd ] || return 1
	( echo "${1}" > /dev/MiSTer_cmd ) 2>/dev/null &
	local p=$! i
	for i in 1 2 3 4 5 6 7 8 9 10; do
		kill -0 "${p}" 2>/dev/null || { wait "${p}"; return; }
		sleep 0.2
	done
	kill "${p}" 2>/dev/null
	wait "${p}" 2>/dev/null
	return 1
}

# old_engine_cleanup undoes what main's bash engine leaves behind when it is
# stopped without its own exit path (an update from main): its MiSTer.ini
# override (a tmpfs bind over MiSTer.ini, SAM video), its mount binds, and
# the mute it writes into the real Volume.dat on the SD card.
function old_engine_cleanup() {
	local f="/media/fat/config/Volume.dat" cur m i
	# Main's SAM video binds a changed copy over MiSTer.ini (more than once
	# if it started videos twice): take every layer off.
	for i in 1 2 3 4 5; do
		mountpoint -q /media/fat/MiSTer.ini || break
		umount -l /media/fat/MiSTer.ini 2>/dev/null || break
	done
	for m in $(mount | awk '{print $3}' | grep -iE '_volume\.cfg$|/Volume\.dat$|/[Aa]miga/shared$|/Bootrom$|/Games/NES/boot[123]\.rom$'); do
		umount -l "${m}" 2>/dev/null
	done
	rm -f /tmp/MiSTer.ini.samvideo
	# Main mutes with the mute bit (0x10) in the real Volume.dat and clears
	# it only on its own exit.
	if [ "${mute,,}" != "no" ] && [ -f "${f}" ]; then
		cur=$(xxd -p -c1 "${f}" 2>/dev/null | head -1)
		if [ -n "${cur}" ] && (( (0x${cur} & 0x10) != 0 )); then
			echo " Unmuting (the old engine's mute)..."
			write_byte "${f}" "$(printf '%02x' $((0x${cur} & 0x0F)))"
			mister_cmd "volume unmute"
		fi
	fi
	return 0
}

# update_user_list updates a shipped list that users may also edit directly
# (sam_goat_list.txt, m82_list.txt). It always refreshes <stem>.default.txt,
# and only replaces <name> when the file is missing or still matches the
# hash of the last shipped version (.<stem>.sha256). Any user-edited copy is
# kept untouched.
function update_user_list() { # update_user_list filename
	local f="$1"
	local stem="${f%.txt}"
	local dest="${gamelistpath}/${f}"
	local def="${gamelistpath}/${stem}.default.txt"
	local stamp="${gamelistpath}/.${stem}.sha256"
	check_and_update "${raw_base}/.MiSTer_SAM/SAM_Gamelists/${f}" "/tmp/${f}" "${def}" "${stem}.default.txt" >/dev/null
	[ -s "${def}" ] || return 1
	local new_hash old_hash cur_hash
	new_hash="$(sha256sum "${def}" 2>/dev/null | awk '{print $1}')"
	if [ ! -f "${dest}" ]; then
		cp -f "${def}" "${dest}" && [ -n "${new_hash}" ] && echo "${new_hash}" > "${stamp}"
		return 0
	fi
	cur_hash="$(sha256sum "${dest}" 2>/dev/null | awk '{print $1}')"
	if [ "${cur_hash}" == "${new_hash}" ]; then
		[ -n "${new_hash}" ] && echo "${new_hash}" > "${stamp}"
		return 0
	fi
	old_hash="$(cat "${stamp}" 2>/dev/null)"
	if [ -n "${old_hash}" ] && [ "${cur_hash}" == "${old_hash}" ]; then
		cp -f "${def}" "${dest}" && echo "${new_hash}" > "${stamp}"
		echo "${f} updated successfully."
		return 0
	fi
	echo " Keeping your modified ${f} (latest shipped copy in ${stem}.default.txt)."
	return 0
}

function sam_update() { # sam_update (next command)
	declare -g raw_base="https://raw.githubusercontent.com/mrchrisster/MiSTer_SAM/${branch}"

	if ping -4 -q -w 1 -c 1 github.com > /dev/null; then 
		echo " Connection established"
	else
		echo "No connection to Github. Please use offline install."
		sleep 5
		#exit 1
	fi
	
	# Ensure the MiSTer SAM data directory exists
	mkdir --parents "${mrsampath}" &>/dev/null
	mkdir --parents "${mrsampath}/SAM_Rated" &>/dev/null
	mkdir --parents "${gamelistpath}" &>/dev/null

	if [ ! "$(dirname -- "${0}")" == "/tmp" ]; then
		# Warn if using non-default branch for updates
		if [ ! "${branch}" == "main" ]; then
			echo ""
			echo "*******************************"
			echo " Updating from ${branch}"
			echo "*******************************"
			echo ""
		fi

		# Download the newest MiSTer_SAM_on.sh to /tmp: from the bundle,
		# which the new script then installs from.
		rm -f /tmp/MiSTer_SAM_on.sh
		sam_bundle_fetch
		(( $? == 2 )) && exit 1
		get_samstuff MiSTer_SAM_on.sh /tmp
		if [ -f /tmp/MiSTer_SAM_on.sh ]; then
			if [ "${1}" ]; then
				echo " Continuing setup with latest MiSTer_SAM_on.sh..."
				/tmp/MiSTer_SAM_on.sh "${1}"
				exit 0
			else
				echo " Launching latest"
				echo " MiSTer_SAM_on.sh..."
				/tmp/MiSTer_SAM_on.sh update
				exit 0
			fi
		else
			# /tmp/MiSTer_SAM_on.sh isn't there!
			echo " SAM update FAILED"
			echo " No Internet?"
			exit 1
		fi
	else # We're running from /tmp - download dependencies and proceed
		# An older script ran the first step without a bundle: fetch it now.
		if [ ! -s "${sam_bundle}/MiSTer_SAM_on.sh" ]; then
			sam_bundle_fetch
			(( $? == 2 )) && exit 1
		fi
		# An update from an older SAM (main's bash engine): stop its loop
		# and its MCP first, so they don't run beside samd until a reboot.
		local old_engine=0
		if tmux has-session -t SAM 2>/dev/null || tmux has-session -t MCP 2>/dev/null || pidof MiSTer_SAM_MCP &>/dev/null; then
			old_engine=1
			echo " Stopping the old SAM engine..."
			tmux kill-session -t SAM &>/dev/null
			tmux kill-session -t MCP &>/dev/null
			killall -q MiSTer_SAM_MCP MiSTer_SAM_joy.py MiSTer_SAM_keyboard.py MiSTer_SAM_mouse.py 2>/dev/null
			ps -o pid,args | grep -E "MiSTer_SAM_on.sh (loop_core|initial_start)" | grep -v grep | awk '{print $1}' | xargs -r kill 2>/dev/null
			# Its tty2oled helper (and the writers it piles up) and a list
			# build in progress: samd starts its own.
			ps -o pid,args | grep -E "MiSTer_SAM_tty2oled|/samindex( |$)" | grep -v grep | awk '{print $1}' | xargs -r kill 2>/dev/null
			rm -f /tmp/.SAM_tmp/TTY_cmd_pipe
			killall -q mplayer 2>/dev/null
			old_engine_cleanup
		fi
		replace_file "/tmp/MiSTer_SAM_on.sh" "/media/fat/Scripts/MiSTer_SAM_on.sh"

		get_samd
		get_mbc
		# SAM's defaults, which the menu's Default Setting and Reset read.
		get_samstuff .MiSTer_SAM/MiSTer_SAM.default.ini
		get_samstuff .MiSTer_SAM/MiSTer_SAM_init
		get_samstuff .MiSTer_SAM/MiSTer_SAM_menu.sh
		get_samstuff .MiSTer_SAM/MiSTer_SAM_tty2oled
		if [ ! -f "${mrsampath}/sam_controllers.json" ]; then
			get_samstuff .MiSTer_SAM/sam_controllers.json
		fi
		# SAM video's player and lists. Once installed, they are kept current
		# by every update, whatever the mode: SAM's player build when it
		# changed, the commercial lists (small) always.
		case "${mode,,}" in
			video|commercials|commercialsonly) get_samvideo ;;
			*)
				[ -x "${h264_player}" ] && samd_h264_player
				[ -f "${mrsampath}/SAM_Gamelists/nes_tvc.txt" ] && get_tvc_lists
				;;
		esac
		# The bash engine's helpers, gone since samd is the only engine.
		rm -f "${mrsampath}/MiSTer_SAM_MCP" "${mrsampath}/MiSTer_SAM_MCP.py" "${mrsampath}/MiSTer_SAM_joy.py" \
		      "${mrsampath}/MiSTer_SAM_keyboard.py" "${mrsampath}/MiSTer_SAM_mouse.py" "${mrsampath}/samindex" \
		      "${mrsampath}/mplayer.zip" \
		      "${mrsampath}/partun" "${mrsampath}/mplayer" "${mrsampath}/libtinfo.so.6"
		get_inputmap
		get_blacklist
		# The game modes' own lists (GOAT, M82): preserve user edits.
		for f in sam_goat_list.txt m82_list.txt; do
			update_user_list "${f}"
		done
		check_and_update "${raw_base}/.MiSTer_SAM/SAM_Gamelists/arcade_orientation.txt" "/tmp/arcade_orientation.txt" "${gamelistpath}/arcade_orientation.txt" "arcade_orientation.txt"
		get_ratedlist
		# The best-of lists: kept current once installed (Best of mode
		# fetches them the first time).
		[ -f "${mrsampath}/SAM_Bestof/index.txt" ] && get_bestof_lists
		[ -f "${mrsampath}/SAM_Seasonal/index.txt" ] && get_seasonal_lists
		[ -f "${mrsampath}/SAM_Themes/index.txt" ] && get_theme_lists
		get_samstuff MiSTer_SAM_off.sh /media/fat/Scripts
		# Super_Attract_Mode_Setup.sh and _Start.sh replaced MiSTer_SAM_start.sh
		# (2026-12): names new users find in Scripts. update_all drops the
		# old file with its database; Update SAM drops it here.
		get_samstuff Super_Attract_Mode_Setup.sh /media/fat/Scripts
		get_samstuff Super_Attract_Mode_Start.sh /media/fat/Scripts
		rm -f /media/fat/Scripts/MiSTer_SAM_start.sh
		

		if [ -f "${samini_file}" ]; then
			echo " MiSTer SAM INI already exists... Merging with new ini."
			# mode= first, from the old switches (samvideo, m82, sam_goat_list),
			# which the new ini no longer has: the merge drops them.
			samd_migrate_mode
			# music= from the older bgm=, which the new ini no longer has:
			# the merge would drop it and turn the music off.
			if grep -q '^bgm=' "${samini_file}" && ! grep -q '^music=' "${samini_file}"; then
				sed -i 's/^bgm=/music=/' "${samini_file}"
			fi
			music_upgrade
			get_samstuff MiSTer_SAM.ini /tmp
			echo " Backing up MiSTer_SAM.ini to MiSTer_SAM.ini.bak"
			cp "${samini_file}" "${samini_file}".bak
			echo -n " Merging ini values.."
			# In order for the following awk script to replace variable values, we need to change our ASCII art from "=" to "-"
			sed -i 's/==/--/g' "${samini_file}"
			sed -i 's/-=/--/g' "${samini_file}"
			awk -F= '
				NR==FNR {
					a[$1]=$0
					if ($1 ~ /^([a-z0-9]+(pathrbf|rbf)|(pathrbf|rbf)_[a-z0-9]+)$/) {
						if (!($1 in rbf_seen)) { rbf_seen[$1]=1; rbf_order[++rbf_n]=$1 }
						rbf[$1]=$0
					}
					next
				}
				($1 in a) { $0=a[$1]; seen[$1]=1 }
				{ print }
				END {
					for (i=1; i<=rbf_n; i++) {
						k=rbf_order[i]
						if (!(k in seen)) print rbf[k]
					}
				}
			' "${samini_file}" /tmp/MiSTer_SAM.ini >/tmp/MiSTer_SAM.tmp && cp -f --force /tmp/MiSTer_SAM.tmp "${samini_file}"
			echo "Done."

		else
			get_samstuff MiSTer_SAM.ini /media/fat/Scripts
		fi
		
	fi

	# The old engine was stopped: start samd in its place if SAM starts
	# at boot, so attract mode carries on without a reboot.
	# Autoplay as the user chose it (a line another program took out is put
	# back when the ini says autoplay="Yes").
	autoplay_check
	if [ "${old_engine:-0}" = 1 ] && autoplay_active; then
		samd_daemon
	fi
	rm -rf "${sam_bundle}"
	echo " Update complete!"
	# Started from the menu: go back to it (the new menu, just downloaded).
	if [ "${SAM_RETURN_MENU:-0}" = 1 ]; then
		unset SAM_RETURN_MENU
		sleep 2
		exec /media/fat/Scripts/MiSTer_SAM_on.sh menu
	fi
}


# ========= MAIN =========

init_vars

read_samini

init_paths

init_data

if [[ "$update_gamelists_during_play" == "Yes" ]]; then
        init_data_cores
        schedule_gamelist_updates
fi

if [ "${1,,}" != "--source-only" ]; then
	parse_cmd "${@}" # Parse command line parameters for input
else
	init_data_cores # tools that source this script use every table
fi
