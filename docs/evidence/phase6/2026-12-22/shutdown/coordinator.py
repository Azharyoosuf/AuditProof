import os,json,subprocess,time,secrets,socket,pathlib,hashlib,signal
root=pathlib.Path('[WORKSPACE]');os.chdir(root)
out=root/'.local/phase64a-20261222/run3';out.mkdir(mode=0o700,exist_ok=False)
report={'scope':'owned PG18 and process SIGTERM/restart only','started':time.time(),'checks':[]};cid=None;created=False
started_mono=time.monotonic();deadline=started_mono+540;cleanup_deadline=started_mono+600
runid=secrets.token_hex(8);name='ap64a-shutdown-'+runid;vol=name+'-data'
def docker(args,check=True):
 remaining=deadline-time.monotonic()
 if remaining<=0:raise RuntimeError('global fixture deadline')
 r=subprocess.run(['docker',*args],capture_output=True,text=True,timeout=min(20,remaining))
 if check and r.returncode:raise RuntimeError('Docker command failed: '+args[0])
 return r
def inventory():return {'containers':sorted(docker(['ps','-aq','--no-trunc']).stdout.split()),'volumes':sorted(docker(['volume','ls','-q']).stdout.split())}
def save(): (out/'coordinator.json').write_text(json.dumps(report,indent=2)+'\n')
def command(label,args,env,limit):
 start=time.monotonic()
 with (out/(label+'.log')).open('w') as log:
  p=subprocess.Popen(args,env=env,stdout=log,stderr=subprocess.STDOUT,start_new_session=True,cwd=root/'internal/integration' if label=='shutdown-acceptance' else root)
  try:
   while p.poll() is None:
    if time.monotonic()-start>limit or time.monotonic()>deadline:raise RuntimeError('bounded deadline exceeded')
    time.sleep(.25)
  finally:
   if p.poll() is None:
    os.killpg(p.pid,signal.SIGTERM)
    try:p.wait(timeout=12)
    except subprocess.TimeoutExpired:os.killpg(p.pid,signal.SIGKILL);p.wait()
 report['checks'].append({'command':label,'exit':p.returncode,'seconds':time.monotonic()-start});save()
 if p.returncode:raise RuntimeError(label+' failed')
try:
 report['baseline']=inventory();im=json.loads(docker(['image','inspect','postgres:18']).stdout)[0]
 assert 'PG_MAJOR=18' in im['Config']['Env'];report['image_id']=im['Id']
 env=dict(os.environ,PATH=str(root/'.local/toolchains/go1.26.12/bin')+':'+os.environ['PATH'],GOTOOLCHAIN='local',GOPROXY='off',GOSUMDB='off',GOMAXPROCS='1',GOFLAGS='-p=1')
 paths=subprocess.run(['git','ls-files','-co','--exclude-standard','-z'],capture_output=True,check=True).stdout.decode().split('\0')
 report['source']={f:hashlib.sha256(pathlib.Path(f).read_bytes()).hexdigest() for f in sorted(set(paths)) if f and pathlib.Path(f).is_file() and (f.endswith('.go') or f in ('go.mod','go.sum') or f.startswith('web/'))}
 report['go_version']=subprocess.run(['go','version'],env=env,capture_output=True,text=True,check=True).stdout.strip()
 command('build',['go','test','-c','-race','-o',str(out/'integration.test'),'./internal/integration'],env,180)
 report['owned_container_name']=name;report['owned_volume_name']=vol;report['run_label']=runid;save();created=True
 docker(['volume','create','--label','auditproof.fixture=phase64a-shutdown','--label','auditproof.run='+runid,vol]);created=True
 with socket.socket() as s:s.bind(('127.0.0.1',0));port=s.getsockname()[1]
 password=secrets.token_urlsafe(24)
 cid=docker(['run','-d','--pull=never','--name',name,'--label','auditproof.fixture=phase64a-shutdown','--label','auditproof.run='+runid,'--cpus','1','--memory','768m','-p',f'127.0.0.1:{port}:5432','-v',vol+':/var/lib/postgresql','-e','POSTGRES_PASSWORD='+password,im['Id']]).stdout.strip()
 actual=json.loads(docker(['inspect',cid]).stdout)[0];assert actual['Config']['Labels']['auditproof.run']==runid
 for _ in range(100):
  if docker(['exec',cid,'pg_isready','-h','127.0.0.1','-U','postgres'],False).returncode==0:break
  time.sleep(.2)
 else:raise RuntimeError('PG readiness deadline')
 settings=docker(['exec',cid,'psql','-U','postgres','-At','-c','SHOW server_version; SHOW fsync; SHOW synchronous_commit; SHOW full_page_writes;']).stdout.splitlines();assert len(settings)==4 and settings[0].startswith('18.') and settings[1:]==['on']*3
 report['settings']=settings;env['AUDITPROOF_TEST_DATABASE_URL']=f'postgres://postgres:{password}@127.0.0.1:{port}/postgres?sslmode=disable'
 command('shutdown-acceptance',[str(out/'integration.test'),'-test.v','-test.count=1','-test.timeout=240s','-test.run','^TestDeploymentInFlightShutdownPostgres$'],env,250)
 report['outcome']='PASS'
except Exception as e:report['outcome']='FAIL';report['error']=str(e)
finally:
 deadline=cleanup_deadline
 if cid or name:
  target=cid or name
  info=docker(['inspect',target],False)
  if info.returncode==0 and json.loads(info.stdout)[0]['Config']['Labels'].get('auditproof.run')==runid:
   report['container_removed']=docker(['rm','-f',target],False).returncode==0
 if created:
  info=docker(['volume','inspect',vol],False)
  if info.returncode==0 and json.loads(info.stdout)[0]['Labels'].get('auditproof.run')==runid:report['volume_removed']=docker(['volume','rm',vol],False).returncode==0
 report['after']=inventory();report['baseline_preserved']=report.get('baseline')==report['after'];report['elapsed_seconds']=time.time()-report['started'];save()
 print(json.dumps({k:v for k,v in report.items() if k not in ('source','baseline','after')},indent=2))
 if report.get('outcome')!='PASS' or not report.get('baseline_preserved') or not report.get('container_removed') or not report.get('volume_removed'):raise SystemExit(1)
