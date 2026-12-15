"""No-service behavior checks for capped, separately approved storage fixtures."""
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch
import verify_storage_failure as s

CID='a'*64
SUCCESS=b'ENOSPC_RECOVERED\nEACCES_RECOVERED\n'


class StorageSafety(unittest.TestCase):
    def invoke(self, helper='pass', restart=0, remaining=False, label='phase64a', remove=0, cleanup='normal'):
        calls=[]
        def command(args,**kwargs):
            calls.append(args)
            action=args[1]
            if action=='inspect':
                if args[2]==CID:return subprocess.CompletedProcess(args,0,json.dumps([{'Image':'sha256:cached'}]).encode(),b'')
                if cleanup=='timeout':raise subprocess.TimeoutExpired(args,45)
                if not remaining:return subprocess.CompletedProcess(args,1,b'',b'absent')
                return subprocess.CompletedProcess(args,0,json.dumps([{'Id':'owned-helper','Config':{'Labels':{'auditproof.fixture':label}}}]).encode(),b'')
            if action=='run':
                if helper=='timeout':raise subprocess.TimeoutExpired(args,45)
                return subprocess.CompletedProcess(args,0 if helper in ('pass','wrong-output') else 1,SUCCESS if helper=='pass' else b'unrelated failure',b'')
            if action=='start':
                if restart=='timeout':raise subprocess.TimeoutExpired(args,45)
                return subprocess.CompletedProcess(args,restart,b'',b'')
            if action=='rm':return subprocess.CompletedProcess(args,remove,b'',b'')
            return subprocess.CompletedProcess(args,0,b'',b'')
        with tempfile.TemporaryDirectory() as tmp,patch.object(s,'validate_fixture'),patch.object(s.subprocess,'run',side_effect=command):
            result=s.run(CID,Path(tmp)/'output')
            self.assertEqual(json.loads((Path(tmp)/'output/result.json').read_text()),result)
        return result,calls

    def test_guard_failure_does_not_stop_or_mutate(self):
        with tempfile.TemporaryDirectory() as tmp,patch.object(s,'validate_fixture',side_effect=RuntimeError('not approved')),patch.object(s.subprocess,'run') as command:
            with self.assertRaises(RuntimeError):s.run(CID,Path(tmp)/'output')
            command.assert_not_called()

    def test_exact_oracles_and_successful_restart_pass(self):
        result,calls=self.invoke()
        self.assertEqual(result['status'],'PASS')
        self.assertTrue(result['enospc_observed'] and result['eacces_observed'] and result['target_restarted'])
        helper=next(x for x in calls if x[1]=='run')
        self.assertIn('/fault:rw,size=4m',helper)
        self.assertIn('none',helper)
        self.assertFalse(any(x[1]=='rm' for x in calls))

    def test_helper_errors_and_wrong_output_fail_but_restart(self):
        for mode in ['failure','wrong-output','timeout']:
            with self.subTest(mode=mode):
                result,calls=self.invoke(helper=mode)
                self.assertEqual(result['status'],'FAIL')
                self.assertTrue(result['target_restarted'])
                self.assertEqual([x for x in calls if x[1]=='start'],[['docker','start',CID]])

    def test_restart_failure_cannot_pass(self):
        result,_=self.invoke(restart=1)
        self.assertEqual(result['status'],'FAIL')
        self.assertFalse(result['target_restarted'])

    def test_timed_out_owned_helper_is_removed_before_restart(self):
        result,calls=self.invoke(helper='timeout',remaining=True)
        rm=['docker','rm','-f','owned-helper']
        self.assertIn(rm,calls)
        self.assertLess(calls.index(rm),calls.index(['docker','start',CID]))
        self.assertEqual(result['status'],'FAIL')

    def test_unlabelled_helper_is_never_removed(self):
        result,calls=self.invoke(remaining=True,label='other-project')
        self.assertEqual(result['status'],'FAIL')
        self.assertFalse(any(x[1]=='rm' for x in calls))
        self.assertTrue(result['target_restarted'])

    def test_helper_removal_failure_cannot_pass(self):
        result,_=self.invoke(remaining=True,remove=1)
        self.assertEqual(result['status'],'FAIL')
        self.assertTrue(result['target_restarted'])

    def test_cleanup_inspection_timeout_still_restarts_and_records_failure(self):
        result,calls=self.invoke(cleanup='timeout')
        self.assertEqual(result['status'],'FAIL')
        self.assertEqual(result['error'],'owned helper cleanup unavailable')
        self.assertTrue(result['target_restarted'])
        self.assertEqual([x for x in calls if x[1]=='start'],[['docker','start',CID]])
        self.assertFalse(any(x[1]=='rm' for x in calls))

    def test_restart_timeout_records_failure(self):
        result,calls=self.invoke(restart='timeout')
        self.assertEqual(result['status'],'FAIL')
        self.assertFalse(result['target_restarted'])
        self.assertEqual([x for x in calls if x[1]=='start'],[['docker','start',CID]])


if __name__=='__main__':unittest.main()
