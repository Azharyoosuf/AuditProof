import json,os,pathlib,subprocess
r=pathlib.Path.cwd();o=r/'.local/pre41-review';env=dict(os.environ);env.update(json.loads((r/'.local/phase34/tool-environment.json').read_text()));env.update(GOPROXY='off',GOSUMDB='off');go='[USER_HOME]/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.0.darwin-arm64/bin/go'
p=subprocess.run([go,'run',str(o/'role_repro.go')],env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True);(o/'role-reproduction.txt').write_text(p.stdout);print(p.stdout);print('role-reproduction exit',p.returncode)
