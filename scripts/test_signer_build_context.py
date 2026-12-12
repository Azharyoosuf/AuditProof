#!/usr/bin/env python3
"""Build only sources selected by the signer Dockerfile; no Docker/downloads."""
import glob
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import tempfile
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[1]


def copy_build_sources(destination):
    stage = 0
    copied = 0
    for line in (ROOT / 'Dockerfile.signer').read_text().splitlines():
        parts = shlex.split(line, comments=True)
        if not parts:
            continue
        if parts[0].upper() == 'FROM':
            stage += 1
        if stage != 1 or parts[0].upper() != 'COPY':
            continue
        if len(parts) < 3 or any(x.startswith('--') for x in parts[1:]):
            raise ValueError('review changed signer COPY syntax in this harness')
        target = parts[-1]
        if Path(target).is_absolute() or '..' in Path(target).parts:
            raise ValueError('COPY target leaves isolated build context')
        folder = destination / target
        folder.mkdir(parents=True, exist_ok=True)
        for pattern in parts[1:-1]:
            if Path(pattern).is_absolute() or '..' in Path(pattern).parts:
                raise ValueError('COPY source leaves repository')
            matches = glob.glob(str(ROOT / pattern))
            if not matches:
                raise ValueError('Dockerfile COPY matches no source')
            for source in matches:
                source = Path(source)
                if (not source.is_file() or source.is_symlink()
                        or not source.resolve().is_relative_to(ROOT.resolve())):
                    raise ValueError('review nonregular Dockerfile COPY input')
                shutil.copy2(source, folder / source.name)
                copied += 1
    if not copied:
        raise ValueError('no signer source inputs discovered')


class SignerBuildContext(unittest.TestCase):
    def test_ancestor_symlink_cannot_copy_outside_repository(self):
        with tempfile.TemporaryDirectory(prefix='auditproof-copy-bound-') as tmp:
            root = Path(tmp) / 'repo'
            root.mkdir()
            outside = Path(tmp) / 'outside'
            outside.mkdir()
            (outside / 'sentinel.go').write_text('synthetic fixture')
            (root / 'linked').symlink_to(outside, target_is_directory=True)
            (root / 'Dockerfile.signer').write_text(
                'FROM test AS build\nCOPY linked/*.go ./internal/test/\n')
            destination = Path(tmp) / 'destination'
            with mock.patch.dict(copy_build_sources.__globals__, ROOT=root):
                with self.assertRaises(ValueError):
                    copy_build_sources(destination)
            self.assertFalse(any(destination.rglob('sentinel.go')))

    def test_actual_copied_source_closure_builds_offline(self):
        go = shutil.which('go')
        self.assertIsNotNone(go, 'supported project Go toolchain required')
        with tempfile.TemporaryDirectory(prefix='auditproof-signer-context-') as tmp:
            root = Path(tmp)
            copy_build_sources(root)
            env = dict(os.environ, GOPROXY='off', GOSUMDB='off',
                       GOTOOLCHAIN='local', CGO_ENABLED='0', GOOS='linux')
            result = subprocess.run(
                [go, 'build', '-trimpath', '-o', str(root / 'signer'),
                 './cmd/auditproof-signer'], cwd=root, env=env,
                capture_output=True, text=True, timeout=120)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertTrue((root / 'signer').is_file())


if __name__ == '__main__':
    unittest.main(verbosity=2)
