#!/usr/bin/env python3
"""Build a private calibration handoff from explicit source-only allowlists."""
import argparse
import hashlib
import json
from pathlib import Path
import zipfile

ROOT=Path(__file__).resolve().parents[1]
SCRIPT_NAMES={'verify_performance_calibration.py','test_performance_calibration.py','run_calibration_fixture.py','test_calibration_fixture.py'}


def selected_files(root=ROOT):
    paths=list(root.glob('*.go'))+[root/'go.mod',root/'go.sum']
    for directory in ['cmd','internal','migrations','web','testdata']:
        base=root/directory
        if base.exists():paths.extend(p for p in base.rglob('*') if p.is_file())
    paths.extend(root/'scripts'/name for name in SCRIPT_NAMES)
    paths.extend(p for p in (root/'handoff/windows-calibration').glob('*') if p.is_file())
    for name in ['LICENSE','LICENSE.md','NOTICE']:
        if (root/name).is_file():paths.append(root/name)
    answer=[]
    for p in sorted(set(paths)):
        rel=p.relative_to(root)
        if p.is_symlink() or any(x.startswith('.') or x in ['node_modules','__pycache__'] for x in rel.parts):continue
        if p.suffix in ['.pyc','.log','.dump','.pem','.key','.p12','.pfx']:continue
        if p.name in ['credentials.json','auth.json']:continue
        if rel.parts[0] in ['cmd','internal','migrations','web','testdata'] and p.suffix not in ['.go','.sql','.json','.hex','.py','.html','.css','.js','.mjs']:continue
        if p.stat().st_size>4*1024*1024:raise ValueError('unexpected large source file')
        answer.append((rel,p))
    return answer


def build(output):
    output=Path(output).resolve();output.parent.mkdir(parents=True,exist_ok=True)
    if output.exists():raise ValueError('fresh archive path required')
    files=selected_files();manifest={str(rel):hashlib.sha256(path.read_bytes()).hexdigest() for rel,path in files}
    with zipfile.ZipFile(output,'x',compression=zipfile.ZIP_DEFLATED) as z:
        for rel,path in files:z.write(path,'auditproof-calibration/'+str(rel))
        z.writestr('auditproof-calibration/SOURCE_MANIFEST.json',json.dumps(manifest,indent=2)+'\n')
        z.writestr('auditproof-calibration/AGENTS.md','''# Calibration-only handoff
Read handoff/windows-calibration/HANDOFF.md and PROMPT.md. Do not push or upload. Use only synthetic samples. Do not inspect unrelated apps/databases or request AWS/customer credentials. Get operator approval before downloads/installations, services and load. Use only uniquely owned labelled fixtures; never prune Docker. Preserve failed results and resource/measurement limits. This package intentionally omits private planning, Git history and project evidence. Do not invent missing documentation or acceptance.\n''')
        z.writestr('auditproof-calibration/.gitignore','results/\n.local/\n.env\n*.dump\n')
    return {'archive':str(output),'files':len(files),'bytes':output.stat().st_size,'sha256':hashlib.sha256(output.read_bytes()).hexdigest(),'exclusions':['.git','.local','.aws','.agents','.codex','docs','private planning','runtime credentials','customer exports'],'limitations':['Source-only allowlist, not blanket intellectual-property publication clearance.','Contains deliberately public synthetic cryptographic test vectors, not live keys.','Windows/WSL execution not verified on this Mac.']}


if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__);p.add_argument('--output',required=True,type=Path);a=p.parse_args();print(json.dumps(build(a.output),indent=2))
