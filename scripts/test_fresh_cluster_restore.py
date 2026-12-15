"""No-service guards for the approved two-cluster recovery lane."""
import copy
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import verify_fresh_cluster_restore as f

CID='a'*64
URL='postgres://postgres:synthetic@127.0.0.1:55432/postgres?sslmode=disable'

def fixture(source):
    mounts=[{'Type':'volume','Destination':'/var/lib/postgresql','RW':True,'Name':'owned-data'}]
    if source: mounts.append({'Type':'volume','Destination':'/archive','RW':True,'Name':'owned-archive'})
    bindings={'5432/tcp':[{'HostIp':'127.0.0.1','HostPort':'55432'}]}
    return {'Id':CID,'State':{'Running':True},'Config':{'Labels':{'auditproof.fixture':'phase64a'},'Env':['PG_MAJOR=18']},'HostConfig':{'PortBindings':bindings},'NetworkSettings':{'Ports':bindings},'Mounts':mounts}

class FreshGuards(unittest.TestCase):
    def test_exact_fixture_mounts_and_owned_labels(self):
        for source in [False,True]:
            info=fixture(source)
            with patch.object(f,'docker_json',side_effect=[[info]]+[[{'Labels':{'auditproof.fixture':'phase64a'}}]]*len(info['Mounts'])):
                self.assertEqual(f.validate_fixture(CID,URL,source)['postgres_major'],18)
    def test_unowned_mount_refused(self):
        with patch.object(f,'docker_json',side_effect=[[fixture(False)],[{'Labels':{}}]]):
            with self.assertRaises(f.BackupError): f.validate_fixture(CID,URL,False)
    def test_wrong_label_port_version_or_mount_refused(self):
        for kind in ['label','port','version','mount']:
            info=fixture(False)
            if kind=='label': info['Config']['Labels']={}
            elif kind=='port': info['HostConfig']['PortBindings']={}
            elif kind=='version': info['Config']['Env']=['PG_MAJOR=19']
            else: info['Mounts'][0]['Destination']='/customer'
            with self.subTest(kind=kind),patch.object(f,'docker_json',return_value=[info]):
                with self.assertRaises(f.BackupError): f.validate_fixture(CID,URL,False)
    def test_unsafe_endpoint_never_inspects(self):
        for url in [URL+'&host=',URL.replace('127.0.0.1','remote'),URL.replace('sslmode=disable','sslmode=require')]:
            with patch.object(f,'docker_json') as inspect:
                with self.assertRaises(f.BackupError): f.validate_fixture(CID,url,False)
                inspect.assert_not_called()
    def test_preexisting_roles_or_databases_refused(self):
        for counts in [['1'],['0','1']]:
            with patch.object(f,'query',side_effect=counts):
                with self.assertRaises(f.BackupError): f.ensure_empty_target(CID,lambda:None)
    def test_bootstrap_only_empty_cluster_accepted(self):
        with patch.object(f,'query',side_effect=['0','0']):f.ensure_empty_target(CID,lambda:None)
    def test_same_container_or_port_refused_before_inspection(self):
        with tempfile.TemporaryDirectory() as d,patch.object(f,'validate_fixture') as inspect:
            with self.assertRaises(f.BackupError):f.run_fresh(CID,CID,Path(d)/'out',{'AUDITPROOF_TEST_DATABASE_URL':URL,'AUDITPROOF_RESTORE64_DATABASE_URL':URL})
            inspect.assert_not_called()
    def test_unauthenticated_output_is_not_allowed(self):
        # Exit1 alone could indicate permission/argument failure, not authentication.
        from subprocess import CompletedProcess
        for code,stderr in [(0,b''),(1,b'permission denied')]:
            with patch.object(f.subprocess,'run',return_value=CompletedProcess([],code,stderr=stderr)):
                with self.assertRaises(f.BackupError):f.crypto_command('/tool',[],True)

    def test_shared_volume_refused_before_go_or_database_mutation(self):
        target_url=URL.replace('55432','55433')
        rows=[{'Mounts':[{'Name':'same-volume'}]}]
        with tempfile.TemporaryDirectory() as d,patch.object(f,'validate_fixture',return_value={}),patch.object(f,'docker_json',return_value=rows),patch.object(f,'ensure_empty_target') as empty,patch.object(f,'restore_globals') as globals_restore,patch.object(f,'database_action') as action,patch.object(f.subprocess,'Popen') as go:
            result=f.run_fresh(CID,'b'*64,Path(d)/'out',{'AUDITPROOF_TEST_DATABASE_URL':URL,'AUDITPROOF_RESTORE64_DATABASE_URL':target_url})
            self.assertEqual(result['status'],'FAIL')
            self.assertIn('disjoint',result['error'])
            empty.assert_not_called();globals_restore.assert_not_called();action.assert_not_called();go.assert_not_called()

if __name__=='__main__': unittest.main()
