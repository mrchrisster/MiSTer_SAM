package picker

import (
	"os"
	"path/filepath"
)

// CustomExample is the instructions file SAM leaves beside the game lists.
// Its name is no core's, so SAM never plays from it.
const CustomExample = "example" + CustomSuffix

const customExampleText = `# SAM custom game list: your own list of games for one system.
#
# To use it, copy this file in the same folder and name the copy after the
# system, for example:
#     snes_gamelist_custom.txt      genesis_gamelist_custom.txt
# (the names are the ones in SAM's corelist: nes, snes, genesis, psx, arcade...)
# Then put one game on each line, below these notes. While the file has a
# game in it, SAM shows only those games on that system. Delete the file
# (or every game line in it) to show all games again.
#
# A line can be:
#   - a full path, as in SAM's <system>_gamelist.txt in this folder:
#         /media/fat/games/SNES/Super Metroid (USA).sfc
#   - a file name, with or without the extension (any upper/lower case):
#         Super Metroid (USA).sfc
#         Super Metroid (USA)
#   - part of a name: every game whose file name contains it (any case):
#         Zelda
#     ("Mario" picks every Mario game, so be as exact as you need.)
#
# Lines starting with # are notes and are skipped, as are empty lines.
# The easiest start: copy snes_gamelist.txt to snes_gamelist_custom.txt and
# delete the games you don't want.
#
# SAM never changes or deletes a custom list, and new games you add later are
# not put in it. Your filters (ignored games, categories, ratings...) still
# apply. GOAT mode and "Include single category" use their own lists while on.
# Don't edit <system>_gamelist.txt itself: SAM rebuilds it when games change.
`

// WriteCustomExample leaves the instructions file in dir (the game list
// folder) if it isn't there yet. A missing folder is left alone.
func WriteCustomExample(dir string) error {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil
	}
	p := filepath.Join(dir, CustomExample)
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	return os.WriteFile(p, []byte(customExampleText), 0o644)
}
