# Phase6.1 secure deployment and monitoring

2026-12-13, Asia/Kolkata. Owner requested6.1 and separately approved one cached PostgreSQL18 isolated fixture/random localhost port, temporary local HTTP/TLS/browser tests, retests and cleanup. No downloads, cloud operations, existing database access, host/user/service setup, global settings, commit or push. The pre-existing dirty tree through5.5 and later planning was preserved.

## Scope and implementation

The [pre-code contract](../../../../PHASE6_DEPLOYMENT_CONTRACT.md) sets bounded acceptance. [Operations](../../../../DEPLOYMENT_OPERATIONS.md) describes exact flags, operator setup, template limits and remaining deployment responsibilities.

- Direct TLS certificate/key flags with standard-library TLS1.2 minimum. Exact HTTPS origin/Host, secure cookies, CSRF and forwarding-header boundaries remain enforced. Certificate renewal needs a controlled restart; no ACME client was added.
- Private bounded database URL file, exclusive with environment DSN; trusted ancestry, regular nonsymlink file, permissions/ownership and descriptor/path checks. Startup DB errors are sanitized.
- Explicit hardened mode requires retained trust, HTTPS/direct TLS/private DSN and verified PostgreSQL TLS or a protected explicit absolute local socket. It accepts single-endpoint PostgreSQL URIs with no weaker fallback; reference mode remains compatible and labelled. The flag is a startup guard, not production certification.
- Authenticated tenant-derived readiness verifies retained history/freshness and no pending tail. Invalid/stale/unavailable trust, pending work and reference mode return503. Database health remains a separate liveness signal. No response includes audit payloads/head/credentials or asserts independent custody.
- Local probe command uses verified HTTPS, private read credential/optional private CA, no redirects or environment proxy,10s total and4KiB response bounds, minimal output/static errors. Existing monitor credential capabilities remain explicit; no machine-scope expansion.
- A Linux systemd example and deployment/monitoring runbook document process identity, read-only inputs, secret separation, supervision, certificate renewal, alert signals and actual journal UID/mode requirements. They are not installed or executed on this macOS host.

## Verification and evidence

All14 final gates exited0. [Final checks](final/checks.json) record each actual command/exit. These include format/vet/current financial/report/layout browsers/fullserial realPG race/build/modules/frontend49/compatibility/tooling/vault-template/finish/local binaries. [Full suite](final/race-postgres.txt) and [skip classification](skips.json) preserve actual execution boundaries. Last two newly added security regression groups have an additional focused run in [extra-security-regressions](extra-security-regressions.txt); no production source changed after the final integration run began.

[Focused actual acceptance](focused-attempt3.txt) covers:

1. Real restricted PostgreSQL plus local synthetic custody readiness fresh→pending→published, stale/outage/history tamper and tenant/scope/Host denials, preserving fail-closed writes.
2. A source-built production serve process in reference TLS mode, verified CA/name, TLS1.2/1.3 positives and obsoleteTLS/wrongCA/wrongname negatives, HTTPS cookie/HSTS, Host/forwarding spoof and CSRF, actual source-built probe and graceful SIGTERM shutdown.
3. Actual restricted PostgreSQL verify-full connection and pg_stat_ssl encryption evidence. Wrong CA and wrong hostname must specifically fail certificate validation, preventing unrelated errors from becoming false passes.
4. Hardened preflight and private-file rejection cases, bad flags, unsafe ancestry/modes/symlinks/size, effective database fallback/config checks and sanitized diagnostics.

[Attempt history](attempt-notes.txt) preserves initial fixture mistakes, TLS setup recovery, review concerns and their correction. The first structural checker rejected repeatable systemd LoadCredential entries; [its failure](structural-attempt1.json) is preserved, and the checker was corrected without changing the valid template. No production guard was weakened to pass a test. Review found two new-code hardening gaps, now recorded as [BUG039–040](../../../../verification/bug-regressions.md). CA regression has a controlled isolated prior-policy [failure](ca-regression-before.txt) and current [pass](extra-security-regressions.txt). Ownership policy tests cover root/current/foreign/missing metadata; full foreign-owner OS exploitation was not attempted.

[Independent review](independent-review.txt), [source hashes](source-hashes.json), [baseline comparison](baseline-comparison.json), [structural safeguards](structural-checks.json) and [cleanup](fixture-cleanup.json) complete the evidence. Identity is an unsigned local source fingerprint against the pre6.1 dirty tree, not an attestation. Existing263baseline files include261unchanged files; only cmd/auditproof/main.go and internal/httpapi/server.go changed, plus10new scoped source/test/template files. Root cryptography, schema, finance/report production and frontend bytes remain unchanged.

## Ownership and observed environment

Root authored contract, readiness, probe/tests, template/runbook, regression records, source/evidence integration and all actual service/test execution and cleanup. deployment_transport owned CLI main/deployment helpers and tests; deployment_acceptance owned only new integration acceptance tests; deployment_review independently inspected design/source/actual results and ran pure focused tests, with no implementation edits/services. The runtime identifies root as GPT-6.1 Sol; subagents inherited the active configuration. No model/effort/token/time-saving telemetry or external assurance invented. Owner supplied authorization; no owner-authored implementation inferred.

Cached Go1.26.0 and PostgreSQL18.6 were reused. The browser result files record actual installed versions. These are test identities rather than recommendations to deploy unreviewed patch versions. A reviewer accidentally emitted the disposable fixture connection secret into internal tool output; no customer credential or public evidence file was involved. The value is excluded from evidence, and removal of that fixture invalidates it.

## Remaining gates

This is bounded6.1 acceptance. Source-built hardened retained CLI against live AWS, independent administration/custody/restart floors, actual Linux systemd/UID/mount enforcement, clean host installation, deployed certificate renewal and egress/firewall enforcement remain unverified. Real PostgreSQL client verification was exercised; server-wide refusal of all plaintext connections was not configured or claimed. The API template alone does not prove signer/publisher installation or key isolation on a deployed host. No Docker image build/runtime claim.

Current monitor credentials carry broader read/export capabilities as described in operations. Readiness is conservative and potentially expensive; no load-balancer admission reservation, readiness-only machine scope, alert-delivery system or uptime SLO is claimed. Deployment-specific storage/backup encryption, full recovery/backup/load/soak and independent appsec/crypto findings remain6.2–6.5/release/deferred gates. Postdevelopment redesign/intake and proposed AI governance remain unchanged.

Only the approved owned fixture is removed after tests/retests. Existing9containers/9volumes and the shared tool cache must remain preserved; actual cleanup inventory is linked above. No next-phase execution or new service authorization is inferred from this record.
