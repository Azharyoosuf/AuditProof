import os,json,pathlib,subprocess,time
root=pathlib.Path.cwd(); local=root/'.local/phase35'; fixture=json.loads((local/'fixture.json').read_text()); out=root/'docs/evidence/phase3/2026-12-04/recovery'
env=dict(os.environ);env.update(json.loads((root/'.local/phase34/tool-environment.json').read_text()));env.update(GOPROXY='off',GOSUMDB='off',AUDITPROOF_TEST_DATABASE_URL=fixture['database_url'])
go='[USER_HOME]/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.0.darwin-arm64/bin/go'
markers=local/('restart-'+str(time.time_ns()));markers.mkdir(mode=0o700);env['AUDITPROOF_RECOVERY_RESTART_DIR']=str(markers)
def docker(*args):return subprocess.check_output(['docker',*args],stderr=subprocess.STDOUT,text=True)
info=json.loads(docker('inspect',fixture['container']))[0]
assert info['Config']['Labels'].get('auditproof.fixture')=='phase35' and info['Name']=='/'+fixture['name']
log=(out/'database-restart.txt').open('w'); p=subprocess.Popen([go,'test','-p','1','-race','-count=1','-run','^TestPublicationDatabaseRestart$','-v','./internal/integration'],env=env,stdout=log,stderr=subprocess.STDOUT)
def wait(name):
 deadline=time.monotonic()+120
 while not (markers/name).exists():
  if p.poll() is not None:raise RuntimeError('test ended before '+name)
  if time.monotonic()>deadline:raise RuntimeError('marker timeout '+name)
  time.sleep(.1)
try:
 wait('ready');docker('kill','--signal','KILL',fixture['container']);(markers/'down').write_text('fixture killed\n');wait('down-checked');docker('start',fixture['container'])
 deadline=time.monotonic()+40
 while subprocess.run(['docker','exec',fixture['container'],'pg_isready','-U','postgres'],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL).returncode:
  if time.monotonic()>deadline:raise RuntimeError('restart readiness timeout')
  time.sleep(.2)
 (markers/'restarted').write_text('same fixture restarted\n');code=p.wait(timeout=120)
 print('database-restart exit:',code)
 (out/'database-restart.json').write_text(json.dumps({'command':'go test -p 1 -race -count=1 -run ^TestPublicationDatabaseRestart$ -v ./internal/integration','exit_code':code,'fixture':'approved PostgreSQL 18 cached image; same named volume/localhost port','failure_injection':'docker kill --signal KILL; observed down request; docker start; pg_isready','aws_operations':False},indent=2)+'\n')
finally:
 if p.poll() is None:p.kill();p.wait()
 log.close()
 if not json.loads(docker('inspect',fixture['container']))[0]['State']['Running']:docker('start',fixture['container'])
