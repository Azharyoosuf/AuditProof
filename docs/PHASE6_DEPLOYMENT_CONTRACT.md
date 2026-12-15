# Phase6.1 secure deployment and monitoring contract

2026-12-13. Owner authorizes6.1 and separately approves one cached PostgreSQL18 isolated container/random localhost port, temporary localhost HTTP/TLS/browser tests and cleanup. No downloads, AWS/provisioning, global settings, existing database access, commit or push. Preserve earlier dirty-tree work.

## Existing behavior and gaps

Existing API has exact origin/Host, secure cookie flags, current named authorization, DB capability checks and retained trust fail-closed writes. Listener currently lacks direct TLS, connection secrets use environment URLs, healthz is DB liveness only and Compose explicitly documents a legacy reference. Existing signer/vault roles and hash/schema bytes must remain compatible.

## Accepted bounded implementation

- Add direct TLS using standard-library TLS1.2 minimum and normal certificate verification. Provide paired --tls-cert/--tls-key flags. Validate before database/listen. Invalid pairs/cert/key must fail without leaking secret contents. Keep HTTPS exact-origin/Host semantics. No automatic certificate issuance, downloaded proxy or public deployment.
- Add optional --database-url-file to serve, mutually exclusive with AUDITPROOF_DATABASE_URL. Private bounded regular nonsymlink file, reject unsafe writable parents/files and overly broad file permissions. Sanitized failures. Existing explicit environment mode remains compatible. TLS private-key file gets equivalent safety checks. No general secret-manager dependency.
- Add --deployment-mode hardened, default reference for backward compatibility. Hardened requires retained config, HTTPS origin, valid direct TLS and certificate/key pair, private DSN file, and PostgreSQL transport using explicit sslmode=verify-full (certificate hostname verification, no weaker fallback) or absolute local Unix socket. Reference is labelled explicitly. Hardened rejects nonloopback plaintext, legacy trust and ambiguous flags before runtime. Do not claim full deployment certification from this option.
- Add authenticated GET /api/readiness using events:read and server-derived tenant, bounded context5s. Return200 only when retained trust and complete history freshness verify and pending unanchored_count is zero. Otherwise503; unavailable/invalid/stale trust must not report ready. Reference trust never means production ready. Minimal status/trust/checkpoint/custody/count metadata only, no head/payload/credentials. Preserve /healthz as DB connectivity signal. Readiness is sampled observation, not a guarantee of next write success or independent custody.
- Add a local `probe` CLI using verified HTTPS, a private existing events:read credential for readiness, no redirects,10s total timeout and4KiB response bound. Reject misleading green status, wrong trust mode, missing count and untrusted TLS. Liveness sends no credentials. Emit no response body or secret in errors/output.
- Add a retained-mode operator deployment runbook and Linux systemd example using least privilege, private credential files, direct TLS/nonprivileged port, restart backoff, immutable API inputs and signer/vault separation. Templates are examples, no host/user/service creation. Existing legacy Compose stays honestly labelled. Reuse authenticated status/readiness for local monitoring and explicit alerts; no telemetry or public metrics dependency. Record actual Linux template execution/mount/UID limits rather than inventing it on macOS.

## Acceptance before code

Unit negatives for flags, missing/unsafe/symlink/oversized secrets, secret redaction, weak DB transport, invalid TLS and configuration; actual localhost TLS server verifies valid host/CA and rejects wrong CA/name/old TLS, login cookies/Host/CSRF/forwarding spoof cases. RealPG restricted role and retained-trust readiness pass/fail/pending/fresh cases; actual source-built serve process startup/TLS/health/shutdown where fixture permits. No trust fallback on outage. Run focused tests then final gofmt/vet/fullserialrace realPG/build/modules/frontend/compatibility/tooling/template/finish/binaries. Preserve skips and initial failures. Source identities and independent review apply to final changed files. Deployment-load/crash/restore and external custody remain6.2–6.5/deferred gates.

## Ownership

Root owns httpapi readiness, contracts/templates/docs/evidence/environment/final gates. Backend transport agent owns cmd/auditproof/main.go and new deployment.go/deployment_test.go only. Test author owns new internal/integration/deployment_acceptance_test.go only and may read shared fixtures; no services independently. Independent reviewer is read-only. No schema/core/finance changes planned. Cross-boundary edits require root coordination.

Scope clarification during implementation: existing named machine policy does not grant events:read. Probe uses an existing explicitly provisioned read credential, with its actual wider capabilities disclosed in operations. No machine-policy expansion is included. Optional CA files use the same trusted private path/owner/mode checks as secrets because CA substitution can redirect credential trust.

Additional acceptance: configure TLS only inside the owned disposable PostgreSQL fixture and test actual restricted ledger connections with verify-full, wrong CA and wrong hostname. No existing database configuration is changed and no claim of enforced server-wide TLS follows.
