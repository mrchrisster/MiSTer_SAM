# Development

## Design philosophy (the maintainer, 2026-12-09)

**Assume the most sensible settings: most users never customise SAM past the
corelist.** A feature works well with no setup, on by default when it helps
most people, with fixed values chosen for them (timeouts, thresholds, per-core
waits) rather than new settings up front. Power users may still change them: such
keys go in the ini's ADVANCED section and the menu's advanced entries, out of a
normal user's way (the maintainer, same day). Never add a setting to avoid
choosing a default. Never touch MiSTer.ini. Examples: static screen detection (one switch, on;
60 s after a per-core boot grace, blacklisting; `static_timeout` and
`static_blacklist` advanced), Start / Next taken from
the pad's MiSTer definition instead of a gamepad setup menu.

## Rules of the rewrite

From `samd/PROGRESS.md`, which also holds the running to-do list and findings:

- Work on `test` (the maintainer, 2026-12-08: "only use test branch for now"; the
  test branch is the agent's to push). Never push to `main`.
- Small steps, each with Go tests; then a read-only or `/tmp`-only run on a
  MiSTer; then a real run with a backup and a restore.
- No tmux. Runtime state in `/tmp`; no SD writes during attract mode.
- main's `MiSTer_SAM_on.sh` is the behavioural spec. Where samd differs on
  purpose, say so in a comment ("unlike main ...", "as main ...").
- Don't copy SAMenu code (it has no license).

## Layout

```
samd/
  cmd/samd/          main.go (sub-commands), controller.go (TUI), diag.go
  internal/<pkg>/    one package per job, tests beside the code
  internal/*/testdata/
  scripts/compare-samindex.sh
  test/bridge.sh
  go.mod, go.sum     Go 1.24; zaparoo-core/mister v0.1.2
```

Package responsibilities: [go-packages.md](go-packages.md).

## Build

Host build (tests, local tools):

```bash
cd samd
go build ./cmd/samd
```

The MiSTer binary (ARMv7, static, no cgo):

```bash
cd samd
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath \
  -ldflags="-s -w -X main.version=$(git rev-parse --short HEAD)" \
  -o ../.MiSTer_SAM/samd ./cmd/samd
```

`samd version` prints the `-X main.version` value. The binary is committed at
`.MiSTer_SAM/samd` (about 7 MB) because the updater downloads it from
`raw.githubusercontent.com/mrchrisster/MiSTer_SAM/<branch>/.MiSTer_SAM/samd`.
Rebuilds are committed on their own as `samd: rebuild <tag>`, separate from
source changes.

## Tests

```bash
cd samd
gofmt -l .                 # must print nothing
go vet ./...
go test -count=1 ./...     # about 40 s
```

What the suites cover, beyond unit tests:

| Test | Checks |
|---|---|
| `internal/cores` (`testdata/main_mgl.txt`) | MGL output byte-identical to main's, for every core; `gen_main_mgl.sh` regenerates the reference from main's script |
| `internal/cores/catalog_test.go` | the core table against the Zaparoo catalog |
| `internal/lists/filter_test.go` | `Apply` against main's own awk / grep commands (`testdata/main_filter.sh`) run through BusyBox, the shell the MiSTer has. Skipped without `busybox` |
| `internal/index/robust_test.go`, `picker/robust_test.go` | failing reads, retries, incomplete scans, power-cut lists, temp cleanup, stamps |
| `internal/daemon/*_test.go` | whole sessions in a fake tree with a recorded command FIFO and a fake Main: start, stop, reload, takeover, mode, video, static, extras |
| `internal/watch/watch_test.go` | idle rules, hotplug, activity files, MiSTer Remote log |
| `internal/audio/linux_test.go`, `internal/mounts` (`-run RealBind`) | real bind mounts; need root, skipped otherwise |
| `cmd/samd/controller_test.go` | the controller's keys and rendering against a fake socket |

Root-only tests:

```bash
sudo env "PATH=$PATH" "GOCACHE=$(go env GOCACHE)" "GOMODCACHE=$(go env GOMODCACHE)" \
  go test -count=1 -run 'RealBind' ./internal/audio/ ./internal/mounts/
```

### The bridge test

`samd/test/bridge.sh` (run from the repository root, as root, in a throwaway
container; it refuses to run on a MiSTer) builds samd into a fake `/media/fat`,
installs `MiSTer_SAM_on.sh` and the default ini, creates a fake
`/dev/MiSTer_cmd` reader, and runs `start`, a single core, `next`, `ignore` and
`stop` through the script. It then checks that no bind mount is left,
`Volume.dat` is untouched and the engine's socket survived `tmp_reset`. It found
main's `tmp_reset` wiping `/tmp/.SAM_tmp` mid-stop.

`samd/test/autoplay.sh` (the same rules: repository root, root, a container)
runs SAM's autoplay functions from `MiSTer_SAM_on.sh` against a fake
`user-startup.sh`: Enable on a missing file, a comment-only file, Windows line
endings, a byte order mark, a command before SAM's that may not return, and a
file it cannot write; Disable; `autoplay_check` for each pair of line state and
`autoplay=` (put back only for `Yes`; asked once in the menu when nothing is
recorded, with a stub `dialog` in a `script` terminal); the menu's status and the
Setup script's check. 18 of its 26 checks fail on the code before it (2026-12-12).

## CI

`.github/workflows/samd.yml`, on pushes to `sam-rewrite-2027` and on pull
requests that touch `samd/**`, `MiSTer_SAM_on.sh`, `MiSTer_SAM.ini` or
`.MiSTer_SAM/**`:

1. Install BusyBox and gawk (the filter tests).
2. `diff MiSTer_SAM.ini .MiSTer_SAM/MiSTer_SAM.default.ini`: the ini a fresh
   install downloads and the one Reset uses must be identical (keys were missing
   from one once).
3. `bash -n` on `MiSTer_SAM_on.sh`, `MiSTer_SAM_off.sh`, the menu and the init
   script.
4. `gofmt`, `go vet`, `go test`.
5. The root bind-mount tests and the bridge test, under `sudo`.
6. The ARM build, checked with `file` to be `ARM, EABI5 ... statically linked`,
   uploaded as the artifact `samd-arm-<sha>` (30 days). Nothing is committed or
   released by CI.

`main-updateall_branch.yml` ("Release to update_all") publishes main to
update_all users: it copies main to the `updateall` branch and rebuilds the
Downloader database on the `db` branch. It runs only when started by hand
(Actions > Release to update_all > Run workflow), so update_all users get a
release when main is ready, not every push. `bundle.yml` still rebuilds the
Update SAM bundle on every push to main and test.

## Trying it on a MiSTer

Safe steps first, in this order:

1. **Watcher dry run**: `samd watch -dry-run -v` logs every input and device
   change and says when it *would* start SAM; it writes nothing.
2. **Indexer comparison**: `samd/scripts/compare-samindex.sh /path/to/samd`
   runs the old samindex and samd's indexer core by core into
   `/tmp/samindex-compare` and prints counts, differences and timings.
3. **Trial session**: `samd daemon -v -lists /tmp/lists` keeps game lists in
   `/tmp` instead of `SAM_Gamelists`.
4. **Device checks**: `samd diag screen` (scaler read), `samd diag tls URL`
   (certificates).
5. **Real run**: back up `MiSTer_SAM.ini`, `SAM_Gamelists` and
   `/media/fat/config/Volume.dat`; install the new `samd`; `m start`; watch
   `/tmp/samd.log` or `m monitor`.

To swap the engine on a running MiSTer: `samd stop; killall samd` (SIGTERM
restores sound and boot ROMs), copy the new binary to
`/media/fat/Scripts/.MiSTer_SAM/samd`, then `m start` (or `MiSTer_SAM_on.sh
daemon` to start the engine without a session).

The rig is often reached through a PC on the same network (Remote Control);
keep device addresses out of committed files.

## Adding things

**A core.** Add it to `internal/cores/table.go` (launch data), make sure
`internal/index/sam_compat.json` maps its name to a Zaparoo catalog id and lists
its ROM extensions, and add it to the default `corelist` in both ini files and
to the menu's core lists. Add an MGL reference line if it is a ROM core.

**An ini key.** Read it in `daemon.build` (or where it is used) with a default
that matches the shipped ini; add it to `MiSTer_SAM.ini` **and**
`.MiSTer_SAM/MiSTer_SAM.default.ini` (CI diffs them); add a line to the menu's
`SAM_SETTINGS` if users should toggle it; document it in
[settings.md](settings.md).

**A socket command.** Add a case to `daemon.handle`, a client in
`cmd/samd/main.go` if it needs one, and a bridge case in `parse_cmd` if the
script should expose it. Keep handlers fast: anything slow goes to a goroutine.

**A game mode.** Add the name to `daemon.Modes` and `applyMode`, build its picker
in `daemon.build`, add a Game Modes entry and the `mode` choice list in
`SAM_SETTINGS`.

## Known gaps (from PROGRESS.md, December 2026)

- A full overnight attract run with samd on hardware is in progress.
- Category modes and the remaining parts of the `mode=` layout.
- SAM video: device check of TLS roots and how many shipped commercial entries
  match the MP4 collection's names; a full Add-ons > Video settings page.
- BGM / tty2oled install from the menu and a device run with both on.
- Menu items that call bash-engine internals directly, checked one by one.
- Controller: a mute key; physical keyboard search on the TV.
- Static screen: verify the `/dev/mem` scaler read on more devices; tune
  thresholds on real games.
- `cfgcore_subfolder` (MiSTer.ini) for per-core volume files.
- `sam_goat_list_custom.txt` is not read by samd, and the updater overwrites an
  edited `sam_goat_list.txt` / `m82_list.txt` whose size differs from the shipped
  one.

## Findings on main fixed here

- *Game Roulette* called a missing function (`menu_preset_roulette`).
- *Settings > Kids Safe*: mismatched case labels, `enable_kids_safe` undefined
  (replaced by the one `rating` key).
- *Reset > Reinstall*: `menu_reinstall` undefined.
- 3DO in the default corelist with no launch data.
- The mouse was never watched (MCP started a nonexistent `MiSTer_SAM_mouse.sh`).
- The 2024 samindex lacked 3DO, CD-i, Jaguar and Amiga CD32, ignored read errors
  and was dynamically linked.
- main's ratings step filtered a file that was then overwritten, so ratings
  never applied (samd applies them).
- Arcade lists counted `_Organized` links, showing some games many times.
