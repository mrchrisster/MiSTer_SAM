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
- [x] internal/index: `samd index` / `samindex` on zaparoo-core/mister v0.1.2
- [x] internal/cores: core table + MGL writer, byte-identical to main (testdata/main_mgl.txt)

## In progress / next
- [ ] Hardware: watcher dry run + samindex comparison (scripts/compare-samindex.sh)
- [ ] internal/lists + internal/filter (port filter_list, apply_ratings_filter, blacklists, norepeat)
- [ ] internal/picker (pick_core standard/weighted, pick_rom, check_rom, corelist_update)
- [ ] internal/launch (load_core incl. arcade/ao486/x68k/mgls/amiga/amigacd32, skipmessage via mbc)
- [ ] internal/audio (Volume.dat RAM copy bind mount, unmute, crash repair)
- [ ] internal/session + internal/control (socket, line JSON) + `samd daemon`
- [ ] modes: roulette, M82, GOAT, samvideo tvc, kids, categories
- [ ] hooks: bgm, tty2oled, samvideo
- [ ] menu fixes (roulette name, kids safe, menu_reinstall), proposals need Christoph's OK
- [ ] controller, search, static screen detector

## Findings on main
- Game Roulette menu item calls menu_preset_roulette (function is menu_preset_roulette_mode).
- Settings > Enable/Disable Kids Safe: case labels don't match, enable_kids_safe undefined.
- Reset > Reinstall: menu_reinstall undefined.
- 3DO in default corelist, no launch tables on main.
- Mouse never watched: MCP starts a nonexistent MiSTer_SAM_mouse.sh.
- samindex (2024 mrext build) lacks 3DO, CD-i, Jaguar, Amiga CD32; dynamically linked.
