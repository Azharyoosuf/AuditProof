import json,os,pathlib,subprocess
r=pathlib.Path.cwd();out=r/'.local/pre41-review';env=dict(os.environ);env.update(json.loads((r/'.local/phase34/tool-environment.json').read_text()));env.update(GOPROXY='off',GOSUMDB='off');go='[USER_HOME]/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.0.darwin-arm64/bin/go'
subprocess.run([go,'build','-o',str(out/'core-repro'),str(out/'core_repro.go')],env=env,check=True)
try:
 p=subprocess.run([str(out/'core-repro')],capture_output=True,text=True,timeout=2);result={'timed_out':False,'stdout':p.stdout,'exit_code':p.returncode}
except subprocess.TimeoutExpired as e:result={'timed_out':True,'timeout_seconds':2,'stdout':e.stdout.decode() if isinstance(e.stdout,bytes) else e.stdout,'child_killed_by_subprocess_timeout':True}
(out/'core-reproduction.json').write_text(json.dumps(result,indent=2)+'\n');print(json.dumps(result))
