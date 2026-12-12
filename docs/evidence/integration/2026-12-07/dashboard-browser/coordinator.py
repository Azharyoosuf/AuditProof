import os,pathlib,json,subprocess,time
r=pathlib.Path.cwd();out=r/'docs/evidence/integration/2026-12-07/dashboard-browser';env=dict(os.environ);env.update(json.loads((r/'.local/phase34/tool-environment.json').read_text()));env.update(GOPROXY='off',GOSUMDB='off',AUDITPROOF_TEST_DATABASE_URL=json.loads((r/'.local/interaction/fixture.json').read_text())['database_url']);go='[USER_HOME]/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.0.darwin-arm64/bin/go';markers=r/'.local/interaction'/('browser-'+str(time.time_ns()));markers.mkdir(mode=0o700);env['AUDITPROOF_BROWSER_HARNESS_DIR']=str(markers)
with (out/'browser-go.txt').open('w') as log:
 p=subprocess.Popen([go,'test','-race','-count=1','-run','^TestDashboardBrowser$','-v','./internal/integration'],env=env,stdout=log,stderr=subprocess.STDOUT)
 try:
  deadline=time.monotonic()+100
  while not (markers/'ready.json').exists():
   if p.poll() is not None:raise RuntimeError('browser Go harness ended early')
   if time.monotonic()>deadline:raise RuntimeError('browser Go readiness timeout')
   time.sleep(.1)
  with (out/'browser-driver.txt').open('w') as driver:browser=subprocess.run(['node','.local/interaction/dashboard-browser.mjs',str(markers)],stdout=driver,stderr=subprocess.STDOUT,timeout=110)
  code=p.wait(timeout=30);print('actual browser driver:',browser.returncode,'Go sideeffect oracle:',code)
  if browser.returncode or code:raise RuntimeError('browser verification failed; logs preserved')
 finally:
  (markers/'done').write_text('coordinator finished\n')
  if p.poll() is None:
   try:p.wait(timeout=15)
   except subprocess.TimeoutExpired:p.kill();p.wait()
