"""An empty launch queue must not wait behind a background catalog rescan."""
import subprocess
import tempfile
import unittest
from paths import PACKAGE

SAM = PACKAGE / '.MiSTer_SAM'


def run(setup):
    with tempfile.TemporaryDirectory() as tmp:
        script = f'''
set -u
sam_session={tmp}/session; mkdir -p $sam_session/ready $sam_session/jobs/1
source {SAM}/lib/engine.sh
sam_worker_pid=4242 sam_worker_start=7 sam_worker_group=4242 sam_worker_sid=1 sam_job_serial=1
sam_pid_start() {{ sam_proc_start=7; }}
log={tmp}/calls
sam_cancel_preparation() {{ echo CANCEL >> $log; sam_worker_pid=; }}
sam_job_spawn() {{ echo SPAWN >> $log; sam_worker_pid=5000; }}
sam_catalog_pending() {{ return 1; }}
renice() {{ echo "RENICE $*" >> $log; }}
ionice() {{ echo "IONICE $*" >> $log; }}
{setup}
sam_schedule_preparation; echo rc=$?
sam_schedule_preparation; echo rc=$?
cat $log 2>/dev/null
'''
        return subprocess.run(['bash', '-c', script], capture_output=True, text=True).stdout


class PreparationPriority(unittest.TestCase):
    def test_catalog_rescan_is_restarted_when_nothing_is_ready(self):
        out = run(': > $sam_session/jobs/1/catalog')
        self.assertIn('CANCEL', out)
        self.assertIn('SPAWN', out)

    def test_catalog_rescan_continues_while_a_game_is_ready(self):
        out = run(': > $sam_session/jobs/1/catalog; : > $sam_session/ready/00000001.record')
        self.assertNotIn('CANCEL', out)
        self.assertNotIn('RENICE', out)

    def test_candidate_job_is_boosted_once_when_nothing_is_ready(self):
        out = run('')
        self.assertNotIn('CANCEL', out)
        self.assertEqual(out.count('RENICE 0 -g 4242'), 1, out)
        self.assertEqual(out.count('IONICE'), 1, out)

    def test_discovery_needed_job_is_never_cancelled(self):
        # Without the marker (job found no candidates), scanning continues.
        out = run(': > $sam_session/jobs/1/other')
        self.assertNotIn('CANCEL', out)


class WorkerMarker(unittest.TestCase):
    def test_marker_only_after_candidates(self):
        source = (SAM / 'lib/engine.sh').read_text()
        self.assertIn('(( prepared == 0 && existing == 0 )) || : > "$sam_job/catalog"', source)


if __name__ == '__main__':
    unittest.main()
