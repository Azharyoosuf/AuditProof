"""No-service safety tests for the explicitly approved backup coordinator."""
import copy
import io
import json
from pathlib import Path
import subprocess
import tempfile
import time
import unittest
from unittest.mock import patch

import verify_backup_restore as backup

CID = 'a' * 64
SOURCE = 'ap_recovery_' + 'b' * 20
FOREIGN = 'ap_recovery_' + 'c' * 20
URL = 'postgres://postgres:synthetic-fixture-secret@127.0.0.1:15432/postgres?sslmode=disable'


def container():
    bindings = {'5432/tcp': [{'HostIp': '127.0.0.1', 'HostPort': '15432'}]}
    return {'Id': CID, 'Image': 'sha256:synthetic', 'State': {'Running': True},
            'Config': {'Labels': {'auditproof.fixture': 'phase63'}, 'Env': ['PG_MAJOR=18']},
            'HostConfig': {'PortBindings': copy.deepcopy(bindings)},
            'NetworkSettings': {'Ports': copy.deepcopy(bindings)},
            'Mounts': [{'Type': 'volume', 'Destination': '/var/lib/postgresql', 'RW': True, 'Name': 'owned-test-volume'}]}


def volume():
    return {'Name': 'owned-test-volume', 'Labels': {'auditproof.fixture': 'phase63'}}


def early():
    return {'source_db': SOURCE, 'tenant_id': 'expected-tenant', 'target_db': SOURCE+'_old'}


def current():
    return {'source_db': SOURCE, 'tenant_id': 'expected-tenant', 'target_db': SOURCE+'_restore',
            'old_db': SOURCE+'_old', 'foreign_source_db': FOREIGN, 'foreign_tenant_id': 'foreign-tenant',
            'foreign_target_db': SOURCE+'_foreign', 'corrupt_db': SOURCE+'_corrupt', 'snapshot_sha256': 'd'*64}


class BackupSafetyTests(unittest.TestCase):
    def test_valid_fixture(self):
        with patch.object(backup, 'docker_json', side_effect=[[container()], [volume()]]):
            self.assertEqual(backup.validate_fixture(CID, URL)['fixed_localhost_port'], 15432)

    def test_invalid_id_and_url_never_inspect(self):
        with patch.object(backup, 'docker_json') as inspect:
            for cid, url in [(CID[:12], URL), (CID, URL+'&host='), (CID, URL+'&unknown='),
                             (CID, URL+'&sslmode=disable'), (CID, URL.replace('127.0.0.1', 'other.example')),
                             (CID, URL.replace('/postgres?', '/customer?'))]:
                with self.subTest(kind=url.split('?')[-1]):
                    with self.assertRaises(backup.BackupError):
                        backup.validate_fixture(cid, url)
            inspect.assert_not_called()

    def test_foreign_fixture_and_volume_refused(self):
        for field in ('label', 'version', 'running', 'binding', 'mount', 'volume'):
            info, data = container(), volume()
            if field == 'label': info['Config']['Labels'] = {}
            elif field == 'version': info['Config']['Env'] = ['PG_MAJOR=19']
            elif field == 'running': info['State']['Running'] = False
            elif field == 'binding': info['HostConfig']['PortBindings']['5432/tcp'][0]['HostIp'] = '0.0.0.0'
            elif field == 'mount': info['Mounts'].append(info['Mounts'][0])
            else: data['Labels'] = {}
            with self.subTest(field=field), patch.object(backup, 'docker_json', side_effect=[[info], [data]]):
                with self.assertRaises(backup.BackupError): backup.validate_fixture(CID, URL)

    def test_database_names_and_targets_are_exact(self):
        self.assertEqual(backup.validate_current(current(), early()), current())
        for field, value in [('source_db', 'postgres'), ('target_db', SOURCE+'_other'),
                             ('foreign_source_db', SOURCE), ('foreign_target_db', 'customer'),
                             ('foreign_tenant_id', 'expected-tenant'), ('corrupt_db', '--option')]:
            spec = current(); spec[field] = value
            with self.subTest(field=field), self.assertRaises(backup.BackupError):
                backup.validate_current(spec, early())

    def test_manifest_pin_and_tenant_reject_before_database_creation(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)/'good.dump'; path.write_bytes(b'PGDMP'+b'x'*100); path.chmod(0o600)
            raw, pin = backup.manifest_for(path, 'expected-tenant', SOURCE)
            self.assertEqual(backup.validate_archive(path, raw, pin, 'expected-tenant', SOURCE)['archive_bytes'], 105)
            for manifest, expected_pin, tenant in [(raw+b' ', pin, 'expected-tenant'), (raw, pin, 'foreign-tenant')]:
                with patch.object(backup, 'create_target') as create:
                    with self.assertRaises(backup.BackupError):
                        backup.restore_archive(CID, path, manifest, expected_pin, tenant, SOURCE, SOURCE+'_restore', {SOURCE+'_restore'}, [], lambda: None)
                    create.assert_not_called()

    def test_archive_corruption_and_truncation_are_bound_to_manifest(self):
        with tempfile.TemporaryDirectory() as directory:
            d = Path(directory); path=d/'good.dump'; path.write_bytes(b'PGDMP'+b'x'*100); path.chmod(0o600)
            raw,pin=backup.manifest_for(path,'expected-tenant',SOURCE)
            foreign=d/'foreign.dump';foreign.write_bytes(path.read_bytes());foreign.chmod(0o600)
            other,other_pin=backup.manifest_for(foreign,'foreign-tenant',FOREIGN)
            checks,truncated=backup.negative_archive_checks(d,path,raw,pin,'expected-tenant',SOURCE,foreign,other,other_pin)
            self.assertTrue(all(checks.values()));self.assertEqual(truncated.stat().st_size,52)

    def test_archive_symlink_and_public_mode_refused(self):
        with tempfile.TemporaryDirectory() as directory:
            path=Path(directory)/'good.dump';path.write_bytes(b'PGDMPdata');path.chmod(0o644)
            with self.assertRaises(backup.BackupError):backup.archive_facts(path)
            path.chmod(0o600);link=Path(directory)/'link';link.symlink_to(path)
            with self.assertRaises(backup.BackupError):backup.archive_facts(link)

    def test_existing_target_creation_failure_is_not_cleanup_owned(self):
        created=[]
        with patch.object(backup,'database_action',return_value=subprocess.CompletedProcess([],1,stderr=b'exists')):
            with self.assertRaises(backup.BackupError):backup.create_target(CID,SOURCE+'_restore',{SOURCE+'_restore'},created,lambda:None)
        self.assertEqual(created,[])

    def test_unapproved_target_never_mutates(self):
        with patch.object(backup,'database_action') as action:
            with self.assertRaises(backup.BackupError):backup.create_target(CID,'customer',{SOURCE+'_restore'},[],lambda:None)
            action.assert_not_called()

    def test_restore_failure_propagates_and_retains_owned_target(self):
        with tempfile.TemporaryDirectory() as directory:
            path=Path(directory)/'good.dump';path.write_bytes(b'PGDMPdata');path.chmod(0o600)
            raw,pin=backup.manifest_for(path,'expected-tenant',SOURCE);created=[]
            results=[subprocess.CompletedProcess([],0,stderr=b''),subprocess.CompletedProcess([],1,stderr=b'bad archive')]
            with patch.object(backup,'database_action',side_effect=results):
                with self.assertRaisesRegex(backup.BackupError,'trusted archive restore failed'):
                    backup.restore_archive(CID,path,raw,pin,'expected-tenant',SOURCE,SOURCE+'_restore',{SOURCE+'_restore'},created,lambda:None)
            self.assertEqual(created,[SOURCE+'_restore'])

    def test_marker_dead_child_does_not_authorize_mutation(self):
        process=unittest.mock.Mock();process.poll.return_value=0
        with tempfile.TemporaryDirectory() as directory:
            marker=Path(directory)/'current.json';marker.write_text('{}')
            with self.assertRaises(backup.BackupError):backup.wait_marker(process,Path(directory),'current.json',time.monotonic()+1)
            self.assertEqual(backup.wait_marker(process,Path(directory),'current.json',time.monotonic()+1,terminal=True),{})

    def test_marker_symlink_refused(self):
        with tempfile.TemporaryDirectory() as directory:
            path=Path(directory)/'target';path.write_text('{}');link=Path(directory)/'marker';link.symlink_to(path)
            with self.assertRaises(backup.BackupError):backup.read_marker(link)

    def test_failure_before_handshake_keeps_nonzero_result(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(backup,'validate_fixture',side_effect=backup.BackupError('synthetic refusal')):
            result=backup.run_backup(CID,Path(directory)/'out',{'AUDITPROOF_TEST_DATABASE_URL':URL})
            self.assertEqual(result['status'],'FAIL');self.assertEqual(result['error'],'synthetic refusal')

    def run_mocked_acceptance(self, code, cleanup=True):
        class Process:
            returncode = None
            stdout = io.StringIO('')
            pid = 99999999
            def poll(self): return self.returncode
            def wait(self, timeout=None): self.returncode = code; return code
        def dump(cid, source, path, guard):
            path.write_bytes(b'PGDMP'+b'x'*100); path.chmod(0o600)
        def action(cid, args, guard, source=None):
            bad = args[0] == 'pg_restore' and '--single-transaction' not in args
            return subprocess.CompletedProcess([], 1 if bad else 0, stderr=b'could not read from input file' if bad else b'')
        with tempfile.TemporaryDirectory() as outer:
            out = Path(outer)/'output'
            process = Process()
            pump = unittest.mock.Mock(); pump.is_alive.return_value = False
            from contextlib import ExitStack
            with ExitStack() as stack:
                stack.enter_context(patch.object(backup,'validate_fixture',return_value={'postgres_major':18}))
                stack.enter_context(patch.object(backup.shutil,'which',return_value='/synthetic/go'))
                stack.enter_context(patch.object(backup.subprocess,'Popen',return_value=process))
                stack.enter_context(patch.object(backup.threading,'Thread',return_value=pump))
                stack.enter_context(patch.object(backup,'stop_test'))
                stack.enter_context(patch.object(backup,'wait_marker',side_effect=[early(),current(),{'snapshot_cohort_lost_count':0}]))
                stack.enter_context(patch.object(backup,'dump_archive',side_effect=dump))
                stack.enter_context(patch.object(backup,'database_action',side_effect=action))
                if not cleanup:
                    private = Path(outer)/'private';private.mkdir(mode=0o700)
                    context = unittest.mock.MagicMock()
                    context.__enter__.return_value = str(private)
                    stack.enter_context(patch.object(backup.tempfile,'TemporaryDirectory',return_value=context))
                return backup.run_backup(CID,out,{'AUDITPROOF_TEST_DATABASE_URL':URL})

    def test_verified_marker_cannot_hide_failed_go_process(self):
        result = self.run_mocked_acceptance(1)
        self.assertEqual(result['status'],'FAIL')
        self.assertEqual(result['go_exit'],1)
        self.assertTrue(result['private_archives_removed'])
        self.assertEqual(len(result['target_cleanup']),4)

    def test_verified_go_success_and_actual_archive_cleanup_required(self):
        result = self.run_mocked_acceptance(0)
        self.assertEqual(result['status'],'PASS')
        self.assertEqual(result['go_exit'],0)
        self.assertTrue(result['private_archives_removed'])
        failed = self.run_mocked_acceptance(0,cleanup=False)
        self.assertEqual(failed['status'],'FAIL')
        self.assertFalse(failed['private_archives_removed'])
        self.assertEqual(failed['error'],'private archive cleanup failed')

    def test_nonempty_output_is_preserved(self):
        with tempfile.TemporaryDirectory() as directory:
            file=Path(directory)/'prior';file.write_text('keep')
            with self.assertRaises(backup.BackupError):backup.run_backup(CID,directory,{})
            self.assertEqual(file.read_text(),'keep')


if __name__ == '__main__':
    unittest.main()
