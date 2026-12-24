#!/bin/sh
set -eu
# Disposable guest only: live AWS reads; cloud publication is budgeted by the exporter.
test "${AUDITPROOF_AWS_HEALTHY_APPROVED:-}" = 1
test "$(hostname)" = auditproof-healthy-verification
test -f /etc/auditproof-fixture/owned
root=/var/lib/auditproof-api
for n in $(seq 1 140); do
 test -f "$root/ready" && break
 if grep -q '^FAIL$' /mnt/fixture/fixture.txt; then exit 1; fi
 sleep 1
done
test -f "$root/ready"
python3 - <<'PY'
from pathlib import Path
from urllib.parse import urlsplit,urlunsplit,parse_qs,urlencode
p=Path('/var/lib/auditproof-api/private/database-url');u=urlsplit(p.read_text());q=parse_qs(u.query);q['host']=['/var/run/postgresql'];p.write_text(urlunsplit((u.scheme,u.netloc.rsplit('@',1)[0]+'@',u.path,urlencode(q,doseq=True),'')))
PY
chown root:auditproof-api "$root"
chmod 750 "$root"
chown -R root:auditproof-api "$root/trust"
chmod 750 "$root/trust"
chown -R auditproof-api:auditproof-api "$root/trust/accepted"
find "$root/trust/accepted" -type d -exec chmod 700 {} +
find "$root/trust/accepted" -type f -exec chmod 600 {} +
chmod 640 "$root/trust/keyring.json"
chown -R auditproof-api:auditproof-api "$root/auth"
find "$root/auth" -type d -exec chmod 700 {} +
find "$root/auth" -type f -exec chmod 600 {} +
mkdir -p "$root/aws"
cp /etc/auditproof-fixture/private/verifier.credentials "$root/aws/credentials"
printf '[profile verifier]\nregion = ap-southeast-2\n' > "$root/aws/config"
chown -R root:auditproof-api "$root/aws"
chmod 750 "$root/aws"
chmod 640 "$root/aws/credentials" "$root/aws/config"
chown root:auditproof-api "$root/runtime-trust.json" "$root/server-cert.pem"
chmod 640 "$root/runtime-trust.json" "$root/server-cert.pem"
cp /mnt/fixture/auditproof-api.service /etc/systemd/system/auditproof-api.service
mkdir -p /etc/systemd/system/auditproof-api.service.d
cat > /etc/systemd/system/auditproof-api.service.d/zzzz-required.conf <<'UNIT'
[Service]
NoNewPrivileges=yes
LoadCredential=
LoadCredential=database-url:/var/lib/auditproof-api/private/database-url
LoadCredential=tls-key:/var/lib/auditproof-api/private/tls-key.pem
PrivateNetwork=no
ProtectSystem=strict
ProtectHome=yes
PrivateDevices=yes
PrivateTmp=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
ReadOnlyPaths=/var/lib/auditproof-api
InaccessiblePaths=/var/lib/auditproof-api/separate-signer /etc/auditproof-fixture/private /mnt/fixture/private
UNIT
cat > /etc/systemd/system/auditproof-verification.target <<'UNIT'
[Unit]
Description=Retain healthy fixture exit metadata
Wants=auditproof-api.service
After=auditproof-api.service
UNIT
systemctl daemon-reload
systemctl start auditproof-verification.target
printf 'Authorization: Bearer %s\n' "$(cat "$root/private/probe-token")" > /etc/auditproof-fixture/read-header
printf 'Authorization: Bearer %s\n' "$(cat "$root/private/writer-token")" > /etc/auditproof-fixture/write-header
chmod 600 /etc/auditproof-fixture/*-header
request() {
 curl --silent --show-error --connect-timeout 2 --max-time 30 --cacert "$root/server-cert.pem" "$@"
}
wait_health() {
 for n in $(seq 1 20); do
  code=$(request -o /dev/null -w '%{http_code}' https://127.0.0.1:8443/healthz || true)
  test "$code" = 200 && return 0
  sleep 1
 done
 return 1
}
wait_health
pid=$(systemctl show auditproof-api -p MainPID --value)
test "$pid" -gt 1
grep '^NoNewPrivs:.*1$' /proc/"$pid"/status >/dev/null
grep '^CapEff:.*0000000000000000$' /proc/"$pid"/status >/dev/null
test "$(awk '/^Uid:/{print $2}' /proc/"$pid"/status)" = "$(id -u auditproof-api)"
test "$(stat -c %a "$root/trust/accepted")" = 700
printf 'SERVICE_IDENTITY_AND_PRIVATE_JOURNAL=true\n'
test -f "$root/separate-signer/private.key"
if nsenter -t "$pid" -m -- test -e "$root/separate-signer/private.key"; then exit 1; fi
test -f /etc/auditproof-fixture/private/credentials
if nsenter -t "$pid" -m -- test -e /etc/auditproof-fixture/private/credentials; then exit 1; fi
if grep -q '\[publisher\]' "$root/aws/credentials"; then exit 1; fi
printf 'SIGNER_AND_PUBLISHER_CREDENTIALS_EXCLUDED=true\n'
if nsenter -t "$pid" -m -- runuser -u auditproof-api -- touch "$root/trust/accepted/write-probe" 2>/mnt/fixture/readonly-denial.txt; then exit 1; fi
grep -q 'Read-only file system' /mnt/fixture/readonly-denial.txt
printf 'API_JOURNAL_WRITE_DENIED_EROFS=true\n'
code=$(request -o /dev/null -w '%{http_code}' https://127.0.0.1:8443/api/readiness)
test "$code" = 401
printf 'UNAUTHENTICATED_READINESS_DENIED=401\n'
# Preserve every attempt; a cold request must not be silently called a pass.
for n in $(seq 1 3); do
 code=$(request -H @/etc/auditproof-fixture/read-header -o "/mnt/fixture/readiness-$n.json" -w '%{http_code}' https://127.0.0.1:8443/api/readiness)
 printf 'READINESS_ATTEMPT_%s=%s\n' "$n" "$code"
 test "$code" = 200 && break
 sleep 1
done
test "$code" = 200
python3 - "$n" <<'PY'
import json,sys
r=json.load(open('/mnt/fixture/readiness-'+sys.argv[1]+'.json'))
assert r['ready'] is True and r['checkpoint_status']=='retained' and r['unanchored_count']==0
assert r['independent_custody_verified'] is False
PY
printf 'HEALTHY_AWS_READINESS=200\n'
/opt/auditproof/bin/auditproof probe --origin https://127.0.0.1:8443 --token-file "$root/private/cli-probe-token" --ca-file "$root/private/probe-ca.pem" > /mnt/fixture/probe.txt
printf 'ACTUAL_READINESS_PROBE=true\n'
code=$(request -H @/etc/auditproof-fixture/read-header -o /mnt/fixture/retained-export.json -w '%{http_code}' https://127.0.0.1:8443/api/export)
test "$code" = 200
python3 - <<'PY'
import json
b=json.load(open('/mnt/fixture/retained-export.json'));e=json.load(open('/var/lib/auditproof-api/expected.json'))
assert len(b['events'])==1 and b['events'][0]['id']==e['event_id'] and b['events'][0]['hash_chain']==e['head_hash']
PY
printf 'RETAINED_ONE_EVENT_EXPORT=200\n'
runuser -u auditproof-api -- env -i PATH=/usr/bin:/bin AWS_CONFIG_FILE="$root/aws/config" AWS_SHARED_CREDENTIALS_FILE="$root/aws/credentials" AWS_EC2_METADATA_DISABLED=true AWS_MAX_ATTEMPTS=1 GOMAXPROCS=1 AUDITPROOF_AWS_VERIFY_CONFIG="$root/runtime-trust.json" /opt/auditproof/bin/integration.test -test.v -test.run '^TestAWSHealthyVerifierOnly$' -test.timeout 35s > /mnt/fixture/verifier-only.txt 2>&1
grep -q -- '--- PASS: TestAWSHealthyVerifierOnly' /mnt/fixture/verifier-only.txt
grep -q '^PASS$' /mnt/fixture/verifier-only.txt
printf 'SEPARATE_VERIFIER_PROCESS=true\n'
: > "$root/aws/empty-credentials"
chown root:auditproof-api "$root/aws/empty-credentials"
chmod 640 "$root/aws/empty-credentials"
if runuser -u auditproof-api -- env -i PATH=/usr/bin:/bin AWS_CONFIG_FILE="$root/aws/config" AWS_SHARED_CREDENTIALS_FILE="$root/aws/empty-credentials" AWS_EC2_METADATA_DISABLED=true AWS_MAX_ATTEMPTS=1 GOMAXPROCS=1 AUDITPROOF_AWS_VERIFY_CONFIG="$root/runtime-trust.json" /opt/auditproof/bin/integration.test -test.v -test.run '^TestAWSHealthyVerifierOnly$' -test.timeout 15s > /mnt/fixture/missing-credentials.txt 2>&1; then
 exit 1
fi
grep -q -- '--- FAIL: TestAWSHealthyVerifierOnly' /mnt/fixture/missing-credentials.txt
grep -Eq 'verifier-only (configuration rejected|readback)' /mnt/fixture/missing-credentials.txt
if grep -Eq 'panic:|test timed out' /mnt/fixture/missing-credentials.txt; then exit 1; fi
printf 'VERIFIER_WITHOUT_CREDENTIALS_REJECTED=true\n'
python3 - <<'PY'
import json,subprocess
r='/var/lib/auditproof-api';e=json.load(open(r+'/expected.json'))
p=subprocess.run(['/opt/auditproof/bin/auditproof','verify-retained','--bundle','/mnt/fixture/retained-export.json','--tenant',e['tenant_id'],'--keyring',r+'/trust/keyring.json','--policy-sha',e['policy_sha256'],'--min-sequence',str(e['min_cycle'])],env={'PATH':'/usr/bin:/bin'},capture_output=True,text=True,timeout=20)
open('/mnt/fixture/offline-verifier.txt','w').write(p.stdout+p.stderr)
assert p.returncode==0
for label,tenant,floor in [('wrong-tenant','foreign-healthy',e['min_cycle']),('newer-floor',e['tenant_id'],e['min_cycle']+1)]:
 p=subprocess.run(['/opt/auditproof/bin/auditproof','verify-retained','--bundle','/mnt/fixture/retained-export.json','--tenant',tenant,'--keyring',r+'/trust/keyring.json','--policy-sha',e['policy_sha256'],'--min-sequence',str(floor)],env={'PATH':'/usr/bin:/bin'},capture_output=True,text=True,timeout=20)
 open('/mnt/fixture/offline-'+label+'.txt','w').write(p.stdout+p.stderr)
 assert p.returncode!=0
PY
printf 'OFFLINE_EXPORT_VERIFIED_WITHOUT_CLOUD_CREDENTIALS=true\n'
printf 'WRONG_TENANT_AND_NEWER_FLOOR_REJECTED=true\n'
# Remove only the fixture's protected pointer, preserving immutable files/cloud state.
mv "$root/trust/accepted/current" "$root/trust/accepted/current.held"
code=$(request -H @/etc/auditproof-fixture/read-header -o /mnt/fixture/missing-journal.json -w '%{http_code}' https://127.0.0.1:8443/api/readiness)
test "$code" = 503
code=$(request -H @/etc/auditproof-fixture/write-header -H 'Content-Type: application/json' -X POST --data '{"id":"denied-without-trust","actor":"synthetic","action":"synthetic.denied","resource":"fixture","data":{}}' -o /mnt/fixture/denied-write.json -w '%{http_code}' https://127.0.0.1:8443/api/events)
test "$code" = 409
python3 - <<'PYCODE'
import json
assert json.load(open('/mnt/fixture/denied-write.json'))['type']=='urn:auditproof:error:trusted_history_required'
PYCODE
mv "$root/trust/accepted/current.held" "$root/trust/accepted/current"
code=$(request -H @/etc/auditproof-fixture/read-header -o /mnt/fixture/recovered-readiness.json -w '%{http_code}' https://127.0.0.1:8443/api/readiness)
test "$code" = 200
printf 'MISSING_TRUST_DENIES_READINESS_AND_WRITE_THEN_RECOVERS=true\n'
systemctl stop auditproof-api
cp -p "$root/runtime-trust.json" "$root/runtime-trust.held"
python3 - <<'PY'
from pathlib import Path
import json
p=Path('/var/lib/auditproof-api/runtime-trust.json');c=json.loads(p.read_text());c['tenants'][0]['max_age_seconds']=1;p.write_text(json.dumps(c))
PY
systemctl start auditproof-api
wait_health
sleep 2
stale_confirmed=0
for n in $(seq 1 3); do
 code=$(request -H @/etc/auditproof-fixture/read-header -o "/mnt/fixture/stale-readiness-$n.json" -w '%{http_code}' https://127.0.0.1:8443/api/readiness)
 printf 'STALE_READINESS_ATTEMPT_%s=%s\n' "$n" "$code"
 if test "$code" = 503 && python3 - "$n" <<'PY'
import json,sys
r=json.load(open('/mnt/fixture/stale-readiness-'+sys.argv[1]+'.json'))
raise SystemExit(0 if r.get('checkpoint_status')=='stale' and r.get('ready') is False else 1)
PY
 then
  stale_confirmed=1
  break
 fi
 sleep 1
done
test "$stale_confirmed" = 1
code=$(request -H @/etc/auditproof-fixture/write-header -H 'Content-Type: application/json' -X POST --data '{"id":"denied-stale-trust","actor":"synthetic","action":"synthetic.denied","resource":"fixture","data":{}}' -o /mnt/fixture/stale-write.json -w '%{http_code}' https://127.0.0.1:8443/api/events)
test "$code" = 409
python3 - <<'PY'
import json
assert json.load(open('/mnt/fixture/stale-write.json'))['type']=='urn:auditproof:error:history_integrity_failed'
PY
systemctl stop auditproof-api
mv "$root/runtime-trust.held" "$root/runtime-trust.json"
systemctl start auditproof-api
wait_health
pid=$(systemctl show auditproof-api -p MainPID --value)
code=$(request -H @/etc/auditproof-fixture/read-header -o /mnt/fixture/final-readiness.json -w '%{http_code}' https://127.0.0.1:8443/api/readiness)
test "$code" = 200
printf 'STALE_TRUST_DENIES_READINESS_AND_WRITE_THEN_RECOVERS=true\n'
systemctl stop auditproof-api
systemctl show auditproof-api -p ActiveState -p SubState -p MainPID -p Result -p ExecMainStatus -p ExecMainCode -p ExecMainPID -p ExecMainStartTimestampMonotonic -p ExecMainExitTimestampMonotonic > /mnt/fixture/exit-properties.txt
python3 /mnt/fixture/check_linux_service_exit.py --expected-pid "$pid" /mnt/fixture/exit-properties.txt
systemctl stop auditproof-verification.target
touch "$root/done"
