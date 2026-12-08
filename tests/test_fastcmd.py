"""The Bash command client speaks the owner's RAM mailbox protocol exactly."""
import os
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from pathlib import Path
from paths import PACKAGE

sys.path.insert(0, str(PACKAGE / '.MiSTer_SAM'))
from sam import owner_commands  # noqa: E402
from sam.session_engine import process_start  # noqa: E402

FASTCMD = PACKAGE / '.MiSTer_SAM/lib/fastcmd.sh'


class FastCommand(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.runtime = Path(self.tmp.name)
        self.owner_process = subprocess.Popen(['sleep', '60'])
        self.addCleanup(self.owner_process.kill)
        self.pid = str(self.owner_process.pid)
        self.start = process_start(self.owner_process.pid)
        self.owner = dict(pid=self.pid, start=self.start, phase='playing', launch='4')
        (self.runtime / 'session-owner').write_text(''.join('%s=%s\n' % item for item in self.owner.items()))
        self.session = self.runtime / ('session-%s:%s' % (self.pid, self.start))
        (self.session / 'commands').mkdir(parents=True)
        (self.runtime / 'engine-receipts').mkdir()
        (self.session / 'prototype-controls').write_text('owner_pid=%s\nowner_start=%s\n' % (self.pid, self.start))
        self.seen = []
        self.stop_engine = threading.Event()

    def engine(self, ok=True, delay=0.0):
        def loop():
            while not self.stop_engine.is_set():
                for path in sorted((self.session / 'commands').glob('req-*.json')):
                    request = owner_commands.read(path)
                    valid = owner_commands.valid(request, self.owner)
                    self.seen.append((path.name, request, valid))
                    time.sleep(delay)
                    owner_commands.acknowledge(owner_commands.acknowledgement_directory(self.runtime),
                                               request, ok=ok and valid, state='applied' if ok and valid else 'failed')
                    path.unlink()
                time.sleep(0.01)
        thread = threading.Thread(target=loop, daemon=True)
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(self.stop_engine.set)

    def run_command(self, action, path=None):
        script = 'source "$1"; sam_fast_command "$2"; echo "rc=$? ${sam_fast_pid:-}:${sam_fast_start:-}"'
        env = dict(os.environ, SAM_TMP_ROOT=str(self.runtime))
        if path:
            env['PATH'] = path + ':' + env['PATH']
        result = subprocess.run(['bash', '-c', script, '_', str(FASTCMD), action],
                                env=env, capture_output=True, text=True, timeout=30)
        return result.stdout.strip().split(' ')[0] if ' :' in result.stdout else result.stdout.strip()

    def fake_tmux(self, panes):
        bin_dir = self.runtime / 'bin'
        bin_dir.mkdir(exist_ok=True)
        (bin_dir / 'tmux').write_text('#!/bin/bash\necho "$*" >> %s/tmux.log\n'
                                      'if [[ $1 == list-panes ]]; then printf "%%s\\n" %s; fi\n'
                                      % (self.runtime, ' '.join("'%s'" % p for p in panes)))
        (bin_dir / 'tmux').chmod(0o755)
        (self.session / 'prototype-controls').unlink()
        return str(bin_dir)

    def test_bash_engine_keys_go_to_the_owner_pane(self):
        path = self.fake_tmux(['%3 1', '%7 ' + self.pid])
        self.assertEqual(self.run_command('skip', path), 'rc=0')
        log = (self.runtime / 'tmux.log').read_text()
        self.assertIn('list-panes -t =SAM', log)
        self.assertIn('send-keys -t %7 n', log)

    def test_bash_engine_refuses_ambiguous_or_missing_pane(self):
        path = self.fake_tmux(['%3 1'])
        self.assertEqual(self.run_command('next', path), 'rc=1')
        self.assertNotIn('send-keys', (self.runtime / 'tmux.log').read_text())

    def test_bash_engine_stop_uses_owner_bound_backend(self):
        path = self.fake_tmux([])
        self.assertEqual(self.run_command('stop', path), 'rc=3 %s:%s' % (self.pid, self.start))

    def test_next_is_accepted_by_owner_validation(self):
        self.engine()
        self.assertEqual(self.run_command('skip'), 'rc=0')
        name, request, valid = self.seen[0]
        self.assertTrue(valid, request)
        self.assertEqual(request['action'], 'next')
        self.assertTrue(name.startswith('req-') and not name.startswith('req-urgent-'))
        self.assertFalse(list((self.runtime / 'engine-receipts').iterdir()))
        self.assertFalse(list((self.session / 'commands').iterdir()))

    def test_stop_is_urgent(self):
        self.engine()
        self.assertEqual(self.run_command('stop'), 'rc=0')
        self.assertTrue(self.seen[0][0].startswith('req-urgent-'))
        self.assertTrue(self.seen[0][2])

    def test_failed_application_reports_refusal(self):
        self.engine(ok=False)
        self.assertEqual(self.run_command('previous'), 'rc=1')

    def test_incomplete_mailbox_defers_to_python(self):
        (self.session / 'commands').rmdir()
        self.assertEqual(self.run_command('next'), 'rc=2')

    def test_dead_or_reused_owner_defers_to_python(self):
        (self.runtime / 'session-owner').write_text('pid=%s\nstart=1\nlaunch=4\n' % self.pid)
        self.assertEqual(self.run_command('next'), 'rc=2')

    def test_unsupported_action_defers_to_python(self):
        self.assertEqual(self.run_command('m82_play'), 'rc=2')

    def test_owner_exit_without_ack_fails_quickly(self):
        start = time.monotonic()
        threading.Timer(0.2, self.owner_process.kill).start()
        self.assertEqual(self.run_command('next'), 'rc=1')
        self.assertLess(time.monotonic() - start, 2.5)


if __name__ == '__main__':
    unittest.main()
