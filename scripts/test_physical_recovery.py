"""No-service safety tests for the separately authorized PITR coordinator."""
import unittest
from unittest.mock import patch
from verify_backup_restore import BackupError
import verify_physical_recovery as p


class PhysicalSafety(unittest.TestCase):
    def test_marker_requires_exact_generated_database(self):
        for value in ['', 'postgres', 'ap_recovery_abc', 'ap_recovery_'+'a'*20+';DROP', '../postgres']:
            with self.subTest(value=value), self.assertRaises(BackupError):
                p.validate_marker({'source_db':value})

    def test_marker_binds_source_and_fixed_restore_point(self):
        name='ap_recovery_'+'a'*20
        self.assertEqual(p.validate_marker({'source_db':name}),name)
        for marker in [{'source_db':name,'restore_point':'attacker'}, {'source_db':'ap_recovery_'+'b'*20}]:
            with self.assertRaises(BackupError):p.validate_marker(marker,name)

    def test_bad_lsn_never_queries_docker(self):
        with patch.object(p,'docker') as docker:
            for lsn in ['bad', "1/2';DROP", '../wal']:
                with self.assertRaises(BackupError):p.archive_switch('fixture',lsn)
            docker.assert_not_called()

    def test_unlabelled_container_never_mutates(self):
        with patch.object(p,'docker') as docker:
            with self.assertRaises(BackupError):p.owned({'Config':{'Labels':{},'Env':['PG_MAJOR=18']}})
            docker.assert_not_called()

    def test_nonvolume_mount_rejected(self):
        x={'Config':{'Labels':{'auditproof.fixture':'phase64a'},'Env':['PG_MAJOR=18']},'Mounts':[{'Type':'bind'}]}
        with patch.object(p,'docker') as docker:
            with self.assertRaises(BackupError):p.owned(x)
            docker.assert_not_called()

    def test_changed_target_never_removed(self):
        target=object.__new__(p.Target);target.cid='c';target.name='expected';target.volume='v';target.image='image';target.port='1234'
        x={'Name':'/changed','Image':'image','Mounts':[{'Name':'v'}]}
        with patch.object(p,'inspect',return_value=x),patch.object(p,'owned'),patch.object(p,'docker') as docker:
            with self.assertRaises(BackupError):target.reset('/private')
            docker.assert_not_called()

    def test_unsafe_database_never_queries(self):
        with patch.object(p,'docker') as docker:
            with self.assertRaises(BackupError):p.sql('fixture','SELECT 1','postgres;DROP')
            docker.assert_not_called()

    def test_bounds_rejected_before_inspection(self):
        with patch.object(p,'validate_fixture') as guard:
            for timeout in [0,601]:
                with self.assertRaises(BackupError):p.run_physical('source','target','unused',{},timeout)
            with self.assertRaises(BackupError):p.run_physical('same','same','unused',{})
            guard.assert_not_called()

    def test_same_port_rejected_before_inspection(self):
        with patch.object(p,'inspect') as inspect:
            with self.assertRaises(BackupError):
                p.assert_distinct_clusters('source','target','postgres://localhost:1234/postgres','postgres://localhost:1234/postgres')
            inspect.assert_not_called()

    def test_shared_volume_rejected_before_mutation(self):
        row={'Mounts':[{'Name':'shared'}]}
        with patch.object(p,'inspect',return_value=row),patch.object(p,'owned'),patch.object(p,'docker') as docker:
            with self.assertRaises(BackupError):
                p.assert_distinct_clusters('source','target','postgres://localhost:1234/postgres','postgres://localhost:4321/postgres')
            docker.assert_not_called()

    def test_invalid_wal_reset_rejected_before_inspection(self):
        target=object.__new__(p.Target)
        with patch.object(p,'inspect') as inspect:
            for mode,name in [('missing','../bad'),('corrupt',None),('invalid',None)]:
                with self.assertRaises(BackupError):target.reset('/private',mode,name)
            inspect.assert_not_called()

    def test_unremoved_private_archives_cannot_pass(self):
        from unittest.mock import Mock
        private=Mock();private.exists.return_value=True
        result={'status':'PASS'}
        p.finish_capture(result,None,{},private)
        self.assertEqual(result['status'],'FAIL')
        self.assertFalse(result['private_archives_removed'])

    def test_incomplete_log_capture_cannot_pass(self):
        from unittest.mock import Mock
        for alive,stats in [(True,{}),(False,{'failed':True})]:
            pump=Mock();pump.is_alive.return_value=alive
            result={'status':'PASS'}
            p.finish_capture(result,pump,stats,None)
            self.assertEqual(result['status'],'FAIL')
            pump.join.assert_called_once_with(timeout=5)

    def test_first_ordinary_log_line_is_captured(self):
        import io
        stats=p.log_state();output=io.StringIO()
        p.capture_log(io.StringIO('=== RUN TestPhysicalRecoveryAcceptance\n'),output,'postgres://postgres:synthetic@127.0.0.1:1234/postgres',stats)
        self.assertEqual(output.getvalue(),'=== RUN TestPhysicalRecoveryAcceptance\n')
        self.assertFalse(stats.get('failed',False))
        self.assertEqual(stats,{'redacted_lines':0,'oversized_lines':0})

    def test_capture_failure_preserves_primary_error(self):
        from unittest.mock import Mock
        pump=Mock();pump.is_alive.return_value=False
        result={'status':'FAIL','error':'target failed before cleanup'}
        p.finish_capture(result,pump,{'failed':True},None)
        self.assertEqual(result['error'],'target failed before cleanup')
        self.assertEqual(result['cleanup_errors'],['test log capture did not finish'])


if __name__=='__main__':unittest.main()
