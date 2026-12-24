# Secure deployment and local monitoring

Phase6.1 provides a bounded deployment profile and local verification. It does not install services, issue certificates, provision cloud resources or certify production readiness. Existing legacy Compose remains a reference. See the [contract](PHASE6_DEPLOYMENT_CONTRACT.md), [actual evidence](evidence/phase6/2026-12-13/deployment/README.md) and [deferred custody register](DEFERRED_SECURITY_VALIDATION.md).

## Runtime and startup modes

Use customer-managed supported maintenance patches in the existing Go1.26/PostgreSQL18 series after compatibility verification. The development tests reuse cached Go1.26.0/PostgreSQL18.6. Those test versions are observed identities rather than a security patch recommendation. No major upgrade or download is part of6.1.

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

Apply checksummed migrations through schema8 with separate migration credentials. Create restricted service logins using the established migrations/capability rules. Follow [signer operations](SIGNER_OPERATIONS.md) and [publication operations](PUBLICATION_OPERATIONS.md) to bootstrap and retain the pinned genesis before starting the retained API.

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

The example binds loopback deliberately. To expose a reviewed installation, choose a binding, firewall and ingress configuration explicitly. When proxying to direct TLS, preserve the exact Host and verify upstream certificates. Origin and HTTP request Host remain application-controlled checks. A trusted reverse proxy does not automatically supply distributed rate limiting or TLS upstream verification.

## Linux service example and isolation

[The systemd example](../deploy/systemd/auditproof-api.service.example) uses LoadCredential, a nonprivileged account/port, read-only filesystem, inaccessible signer/publisher directories, no capabilities, bounded restart backoff and resource limits. LoadCredential requires systemd247 or later. Validate with the target host's `systemd-analyze verify` and inspect actual service properties before enabling. Resource settings are initial safety bounds, not measured capacity guarantees. This macOS test environment does not establish Linux systemd execution or enforcement.

Create paths, users and private permissions through a separately authorized operator procedure. Do not copy API credentials or signing keys into images. Keep the existing .dockerignore exclusions and independent signer image. Do not launch the legacy Compose file expecting hardened retained mode.

The API needs a read-only accepted journal with the exact ownership/modes required by existing journal validation.0700/0600 journals cannot simply be mounted into unrelated service UIDs and become readable. Use an explicitly reviewed UID mapping or operator-managed verified public-artifact transfer into an API-readable copy. Never grant access to signer-private mounts, loosen private-key modes or run the API as root to work around this. Verify that journal freshness survives the selected transfer arrangement. Same-host administration and independent-custody limitations remain.

For API isolation verify an actual process cannot write auth/trust inputs, read the signing key or connect with publisher/migration capabilities. Enforce host firewall/egress separately. systemd path restrictions are not a network allowlist and cannot protect against a host administrator. Disk/backups encryption under customer-controlled keys and independently protected restart floors require deployment-specific proof.

## Monitoring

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

Provision a dedicated existing read credential for monitoring and account for all capabilities of that credential. Current named machine policy does not support events:read. A legacy reader has evidence-export capability, while a named auditor also has financial read/export scopes. This phase does not claim a new readiness-only machine identity. Protect and rotate the chosen credential accordingly; a narrower future scope needs a separate auth design. The probe performs no mutations or exports.

Configure the customer's supervisor/monitor to alert on probe failures, repeated worker exits, approaching certificate expiry, stale publication and growing backlog. Retain bounded timestamped observations without tokens, DSNs, customer data or response payloads. Existing logs use static error messages where deployment/probe failures can include secrets. Raw third-party log transports require review; no vendor telemetry is added. Automated alert delivery, uptime/soak and long-window SLO evidence remain later work.

## Verification boundaries

The new tests run a source-built production `serve` process in reference TLS mode against restricted real PostgreSQL, exercising CA/name/TLS versions, Host/forwarding, cookies/CSRF and graceful shutdown. Retained-readiness tests separately use real PostgreSQL and the existing synthetic local custody provider. Hardened configuration tests verify preflight rejection/acceptance. A separate real PostgreSQL TLS test verifies restricted-role connectivity with pg_stat_ssl and specifically rejects wrong CA and wrong hostname. This combination does not establish a full hardened-CLI/live-AWS deployment, actual Linux UID/mount enforcement, certificate-renewal deployment or independent administration. Those limits remain explicit in the evidence and release gates.

## Sources checked for this design

- [Go HTTP server TLS API](https://pkg.go.dev/net/http#Server.ServeTLS).
- [systemd248 execution and LoadCredential documentation](https://www.freedesktop.org/software/systemd/man/248/systemd.exec.html).

## Effective Linux sandbox verification — 2026-12-15

The [actual Linux guest test](evidence/phase6/2026-12-15/recovery/linux-guest/README.md) found a managed runtime drop-in resetting security directives and LoadCredential. Inspect systemctl cat/show AND actual process namespaces, NoNewPrivs, credential access and read-only write denial. Configuration presence is insufficient. Where needed, operator-review the optional deploy/systemd/auditproof-api.service.d/zzzz-required.conf.example and verify its precedence after daemon-reload. Do not edit managed host/global settings as a shortcut.

Auth authority directory/file must be service-readable0700/0600 or0400 with trusted ownership; group-readable auth is deliberately rejected. Enforce root-controlled read-only mounting to prevent runtime mutation despite service-readable ownership. Private DSN/TLS keys use LoadCredential. Keep the signer key outside API visibility. The test used a private network only to force AWS outage; do not copy that network restriction into a healthy AWS deployment without a reviewed access plan. A healthy live-AWS deployment remains deferred; clean graceful-exit status assertions were strengthened after the guest run and still need execution.
