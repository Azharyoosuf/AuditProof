#!/usr/bin/env python3
"""Approved synthetic fresh-cluster and encrypted logical restore coordinator."""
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
from verify_backup_restore import (BackupError, ROOT, fixture_port, docker_json, wait_marker,
 validate_early, validate_current, dump_archive, manifest_for, negative_archive_checks,
 restore_archive, create_target, database_action)
from verify_reliability_recovery import capture_log, stop_test


def validate_fixture(cid, url, source):
    if not re.fullmatch(r'[0-9a-f]{64}', cid):
        raise BackupError('full fixture ID required')
    port = fixture_port(url)
    x = docker_json(['inspect', cid])[0]
    binding = {'5432/tcp': [{'HostIp': '127.0.0.1', 'HostPort': port}]}
    if (x.get('Id') != cid or not x.get('State', {}).get('Running')
        or x.get('Config', {}).get('Labels', {}).get('auditproof.fixture') != 'phase64a'
        or 'PG_MAJOR=18' not in x.get('Config', {}).get('Env', [])
        or x.get('HostConfig', {}).get('PortBindings') != binding
        or x.get('NetworkSettings', {}).get('Ports') != binding):
        raise BackupError('fixture identity/version/binding mismatch')
    mounts = x.get('Mounts', [])
    expected = {'/var/lib/postgresql', '/archive'} if source else {'/var/lib/postgresql'}
    if len(mounts) != len(expected) or {m.get('Destination') for m in mounts} != expected:
        raise BackupError('fixture mounts mismatch')
    for mount in mounts:
        if mount.get('Type') != 'volume' or not mount.get('RW'):
            raise BackupError('owned volume required')
        v = docker_json(['volume', 'inspect', mount['Name']])[0]
        if v.get('Labels', {}).get('auditproof.fixture') != 'phase64a':
            raise BackupError('volume ownership mismatch')
    return {'postgres_major':18,'image_id':x.get('Image'),'fixed_localhost_port':int(port)}


def query(cid, sql, guard):
    guard()
    r = subprocess.run(['docker','exec',cid,'psql','-X','-A','-t','--no-password','-U','postgres','-v','ON_ERROR_STOP=1','-d','postgres','-c',sql], capture_output=True,timeout=30)
    if r.returncode: raise BackupError('bounded control query failed')
    return r.stdout.decode().strip()


def ensure_empty_target(cid, guard):
    if query(cid,"SELECT count(*) FROM pg_roles WHERE rolname !~ '^pg_' AND rolname <> 'postgres'",guard) != '0':
        raise BackupError('target is not a fresh role cluster')
    if query(cid,"SELECT count(*) FROM pg_database WHERE datname NOT IN ('postgres','template0','template1')",guard) != '0':
        raise BackupError('target contains preexisting databases')


def prepare_crypto(private, env):
    binary = private/'fixturecrypt'
    r = subprocess.run(['go','build','-o',str(binary),'./scripts/fixturecrypt'],cwd=ROOT,env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=60)
    if r.returncode: raise BackupError('fixture encryption tool build failed')
    key = private/'archive-key'
    crypto_command(binary,['--mode','keygen','--key',str(key)])
    return binary,key


def crypto_command(binary, args, expect_failure=False):
    r = subprocess.run([str(binary),*args],stdout=subprocess.DEVNULL,stderr=subprocess.PIPE,timeout=45)
    if expect_failure:
        if r.returncode == 0 or b'authentication failed' not in r.stderr and b'invalid authenticated envelope' not in r.stderr:
            raise BackupError('encrypted negative failed for unrelated reason')
    elif r.returncode: raise BackupError('authenticated encryption operation failed')


def crypto_roundtrip(crypt, private, path, name, result):
    binary,key = crypt
    metadata = 'auditproof-test64:'+name+':'+hashlib.sha256(path.read_bytes()).hexdigest()
    encrypted = private/(name+'.encrypted')
    original = hashlib.sha256(path.read_bytes()).hexdigest()
    crypto_command(binary,['--mode','encrypt','--key',str(key),'--input',str(path),'--output',str(encrypted),'--metadata',metadata])
    path.unlink()
    if name == 'current':
        for kind in ['ciphertext','header','truncated','wrong-key']:
            bad = private/(kind+'.negative'); raw = bytearray(encrypted.read_bytes())
            if kind == 'truncated': raw = raw[:-1]
            elif kind == 'header': raw[0] ^= 1
            elif kind == 'ciphertext': raw[-1] ^= 1
            bad.write_bytes(raw);bad.chmod(0o600)
            badkey = key
            if kind == 'wrong-key':
                badkey = private/'wrong-key';badkey.write_bytes(os.urandom(32));badkey.chmod(0o600)
            output = private/(kind+'.plaintext')
            crypto_command(binary,['--mode','decrypt','--key',str(badkey),'--input',str(bad),'--output',str(output),'--metadata',metadata],True)
            if output.exists(): raise BackupError('failed decryption published plaintext')
        result['encrypted_negatives'] = ['ciphertext','header','truncated','wrong-key']
    crypto_command(binary,['--mode','decrypt','--key',str(key),'--input',str(encrypted),'--output',str(path),'--metadata',metadata])
    if hashlib.sha256(path.read_bytes()).hexdigest() != original:
        raise BackupError('recovered plaintext differs')
    result.setdefault('encrypted_roundtrips',[]).append(name)


def restore_globals(source, target, private, crypt, source_guard, target_guard, result):
    source_guard();target_guard()
    r = subprocess.run(['docker','exec',source,'pg_dumpall','--no-password','-U','postgres','--roles-only'],capture_output=True,timeout=30)
    if r.returncode or len(r.stdout)>1048576: raise BackupError('globals dump failed or too large')
    # postgres is the explicitly retained bootstrap operator on each isolated cluster.
    # Keep every other role and membership statement; fail on restore errors.
    lines = r.stdout.decode().splitlines(keepends=True)
    filtered = ''.join(line for line in lines if not re.match(r'^(CREATE|ALTER) ROLE postgres(?:[ ;])',line))
    path = private/'globals.sql';path.write_text(filtered);path.chmod(0o600)
    crypto_roundtrip(crypt,private,path,'globals',result)
    with path.open('rb') as stream:
        r = database_action(target,['psql','-X','--no-password','-U','postgres','-v','ON_ERROR_STOP=1','-d','postgres'],target_guard,stream)
    if r.returncode: raise BackupError('globals restoration failed')
    sql = "SELECT rolname||':'||rolsuper||':'||rolcreatedb||':'||rolcreaterole||':'||rolcanlogin FROM pg_roles WHERE rolname !~ '^pg_' AND rolname <> 'postgres' ORDER BY rolname"
    left,right = query(source,sql,source_guard),query(target,sql,target_guard)
    if not left or left != right: raise BackupError('restored global role capabilities differ')
    membership = "SELECT r.rolname||':'||m.rolname||':'||a.admin_option FROM pg_auth_members a JOIN pg_roles r ON r.oid=a.roleid JOIN pg_roles m ON m.oid=a.member WHERE r.rolname !~ '^pg_' ORDER BY 1"
    if query(source,membership,source_guard) != query(target,membership,target_guard):
        raise BackupError('restored memberships differ')
    result['fresh_globals_restored'] = True

def run_fresh(source_id, target_id, output, environment=None, timeout=600):
    container_id = source_id
    if not 60 <= timeout <= 600:
        raise BackupError('invalid coordinator timeout')
    output = Path(output).resolve()
    output.mkdir(parents=True, exist_ok=True)
    if any(output.iterdir()):
        raise BackupError('output must be empty; preserve earlier evidence')
    env = dict(os.environ if environment is None else environment)
    database_url = env.get('AUDITPROOF_TEST_DATABASE_URL', '')
    target_url = env.get('AUDITPROOF_RESTORE64_DATABASE_URL', '')
    if source_id == target_id or fixture_port(database_url) == fixture_port(target_url):
        raise BackupError('distinct source and target required')
    result = {'status': 'FAIL', 'go_exit': None, 'events': [], 'archives': {},
              'log_capture': {'redacted_lines': 0, 'oversized_lines': 0},
              'limits': ['Fresh cluster globals are explicitly recovered; same host is not independent custody.', 'Logical archives do not establish WAL/PITR or million-event disaster recovery.', 'Only controlled synthetic archives may be restored.']}
    created, process, pump, private = [], None, None, None
    guard = lambda: validate_fixture(source_id, database_url, True)
    target_guard = lambda: validate_fixture(target_id, target_url, False)
    deadline = time.monotonic() + timeout
    try:
        result['fixture'] = guard()
        result['target_fixture'] = target_guard()
        source_mounts = docker_json(['inspect', source_id])[0]['Mounts']
        target_mounts = docker_json(['inspect', target_id])[0]['Mounts']
        if {m['Name'] for m in source_mounts} & {m['Name'] for m in target_mounts}:
            raise BackupError('source and target volumes must be disjoint')
        ensure_empty_target(target_id, target_guard)
        go = shutil.which('go', path=env.get('PATH'))
        if not go:
            raise BackupError('installed Go executable required')
        with tempfile.TemporaryDirectory(prefix='auditproof-fresh64-') as temp:
            private = Path(temp).resolve(); private.chmod(0o700)
            crypt = prepare_crypto(private, env)
            env.update(AUDITPROOF_BACKUP63_DIR=str(private), AUDITPROOF_FRESH64_DIR=str(private), GOPROXY='off', GOSUMDB='off', GOTOOLCHAIN='local')
            command = [go, 'test', '-p', '1', '-race', '-count=1', '-v', '-timeout', str(timeout)+'s', '-run', '^TestFreshClusterRestoreAcceptance$', './internal/integration']
            result['command'] = ['go', *command[1:]]
            with (output / 'go.txt').open('w') as log:
                process = subprocess.Popen(command, cwd=ROOT, env=env, stdout=subprocess.PIPE,
                                           stderr=subprocess.STDOUT, text=True, errors='replace', start_new_session=True)
                pump = threading.Thread(target=capture_log, args=(process.stdout, log, database_url, result['log_capture']), daemon=True)
                pump.start()
                try:
                    early = validate_early(wait_marker(process, private, 'early.json', deadline))
                    early_path = private / 'early.dump'
                    dump_archive(container_id, early['source_db'], early_path, guard)
                    crypto_roundtrip(crypt, private, early_path, 'early', result)
                    early_manifest, early_pin = manifest_for(early_path, early['tenant_id'], early['source_db'])
                    (private / 'early-dumped').write_text('ready\n')
                    current = validate_current(wait_marker(process, private, 'current.json', deadline), early)
                    paths, manifests, pins = {'early': early_path}, {'early': early_manifest}, {'early': early_pin}
                    for kind, source, tenant in [('current', current['source_db'], current['tenant_id']), ('foreign', current['foreign_source_db'], current['foreign_tenant_id'])]:
                        paths[kind] = private / (kind+'.dump')
                        dump_archive(container_id, source, paths[kind], guard)
                        crypto_roundtrip(crypt, private, paths[kind], kind, result)
                        manifests[kind], pins[kind] = manifest_for(paths[kind], tenant, source)
                    checks, truncated = negative_archive_checks(private, paths['current'], manifests['current'], pins['current'], current['tenant_id'], current['source_db'], paths['foreign'], manifests['foreign'], pins['foreign'])
                    for kind in paths:
                        result['archives'][kind] = json.loads(manifests[kind])
                        result['archives'][kind]['manifest_sha256'] = pins[kind]
                    result['snapshot_sha256'] = current['snapshot_sha256']
                    allowed = {current[k] for k in ['target_db', 'old_db', 'foreign_target_db', 'corrupt_db']}
                    restore_globals(source_id, target_id, private, crypt, guard, target_guard, result)
                    incident = time.monotonic()
                    result['incident_started_at'] = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
                    for kind, target, tenant, source in [('early', current['old_db'], current['tenant_id'], current['source_db']), ('current', current['target_db'], current['tenant_id'], current['source_db']), ('foreign', current['foreign_target_db'], current['foreign_tenant_id'], current['foreign_source_db'])]:
                        restore_archive(target_id, paths[kind], manifests[kind], pins[kind], tenant, source, target, allowed, created, target_guard)
                    create_target(target_id, current['corrupt_db'], allowed, created, target_guard)
                    with truncated.open('rb') as stream:
                        bad = database_action(target_id, ['pg_restore', '--no-password', '-U', 'postgres', '--exit-on-error', '--dbname', current['corrupt_db']], target_guard, stream)
                    if not bad.returncode or not re.search(r'(read|end of file|input file|archive)', bad.stderr.decode(errors='replace'), re.I):
                        raise BackupError('truncated restore did not fail for archive input corruption')
                    checks['raw_truncated_restore_failed'] = True
                    result['archive_checks'] = checks
                    observation = {'format': 'auditproof-restore-observation-v1',
                                   'targets': {'current': current['target_db'], 'early': current['old_db'], 'foreign': current['foreign_target_db'], 'corrupt': current['corrupt_db']},
                                   'archive_checks': checks, 'restore_elapsed_seconds': round(time.monotonic()-incident, 6), 'incident_started_at': result['incident_started_at']}
                    (private / 'restored.json').write_text(json.dumps(observation)+'\n')
                    (private / 'restored').write_text('ready\n')
                    verified = wait_marker(process, private, 'verified.json', deadline, terminal=True)
                    result['incident_to_verified_seconds'] = round(time.monotonic()-incident, 6)
                    result['verification'] = verified
                    result['go_exit'] = process.wait(timeout=max(.1, deadline-time.monotonic()))
                    if result['go_exit']:
                        raise BackupError('restore acceptance failed; see redacted go.txt')
                    result['events'] = ['early_backup', 'current_and_foreign_backups', 'manifest_negative_checks', 'fresh_database_restores', 'truncated_restore_rejected', 'verified_service_and_evidence']
                    result['status'] = 'PASS'
                finally:
                    stop_test(process)
                    pump.join(timeout=5)
                    if pump.is_alive() or result['log_capture'].get('failed'):
                        raise BackupError('test log capture did not finish')
    except BackupError as error:
        result['status'], result['error'] = 'FAIL', str(error)
    except (OSError, subprocess.TimeoutExpired):
        result['status'], result['error'] = 'FAIL', 'coordinator process or deadline failure'
    except Exception:
        result['status'], result['error'] = 'FAIL', 'unexpected coordinator failure'
    finally:
        if process is not None:
            result['go_exit'] = process.poll()
        cleanup = []
        for target in reversed(created):
            try:
                action = database_action(target_id, ['dropdb', '--no-password', '-U', 'postgres', '--force', target], target_guard)
                cleanup.append({'database': target, 'removed': action.returncode == 0})
                if action.returncode:
                    result['status'], result['error'] = 'FAIL', 'owned restore database cleanup failed'
            except BackupError:
                cleanup.append({'database': target, 'removed': False})
                result['status'], result['error'] = 'FAIL', 'owned restore database cleanup failed'
        result['target_cleanup'] = cleanup
        result['private_archives_removed'] = private is None or not private.exists()
        if not result['private_archives_removed']:
            result['status'], result['error'] = 'FAIL', 'private archive cleanup failed'
        (output / 'result.json').write_text(json.dumps(result, indent=2)+'\n')
    return result


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--source-id',required=True);p.add_argument('--target-id',required=True);p.add_argument('--output',required=True,type=Path)
    args=p.parse_args()
    try: result=run_fresh(args.source_id,args.target_id,args.output)
    except BackupError as e: print(str(e));return 1
    print(result['status']);return 0 if result['status']=='PASS' else 1
if __name__=='__main__':raise SystemExit(main())
