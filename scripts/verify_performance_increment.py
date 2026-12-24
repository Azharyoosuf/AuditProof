#!/usr/bin/env python3
"""Approved short 6.4b workloads in one disposable, cached PostgreSQL 18 fixture."""
import argparse
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import subprocess
import threading
import time

from verify_performance_calibration import atomic_json, enforce_sample_limits, guard


class ActiveBudget:
    """Independent abort timer; only this invocation's current process group."""
    def __init__(self, seconds):
        self.deadline = time.monotonic() + seconds
        self.lock = threading.Lock()
        self.current = None
        self.reason = None
        self.aborted = threading.Event()
        self.timer = threading.Timer(seconds, self.abort, args=('active deadline exceeded',))
        self.timer.daemon = True
        self.timer.start()

    def abort(self, reason):
        with self.lock:
            if not self.aborted.is_set():
                self.reason = reason
            self.aborted.set()
            if self.current is not None and self.current.poll() is None:
                try:
                    os.killpg(self.current.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass

    def launch(self, args, env, log, required_seconds):
        with self.lock:
            if self.aborted.is_set() or self.deadline - time.monotonic() < required_seconds:
                raise ValueError('insufficient remaining approved workload budget')
            self.current = subprocess.Popen(args, env=env, stdout=log, stderr=subprocess.STDOUT,
                                            start_new_session=True)
            return self.current

    def finished(self):
        with self.lock:
            self.current = None

    def close(self):
        self.timer.cancel()
        self.timer.join(timeout=1)


def process_tree_sample(pid):
    result = subprocess.run(['ps', '-axo', 'pid=,ppid=,rss=,pcpu='],
                            capture_output=True, text=True, timeout=3, check=True)
    rows = {}
    for line in result.stdout.splitlines():
        values = line.split()
        if len(values) == 4:
            rows[int(values[0])] = (int(values[1]), int(values[2]), float(values[3]))
    owned = {pid}
    while True:
        children = {p for p, row in rows.items() if row[0] in owned}
        enlarged = owned | children
        if enlarged == owned:
            break
        owned = enlarged
    if pid not in rows:
        return None
    return {'combined_go_rss_bytes': sum(rows[p][1] * 1024 for p in owned if p in rows),
            'process_tree_ps_cpu_percent': sum(rows[p][2] for p in owned if p in rows),
            'observed_processes': len(owned & rows.keys())}


def verify_cleanup_identity(value, cid, name, volume, token):
    labels = value['Config'].get('Labels', {})
    if (value['Id'] != cid or value['Name'].lstrip('/') != name
            or labels.get('auditproof.fixture') != 'phase64b'
            or labels.get('auditproof.run') != token
            or len(value['Mounts']) != 1
            or value['Mounts'][0].get('Type') != 'volume'
            or value['Mounts'][0].get('Name') != volume):
        raise ValueError('owned cleanup identity mismatch')


def lane_passed(exit_code, measured):
    return (exit_code == 0 and isinstance(measured, dict)
            and measured.get('status') in ('PASS', 'PASS_CALIBRATION_ONLY', 'PASS_SHORT_OBSERVATION_ONLY'))


def stop_process(child):
    if child is not None and child.poll() is None:
        try:
            os.killpg(child.pid, signal.SIGTERM)
        except ProcessLookupError:
            return
        try:
            child.wait(timeout=5)
        except subprocess.TimeoutExpired:
            os.killpg(child.pid, signal.SIGKILL)
            child.wait(timeout=5)


def run(output):
    output = output.resolve()
    output.mkdir(parents=True, mode=0o700, exist_ok=False)
    token = secrets.token_hex(12)
    name = 'auditproof-perf64b-' + token
    volume = name + '-data'
    cid = None
    volume_created = False
    child = None
    active_started = None
    budget = None
    samples_lock = threading.Lock()
    report = {'status': 'FAIL', 'scope': 'bounded Mac 6.4b increment; full phase remains open',
              'workloads': [], 'resource_samples': [], 'active_limit_seconds': 600,
              'owned_container_name': name, 'owned_volume_name': volume,
              'limits': ['Synthetic local custody; no AWS timings or independent custody.',
                         'In-process services; sampled RSS/CPU do not isolate deployed services.',
                         'Short B1 is not 60 minutes; no large-history or 24-hour proof.',
                         'Resource samples are observations, not continuous peak measurements.']}
    env = dict(os.environ, GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
               GOMAXPROCS='1', GOFLAGS='-p=1')

    def docker(args, check=True):
        value = subprocess.run(['docker', *args], capture_output=True, text=True, timeout=30)
        if check and value.returncode:
            raise ValueError('bounded Docker command failed')
        return value

    def inventory():
        return {'containers': sorted(docker(['ps', '-aq', '--no-trunc']).stdout.split()),
                'volumes': sorted(docker(['volume', 'ls', '-q']).stdout.split())}

    def persist():
        with samples_lock:
            atomic_json(output / 'coordinator.json', report)

    def checked_sample(sample):
        try:
            enforce_sample_limits(sample)
        except ValueError:
            with samples_lock:
                report['resource_samples'].append(dict(sample))
            budget.abort('disk or thermal threshold exceeded')
            persist()
            raise

    try:
        report['baseline'] = inventory()
        image = json.loads(docker(['image', 'inspect', 'postgres:18']).stdout)[0]
        if 'PG_MAJOR=18' not in image['Config']['Env']:
            raise ValueError('cached PostgreSQL 18 image required')
        report['image_id'] = image['Id']
        binary = output / 'integration.test'
        cli = output / 'auditproof'
        for target, args in [(binary, ['go', 'test', '-c', '-o', str(binary), './internal/integration']),
                             (cli, ['go', 'build', '-o', str(cli), './cmd/auditproof'])]:
            with (output / (target.name + '-build.txt')).open('w') as log:
                built = subprocess.run(args, env=env, stdout=log, stderr=subprocess.STDOUT, timeout=180)
            if built.returncode:
                raise ValueError('offline candidate compilation failed')
        report['go_version'] = subprocess.run(['go', 'version'], env=env, capture_output=True,
                                              text=True, timeout=10, check=True).stdout.strip()
        volume_created = True
        docker(['volume', 'create', '--label', 'auditproof.fixture=phase64b',
                '--label', 'auditproof.run=' + token, volume])
        with socket.socket() as bound:
            bound.bind(('127.0.0.1', 0))
            port = bound.getsockname()[1]
        password = secrets.token_urlsafe(24)
        created = docker(['run', '-d', '--pull=never', '--name', name,
                          '--label', 'auditproof.fixture=phase64b', '--label', 'auditproof.run=' + token,
                          '--cpus', '1', '--memory', '768m', '-p', f'127.0.0.1:{port}:5432',
                          '-v', volume + ':/var/lib/postgresql', '-e', 'POSTGRES_PASSWORD=' + password,
                          image['Id']])
        cid = created.stdout.strip()
        for _ in range(100):
            if docker(['exec', cid, 'pg_isready', '-U', 'postgres'], False).returncode == 0:
                break
            time.sleep(.2)
        else:
            raise ValueError('owned database did not become ready')
        env['AUDITPROOF_TEST_DATABASE_URL'] = f'postgres://postgres:{password}@127.0.0.1:{port}/postgres?sslmode=disable'
        guard(cid, env['AUDITPROOF_TEST_DATABASE_URL'])
        settings = docker(['exec', cid, 'psql', '-U', 'postgres', '-At', '-c',
                           'SHOW server_version; SHOW fsync; SHOW synchronous_commit; SHOW full_page_writes;']).stdout.splitlines()
        if len(settings) != 4 or not settings[0].startswith('18.') or settings[1:] != ['on', 'on', 'on']:
            raise ValueError('durable PostgreSQL settings required')
        report['postgres_settings'] = dict(zip(['version', 'fsync', 'synchronous_commit', 'full_page_writes'], settings))
        env['AUDITPROOF_PERF64_APPROVED'] = '1'
        env['AUDITPROOF_PERF64_CLI'] = str(cli)
        active_started = time.monotonic()
        budget = ActiveBudget(600)
        lanes = [('smoke', 'TestPerformanceCalibration', 92),
                 ('f1', 'TestPerformanceFinanceWorkflow', 150),
                 ('b1-short', 'TestPerformanceLoadIncrement', 210),
                 ('b2-burst', 'TestPerformanceLoadIncrement', 150)]
        for profile, test, timeout in lanes:
            lane = output / profile
            lane.mkdir(mode=0o700)
            lane_env = dict(env, AUDITPROOF_PERF64_EXT_DIR=str(lane),
                            AUDITPROOF_PERF64_PROFILE=profile, AUDITPROOF_PERF64_DIR=str(lane),
                            AUDITPROOF_PERF64_SECONDS='2')
            started = time.monotonic()
            item = {'profile': profile, 'status': 'RUNNING'}
            report['workloads'].append(item)
            next_extra = started
            with (lane / 'go.txt').open('w') as log:
                child = budget.launch([str(binary), '-test.run', '^' + test + '$', '-test.v',
                                       '-test.timeout', str(timeout) + 's'], lane_env, log, timeout)
                sampler_stop = threading.Event()

                def sample_process(process=child, lane_name=profile):
                    while not sampler_stop.wait(1):
                        try:
                            observed = process_tree_sample(process.pid)
                            if observed is None:
                                if process.poll() is None:
                                    budget.abort('required process resource monitor unavailable')
                                return
                            observed.update(profile=lane_name, elapsed_seconds=round(time.monotonic() - active_started, 3))
                            with samples_lock:
                                report['resource_samples'].append(observed)
                            enforce_sample_limits(observed)
                        except (ValueError, OSError, subprocess.SubprocessError):
                            budget.abort('process resource threshold or monitor failure')
                            return

                sampler = threading.Thread(target=sample_process, daemon=True)
                sampler.start()
                try:
                    while child.poll() is None:
                        now = time.monotonic()
                        if budget.aborted.is_set() or now - started >= timeout:
                            raise ValueError('approved workload deadline exceeded')
                        sample = {'profile': profile, 'elapsed_seconds': round(now - active_started, 3)}
                        if now >= next_extra:
                            guard(cid, env['AUDITPROOF_TEST_DATABASE_URL'])
                            size = docker(['exec', cid, 'du', '-sk', '/var/lib/postgresql']).stdout.split()
                            sample['postgres_data_bytes'] = int(size[0]) * 1024
                            checked_sample(sample)
                            stats = docker(['stats', '--no-stream', '--format', '{{json .}}', cid], False)
                            sample['postgres'] = json.loads(stats.stdout) if stats.returncode == 0 else {'unavailable': True}
                            if subprocess.run(['which', 'pmset'], capture_output=True).returncode == 0:
                                import re
                                thermal = subprocess.run(['pmset', '-g', 'therm'], capture_output=True, text=True, timeout=3)
                                sample['thermal_telemetry_available'] = thermal.returncode == 0
                                speed = re.search(r'CPU_Speed_Limit\s*=\s*(\d+)', thermal.stdout)
                                sample['thermal_speed_limit_percent'] = int(speed[1]) if speed else None
                                sample['thermal_warning_detected'] = any(
                                    re.search(r'warning|pressure', line, re.I)
                                    and not re.search(r'No (?:thermal|performance)', line, re.I)
                                    for line in thermal.stdout.splitlines())
                                checked_sample(sample)
                            next_extra = now + 5
                            sql = docker(['exec', cid, 'psql', '-U', 'postgres', '-At', '-c',
                                          "SELECT json_build_object('connections',(SELECT count(*) FROM pg_stat_activity),'locks',(SELECT count(*) FROM pg_locks),'wal_bytes',(SELECT wal_bytes FROM pg_stat_wal))"]).stdout.strip()
                            sample['postgres_activity'] = json.loads(sql)
                        with samples_lock:
                            report['resource_samples'].append(sample)
                        checked_sample(sample)
                        persist()
                        time.sleep(1)
                    item['exit_code'] = child.wait(timeout=5)
                    result_path = lane / 'result.json'
                    measured = json.loads(result_path.read_text()) if result_path.exists() else None
                    item['result_present'] = measured is not None
                    item['measured_status'] = measured.get('status') if isinstance(measured, dict) else None
                    item['status'] = 'PASS' if lane_passed(child.returncode, measured) else 'FAIL'
                finally:
                    sampler_stop.set()
                    sampler.join(timeout=4)
                    stop_process(child)
                    budget.finished()
                    item['seconds'] = round(time.monotonic() - started, 3)
                    child = None
                    persist()
            print(profile + ': ' + item['status'], flush=True)
        report['status'] = ('COMPLETE_BOUNDED_WORKLOADS' if not budget.aborted.is_set() and all(x['status'] == 'PASS' for x in report['workloads'])
                            else 'INCOMPLETE_OR_FAILED_WORKLOADS')
    except (ValueError, OSError, subprocess.SubprocessError, KeyboardInterrupt):
        report['error'] = 'bounded increment stopped; inspect retained lane/build logs and samples'
    finally:
        stop_process(child)
        if budget is not None:
            budget.close()
            report['abort_reason'] = budget.reason
        if active_started is not None:
            report['active_wall_seconds'] = round(time.monotonic() - active_started, 3)
        try:
            # A failed docker run may still have created the uniquely labelled container.
            candidate = docker(['inspect', cid or name], False)
            if candidate.returncode == 0:
                value = json.loads(candidate.stdout)[0]
                verify_cleanup_identity(value, cid or value['Id'], name, volume, token)
                docker(['rm', '-f', value['Id']])
                report['owned_container_removed'] = True
            else:
                report['owned_container_removed'] = cid is None
            if volume_created:
                value = json.loads(docker(['volume', 'inspect', volume]).stdout)[0]
                if value.get('Labels', {}).get('auditproof.run') != token:
                    raise ValueError('volume cleanup ownership mismatch')
                docker(['volume', 'rm', volume])
                report['owned_volume_removed'] = True
            report['after'] = inventory()
            report['baseline_preserved'] = report['after'] == report.get('baseline')
        except (ValueError, OSError, subprocess.SubprocessError, KeyError, json.JSONDecodeError):
            report['cleanup_error'] = 'owned fixture cleanup/inventory incomplete'
        for name in ['integration.test', 'auditproof']:
            (output / name).unlink(missing_ok=True)
        if report.get('cleanup_error') or not report.get('baseline_preserved'):
            report['status'] = 'FAIL'
        persist()
    print(report['status'], flush=True)
    return 0 if report['status'] == 'COMPLETE_BOUNDED_WORKLOADS' else 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--approved-fixture', action='store_true')
    parser.add_argument('--output', required=True, type=Path)
    args = parser.parse_args()
    if not args.approved_fixture:
        parser.error('separate bounded fixture/workload approval required')
    return run(args.output)


if __name__ == '__main__':
    raise SystemExit(main())
