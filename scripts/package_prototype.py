#!/usr/bin/env python3
"""Assemble offline prototype folders and optional release archives; never publish."""
import argparse
import base64
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile

COMMANDS=('auditproof','auditproof-signer','auditproof-publisher','auditproof-vault')
TARGETS=('darwin-arm64','linux-amd64','linux-arm64')
POLICY_SHA='0bf3b1111e65c6717d6a116e96842b07f98d0c05594587d72eb137353b65c880'
TENANT='synthetic-finance-evidence'
RUN='019b0000-0000-7000-8000-000000000003'
DEMO='''#!/bin/sh
# Offline synthetic demo. Reads package files; does not start a service or write state.
set -eu
script_dir=$(CDPATH= cd -P "$(dirname "$0")" && pwd)
cd "$script_dir"
case "$(uname -s)/$(uname -m)" in
  Darwin/arm64) actual=darwin-arm64 ;;
  Linux/x86_64) actual=linux-amd64 ;;
  Linux/aarch64|Linux/arm64) actual=linux-arm64 ;;
  *) echo "Unsupported platform; choose a documented release target." >&2; exit 2 ;;
esac
if [ "$actual" != "@TARGET@" ]; then
  echo "Wrong package for this machine: package=@TARGET@ actual=$actual" >&2; exit 2
fi
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum -c SHA256SUMS
elif command -v shasum >/dev/null 2>&1; then
  shasum -a 256 -c SHA256SUMS
else
  echo "Install a trusted SHA-256 checker before running the demo." >&2; exit 2
fi
verify() {
  ./auditproof verify-financial --bundle "$1" --tenant synthetic-finance-evidence \\
    --run 019b0000-0000-7000-8000-000000000003 --keyring demo/public-keyring.json \\
    --policy-sha 0bf3b1111e65c6717d6a116e96842b07f98d0c05594587d72eb137353b65c880 --min-cycle "$2"
}
printf '\\n1. Verify the original synthetic financial evidence.\\n'
valid_output=$(verify demo/financial.json 7)
printf '%s\\n' "$valid_output"
case "$valid_output" in
  *'Due=1000 paise; applied=400 paise; variance=600 paise. Approved=true; exceptions=1; unresolved=1.'*) ;;
  *) echo "Unexpected financial result." >&2; exit 1 ;;
esac
printf '\\n2. Expect rejection of changed financial amounts.\\n'
if verify demo/tampered-financial.json 7; then
  echo "ERROR: changed evidence was accepted." >&2; exit 1
else
  code=$?
  if [ "$code" -ne 1 ]; then echo "Unexpected rejection exit: $code" >&2; exit 1; fi
fi
printf '\\n3. Expect rejection below an independently required checkpoint floor.\\n'
if verify demo/financial.json 8; then
  echo "ERROR: evidence below the required floor was accepted." >&2; exit 1
else
  code=$?
  if [ "$code" -ne 1 ]; then echo "Unexpected rejection exit: $code" >&2; exit 1; fi
fi
printf '\\nDEMO PASS: original evidence verified; changed evidence and higher-floor request rejected.\\n'
printf 'Synthetic historical evidence only; no live custody, source-truth or production-readiness claim.\\n'
'''

def sha(path):
    h=hashlib.sha256()
    with path.open('rb') as f:
        for data in iter(lambda:f.read(1024*1024),b''):h.update(data)
    return h.hexdigest()

def safe_file(root,relative):
    root=root.resolve()
    if Path(relative).is_absolute() or '..' in Path(relative).parts:raise ValueError('relative contained input required')
    path=root/relative
    if (not path.is_file() or path.is_symlink() or path.resolve()!=path.absolute()
            or not path.resolve().is_relative_to(root)):
        raise ValueError('unsafe or missing allowlisted input: '+relative)
    return path

def copy(source,relative,dest,dest_relative=None,executable=False):
    path=safe_file(source,relative);name=dest_relative or relative;target=dest/name
    if Path(name).is_absolute() or '..' in Path(name).parts or not target.resolve().is_relative_to(dest.resolve()):raise ValueError('relative contained destination required')
    target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(path,target)
    target.chmod(0o755 if executable else 0o644)

def write(root,name,text):
    path=root/name;path.parent.mkdir(parents=True,exist_ok=True);path.write_text(text);path.chmod(0o644)

def package(source,builds,materials,output,version,archives=False):
    source=source.resolve();builds=builds.resolve();materials=materials.resolve();output=output.resolve()
    if not re.fullmatch(r'v\d+\.\d+\.\d+-prototype',version):raise ValueError('explicit prototype version required')
    if output.exists() or not output.is_relative_to(source/'.local'):raise ValueError('use a fresh output within the source checkout .local directory')
    manifest=json.loads(safe_file(builds,'BUILD_MANIFEST.json').read_text())
    if not manifest['all_requested_builds_succeeded'] or not manifest['source_unchanged_during_build']:raise ValueError('incomplete candidate build')
    revision=subprocess.check_output(['git','-C',str(source),'rev-parse','HEAD']).decode().strip()
    if revision!='3790a7fbf90b7589e786bdb8e544524a24acb7be' or revision!=manifest['revision'] or subprocess.check_output(['git','-C',str(source),'status','--porcelain']).strip():raise ValueError('source must match clean build revision')
    if manifest['compiler']!='go1.26.12':raise ValueError('reviewed compiler required')
    for name,digest in manifest['source_sha256'].items():
        if sha(safe_file(source,name))!=digest:raise ValueError('source input changed')
    fixture=json.loads(safe_file(source,'internal/financeevidence/testdata/bundle.json').read_text())
    if fixture['tenant_id']!=TENANT or fixture['run_id']!=RUN:raise ValueError('unexpected synthetic fixture')
    if sha(safe_file(source,'internal/financeevidence/testdata/keyring.json'))!=POLICY_SHA:raise ValueError('unexpected public policy')
    altered=json.loads(json.dumps(fixture));run=json.loads(base64.b64decode(altered['run'],validate=True))
    if run['rows'][0]['due_paise']!='1000' or run['rows'][0]['variance_paise']!='600':raise ValueError('unexpected fixture amounts')
    run['rows'][0]['due_paise']='1001';run['rows'][0]['variance_paise']='601'
    altered['run']=base64.b64encode(json.dumps(run,separators=(',',':')).encode()).decode()
    output.mkdir(parents=True,mode=0o700);reports=[]
    for target in TARGETS:
        for line in safe_file(builds,target+'/SHA256SUMS').read_text().splitlines():
            digest,name=line.split('  ',1)
            if sha(safe_file(builds,target+'/'+name))!=digest:raise ValueError('candidate file changed')
        folder=output/('auditproof-'+version+'-'+target);folder.mkdir(mode=0o755)
        for command in COMMANDS:copy(builds,target+'/'+command,folder,command,True)
        copy(builds,target+'/BUILD_INFO.txt',folder,'BUILD_INFO.txt')
        copy(materials,'docs/verification/'+target+'.json',folder,'VERIFICATION.json')
        copy(source,'LICENSE',folder)
        for path in sorted((source/'THIRD_PARTY_NOTICES').rglob('*')):
            if path.is_file():copy(source,str(path.relative_to(source)),folder)
        write(folder,'THIRD_PARTY_NOTICES/README.md',
              '# Distributed notices\n\nThe exact upstream module and Go LICENSE/PATENTS/NOTICE files are preserved. '
              'MANIFEST.json is copied from source '+revision+' and identifies current selected modules. '
              'Historical artifact paths and development-skill provenance refer to the source repository, not to newly validated production binaries. '
              'Project code uses the root MIT LICENSE. No legal-compatibility certification is claimed.\n\n'
              'Full provenance: https://github.com/Azharyoosuf/AuditProof/tree/'+revision+'/THIRD_PARTY_NOTICES\n')
        copy(source,'internal/financeevidence/testdata/bundle.json',folder,'demo/financial.json')
        copy(source,'internal/financeevidence/testdata/keyring.json',folder,'demo/public-keyring.json')
        write(folder,'demo/tampered-financial.json',json.dumps(altered,separators=(',',':'))+'\n')
        for n,name in enumerate(['demo/invoices.csv','demo/payments.csv']):
            (folder/name).write_bytes(base64.b64decode(fixture['sources'][n]['original'],validate=True))
        pins={'tenant':TENANT,'run':RUN,'policy_sha256':POLICY_SHA,'minimum_checkpoint_cycle':7,'scope':'fixed public demo expectations, not independent real-customer policy distribution'}
        write(folder,'demo/TRUST_PINS.json',json.dumps(pins,indent=2)+'\n')
        expected={'original_exit':0,'tampered_exit':1,'minimum_cycle_8_exit':1,'due_paise':'1000','applied_paise':'400','variance_paise':'600','approved_review':True,'exception_count':1,'unresolved_count':1,'retained_events':6,'scope':'synthetic historical selected-run evidence'}
        write(folder,'demo/expected-result.json',json.dumps(expected,indent=2)+'\n')
        write(folder,'demo/README.md',
              '# Synthetic verification inputs\n\nThe original financial JSON and public keyring are exact source test vectors from '+revision+'. '
              'The CSV files are the original bytes embedded in that evidence: one fictitious INR10.00 invoice and INR4.00 payment. '
              'The changed JSON alters due and variance by one paise without changing the captured commitments. '
              'The verifier must reject it. No production key, private signing key or fixture generator is distributed.\n\n'
              'Public demo expectations are supplied separately in TRUST_PINS.json and literal CLI arguments. '
              'Bundling this synthetic public policy is a demo convenience, not independently authenticated trust distribution. '
              'Actual deployments must obtain keys, policy digest and checkpoint floors from independently trusted operator material. '
              'Approved review still has one unresolved needs_information item; verification does not pronounce the accounts clean.\n')
        script=DEMO.replace('@TARGET@',target);write(folder,'verify-demo.sh',script);(folder/'verify-demo.sh').chmod(0o755)
        for name in ['START_HERE.md','RELEASE_NOTES.md','FULL_SERVICE_SETUP.md']:
            copy(materials,'docs/'+name,folder,name)
        for path in sorted((materials/'docs/architecture').iterdir()):
            if path.suffix in {'.md','.svg','.png','.mmd'}:copy(materials,'docs/architecture/'+path.name,folder,'docs/architecture/'+path.name)
        for name in ['sample-invoices.csv','sample-payments.csv','sample-financial-oracle.json']:
            copy(source,'handoff/windows-calibration/'+name,folder,'samples/dashboard/'+name)
        write(folder,'samples/dashboard/README.md','# Separate dashboard dataset\n\nThese larger CSVs match the source synthetic dashboard walkthrough and its literal oracle. '
              'They are distinct from demo/invoices.csv and demo/payments.csv, which match the offline JSON fixture. '
              'Do not compare the two datasets as if they were one reconciliation run.\n')
        for name in ['deploy/aws-vault.template.json','deploy/systemd/auditproof-api.service.example','deploy/systemd/auditproof-api.service.d/zzzz-required.conf.example']:
            copy(source,name,folder,'config-templates/'+name)
        write(folder,'config-templates/README.md','# Operator reference templates\n\nThese are unchanged source examples, not an automatic installer. '
              'The offline demo uses none of them. The CloudFormation template provisions cloud resources only when an authorized operator explicitly deploys it; '
              'this package has not deployed or certified it. Replace placeholders and review capabilities/retention separately. '
              'Systemd examples apply to Linux and require operator identities, protected keys/configuration and a provisioned PostgreSQL18 backend.\n')
        item={'version':version,'source_commit':revision,'target':target,'compiler':manifest['compiler'],
              'build_succeeded':True,'runtime_verification':'see separately supplied verification results; cross-build alone is not runtime proof',
              'production_release_accepted':False,'prototype_scope':'offline synthetic financial-evidence verification; full service requires customer setup',
              'source_inputs_sha256':manifest['source_sha256'],'included_product_commands':list(COMMANDS),'source_CI_status':'not checked by this packaging tool; consult checks for the source revision'}
        write(folder,'RELEASE_MANIFEST.json',json.dumps(item,indent=2)+'\n')
        files=sorted(p for p in folder.rglob('*') if p.is_file())
        write(folder,'SHA256SUMS',''.join(sha(path)+'  '+path.relative_to(folder).as_posix()+'\n' for path in files))
        if archives:
            archive=output/(folder.name+'.tar.gz')
            with archive.open('wb') as raw,gzip.GzipFile(filename='',mode='wb',fileobj=raw,mtime=0) as zipped,tarfile.open(fileobj=zipped,mode='w',format=tarfile.PAX_FORMAT) as tar:
                for path in sorted(p for p in folder.rglob('*') if p.is_file()):
                    info=tarfile.TarInfo(folder.name+'/'+path.relative_to(folder).as_posix());info.size=path.stat().st_size;info.mode=0o755 if os.access(path,os.X_OK) else 0o644;info.mtime=0;info.uid=info.gid=0;info.uname=info.gname=''
                    with path.open('rb') as f:tar.addfile(info,f)
            item={'target':target,'directory':folder.name,'archive':archive.name,'sha256':sha(archive),'files':len(files)+1}
        else:item={'target':target,'directory':folder.name,'files':len(files)+1}
        reports.append(item)
    write(output,'PACKAGE_INDEX.json',json.dumps({'version':version,'source_commit':revision,'packages':reports,'published':False},indent=2)+'\n')
    archives_list=[p for p in output.iterdir() if p.is_file()]
    write(output,'SHA256SUMS',''.join(sha(p)+'  '+p.name+'\n' for p in sorted(archives_list)))
    return reports

if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    for flag in ['source','builds','materials','output']:parser.add_argument('--'+flag,type=Path,required=True)
    parser.add_argument('--version',default='v0.1.0-prototype');parser.add_argument('--archives',action='store_true');args=parser.parse_args()
    result=package(args.source,args.builds,args.materials,args.output,args.version,args.archives)
    print(json.dumps(result,indent=2))
