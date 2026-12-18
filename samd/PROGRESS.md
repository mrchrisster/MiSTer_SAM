# SAM rewrite 2027: progress

Resume notes for whoever picks this up. Design: "SAM rewrite 2027: full layout"
(https://claude.ai/artifact/Y7pqQNPcNnAtjNGxph7j6i). Behavioural spec: main's
MiSTer_SAM_on.sh. Branch: sam-rewrite-2027. Never push to main or test.

Rules: small steps, each with Go tests (`cd samd && go test ./...`), then a
read-only or /tmp-only run on the MiSTer (192.168.100.133, via Remote Control on
Christoph's PC), then a real run with backup and restore. No tmux. Runtime state
in /tmp, no SD writes during attract mode. Don't copy SAMenu code (no license).

Build the ARM binary:
  cd samd && CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath \
    -ldflags="-s -w -X main.version=$(git rev-parse --short HEAD)" -o ../.MiSTer_SAM/samd ./cmd/samd

## Done
- [x] internal/ini, internal/input, internal/watch: `samd watch` (replaces MCP + joy/keyboard/mouse .py)
- [x] internal/index: `samd index` / `samindex` on zaparoo-core/mister v0.1.2; retries reads, keeps the
      old list on an incomplete scan, power-cut safe lists, .<core>_gamelist.src for late USB mounts
- [x] internal/cores: core table + MGL writer, byte-identical to main (testdata/main_mgl.txt)
- [x] internal/lists: main's filter_list/ratings/blacklist order, checked against main's awk (BusyBox)
- [x] internal/picker: rotation, weights, norepeat, check_rom, rebuilds; Drop/Exclude
- [x] internal/mister, mounts, audio, launch: MiSTer_cmd writer, binds, RAM-copy mute + crash repair,
      boot ROM hiding, every launch kind, BIOS skip keys
- [x] internal/session, control, daemon: attract loop, socket, `samd daemon|start|stop|next|play|ignore|status`
- [x] Game Roulette overlay (/tmp/.SAM_tmp/gameroulette.ini)
- [x] CI: .github/workflows/samd.yml (vet, tests incl. root bind tests, ARM build artifact)
- [x] M82 kiosk and GOAT modes
- [x] internal/video + daemon: SAM video on the H264 core (`h264player play FILE`, no mplayer, no MiSTer.ini
      edits); archive.org 640x480-retro-game-commercials (all 640x480 MP4), the two old items as fallback, listing cached
      in /tmp; downloads in /tmp (newest 3) or samvideo_path with keep_local_copy; samvideo_source=local;
      samvideo_tvc plays the commercial then its game; sound on during videos; no player or no videos = games only
- [x] internal/extras + daemon: music (music=, bgm= still read) is samd's own player since 2026-12-11
      (wizzo's bgm.sh broke SAM's music: it re-reads playincore at each core change, its socket hangs,
      and SAM's commands broke users' menu BGM); core-only mute with music; n64/psx left out; tty2oled
      (helper started without tmux, tty_currentinfo written bash-safe, display_info/stop over the pipe
      without blocking, sleep file)
- [x] bash bridge: with samd="Yes" (default) MiSTer_SAM_on.sh hands start/stop/next/playcurrent/ignore/
      status/monitor/bootstart to samd (started detached, log in /tmp/samd.log); tmp_reset keeps the
      engine's socket and sound record; init stop and disable SIGTERM samd. samd/test/bridge.sh runs it
      against a fake /media/fat in CI
- [x] stop now answers after cleanup; binds whose /tmp source was deleted are still recognised
      (mountinfo) and undone; found by the bridge test (main's tmp_reset wiped /tmp/.SAM_tmp mid-stop)
- [x] menu under samd: Add-ons has one switch per video/BGM/tty2oled setting; video on offers to install
      the H264 core + player (pinned v1.1.0, only _Other/ and h264player/ from the zip; tested download);
      SVC preset skips the CRT/HDMI and mplayer steps; Game Roulette entry fixed (called a missing function);
      BGM always mutes games, as main (the BGM switch sets mute=No)
- [x] bash game list building uses `samd index` under samd (same options); the run-twice workaround only
      stays for the old samindex
- [x] menu: Settings > Rating filter (off/kids/mature, one `rating` key, clears kids_safe) replaces the
      broken Kids Safe entries; Reset > Reinstall works (stop, then sam_update, ini and lists kept)
- [x] updater downloads samd (get_samd: refuses a download that does not run, stops and restarts a
      running engine around the swap)
- [x] internal/screen + daemon: static screen detection (static_skip; 60 s and the custom blacklist fixed);
      samples a 32x24 grid of the scaler frame buffer (0x20000000, header as Main_MiSTer's screenshot
      reader) every 2 s after a 15 s grace; tiny blinks don't count as motion; off in M82 and videos
- [x] SAM controller (`samd controller`, menu "Start + SAM controller", `m monitor`): status, log, keys
      n/p/i/x/s/q and "/" search over the game lists (internal/search, in memory, reloads changed lists);
      `samd find WORDS`, `samd launch CORE PATH` (plays it next, or starts SAM on it). Tested in a pty
- [x] Settings > All settings: one line per ini key (bool toggles, choices, numbers), notes where a mode
      or BGM overrides a value; video and BGM switches go through their installers
- [x] top menu regrouped as agreed: Start, SAM controller, Stop, Skip, Ignore | Game Modes, Cores, Filters,
      Controls (gamepad, exit behavior, which devices stop SAM), Add-ons, Settings, Maintenance (update,
      beta, game lists/reset, ini editor)
- [x] mode= key (normal, goat, m82, video, commercials) decides m82/sam_goat_list/samvideo/samvideo_tvc in
      memory; empty = the old switches. samd_migrate_mode fills it once from the old switches (`samd
      legacy-mode`), backing the ini up to MiSTer_SAM.ini.before-mode. Presets, Add-ons video switches and
      Settings write mode=; choosing video/commercials installs the H264 player first
- [x] pause: `samd pause` / `m pause` / controller space stops and restarts the game timer (status shows
      paused and the seconds left); ignored outside a game's countdown
- [x] SAM video is zero setup: choosing video/commercials (Game Modes, Add-ons, Settings) downloads the
      H264 core and player without asking; sam_start and the boot start fetch them too if a video mode is
      on and they're missing
- [x] Hardware: watcher dry run + samindex comparison (Dec 8)
- [x] commercials while the next downloads (Dec 10, next played a game): one already in the cache (not the
      one just shown) plays instead; a game only with none; the log says which is still downloading
- [x] commercials take systems in turn (Dec 10, "only N64"): a system per round, then one of its commercials
      not played lately; the next one downloads while one plays
- [x] commercials, alternate (Dec 10): a commercial and its game, then the next commercial, as main; another
      game only while no commercial is downloaded yet (was: commercial + game, then a second game)
- [x] kids mode holds for SAM video (Dec 10, the Hexen report): a commercial's game comes from the
      session's filtered list (`Picker.Playable`), not the full list; in kids mode archive.org videos play
      only if they advertise a game the ratings keep (local videos as they are); a core with no rated list
      plays nothing in kids mode (was: unfiltered); amiga is rated too (was skipped), demos left out as main
- [x] kids lists rebuilt (Dec 10): exact titles matched against the game's title (file name before
      " (" / " ["), not a substring of the path as main does (gb's "Legend" approved FF Legend III);
      lists generated by `tools/kids_lists/build_kids_lists.py` from libretro-database's ESRB data plus
      the old hand lists, anything rated E10+ or higher vetoed; new lists for s32x, sgb, Atari, Jaguar,
      ColecoVision, Intellivision, Vectrex, WonderSwan
- [x] Amiga CD32, AmigaVision's per-game launchers (package 2026.05.20; Dec 11): when
      `_Console/_Amiga CD32 Games/` has MGLs, a disc plays only with the launcher of the same name,
      through load_core on that MGL (setname read from it: mute target; config untouched, no B key);
      the disc stays the game recorded (ACTIVEGAME, status path) for the Monitor's/Echo's covers;
      discs without a launcher logged once per scan; the legacy single MGL unchanged; neither = one
      "not installed" line. A core failing twice in a row leaves the session (was: SAM stopped); a
      one-off /tmp/.SAM_List corelist is logged and shown as `corelist_from`, and falls back to the
      ini's corelist when nothing in it plays (the CD32 report: amigacd32 played though the ini leaves it out, most likely from such a list).
      Hardware check pending (Christoph's MiSTer)
- [x] AmigaVision launch check (Dec 14, the Carrier Command report: the Amiga stopped on Kickstart's "insert
      disk" screen, whose floppy animation the static check takes for motion): `launch.Started` waits up to
      20 s after the launch for games/Amiga/shared/ags_current to change (mtime + size compared for equality,
      as the stamps: the clock may jump); `amiga: AmigaVision did not start TITLE`, then the session loads the
      game once more (fresh game time, OnLaunch again), and a second failure skips it; two Amiga games in a
      row skipped so drop Amiga for the session. Deleted counts as not started (AmigaVision removes it for a
      title it can't boot: device, Dec 14; compared with the last stamp samd saw, so the reload fails too). No ags_current before or after: no verdict (logged).
      Tests: launch/started_test.go (fake clock and files), session/started_test.go. Device Dec 14: Wings
      started (ags_current 5 s after), no reload

- [x] laserdisc (Dec 15): the LaserdiscGames core (mrchrisster/Arcade-LaserdiscGames_MiSTer: Dragon's Lair, Space
      Ace, DL II, Cliff Hanger, Super Don Quix-ote, Thayer's Quest) is SAM core `laserdisc`, an MRA core whose list
      is _Arcade/_Laserdisc Games (laserdisc_setup.sh's launchers), each kept only if it has a `<file type="s">`
      disc line and the .tar is under a games folder (cores/laserdisc.go). Every LaserdiscGames MRA leaves the
      arcade list (official ones load no disc: the board shows nothing); only MRAs named after a laserdisc title
      are read. Static grace 60 s (disc load). MRA setname read with attributes (`<setname same_dir="1">`) for
      the mute target. In the default corelist; existing users switch it on under Cores.
      Tests: picker/laserdisc_test.go, launch TestLaunchLaserdisc. Hardware check pending (Christoph's MiSTer)
- [x] MW's test (Dec 17): norepeat across sessions (picker.Played, /tmp/.SAM_played.json; every start was a fresh
      picker, so a game came back a pick or two later); favorites also go to Zaparoo's Favorites (media.tags.update
      user:favorite through its local API); a panic in a session is logged and ends that session, not samd

## In progress / next
- [ ] Hardware: real attract run with samd daemon (sent to the device Dec 8 07:00 UTC)
- [ ] modes: categories (Sources done), kids/mature (filters done), `mode=` key per the layout doc
- [ ] SAM video: device check of TLS roots (Go reads /etc/ssl/certs/*) and of how many shipped tvc entries
      match the MP4 item's names; the full Add-ons > Video settings page from the layout doc
- [ ] bgm/tty2oled install from the menu, and a device run with both on
- [ ] bash: menu items that call bash-engine internals directly (roulette, presets) checked one by one
- [ ] controller: mute key; physical keyboard search on the TV (after controller search)
- [ ] static screen: verify the /dev/mem scaler read on the device and tune Delta/Changed on real games
- [ ] cfgcore_subfolder for core volume.cfg (main reads it from MiSTer.ini)

## Findings on main
- Game Roulette menu item calls menu_preset_roulette (function is menu_preset_roulette_mode).
- Settings > Enable/Disable Kids Safe: case labels don't match, enable_kids_safe undefined.
- Reset > Reinstall: menu_reinstall undefined.
- 3DO in default corelist, no launch tables on main.
- Mouse never watched: MCP starts a nonexistent MiSTer_SAM_mouse.sh.
- samindex (2024 mrext build) lacks 3DO, CD-i, Jaguar, Amiga CD32; dynamically linked.
