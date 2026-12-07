#!/usr/bin/env python3
"""Read-only Codex Stop check. Never reads transcripts, writes files or runs tests."""
import json
import os
import selectors
import time
import shutil
import subprocess
import sys
from pathlib import Path

MAX_INPUT = 1024 * 1024
MAX_FILES = 256
MAX_BYTES = 2 * 1024 * 1024


MAX_OUTPUT = 64 * 1024


def command(root, args, quiet=False):
    env = os.environ.copy()
    env.update(GIT_NO_LAZY_FETCH='1', GIT_TERMINAL_PROMPT='0')
    if args[0] == 'git':
        args = ['git', '--no-optional-locks', '-c', 'core.fsmonitor=false', *args[1:]]
    if quiet:
        return subprocess.run(args, cwd=root, env=env, stdin=subprocess.DEVNULL,
                              stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                              timeout=3, check=False)
    output = bytearray()
    deadline = time.monotonic() + 3
    with subprocess.Popen(args, cwd=root, env=env, stdin=subprocess.DEVNULL,
                          stdout=subprocess.PIPE, stderr=subprocess.DEVNULL) as process:
        try:
            with selectors.DefaultSelector() as selector:
                selector.register(process.stdout, selectors.EVENT_READ)
                while selector.get_map():
                    remaining = deadline - time.monotonic()
                    if remaining <= 0:
                        raise subprocess.TimeoutExpired(args, 3)
                    for key, _ in selector.select(remaining):
                        chunk = os.read(key.fd, 8192)
                        if not chunk:
                            selector.unregister(key.fileobj)
                            break
                        if len(output) + len(chunk) > MAX_OUTPUT:
                            raise ValueError('hook command output exceeds bounded discovery limit')
                        output.extend(chunk)
            code = process.wait(timeout=max(0.01, deadline - time.monotonic()))
            return subprocess.CompletedProcess(args, code, bytes(output))
        finally:
            if process.poll() is None:
                process.kill()
                process.wait(timeout=1)


def check(root):
    """Return short findings without echoing source lines or command output."""
    try:
        filters = command(root, ['git', 'config', '--name-only', '--null', '--get-regexp',
                                 r'^filter\..*\.(clean|process)$'])
        if filters.returncode not in (0, 1):
            return ['Cannot preflight Git filters; run checks manually.']
        if filters.stdout.strip(b'\0'):
            return ['Custom Git clean/process filters are configured; hook refuses to execute them. Run checks manually.']
        tracked = command(root, ['git', 'diff', '--name-only', '--diff-filter=ACMRT', '--ignore-submodules=all', '--no-ext-diff', '--no-textconv',
                                 '-z', 'HEAD', '--', '*.go'])
        untracked = command(root, ['git', 'ls-files', '--others', '--exclude-standard',
                                   '-z', '--', '*.go'])
        if tracked.returncode or untracked.returncode:
            return ['Cannot inspect repository changes; run formatting/whitespace checks manually.']
        names = sorted(set(tracked.stdout.split(b'\0') + untracked.stdout.split(b'\0')) - {b''})
        if len(names) > MAX_FILES:
            return ['Changed Go file count exceeds the small hook limit; run formatting checks manually.']
        paths = []
        total = 0
        for raw in names:
            path = root / raw.decode('utf-8', errors='surrogateescape')
            if path.suffix != '.go':
                continue
            # Never follow an untrusted changed symlink outside the repository.
            if path.is_symlink() or not path.resolve().is_relative_to(root.resolve()):
                return ['Changed Go path is a symlink or escapes the repository; inspect it manually.']
            if not path.is_file():
                continue
            total += path.stat().st_size
            if total > MAX_BYTES:
                return ['Changed Go bytes exceed the small hook limit; run formatting checks manually.']
            paths.append(str(path))
        issues = []
        if paths:
            formatter = shutil.which('gofmt')
            if not formatter:
                issues.append('gofmt is unavailable; formatting was not verified.')
            else:
                result = command(root, [formatter, '-l', *paths])
                if result.returncode:
                    issues.append('gofmt could not parse/check changed Go files; inspect compiler/format errors.')
                elif result.stdout.strip():
                    issues.append('Changed Go files need gofmt; format the affected files before finishing.')
        whitespace = command(root, ['git', 'diff', '--check', '--ignore-submodules=all', '--no-ext-diff', '--no-textconv', 'HEAD', '--'], quiet=True)
        if whitespace.returncode:
            issues.append('Tracked changes fail git diff --check, or the diff could not be checked.')
        return issues
    except (OSError, ValueError, subprocess.TimeoutExpired):
        return ['Formatting/whitespace hook could not complete; run the checks manually and report the limitation.']


def response(issues, already_continued=False):
    if not issues:
        return {}
    message = ' '.join(issues)
    if already_continued:
        return {'systemMessage': message + ' Hook will not loop; disclose unresolved checks in the final response.'}
    return {'decision': 'block', 'reason': message + ' Repair or explain the limitation; this hook does not run the required test suite.'}


def main():
    root = Path(__file__).resolve().parent.parent
    manual = sys.argv[1:] == ['--check']
    if manual:
        payload = {}
    else:
        try:
            raw = sys.stdin.buffer.read(MAX_INPUT + 1)
            if len(raw) > MAX_INPUT:
                raise ValueError('oversized hook input')
            payload = json.loads(raw)
            if not isinstance(payload, dict) or payload.get('hook_event_name') != 'Stop':
                raise ValueError('unexpected hook event')
        except (ValueError, UnicodeError):
            print(json.dumps({'systemMessage': 'Invalid/oversized Stop input; hook checks were not run. Run checks manually.'}))
            return
    issues = check(root)
    print(json.dumps(response(issues, payload.get('stop_hook_active') is True)))
    return 1 if manual and issues else 0


if __name__ == '__main__':
    sys.exit(main())
