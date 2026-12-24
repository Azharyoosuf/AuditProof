#!/bin/sh
set -eu
# Guest-only synthetic fixture driver. Never invoke on a customer/host system.
test "${AUDITPROOF_LINUX64_APPROVED:-}" = 1
test "$(hostname)" = auditproof-64a-verification
test -f /etc/auditproof-fixture/owned
root=/var/lib/auditproof-api
for n in $(seq 1 120); do test -f "$root/ready" && break; sleep 1; done
test -f "$root/ready"
python3 - <<'PY'
from pathlib import Path
from urllib.parse import urlsplit,urlunsplit,parse_qs,urlencode
p=Path('/var/lib/auditproof-api/private/database-url');u=urlsplit(p.read_text());q=parse_qs(u.query);q['host']=['/var/run/postgresql'];p.write_text(urlunsplit((u.scheme,u.netloc.rsplit('@',1)[0]+'@',u.path,urlencode(q,doseq=True),'')))
PY
chown root:auditproof-api "$root"
chmod 750 "$root"
for d in trust aws; do
 chown -R root:auditproof-api "$root/$d"
 find "$root/$d" -type d -exec chmod 750 {} +
 find "$root/$d" -type f -exec chmod 640 {} +
done
chown -R auditproof-api:auditproof-api "$root/auth"
find "$root/auth" -type d -exec chmod 700 {} +
find "$root/auth" -type f -exec chmod 600 {} +
chown root:auditproof-api "$root/runtime-trust.json" "$root/server-cert.pem"
chmod 640 "$root/runtime-trust.json" "$root/server-cert.pem"
cp /mnt/fixture/auditproof-api.service /etc/systemd/system/auditproof-api.service
mkdir -p /etc/systemd/system/auditproof-api.service.d
cat > /etc/systemd/system/auditproof-api.service.d/zzzz-required.conf <<'EOF'
[Service]
NoNewPrivileges=yes
LoadCredential=
LoadCredential=database-url:/var/lib/auditproof-api/private/database-url
LoadCredential=tls-key:/var/lib/auditproof-api/private/tls-key.pem
PrivateNetwork=yes
ProtectSystem=strict
ProtectHome=yes
PrivateDevices=yes
PrivateTmp=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
ReadOnlyPaths=/var/lib/auditproof-api
InaccessiblePaths=/var/lib/auditproof-api/separate-signer
EOF
# Retain the unit after stop so systemd cannot discard its execution metadata.
cat > /etc/systemd/system/auditproof-verification.target <<'EOF'
[Unit]
Description=Retain AuditProof fixture exit evidence
Wants=auditproof-api.service
After=auditproof-api.service
EOF
systemctl daemon-reload
systemctl start auditproof-verification.target
pid=$(systemctl show auditproof-api -p MainPID --value)
test "$pid" -gt 1
for n in $(seq 1 30); do
 code=$(nsenter -t "$pid" -n -- curl --silent --connect-timeout 1 --max-time 2 --cacert "$root/server-cert.pem" -o /dev/null -w '%{http_code}' https://127.0.0.1:8443/healthz || true)
 test "$code" = 200 && break
 sleep 1
done
test "$code" = 200
printf 'TLS_HEALTH=200\n'
test "$(readlink /proc/1/ns/net)" != "$(readlink /proc/$pid/ns/net)"
printf 'DISTINCT_NETWORK_NAMESPACE=true\n'
grep '^NoNewPrivs:.*1$' /proc/$pid/status >/dev/null
printf 'NO_NEW_PRIVILEGES=true\n'
test "$(awk '/^Uid:/{print $2}' /proc/$pid/status)" = "$(id -u auditproof-api)"
printf 'SERVICE_UID=true\n'
grep '^CapEff:.*0000000000000000$' /proc/$pid/status >/dev/null
printf 'CAPABILITIES_EMPTY=true\n'
cred=$(tr '\000' '\n' < /proc/$pid/environ | sed -n 's/^CREDENTIALS_DIRECTORY=//p')
test -n "$cred"
nsenter -t "$pid" -m -- runuser -u auditproof-api -- test -r "$cred/database-url"
printf 'LOAD_CREDENTIAL_READABLE=true\n'
test -f "$root/separate-signer/private.key"
if nsenter -t "$pid" -m -- test -e "$root/separate-signer/private.key"; then exit 1; fi
printf 'SIGNER_MASKED=true\n'
if nsenter -t "$pid" -m -- touch "$root/readonly-probe" 2>/mnt/fixture/readonly-denial.txt; then rm -f "$root/readonly-probe"; exit 1; fi
grep -q 'Read-only file system' /mnt/fixture/readonly-denial.txt
printf 'ROOT_WRITE_DENIED_EROFS=true\n'
printf 'Authorization: Bearer %s\n' "$(cat "$root/private/probe-token")" > /etc/auditproof-fixture/header
chmod 600 /etc/auditproof-fixture/header
code=$(nsenter -t "$pid" -n -- curl --silent --connect-timeout 2 --max-time 12 --cacert "$root/server-cert.pem" -H @/etc/auditproof-fixture/header -o /dev/null -w '%{http_code}' https://127.0.0.1:8443/api/readiness)
test "$code" = 503
printf 'CUSTODY_OUTAGE_READINESS=503\n'
# A process crash is not guest/kernel power loss.
systemctl kill --signal=SIGKILL --kill-whom=main auditproof-api
for n in $(seq 1 5); do
 test "$(systemctl show auditproof-api -p ExecMainCode --value)" = 2 && break
 sleep 1
done
test "$(systemctl show auditproof-api -p ExecMainCode --value)" = 2
test "$(systemctl show auditproof-api -p ExecMainStatus --value)" = 9
test "$(systemctl show auditproof-api -p ExecMainPID --value)" = "$pid"
systemctl show auditproof-api -p ActiveState -p SubState -p MainPID -p Result \
 -p ExecMainStatus -p ExecMainCode -p ExecMainPID \
 -p ExecMainStartTimestampMonotonic -p ExecMainExitTimestampMonotonic \
 > /mnt/fixture/killed-exit-properties.txt
if python3 /mnt/fixture/check_linux_service_exit.py --expected-pid "$pid" /mnt/fixture/killed-exit-properties.txt > /mnt/fixture/killed-exit-denial.txt 2>&1; then
 exit 1
fi
printf 'KILLED_EXIT_REJECTED=true\n'
for n in $(seq 1 30); do
 next=$(systemctl show auditproof-api -p MainPID --value)
 if test "$next" -gt 1 && test "$next" != "$pid"; then
  code=$(nsenter -t "$next" -n -- curl --silent --connect-timeout 1 --max-time 2 --cacert "$root/server-cert.pem" -o /dev/null -w '%{http_code}' https://127.0.0.1:8443/healthz || true)
  test "$code" = 200 && break
 fi
 sleep 1
done
test "$code" = 200
printf 'API_CRASH_RESTART_TLS=200\n'
systemctl stop auditproof-api
systemctl show auditproof-api -p ActiveState -p SubState -p MainPID -p Result \
 -p ExecMainStatus -p ExecMainCode -p ExecMainPID \
 -p ExecMainStartTimestampMonotonic -p ExecMainExitTimestampMonotonic \
 > /mnt/fixture/exit-properties.txt
python3 /mnt/fixture/check_linux_service_exit.py --expected-pid "$next" /mnt/fixture/exit-properties.txt
systemctl stop auditproof-verification.target
touch "$root/done"
