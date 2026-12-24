# Phase6.1 secure deployment and monitoring contract

## Current status — December 21, 2026

December 19–20 bounded Linux isolation/restart/normal exit and live AWS readiness/export/recovery checks passed. A final identified release candidate, shutdown with requests in flight and representative recovery objectives remain unverified. The later dated 15s readiness/25s retained-export budgets supersede original proposal budgets; earlier pending/failure records remain historical evidence. See the [release readiness matrix](RELEASE_READINESS.md) for current gate status and evidence. This documentation consolidation runs no tests and grants no service or account authority.

## Original contract and dated amendments

The requirements and dated observations below are preserved; historical preparation statements are not current acceptance.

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

2026-12-19 availability correction supersedes the original5sreadiness/10sreadiness-probe budgets above. Actual realAWS retained validation takes9.986s and reproducibly times out at5s. Readiness is now bounded15s within existing20shandler/30sserverwrite; its CLI uses20sheaders/25stotal, liveness retains5sheaders/10stotal. All trust/auth/TLS/freshness checks remain; no cached green fallback. This permits longer outstanding readiness work and does not establish a load/SLO pass; monitor without overlap and retain6.4b load gates. [Evidence](evidence/phase6/2026-12-19/aws-healthy/README.md).

2026-12-20 retained-export correction: only retained GET /api/export (JSON andstream-v1) receives25s to allow both pre/post snapshot trust verifications. Otherhandlers keep20s; caller deadlines/cancellation remain authoritative and serverwrite30s is unchanged. No trust check/cache bypass. Local race verification passes; live exportacceptance remainspending. [Evidence](evidence/phase6/2026-12-20/export-continuation/README.md).
