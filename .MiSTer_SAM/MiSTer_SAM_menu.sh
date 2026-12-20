#!/usr/bin/env bash
# MiSTer_SAM_menu.sh — Dialog-based menu layout for Super Attract Mode (SAM)
# Source this on demand from MiSTer_SAM_on.sh to expose only UI functions.

# Guard against double-sourcing
[[ -n "${SAM_MENU_LOADED:-}" ]] && return
SAM_MENU_LOADED=1

# Temporary file for dialog output
sam_menu_file="/tmp/.sam_menu_choice"

# All cores
# source /tmp/.SAM_tmp/sam_core_pretty

#-------------------------------------------------------------------------------
# PRESETS MENU
#-------------------------------------------------------------------------------
function menu_presets() {
  inmenu=1
  # Grouped (Christoph, 2026-12-17): Commercials, Best of, then the
  # seasons and themes, each a submenu; Favorites and Kids Safe one step
  # away. The reset (Default Setting) stays last, under a divider: add new
  # modes to a group, or above the divider (Christoph, 2026-12-12).
  while true; do
    dialog --clear --ascii-lines --no-tags --ok-label "Select" --cancel-label "Exit" \
           --backtitle "Super Attract Mode" --title "[ Game Modes ]" \
           --menu "Use the arrow keys or d-pad+A to navigate" 0 0 0 \
             menu_group_commercials    "Commercials >  with their games, commercials only, Saturday Morning" \
             menu_group_bestof         "Best of >  Top 100, GOAT attract modes, Hidden Gems" \
             menu_preset_favorites_mode "Favorites: only your Favorites (the Favorites script's list)" \
             menu_preset_seasons       "Holidays and seasons >  Christmas, Halloween, Summer..." \
             menu_preset_themes        "Themed >  Time Machine, Console Wars, Sports Bar..." \
             menu_preset_kids          "Kids Safe: All-Ages ESRB games only" \
             menu_group_more           "More >  80s, Mature TurboGrafx-CD, M82, Roulette" \
             -----                     "-----------------------------" \
             menu_preset_standard      "Default Setting - Play all cores muted" \
      2> "${sam_menu_file}"

    local rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return    # Back/Exit
    [[ "$choice" == ----- ]] && continue    # the divider

    # If the function exists, just call it:
    if declare -F "$choice" >/dev/null; then
      "$choice"
      return
    else
      dialog --msgbox "Unknown selection: $choice" 0 0
    fi
  done
}

# menu_group title tag text tag text...: a Game Modes submenu. Back returns
# to Game Modes; a choice runs its function.
function menu_group() {
  local title="$1"; shift
  while true; do
    dialog --clear --ascii-lines --no-tags --ok-label "Select" --cancel-label "Back" \
           --backtitle "Super Attract Mode" --title "[ ${title} ]" \
           --menu "Use the arrow keys or d-pad+A to navigate" 0 0 0 "$@" \
      2> "${sam_menu_file}"
    local rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && { menu_presets; return; }
    declare -F "$choice" >/dev/null && { "$choice"; return; }
  done
}

function menu_group_commercials() {
  menu_group "Commercials" \
    menu_preset_svc     "All commercials: a TV commercial, then the game it advertises" \
    menu_preset_tvconly "Commercials only: TV commercials back to back, no games" \
    menu_theme_saturday "Saturday Morning: cartoon games, commercials between them"
}

function menu_group_bestof() {
  menu_group "Best of" \
    menu_preset_bestof_mode "Top 100: the best games of each system" \
    menu_preset_goat_mode   "GOAT: the Greatest of All Time attract modes" \
    menu_theme_hiddengems   "Hidden Gems: great games few people played"
}

function menu_group_more() {
  menu_group "More modes" \
    menu_preset_80s           "80s: 80s music, no handhelds, only horizontal games" \
    menu_preset_maturetgfx    "Mature TurboGrafx-CD: the games rated mature" \
    menu_preset_m82_mode      "M82: turn your MiSTer into a NES M82 store kiosk" \
    menu_preset_roulette_mode "Game Roulette: timed random games to play"
}


# sam_menu_start starts SAM with what was just chosen and comes back to the
# menu.
function sam_menu_start() {
  parse_cmd start
  sleep 1
}

function menu_preset_standard() {
  # What the entry says: all cores, muted, normal mode. The preset keys
  # (corelist, mute, music, rating, filters, kids) go to SAM's defaults; the
  # rest of the user's settings stay (Christoph, 2026-12-11: "the setting
  # in the menu is play all cores so that's what it should do").
  reset_ini
  rm -f "${preset_saved}"
  preset_base
  samini_mod mode normal

  # Finally, start SAM
  sam_menu_start; return
}

function menu_preset_svc() {
  # 1) Reset to a clean INI
  reset_ini

  # 2) Inform the user what this mode does
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ SAMVIDEO MODE ]" \
         --msgbox "This mode will download commercials from archive.org, play them on your MiSTer,\nand then attempt to launch the advertised game.\n\nExperimental: results may vary!" \
         0 0

  # The H264 core plays on HDMI and CRT alike: no output choice, no mplayer.
  samini_mod mode commercials
  samini_mod corelist "3do,arcade,atari2600,atari5200,atari7800,atarilynx,cdi,gb,gbc,genesis,gg,jaguar,megacd,n64,nes,psx,saturn,s32x,sgb,sms,snes,tgfx16,tgfx16cd"
  samini_mod samvideo_source Archive
  enable_samvideo || return
  samini_mod mode commercials
  sam_menu_start
}

# Commercials only (Christoph, 2026-12-17): the commercials of SAM's MP4
# collection on archive.org, one after another, no game after them.
function menu_preset_tvconly() {
  reset_ini
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ COMMERCIALS ONLY ]" \
         --msgbox "Commercials only plays old video game TV commercials back to back, no games in between.\n\nThey come from SAM's MP4 collection on archive.org and play on the H264 core, which SAM installs now if it is missing." \
         0 0
  samini_mod samvideo_source Archive
  enable_samvideo || return
  samini_mod mode commercialsonly
  sam_menu_start
}

# Function to process the GOAT list and create game list files
function menu_preset_goat_mode() {
  reset_ini
  # 1) Show info
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ GOAT MODE ]" \
         --msgbox "GOAT Attract Mode will only play games deemed to have the Greatest of All Time Attract Modes.\n\nPress OK to prepare the lists and return to the menu." \
         0 0
		
  samini_mod mode goat

  # 4) Back to main menu
  tmp_reset
  sam_menu_start; return
}

# Best of: the top games of each system in the corelist, from the best-of
# lists (SAM_Bestof), systems weighted by the size of their list.
function menu_preset_bestof_mode() {
  reset_ini
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ BEST OF MODE ]" \
         --msgbox "Best of mode plays only the best games of each system: the top 100 for big libraries, the top 50, 20 or 10 for smaller ones.\n\nSystems with longer lists come up more often. Your corelist, rating and exclusion settings still apply." \
         0 0
  # Some of the best games have no attract mode (a still title screen):
  # SAM's blacklists and its static screen check keep them out. Ask.
  if dialog --clear --ascii-lines --defaultno \
            --backtitle "Super Attract Mode" --title "[ BEST OF MODE ]" \
            --yes-label "Show them" --no-label "Skip them" \
            --yesno "Some of the best games have no attract mode: they sit on their title screen (Snatcher, for example). SAM normally skips such games and blacklists them.\n\nShow them in Best of mode anyway?" \
            0 0; then
    samini_mod bestof_noattract Yes
  else
    samini_mod bestof_noattract No
  fi
  samini_mod mode bestof
  get_bestof_lists
  tmp_reset
  sam_menu_start; return
}

# favorites_ready checks that there are saved favourites to play: the
# Favorites script's folder (/media/fat/_@Favorites, or favorites_dir in
# the ini) with at least one game in it (.mgl, or .mra for arcade). If not,
# it tells the user to save some with the Favorites script first and
# fails. FAV_DIRS and FAV_COUNT say what it found.
function favorites_ready() { # favorites_ready title
  local title="$1" d n=0 dirs
  dirs="$(ini_get favorites_dir)"
  [[ -n "${dirs// /}" ]] || dirs="/media/fat/_@Favorites"
  FAV_DIRS=""
  local -a list
  IFS=, read -ra list <<< "${dirs}"
  for d in "${list[@]}"; do
    d="${d#"${d%%[![:space:]]*}"}"; d="${d%"${d##*[![:space:]]}"}"
    [[ -n "${d}" ]] || continue
    FAV_DIRS+="${FAV_DIRS:+, }${d}"
    [[ -d "${d}" ]] || continue
    # games are .mgl files and links to .mra files; the "cores" link and
    # core shortcuts (.rbf) are not
    n=$(( n + $(find "${d}" \( -iname '*.mgl' -o -iname '*.mra' \) 2>/dev/null | wc -l) ))
  done
  FAV_COUNT=${n}
  if (( n == 0 )); then
    dialog --clear --ascii-lines --no-cancel \
           --backtitle "Super Attract Mode" --title "[ ${title} ]" \
           --msgbox "Favorites mode only works once you have saved favorites.\n\nNo saved favorites were found in ${FAV_DIRS}.\n\nSave some games first with the Favorites script (Scripts > favorites, from mrext), then choose this again." \
           0 0
    return 1
  fi
  return 0
}

# Favorites: only the games in the Favorites script's folder (mrext
# Favorites: /media/fat/_@Favorites, or favorites_dir in the ini), its
# MGLs and arcade links, whatever the corelist says.
function menu_preset_favorites_mode() {
  favorites_ready "FAVORITES MODE" || return
  reset_ini
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ FAVORITES MODE ]" \
         --msgbox "Favorites mode plays only the games you saved with the Favorites script: ${FAV_COUNT} found in ${FAV_DIRS}, console and arcade.\n\nIt only works while you have saved favorites. Your rating and exclusion settings still apply." \
         0 0
  samini_mod mode favorites
  tmp_reset
  sam_menu_start; return
}

# Halloween and Christmas: the hand-picked games of each system that fit
# the season (SAM_Seasonal/<core>_halloween.txt / _christmas.txt), played as
# Best of plays its lists (Christoph, 2026-12-16).
function menu_preset_halloween_mode() {
  menu_preset_season halloween "HALLOWEEN MODE" \
    "Halloween mode plays only spooky games: horror, monsters, ghosts, vampires and zombies (Castlevania, Ghouls'n Ghosts, Splatterhouse, Resident Evil...), hand-picked for each system."
}

function menu_preset_christmas_mode() {
  menu_preset_season christmas "CHRISTMAS MODE" \
    "Christmas mode plays only Christmas games: Santa, toys and snowmen (Daze Before Christmas, Home Alone, Christmas NiGHTS, The Grinch, Snow Bros....), hand-picked for each system."
}

#-------------------------------------------------------------------------------
# THEMED MODES (Christoph, 2026-12-17: "Let's build all of them")
#-------------------------------------------------------------------------------
# Each plays its own list of each system's games (SAM_Themes/<core>_<theme>.txt),
# from the systems of the corelist that have one; Time Machine, Same Game and
# Console Wars play them in their own order.
function menu_preset_themes() {
  while true; do
    dialog --clear --ascii-lines --no-tags --ok-label "Select" --cancel-label "Back" \
           --backtitle "Super Attract Mode" --title "[ Themed Modes ]" \
           --menu "Use the arrow keys or d-pad+A to navigate" 0 0 0 \
             menu_theme_timemachine "Time Machine: the games of one year, then the next" \
             menu_theme_consolewars "Console Wars: Genesis vs SNES, NES vs Master System..." \
             menu_theme_samegame    "Same Game, Every System: one game on each system" \
             menu_theme_arcadenight "Arcade Night: fighters, beat'em ups and shooters" \
             menu_theme_sportsbar   "Sports Bar: sports games on every system" \
      2> "${sam_menu_file}"
    local rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && { menu_presets; return; }
    declare -F "$choice" >/dev/null && { "$choice"; return; }
  done
}

# theme_start: the msgbox, the mode, its lists, and start. Callers set the
# mode's own keys after reset_ini and before this.
function theme_start() { # theme_start mode title text
  local mode="$1" title="$2" text="$3"
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ ${title} ]" \
         --msgbox "${text}\n\nYour corelist, rating and exclusion settings still apply. Your own list: SAM_Themes/<core>_${mode}_custom.txt." \
         0 0
  samini_mod mode "${mode}"
  # fetched once; Update SAM keeps them current (as the seasons' lists)
  [[ -s "${mrsampath}/SAM_Themes/index.txt" ]] || get_theme_lists
  [[ "${mode}" == consolewars && ! -s "${mrsampath}/SAM_Bestof/index.txt" ]] && get_bestof_lists
  tmp_reset
  sam_menu_start; return
}

function menu_theme_timemachine() {
  local years
  dialog --clear --ascii-lines --no-tags --ok-label "Select" --cancel-label "Back" \
         --backtitle "Super Attract Mode" --title "[ TIME MACHINE ]" \
         --menu "Which years?" 0 0 0 \
           all   "Every year, from a random one on" \
           1977-1984 "The golden age (1977-1984)" \
           1980s "The 80s" \
           1990s "The 90s" \
           2000s "The 2000s" \
           one   "One year only (a \"1991 Night\")" \
    2> "${sam_menu_file}" || return
  years=$(<"${sam_menu_file}")
  clear
  if [[ "${years}" == one ]]; then
    dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ TIME MACHINE ]" \
           --inputbox "Which year? (1972-2008)" 8 40 "1991" 2> "${sam_menu_file}" || return
    years=$(tr -cd '0-9' < "${sam_menu_file}")
    clear
    [[ "${years}" =~ ^(19|20)[0-9][0-9]$ ]] || { dialog --msgbox "Not a year: ${years}" 0 0; return; }
  fi
  [[ "${years}" == all ]] && years=""
  reset_ini
  samini_mod timemachine_years "${years}"
  theme_start timemachine "TIME MACHINE" \
    "Time Machine plays the games of one year on every system, then travels on to the next year: $(v=$(ini_get timemachine_games); echo "${v:-5}") games a year (timemachine_games), around again after the last.${years:+\n\nYears: ${years}.}"
}

function menu_theme_consolewars() {
  local match
  dialog --clear --ascii-lines --no-tags --ok-label "Select" --cancel-label "Back" \
         --backtitle "Super Attract Mode" --title "[ CONSOLE WARS ]" \
         --menu "Which rivals?" 0 0 0 \
           all               "Every rivalry in turn" \
           genesis,snes      "Genesis vs Super Nintendo" \
           nes,sms           "NES vs Master System" \
           gb,gg             "Game Boy vs Game Gear" \
           tgfx16,genesis    "TurboGrafx-16 vs Genesis" \
           psx,saturn        "PlayStation vs Saturn" \
           n64,psx           "Nintendo 64 vs PlayStation" \
           atari2600,intellivision "Atari 2600 vs Intellivision" \
           megacd,tgfx16cd   "Sega CD vs TurboGrafx-CD" \
    2> "${sam_menu_file}" || return
  match=$(<"${sam_menu_file}")
  clear
  [[ "${match}" == all ]] && match=""
  reset_ini
  samini_mod consolewars_match "${match}"
  theme_start consolewars "CONSOLE WARS" \
    "Console Wars plays two rival systems in turn, their best games where SAM has a Best of list for them: $(v=$(ini_get consolewars_games); echo "${v:-6}") games a match (consolewars_games), then the next rivalry.\n\nBoth systems need to be in your corelist."
}

function menu_theme_samegame() {
  reset_ini
  theme_start samegame "SAME GAME, EVERY SYSTEM" \
    "Same Game, Every System plays one game on every system that had it, back to back (Pac-Man on the arcade, the NES, the Atari 2600...), then the next game.\n\nOnly the games you have on two systems or more come up."
}

function menu_theme_saturday() {
  reset_ini
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ SATURDAY MORNING ]" \
         --msgbox "Saturday Morning plays cartoon and licensed kids' games (DuckTales, Turtles, Tiny Toons, Animaniacs, the Simpsons...), with an old TV commercial between them.\n\nThe commercials play on the H264 core, which SAM installs now if it is missing." \
         0 0
  enable_samvideo || return
  samini_mod mode saturday
  [[ -s "${mrsampath}/SAM_Themes/index.txt" ]] || get_theme_lists
  tmp_reset
  sam_menu_start; return
}

function menu_theme_arcadenight() {
  reset_ini
  theme_start arcadenight "ARCADE NIGHT" \
    "Arcade Night plays the arcade's fighters, beat'em ups and shooters: Street Fighter, Final Fight, 1942, Metal Slug, King of Fighters... (the arcade and Neo Geo)."
}

function menu_theme_sportsbar() {
  reset_ini
  theme_start sportsbar "SPORTS BAR" \
    "Sports Bar plays sports games on every system: football, basketball, baseball, hockey, soccer, golf, tennis, boxing and wrestling. Good for a TV in the background."
}

function menu_theme_hiddengems() {
  reset_ini
  theme_start hiddengems "HIDDEN GEMS" \
    "Hidden Gems plays great games few people played, many of them Japan-only (Little Samson, Wild Guns, Alien Soldier, Mischief Makers, Radiant Silvergun...), hand-picked for each system."
}

#-------------------------------------------------------------------------------
# HOLIDAYS AND SEASONS
#-------------------------------------------------------------------------------
function menu_preset_seasons() {
  while true; do
    dialog --clear --ascii-lines --no-tags --ok-label "Select" --cancel-label "Back" \
           --backtitle "Super Attract Mode" --title "[ Holidays and Seasons ]" \
           --menu "Use the arrow keys or d-pad+A to navigate" 0 0 0 \
             menu_preset_holidays_mode    "Holidays: the season of today's date, all year round" \
             menu_preset_christmas_mode   "Christmas: only Christmas games (Santa, toys, snowmen)." \
             menu_preset_halloween_mode   "Halloween: only spooky games (horror, monsters, ghosts)." \
             menu_preset_valentine_mode   "Valentine's: sweethearts, romance and all things pink" \
             menu_preset_lunarnewyear_mode "Lunar New Year: dragons, kung fu and mahjong" \
             menu_preset_summer_mode      "Summer: beaches, surfing and the Summer Games" \
      2> "${sam_menu_file}"
    local rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && { menu_presets; return; }
    declare -F "$choice" >/dev/null && { "$choice"; return; }
  done
}

function menu_preset_valentine_mode() {
  menu_preset_season valentine "VALENTINE'S MODE" \
    "Valentine's mode plays games with love in the air: sweethearts to rescue (Donkey Kong, Ms. Pac-Man, Popeye), romance (Tokimeki Memorial, Harvest Moon) and all things pink (Kirby), hand-picked for each system."
}

function menu_preset_lunarnewyear_mode() {
  menu_preset_season lunarnewyear "LUNAR NEW YEAR MODE" \
    "Lunar New Year mode plays dragons, kung fu, mahjong and the Three Kingdoms (Kung-Fu Master, Yie Ar Kung-Fu, Shanghai, Dragon Spirit, Dynasty Warriors...), hand-picked for each system."
}

function menu_preset_summer_mode() {
  menu_preset_season summer "SUMMER MODE" \
    "Summer mode plays sun, sea and summer sports: beaches and surfing (California Games, Wave Race), dolphins (Ecco) and the Summer Games (Track & Field), hand-picked for each system."
}

# Holidays: the season of today's date (Christmas Dec 1 - Jan 6, the Lunar
# New Year's fortnight, Valentine's Feb 8-14, Summer Jun 21 - Aug 31,
# Halloween in October), Best of between them. samd reads the date each
# time SAM starts.
function menu_preset_holidays_mode() {
  reset_ini
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ HOLIDAYS MODE ]" \
         --msgbox "Holidays mode follows the calendar: Christmas games in December (to Jan 6), the Lunar New Year's around it, Valentine's in the week to Feb 14, Summer from Jun 21 to Aug 31 and Halloween in October. Between them it plays Best of.\n\nThe season is checked each time SAM starts." \
         0 0
  samini_mod mode holidays
  ls "${mrsampath}/SAM_Seasonal/"*_summer.txt &>/dev/null || get_seasonal_lists
  [[ -s "${mrsampath}/SAM_Bestof/index.txt" ]] || get_bestof_lists
  tmp_reset
  sam_menu_start; return
}

function menu_preset_season() {
  local season="$1" title="$2" text="$3"
  reset_ini
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ ${title} ]" \
         --msgbox "${text}\n\nSystems with more of them come up more often. Your corelist, rating and exclusion settings still apply. Your own list: SAM_Seasonal/<core>_${season}_custom.txt." \
         0 0
  samini_mod mode "${season}"
  # Fetched once; Update SAM keeps them current.
  ls "${mrsampath}/SAM_Seasonal/"*"_${season}.txt" &>/dev/null || get_seasonal_lists
  tmp_reset
  sam_menu_start; return
}

function menu_preset_80s() {
	reset_ini
	samini_mod corelist "amiga,arcade,fds,genesis,megacd,n64,neogeo,nes,saturn,s32x,sms,snes,tgfx16,tgfx16cd,psx"
	samini_mod arcadeorient horizontal
	enablemusic; return
}

function menu_preset_maturetgfx() {
  # 1) Reset INI to defaults
  reset_ini

  # 2) Inform the user about this preset
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ Mature TGFX Mode ]" \
         --msgbox "Mature TGFX Mode will only show mature-rated TurboGrafx-CD titles.\n\nEnjoy the edgier side of the library!" \
         0 0

  # 3) Disable any blacklist, set rating filter, and restrict to TGFX-CD core
  samini_mod disable_blacklist Yes
  samini_mod rating mature
  samini_mod corelist tgfx16cd

  # 4) Launch SAM
  sam_menu_start; return
}


menu_preset_kids() {
	reset_ini
	dialog --clear --no-cancel --ascii-lines \
		--backtitle "Super Attract Mode" --title "[ KIDS MODE ]" \
		--msgbox "SAM uses ESRB rated games to only show games suitable for all ages.\n\nPlease feel free to contribute by editing the lists under .MiSTER_SAM/SAM_Rated folder." 0 0
	samini_mod rating kids
	corelist_value=$(printf "%s\n" "${RATED_FILES[@]}" | sed -E 's/_.+\.txt$//' | sort -u | paste -sd, -)
	corelist_line="corelist=\"${corelist_value}\""
	sed -i '/^corelist=/c\'"$corelist_line" $samini_file
	sam_menu_start; return
}


# M82 mode
menu_preset_m82_mode() {
	reset_ini
	dialog --clear --no-cancel --ascii-lines \
		--backtitle "Super Attract Mode" --title "[ M82 MODE ]" \
		--msgbox "SAM will act as an M82 unit for NES. To disable this, go to MiSTer_SAM.ini and set mode to normal or pick another preset.\n\nAny button on a game plays it. Select (Next) is the Game Select button: the next game. Start on the M82 menu screen quits.\n\nGame Timer is set to ${m82_game_timer}s per Game - Change m82_game_timer in SAM's ini" 0 0
		samini_mod mode m82
		sam_menu_start; return
	

}

function menu_preset_roulette_mode() {
  # Reset to defaults for Roulette mode
  reset_ini

  # Explain the mode
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ GAME ROULETTE ]" \
         --msgbox "Game Roulette mode picks a random title for you to play for a set time, then moves on to the next random title.\n\nEnjoy the surprise!" \
         0 0

  while true; do
    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ GAME ROULETTE ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Choose a time per game:" 0 0 0 \
             Roulette2       "2 minutes" \
             Roulette5       "5 minutes" \
             Roulette10      "10 minutes" \
             Roulette15      "15 minutes" \
             Roulette20      "20 minutes" \
             Roulette25      "25 minutes" \
             Roulette30      "30 minutes" \
             Roulettetimer   "Custom (${roulettetimer}s from INI)" \
      2> "${sam_menu_file}"

    local rc=$? choice=$(<"${sam_menu_file}")
    clear

    # Back → return to Game Modes menu
    (( rc != 0 )) && return

    # Build a temporary INI for this roulette session
    mkdir -p /tmp/.SAM_tmp
    case "$choice" in
      Roulettetimer)
        echo "gametimer=${roulettetimer}" > /tmp/.SAM_tmp/gameroulette.ini
        ;;
      Roulette*)
        local mins=${choice//Roulette/}
        echo "gametimer=$((mins*60))" > /tmp/.SAM_tmp/gameroulette.ini
        ;;
      *)
        dialog --msgbox "Unknown selection: $choice" 0 0
        continue
        ;;
    esac

    # Always disable core listening during roulette
    {
      echo "mute=no"
      echo "listenmouse=No"
      echo "listenkeyboard=No"
      echo "listenjoy=No"
    } >> /tmp/.SAM_tmp/gameroulette.ini

    # Launch SAM with the roulette INI
    sam_menu_start; return
    return
  done
}




#-------------------------------------------------------------------------------
# CORE LIST CONFIGURATOR
#-------------------------------------------------------------------------------
# coreconfig_status is the Cores menu's text: the cores SAM picks from now,
# read again for each draw (a preset or the checklist just changed them),
# wrapped to fit the screen. A one-session list (one core, a category or
# GOAT) is said first, as samd uses it instead of the ini's.
function coreconfig_status() {
  # _sam_wrap: words of $2 after the label $1, lines up to 60 characters (in
  # bash: no fold on every MiSTer).
  _sam_wrap() {
    local out="\\Zb$1\\Zn" len=$(( ${#1} )) w
    for w in $2; do
      if (( len + ${#w} + 1 > 60 )); then out+=$'\n'"$w"; len=${#w}
      else out+=" $w"; len=$(( len + ${#w} + 1 )); fi
    done
    printf '%s' "${out}"
  }
  local list single session
  list=$(ini_get corelist)
  list=${list//,/, }
  single=$(head -1 "${corelistfile}.single" 2>/dev/null)
  [[ -s "${corelistfile}" ]] && session=$(grep -v '^[[:space:]]*$' "${corelistfile}" | paste -sd, - | sed 's/,/, /g')
  if [[ -n "${single}" ]]; then
    printf '\\ZbNow playing only:\\Zn %s (until reboot)\n\n' "${single}"
  elif [[ -n "${session}" ]]; then
    _sam_wrap "This session:" "${session}"; printf '\n\n'
  fi
  _sam_wrap "Active cores:" "${list:-every core}"
}

function menu_coreconfig() {
  local opts=(
    menu_corelist_preset   "Presets for Core List"
    menu_choose_cores      "Enable/Disable cores"
    menu_singlecore        "Only play games from one core (until reboot)"
  )

  while dialog --clear --ascii-lines --no-tags --colors \
               --backtitle "Super Attract Mode" --title "[ CORE CONFIG ]" \
               --ok-label "Select" --cancel-label "Back" \
               --menu "$(coreconfig_status)" 0 0 0 \
               "${opts[@]}" 2>"${sam_menu_file}"; do

    clear
    choice=$(<"${sam_menu_file}")

    if declare -F "$choice" >/dev/null; then
      "$choice"      # call menu_corelist_preset, menu_choose_cores, etc.
    else
      dialog --msgbox "Unknown selection: $choice" 0 0
    fi
  done
}


function menu_corelist_preset() {
  while true; do
    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ CORELIST PRESET ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Select a preset" 0 0 0 \
             2 "Only Arcade & Console Cores" \
             1 "Only Arcade and NeoGeo games" \
             6 "Only Arcade and NeoGeo games from the 1990s" \
             3 "Only Handheld Cores" \
             4 "Only Computer Cores" \
             5 "Only Cores from the 1990s (no handheld)" \
             7 "mrchrisster's favorite cores" \
             8 "Only my Favorites (needs favorites saved with the Favorites script)" \
      2> "${sam_menu_file}"

    local rc=$? choice=$(<"${sam_menu_file}")
    clear
    # Back → return to Core Config menu
    (( rc != 0 )) && return

    case "$choice" in
      1) samini_mod corelist "arcade,neogeo" ;;
      2) samini_mod corelist "arcade,atari2600,atari5200,atari7800,fds,genesis,megacd,neogeo,nes,saturn,s32x,sms,snes,stv,tgfx16,tgfx16cd,psx" ;;
      3) samini_mod corelist "gb,gbc,gba,gg,atarilynx" ;;
      4) samini_mod corelist "amiga,c64,coco2" ;;
      5|6)
         # Shared “1990s” confirmation
         dialog --clear --ascii-lines --no-cancel \
                --backtitle "Super Attract Mode" --title "[ CORELIST PRESET ]" \
                --yesno "This will set Arcade Path Filter to 1990's.\nRemove later via Filters menu?" \
                0 0
         if (( $? == 0 )); then
           samini_mod arcadepathfilter "_The 1990s"
         else
           samini_mod arcadepathfilter ""
         fi
         if [[ "$choice" == "5" ]]; then
           samini_mod corelist "arcade,genesis,megacd,neogeo,saturn,s32x,snes,tgfx16,tgfx16cd,psx"
         else
           samini_mod corelist "arcade,neogeo"
         fi
         ;;
      7) samini_mod corelist "amiga,amigacd32,ao486,arcade,fds,genesis,megacd,neogeo,neogeocd,n64,nes,saturn,s32x,sms,snes,tgfx16,tgfx16cd,psx" ;;
      8)
         # Favorites mode, not a corelist: SAM plays the Favorites folder
         # whatever the corelist says, so it needs saved favorites.
         favorites_ready "CORELIST PRESET" || continue
         dialog --clear --ascii-lines \
                --backtitle "Super Attract Mode" --title "[ CORELIST PRESET ]" \
                --yesno "SAM will play only your saved favorites: ${FAV_COUNT} found in ${FAV_DIRS}.\n\nThis only works while you have favorites saved with the Favorites script. It switches SAM to Favorites mode, so your core list is not used until you pick another mode in Game Modes.\n\nSwitch to Favorites mode?" \
                0 0 || continue
         samini_mod mode favorites
         ;;
      *)
        dialog --msgbox "Unknown selection: $choice" 0 0
        continue
        ;;
    esac

    # Confirm & loop
    dialog --clear --ascii-lines --no-cancel \
           --backtitle "Super Attract Mode" --title "[ CORELIST PRESET ]" \
           --msgbox "Changes saved!" 0 0
  done
}

# menu_choose_cores switches cores on and off, one press of A each, like
# Game categories: a gamepad works (the old checklist needed the space bar).
# Each press saves the corelist; the last core can't be switched off.
function menu_choose_cores() {
  local rc choice last c state
  local -a opts cur
  IFS=, read -ra cur <<< "$(ini_get corelist | tr -d ' ')"
  (( ${#cur[@]} )) && corelist=( "${cur[@]}" )
  last="${corelistall[0]}"
  while true; do
    opts=()
    for c in "${corelistall[@]}"; do
      state="[ OFF ]"
      [[ " ${corelist[*]} " == *" $c "* ]] && state="[ on  ]"
      opts+=( "$c" "${state}  ${CORE_PRETTY[$c]:-$c}" )
    done
    opts+=( sep_all "-------------------------" all_on "Switch every core on" )

    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ CORE CONFIGURATION ]" \
           --ok-label "Switch" --cancel-label "Done" --default-item "${last}" \
           --menu "Press A to switch a core on or off (${#corelist[@]} on).\nChanges apply from the next game." 0 0 0 \
           "${opts[@]}" 2>"${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    last="${choice}"

    case "${choice}" in
      sep_*) continue ;;
      all_on)
        # Keep cores this list doesn't offer (a newer engine's) too.
        cur=( "${corelistall[@]}" )
        for c in "${corelist[@]}"; do
          [[ " ${corelistall[*]} " == *" $c "* ]] || cur+=( "$c" )
        done
        ;;
      *)
        cur=()
        if [[ " ${corelist[*]} " == *" ${choice} "* ]]; then
          local known=0
          for c in "${corelist[@]}"; do
            [[ "$c" == "${choice}" ]] && continue
            cur+=( "$c" )
            [[ " ${corelistall[*]} " == *" $c "* ]] && known=1
          done
          if (( ! known )); then
            dialog --clear --ascii-lines --no-cancel \
                   --backtitle "Super Attract Mode" --title "[ CORE CONFIGURATION ]" \
                   --msgbox "SAM needs at least one core. Switch another one on first." 0 0
            continue
          fi
        else
          # In the menu's order, so the ini reads like the list.
          for c in "${corelistall[@]}"; do
            [[ "$c" == "${choice}" || " ${corelist[*]} " == *" $c "* ]] && cur+=( "$c" )
          done
          for c in "${corelist[@]}"; do
            [[ " ${corelistall[*]} " == *" $c "* ]] || cur+=( "$c" )
          done
        fi
        ;;
    esac
    corelist=( "${cur[@]}" )
    samini_mod corelist "$(IFS=,; echo "${corelist[*]}")"
  done
}

function menu_singlecore() {
  while true; do
    # Build the menu entries dynamically
    # Sorted by the system's name, as it is shown.
    local menulist=() core pretty
    while IFS=$'\t' read -r pretty core; do
      menulist+=( "${core^^}" "${pretty} games only" )
    done < <(for core in "${corelistall[@]}"; do
               printf '%s\t%s\n' "${CORE_PRETTY[$core]:-$core}" "${core}"
             done | sort -f)

    # Show the single‐system menu
    dialog --clear --ascii-lines --no-tags \
           --ok-label "Select" --cancel-label "Back" \
           --backtitle "Super Attract Mode" --title "[ Single System Select ]" \
           --menu "Choose a system to play only its games:" 0 0 0 \
           "${menulist[@]}" \
      2> "${sam_menu_file}"

    local rc=$? choice=$(<"${sam_menu_file}")
    clear

    # Back → return to Core Config (or previous) menu
    (( rc != 0 )) && return

    # Launch just that core
    exec "$0" "${choice,,}"
    return
  done
}

#-------------------------------------------------------------------------------
# SAM EXIT BEHAVIOR
#-------------------------------------------------------------------------------

function menu_exitbehavior() {
  # Show the current state once
  if [[ -z $shown_exitbehavior ]]; then
    if [[ "${playcurrentgame,,}" == "yes" ]]; then
      msg="Currently, exiting will *play* the current game when you push a button."
    else
      msg="Currently, exiting will *return to the MiSTer menu* when you push a button.\n\nIf you configured your controller, only START (or NEXT) will play the game."
    fi
    dialog --clear --no-cancel --ascii-lines \
           --backtitle "Super Attract Mode" --title "[ Exit Behavior ]" \
           --msgbox "$msg" 0 0
    shown_exitbehavior=1
  fi

  # Loop until the user hits “Back”
  while dialog --clear --ascii-lines --no-tags \
                --backtitle "Super Attract Mode" --title "[ Exit Behavior ]" \
                --ok-label "Select" --cancel-label "Back" \
                --menu "Choose what happens when you exit SAM:" 0 0 0 \
                  enableplaycurrent   "On Exit → Play Current Game" \
                  disableplaycurrent  "On Exit → Return to MiSTer Menu" \
    2> "${sam_menu_file}"; do

    clear
    choice=$(<"${sam_menu_file}")

    case "${choice,,}" in
      enableplaycurrent)
        samini_mod playcurrentgame Yes
        ;;
      disableplaycurrent)
        samini_mod playcurrentgame No
        ;;
      *)
        dialog --msgbox "Unknown selection: $choice" 0 0
        continue
        ;;
    esac

    dialog --clear --ascii-lines --no-cancel \
           --backtitle "Super Attract Mode" --title "[ Exit Behavior ]" \
           --msgbox "Changes saved!" 0 0
  done
}


#-------------------------------------------------------------------------------
# FILTERS
#-------------------------------------------------------------------------------


function menu_filters() {
  local rc choice
  while true; do
    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ Filters ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Select a filter option:" 0 0 0 \
             menu_cat_include   "Include single category/genre" \
             arcadehoriz    	"Horizontal arcade only" \
             arcadevert         "Vertical arcade only" \
             arcadedisable      "Show all arcade games" \
      2> "${sam_menu_file}"

    rc=$? choice=$(<"${sam_menu_file}")
    clear
    # Back → return to Main Menu
    (( rc != 0 )) && return

    case "${choice,,}" in
      menu_cat_include)
        menu_cat_include    
        ;;
      arcadehoriz)
        # The orientation table decides; a _Horizontal path filter only
        # matched the arcade organizer's folders.
        [[ "$(ini_get arcadepathfilter)" == _Horizontal ]] && samini_mod arcadepathfilter ""
        samini_mod arcadeorient horizontal
        menu_changes_saved
        ;;
      arcadevert)
        [[ "$(ini_get arcadepathfilter)" == _Horizontal ]] && samini_mod arcadepathfilter ""
        samini_mod arcadeorient vertical
        menu_changes_saved
        ;;
      arcadedisable)
        samini_mod arcadepathfilter ""
        samini_mod arcadeorient
        menu_changes_saved
        ;;
      *)
        dialog --msgbox "Unknown selection: $choice" 0 0
        ;;
    esac
  done
}

function menu_cat_include() {
  reset_ini
  local rc choice categ


  # 1) Intro
  dialog --clear --no-cancel --ascii-lines \
         --backtitle "Super Attract Mode" --title "[ CATEGORY SELECTION ]" \
         --msgbox $'Play games from only one category.\n\nUse Everdrive packs for this mode.\nMake sure you have built game lists first.' \
         0 0

  # 2) Pick a category
  while dialog --clear --ascii-lines --no-tags \
		--backtitle "Super Attract Mode" --title "[ CATEGORY SELECTION ]" \
		--ok-label "Select" --cancel-label "Back" \
		--menu "Only play games from the following categories:" 0 0 0 \
		 usa         "Only USA Games" \
		 japan       "Only Japanese Games" \
		 europe      "Only European Games" \
		 shoot-em    "Only Shoot ’Em Ups" \
		 beat-em     "Only Beat ’Em Ups" \
		 rpg         "Only Role-Playing Games" \
		 pinball     "Only Pinball Games" \
		 platformers "Only Platformers" \
		 fighting    "Only Fighting Games" \
		 trivia      "Only Trivia Games" \
		 sports      "Only Sports Games" \
		 racing      "Only Racing Games" \
		 hacks       "Only Hacks" \
		 kiosk       "Only Kiosk Mode Games" \
		 translations "Only Translations" \
		 homebrew    "Only Homebrew" \
    2> "${sam_menu_file}"; do

    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return

    categ="$choice"
    echo "Please wait… filtering lists for '$categ'"

    # clear out the temp folder
    rm -f "${gamelistpathtmp}"/*_gamelist.txt

    # for each existing gamelist, grep the category
    find "${gamelistpath}" -name "*_gamelist.txt" | while read -r list; do
      listfile=$(basename "$list")
      # directly grep+dedupe into the temp gamelist file
      grep -i -- "$categ" "$list" | awk -F'/' '!seen[$NF]++' \
        > "${gamelistpathtmp}/${listfile}"
      # if there were no matches, remove the empty file so later logic skips it
      [[ ! -s "${gamelistpathtmp}/${listfile}" ]] && rm -f "${gamelistpathtmp}/${listfile}"
    done

    # collect which cores survived
    readarray -t corelist <<< \
      "$(find "${gamelistpathtmp}" -name "*_gamelist.txt" \
             -exec basename {} \; | cut -d _ -f1)"
    corelistmod=$(IFS=,; echo "${corelist[*]}")

    # write out the corelist file for SAM
    printf "%s\n" "${corelist[@]}" > "${corelistfile}"

    dialog --clear --no-cancel --ascii-lines \
           --backtitle "Super Attract Mode" --title "[ CATEGORY SELECTION ]" \
           --msgbox "Now playing *only* '${categ^^}' games.\nReboot will reset to all games." \
           0 0

    sam_menu_start; return
  done 
}


#-------------------------------------------------------------------------------
# GAME CATEGORIES
#-------------------------------------------------------------------------------
# The categories a user can switch off. samd matches them itself
# (samd/internal/lists/category.go, keep the names in step): in a game's
# "( )" / "[ ]" tags, GoodTools codes ([h1], [T+Eng]) or a folder's name,
# so games added later are left out too. The names switched off go to
# SAM_Gamelists/.excludetags, one per line; the first nine are the names
# the old Filters > Exclude categories wrote, so an existing choice stays.
sam_categories=(
  Hack         "Hacks"
  Beta         "Betas"
  Prototype    "Prototypes"
  Demo         "Demos, samples and kiosk versions"
  Unlicensed   "Unlicensed games"
  Bootleg      "Bootlegs and pirates"
  Homebrew     "Homebrew"
  Translations "Fan translations"
  -            "-------- Regions --------"
  USA          "USA games"
  Japan        "Japanese games"
  Europe       "European games"
)

# menu_categories switches categories on and off, one press each: made for
# a gamepad (d-pad and A, B when done), no confirmation boxes.
function menu_categories() {
  local excludetags="${gamelistpath}/.excludetags"
  local rc choice last="Hack" i name label off
  local -a items
  mkdir -p "${gamelistpath}"
  while true; do
    items=()
    for (( i = 0; i < ${#sam_categories[@]}; i += 2 )); do
      name=${sam_categories[i]} label=${sam_categories[i+1]}
      if [[ "${name}" == - ]]; then
        items+=(sep_regions "${label}")
      elif grep -qixF -- "${name}" "${excludetags}" 2>/dev/null; then
        items+=("${name}" "[ OFF ]  ${label}")
      else
        items+=("${name}" "[ on  ]  ${label}")
      fi
    done
    items+=(sep_all "-------------------------" all_on "Switch every category on")

    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ Game Categories ]" \
           --ok-label "Switch" --cancel-label "Done" --default-item "${last}" \
           --menu "Press A to switch a category on or off.\nSAM never shows games from a category that is OFF.\nChanges apply from the next game." 0 0 0 \
           "${items[@]}" \
      2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    last="${choice}"

    case "${choice}" in
      sep_*) continue ;;
      all_on) : > "${excludetags}" ;;
      *)
        if grep -qixF -- "${choice}" "${excludetags}" 2>/dev/null; then
          grep -vixF -- "${choice}" "${excludetags}" > "${excludetags}.tmp"
        else
          { cat "${excludetags}" 2>/dev/null; echo "${choice}"; } | grep -v '^[[:space:]]*$' > "${excludetags}.tmp"
        fi
        mv -f "${excludetags}.tmp" "${excludetags}"
        ;;
    esac
    # Old menus wrote a snapshot per core; samd ignores them now that it
    # reads .excludetags, so they only take up room.
    rm -f "${gamelistpath}"/*_gamelist_exclude.txt
    sync
  done
}

# The old name, from the Filters menu.
function menu_cat_exclude() { menu_categories; }



#-------------------------------------------------------------------------------
# ADD-ONS
#-------------------------------------------------------------------------------
# $mrsampath/MiSTer_SAM_menu.sh

# enable_samvideo turns SAM video on. Under samd it plays on the H264 core,
# whose player is installed here if it is missing (no mplayer, no MiSTer.ini
# changes).
function enable_samvideo() {
  # Zero setup: SAM fetches the H264 core and its player itself, as it
  # used to fetch mplayer.
  local dir="${h264_player%/*}"
  if [ ! -x "${h264_player}" ] || [ "$(stat -c %s "${h264_player}" 2>/dev/null)" != "${h264_sam_size}" ] || [ "$(cat "${dir}/sam_build.txt" 2>/dev/null)" != "${h264_sam_build}" ] || [ ! -f "/media/fat/_Other/${h264_sam_core}" ]; then
    dialog --infobox "Setting up SAM video: downloading the H264 core and player..." 5 60
    get_h264player >/dev/null 2>&1 || { dialog --msgbox "SAM video could not be set up: the H264 core did not download. Check the network and try again." 0 0; return 1; }
  fi
  if [ ! -f "${gamelistpath}/nes_tvc.txt" ]; then
    get_tvc_lists >/dev/null 2>&1
  fi
  # The mode decides: video, or commercials (only) if already chosen.
  if [[ "$(ini_get mode)" != commercials && "$(ini_get mode)" != commercialsonly ]]; then
    samini_mod mode video
  fi
}

# menu_addons_samd is the add-ons menu under samd: one switch per feature.
function menu_addons_samd() {
  local rc choice
  while true; do
    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ SAMVIDEO, MUSIC & TTY2OLED ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Pick an option:" 0 0 0 \
             sv_header   "--- SAM video (H264 core) ---" \
             enablesv    "  Video on (installs the H264 core if needed)" \
             disablesv   "  Video off" \
             tvcon       "  TV commercials, then the advertised game" \
             tvcoff      "  Any video, no game after it" \
             freqalt     "  A video between every game" \
             freqcore    "  Videos as one more core in the rotation" \
             freqonly    "  Only videos" \
             enablear    "  Videos from archive.org" \
             enablelocal "  Videos from ${samvideo_path:-/media/fat/video}" \
             keepon      "  Keep downloaded videos on the SD card" \
             keepoff     "  Keep downloads in RAM only (default)" \
             bgm_header  "--- Music ---" \
             enablebgm   "  Music on (plays /media/fat/music)" \
             disablebgm  "  Music off" \
             musicopts   "  Music: what to play, and loop" \
             tty_header  "--- TTY2OLED ---" \
             enabletty   "  Enable TTY2OLED" \
             disabletty  "  Disable TTY2OLED" \
      2> "${sam_menu_file}"

    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return

    case "${choice,,}" in
      sv_header|bgm_header|tty_header) continue ;;
      enablesv)    enable_samvideo || continue ;;
      disablesv)   samini_mod mode normal ;;
      tvcon)       enable_samvideo && samini_mod mode commercials ;;
      tvcoff)      [[ "$(ini_get mode)" == commercials ]] && samini_mod mode video ;;
      freqalt)     samini_mod samvideo_freq alternate ;;
      freqcore)    samini_mod samvideo_freq core ;;
      freqonly)    samini_mod samvideo_freq only ;;
      enablear)    samini_mod samvideo_source Archive ;;
      enablelocal) samini_mod samvideo_source Local ;;
      keepon)      samini_mod keep_local_copy Yes ;;
      keepoff)     samini_mod keep_local_copy No ;;
      enablebgm)   enablemusic; continue ;;
      disablebgm)  music_set No ;;
      musicopts)   menu_music_options; continue ;;
      enabletty)   samini_mod ttyenable Yes ;;
      disabletty)  samini_mod ttyenable No ;;
      *)
        dialog --msgbox "Unknown selection: $choice" 0 0
        continue
        ;;
    esac

    dialog --clear --ascii-lines --no-cancel \
           --backtitle "Super Attract Mode" --title "[ SAMVIDEO, MUSIC & TTY2OLED ]" \
           --msgbox "Changes saved! They apply from the next game." 0 0
  done
}

function menu_addons() {
  menu_addons_samd
}

# music_set writes music= and drops the older bgm= / bgmstop= keys, so
# the ini has one music switch. SAM's music is its own player: wizzo's
# bgm.sh, if the user runs it for the menu, is never touched.
function music_set() { # music_set Yes|No
	sed -i '/^bgm=/d;/^bgmstop=/d' "${samini_file}"
	samini_mod music "$1"
}

# music_migrate turns an older ini's bgm= into music= (bgmstop= goes:
# SAM's own player always stops with SAM), in the ini and in the copy a
# preset keeps. samd reads bgm= too, so this only tidies what the menu shows.
function music_migrate() {
	local v
	if grep -q '^bgm=' "${samini_file}" 2>/dev/null; then
		if ! grep -q '^music=' "${samini_file}"; then
			v=$(sed -n 's/^bgm="\{0,1\}\([^"]*\)"\{0,1\}.*/\1/p' "${samini_file}" | head -1)
			samini_mod music "${v:-No}" "${samini_file}"
		fi
		sed -i '/^bgm=/d;/^bgmstop=/d' "${samini_file}"
	fi
	[[ -f "${preset_saved}" ]] && sed -i 's/^bgm=/music=/' "${preset_saved}"
	return 0
}

# menu_music_options picks what SAM's music plays (music_playlist: the
# folder, every subfolder, one subfolder, or one .pls station) and whether
# it loops one track (music_loop). Empty settings follow bgm.sh's bgm.ini.
function menu_music_options() {
	local dir=/media/fat/music rc choice f n
	local items=(folder "The files in ${dir}" all "Everything, subfolders too (no radio)")
	mkdir -p "${dir}"
	for f in "${dir}"/*/; do
		[[ -d "$f" ]] || continue
		n=${f%/}; n=${n##*/}
		[[ "${n,,}" == boot ]] && continue
		items+=("d:${n}" "Folder: ${n}")
	done
	for f in "${dir}"/*.pls "${dir}"/*.PLS; do
		[[ -f "$f" ]] || continue
		items+=("p:${f##*/}" "Station: ${f##*/}")
	done
	dialog --clear --ascii-lines --no-tags \
	       --backtitle "Super Attract Mode" --title "[ MUSIC ]" \
	       --ok-label "Select" --cancel-label "Back" \
	       --menu "What should SAM play? (now: $(ini_get music_playlist))" 0 0 0 "${items[@]}" \
	       2> "${sam_menu_file}"
	rc=$? choice=$(<"${sam_menu_file}")
	clear
	(( rc != 0 )) && return
	case "$choice" in
		folder) samini_mod music_playlist "" ;;
		all)    samini_mod music_playlist all ;;
		d:*|p:*) samini_mod music_playlist "${choice#?:}" ;;
	esac
	if dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ MUSIC ]" \
	          --yes-label "Loop" --no-label "Shuffle" \
	          --yesno "Loop one random track, or shuffle a new track each time?" 0 0; then
		samini_mod music_loop Yes
	else
		samini_mod music_loop No
	fi
	clear
	dialog --clear --ascii-lines --no-cancel --backtitle "Super Attract Mode" --title "[ MUSIC ]" \
	       --msgbox "Saved. SAM plays it from the next game." 0 0
}

# enablemusic turns SAM's music on, with an 80s radio station when the
# music folder has nothing to play yet, and starts SAM.
function enablemusic() {
	mkdir -p /media/fat/music
	music_upgrade
	if [[ -z "$(find /media/fat/music -type f \( -iname '*.mp3' -o -iname '*.ogg' -o -iname '*.wav' -o -iname '*.mid' -o -iname '*.vgm' -o -iname '*.vgz' -o -iname '*.vgm.gz' -o -iname '*.pls' \) ! -name '_*' 2>/dev/null | head -1)" ]]; then
		get_samstuff Media/80s.pls /media/fat/music
	fi
	music_set Yes
	sam_menu_start; return
}


#-------------------------------------------------------------------------------
# INI Editor
#-------------------------------------------------------------------------------

function menu_inieditor() {
  local rc tmpfile

  # Intro message
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ INI Settings ]" \
         --msgbox "Edit MiSTer_SAM.ini directly.\n\nUse TAB to switch between file, OK and Cancel." 0 0

  # Loop: allow multiple edits until user cancels
  while true; do
    dialog --clear --ascii-lines \
           --backtitle "Super Attract Mode" --title "[ INI Settings ]" \
           --ok-label "Save" --cancel-label "Back" \
           --editbox "${samini_file}" 0 0 2> "${sam_menu_file}"

    rc=$?
    tmpfile="${sam_menu_file}"
    clear

    # Back/Cancel → exit without further action
    (( rc != 0 )) && return

    # Only copy back if file is non-empty and differs
    if [[ -s "$tmpfile" ]] && ! diff -wq "$tmpfile" "${samini_file}" >/dev/null; then
      cp -f "$tmpfile" "${samini_file}"
      dialog --clear --ascii-lines --no-cancel \
             --backtitle "Super Attract Mode" --title "[ INI Settings ]" \
             --msgbox "Changes saved!" 0 0
    else
      # No changes → just continue or break
      dialog --clear --ascii-lines --no-cancel \
             --backtitle "Super Attract Mode" --title "[ INI Settings ]" \
             --msgbox "No changes made." 0 0
    fi

    # After saving (or no-op), return to main menu
    return
  done
}


#-------------------------------------------------------------------------------
# SETTINGS
#-------------------------------------------------------------------------------
# Controls: everything about how input reaches SAM.
function menu_controls() {
  local rc choice
  while true; do
    dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ Controls ]" \
           --ok-label "Select" --cancel-label "Back" --menu "How you control SAM" 0 0 0 \
             menu_buttons      "Buttons and keys for SAM (play, next, back, ignore, mute, favorite)" \
             menu_exitbehavior "Exit behavior (what a button press does)" \
             menu_listen       "Which devices stop SAM: pad, keyboard, mouse" \
             menu_ignoredevices "Ignore input devices (light guns, ...)" \
      2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    "$choice"
  done
}

function menu_listen() {
  local e
  dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ Devices ]" \
         --checklist "Input on these devices stops SAM:" 0 0 0 \
           listenjoy      "Gamepad"  "$([[ "$(ini_get listenjoy)" =~ ^[Nn] ]] && echo off || echo on)" \
           listenkeyboard "Keyboard" "$([[ "$(ini_get listenkeyboard)" =~ ^[Nn] ]] && echo off || echo on)" \
           listenmouse    "Mouse"    "$([[ "$(ini_get listenmouse)" =~ ^[Nn] ]] && echo off || echo on)" \
    2> "${sam_menu_file}" || return
  local on=$(<"${sam_menu_file}")
  clear
  for e in listenjoy listenkeyboard listenmouse; do
    if [[ " ${on//\"/} " == *" $e "* ]]; then samini_mod "$e" Yes; else samini_mod "$e" No; fi
  done
}

# menu_buttons: the gamepad's and the keyboard's SAM buttons, side by side.
function menu_buttons() {
  local rc choice
  while true; do
    dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ Buttons and keys ]" \
           --ok-label "Select" --cancel-label "Back" --menu "What SAM's buttons do while it shows a game" 0 0 0 \
             menu_padsetup "Gamepad buttons" \
             menu_keysetup "Keyboard keys" \
      2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    "$choice"
  done
}

# menu_keysetup sets the keyboard's SAM keys ("samd joy keys"): by default
# Enter or P plays the game, N skips, B goes back, I ignores and skips,
# M mutes or unmutes, F adds the game to Favorites.
# Several keys for one action are comma separated; empty leaves it unset.
# They go into sam_controllers.custom.json, read again within seconds.
function menu_keysetup() {
  local -A cur=()
  local act keys rc choice v err
  local -A label=([start]="Play this game" [next]="Next game" [prev]="Back to the game before" [ignore]="Ignore this game and skip" [mute]="Mute / unmute" [favorite]="Add this game to Favorites")
  while true; do
    cur=()
    while IFS=$'\t' read -r act keys; do
      [[ -n "$act" ]] && cur[$act]=$keys
    done < <("${samd_bin}" joy keys 2>/dev/null)
    dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ Keyboard keys ]" \
           --ok-label "Change" --cancel-label "Back" \
           --menu "Keys on the MiSTer's keyboard while SAM shows a game. Any other key stops SAM." 0 0 0 \
             start  "${label[start]}: ${cur[start]:-none}" \
             next   "${label[next]}: ${cur[next]:-none}" \
             prev   "${label[prev]}: ${cur[prev]:-none}" \
             ignore "${label[ignore]}: ${cur[ignore]:-none}" \
             mute   "${label[mute]}: ${cur[mute]:-none}" \
             favorite "${label[favorite]}: ${cur[favorite]:-none}" \
             reset  "Back to the defaults (Enter or P, N, B, I, M, F)" \
      2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    if [[ "$choice" == reset ]]; then
      "${samd_bin}" joy keys reset
      continue
    fi
    dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ ${label[$choice]} ]" \
           --inputbox "Key or keys, comma separated: a letter, a digit, F1-F12, Enter, Tab, Backspace, Insert, Delete, Home, End, Page Up, Page Down, Up, Down, Left, Right. Empty: no key." \
           0 0 "${cur[$choice]}" 2> "${sam_menu_file}" || { clear; continue; }
    v=$(<"${sam_menu_file}")
    clear
    cur[$choice]=$v
    if ! err=$("${samd_bin}" joy keys set "start=${cur[start]}" "next=${cur[next]}" "prev=${cur[prev]}" "ignore=${cur[ignore]}" "mute=${cur[mute]}" "favorite=${cur[favorite]}" 2>&1); then
      dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Keyboard keys ]" \
             --msgbox "Not saved: ${err#samd: }" 0 0
      clear
    fi
  done
}

# Gamepad buttons (asked 2026-12-17): one setup for every gamepad, by the
# buttons' names in MiSTer's definition (A, B, X, Y, L, R, Select, Start),
# so it fits any pad ("samd joy all"); a pad can still have its own
# ("samd joy set", by its button numbers), which wins over the setup for
# all; functions a pad's own setup has no button for (Mute, Favorite on a
# pad set up before they existed) come from the setup for all. Both screens list SAM's functions with their button: pick a function,
# then its button, and it is saved at once. A button already used by
# another function swaps with it. Start (play) and Next are needed; Back,
# Ignore, Mute and Favorites have no button unless set here, so nobody ignores a game
# by accident. A press cannot be read here (Main holds every input device
# while its menu, this Scripts screen, is open), so buttons are picked by
# name: the pad's MiSTer definition ("samd joy labels"), or the kernel's
# names (Cross, Circle... on a PlayStation pad) for a pad never defined in
# MiSTer. samd reads the file again within seconds. Motion sensors and
# touchpads are not listed ("samd joy pads" lists what SAM reads).
declare -gA pad_fn_label=([start]="Play this game" [next]="Next game" [prev]="Back to the game before"
  [ignore]="Ignore this game and skip" [mute]="Mute / unmute" [favorite]="Add this game to Favorites")
pad_fns=(start next prev ignore mute favorite)

function menu_padsetup() {
  local -a items=(all "All gamepads (one setup for every pad)")
  local node id name own
  while IFS=$'\t' read -r node id name; do
    [[ -z "$node" ]] && continue
    own=""
    "${samd_bin}" joy get "$id" >/dev/null 2>&1 && own=", its own buttons"
    items+=("$node" "${name:-Gamepad} (${id/_/:}${own})")
  done < <("${samd_bin}" joy pads 2>/dev/null)
  while true; do
    dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ Gamepad buttons ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Set SAM's buttons once for every gamepad, or give one pad its own." 0 0 0 "${items[@]}" \
      2> "${sam_menu_file}" || { clear; return; }
    node=$(<"${sam_menu_file}")
    clear
    if [[ "$node" == all ]]; then
      pad_setup_all
    else
      pad_setup_one "$node"
    fi
  done
}

# pad_pick_button FUNCTION CURRENT BUTTONS...: the button list for one
# function; the choice in pad_pick ("none" for no button). Returns 1 on Cancel.
function pad_pick_button() {
  local fn=$1 cur=$2; shift 2
  local -a opts=()
  local l
  [[ $fn != start && $fn != next ]] && opts+=(none "No button")
  for l in "$@"; do opts+=("$l" "$l"); done
  dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ ${pad_fn_label[$fn]} ]" \
         --ok-label "Select" --cancel-label "Cancel" --default-item "${cur:-none}" \
         --menu "Which button is \"${pad_fn_label[$fn]}\"?" 0 0 0 "${opts[@]}" \
    2> "${sam_menu_file}" || { clear; return 1; }
  pad_pick=$(<"${sam_menu_file}")
  clear
}

# pad_assign FUNCTION BUTTON: puts BUTTON on FUNCTION in pad_cur (a
# function -> button array of the caller), swapping with the function that
# had it. Returns 1 (with a message) when that would leave Start or Next
# without a button.
function pad_assign() {
  local fn=$1 b=$2 f old=${pad_cur[$1]}
  [[ "$b" == none ]] && b=""
  if [[ -n "$b" ]]; then
    for f in "${pad_fns[@]}"; do
      if [[ "$f" != "$fn" && "${pad_cur[$f]}" == "$b" ]]; then
        if [[ -z "$old" && ( $f == start || $f == next ) ]]; then
          dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Gamepad buttons ]" \
                 --msgbox "${b} is \"${pad_fn_label[$f]}\", which needs a button. Give that one another button first." 0 0
          clear; return 1
        fi
        pad_cur[$f]=$old
      fi
    done
  fi
  pad_cur[$fn]=$b
}

# pad_fn_items: the function list's items from pad_cur.
function pad_fn_items() {
  local f
  pad_items=()
  for f in "${pad_fns[@]}"; do
    pad_items+=("$f" "${pad_fn_label[$f]}: ${pad_cur[$f]:-no button}")
  done
}

function pad_setup_all() {
  local -A pad_cur
  local -a labels pad_items
  local act l rc choice err pad_pick
  mapfile -t labels < <("${samd_bin}" joy all labels 2>/dev/null)
  while true; do
    # MiSTer's Start and Select until a setup is saved.
    pad_cur=([start]=Start [next]=Select)
    while IFS=$'\t' read -r act l; do
      [[ -n "$act" ]] && pad_cur[$act]=$l
    done < <("${samd_bin}" joy all 2>/dev/null)
    pad_fn_items
    dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ All gamepads ]" \
           --ok-label "Change" --cancel-label "Back" \
           --menu "SAM's buttons on every gamepad, by their names in MiSTer's controller setup. A pad with its own buttons keeps them, and takes from here the functions it has no button for." 0 0 0 \
             "${pad_items[@]}" \
             reset "Back to the defaults (Start plays, Select skips)" \
      2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    if [[ "$choice" == reset ]]; then
      "${samd_bin}" joy all reset
      continue
    fi
    pad_pick_button "$choice" "${pad_cur[$choice]}" "${labels[@]}" || continue
    pad_assign "$choice" "$pad_pick" || continue
    local -a args=()
    for act in "${pad_fns[@]}"; do args+=("${act}=${pad_cur[$act]}"); done
    if ! err=$("${samd_bin}" joy all set "${args[@]}" 2>&1); then
      dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ All gamepads ]" \
             --msgbox "Not saved: ${err#samd: }" 0 0
      clear
    fi
  done
}

function pad_setup_one() {
  local node=$1 l id name n act rc choice err pad_pick
  local -A pad_cur num lab
  local -a labels pad_items
  while IFS=$'\t' read -r l id name; do
    [[ "$l" == "$node" ]] && break
  done < <("${samd_bin}" joy pads 2>/dev/null)
  name=${name:-Gamepad}; name=${name//\"/}
  # name<TAB>number per button of the pad's MiSTer definition.
  while IFS=$'\t' read -r l n; do
    [[ -n "$l" ]] && { labels+=("$l"); num[$l]=$n; lab[$n]=$l; }
  done < <("${samd_bin}" joy labels "$node" 2>/dev/null)
  if (( ${#labels[@]} == 0 )); then
    dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ ${name} ]" \
           --msgbox "SAM can't name this pad's buttons.\n\nDefine it in MiSTer first: MiSTer menu (F12) > Define joystick buttons. Then open this again." 0 0
    clear; return
  fi
  while true; do
    pad_cur=()
    local mine=0
    while IFS=$'\t' read -r act n; do
      [[ -n "$act" ]] && { pad_cur[$act]=${lab[$n]:-button $n}; mine=1; }
    done < <("${samd_bin}" joy get "$id" 2>/dev/null)
    if (( ! mine )); then
      # No buttons of its own: start from the setup for all gamepads.
      pad_cur=([start]=Start [next]=Select)
      while IFS=$'\t' read -r act l; do
        [[ -n "$act" ]] && pad_cur[$act]=$l
      done < <("${samd_bin}" joy all 2>/dev/null)
      for act in "${pad_fns[@]}"; do
        [[ -n "${pad_cur[$act]}" && -z "${num[${pad_cur[$act]}]}" ]] && pad_cur[$act]=""
      done
      [[ -z "${pad_cur[start]}" ]] && for l in "${labels[@]}"; do [[ "$l" == Start* ]] && { pad_cur[start]=$l; break; }; done
      [[ -z "${pad_cur[next]}" ]] && for l in "${labels[@]}"; do [[ "$l" == Select* ]] && { pad_cur[next]=$l; break; }; done
    fi
    pad_fn_items
    local -a extra=()
    (( mine )) && extra=(shared "Use the setup for all gamepads again")
    dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ ${name} ]" \
           --ok-label "Change" --cancel-label "Back" \
           --menu "$( (( mine )) && echo "This pad's own buttons." || echo "This pad uses the setup for all gamepads. Changing a button here gives it its own.")" 0 0 0 \
             "${pad_items[@]}" "${extra[@]}" \
      2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    if [[ "$choice" == shared ]]; then
      "${samd_bin}" joy unset "$id"
      continue
    fi
    pad_pick_button "$choice" "${pad_cur[$choice]}" "${labels[@]}" || continue
    pad_assign "$choice" "$pad_pick" || continue
    if [[ -z "${pad_cur[start]}" || -z "${pad_cur[next]}" ]]; then
      dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ ${name} ]" \
             --msgbox "Play this game and Next game need a button each." 0 0
      clear; continue
    fi
    local -a args=()
    for act in "${pad_fns[@]}"; do
      [[ -n "${pad_cur[$act]}" && -n "${num[${pad_cur[$act]}]}" ]] && args+=("${act}=${num[${pad_cur[$act]}]}")
    done
    if ! err=$("${samd_bin}" joy set "$id" "$name" "${args[@]}" 2>&1); then
      dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ ${name} ]" \
             --msgbox "Not saved: ${err#samd: }" 0 0
      clear
    fi
  done
}

# menu_ignoredevices picks connected devices whose input SAM never reads
# (ignore_input_devices, their USB vendor_product IDs): a device that sends
# input all the time keeps SAM from starting on its own. samd lists the
# devices; GUN4IR light guns are always ignored and only named here.
function menu_ignoredevices() {
  local -a lines items guns sel
  local l id skip kinds name
  mapfile -t lines < <("${samd_bin}" devices 2>/dev/null)
  for l in "${lines[@]}"; do
    IFS=$'\t' read -r id skip kinds name <<< "$l"
    [[ -z "$id" ]] && continue
    if [[ "$skip" == "light gun" ]]; then
      guns+=("${name} (${id/_/:})")
      continue
    fi
    [[ "$kinds" == - ]] && kinds=""
    items+=("$id" "${name:0:40}  ${id/_/:}${kinds:+  [${kinds}]}" "$([[ "$skip" == listed ]] && echo on || echo off)")
  done
  local text="SAM never reads the devices you tick: they neither start nor stop SAM. Use it for a device that sends input all the time."
  if (( ${#guns[@]} )); then
    text+="\n\nLight guns, always ignored: ${guns[*]}"
  fi
  if (( ${#items[@]} == 0 )); then
    dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Ignore input devices ]" \
           --msgbox "${text}\n\nNo other input devices found. Connect the device and open this again." 0 0
    clear
    return
  fi
  dialog --clear --ascii-lines --no-tags --separate-output --backtitle "Super Attract Mode" \
         --title "[ Ignore input devices ]" --ok-label "Save" --cancel-label "Back" \
         --checklist "${text}" 0 0 0 "${items[@]}" 2> "${sam_menu_file}" || { clear; return; }
  mapfile -t sel < "${sam_menu_file}"
  clear
  samini_mod ignore_input_devices "$(IFS=,; echo "${sel[*]}")"
}

# Maintenance: updates, game lists, the ini file, reset and uninstall.
function menu_maintenance() {
  local rc choice
  while true; do
    dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ Maintenance ]" \
           --ok-label "Select" --cancel-label "Back" --menu "Keep SAM up to date and tidy" 0 0 0 \
             update           "Update SAM (branch: ${branch:-main})" \
             menu_branch      "Choose the update branch (main, test, main-pre-samd)" \
             menu_reset       "Game lists, reset, reinstall, uninstall" \
             menu_inieditor   "Edit MiSTer_SAM.ini by hand" \
      2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    case "$choice" in
      update) export SAM_RETURN_MENU=1; parse_cmd update; return ;;
      menu_branch) menu_branch && return ;;
      *) "$choice" ;;
    esac
  done
}

# menu_branch picks the GitHub branch Update SAM installs from (the ini's
# branch key): main, test or main-pre-samd (Christoph, 2026-12-17: only
# these three). A branch is checked for MiSTer_SAM_on.sh before it is
# saved, so a deleted branch never leaves SAM updating from nothing.
# Returns 0 when it switched and updated, 1 when the user backed out.
function menu_branch() {
  local cur="${branch:-main}" choice rc b
  local -a items=()
  for b in "main:the release" "test:the beta, newest changes" "main-pre-samd:main before samd"; do
    items+=("${b%%:*}" "${b%%:*}: ${b#*:}$([[ ${cur} == "${b%%:*}" ]] && echo '  <- now')")
  done
  while true; do
    dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ Update branch ]" \
           --ok-label "Select" --cancel-label "Back" --default-item "${cur}" \
           --menu "Update SAM installs from this branch. Now: ${cur}" 0 0 0 "${items[@]}" 2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return 1
    dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Update branch ]" \
           --infobox "Checking ${choice}..." 0 0
    if ! curl --insecure --connect-timeout 10 --max-time 20 --silent --fail --location --head -o /dev/null \
         "https://raw.githubusercontent.com/mrchrisster/MiSTer_SAM/${choice}/MiSTer_SAM_on.sh"; then
      dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Update branch ]" \
             --msgbox "${choice} has no SAM to install (no MiSTer_SAM_on.sh there), or GitHub could not be reached.\n\nThe branch stays ${cur}." 0 0
      continue
    fi
    dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Update branch ]" \
           --yesno "Switch SAM's update branch from ${cur} to ${choice} and update now?\n\nYour MiSTer_SAM.ini and game lists are kept." 0 0 || continue
    clear
    samini_mod branch "${choice}"
    branch="${choice}"
    export SAM_RETURN_MENU=1
    sam_update
    return 0
  done
}

function menu_settings() {
  while true; do
    dialog --clear --ascii-lines --no-tags \
           --ok-label "Select" --cancel-label "Back" \
           --backtitle "Super Attract Mode" --title "[ Settings ]" \
           --menu "Configure SAM behavior" 0 0 0 \
             menu_allsettings           "All settings (every switch on one page)" \
             menu_sam_timer             "Select Timers: delay & duration" \
             menu_mute              	"Mute cores while SAM is on" \
             menu_autoplay              "Autoplay configuration" \
             menu_rating                "Rating filter: ${rating:-no} (off, kids, mature)" \
             menu_advancedsettings 		"Advanced Settings" \
      2> "${sam_menu_file}"

    local rc=$? choice=$(<"${sam_menu_file}")
    clear
    # “Back” selected → exit to Main Menu
    (( rc != 0 )) && break

    case "${choice,,}" in
      menu_rating)
        menu_rating
        ;;
      *)
        parse_cmd "${choice,,}"
        ;;
    esac
  done
}


# menu_rating sets the one rating key (the Kids preset writes the same
# key). kids_safe is the old name for rating=kids; it is cleared so the two
# never disagree.
function menu_rating() {
  dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ Rating filter ]" \
         --ok-label "Select" --cancel-label "Back" \
         --menu "Only play rated games (lists in .MiSTer_SAM/SAM_Rated). Now: ${rating:-no}" 0 0 0 \
           no     "Off: every game" \
           kids   "Kids: ESRB all-ages games only" \
           mature "Mature: mature-rated games only" \
    2> "${sam_menu_file}" || return
  local choice=$(<"${sam_menu_file}")
  clear
  samini_mod rating "${choice}"
  samini_mod kids_safe No
  rating="${choice}" kids_safe="no"
  dialog --clear --ascii-lines --no-cancel --backtitle "Super Attract Mode" --title "[ Rating filter ]" \
         --msgbox "Rating filter: ${choice}. It applies from the next game." 0 0
}

#-------------------------------------------------------------------------------
# ALL SETTINGS: one line per ini key, every menu feature as a switch or value
#-------------------------------------------------------------------------------
# key|kind|choices|label   kind: bool, num, choice (choices space separated),
# text (choices: the input box's hint)
SAM_SETTINGS=(
  "mode|choice|normal goat bestof favorites timemachine consolewars samegame saturday arcadenight sportsbar hiddengems holidays christmas halloween valentine lunarnewyear summer m82 video commercials commercialsonly|Game mode (video: SAM video; commercials: then their game; commercialsonly: no games)"
  "timemachine_years|text|Empty for every year, or 1991, 1985-1995, 1980s|Time Machine years"
  "timemachine_games|num||Time Machine games a year"
  "consolewars_match|text|Empty for every rivalry, or two systems: genesis,snes|Console Wars match"
  "consolewars_games|num||Console Wars games a match"
  "samtimeout|num||Idle seconds before SAM starts"
  "gametimer|num||Seconds per game"
  "menuonly|bool||Start SAM only from the menu"
  "playcurrentgame|bool||Any button keeps the game (else menu)"
  "mute|choice|yes no global core|Mute games"
  "listenjoy|bool||Controller stops SAM"
  "listenkeyboard|bool||Keyboard stops SAM"
  "listenmouse|bool||Mouse stops SAM"
  "ignore_when_skip|bool||Skipping a game also ignores it"
  "rating|choice|no kids mature|Rating filter"
  "disable_blacklist|bool||Allow static-screen blacklisted games"
  "bestof_noattract|bool||Best of: show games without attract mode"
  "arcadeorient|choice|all horizontal vertical|Arcade orientation"
  "coreweight|bool||Weight cores by number of games"
  "norepeat|bool||No repeats until the list is played"
  "skipmessage|bool||Skip BIOS/start messages"
  "disablebootrom|bool||Hide NES/FDS boot ROMs"
  "m82_game_timer|num||M82: seconds per playable game"
  "m82_muted|bool||M82: muted until a button"
  "music|bool||Music (plays /media/fat/music)"
  "ttyenable|bool||tty2oled display"
  "samvideo_freq|choice|alternate core only|Video: how often"
  "samvideo_source|choice|archive local|Video: where from"
  "keep_local_copy|bool||Video: keep downloads on the SD card"
  "static_skip|bool||Skip games stuck on one screen"
  "static_timeout|num||Advanced: static screen seconds (min 45)"
  "static_blacklist|bool||Advanced: blacklist static games"
)

function ini_get() { # ini_get key
  sed -n "s/^$1=\"\{0,1\}\([^\"]*\)\"\{0,1\}.*/\1/p" "${samini_file}" | head -1
}

# ini_load reads the whole ini once into INI[key] in bash itself: the All
# settings page used to start ~450 processes (sed, head, subshells) for
# each draw, several seconds on the MiSTer's ARM.
declare -gA INI=()
function ini_load() {
  local line k v
  music_migrate
  INI=()
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" =~ ^([A-Za-z0-9_]+)=(.*)$ ]] || continue
    k=${BASH_REMATCH[1]}
    [[ -n "${INI[$k]+x}" ]] && continue    # the first line wins, like ini_get
    v=${BASH_REMATCH[2]}
    v=${v#\"}; v=${v%%\"*}
    INI[$k]=$v
  done < "${samini_file}"
}

# setting_note sets NOTE when a mode or another setting overrides this
# one, so the page never shows a value that isn't what SAM will do.
function setting_note() { # setting_note key (after ini_load)
  local m82v=no bgmv=${INI[music]:-${INI[bgm]}}
  bgmv=${bgmv,,}
  [[ "${INI[mode],,}" == m82 ]] && m82v=yes
  NOTE=""
  case "$1" in
    gametimer) [[ "$m82v" == yes ]] && NOTE=" (M82 uses its own timers)" ;;
    mute) [[ "$bgmv" == yes ]] && NOTE=" (music on: games always muted)"
          [[ -z "$NOTE" && "$m82v" == yes ]] && NOTE=" (M82 uses m82_muted)" ;;
    rating|arcadeorient|coreweight) [[ "$m82v" == yes ]] && NOTE=" (not used in M82)" ;;
    samvideo*|keep_local_copy) [[ "$m82v" == yes ]] && NOTE=" (not used in M82)" ;;
    static_*) [[ "$m82v" == yes ]] && NOTE=" (off in M82)" ;;
  esac
}

function menu_allsettings() {
  local e k kind ch label val items rc choice line last=""
  while true; do
    ini_load
    items=()
    for e in "${SAM_SETTINGS[@]}"; do
      IFS='|' read -r k kind ch label <<< "$e"
      val=${INI[$k]}
      [[ "$k" == arcadeorient && -z "$val" ]] && val=all
      setting_note "$k"
      printf -v line '%-40s %s%s' "$label" "${val:-(default)}" "$NOTE"
      items+=("$k" "$line")
    done
    dialog --clear --ascii-lines --no-tags --backtitle "Super Attract Mode" --title "[ All settings ]" \
           --ok-label "Change" --cancel-label "Back" ${last:+--default-item "$last"} \
           --menu "Every SAM setting. A running SAM picks up changes after the current game." 0 0 0 "${items[@]}" \
      2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    last=$choice
    edit_setting "$choice"
  done
}

function edit_setting() { # edit_setting key
  local e k kind ch label val new opts c
  for e in "${SAM_SETTINGS[@]}"; do
    IFS='|' read -r k kind ch label <<< "$e"
    [[ "$k" == "$1" ]] && break
  done
  [[ "$k" == "$1" ]] || return
  val=$(ini_get "$k")
  case "$kind" in
    bool)
      if [[ "${val,,}" == yes ]]; then new=No; else new=Yes; fi
      # Some switches need more than the key.
      case "$k$new" in
        musicYes) dialog --yesno "Turn on music? SAM plays the files in /media/fat/music (an 80s radio station if it is empty) and starts." 0 0 && enablemusic; return ;;
        musicNo) music_set No; return ;;
      esac
      samini_mod "$k" "$new"
      ;;
    choice)
      opts=()
      for c in $ch; do opts+=("$c" "$c"); done
      dialog --clear --ascii-lines --no-tags --title "[ $label ]" --default-item "${val:-${ch%% *}}" \
             --menu "Now: ${val:-default}" 0 0 0 "${opts[@]}" 2> "${sam_menu_file}" || return
      new=$(<"${sam_menu_file}")
      [[ "$k" == arcadeorient && "$new" == all ]] && new=""
      if [[ "$k" == mode && ( "$new" == video || "$new" == commercials || "$new" == commercialsonly || "$new" == saturday ) ]]; then
        enable_samvideo || return   # installs the H264 player if needed
      fi
      samini_mod "$k" "$new"
      [[ "$k" == rating ]] && samini_mod kids_safe No
      ;;
    text)
      dialog --clear --ascii-lines --title "[ $label ]" --inputbox "${ch}\n\nNow: ${val:-(empty)}" 0 50 "$val" \
        2> "${sam_menu_file}" || return
      new=$(tr -d '"' < "${sam_menu_file}")
      samini_mod "$k" "$new"
      ;;
    num)
      local unit="Seconds"
      [[ "$k" == *_games ]] && unit="Games"
      dialog --clear --ascii-lines --title "[ $label ]" --inputbox "${unit} (now ${val:-default}):" 0 40 "$val" \
        2> "${sam_menu_file}" || return
      new=$(<"${sam_menu_file}")
      if [[ ! "$new" =~ ^[0-9]+$ ]]; then
        dialog --msgbox "Please enter a number." 0 0
        return
      fi
      samini_mod "$k" "$new"
      ;;
  esac
  clear
}

function menu_sam_timer() {
  local rc choice timemin secs

  # Intro only once
  if [[ -z $shown_timer ]]; then
    dialog --clear --no-cancel --ascii-lines \
           --backtitle "Super Attract Mode" --title "[ GAME TIMER ]" \
           --msgbox $'Configure when SAM starts and for how long:\n\n• Delay = idle before showing games\n• Duration = how long to display games' 0 0
    shown_timer=1
  fi

  while true; do
    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ GAME TIMER ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Choose an option:" 0 0 0 \
             samtimeout1  "Wait 1 minute before showing games" \
             samtimeout2  "Wait 2 minutes before showing games" \
             samtimeout3  "Wait 3 minutes before showing games" \
             samtimeout5  "Wait 5 minutes before showing games" \
             gametimer0.5 "Show games for 30 seconds" \
             gametimer1   "Show games for 1 minute" \
             gametimer2   "Show games for 2 minutes" \
             gametimer3   "Show games for 3 minutes" \
             gametimer5   "Show games for 5 minutes" \
             gametimer10  "Show games for 10 minutes" \
             gametimer15  "Show games for 15 minutes" \
      2> "${sam_menu_file}"

    rc=$? choice=$(<"${sam_menu_file}")
    clear
    # Back → return to Settings menu
    (( rc != 0 )) && return

    case "$choice" in
      samtimeout* )
        timemin=${choice#samtimeout}
        secs=$(( timemin * 60 ))
        samini_mod samtimeout "$secs"
        dialog --clear --ascii-lines --no-cancel \
               --backtitle "Super Attract Mode" --title "[ GAME TIMER ]" \
               --msgbox "Delay set: $timemin minute(s) ($secs seconds)." 0 0
        ;;
      gametimer* )
        timemin=${choice#gametimer}
        if [[ "$timemin" == 0.5 ]]; then secs=30; else secs=$(( timemin * 60 )); fi
        samini_mod gametimer "$secs"
        dialog --clear --ascii-lines --no-cancel \
               --backtitle "Super Attract Mode" --title "[ GAME TIMER ]" \
               --msgbox "Duration set: $secs seconds." 0 0
        ;;
      * )
        dialog --msgbox "Unknown selection: $choice" 0 0
        ;;
    esac
  done
}



function menu_mute() {
  local rc choice
  while true; do
    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ MUTE ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Sound while SAM shows games (now: mute=${mute:-Yes}). Changes apply from the next game." 0 0 0 \
             yes   "Mute: games play silently (sound comes back when you play)" \
             core  "Mute each core's own volume (leaves the system volume alone)" \
             no    "Don't mute: games play with sound" \
      2> "${sam_menu_file}"
    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return
    case "${choice}" in
      yes)  samini_mod mute Yes;  mute=yes ;;
      core) samini_mod mute Core; mute=core ;;
      no)   samini_mod mute No;   mute=no ;;
    esac
    dialog --clear --ascii-lines --no-cancel --backtitle "Super Attract Mode" --title "[ MUTE ]" \
           --msgbox "Saved: mute=${mute^}." 0 0
    return
  done
}


function menu_autoplay() {
  local rc choice

  while true; do
    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ Autoplay Configuration ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Enable or disable Autoplay:" 0 0 0 \
             enable    "Enable Autoplay" \
             disable   "Disable Autoplay" \
      2> "${sam_menu_file}"

    rc=$? choice=$(<"${sam_menu_file}")
    clear
    # Back → return to Settings menu
    (( rc != 0 )) && return

    case "${choice,,}" in
      enable)
        sam_enable
        dialog --clear --ascii-lines --no-cancel \
               --backtitle "Super Attract Mode" --title "[ Autoplay Configuration ]" \
               --msgbox "Autoplay enabled." 0 0
        ;;
      disable)
        sam_disable
        dialog --clear --ascii-lines --no-cancel \
               --backtitle "Super Attract Mode" --title "[ Autoplay Configuration ]" \
               --msgbox "Autoplay disabled." 0 0
        ;;
      *)
        dialog --msgbox "Unknown selection: $choice" 0 0
        ;;
    esac
  done
}

#-------------------------------------------------------------------------------
# ADVANCED SETTINGS
#-------------------------------------------------------------------------------

# Rename of your “miscellaneous” submenu, now fully self-contained
function menu_advancedsettings() {
  # Show the initial info box only once per session
  if [[ "${shown_menu_misc:-0}" == "0" ]]; then
    dialog --clear --no-cancel --ascii-lines \
           --backtitle "Super Attract Mode" --title "[ ALT CORE MODE ]" \
           --msgbox "Alternative Core Mode will prefer cores with larger libraries so you don't get many repeats.

Please configure your controller in the main menu instead of using Play Current Game if possible." \
           0 0
    shown_menu_misc=1
  fi

  while true; do
    dialog --clear --ascii-lines --no-tags \
           --ok-label "Select" --cancel-label "Back" \
           --backtitle "Super Attract Mode" --title "[ Miscellaneous Settings ]" \
           --menu "Select from the following options:" 0 0 0 \
             enablemenuonly    "Start SAM only in MiSTer Menu" \
             disablemenuonly   "Start SAM outside of MiSTer Menu" \
             -----             "-----------------------------" \
             enablealtcore     "Enable Alternative Core Selection Mode" \
             disablealtcore    "Disable Alternative Core Selection Mode" \
             -----             "-----------------------------" \
             enablelistenjoy   "Enable Joystick detection" \
             disablelistenjoy  "Disable Joystick detection" \
             enablelistenkey   "Enable Keyboard detection" \
             disablelistenkey  "Disable Keyboard detection" \
             enablelistenmouse "Enable Mouse detection" \
             disablelistenmouse "Disable Mouse detection" \
             ignoredevices     "Ignore input devices (light guns, ...)" \
             -----             "-----------------------------" \
             enabledebug       "Enable Debug" \
             disabledebug      "Disable Debug" \
             enabledebuglog    "Enable Debug Log File" \
             disabledebuglog   "Disable Debug Log File" \
      2> "${sam_menu_file}"

    local rc=$? choice=$(<"${sam_menu_file}")
    clear

    # “Back” → return to Settings menu
    (( rc != 0 )) && return

    case "${choice,,}" in
      enablemenuonly)    samini_mod menuonly Yes                   ;;
      disablemenuonly)   samini_mod menuonly No                    ;;
      enablealtcore)     samini_mod coreweight Yes                 ;;
      disablealtcore)    samini_mod coreweight No                  ;;
      enablelistenjoy)   samini_mod listenjoy Yes                  ;;
      disablelistenjoy)  samini_mod listenjoy No                   ;;
      enablelistenkey)   samini_mod listenkeyboard Yes             ;;
      disablelistenkey)  samini_mod listenkeyboard No              ;;
      enablelistenmouse) samini_mod listenmouse Yes                ;;
      disablelistenmouse) samini_mod listenmouse No                ;;
      ignoredevices)     menu_ignoredevices; continue              ;;
      enabledebug)       samini_mod samdebug Yes                   ;;
      disabledebug)      samini_mod samdebug No                    ;;
      enabledebuglog)    samini_mod samdebuglog Yes                ;;
      disabledebuglog)   samini_mod samdebuglog No                 ;;
      -----)             ;;  # no action, just a divider
      *)                 
        dialog --msgbox "Unknown selection: $choice" 0 0
        ;;
    esac

    # Confirm the change, then loop back
    menu_changes_saved
  done
}

#-------------------------------------------------------------------------------
# RESET SAM
#-------------------------------------------------------------------------------

# in MiSTer_SAM_menu.sh

function menu_reset() {
  local rc choice

  while true; do
    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ Reset / Uninstall ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Choose an action:" 0 0 0 \
             menu_reset_gamelists "Reset all Game Lists" \
             menu_resetini       "Reset MiSTer_SAM.ini to defaults" \
             menu_deleteall      "Completely uninstall SAM" \
             menu_reinstall      "Reinstall SAM from scratch" \
      2> "${sam_menu_file}"

    rc=$? choice=$(<"${sam_menu_file}")
    clear
    (( rc != 0 )) && return

    case "${choice,,}" in
      menu_reset_gamelists) menu_reset_gamelists  ;;  # or call sam_gamelistmenu if you prefer
      menu_resetini)
        dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Reset ]" \
               --yesno "Reset MiSTer_SAM.ini to SAM's defaults?\n\nYour current ini is kept as a .bak file beside it, and the update branch (${branch:-main}) stays." 0 0 || continue
        menu_resetini
        ;;
      menu_deleteall)      menu_deleteall       ;;
      menu_reinstall)      menu_reinstall       ;;
      *)                   dialog --msgbox "Unknown selection: $choice" 0 0; continue ;;
    esac

    # For those that don’t self-confirm, give a "Done" box
    case "${choice,,}" in
      menu_resetini|menu_reinstall)
        dialog --msgbox "Done." 0 0
        ;;
    esac
  done
}


# menu_reinstall downloads every SAM file again from the current branch
# (main, or test with "Update to Beta"). MiSTer_SAM.ini and the game lists
# are kept.
function menu_reinstall() {
  dialog --clear --ascii-lines --backtitle "Super Attract Mode" --title "[ Reinstall ]" \
         --yesno "Stop SAM and download all of SAM's files again (branch: ${branch:-main})?\n\nYour MiSTer_SAM.ini and game lists are kept." 0 0 || return
  clear
  parse_cmd stop
  export SAM_RETURN_MENU=1
  sam_update
}

function menu_reset_gamelists() {
  # Intro
  dialog --clear --ascii-lines --colors \
         --backtitle "Super Attract Mode" --title "[ GAMELIST MENU ]" \
         --msgbox $'Game lists contain filenames SAM uses per core.\n\nThey\'re built automatically when SAM plays games, but you can recreate or remove them here.' \
         0 0

  while true; do
    dialog --clear --ascii-lines --no-tags \
           --backtitle "Super Attract Mode" --title "[ GAMELIST MENU ]" \
           --ok-label "Select" --cancel-label "Back" \
           --menu "Choose an action:" 0 0 0 \
             menu_creategl   "Create all Game Lists" \
             menu_deletegl   "Delete all Game Lists" \
      2> "${sam_menu_file}"

    local rc=$? choice=$(<"${sam_menu_file}")
    clear
    # Back → return to Reset menu
    (( rc != 0 )) && return

    case "${choice,,}" in
      menu_creategl)
        dialog --infobox "Creating all game lists..." 5 40
		samindex -o "${gamelistpath}"
		
		if [ ${inmenu} -eq 1 ]; then
			sleep 1
			sam_menu
		else
			echo -e "\nGamelist creation successful. Please start SAM now.\n"
			sleep 1
			parse_cmd stop
		fi
        dialog --msgbox "All game lists created." 0 0
        return   
        ;;
      menu_deletegl)
        dialog --yesno "Really delete all game lists?" 7 50
        if (( $? == 0 )); then
          dialog --infobox "Deleting all game lists..." 5 40
          	# In case of issues, reset game lists

			there_can_be_only_one
			if [ -d "${mrsampath}/SAM_Gamelists" ]; then
				echo "Deleting MiSTer_SAM Gamelist folder"
				rm  "${mrsampath}"/SAM_Gamelists/*_gamelist.txt
			fi
		
			if [ -d /tmp/.SAM_List ]; then
				rm -rf /tmp/.SAM_List
			fi
		
			if [ ${inmenu} -eq 1 ]; then
				sleep 1
				sam_menu
			else
				echo -e "\nGamelist reset successful. Please start SAM now.\n"
				sleep 1
				parse_cmd stop
			fi
          dialog --msgbox "All game lists deleted." 0 0
        fi
        return  
        ;;
      *)
        dialog --msgbox "Unknown selection: $choice" 0 0
        ;;
    esac
  done
}


function menu_resetini() {
  # 1) Clean up any running SAM state
  rm -rf "/tmp/.SAM_List" "/tmp/.SAM_tmp"
  sam_cleanup

  # 2) No args → full INI reset. The old ini is kept beside it, and the
  # branch stays: a tester on test is not sent back to main.
  if (( $# == 0 )); then
    local keep_branch
    keep_branch=$(ini_get branch)
    cp -f "${samini_file}" "${samini_file}.$(date +%Y%m%d-%H%M%S).bak" 2>/dev/null
    if [[ -f "${mrsampath}/MiSTer_SAM.default.ini" ]]; then
      cp "${mrsampath}/MiSTer_SAM.default.ini" "${samini_file}"
    else
      get_samstuff MiSTer_SAM.ini /tmp
      cp /tmp/MiSTer_SAM.ini "${samini_file}"
    fi
    rm -f "${preset_saved}"
    [[ -n "${keep_branch}" ]] && samini_mod branch "${keep_branch}"
    return
  fi

  # 3) Partial resets
  for key in "$@"; do
    case "$key" in
      bgm|music)
        music_set No
        ;;
      samvideo)
        [[ "$(ini_get mode)" == video || "$(ini_get mode)" == commercials || "$(ini_get mode)" == commercialsonly ]] && samini_mod mode normal
        ;;
      m82)
        [[ "$(ini_get mode)" == m82 ]] && samini_mod mode normal
        ;;
      *)
        echo "Warning: unknown reset target '$key'" >&2
        ;;
    esac
  done
}

function menu_deleteall() {
  local timestamp=$(date +%Y%m%d-%H%M%S)
  local backup_dir="/media/fat/Scripts/.SAM_Backup/${timestamp}"

  dialog --clear --ascii-lines --defaultno --backtitle "Super Attract Mode" --title "[ Uninstall ]" \
         --yesno "Completely uninstall SAM?\n\nThis removes SAM's scripts, samd, the game lists and MiSTer_SAM.ini (backed up to ${backup_dir}).\n\nThe H264 core and player stay." 0 0 || return
  clear

  echo "→ Stopping SAM…"
  if [[ -x "${samd_bin}" ]]; then
    # samd ends its session first: the sound and boot ROM binds go back.
    samd_cmd stop &>/dev/null
    killall -q samd 2>/dev/null
  fi
  there_can_be_only_one
  sam_cleanup &>/dev/null

  echo "→ Creating backup at ${backup_dir}"
  mkdir -p "${backup_dir}"
  find "${mrsampath}/SAM_Gamelists" \( -name "*_excludelist.txt" -o -name "*_blacklist_custom.txt" -o -name "*_gamelist_custom.txt" -o -name "sam_goat_list.txt" -o -name "sam_goat_list_custom.txt" -o -name "m82_list.txt" -o -name "m82_list_custom.txt" \) -exec cp --parents '{}' "${backup_dir}" \; 2>/dev/null
  cp --parents "${samini_file}" "${backup_dir}/" 2>/dev/null

  # A helper to remount /
  local ro_root=false
  function with_rw_root() {
    mount | grep -qE 'on / .*[(,]ro[,$]' && { mount / -o remount,rw; ro_root=true; }
    "$@"
    $ro_root && mount / -o remount,ro
  }

  echo "→ Deleting MiSTer_SAM directory…"
  [[ -d "${mrsampath}" ]] && rm -rf "${mrsampath}"

  echo "→ Removing INI file (a copy is in the backup)…"
  rm -f "${samini_file}"

  echo "→ Removing SAM's scripts…"
  rm -f /media/fat/Scripts/MiSTer_SAM_off.sh /media/fat/Scripts/MiSTer_SAM_on.sh /media/fat/Scripts/MiSTer_SAM_start.sh /media/fat/Scripts/Super_Attract_Mode_Setup.sh /media/fat/Scripts/Super_Attract_Mode_Start.sh

  echo "→ Cleaning up temporary lists…"
  rm -rf "/tmp/.SAM_List" "/tmp/.SAM_tmp"

  # The *_input_1234_5678_v3.map files are left alone: 1234:5678 is the
  # virtual input device Zaparoo and other scripts use too.

  echo "→ Deleting auto‐boot daemon…"
  with_rw_root rm -f /etc/init.d/S93mistersam /etc/init.d/_S93mistersam

  echo "→ Cleaning up startup entries…"
  sed -i '/MiSTer_SAM/d;/Super Attract/d' "${userstartup}"

  echo
  echo "All SAM files removed. Backups are in ${backup_dir}."
  sync
  # Nothing of SAM is left to go back to (no menu, no samd).
  sleep 2
  exit 0
}


#-------------------------------------------------------------------------------
# MISC FUNCTIONS
#-------------------------------------------------------------------------------


# Display a simple “saved” confirmation
function menu_changes_saved() {
  dialog --clear --ascii-lines --no-cancel \
         --backtitle "Super Attract Mode" --title "[ Settings ]" \
         --msgbox "Changes saved!" 0 0
}

# Presets only change what their mode needs. The first preset after the
# user's own setup keeps a copy of the keys presets touch; "Default" puts
# them back, so GOAT or Kids and then Default returns the user's corelist,
# mute, music, video and filter choices.
PRESET_KEYS=(corelist mute music rating coreweight arcadeorient arcadepathfilter disable_blacklist dupe_mode kids_safe)
preset_saved="/media/fat/Scripts/.MiSTer_SAM/preset_saved.ini"

function reset_ini() { # args ${nextcore}
	local k
	[[ -d /tmp/.SAM_List ]] && rm -rf /tmp/.SAM_List
	mkdir -p "${gamelistpathtmp}"
	mkdir -p /tmp/.SAM_tmp
	# Keep the user's own choices once, before the first preset changes them.
	if [[ ! -f "${preset_saved}" ]]; then
		ini_load
		for k in "${PRESET_KEYS[@]}"; do
			[[ -n "${INI[$k]+x}" ]] && printf '%s="%s"\n' "$k" "${INI[$k]}"
		done > "${preset_saved}"
	fi
	# Each preset starts from the user's own setup, not from the last
	# preset: the saved keys back, the rest of PRESET_KEYS at SAM's defaults
	# (a GOAT preset's music or a Kids rating does not stay behind).
	preset_base
	# Leave every mode: each preset then turns on its own.
	samini_mod mode normal
}

function preset_base() {
	local k line v def="${mrsampath}/MiSTer_SAM.default.ini"
	declare -A saved=()
	[[ -f "${preset_saved}" ]] && while IFS= read -r line; do
		[[ "$line" =~ ^([A-Za-z0-9_]+)=\"(.*)\"$ ]] && saved[${BASH_REMATCH[1]}]=${BASH_REMATCH[2]}
	done < "${preset_saved}"
	for k in "${PRESET_KEYS[@]}"; do
		if [[ -n "${saved[$k]+x}" ]]; then
			v=${saved[$k]}
		elif [[ -f "${def}" ]] && grep -q "^${k}=" "${def}"; then
			v=$(sed -n "s/^${k}=\"\{0,1\}\([^\"]*\)\"\{0,1\}.*/\1/p" "${def}" | head -1)
		else
			continue
		fi
		[[ "$(ini_get "$k")" == "$v" ]] || samini_mod "$k" "$v"
	done
}

# preset_restore puts back what reset_ini kept (the Default preset).
function preset_restore() {
	local line k v
	[[ -f "${preset_saved}" ]] || return 0
	while IFS= read -r line; do
		[[ "$line" =~ ^([A-Za-z0-9_]+)=\"(.*)\"$ ]] || continue
		k=${BASH_REMATCH[1]} v=${BASH_REMATCH[2]}
		samini_mod "$k" "$v"
	done < "${preset_saved}"
	rm -f "${preset_saved}"
}
