import json
import unittest
from unittest.mock import patch
import verify_performance_calibration as perf

CID='a'*64
URL='postgres://postgres:synthetic@127.0.0.1:35432/postgres?sslmode=disable'

def fixture():
 return {'Id':CID,'State':{'Running':True},'Config':{'Labels':{'auditproof.fixture':'phase64b'},'Env':['PG_MAJOR=18']},'HostConfig':{'PortBindings':{'5432/tcp':[{'HostIp':'127.0.0.1','HostPort':'35432'}]}},'NetworkSettings':{'Ports':{'5432/tcp':[{'HostIp':'127.0.0.1','HostPort':'35432'}]}},'Mounts':[{'Type':'volume','Name':'owned','Destination':'/var/lib/postgresql'}]}

class PerformanceSafety(unittest.TestCase):
 def test_bad_endpoints_never_inspect(self):
  for url in [URL.replace('127.0.0.1','example.com'),URL+'&host=',URL+'&sslmode=disable',URL.replace('/postgres?','/business?'),URL.replace('sslmode=disable','sslmode=require')]:
   with self.subTest(url=url),patch.object(perf,'inspect') as inspect:
    with self.assertRaises(ValueError):perf.guard(CID,url)
    inspect.assert_not_called()
 def test_exact_owned_fixture_accepted(self):
  with patch.object(perf,'inspect',side_effect=[[fixture()],[{'Labels':{'auditproof.fixture':'phase64b'}}]]):self.assertEqual(perf.guard(CID,URL)['Id'],CID)
 def test_foreign_label_version_binding_and_mount_rejected(self):
  for change in ['label','version','binding','mount']:
   x=fixture()
   if change=='label':x['Config']['Labels']['auditproof.fixture']='other'
   if change=='version':x['Config']['Env']=['PG_MAJOR=19']
   if change=='binding':x['NetworkSettings']['Ports']={}
   if change=='mount':x['Mounts'][0]['Type']='bind'
   with self.subTest(change=change),patch.object(perf,'inspect',return_value=[x]):
    with self.assertRaises(ValueError):perf.guard(CID,URL)
 def test_unowned_volume_rejected(self):
  with patch.object(perf,'inspect',side_effect=[[fixture()],[{'Labels':{'auditproof.fixture':'other'}}]]):
   with self.assertRaises(ValueError):perf.guard(CID,URL)
 def test_duration_rejected_before_fixture_or_output(self):
  with patch.object(perf,'guard') as guard:
   for duration in [0,3601]:
    with self.assertRaises(ValueError):perf.run(CID,'unused-never-created',duration)
   guard.assert_not_called()

if __name__=='__main__':unittest.main()
