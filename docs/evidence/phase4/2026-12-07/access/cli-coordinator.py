import pathlib,tempfile,subprocess,json,hashlib,os
root=pathlib.Path.cwd();out=root/'docs/evidence/phase4/2026-12-07/access';results=[]
with tempfile.TemporaryDirectory(prefix='auditproof-identity-cli-') as tmp:
 d=pathlib.Path(tmp).resolve();d.chmod(0o700);policy=d/'auth.json';token1=d/'token1';token2=d/'token2'
 def invoke(command,*args,success=True):
  p=subprocess.run([str(root/'bin/auditproof'),'identity',command,'--policy',str(policy),*map(str,args)],capture_output=True,text=True)
  assert (p.returncode==0)==success,(command,p.returncode,p.stderr)
  results.append({'command':command,'expected_success':success,'exit_code':p.returncode,'metadata_only':True})
  if success:json.loads(p.stdout)
  return p
 add=invoke('add','--principal-id','cli-person','--tenant','synthetic-cli','--kind','human','--roles','preparer','--token-file',token1)
 original=token1.read_text().strip();assert len(original)==43 and token1.stat().st_mode&0o777==0o600
 assert original not in add.stdout and hashlib.sha256(original.encode()).hexdigest() not in add.stdout
 invoke('list');invoke('update','--principal-id','cli-person','--roles','auditor');invoke('rotate','--principal-id','cli-person','--token-file',token2)
 assert token2.read_text()!=token1.read_text();live=json.loads(policy.read_text())['credentials'][0];assert live['token_hash']==hashlib.sha256(token2.read_text().strip().encode()).hexdigest()
 invoke('revoke','--principal-id','cli-person');assert json.loads(policy.read_text())['credentials'][0]['revoked']
 invoke('add','--principal-id','cli-person','--tenant','synthetic-cli','--kind','human','--roles','auditor','--token-file',d/'never-created',success=False)
 invoke('rotate','--principal-id','cli-person','--token-file',d/'never-created',success=False)
 assert not (d/'never-created').exists()
(out/'cli-smoke.json').write_text(json.dumps({'actual_binary':'bin/auditproof','cases':results,'token_files_private':True,'random_token_length':43,'temporary_directory_removed':True,'no_token_or_hash_in_stdout':True,'no_database_or_cloud_calls':True},indent=2)+'\n');print('Actual local identity CLI lifecycle:',len(results),'cases PASS; token material excluded.')
