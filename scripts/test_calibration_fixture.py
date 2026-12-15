import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import Mock,MagicMock,patch
import run_calibration_fixture as runner

class FixtureApproval(unittest.TestCase):
 def test_no_approval_never_runs_docker(self):
  with patch.object(sys,'argv',['run','--seconds','600','--output','never-created']),patch.object(runner.subprocess,'run') as run:
   with self.assertRaises(SystemExit):runner.main()
   run.assert_not_called()
 def test_uncached_image_not_downloaded_without_approval(self):
  with tempfile.TemporaryDirectory() as tmp,patch.object(sys,'argv',['run','--approved-fixture','--output',str(Path(tmp)/'out')]),patch.object(runner.subprocess,'run',return_value=subprocess.CompletedProcess([],1,'','')) as run:
   with self.assertRaises(RuntimeError):runner.main()
   self.assertEqual(run.call_count,1);self.assertEqual(run.call_args.args[0],['docker','image','inspect','postgres:18'])
 def exercise(self,foreign=False):
  tag='a1b2c3d4e5f6';name='auditproof-calibration-'+tag;volume=name+'-data';cid='c'*64;calls=[]
  def docker(args,**kwargs):
   calls.append(args)
   if args[1:3]==['inspect',cid]:output=json.dumps([{'Config':{'Labels':{'auditproof.fixture':'other' if foreign else 'phase64b'}},'Name':'/'+name,'Mounts':[{'Name':volume}]}])
   elif args[1:3]==['volume','inspect']:output=json.dumps([{'Labels':{'auditproof.fixture':'phase64b'}}])
   elif args[1]=='run':output=cid
   else:output=''
   return subprocess.CompletedProcess(args,0,output,'')
  with tempfile.TemporaryDirectory() as tmp:
   out=Path(tmp)/'out';child=Mock();child.wait.return_value=0;child.poll.return_value=0
   sock=MagicMock();sock.__enter__.return_value.getsockname.return_value=('127.0.0.1',34567)
   with patch.object(sys,'argv',['run','--approved-fixture','--seconds','2','--output',str(out)]),patch.object(runner.secrets,'token_hex',return_value=tag),patch.object(runner.socket,'socket',return_value=sock),patch.object(runner.subprocess,'run',side_effect=docker),patch.object(runner.subprocess,'Popen',return_value=child):code=runner.main()
   report=json.loads((out/'fixture-result.json').read_text())
  return code,report,calls
 def test_only_owned_fixture_removed(self):
  code,report,calls=self.exercise();self.assertEqual(code,0);self.assertTrue(report['owned_container_removed']);self.assertTrue(report['owned_volume_removed']);self.assertFalse(any('prune' in c for c in calls))
 def test_foreign_cleanup_identity_never_removed(self):
  code,report,calls=self.exercise(True);self.assertEqual(code,1);self.assertIn('cleanup_error',report);self.assertFalse(any(c[1] in ['rm'] or c[1:3]==['volume','rm'] for c in calls))

if __name__=='__main__':unittest.main()
