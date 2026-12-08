"""The per-session MGL template must render byte-identical to sam_mgl.py."""
import subprocess
import tempfile
import unittest
from pathlib import Path
from paths import PACKAGE

SAM = PACKAGE / '.MiSTer_SAM'
CASES = [
    ('nes', '/media/fat/games/NES/Super Mario Bros. (World).nes'),
    ('nes', '/media/usb0/games/NES/@NES2.0.zip/2 Japan/Japan P-S/Pinball Quest (Japan).nes'),
    ('genesis', '/media/fat/games/Genesis/Batman & Robin <Beta> "Proto" (USA).md'),
    ('genesis', "/media/fat/games/Genesis/O'Brien's Ünicode Game (Europe).GEN"),
    ('psx', '/media/usb0/games/PSX/Test Drive Off-Road 2 (USA).chd'),
    ('psx', '/media/usb0/games/PSX/Game (USA)/Game (USA).cue'),
    ('tgfx16cd', '/media/usb0/games/TGFX16-CD/Game (Japan)/Game (Japan).chd'),
    ('snes', '/media/fat/games/SNES/Game $HOME `x` (USA).sfc'),
    ('gba', '/media/fat/games/GBA/Game & Watch.gba'),
]


def render(shell):
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path(tmp)
        (tmp / 'session').mkdir()
        script = f'''
set -u
mrsampath={SAM}; misterpath={tmp}; sam_session={tmp}/session
declare -A CORE_PATH_RBF=([nes]=_Console [genesis]=_Console [psx]=_Console [tgfx16cd]=_Console [snes]=_Console [gba]=_Console)
source {SAM}/lib/launch.sh
sam_run_owned_command() {{ "$@"; }}
{shell}
'''
        result = subprocess.run(['bash', '-c', script], capture_output=True, text=True, cwd=tmp)
        return result


class MglCache(unittest.TestCase):
    def test_template_matches_python_for_every_path(self):
        lines = []
        for index, (core, media) in enumerate(CASES):
            quoted = media.replace("'", "'\\''")
            lines.append(f"sam_mgl_write {core} '{quoted}' $sam_session/cached{index}.mgl || echo FAIL{index}")
            lines.append(f"sam_mgl_write {core} '{quoted}' $sam_session/again{index}.mgl || echo FAIL{index}")
            lines.append(f"python3 $mrsampath/sam_mgl.py {core} '{quoted}' --sd-root $misterpath "
                         f"--rbf-folder _Console -o $sam_session/direct{index}.mgl || echo PYFAIL{index}")
            lines.append(f"cmp $sam_session/cached{index}.mgl $sam_session/direct{index}.mgl || echo DIFF{index}")
            lines.append(f"cmp $sam_session/again{index}.mgl $sam_session/direct{index}.mgl || echo DIFF{index}")
        lines.append('ls $sam_session/mgl | sort | tr "\\n" " "')
        result = render('\n'.join(lines))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn('FAIL', result.stdout)
        self.assertNotIn('DIFF', result.stdout, result.stdout)
        # One template per core and extension, reused across games.
        self.assertIn('nes.nes', result.stdout)
        self.assertIn('psx.chd', result.stdout)
        self.assertIn('psx.cue', result.stdout)

    def test_unusual_paths_fall_back_to_python(self):
        result = render("sam_mgl_write nes $'/media/fat/games/NES/a\\nb.nes' $sam_session/out.mgl; "
                        "echo rc=$?; ls $sam_session/mgl 2>/dev/null | wc -l")
        self.assertIn('rc=0', result.stdout)
        self.assertTrue(result.stdout.strip().endswith('0'), result.stdout)

    def test_no_session_uses_python(self):
        result = render('sam_session=; sam_mgl_write nes /media/fat/games/NES/x.nes $misterpath/out.mgl; echo rc=$?; '
                        'grep -c "x.nes" $misterpath/out.mgl')
        self.assertIn('rc=0', result.stdout)


if __name__ == '__main__':
    unittest.main()
