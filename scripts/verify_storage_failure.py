#!/usr/bin/env python3
"""Approved bounded tmpfs errors; not database fsync or physical durability proof."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import uuid
from verify_fresh_cluster_restore import validate_fixture


def run(target, output):
    output = Path(output)
    output.mkdir(parents=True, exist_ok=False)
    def docker(*args):
        return subprocess.run(['docker', *args], capture_output=True, timeout=45)
    validate_fixture(target, os.environ.get('AUDITPROOF_RESTORE64_DATABASE_URL', ''), False)
    info = json.loads(docker('inspect', target).stdout)[0]
    result = {'status': 'FAIL', 'limits': ['OS tmpfs error/recovery only, not actual database fsync, disk failure or power loss.']}
    stopped = False
    helper = "auditproof-phase64a-fault-" + uuid.uuid4().hex
    helper_attempted = False
    try:
        if docker('stop', '-t', '5', target).returncode:
            raise RuntimeError()
        stopped = True
        script = '''set -eu
mkdir /fault/private
chown postgres:postgres /fault/private
chmod 700 /fault/private
set +e
gosu postgres dd if=/dev/zero of=/fault/private/full bs=1048576 count=8 2>/tmp/full-error
code=$?
set -e
test "$code" -ne 0
grep -q 'No space left on device' /tmp/full-error
rm /fault/private/full
gosu postgres dd if=/dev/zero of=/fault/private/recovered bs=1024 count=1 2>/dev/null
chmod 500 /fault/private
set +e
gosu postgres sh -c 'echo x > /fault/private/denied' 2>/tmp/denied-error
code=$?
set -e
test "$code" -ne 0
grep -q 'Permission denied' /tmp/denied-error
chmod 700 /fault/private
gosu postgres sh -c 'echo recovered > /fault/private/allowed'
printf 'ENOSPC_RECOVERED\nEACCES_RECOVERED\n'
'''
        helper_attempted = True
        check = docker('run', '--name', helper, '--rm', '--pull=never', '--label', 'auditproof.fixture=phase64a', '--cpus', '2', '--memory', '128m', '--network', 'none', '--tmpfs', '/fault:rw,size=4m', '--entrypoint', 'sh', info['Image'], '-c', script)
        if check.returncode or check.stdout != b'ENOSPC_RECOVERED\nEACCES_RECOVERED\n':
            raise RuntimeError()
        result.update(status='PASS', tmpfs_bytes=4194304, enospc_observed=True, eacces_observed=True, writes_recovered=True)
    except (RuntimeError, OSError, subprocess.TimeoutExpired):
        result['error'] = 'bounded storage fault fixture failed'
    finally:
        try:
            if helper_attempted:
                inspection = docker('inspect', helper)
                if inspection.returncode == 0:
                    rows = json.loads(inspection.stdout)
                    if rows[0]['Config']['Labels'].get('auditproof.fixture') != 'phase64a' or docker('rm', '-f', rows[0]['Id']).returncode:
                        result['status'] = 'FAIL'
                        result['error'] = 'owned helper cleanup failed'
        except (OSError, subprocess.TimeoutExpired, ValueError, KeyError, IndexError):
            result['status'] = 'FAIL'
            result['error'] = 'owned helper cleanup unavailable'
        if stopped:
            try:
                result['target_restarted'] = docker('start', target).returncode == 0
            except (OSError, subprocess.TimeoutExpired):
                result['target_restarted'] = False
            if not result['target_restarted']:
                result['status'] = 'FAIL'
        (output/'result.json').write_text(json.dumps(result, indent=2)+'\n')
    return result


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--target-id', required=True)
    p.add_argument('--output', required=True, type=Path)
    a = p.parse_args()
    result = run(a.target_id, a.output)
    print(result['status'])
    raise SystemExit(0 if result['status'] == 'PASS' else 1)
