#!/usr/bin/env python3
"""Explicitly approved synthetic PostgreSQL 18 physical recovery coordinator.

Never provisions cloud resources or touches an unlabelled container/volume.
The target cluster is destructive test storage; it is recreated from base+WAL.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import threading
import time
from urllib.parse import urlsplit, urlunsplit

from verify_backup_restore import BackupError, ROOT, wait_marker
from verify_fresh_cluster_restore import validate_fixture, prepare_crypto, crypto_roundtrip
from verify_reliability_recovery import capture_log, stop_test

LABEL = 'phase64a'
WAL = re.compile(r'[0-9A-F]{24}\Z')
DB = re.compile(r'ap_recovery_[0-9a-f]{20}\Z')
MAX_BYTES = 256 * 1024 * 1024


def command(args, data=None, timeout=60, allow_failure=False):
    try:
        r = subprocess.run(args, input=data, capture_output=True, timeout=timeout)
    except (OSError, subprocess.TimeoutExpired):
        raise BackupError('bounded fixture command unavailable or timed out') from None
    if r.returncode and not allow_failure:
        raise BackupError('owned fixture command failed')
    return r


def docker(*args, **kw):
    return command(['docker', *args], **kw)


def assert_distinct_clusters(source_id, target_id, source_url, target_url):
    if source_id == target_id or urlsplit(source_url).port == urlsplit(target_url).port:
        raise BackupError('source and target must have distinct IDs and ports')
    source, target = inspect(source_id), inspect(target_id)
    owned(source); owned(target)
    source_volumes = {m['Name'] for m in source.get('Mounts', [])}
    target_volumes = {m['Name'] for m in target.get('Mounts', [])}
    if not source_volumes or not target_volumes or source_volumes & target_volumes:
        raise BackupError('source and target volumes must be disjoint')


def inspect(cid):
    return json.loads(docker('inspect', cid).stdout)[0]


def assert_owned_volume(name):
    rows = json.loads(docker('volume', 'inspect', name).stdout)
    if len(rows) != 1 or rows[0].get('Name') != name or rows[0].get('Labels', {}).get('auditproof.fixture') != LABEL:
        raise BackupError('recovery volume is not owned')


def owned(x):
    if x.get('Config', {}).get('Labels', {}).get('auditproof.fixture') != LABEL or 'PG_MAJOR=18' not in x.get('Config', {}).get('Env', []):
        raise BackupError('recovery container identity mismatch')
    for m in x.get('Mounts', []):
        if m.get('Type') != 'volume':
            raise BackupError('unapproved recovery mount')
        assert_owned_volume(m['Name'])


def sql(cid, statement, database='postgres'):
    if database != 'postgres' and not DB.fullmatch(database):
        raise BackupError('unsafe fixture database')
    owned(inspect(cid))
    r = docker('exec', cid, 'psql', '-XAt', '-U', 'postgres', '-v', 'ON_ERROR_STOP=1', '-d', database, '-c', statement, timeout=20)
    return r.stdout.decode().strip()


def source_exec(cid, *args, timeout=60):
    owned(inspect(cid))
    return docker('exec', '-u', 'postgres', cid, *args, timeout=timeout)


def archive_switch(cid, lsn):
    if not re.fullmatch(r'[0-9A-F]+/[0-9A-F]+', lsn):
        raise BackupError('invalid WAL position')
    segment = sql(cid, "SELECT pg_walfile_name('" + lsn + "'::pg_lsn)")
    sql(cid, 'SELECT pg_switch_wal()')
    # test -s is expected to fail until archive completion; do not classify it as
    # a failed recovery command.
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        owned(inspect(cid))
        if docker('exec', '-u', 'postgres', cid, 'test', '-s', '/archive/' + segment, allow_failure=True).returncode == 0:
            return segment
        time.sleep(.1)
    raise BackupError('required WAL archive completion timeout')


def validate_marker(marker, expected_db=None):
    name = marker.get('source_db', '')
    if not isinstance(name, str) or not DB.fullmatch(name) or expected_db is not None and name != expected_db:
        raise BackupError('invalid recovery source marker')
    if marker.get('restore_point', 'auditproof_pitr64_target') != 'auditproof_pitr64_target':
        raise BackupError('invalid recovery target marker')
    return name


class Target:
    def __init__(self, cid, url):
        validate_fixture(cid, url, False)
        x = inspect(cid)
        self.cid, self.name = cid, x['Name'].lstrip('/')
        self.volume = x['Mounts'][0]['Name']
        self.image = x['Image']
        self.port = str(urlsplit(url).port)

    def reset(self, private, mode='target', missing=None):
        """Replace only selected labelled target, retaining pinned port/volume."""
        if mode not in ('target', 'latest', 'missing', 'corrupt') or (missing is not None and not WAL.fullmatch(missing)) or (mode in ('missing', 'corrupt') and missing is None):
            raise BackupError('invalid recovery reset mode or WAL filename')
        x = inspect(self.cid)
        owned(x)
        if x['Name'].lstrip('/') != self.name or x['Image'] != self.image or len(x['Mounts']) != 1 or x['Mounts'][0]['Name'] != self.volume:
            raise BackupError('target changed before reset')
        assert_owned_volume(self.volume)
        docker('rm', '-f', self.cid)
        # Generated, authenticated fixture archives only; fixed extraction paths.
        script = ('set -eu; rm -rf /v/18/docker /v/recovery-wal; '
                  'mkdir -p /v/18/docker /v/recovery-wal; '
                  'tar -xf /input/base.tar -C /v/18/docker; '
                  'cp /input/wal/* /v/recovery-wal/; '
                  'rm -f /v/18/docker/postmaster.pid /v/18/docker/standby.signal; '
                  'touch /v/18/docker/recovery.signal; '
                  'printf "\\nrestore_command = \'cp /var/lib/postgresql/recovery-wal/%%f %%p\'\\n" >> /v/18/docker/postgresql.auto.conf; ')
        if missing:
            if not WAL.fullmatch(missing):
                raise BackupError('unsafe WAL negative filename')
            if mode == 'missing':
                script += 'rm /v/recovery-wal/' + missing + '; '
            elif mode == 'corrupt':
                script += 'dd if=/dev/zero of=/v/recovery-wal/' + missing + ' bs=8192 count=1 conv=notrunc status=none; '
        if mode != 'latest':
            script += 'printf "recovery_target_name = \'auditproof_pitr64_target\'\\nrecovery_target_action = \'promote\'\\n" >> /v/18/docker/postgresql.auto.conf; '
        else:
            script += 'printf "recovery_target_action = \'promote\'\\n" >> /v/18/docker/postgresql.auto.conf; '
        script += 'chown -R postgres:postgres /v/18/docker /v/recovery-wal; chmod 700 /v/18/docker /v/recovery-wal'
        # One helper is concurrent only with source, never with the removed target.
        docker('run', '--rm', '--pull=never', '--label', 'auditproof.fixture='+LABEL,
               '--cpus', '2', '--memory', '768m', '-v', self.volume+':/v',
               '-v', str(private)+':/input:ro', '--entrypoint', 'sh', self.image, '-c', script)
        self.cid = docker('run', '-d', '--pull=never', '--label', 'auditproof.fixture='+LABEL,
                          '--name', self.name, '--cpus', '2', '--memory', '768m',
                          '-p', '127.0.0.1:'+self.port+':5432', '-v', self.volume+':/var/lib/postgresql', self.image).stdout.decode().strip()
        return self.cid

    def ready(self, timeout=30):
        deadline = time.monotonic()+timeout
        while time.monotonic() < deadline:
            x = inspect(self.cid); owned(x)
            if not x.get('State', {}).get('Running'):
                return False
            if docker('exec', self.cid, 'pg_isready', '-U', 'postgres', allow_failure=True).returncode == 0:
                recovery = docker('exec', self.cid, 'psql', '-XAt', '-U', 'postgres', '-d', 'postgres', '-c', 'SELECT pg_is_in_recovery()', allow_failure=True)
                if recovery.returncode == 0 and recovery.stdout.strip() == b'f':
                    return True
            time.sleep(.1)
        return False


def log_state():
    return {'redacted_lines': 0, 'oversized_lines': 0}


def finish_capture(result, pump, stats, private):
    if pump is not None:
        pump.join(timeout=5)
        if pump.is_alive() or stats.get('failed'):
            result['status'] = 'FAIL'
            result.setdefault('error', 'test log capture did not finish')
            result.setdefault('cleanup_errors', []).append('test log capture did not finish')
    result['private_archives_removed'] = private is None or not private.exists()
    if not result['private_archives_removed']:
        result['status'] = 'FAIL'
        result.setdefault('error', 'private archive cleanup failed')
        result.setdefault('cleanup_errors', []).append('private archive cleanup failed')


def run_physical(source_id, target_id, output, environment=None, timeout=600):
    env = dict(os.environ if environment is None else environment)
    source_url = env.get('AUDITPROOF_TEST_DATABASE_URL', '')
    target_url = env.get('AUDITPROOF_RESTORE64_DATABASE_URL', '')
    if not 60 <= timeout <= 600 or source_id == target_id:
        raise BackupError('invalid physical recovery bounds')
    validate_fixture(source_id, source_url, True)
    assert_distinct_clusters(source_id, target_id, source_url, target_url)
    target = Target(target_id, target_url)
    if inspect(source_id)['Image'] != target.image:
        raise BackupError('source and target PostgreSQL images differ')
    output = Path(output).resolve(); output.mkdir(parents=True, exist_ok=True)
    if any(output.iterdir()): raise BackupError('output must be fresh')
    result = {'status':'FAIL','limits':['Local same-host synthetic custody; not physical power-loss proof.','No million-event RPO/RTO claim.']}
    process = None; pump = None
    try:
        with tempfile.TemporaryDirectory(prefix='auditproof-pitr64-') as tmp:
            private = Path(tmp);private.chmod(0o700)
            crypt = prepare_crypto(private, env)
            markers = private/'markers';markers.mkdir(mode=0o700)
            env.update(AUDITPROOF_PITR64_DIR=str(markers),GOPROXY='off',GOSUMDB='off',GOTOOLCHAIN='local')
            # A physical backup restores the source bootstrap password too.
            s,t = urlsplit(source_url),urlsplit(target_url)
            env['AUDITPROOF_RESTORE64_DATABASE_URL'] = urlunsplit((t.scheme,s.netloc.split('@')[0]+'@'+t.netloc.split('@')[-1],t.path,t.query,''))
            cmd = ['go','test','-p','1','-race','-count=1','-v','-timeout',str(timeout)+'s','-run','^TestPhysicalRecoveryAcceptance$','./internal/integration']
            deadline = time.monotonic()+timeout
            with (output/'go.txt').open('w') as log:
                process = subprocess.Popen(cmd,cwd=ROOT,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,errors='replace',start_new_session=True)
                stats = log_state();result['log_capture'] = stats;pump = threading.Thread(target=capture_log,args=(process.stdout,log,source_url,stats),daemon=True);pump.start()
                try:
                    base = wait_marker(process,markers,'base-ready.json',deadline);db = validate_marker(base)
                    base_dir = '/archive/base-' + os.urandom(5).hex()
                    source_exec(source_id,'mkdir','-p',base_dir)
                    # -X none is essential: recovery must depend on archived WAL, not
                    # an accidentally streamed pg_wal copy masking missing archives.
                    source_exec(source_id,'pg_basebackup','-U','postgres','-D',base_dir,'-X','none','--checkpoint=fast',timeout=90)
                    label = source_exec(source_id,'cat',base_dir+'/backup_label').stdout.decode()
                    first_match = re.search(r'START WAL LOCATION: [^\n]+\(file ([0-9A-F]{24})\)',label)
                    if not first_match:raise BackupError('base backup WAL start missing')
                    first_wal = first_match.group(1)
                    tar = source_exec(source_id,'tar','-C',base_dir,'-cf','-','.',timeout=45).stdout
                    if not tar or len(tar)>MAX_BYTES: raise BackupError('base backup exceeds fixture bound')
                    path=private/'base.tar';path.write_bytes(tar);path.chmod(0o600)
                    result['base_backup_bytes']=len(tar);result['base_backup_sha256']=hashlib.sha256(tar).hexdigest();del tar
                    crypto_roundtrip(crypt,private,path,'physical-base',result)
                    (markers/'base-backed-up').write_text('ready\n')
                    target_marker=wait_marker(process,markers,'target-ready.json',deadline);validate_marker(target_marker,db)
                    point_lsn=sql(source_id,"SELECT pg_create_restore_point('auditproof_pitr64_target')")
                    required=archive_switch(source_id,point_lsn)
                    (markers/'target-archived').write_text('ready\n')
                    sentinel=wait_marker(process,markers,'sentinel-ready.json',deadline);validate_marker(sentinel,db)
                    last_wal = archive_switch(source_id,sql(source_id,'SELECT pg_current_wal_lsn()'))
                    files=source_exec(source_id,'find','/archive','-maxdepth','1','-type','f','-printf','%f\n').stdout.decode().splitlines()
                    wal=private/'wal';wal.mkdir(mode=0o700);total=0
                    for name in sorted(n for n in files if WAL.fullmatch(n) and first_wal <= n <= last_wal):
                        data=source_exec(source_id,'cat','/archive/'+name).stdout;total+=len(data)
                        if total>MAX_BYTES: raise BackupError('WAL archive exceeds fixture bound')
                        f=wal/name;f.write_bytes(data);f.chmod(0o600)
                    if not (wal/required).exists(): raise BackupError('target WAL segment absent')
                    # Authenticate a complete WAL bundle before extraction/use.
                    wal_tar=private/'wal.tar'
                    r=command(['tar','-cf',str(wal_tar),'-C',str(wal),'.']);wal_tar.chmod(0o600)
                    crypto_roundtrip(crypt,private,wal_tar,'physical-wal',result)
                    shutil.rmtree(wal);wal.mkdir(mode=0o700)
                    command(['tar','-xf',str(wal_tar),'-C',str(wal)])
                    result.update(first_wal=first_wal,last_wal=last_wal,required_wal=required,wal_bytes=total,wal_segments=len(list(wal.iterdir())),restore_point_lsn=point_lsn)
                    incident=time.monotonic();owned(inspect(source_id));docker('stop','-t','0',source_id)
                    target.reset(private)
                    if not target.ready(): raise BackupError('physical target did not become ready')
                    (markers/'restored').write_text('ready\n')
                    verified=wait_marker(process,markers,'verified.json',deadline,terminal=False)
                    result['verification']=verified;result['incident_to_verified_seconds']=round(time.monotonic()-incident,6)
                    # Source is revived only after target oracle proves source was
                    # unavailable and has completed all service/evidence checks.
                    docker('start',source_id)
                    end=time.monotonic()+20
                    while docker('exec',source_id,'pg_isready','-U','postgres',allow_failure=True).returncode:
                        if time.monotonic()>end:raise BackupError('source cleanup restart failed')
                        time.sleep(.1)
                    (markers/'cleanup-ready').write_text('ready\n')
                    result['go_exit']=process.wait(timeout=max(.1,deadline-time.monotonic()))
                    if result['go_exit']:raise BackupError('physical Go recovery oracle failed')
                    # Repeat from the same authenticated base, remove/corrupt the
                    # exact target-containing WAL. Earlier consistency isn't a pass.
                    negatives={}
                    for mode in ['missing','corrupt']:
                        target.reset(private,mode,required)
                        ready=target.ready(timeout=12)
                        logs=docker('logs',target.cid,allow_failure=True).stderr.decode(errors='replace')
                        # PostgreSQL normally exits: recovery ended before configured
                        # target. A running earlier server must also not count as pass.
                        intended=bool(re.search(r'recovery ended before configured recovery target|could not locate|required checkpoint|invalid record|invalid magic|incorrect resource manager|invalid primary checkpoint',logs,re.I))
                        if ready or not intended:raise BackupError('WAL negative did not reject required target for intended reason')
                        negatives[mode+'_required_wal_rejected']=True
                    result['wal_negatives']=negatives;result['status']='PASS'
                finally:
                    # Keep the log open until the process has stopped and its
                    # redacting reader has consumed the final lines.
                    if process.poll() is None:
                        try:
                            docker('start',source_id,allow_failure=True)
                        except BackupError:
                            stats['source_cleanup_restart_failed'] = True
                        stop_test(process)
                    pump.join(timeout=5)

    except (BackupError,OSError,subprocess.TimeoutExpired) as exc:
        result['error']=str(exc) if isinstance(exc,BackupError) else 'bounded recovery process failure'
    finally:
        # Always make source available for Go fixture cleanup; never silently
        # leave a failed child alive or claim its absence as successful recovery.
        if process is not None and process.poll() is None:
            docker('start',source_id,allow_failure=True)
            stop_test(process)
        result['target_container_id']=target.cid
        finish_capture(result,pump,locals().get('stats',{}),locals().get('private'))
        (output/'result.json').write_text(json.dumps(result,indent=2)+'\n')
    return result


def main():
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--source-id',required=True);p.add_argument('--target-id',required=True);p.add_argument('--output',type=Path,required=True);p.add_argument('--timeout',type=int,default=600);a=p.parse_args()
    try:r=run_physical(a.source_id,a.target_id,a.output,timeout=a.timeout)
    except BackupError as e:print(str(e));return 1
    print(r['status']);return 0 if r['status']=='PASS' else 1


if __name__=='__main__':raise SystemExit(main())
