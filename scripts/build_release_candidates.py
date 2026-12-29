#!/usr/bin/env python3
"""Build private local candidate directories; never publish or start services."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess

TARGETS = ('darwin-arm64', 'linux-arm64', 'linux-amd64')
COMMANDS = ('auditproof', 'auditproof-signer', 'auditproof-publisher', 'auditproof-vault')
SAMPLES = ('sample-invoices.csv', 'sample-payments.csv', 'sample-financial-oracle.json')


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def source_files(root):
    paths = list(root.glob('*.go')) + [root / 'go.mod', root / 'go.sum']
    paths.extend(root / 'scripts' / name for name in
                 ('build_release_candidates.py', 'test_release_candidates.py'))
    paths.extend(root / 'handoff/windows-calibration' / name for name in SAMPLES)
    for directory in ('cmd', 'internal', 'migrations', 'web'):
        paths.extend(p for p in (root / directory).rglob('*')
                     if p.suffix in ('.go', '.sql', '.html', '.css', '.js', '.mjs', '.json'))
    for path in paths:
        if path.is_symlink() or not path.resolve().is_relative_to(root.resolve()):
            raise ValueError('candidate source path is a symlink or escapes the repository')
    return sorted(p for p in set(paths) if p.is_file())


def validate_output(root, output):
    private = root / '.local'
    if private.is_symlink() or not output.resolve().is_relative_to(private.resolve()) or output.exists():
        raise ValueError('use a new output directory within the ignored .local directory')


def copy_samples(root, destination):
    root = root.resolve()
    source = root / 'handoff/windows-calibration'
    for name in SAMPLES:
        path = source / name
        if (path.is_symlink() or not path.is_file() or path.resolve() != path.absolute()
                or not path.resolve().is_relative_to(root.resolve())):
            raise ValueError('synthetic sample allowlist path is unsafe')
        shutil.copyfile(path, destination / name)


def checksum_manifest(directory):
    files = sorted(p for p in directory.iterdir() if p.is_file() and p.name != 'SHA256SUMS')
    (directory / 'SHA256SUMS').write_text(''.join(f'{sha(p)}  {p.name}\n' for p in files))


def build(root, output, targets):
    validate_output(root, output)
    env = dict(os.environ, GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
               GOMAXPROCS='1', GOFLAGS='-p=1', CGO_ENABLED='0')
    compiler = subprocess.run(['go', 'env', 'GOVERSION'], env=env, cwd=root,
                              capture_output=True, text=True, timeout=10, check=True).stdout.strip()
    if compiler != 'go1.26.12':
        raise ValueError('use the reviewed project-local go1.26.12 toolchain')
    output.mkdir(parents=True, mode=0o700)
    sources = {str(p.relative_to(root)): sha(p) for p in source_files(root)}
    revision = subprocess.run(['git', 'rev-parse', 'HEAD'], cwd=root, capture_output=True,
                              text=True, timeout=10, check=True).stdout.strip()
    report = {'revision': revision, 'source_sha256': sources, 'compiler': compiler,
              'public_release_ready': False, 'candidate_frozen': False,
              'license_and_provenance_review': 'pending owner review', 'targets': []}
    for target in targets:
        os_name, arch = target.split('-')
        directory = output / target
        directory.mkdir(mode=0o700)
        item = {'target': target, 'build_succeeded': True, 'candidate_runtime_verified': False}
        report['targets'].append(item)
        metadata = []
        for name in COMMANDS:
            with (directory / (name + '.build.txt')).open('w') as log:
                result = subprocess.run(['go', 'build', '-mod=readonly', '-trimpath', '-o',
                                         str(directory / name), './cmd/' + name],
                                        cwd=root, env=dict(env, GOOS=os_name, GOARCH=arch),
                                        stdout=log, stderr=subprocess.STDOUT, timeout=180)
            if result.returncode:
                item['build_succeeded'] = False
                break
            info = subprocess.run(['go', 'version', '-m', str(directory / name)], env=env,
                                  capture_output=True, text=True, timeout=10, check=True).stdout.splitlines()
            metadata.append(name + ': ' + info[0].rsplit(': ', 1)[-1] + '\n' + '\n'.join(info[1:]))
        if item['build_succeeded']:
            copy_samples(root, directory)
            (directory / 'BUILD_INFO.txt').write_text('\n\n'.join(metadata) + '\n')
            (directory / 'START_HERE.md').write_text('''# AuditProof local build candidate

This directory is a local, unfrozen candidate, not a published or production-approved release.
It contains the API/offline-verifier, isolated signer, publisher and vault operator binaries,
plus synthetic CSV examples and a literal financial oracle. No credentials, private keys,
customer records, runtime databases or future business-planning documents are included.

PostgreSQL18 and operator-owned identities, signing/trust material and storage are required
for the full retained service. These are not bundled. Start with the matching source
checkout's docs/GETTING_STARTED.md for ordered migration, identity, MFA, signer and
retained-storage preparation. Its optional prepare-trust-inputs helper is source tooling,
not a fifth runtime service or a bundled executable. Supporting runbooks are
DEPLOYMENT_OPERATIONS.md, ACCESS_OPERATIONS.md, MFA_OPERATIONS.md,
SIGNER_OPERATIONS.md and PUBLICATION_OPERATIONS.md under docs/;
docs/DEMO_WALKTHROUGH.md explains the synthetic demo. An MFA-required installation
needs explicit MFA configuration and operator enrollment; hardened mode alone does
not enable MFA. Do not treat the illustrative legacy Compose setup as proof of
independent custody. The full retained demo needs approved usable storage; these
files do not replace that prerequisite or establish an executed clean installation.

Check SHA256SUMS before use. BUILD_INFO.txt records compiler/dependency metadata;
it is not a vulnerability scan or license certification. Platform build success does not
prove clean-install/runtime compatibility. Windows native binaries are not included;
the separate WSL handoff is not evidence of native Windows support.

Open gates: burst recovery, original long-load/large-history/soak workloads, independent
custody/administration, final clean-install/release regression, source/dependency license
and publication privacy review. No license decision, upload, tag, commit or push is made.
''')
            (directory / 'CANDIDATE.json').write_text(json.dumps(
                {'revision': revision, 'target': target, 'compiler': compiler,
                 'public_release_ready': False, 'candidate_runtime_verified': False,
                 'scope': 'locally compiled binaries and allowlisted synthetic samples'}, indent=2) + '\n')
            checksum_manifest(directory)
        print(target + ': ' + ('BUILD_PASS_RUNTIME_UNVERIFIED' if item['build_succeeded'] else 'BUILD_FAILED'), flush=True)
    report['source_unchanged_during_build'] = sources == {
        str(p.relative_to(root)): sha(p) for p in source_files(root)}
    report['all_requested_builds_succeeded'] = all(x['build_succeeded'] for x in report['targets'])
    (output / 'BUILD_MANIFEST.json').write_text(json.dumps(report, indent=2) + '\n')
    return 0 if report['all_requested_builds_succeeded'] and report['source_unchanged_during_build'] else 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', required=True, type=Path)
    parser.add_argument('--target', action='append', choices=TARGETS)
    args = parser.parse_args()
    try:
        return build(Path.cwd().resolve(), args.output.resolve(), args.target or list(TARGETS))
    except (ValueError, OSError, subprocess.SubprocessError) as error:
        print('Candidate build incomplete: ' + str(error))
        return 1


if __name__ == '__main__':
    raise SystemExit(main())
