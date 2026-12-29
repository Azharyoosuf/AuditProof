"""Capture/check selected Phase7.1 inputs; no builds, services or publication."""
import hashlib
import importlib.util
import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[5]
HERE = Path(__file__).resolve().parent
OLD = ROOT / 'docs/evidence/phase7/2026-12-26/scope/candidate-inputs.json'
RUNTIME = ROOT / 'docs/evidence/reviews/2026-12-27-shutdown-fix/runtime-retest/coordinator.json'


def digest(value):
    wire = json.dumps(value, sort_keys=True, separators=(',', ':')).encode('utf-8')
    return hashlib.sha256(wire).hexdigest()


def selected_inputs():
    spec = importlib.util.spec_from_file_location('candidate_builder', ROOT / 'scripts/build_release_candidates.py')
    builder = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(builder)
    build_paths = builder.source_files(ROOT)
    paths = set(build_paths)
    paths.update(ROOT / name for name in json.loads(OLD.read_text())['source_sha256'])
    paths.update(ROOT / name for name in (
        'docs/GETTING_STARTED.md', 'docs/PHASE7_RELEASE_CONTRACT.md', 'docs/PHASE6_SHUTDOWN_CONTRACT.md',
        'handoff/windows-calibration/HANDOFF.md', 'handoff/windows-calibration/PROMPT.md',
        'handoff/windows-calibration/RUN_COMMANDS.txt',
    ))
    # Public source tooling is supplementary; the four-command builder is unchanged.
    paths.update(p for p in (ROOT / 'scripts').rglob('*')
                 if p.suffix in ('.py', '.go', '.mjs', '.sh'))
    paths.update(p for p in (ROOT / 'deploy').rglob('*') if p.is_file())
    for p in paths:
        if (p.is_symlink() or not p.is_file() or p.resolve() != p.absolute()
                or not p.resolve().is_relative_to(ROOT)):
            raise ValueError('selected path is missing, symlinked or outside the repository')
        if any(part in ('.local', '.aws', '.git', '__pycache__') for part in p.relative_to(ROOT).parts):
            raise ValueError('private/runtime path selected')
    return ({str(p.relative_to(ROOT)): hashlib.sha256(p.read_bytes()).hexdigest()
             for p in sorted(paths)},
            sorted(str(p.relative_to(ROOT)) for p in build_paths))


def compare(old, new):
    return {
        'added': sorted(new.keys() - old.keys()),
        'changed': sorted(name for name in new.keys() & old.keys() if new[name] != old[name]),
        'removed': sorted(old.keys() - new.keys()),
    }


def main():
    if sys.argv[1:] not in (['--write'], ['--check']):
        raise ValueError('choose --write (new snapshot only) or --check (read only)')
    inputs, build_inputs = selected_inputs()
    revision = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip()
    target = HERE / 'candidate-inputs.json'
    runtime = json.loads(RUNTIME.read_text())
    if not runtime['pass'] or not runtime['actual_api_owned_deadline_exit'] or not all(
            (ROOT / name).is_file() and hashlib.sha256((ROOT / name).read_bytes()).hexdigest() == sha
            for name, sha in runtime['source'].items()):
        raise ValueError('scoped shutdown evidence no longer binds current inputs')
    if sys.argv[1] == '--check':
        report = json.loads(target.read_text())
        if (report['revision'] != revision or report['source_sha256'] != inputs
                or report['source_inputs_digest_sha256'] != digest(inputs)
                or report['source_input_count'] != len(inputs)
                or report['builder_selected_inputs'] != build_inputs
                or not report['scoped_reference_shutdown_verified']
                or report['scoped_shutdown_evidence_sha256'] != hashlib.sha256(RUNTIME.read_bytes()).hexdigest()
                or report['candidate_frozen'] or report['runtime_verified']
                or report['public_release_ready'] or report['new_artifacts_built']):
            raise ValueError('source identity or acceptance flags differ')
        print(json.dumps({'selected_inputs_match': True, 'count': len(inputs),
                          'digest': digest(inputs), 'candidate_frozen': False}))
        return
    old = json.loads(OLD.read_text())
    report = {
        'format': 'auditproof-scope-inputs-v1', 'revision': revision,
        'intent': 'Phase7.1 selected source identity refresh; not release acceptance',
        'working_tree_included': True, 'candidate_frozen': False, 'runtime_verified': False,
        'public_release_ready': False, 'new_artifacts_built': False,
        'registered_schema_version': 9,
        'compiler_observed': (HERE / 'host-go-version.txt').read_text().strip().removeprefix('go version '),
        'compiler_observation_date': '2026-12-27; direct host go version only, no new binary build',
        'scoped_reference_shutdown_verified': True,
        'scoped_shutdown_evidence_path': str(RUNTIME.relative_to(ROOT)),
        'scoped_shutdown_evidence_sha256': hashlib.sha256(RUNTIME.read_bytes()).hexdigest(),
        'intended_targets': old['intended_targets'], 'intended_commands': old['intended_commands'],
        'intended_build_settings': old['intended_build_settings'],
        'source_input_count': len(inputs), 'source_sha256': inputs,
        'source_inputs_digest_sha256': digest(inputs), 'digest_encoding': old['digest_encoding'],
        'builder_selected_inputs': build_inputs,
        'supplemental_operator_and_verification_inputs': sorted(inputs.keys() - set(build_inputs)),
        'selection': 'existing builder inputs plus historical operator/config inputs, guide/shutdown contract, public scripts, deploy examples and calibration handoff; not a binary packaging change',
        'excluded': ['private runtime/cache/key directories', 'evolving evidence/readiness/activity records',
                     'unselected repository/history content; this is not a full publication/privacy audit'],
        'comparison_to_2026_12_26': compare(old['source_sha256'], inputs),
        'historical_snapshot_sha256': hashlib.sha256(OLD.read_bytes()).hexdigest(),
        'limits': old['limits'],
    }
    # Refuse replacing an earlier identity record. Future refreshes use a new directory.
    with target.open('x') as stream:
        stream.write(json.dumps(report, indent=2, sort_keys=True) + '\n')
    print(json.dumps({'recorded_inputs': len(inputs), 'digest': digest(inputs)}))


if __name__ == '__main__':
    main()
