# Secure deployment and local monitoring

Phase6.1 provides a bounded deployment profile and local verification. It does not install services, issue certificates, provision cloud resources or certify production readiness. Existing legacy Compose remains a reference. See the [contract](PHASE6_DEPLOYMENT_CONTRACT.md), [actual evidence](evidence/phase6/2026-12-13/deployment/README.md) and [deferred custody register](DEFERRED_SECURITY_VALIDATION.md).

## Runtime and startup modes

For current builds, provision Go 1.26.12 as described in [security toolchain](SECURITY_TOOLCHAIN.md); the ignored owner-local compiler is absent from a fresh clone. PostgreSQL 18 remains required. Earlier Phase6.1 tests used Go1.26.0/PostgreSQL18.6; those are historical observations, not current toolchain recommendations. Use customer-managed supported PostgreSQL maintenance patches after compatibility verification. Follow [getting started](GETTING_STARTED.md) for ordered setup; no major upgrade or download is authorized by this document.

`serve --deployment-mode reference` preserves existing development/proxy compatibility. The startup log labels this explicitly. HTTPS origin alone does not enable TLS. Without certificate flags the reference listener is HTTP and needs a correctly isolated operator TLS ingress. Forwarded headers never change authorization or cookie trust. Keep plaintext listeners on loopback or an independently protected private network. This profile does not enforce a production network boundary.

`serve --deployment-mode hardened` requires all of the following before database startup or listening:

- Exact HTTPS origin, matching client Host, direct TLS certificate/key pair and explicit retained configuration. Invalid retained configuration has no legacy fallback.
- A private database URL file, mutually exclusive with AUDITPROOF_DATABASE_URL. Files are bounded16KiB; allow a single terminal newline, reject embedded newlines/NUL. Parent ancestry must be trusted and nonsymlink except documented platform aliases. Immediate directory must be owner-only, typically0700; read-only0500 is also permitted. Secret files must be root/current-service-owned0400 or0600 and regular/nonsymlink. TLS key and optional probe CA use equivalent checks. Unsupported ownership platforms fail closed.
- Explicit single-endpoint PostgreSQL URI. A network connection needs `sslmode=verify-full`, an appropriate trusted CA and certificate hostname match. The effective pgx configuration must retain certificate verification and have no alternate fallback. Keyword DSNs, service indirection and multihost URIs are outside the initial hardened profile.
- A local Unix socket may instead use an explicit absolute socket directory in the URI host parameter and explicit `sslmode=disable`. Protect socket directory ownership, peer identity and restricted DB login. This exception is for local sockets, never remote plaintext TCP.

Do not put DSNs, passwords or bearer values in shell command arguments, examples, screenshots or evidence. Populate credential files through the customer's protected provisioning process. The API needs no migration administrator, signer private key or publisher write credentials. Retained runtime trust includes only verifier access. Existing signer/publisher commands retain their documented credential mechanisms and require their own protected process environment. This increment does not convert every CLI secret to file input.

## HSTS subdomain opt-in

HTTPS retains a one-year HSTS max-age. `serve --hsts-include-subdomains` additionally sends `includeSubDomains`; default off, rejected for HTTP before startup. Enable only after confirming HTTPS coverage for descendants of the configured hostname. It does not impose policy on unrelated parent/sibling domains or establish ASVS compliance. Embedding uses `httpapi.Config.HSTSIncludeSubDomains`. No DNS/certificate/proxy settings change automatically. Browsers may cache this policy; plan descendant-host compatibility and rollout before enabling it.

## Operator preparation and command

Apply checksummed migrations through schema009 (version 9) with separate migration credentials. Create restricted service logins using the established migrations/capability rules. Follow [signer operations](SIGNER_OPERATIONS.md) and [publication operations](PUBLICATION_OPERATIONS.md) to bootstrap and retain the pinned genesis before starting the retained API.

Choose human authentication separately from deployment mode. Neither `reference` nor `hardened` enables MFA automatically. For MFA-required operation, complete [MFA setup and enrollment](MFA_OPERATIONS.md), including the separate MFA-admin login, protected state key, matching live policy marker/RP ID/origin and startup flags. Token-only operation is a reference authentication choice; do not treat the hardened listener as evidence of MFA.

Provision certificate chain and private key, exact DNS origin and network policy. Publicly exposed deployments need certificate expiry monitoring, a renewal procedure and upstream admission/rate controls. Direct TLS acceptsTLS1.2 or newer. Certificate/key files are loaded at startup; renewal requires a controlled restart and invalidates process-local sessions. Test renewed certificates before replacing them. No automatic renewal is implemented.

Example paths below are operator placeholders. The example is not a runnable installer.

```sh
bin/auditproof serve --deployment-mode hardened \
  --addr 127.0.0.1:8443 --origin https://auditproof.example.invalid:8443 \
  --config /etc/auditproof-api/auth \
  --retained-config /etc/auditproof-api/runtime-trust.json \
  --database-url-file /etc/auditproof-api/private/database-url \
  --tls-cert /etc/auditproof-api/server-cert.pem \
  --tls-key /etc/auditproof-api/private/tls-key.pem
```

The example omits MFA flags and is a deployment placeholder, not a complete MFA-required command. After the MFA procedure, add `--mfa-required --mfa-rp-id auditproof.example.invalid --mfa-key-file /etc/auditproof-api/private/mfa.key` with the exact matching policy/realm configuration. The MFA state key is separate from the signer private key.

The example binds loopback deliberately. To expose a reviewed installation, choose a binding, firewall and ingress configuration explicitly. When proxying to direct TLS, preserve the exact Host and verify upstream certificates. Origin and HTTP request Host remain application-controlled checks. A trusted reverse proxy does not automatically supply distributed rate limiting or TLS upstream verification.

## Linux service example and isolation

[The systemd example](../deploy/systemd/auditproof-api.service.example) uses LoadCredential, a nonprivileged account/port, read-only filesystem, inaccessible signer/publisher directories, no capabilities, bounded restart backoff and resource limits. LoadCredential requires systemd247 or later. Validate with the target host's `systemd-analyze verify` and inspect actual service properties before enabling. Resource settings are initial safety bounds, not measured capacity guarantees. This macOS test environment does not establish Linux systemd execution or enforcement.

Create paths, users and private permissions through a separately authorized operator procedure. Do not copy API credentials or signing keys into images. Keep the existing .dockerignore exclusions and independent signer image. Do not launch the legacy Compose file expecting hardened retained mode.

The API needs a read-only accepted journal with the exact ownership/modes required by existing journal validation.0700/0600 journals cannot simply be mounted into unrelated service UIDs and become readable. Use an explicitly reviewed UID mapping or operator-managed verified public-artifact transfer into an API-readable copy. Never grant access to signer-private mounts, loosen private-key modes or run the API as root to work around this. Verify that journal freshness survives the selected transfer arrangement. Same-host administration and independent-custody limitations remain.

For API isolation verify an actual process cannot write auth/trust inputs, read the signing key or connect with publisher/migration capabilities. Enforce host firewall/egress separately. systemd path restrictions are not a network allowlist and cannot protect against a host administrator. Disk/backups encryption under customer-controlled keys and independently protected restart floors require deployment-specific proof.

## Monitoring

### Shutdown and exit classification

The API retains a ten-second HTTP drain window after a stop signal. Requests remain live during that window. Once HTTP shutdown returns, remaining requests are cancelled and HTTP connections plus the ledger/MFA pools receive one shared three-second cleanup budget. Exhausted grace, HTTP-close failure or incomplete cleanup produces a nonzero exit; it is not reported as a clean stop. Timers do not provide hard real-time guarantees, so keep supervisor headroom rather than configuring it to kill at the drain boundary. The example fifteen-second supervisor limit was unchanged by this correction.

Controlled Linux reference-mode verification observed normal draining/restart/exact retry and application-owned deadline exit at about10.05s without supervisor SIGKILL. This is not final hardened-retained/TLS/active-MFA shutdown acceptance. See the [shutdown contract](PHASE6_SHUTDOWN_CONTRACT.md) and [before/after evidence](evidence/reviews/2026-12-27-shutdown-fix/README.md). An interrupted response can still follow a committed transaction: inspect/retry the same immutable request ID/body. A nonzero process result or cleanup timeout alone is not proof of rollback completion.

Keep three signals separate:

- `/healthz` checks bounded database connectivity. It is unauthenticated and discloses no tenant details. It is not trust readiness or a user-journey availability measurement.
- `/api/readiness` requires events:read and derives tenant from the credential. It returns200 only for freshly validated retained history with no unanchored tail; reference mode, pending work, invalid/stale trust or unavailable dependencies return503. It emits minimal status/counts and never asserts independent custody.
- Authenticated `/api/status` and worker/signer exit state support investigation. A successful readiness sample does not reserve admission or guarantee the next write. Publication freshness and financial workflow availability require their own observations.

Readiness is a conservative alert signal. Do not automatically remove every instance from service because publication is pending. Liveness and backlog are different conditions. It verifies history and contacts custody, so probe conservatively, for example every30seconds initially, with no overlapping probes per tenant. Tune against6.4 measurements and the customer's freshness policy. There is no cached green fallback.

```sh
bin/auditproof probe --origin https://auditproof.example.invalid:8443 \
  --mode readiness --token-file /etc/auditproof-monitor/private/token
bin/auditproof probe --origin https://auditproof.example.invalid:8443 --mode liveness
```

For a private CA add `--ca-file /etc/auditproof-monitor/private/ca.pem`. The CA file and its immediate directory deliberately follow private-file rules because changing the trust anchor could expose the token. Never disable certificate validation. Probe rejects redirects and bounds response bodies to4KiB. Retained GET `/api/export` has a25-second handler budget for its two trust checks; other routes keep20seconds. Readiness has a15-second server budget; its CLI allows20seconds for response headers and25seconds total. Liveness retains5-second response headers and10seconds total. It emits only the probe kind and success status. Failure returns a static error and nonzero exit. Liveness never sends credentials. Host proxy environment variables do not configure this client.

The bearer-token readiness example above applies to token-only installations. Provision a dedicated existing read credential there and account for all its capabilities: a legacy reader has evidence-export capability, while a named auditor also has financial read/export scopes. **MFA-required mode rejects human/legacy bearer requests, so the readiness CLI cannot authenticate in that mode.** Current named machine policy does not support events:read and is not a workaround. Use an enrolled authenticated same-origin browser session to GET `/api/readiness` (see [getting started](GETTING_STARTED.md)); liveness CLI needs no token and remains available. No noninteractive MFA readiness credential is implemented. Do not disable MFA or expand scopes to enable a probe. A narrower future monitoring identity needs a separate authorization design. The probe performs no mutations or exports.

Configure the customer's supervisor/monitor to alert on probe failures, repeated worker exits, approaching certificate expiry, stale publication and growing backlog. Retain bounded timestamped observations without tokens, DSNs, customer data or response payloads. Existing logs use static error messages where deployment/probe failures can include secrets. Raw third-party log transports require review; no vendor telemetry is added. Automated alert delivery, uptime/soak and long-window SLO evidence remain later work.

## Verification boundaries

The new tests run a source-built production `serve` process in reference TLS mode against restricted real PostgreSQL, exercising CA/name/TLS versions, Host/forwarding, cookies/CSRF and graceful shutdown. Retained-readiness tests separately use real PostgreSQL and the existing synthetic local custody provider. Hardened configuration tests verify preflight rejection/acceptance. A separate real PostgreSQL TLS test verifies restricted-role connectivity with pg_stat_ssl and specifically rejects wrong CA and wrong hostname. This combination does not establish a full hardened-CLI/live-AWS deployment, actual Linux UID/mount enforcement, certificate-renewal deployment or independent administration. Those limits remain explicit in the evidence and release gates.

## Sources checked for this design

- [Go HTTP server TLS API](https://pkg.go.dev/net/http#Server.ServeTLS).
- [systemd248 execution and LoadCredential documentation](https://www.freedesktop.org/software/systemd/man/248/systemd.exec.html).

## Effective Linux sandbox verification — 2026-12-15

The [actual Linux guest test](evidence/phase6/2026-12-15/recovery/linux-guest/README.md) found a managed runtime drop-in resetting security directives and LoadCredential. Inspect systemctl cat/show AND actual process namespaces, NoNewPrivs, credential access and read-only write denial. Configuration presence is insufficient. Where needed, operator-review the optional deploy/systemd/auditproof-api.service.d/zzzz-required.conf.example and verify its precedence after daemon-reload. Do not edit managed host/global settings as a shortcut.

Auth authority directory/file must be service-readable0700/0600 or0400 with trusted ownership; group-readable auth is deliberately rejected. Enforce root-controlled read-only mounting to prevent runtime mutation despite service-readable ownership. Private DSN/TLS keys use LoadCredential. Keep the signer key outside API visibility. The test used a private network only to force AWS outage; do not copy that network restriction into a healthy AWS deployment without a reviewed access plan. That December15 observation was superseded by [December19 Linux isolation/normal-exit checks](evidence/phase6/2026-12-19/linux-deployment/README.md), [December20 healthy local API/live-AWS checks](evidence/phase6/2026-12-20/export-continuation/README.md) and [December27 corrected reference-mode in-flight drain/deadline checks](evidence/reviews/2026-12-27-shutdown-fix/README.md). These are dated bounded observations, not current healthy AWS access or final-candidate acceptance. Hardened retained/systemd/active-MFA in-flight behavior, independent custody and representative recovery objectives remain open.
