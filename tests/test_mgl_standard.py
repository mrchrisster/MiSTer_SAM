"""Every MGL SAM writes is a complete, well-formed MiSTer game description."""
import os
import re
import subprocess
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET
from pathlib import Path
from paths import PACKAGE

SAM = PACKAGE / '.MiSTer_SAM'
HOSTILE = '/media/fat/games/X/Batman & Robin <Beta> "Proto" (USA).ext'


def parse(text):
    root = ET.fromstring(text)
    file = root.find('file')
    assert root.tag == 'mistergamedescription', root.tag
    assert root.find('rbf') is not None and file is not None
    return file.attrib


class ShellWriters(unittest.TestCase):
    """Shell scripts that echo an MGL must close it and escape the path."""

    def writers(self):
        for path in SAM.rglob('*.sh'):
            if 'backup' in str(path):
                continue
            text = path.read_text(errors='replace')
            if '<mistergamedescription>' in text and 'echo' in text:
                yield path, text

    def test_root_closed_and_path_escaped(self):
        found = 0
        for path, text in self.writers():
            found += 1
            self.assertEqual(text.count('"<mistergamedescription>"'), text.count('"</mistergamedescription>"'),
                             f'{path}: <mistergamedescription> not closed')
            for line in re.findall(r'.*<file [^\n]*path=[^\n]*', text):
                self.assertNotRegex(line, r'path=\\"[^"]*\$\{?(rompath|tmpvideo)',
                                    f'{path}: raw path written without XML escaping: {line.strip()}')
        self.assertGreater(found, 0)

    @unittest.skipUnless(os.name == 'posix', 'Bash integration requires Linux')
    def test_cdi_commercial_mgl_parses(self):
        source = (SAM / 'modules/video-functions.sh').read_text()
        block = re.search(r'\{\n\s*# Prepare RBF path for MGL.*?\} >/tmp/SAM_Game\.mgl', source, re.S)
        self.assertIsNotNone(block)
        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / 'SAM_Game.mgl'
            script = block.group(0).replace('/tmp/SAM_Game.mgl', str(out)).replace('local ', '')
            result = subprocess.run(['bash', '-c', script], env={**os.environ, 'tmpvideo': HOSTILE},
                                    capture_output=True, text=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            attrib = parse(out.read_text())
        self.assertEqual(attrib['path'], '../../../../..' + HOSTILE)
        self.assertEqual((attrib['type'], attrib['index']), ('s', '0'))


class GenericWriter(unittest.TestCase):
    def test_sam_mgl_output_parses(self):
        sys.path.insert(0, str(SAM))
        from sam_catalog import Catalog
        from sam_mgl import generate
        attrib = parse(generate(Catalog(), 'genesis', HOSTILE.replace('.ext', '.md'), sd='/absent'))
        self.assertEqual(attrib['path'], '../../../../..' + HOSTILE.replace('.ext', '.md'))


if __name__ == '__main__':
    unittest.main()
