"""No-service safety and failure propagation checks for the recovery coordinator."""
import copy
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import verify_reliability_recovery as recovery

CID = 'a' * 64
URL = 'postgres://postgres:synthetic-only@127.0.0.1:15432/postgres?sslmode=disable'


def container(running=True):
    return {'Id': CID, 'Image': 'sha256:' + 'b' * 64,
            'Config': {'Labels': {'auditproof.fixture': 'phase62'}, 'Env': ['PG_MAJOR=18']},
            'State': {'Running': running},
            'HostConfig': {'PortBindings': {'5432/tcp': [{'HostIp': '127.0.0.1', 'HostPort': '15432'}]}},
            'NetworkSettings': {'Ports': {'5432/tcp': [{'HostIp': '127.0.0.1', 'HostPort': '15432'}]}},
            'Mounts': [{'Type': 'volume', 'Destination': '/var/lib/postgresql', 'RW': True,
                        'Name': 'owned-phase62-volume'}]}


def volume():
    return {'Name': 'owned-phase62-volume', 'Labels': {'auditproof.fixture': 'phase62'}}


class FakeProcess:
    def __init__(self, code=0, ended=False):
        self.pid = 999999
        self.returncode = code if ended else None
        self.code = code
        self.stdout = io.StringIO('synthetic test output\n')

    def poll(self):
        return self.returncode

    def wait(self, timeout=None):
        self.returncode = self.code
        return self.code


class FixtureSafetyTests(unittest.TestCase):
    def test_valid_running_and_stopped_fixed_binding(self):
        for running in (True, False):
            info = container(running)
            if not running:
                info['NetworkSettings']['Ports'] = {}
            with patch.object(recovery, 'docker_json', side_effect=[[info], [volume()]]):
                result = recovery.validate_fixture(CID, URL, running=running)
            self.assertEqual(result['fixed_localhost_port'], 15432)

    def test_short_id_never_invokes_docker(self):
        with patch.object(recovery, 'docker_json') as docker:
            with self.assertRaises(recovery.CoordinatorError):
                recovery.validate_fixture(CID[:12], URL)
            docker.assert_not_called()

    def test_wrong_target_urls_never_inspect_or_mutate(self):
        invalid = [URL.replace('127.0.0.1', 'remote.example'),
                   URL + '&host=remote.example', URL + '&sslmode=require',
                   URL + '&unknown=', URL + '&host=', URL + '&sslmode=',
                   URL + '&sslmode=disable',
                   URL.replace('/postgres?', '/customer?'),
                   URL.replace('postgres:synthetic', 'customer:synthetic')]
        with patch.object(recovery, 'docker_json') as inspect:
            for target in invalid:
                with self.subTest(target_kind=invalid.index(target)):
                    with self.assertRaises(recovery.CoordinatorError):
                        recovery.validate_fixture(CID, target)
            inspect.assert_not_called()

    def test_foreign_or_changed_fixture_is_rejected(self):
        for mutation in ('id', 'label', 'version', 'state', 'host', 'port', 'active-port',
                         'mount-type', 'mount-path', 'extra-mount', 'volume-label'):
            info, data = container(), volume()
            if mutation == 'id':
                info['Id'] = 'c' * 64
            elif mutation == 'label':
                info['Config']['Labels'] = {}
            elif mutation == 'version':
                info['Config']['Env'] = ['PG_MAJOR=19']
            elif mutation == 'state':
                info['State']['Running'] = False
            elif mutation == 'host':
                info['HostConfig']['PortBindings']['5432/tcp'][0]['HostIp'] = '0.0.0.0'
            elif mutation == 'port':
                info['HostConfig']['PortBindings']['5432/tcp'][0]['HostPort'] = '15433'
            elif mutation == 'active-port':
                info['NetworkSettings']['Ports']['5432/tcp'][0]['HostPort'] = '15433'
            elif mutation == 'mount-type':
                info['Mounts'][0]['Type'] = 'bind'
            elif mutation == 'mount-path':
                info['Mounts'][0]['Destination'] = '/customer'
            elif mutation == 'extra-mount':
                info['Mounts'].append(copy.deepcopy(info['Mounts'][0]))
            else:
                data['Labels'] = {}
            with self.subTest(mutation=mutation):
                with patch.object(recovery, 'docker_json', side_effect=[[info], [data]]):
                    with self.assertRaises(recovery.CoordinatorError):
                        recovery.validate_fixture(CID, URL)

    def test_completed_child_cannot_authorize_ready_marker(self):
        with tempfile.TemporaryDirectory() as d:
            markers = Path(d)
            (markers / 'ready').write_text('ready')
            with self.assertRaisesRegex(recovery.CoordinatorError, 'ended'):
                recovery.wait_marker(FakeProcess(ended=True), markers, 'ready', 0)

    def test_missing_marker_has_bounded_wait(self):
        with tempfile.TemporaryDirectory() as d:
            with self.assertRaisesRegex(recovery.CoordinatorError, 'timed out'):
                recovery.wait_marker(FakeProcess(), Path(d), 'ready', 0)

    def test_symlink_marker_refused(self):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            (root / 'target').write_text('ready')
            (root / 'ready').symlink_to(root / 'target')
            with self.assertRaisesRegex(recovery.CoordinatorError, 'invalid'):
                recovery.wait_marker(FakeProcess(), root, 'ready', float('inf'))

    def test_log_redacts_fixture_and_other_database_urls(self):
        stream = io.StringIO(URL + '\npassword synthetic-only\npostgres://other:secret@host/db\n')
        output = io.StringIO()
        state = {'redacted_lines': 0, 'oversized_lines': 0}
        recovery.capture_log(stream, output, URL, state)
        self.assertNotIn('synthetic-only', output.getvalue())
        self.assertNotIn('secret@', output.getvalue())
        self.assertEqual(state['redacted_lines'], 3)


class CoordinatorOutcomeTests(unittest.TestCase):
    def execute(self, process, marker_error=None):
        with tempfile.TemporaryDirectory() as d:
            out = Path(d) / 'new-evidence'
            effects = None if marker_error is None else marker_error
            with patch.object(recovery, 'validate_fixture', return_value={'postgres_major': 18}), \
                    patch.object(recovery.shutil, 'which', return_value='/installed/go'), \
                    patch.object(recovery.subprocess, 'Popen', return_value=process), \
                    patch.object(recovery, 'wait_marker', side_effect=effects), \
                    patch.object(recovery, 'wait_postgres'), \
                    patch.object(recovery, 'docker_action') as actions, \
                    patch.object(recovery, 'stop_test') as stop:
                result = recovery.run_recovery(CID, 'publication', out,
                                               {'AUDITPROOF_TEST_DATABASE_URL': URL}, timeout=30)
                persisted = json.loads((out / 'result.json').read_text())
            self.assertEqual(result, persisted)
            stop.assert_called_once_with(process)
            return result, [call.args[0] for call in actions.call_args_list]

    def test_complete_handshake_and_go_success_required(self):
        result, actions = self.execute(FakeProcess())
        self.assertEqual(result['status'], 'PASS')
        self.assertEqual(actions, [['kill', '--signal=KILL', CID], ['start', CID]])
        self.assertEqual(result['go_exit'], 0)

    def test_restart_endpoint_is_published_before_restart_signal(self):
        writes = []
        original = Path.write_text

        def checked_write(path, text, *args, **kwargs):
            if path.name == 'restarted':
                endpoint = path.parent / 'restarted.json'
                writes.append(json.loads(endpoint.read_text()) if endpoint.is_file() else None)
            return original(path, text, *args, **kwargs)

        with patch.object(Path, 'write_text', new=checked_write):
            result, _ = self.execute(FakeProcess())
        self.assertEqual(result['status'], 'PASS')
        self.assertEqual(writes, [{'port': '15432'}], 'restart signal preceded validated endpoint metadata')

    def test_nonzero_go_never_becomes_coordinator_pass(self):
        result, actions = self.execute(FakeProcess(code=1))
        self.assertEqual(result['status'], 'FAIL')
        self.assertEqual(result['go_exit'], 1)
        self.assertEqual(len(actions), 2)

    def test_failed_handshake_after_kill_recovers_only_owned_fixture(self):
        error = recovery.CoordinatorError('test ended before required handshake')
        result, actions = self.execute(FakeProcess(), [None, error])
        self.assertEqual(result['status'], 'FAIL')
        self.assertEqual(actions, [['kill', '--signal=KILL', CID], ['start', CID]])
        self.assertEqual(result['failure_recovery'], 'owned PostgreSQL restarted')

    def test_early_child_exit_never_kills_postgres(self):
        result, actions = self.execute(FakeProcess(ended=True))
        self.assertEqual(result['status'], 'FAIL')
        self.assertEqual(actions, [])

    def test_existing_evidence_is_preserved(self):
        with tempfile.TemporaryDirectory() as d:
            out = Path(d)
            prior = out / 'prior.txt'
            prior.write_text('keep')
            with patch.object(recovery, 'validate_fixture') as inspect:
                with self.assertRaises(recovery.CoordinatorError):
                    recovery.run_recovery(CID, 'publication', out, {'AUDITPROOF_TEST_DATABASE_URL': URL})
                inspect.assert_not_called()
            self.assertEqual(prior.read_text(), 'keep')


if __name__ == '__main__':
    unittest.main()
