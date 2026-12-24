#!/usr/bin/env python3
"""Opt-in low-rate calibration against one explicitly approved owned PG18 fixture."""
import argparse
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import time
from urllib.parse import urlsplit, parse_qs


def inspect(args):
    p = subprocess.run(['docker', *args], capture_output=True, text=True, timeout=10)
    if p.returncode:
        raise ValueError('owned fixture inspection failed')
    return json.loads(p.stdout)


def guard(cid, url):
    if not re.fullmatch('[0-9a-f]{64}', cid):
        raise ValueError('full owned container ID required')
    u = urlsplit(url)
    if (u.scheme not in ('postgres', 'postgresql') or u.hostname != '127.0.0.1'
        or u.username != 'postgres' or not u.password or u.path != '/postgres'
        or not u.port or u.fragment or parse_qs(u.query, keep_blank_values=True) != {'sslmode':['disable']}):
        raise ValueError('explicit localhost fixture control URL required')
    x = inspect(['inspect', cid])[0]
    expected = {'5432/tcp':[{'HostIp':'127.0.0.1','HostPort':str(u.port)}]}
    random_binding = {'5432/tcp':[{'HostIp':'127.0.0.1','HostPort':''}]}
    if (x['Id'] != cid or not x['State']['Running'] or x['Config']['Labels'].get('auditproof.fixture') != 'phase64b'
        or 'PG_MAJOR=18' not in x['Config']['Env'] or x['HostConfig']['PortBindings'] not in (expected,random_binding)
        or x['HostConfig'].get('NanoCpus') != 1000000000 or x['HostConfig'].get('Memory') != 768*1024*1024
        or x['NetworkSettings']['Ports'] != expected):
        raise ValueError('fixture identity/version/binding mismatch')
    mounts = x['Mounts']
    if len(mounts) != 1 or mounts[0]['Type'] != 'volume' or mounts[0]['Destination'] != '/var/lib/postgresql':
        raise ValueError('single owned data volume required')
    v = inspect(['volume','inspect', mounts[0]['Name']])[0]
    if v.get('Labels', {}).get('auditproof.fixture') != 'phase64b':
        raise ValueError('volume ownership mismatch')
    return x


def utc_now():
    return datetime.now(timezone.utc).isoformat()


def read_progress(path):
    """A transient/unavailable progress sample is not a workload failure."""
    try:
        value = json.loads(path.read_text())
        return value if isinstance(value, dict) else None
    except (OSError, ValueError):
        return None


def atomic_json(path, value):
    temporary = path.with_name(path.name+'.tmp')
    temporary.write_text(json.dumps(value,indent=2)+'\n')
    temporary.chmod(0o600)
    os.replace(temporary,path)


def enforce_sample_limits(sample):
    if sample.get('combined_go_rss_bytes',0)>512*1024*1024:
        raise ValueError('combined test process exceeded512MiB stop threshold')
    if sample.get('postgres_data_bytes',0)>2*1024*1024*1024:
        raise ValueError('owned PostgreSQL data exceeded2GiB stop threshold')
    if sample.get('thermal_warning_detected'):
        raise ValueError('thermal warning reported; test stopped')
    speed=sample.get('thermal_speed_limit_percent')
    if speed is not None and speed<80:
        raise ValueError('thermal speed limit below80percent; test stopped')


def process_sample(pid):
    r = subprocess.run(['ps','-o','rss=','-o','pcpu=','-p',str(pid)],capture_output=True,text=True,timeout=3)
    pieces = r.stdout.split()
    if r.returncode or len(pieces) != 2:
        return None
    return {'combined_go_rss_bytes':int(pieces[0])*1024,'combined_go_ps_cpu_percent':float(pieces[1]),
            'cpu_scope':'OS ps instantaneous/decayed estimate; not integrated one-core CPU proof'}


def run(cid, output, seconds):
    if not 2 <= seconds <= 3600:
        raise ValueError('duration outside2..3600 seconds')
    output=Path(output).resolve();output.mkdir(parents=True,exist_ok=False)
    env=dict(os.environ);url=env.get('AUDITPROOF_TEST_DATABASE_URL','');x=guard(cid,url)
    env.update(GOPROXY='off',GOSUMDB='off',GOTOOLCHAIN='local',GOMAXPROCS='1',GOFLAGS='-p=1')
    result={'status':'FAIL','seconds_requested':seconds,'fixture_image_id':x['Image'],'resource_samples':[],
            'coordinator_started_at_utc':utc_now(),
            'limits':['Single tenant1event/s calibration; not60minB1/24hB4 acceptance.',
                      'Go API/driver/signer/worker share one process. PG sampled separately.',
                      'Local synthetic custody; no AWS performance or independent anchoring claim.']}
    child=None
    with tempfile.TemporaryDirectory(prefix='auditproof-perf64-') as temp:
        private=Path(temp);private.chmod(0o700);binary=private/'integration.test';markers=private/'markers';markers.mkdir(mode=0o700)
        with (output/'compile.txt').open('w') as log:
            compile_run=subprocess.run(['go','test','-c','-o',str(binary),'./internal/integration'],env=env,stdout=log,stderr=subprocess.STDOUT,timeout=180)
        if compile_run.returncode:
            result['error']='offline compilation failed';(output/'coordinator.json').write_text(json.dumps(result,indent=2)+'\n');return result
        env.update(AUDITPROOF_PERF64_DIR=str(markers),AUDITPROOF_PERF64_SECONDS=str(seconds))
        start=time.monotonic();next_sample=start;peak=0
        result['test_process_started_at_utc']=utc_now()
        with (output/'go.txt').open('w') as log:
            child=subprocess.Popen([str(binary),'-test.run','^TestPerformanceCalibration$','-test.v','-test.timeout',str(seconds+90)+'s'],env=env,stdout=log,stderr=subprocess.STDOUT)
            try:
                while child.poll() is None:
                    now=time.monotonic()
                    if now-start > seconds+70:
                        raise ValueError('bounded calibration deadline exceeded')
                    if now >= next_sample:
                        guard(cid,url)
                        sample={'elapsed_seconds':round(now-start,3),'sampled_at_utc':utc_now()};m=process_sample(child.pid)
                        result['resource_samples'].append(sample)
                        if m:
                            sample.update(m);peak=max(peak,m['combined_go_rss_bytes'])
                        elif child.poll() is None:
                            raise ValueError('required Go resource monitor unavailable')
                        s=subprocess.run(['docker','stats','--no-stream','--format','{{json .}}',cid],capture_output=True,text=True,timeout=5)
                        if s.returncode==0:
                            try:
                                raw=json.loads(s.stdout);sample['postgres']={k:raw.get(k) for k in ['CPUPerc','MemUsage','MemPerc','BlockIO','PIDs']}
                            except ValueError: sample['postgres_stats_unavailable']=True
                        else: sample['postgres_stats_unavailable']=True
                        disk=subprocess.run(['docker','exec',cid,'du','-sk','/var/lib/postgresql'],capture_output=True,text=True,timeout=5)
                        if disk.returncode==0:
                            sample['postgres_data_bytes']=int(disk.stdout.split()[0])*1024
                        else:
                            raise ValueError('required PostgreSQL disk monitor unavailable')
                        if shutil.which('pmset'):
                            thermal=subprocess.run(['pmset','-g','therm'],capture_output=True,text=True,timeout=3)
                            text=thermal.stdout
                            sample['thermal_telemetry_available']=thermal.returncode==0
                            speed=re.search(r'CPU_Speed_Limit\s*=\s*(\d+)',text)
                            sample['thermal_speed_limit_percent']=int(speed.group(1)) if speed else None
                            warning_lines=[line for line in text.splitlines() if re.search(r'warning|pressure',line,re.I) and not re.search(r'No (?:thermal|performance)',line,re.I)]
                            sample['thermal_warning_detected']=bool(warning_lines)
                        enforce_sample_limits(sample)
                        progress=markers/'progress.json'
                        partial=read_progress(progress)
                        if partial is not None:
                            sample['go_progress']={k:v for k,v in partial.items() if k!='samples'}
                            atomic_json(output/'partial-result.json',partial)
                        else: sample['go_progress_unavailable']=True
                        atomic_json(output/'coordinator-progress.json',result);next_sample=now+5
                    time.sleep(.2)
                result['go_exit']=child.returncode
                if (markers/'result.json').exists():
                    measured=json.loads((markers/'result.json').read_text());(output/'result.json').write_text(json.dumps(measured,indent=2)+'\n');result['status']='PASS_CALIBRATION_ONLY' if child.returncode==0 and measured['status']=='PASS_CALIBRATION_ONLY' else 'FAIL'
            except (ValueError,OSError,subprocess.TimeoutExpired) as error:
                result['error']=str(error) if isinstance(error,ValueError) else 'bounded monitoring process failure'
            finally:
                if child.poll() is None:
                    child.terminate()
                    try:child.wait(timeout=5)
                    except subprocess.TimeoutExpired:child.kill();child.wait(timeout=5)
                result['go_exit']=child.returncode;result['peak_combined_go_rss_bytes']=peak;result['wall_seconds']=round(time.monotonic()-start,3)
                result['coordinator_finished_at_utc']=utc_now()
                partial=read_progress(markers/'progress.json')
                if partial is not None:atomic_json(output/'partial-result.json',partial)
                if (markers/'result.json').exists() and not (output/'result.json').exists():
                    (output/'result.json').write_text((markers/'result.json').read_text())
    result['private_fixture_files_removed']=not private.exists()
    (output/'coordinator.json').write_text(json.dumps(result,indent=2)+'\n');return result


if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--container-id',required=True);p.add_argument('--output',required=True,type=Path);p.add_argument('--seconds',required=True,type=int);a=p.parse_args()
    try:r=run(a.container_id,a.output,a.seconds)
    except (ValueError,OSError,subprocess.TimeoutExpired) as e:print('Calibration preflight failed; no performance pass.');raise SystemExit(1)
    print(r['status']);raise SystemExit(0 if r['status']=='PASS_CALIBRATION_ONLY' else 1)
