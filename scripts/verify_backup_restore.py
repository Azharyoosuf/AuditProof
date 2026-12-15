#!/usr/bin/env python3
"""Run the separately authorized Phase 6.3 logical restore demonstration."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import selectors
import shutil
import signal
import stat
import subprocess
import tempfile
import threading
import time
from urllib.parse import parse_qs, urlsplit

from verify_reliability_recovery import capture_log, stop_test

ROOT = Path(__file__).resolve().parents[1]
MAX_ARCHIVE = 32 * 1024 * 1024
DB = re.compile(r'ap_recovery_[0-9a-f]{20}\Z')
TENANT = re.compile(r'[A-Za-z0-9_.:-]{1,128}\Z')


class BackupError(RuntimeError):
    pass


def docker_json(args):
    try:
        result = subprocess.run(['docker', *args], capture_output=True, text=True, timeout=15)
        if result.returncode:
            raise BackupError('fixture inspection failed')
        return json.loads(result.stdout)
    except (OSError, subprocess.TimeoutExpired, ValueError):
        raise BackupError('fixture inspection failed') from None


def fixture_port(database_url):
    try:
        u = urlsplit(database_url)
        if (len(database_url) > 16384 or u.scheme not in ('postgres', 'postgresql')
                or u.hostname != '127.0.0.1' or u.username != 'postgres' or not u.password
                or not u.port or u.path != '/postgres' or u.fragment
                or parse_qs(u.query, strict_parsing=True, keep_blank_values=True) != {'sslmode': ['disable']}):
            raise ValueError()
        return str(u.port)
    except (ValueError, TypeError):
        raise BackupError('explicit isolated localhost fixture URL required') from None


def validate_fixture(container_id, database_url):
    if not re.fullmatch(r'[0-9a-f]{64}', container_id):
        raise BackupError('full fixture container ID required')
    port = fixture_port(database_url)
    try:
        rows = docker_json(['inspect', container_id])
        if len(rows) != 1:
            raise BackupError('fixture identity mismatch')
        x = rows[0]
        expected = {'5432/tcp': [{'HostIp': '127.0.0.1', 'HostPort': port}]}
        if (x.get('Id') != container_id or not x.get('State', {}).get('Running')
                or x.get('Config', {}).get('Labels', {}).get('auditproof.fixture') != 'phase63'
                or 'PG_MAJOR=18' not in x.get('Config', {}).get('Env', [])
                or x.get('HostConfig', {}).get('PortBindings') != expected
                or x.get('NetworkSettings', {}).get('Ports') != expected):
            raise BackupError('fixture identity, version or binding mismatch')
        mounts = x.get('Mounts', [])
        if (len(mounts) != 1 or mounts[0].get('Type') != 'volume'
                or mounts[0].get('Destination') != '/var/lib/postgresql'
                or not mounts[0].get('RW') or not mounts[0].get('Name')):
            raise BackupError('dedicated fixture volume required')
        volume = docker_json(['volume', 'inspect', mounts[0]['Name']])
        if (len(volume) != 1 or volume[0].get('Name') != mounts[0]['Name']
                or volume[0].get('Labels', {}).get('auditproof.fixture') != 'phase63'):
            raise BackupError('fixture volume ownership mismatch')
        return {'image_id': x.get('Image'), 'volume_name': mounts[0]['Name'],
                'postgres_major': 18, 'fixed_localhost_port': int(port)}
    except (TypeError, KeyError, IndexError, AttributeError):
        raise BackupError('invalid fixture metadata') from None


def read_marker(path):
    try:
        info = path.lstat()
        if not stat.S_ISREG(info.st_mode) or info.st_size > 32768:
            raise BackupError('invalid private marker')
        value = json.loads(path.read_text())
        if not isinstance(value, dict):
            raise BackupError('invalid private marker')
        return value
    except (OSError, ValueError):
        raise BackupError('invalid private marker') from None


def wait_marker(process, directory, name, deadline, terminal=False):
    while True:
        path = directory / name
        if terminal and path.exists():
            return read_marker(path)
        if process.poll() is not None:
            raise BackupError('test ended before required handshake')
        if path.exists():
            return read_marker(path)
        if time.monotonic() >= deadline:
            raise BackupError('test handshake timed out')
        time.sleep(.025)


def validate_early(spec):
    if (not DB.fullmatch(spec.get('source_db', ''))
            or not TENANT.fullmatch(spec.get('tenant_id', ''))
            or spec.get('target_db') != spec['source_db'] + '_old'):
        raise BackupError('invalid early backup specification')
    return spec


def validate_current(spec, early):
    source = spec.get('source_db', '')
    if (source != early['source_db'] or spec.get('tenant_id') != early['tenant_id']
            or not DB.fullmatch(spec.get('foreign_source_db', ''))
            or spec['foreign_source_db'] == source
            or not TENANT.fullmatch(spec.get('foreign_tenant_id', ''))
            or spec['foreign_tenant_id'] == early['tenant_id']
            or spec.get('target_db') != source + '_restore'
            or spec.get('old_db') != source + '_old'
            or spec.get('foreign_target_db') != source + '_foreign'
            or spec.get('corrupt_db') != source + '_corrupt'
            or not re.fullmatch(r'[0-9a-f]{64}', spec.get('snapshot_sha256', ''))):
        raise BackupError('invalid current backup specification')
    return spec


def archive_facts(path):
    try:
        before = path.lstat()
        if not stat.S_ISREG(before.st_mode) or stat.S_IMODE(before.st_mode) != 0o600:
            raise BackupError('unsafe archive file')
        if not 5 <= before.st_size <= MAX_ARCHIVE:
            raise BackupError('archive size outside limit')
        digest = hashlib.sha256()
        with path.open('rb') as stream:
            after = os.fstat(stream.fileno())
            if (before.st_dev, before.st_ino) != (after.st_dev, after.st_ino):
                raise BackupError('archive file changed')
            if stream.read(5) != b'PGDMP':
                raise BackupError('invalid custom archive header')
            stream.seek(0)
            count = 0
            while block := stream.read(65536):
                count += len(block)
                if count > MAX_ARCHIVE:
                    raise BackupError('archive size outside limit')
                digest.update(block)
        if count != before.st_size:
            raise BackupError('archive file changed')
        return count, digest.hexdigest()
    except OSError:
        raise BackupError('archive unavailable') from None


def manifest_for(path, tenant, source):
    count, digest = archive_facts(path)
    data = {'format': 'auditproof-logical-backup-v1', 'tenant_id': tenant,
            'source_db': source, 'archive_sha256': digest, 'archive_bytes': count}
    raw = json.dumps(data, sort_keys=True, separators=(',', ':')).encode()
    return raw, hashlib.sha256(raw).hexdigest()


def validate_archive(path, manifest, expected_pin, tenant, source):
    if hashlib.sha256(manifest).hexdigest() != expected_pin:
        raise BackupError('manifest pin mismatch')
    try:
        value = json.loads(manifest)
    except (ValueError, TypeError):
        raise BackupError('invalid backup manifest') from None
    if (not isinstance(value, dict) or set(value) != {'format', 'tenant_id', 'source_db', 'archive_sha256', 'archive_bytes'}
            or value['format'] != 'auditproof-logical-backup-v1'):
        raise BackupError('invalid backup manifest')
    if value['tenant_id'] != tenant or value['source_db'] != source:
        raise BackupError('backup tenant or source mismatch')
    count, digest = archive_facts(path)
    if count != value['archive_bytes'] or digest != value['archive_sha256']:
        raise BackupError('archive integrity mismatch')
    return value


def dump_archive(container_id, source, path, guard):
    if not DB.fullmatch(source):
        raise BackupError('invalid source database')
    guard()
    command = ['docker', 'exec', container_id, 'pg_dump', '--no-password', '-U', 'postgres', '-Fc', '--dbname', source]
    process = subprocess.Popen(command, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, start_new_session=True)
    try:
        deadline = time.monotonic() + 40
        total = 0
        with path.open('xb') as target, selectors.DefaultSelector() as selector:
            path.chmod(0o600)
            selector.register(process.stdout, selectors.EVENT_READ)
            while selector.get_map():
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    raise BackupError('backup deadline exceeded')
                for key, _ in selector.select(min(remaining, .25)):
                    data = os.read(key.fileobj.fileno(), 65536)
                    if not data:
                        selector.unregister(key.fileobj)
                        continue
                    total += len(data)
                    if total > MAX_ARCHIVE:
                        raise BackupError('archive size outside limit')
                    target.write(data)
        if process.wait(timeout=max(.1, deadline - time.monotonic())):
            raise BackupError('pg_dump failed')
        archive_facts(path)
    finally:
        stop_test(process)


def database_action(container_id, args, guard, source=None):
    guard()
    try:
        result = subprocess.run(['docker', 'exec', '-i', container_id, *args], stdin=source,
                                stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, timeout=45)
    except (OSError, subprocess.TimeoutExpired):
        raise BackupError('database operation failed') from None
    return result


def create_target(container_id, target, allowed, created, guard):
    if target not in allowed or target in created:
        raise BackupError('target database not allowed or already created')
    result = database_action(container_id, ['createdb', '--no-password', '-U', 'postgres', '--template=template0', target], guard)
    if result.returncode:
        raise BackupError('fresh target creation failed')
    created.append(target)


def restore_archive(container_id, path, manifest, pin, tenant, source, target, allowed, created, guard):
    facts = validate_archive(path, manifest, pin, tenant, source)
    create_target(container_id, target, allowed, created, guard)
    with path.open('rb') as stream:
        result = database_action(container_id, ['pg_restore', '--no-password', '-U', 'postgres',
                                               '--exit-on-error', '--single-transaction', '--dbname', target], guard, stream)
    if result.returncode:
        raise BackupError('trusted archive restore failed')
    return facts


def negative_archive_checks(private, current, manifest, pin, tenant, source, foreign, foreign_manifest, foreign_pin):
    def reject(call, reason):
        try:
            call()
        except BackupError as error:
            if str(error) == reason:
                return True
            raise BackupError('negative archive check failed for unrelated reason') from None
        raise BackupError('invalid archive unexpectedly accepted')
    changed = json.loads(manifest)
    changed['tenant_id'] = 'changed-tenant'
    checks = {'modified_manifest_rejected': reject(lambda: validate_archive(current, json.dumps(changed).encode(), pin, tenant, source), 'manifest pin mismatch'),
              'foreign_manifest_rejected_for_expected_tenant': reject(lambda: validate_archive(foreign, foreign_manifest, foreign_pin, tenant, source), 'backup tenant or source mismatch')}
    raw = current.read_bytes()
    corrupt = private / 'modified.dump'
    data = bytearray(raw)
    data[len(data)//2] ^= 1
    corrupt.write_bytes(data); corrupt.chmod(0o600)
    checks['modified_archive_rejected'] = reject(lambda: validate_archive(corrupt, manifest, pin, tenant, source), 'archive integrity mismatch')
    truncated = private / 'truncated.dump'
    truncated.write_bytes(raw[:len(raw)//2]); truncated.chmod(0o600)
    checks['truncated_archive_rejected'] = reject(lambda: validate_archive(truncated, manifest, pin, tenant, source), 'archive integrity mismatch')
    return checks, truncated


def run_backup(container_id, output, environment=None, timeout=360):
    if not 60 <= timeout <= 600:
        raise BackupError('invalid coordinator timeout')
    output = Path(output).resolve()
    output.mkdir(parents=True, exist_ok=True)
    if any(output.iterdir()):
        raise BackupError('output must be empty; preserve earlier evidence')
    env = dict(os.environ if environment is None else environment)
    database_url = env.get('AUDITPROOF_TEST_DATABASE_URL', '')
    result = {'status': 'FAIL', 'go_exit': None, 'events': [], 'archives': {},
              'log_capture': {'redacted_lines': 0, 'oversized_lines': 0},
              'limits': ['Fresh databases share the existing cluster roles.', 'Logical archives do not establish WAL/PITR or million-event disaster recovery.', 'Only controlled synthetic archives may be restored.']}
    created, process, pump, private = [], None, None, None
    guard = lambda: validate_fixture(container_id, database_url)
    deadline = time.monotonic() + timeout
    try:
        result['fixture'] = guard()
        go = shutil.which('go', path=env.get('PATH'))
        if not go:
            raise BackupError('installed Go executable required')
        with tempfile.TemporaryDirectory(prefix='auditproof-backup63-') as temp:
            private = Path(temp).resolve(); private.chmod(0o700)
            env.update(AUDITPROOF_BACKUP63_DIR=str(private), GOPROXY='off', GOSUMDB='off', GOTOOLCHAIN='local')
            command = [go, 'test', '-p', '1', '-race', '-count=1', '-v', '-timeout', str(timeout)+'s', '-run', '^TestBackupRestoreAcceptance$', './internal/integration']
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
                    early_manifest, early_pin = manifest_for(early_path, early['tenant_id'], early['source_db'])
                    (private / 'early-dumped').write_text('ready\n')
                    current = validate_current(wait_marker(process, private, 'current.json', deadline), early)
                    paths, manifests, pins = {'early': early_path}, {'early': early_manifest}, {'early': early_pin}
                    for kind, source, tenant in [('current', current['source_db'], current['tenant_id']), ('foreign', current['foreign_source_db'], current['foreign_tenant_id'])]:
                        paths[kind] = private / (kind+'.dump')
                        dump_archive(container_id, source, paths[kind], guard)
                        manifests[kind], pins[kind] = manifest_for(paths[kind], tenant, source)
                    checks, truncated = negative_archive_checks(private, paths['current'], manifests['current'], pins['current'], current['tenant_id'], current['source_db'], paths['foreign'], manifests['foreign'], pins['foreign'])
                    for kind in paths:
                        result['archives'][kind] = json.loads(manifests[kind])
                        result['archives'][kind]['manifest_sha256'] = pins[kind]
                    result['snapshot_sha256'] = current['snapshot_sha256']
                    allowed = {current[k] for k in ['target_db', 'old_db', 'foreign_target_db', 'corrupt_db']}
                    incident = time.monotonic()
                    result['incident_started_at'] = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
                    for kind, target, tenant, source in [('early', current['old_db'], current['tenant_id'], current['source_db']), ('current', current['target_db'], current['tenant_id'], current['source_db']), ('foreign', current['foreign_target_db'], current['foreign_tenant_id'], current['foreign_source_db'])]:
                        restore_archive(container_id, paths[kind], manifests[kind], pins[kind], tenant, source, target, allowed, created, guard)
                    create_target(container_id, current['corrupt_db'], allowed, created, guard)
                    with truncated.open('rb') as stream:
                        bad = database_action(container_id, ['pg_restore', '--no-password', '-U', 'postgres', '--exit-on-error', '--dbname', current['corrupt_db']], guard, stream)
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
                action = database_action(container_id, ['dropdb', '--no-password', '-U', 'postgres', '--force', target], guard)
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
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--container-id', required=True)
    parser.add_argument('--output', required=True, type=Path)
    parser.add_argument('--timeout', type=int, default=360)
    args = parser.parse_args()
    try:
        result = run_backup(args.container_id, args.output, timeout=args.timeout)
    except BackupError as error:
        print(str(error)); return 1
    print(json.dumps({'status': result['status'], 'go_exit': result['go_exit']}))
    return 0 if result['status'] == 'PASS' else 1


if __name__ == '__main__':
    raise SystemExit(main())
