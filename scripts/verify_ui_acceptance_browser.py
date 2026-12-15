#!/usr/bin/env python3
"""Approved opt-in real PostgreSQL/Chrome UI journey; owned real browser downloads; no DB fallback."""
import argparse
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import tempfile
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--markers', type=Path)
    args = parser.parse_args()
    if not os.environ.get('AUDITPROOF_TEST_DATABASE_URL'):
        parser.error('explicit approved disposable AUDITPROOF_TEST_DATABASE_URL required')
    root = Path(__file__).resolve().parents[1]
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=True)
    if any(out.iterdir()):
        parser.error('output must be empty; preserve earlier evidence')
    go, node = shutil.which('go'), shutil.which('node')
    if not go or not node:
        parser.error('installed Go and Node required')
    env = dict(os.environ, GOPROXY='off', GOSUMDB='off', GOTOOLCHAIN='local')
    with tempfile.TemporaryDirectory(prefix='auditproof-ui-acceptance-') as tmp:
        markers = args.markers.resolve() if args.markers else Path(tmp)
        markers.mkdir(parents=True, exist_ok=True)
        markers = markers.resolve()
        if any(markers.iterdir()):
            parser.error('markers must be empty')
        (markers / "downloads").mkdir(mode=0o700)
        env['AUDITPROOF_UI_ACCEPTANCE_BROWSER_DIR'] = str(markers)
        result = {'browser_exit': None, 'go_exit': None}
        browser = None
        with (out / 'go.txt').open('w') as log:
            process = subprocess.Popen([go, 'test', '-p', '1', '-race', '-count=1', '-v', '-run', '^TestUIAcceptanceBrowser$', './internal/integration'], cwd=root, env=env, stdout=log, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                deadline = time.monotonic() + 90
                while not (markers / 'ready.json').exists():
                    if process.poll() is not None:
                        raise RuntimeError('fixture ended; see go.txt')
                    if time.monotonic() > deadline:
                        raise RuntimeError('fixture readiness timeout')
                    time.sleep(.05)
                with (out / 'driver.txt').open('w') as driver:
                    browser = subprocess.Popen([node, str(root / 'scripts/verify_ui_acceptance_browser.mjs'), str(markers), str(out)], cwd=root, env=env, stdout=driver, stderr=subprocess.STDOUT, start_new_session=True)
                    result['browser_exit'] = browser.wait(timeout=290)
            except Exception as exc:
                result['error'] = str(exc)
            finally:
                if browser is not None:
                    # The process group belongs only to this driver and its Chrome.
                    try:
                        os.killpg(browser.pid, signal.SIGTERM)
                    except ProcessLookupError:
                        pass
                    try:
                        browser.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        os.killpg(browser.pid, signal.SIGKILL)
                        browser.wait(timeout=5)
                    try:
                        os.killpg(browser.pid, signal.SIGKILL)
                    except ProcessLookupError:
                        pass
                for profile in markers.glob('chrome-profile-*'):
                    if profile.is_dir():
                        shutil.rmtree(profile)
                if not (markers / 'done').exists():
                    (markers / 'done').write_text('FAIL\n')
                try:
                    result['go_exit'] = process.wait(timeout=60)
                except subprocess.TimeoutExpired:
                    process.terminate()
                    try:
                        result['go_exit'] = process.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        process.kill()
                        result['go_exit'] = process.wait(timeout=5)
                for name in ('run-offline-verifier.txt', 'report-offline-verifier.txt'):
                    if (markers / name).exists():
                        shutil.copy2(markers / name, out / name)
                (out / 'result.json').write_text(json.dumps(result, indent=2) + '\n')
        print(json.dumps(result))
        return 0 if result['browser_exit'] == result['go_exit'] == 0 else 1


if __name__ == '__main__':
    raise SystemExit(main())
