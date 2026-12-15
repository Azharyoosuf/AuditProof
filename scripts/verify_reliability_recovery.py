#!/usr/bin/env python3
"""Coordinate an explicitly approved, labelled PostgreSQL crash/restart fixture."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import tempfile
import threading
import time
from urllib.parse import parse_qs, unquote, urlsplit

ROOT = Path(__file__).resolve().parents[1]
LABEL = {'auditproof.fixture': 'phase62'}
LANES = {
    'publication': ('TestPublicationDatabaseRestart', 'AUDITPROOF_RECOVERY_RESTART_DIR'),
    'financial': ('TestFinancialDatabaseRestart', 'AUDITPROOF_FIN45_RESTART_DIR'),
    'report': ('TestReportDatabaseRestart', 'AUDITPROOF_REPORT62_RESTART_DIR'),
}


class CoordinatorError(RuntimeError):
    pass


def docker_json(args):
    try:
        result = subprocess.run(['docker', *args], check=False, capture_output=True,
                                text=True, timeout=15)
        if result.returncode:
            raise CoordinatorError('fixture inspection failed')
        return json.loads(result.stdout)
    except (OSError, subprocess.TimeoutExpired, ValueError):
        raise CoordinatorError('fixture inspection failed') from None


def docker_action(args):
    try:
        result = subprocess.run(['docker', *args], check=False,
                                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                timeout=20)
    except (OSError, subprocess.TimeoutExpired):
        raise CoordinatorError('fixture operation failed') from None
    if result.returncode:
        raise CoordinatorError('fixture operation failed')


def fixture_endpoint(database_url):
    try:
        parsed = urlsplit(database_url)
        if (len(database_url) > 16384 or parsed.scheme not in ('postgres', 'postgresql')
                or parsed.hostname != '127.0.0.1' or not parsed.port
                or parsed.username != 'postgres' or parsed.path != '/postgres'
                or not parsed.password or parsed.fragment
                or parse_qs(parsed.query, strict_parsing=True, keep_blank_values=True) != {'sslmode': ['disable']}):
            raise ValueError()
        return str(parsed.port)
    except (ValueError, TypeError):
        raise CoordinatorError('explicit isolated localhost fixture URL required') from None


def validate_fixture(container_id, database_url, running=True):
    if not re.fullmatch(r'[0-9a-f]{64}', container_id):
        raise CoordinatorError('full fixture container ID required')
    port = fixture_endpoint(database_url)
    try:
        inspected = docker_json(['inspect', container_id])
        if not isinstance(inspected, list) or len(inspected) != 1:
            raise CoordinatorError('fixture identity mismatch')
        info = inspected[0]
        if (info.get('Id') != container_id
                or info.get('Config', {}).get('Labels', {}).get('auditproof.fixture') != 'phase62'
                or 'PG_MAJOR=18' not in info.get('Config', {}).get('Env', [])
                or info.get('State', {}).get('Running') is not running):
            raise CoordinatorError('fixture identity, version or state mismatch')
        bindings = info.get('HostConfig', {}).get('PortBindings', {})
        expected = [{'HostIp': '127.0.0.1', 'HostPort': port}]
        if bindings != {'5432/tcp': expected}:
            raise CoordinatorError('fixture port binding mismatch')
        if running and info.get('NetworkSettings', {}).get('Ports') != {'5432/tcp': expected}:
            raise CoordinatorError('fixture active port mismatch')
        mounts = info.get('Mounts', [])
        if (len(mounts) != 1 or mounts[0].get('Type') != 'volume'
                or mounts[0].get('Destination') != '/var/lib/postgresql'
                or not mounts[0].get('RW') or not mounts[0].get('Name')):
            raise CoordinatorError('dedicated fixture volume required')
        volume = docker_json(['volume', 'inspect', mounts[0]['Name']])
        if (not isinstance(volume, list) or len(volume) != 1
                or volume[0].get('Name') != mounts[0]['Name']
                or volume[0].get('Labels', {}).get('auditproof.fixture') != 'phase62'):
            raise CoordinatorError('fixture volume ownership mismatch')
        return {'image_id': info.get('Image'), 'volume_name': mounts[0]['Name'],
                'postgres_major': 18, 'fixed_localhost_port': int(port)}
    except (AttributeError, KeyError, TypeError, IndexError):
        raise CoordinatorError('invalid fixture metadata') from None


def wait_marker(process, markers, name, deadline):
    while True:
        # A completed child cannot authorize a later destructive operation.
        if process.poll() is not None:
            raise CoordinatorError('test ended before required handshake')
        marker = markers / name
        if marker.exists():
            if marker.is_symlink() or not marker.is_file():
                raise CoordinatorError('invalid fixture handshake')
            return
        if time.monotonic() >= deadline:
            raise CoordinatorError('test handshake timed out')
        time.sleep(.025)


def wait_postgres(container_id, deadline):
    while time.monotonic() < deadline:
        try:
            result = subprocess.run(['docker', 'exec', container_id, 'pg_isready', '-U', 'postgres'],
                                    stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                    timeout=3, check=False)
            if result.returncode == 0:
                return
        except (OSError, subprocess.TimeoutExpired):
            pass
        time.sleep(.1)
    raise CoordinatorError('restarted PostgreSQL did not become ready')


def capture_log(stream, target, database_url, state):
    try:
        _capture_log(stream, target, database_url, state)
    except Exception:
        state['failed'] = True


def _capture_log(stream, target, database_url, state):
    # Discard oversized lines instead of publishing potentially split secrets.
    password = unquote(urlsplit(database_url).password or '')
    while True:
        line = stream.readline(1024 * 1024 + 1)
        if not line:
            return
        if len(line) > 1024 * 1024:
            while line and not line.endswith('\n'):
                line = stream.readline(1024 * 1024 + 1)
            target.write('[oversized test log line omitted]\n')
            state['oversized_lines'] += 1
            continue
        original = line
        line = line.replace(database_url, '[fixture URL redacted]')
        if password:
            line = line.replace(password, '[fixture password redacted]')
        line = re.sub(r'postgres(?:ql)?://[^\s\x00-\x1f"\'<>]+', '[database URL redacted]', line)
        state['redacted_lines'] += int(line != original)
        target.write(line)
        target.flush()


def stop_test(process):
    if process is None:
        return
    # The new session contains only this test invocation and its helper children.
    try:
        os.killpg(process.pid, signal.SIGTERM)
    except ProcessLookupError:
        pass
    try:
        process.wait(timeout=5)
    except subprocess.TimeoutExpired:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        process.wait(timeout=5)
    # Helpers can outlive the parent on a failed test. Address only our group.
    try:
        os.killpg(process.pid, signal.SIGKILL)
    except ProcessLookupError:
        pass


def run_recovery(container_id, lane, output, environment=None, timeout=240):
    if lane not in LANES or not 30 <= timeout <= 600:
        raise CoordinatorError('invalid recovery lane or timeout')
    environment = dict(os.environ if environment is None else environment)
    database_url = environment.get('AUDITPROOF_TEST_DATABASE_URL', '')
    output = Path(output).resolve()
    output.mkdir(parents=True, exist_ok=True)
    if any(output.iterdir()):
        raise CoordinatorError('output must be empty; preserve prior evidence')
    result = {'lane': lane, 'test': LANES[lane][0], 'status': 'FAIL', 'go_exit': None,
              'events': [], 'log_capture': {'redacted_lines': 0, 'oversized_lines': 0},
              'limits': ['Owned container SIGKILL with the same volume is not host power-loss proof.',
                         'Coordinator does not create, delete or restore containers, volumes or databases.']}
    process, pump = None, None
    kill_requested = False
    deadline = time.monotonic() + timeout
    try:
        result['fixture'] = validate_fixture(container_id, database_url)
        go = shutil.which('go', path=environment.get('PATH'))
        if not go:
            raise CoordinatorError('installed Go executable required')
        with tempfile.TemporaryDirectory(prefix='auditproof-phase62-') as private:
            markers = Path(private).resolve()
            markers.chmod(0o700)
            environment.update({LANES[lane][1]: str(markers), 'GOPROXY': 'off',
                                'GOSUMDB': 'off', 'GOTOOLCHAIN': 'local'})
            command = [go, 'test', '-p', '1', '-race', '-count=1', '-v',
                       '-timeout', str(timeout) + 's', '-run', '^' + LANES[lane][0] + '$',
                       './internal/integration']
            result['command'] = ['go', *command[1:]]
            with (output / 'go.txt').open('w') as log:
                process = subprocess.Popen(command, cwd=ROOT, env=environment,
                                           stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                                           text=True, errors='replace', start_new_session=True)
                pump = threading.Thread(target=capture_log,
                                        args=(process.stdout, log, database_url, result['log_capture']),
                                        daemon=True)
                pump.start()
                try:
                    wait_marker(process, markers, 'ready', deadline)
                    result['events'].append('ready')
                    validate_fixture(container_id, database_url)
                    if process.poll() is not None:
                        raise CoordinatorError('test ended before PostgreSQL kill')
                    kill_requested = True
                    docker_action(['kill', '--signal=KILL', container_id])
                    validate_fixture(container_id, database_url, running=False)
                    result['events'].append('postgres_sigkill')
                    (markers / 'down').write_text('down\n')
                    wait_marker(process, markers, 'down-checked', deadline)
                    result['events'].append('outage_checked')
                    validate_fixture(container_id, database_url, running=False)
                    docker_action(['start', container_id])
                    wait_postgres(container_id, min(deadline, time.monotonic() + 40))
                    validate_fixture(container_id, database_url)
                    kill_requested = False
                    result['events'].append('postgres_restarted_same_binding_volume')
                    (markers / 'restarted.json').write_text(json.dumps({'port': fixture_endpoint(database_url)}) + '\n')
                    (markers / 'restarted').write_text('restarted\n')
                    result['go_exit'] = process.wait(timeout=max(.1, deadline - time.monotonic()))
                    if result['go_exit'] != 0:
                        raise CoordinatorError('recovery test failed; see redacted go.txt')
                    pump.join(timeout=5)
                    if pump.is_alive() or result['log_capture'].get('failed'):
                        raise CoordinatorError('test log capture did not finish')
                    result['status'] = 'PASS'
                finally:
                    stop_test(process)
                    pump.join(timeout=5)
                    if pump.is_alive() or result['log_capture'].get('failed'):
                        result['status'] = 'FAIL'
                        result['error'] = 'test log capture did not finish'
    except CoordinatorError as error:
        result['status'], result['error'] = 'FAIL', str(error)
    except (OSError, subprocess.TimeoutExpired):
        result['status'], result['error'] = 'FAIL', 'coordinator process or deadline failure'
    except Exception:
        # Avoid echoing third-party exception text that may contain credentials.
        result['status'], result['error'] = 'FAIL', 'unexpected coordinator failure'
    finally:
        if process is not None:
            result['go_exit'] = process.poll()
        if kill_requested:
            try:
                validate_fixture(container_id, database_url, running=False)
                docker_action(['start', container_id])
                wait_postgres(container_id, time.monotonic() + 40)
                validate_fixture(container_id, database_url)
                result['failure_recovery'] = 'owned PostgreSQL restarted'
            except CoordinatorError:
                result['failure_recovery'] = 'owned PostgreSQL requires operator inspection'
            result['status'] = 'FAIL'
        (output / 'result.json').write_text(json.dumps(result, indent=2) + '\n')
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--container-id', required=True)
    parser.add_argument('--lane', choices=LANES, required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--timeout', type=int, default=240)
    args = parser.parse_args()
    try:
        result = run_recovery(args.container_id, args.lane, args.output, timeout=args.timeout)
    except CoordinatorError as error:
        print(str(error))
        return 1
    print(json.dumps({'lane': args.lane, 'status': result['status'], 'go_exit': result['go_exit']}))
    return 0 if result['status'] == 'PASS' else 1


if __name__ == '__main__':
    raise SystemExit(main())
