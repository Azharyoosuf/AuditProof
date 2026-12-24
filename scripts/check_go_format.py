#!/usr/bin/env python3
"""Check direct Go files in registered local packages, without recursing caches."""
from pathlib import Path
import subprocess


def package_files(root, directories):
    root = root.resolve()
    files = set()
    for name in directories:
        directory = Path(name)
        if directory.is_symlink() or not directory.resolve().is_relative_to(root):
            raise ValueError('package directory escapes the source repository')
        for path in directory.glob('*.go'):
            if path.is_symlink() or not path.resolve().is_relative_to(root):
                raise ValueError('Go source path is a symlink or escapes the repository')
            files.add(path)
    return sorted(files)


def main():
    try:
        listed = subprocess.run(['go', 'list', '-f', '{{.Dir}}', './...'],
                                capture_output=True, text=True, timeout=60, check=True)
        files = package_files(Path.cwd(), listed.stdout.splitlines())
        if not files:
            raise ValueError('no local Go package files were found')
        result = subprocess.run(['gofmt', '-l', *map(str, files)],
                                capture_output=True, text=True, timeout=30)
        if result.stdout:
            print(result.stdout, end='')
        if result.stderr:
            print(result.stderr, end='')
        return 0 if result.returncode == 0 and not result.stdout.strip() else 1
    except (ValueError, OSError, subprocess.SubprocessError) as error:
        print('Go format check incomplete: ' + str(error))
        return 1


if __name__ == '__main__':
    raise SystemExit(main())
