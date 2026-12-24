import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import verify_performance_calibration as perf

CID='a'*64
URL='postgres://postgres:synthetic@127.0.0.1:35432/postgres?sslmode=disable'

def fixture():
 return {'Id':CID,'State':{'Running':True},'Config':{'Labels':{'auditproof.fixture':'phase64b'},'Env':['PG_MAJOR=18']},'HostConfig':{'NanoCpus':1000000000,'Memory':768*1024*1024,'PortBindings':{'5432/tcp':[{'HostIp':'127.0.0.1','HostPort':'35432'}]}},'NetworkSettings':{'Ports':{'5432/tcp':[{'HostIp':'127.0.0.1','HostPort':'35432'}]}},'Mounts':[{'Type':'volume','Name':'owned','Destination':'/var/lib/postgresql'}]}

class PerformanceSafety(unittest.TestCase):
 def test_bad_endpoints_never_inspect(self):
  for url in [URL.replace('127.0.0.1','example.com'),URL+'&host=',URL+'&sslmode=disable',URL.replace('/postgres?','/business?'),URL.replace('sslmode=disable','sslmode=require')]:
   with self.subTest(url=url),patch.object(perf,'inspect') as inspect:
    with self.assertRaises(ValueError):perf.guard(CID,url)
    inspect.assert_not_called()
 def test_exact_owned_fixture_accepted(self):
  with patch.object(perf,'inspect',side_effect=[[fixture()],[{'Labels':{'auditproof.fixture':'phase64b'}}]]):self.assertEqual(perf.guard(CID,URL)['Id'],CID)
 def test_random_port_request_requires_exact_resolved_localhost_binding(self):
  x=fixture();x['HostConfig']['PortBindings']['5432/tcp'][0]['HostPort']=''
  with patch.object(perf,'inspect',side_effect=[[x],[{'Labels':{'auditproof.fixture':'phase64b'}}]]):self.assertEqual(perf.guard(CID,URL)['Id'],CID)
  x['NetworkSettings']['Ports']['5432/tcp'][0]['HostIp']='0.0.0.0'
  with patch.object(perf,'inspect',return_value=[x]):
   with self.assertRaises(ValueError):perf.guard(CID,URL)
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
 def test_resource_allocation_must_match_approval(self):
  for key,value in [('NanoCpus',2000000000),('Memory',2*1024*1024*1024)]:
   x=fixture();x['HostConfig'][key]=value
   with patch.object(perf,'inspect',return_value=[x]):
    with self.assertRaises(ValueError):perf.guard(CID,URL)
 def test_partial_progress_is_unavailable_not_a_failed_workload(self):
  with tempfile.TemporaryDirectory() as temp:
   path=Path(temp)/'progress.json'
   self.assertIsNone(perf.read_progress(path))
   for invalid in ['{"accepted":','[]','not json']:
    path.write_text(invalid);self.assertIsNone(perf.read_progress(path))
   perf.atomic_json(path,{'accepted':2})
   self.assertEqual(perf.read_progress(path),{'accepted':2})
   self.assertFalse(path.with_name('progress.json.tmp').exists())
 def test_resource_stop_conditions(self):
  perf.enforce_sample_limits({'combined_go_rss_bytes':512*1024*1024,'postgres_data_bytes':2*1024*1024*1024,'thermal_speed_limit_percent':80})
  for sample in [{'combined_go_rss_bytes':512*1024*1024+1},{'postgres_data_bytes':2*1024*1024*1024+1},{'thermal_warning_detected':True},{'thermal_speed_limit_percent':79}]:
   with self.subTest(sample=sample),self.assertRaises(ValueError):perf.enforce_sample_limits(sample)

if __name__=='__main__':unittest.main()
