#!/usr/bin/env python3
"""Operator-approved WSL/Linux/macOS synthetic calibration with owned cleanup."""
import argparse
import json
import os
import platform
from pathlib import Path
import secrets
import signal
import socket
import subprocess
import time


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--approved-fixture',action='store_true')
    p.add_argument('--allow-image-pull',action='store_true')
    p.add_argument('--seconds',type=int,default=600)
    p.add_argument('--output',required=True,type=Path)
    a=p.parse_args()
    if not a.approved_fixture or not 2<=a.seconds<=3600:
        p.error('explicit fixture approval and duration2..3600 required')
    output=a.output.resolve();output.mkdir(parents=True,exist_ok=False)
    env=dict(os.environ,GOTOOLCHAIN='local',GOMAXPROCS='1',GOFLAGS='-p=1',GOPROXY='off',GOSUMDB='off')
    def docker(args,check=True):
        r=subprocess.run(['docker',*args],capture_output=True,text=True,timeout=120)
        if check and r.returncode:raise RuntimeError('bounded Docker operation failed')
        return r
    image='postgres:18'
    if docker(['image','inspect',image],False).returncode:
        if not a.allow_image_pull:raise RuntimeError('cached postgres18 required; image download needs explicit approval')
        docker(['pull',image])
    tag=secrets.token_hex(6);name='auditproof-calibration-'+tag;volume=name+'-data';cid=None;created_volume=False;child=None
    report={'status':'FAIL','seconds':a.seconds,'owned_container_name':name,'owned_volume_name':volume,'selected_image':image,'limits':['1event/s singletenant only; notB1/B4 or independentAWS acceptance.']}
    try:
        docker(['volume','create','--label','auditproof.fixture=phase64b',volume]);created_volume=True
        with socket.socket() as sock:sock.bind(('127.0.0.1',0));port=sock.getsockname()[1]
        password=secrets.token_urlsafe(24)
        cid=docker(['run','-d','--pull=never','--label','auditproof.fixture=phase64b','--name',name,'--cpus','1','--memory','768m','-p',f'127.0.0.1:{port}:5432','-v',volume+':/var/lib/postgresql','-e','POSTGRES_PASSWORD='+password,image]).stdout.strip()
        for _ in range(100):
            if not docker(['exec',cid,'pg_isready','-U','postgres'],False).returncode:break
            time.sleep(.2)
        else:raise RuntimeError('owned fixture did not become ready')
        env['AUDITPROOF_TEST_DATABASE_URL']=f'postgres://postgres:{password}@127.0.0.1:{port}/postgres?sslmode=disable'
        compiler=subprocess.run(['go','version'],env=env,capture_output=True,text=True,timeout=10)
        report['software']={'go':compiler.stdout.strip(),'postgresql':docker(['exec',cid,'postgres','--version']).stdout.strip(),'host_os':platform.system(),'machine':platform.machine(),'python':platform.python_version()}
        command=['python3',str(Path(__file__).with_name('verify_performance_calibration.py')),'--container-id',cid,'--seconds',str(a.seconds),'--output',str(output/'measurement')]
        with (output/'launch.txt').open('w') as log:
            child=subprocess.Popen(command,env=env,stdout=log,stderr=subprocess.STDOUT,start_new_session=True)
            report['coordinator_exit']=child.wait(timeout=a.seconds+300)
            report['status']='PASS_CALIBRATION_ONLY' if report['coordinator_exit']==0 else 'FAIL'
    except (RuntimeError,OSError,subprocess.TimeoutExpired,KeyboardInterrupt):
        report['error']='fixture run failed/interrupted; inspect sanitized measurement logs'
    finally:
        if child is not None and child.poll() is None:
            os.killpg(child.pid,signal.SIGTERM)
            try:child.wait(timeout=5)
            except subprocess.TimeoutExpired:os.killpg(child.pid,signal.SIGKILL);child.wait(timeout=5)
        try:
            if cid:
                x=json.loads(docker(['inspect',cid]).stdout)[0]
                if x['Config']['Labels'].get('auditproof.fixture')!='phase64b' or x['Name'].lstrip('/')!=name or {m['Name'] for m in x['Mounts']}!={volume}:raise RuntimeError('container cleanup identity mismatch')
                docker(['rm','-f',cid]);report['owned_container_removed']=True
            if created_volume:
                v=json.loads(docker(['volume','inspect',volume]).stdout)[0]
                if v.get('Labels',{}).get('auditproof.fixture')!='phase64b':raise RuntimeError('volume cleanup identity mismatch')
                docker(['volume','rm',volume]);report['owned_volume_removed']=True
        except (RuntimeError,OSError,subprocess.TimeoutExpired,ValueError,KeyError):
            report['status']='FAIL';report['cleanup_error']='owned cleanup incomplete; never remove unrelated resources'
        (output/'fixture-result.json').write_text(json.dumps(report,indent=2)+'\n')
    print(report['status']);return 0 if report['status']=='PASS_CALIBRATION_ONLY' else 1


if __name__=='__main__':raise SystemExit(main())
