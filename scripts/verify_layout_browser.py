#!/usr/bin/env python3
"""Opt-in real Chrome layout regression; starts localhost fixture, never a DB.

Run only with local test-server/browser approval. Requires installed Go/Node/
Chrome; never installs tools or downloads packages. Actual viewport assertions
live in verify_layout_browser.mjs and the Go harness serves real embedded assets.
"""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', type=Path, required=True)
    args = parser.parse_args()
    root = Path(__file__).resolve().parents[1]
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=True)
    if any(out.iterdir()):
        parser.error('output directory must be empty; preserve earlier evidence')
    go, node = shutil.which('go'), shutil.which('node')
    if not go or not node:
        parser.error('installed project Go and Node are required')
    env = dict(os.environ, GOPROXY='off', GOSUMDB='off', GOTOOLCHAIN='local')
    with tempfile.TemporaryDirectory(prefix='auditproof-layout-') as tmp:
        markers = Path(tmp)
        env['AUDITPROOF_SYSTEM_LAYOUT_DIR'] = str(markers)
        with (out / 'go.txt').open('w') as log:
            process = subprocess.Popen(
                [go, 'test', '-p', '1', '-race', '-count=1', '-v', '-run',
                 '^TestSystemLayoutBrowser$', './internal/integration'],
                cwd=root, env=env, stdout=log, stderr=subprocess.STDOUT)
            try:
                deadline = time.monotonic() + 60
                while not (markers / 'ready.json').exists():
                    if process.poll() is not None:
                        raise RuntimeError('layout fixture ended; see go.txt')
                    if time.monotonic() > deadline:
                        raise RuntimeError('layout fixture readiness timeout')
                    time.sleep(.05)
                with (out / 'driver.txt').open('w') as driver:
                    browser = subprocess.run(
                        [node, str(root / 'scripts/verify_layout_browser.mjs'),
                         str(markers), str(out)], cwd=root, env=env,
                        stdout=driver, stderr=subprocess.STDOUT, timeout=60)
                go_exit = process.wait(timeout=15)
                result = {'browser_exit': browser.returncode, 'go_exit': go_exit}
                (out / 'result.json').write_text(json.dumps(result, indent=2) + '\n')
                print(json.dumps(result))
                return 0 if browser.returncode == go_exit == 0 else 1
            finally:
                (markers / 'done').write_text('coordinator completed\n')
                if process.poll() is None:
                    try:
                        process.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        process.terminate()
                        process.wait(timeout=5)


if __name__ == '__main__':
    raise SystemExit(main())
