# Phase 6.4a — current-candidate Linux deployment verification

2026-12-19, Asia/Kolkata. **The bounded local Linux deployment, isolation, process-restart and normal-exit checks pass. Full Phase6.4a acceptance remains open for healthy AWS retained readiness and independently administered recovery/custody.** Earlier backup/PITR demonstrations remain separately dated evidence; they were not rerun here.

## Authorization and environment

Owner resumed6.4a and approved the proposed disposable Linux setup with “go”. One guest at a time,2CPUs/1GiB/8GiB, guest-only PostgreSQL18 installation, synthetic local HTTP/TLS/database fixtures, deliberate API SIGKILL/restart, and removal of owned resources. No AWS operations, host installs/configuration changes, existing database access, commit or push. Three sequential attempts are retained below; every guest was deleted before the next attempt.

Ubuntu24.04 arm64, systemd255 and PostgreSQL18.7 from signed PGDG packages. OrbStack reports **LXC/shared kernel**. Actual cgroup memory.max=1073741824 and cpu.max=200000/100000. Guest was isolated, SSH-agent forwarding disabled, only invocation-owned stage mounted. API ran with MemoryMax536870912, TasksMax128 and LimitNOFILE4096; these are configured bounds, not performance measurements. Database access used the restricted application credential over a local Unix socket; this run does not establish network database TLS. [Identity](guest-identity.txt), [installation/version](guest-install.txt), [effective unit](effective-unit.txt).

Both Linux executables were compiled locally with Go1.26.12/CGO0/arm64 from HEAD05b3a89 plus the existing working tree. [API metadata](api-build-metadata.txt), [test metadata](test-build-metadata.txt), [source fingerprints](source-hashes.json). No Go/module/application code changed during this task; [scope comparison](scope-check.json). The new changes are verification tooling, its Makefile integration and evidence.

## Actual observed checks

[Driver transcript](driver.txt) records12 affirmative markers: TLS health200, distinct network namespace, NoNewPrivs, correct service UID, empty effective capabilities, readable loaded credential, existing outside signer key masked inside, root write rejected with EROFS, custody-outage readiness503, killed exit rejected, API crash/restart TLS200, and successful normal stop.

[Clean-exit snapshot](clean-exit-properties.txt) identifies restarted PID5595, nonzero ordered monotonic start/exit timestamps, ExecMainCode1, status0, Resultsuccess, MainPID0 and inactive/dead. The driver checks that PID against the restarted process it observed healthy. [Killed snapshot](killed-exit-properties.txt) identifies original PID5530/code2/status9; the same [checker rejects it](killed-exit-denial.txt). This proves normal successful process termination, **not active-request draining**.

[Fixture test](fixture.txt): TestLinuxDeploymentFixture PASS,13.56s, no skip; nonempty synthetic financial/report state and restricted database setup remain alive until driver completion, then clean up. This is one opt-in deployment fixture, not a new full Go/race/browser/recovery suite. [Final result](result.json).

## Failures, correction and regression protection

- Preflight independent review caught temporary-runner newline escaping and partial-creation cleanup gaps; fixed before execution. These were preparation findings, not product defects.
- [Attempt1](attempt1/result.json): guest created, OrbStack rejected unsupported `run --` syntax, so no guest setup/test occurred. Exact guest removed/baseline restored; syntax corrected.
- [Attempt2](attempt2/result.json): TLS/isolation/outage/restart passed, but the original stop oracle failed because queried ExecMainCode was0 despite successful stop. [Properties/journal](attempt2/failure-unit.txt). Unit garbage collection is a plausible explanation; underlying systemd behavior was not separately isolated. The exporter never completed and was terminated during cleanup, so this attempt is not a fixture pass.
- BUG062: retain the unit through an active fixture-only target, capture a single execution snapshot, require exact process identity/nonzero timestamps/normal zero-status exit. Reject default metadata instead of allowing0. Permanent checker regressions cover the observed default code, wrong/missing PID, bad timestamps, abnormal/nonzero/running state and duplicates; live SIGKILL rejection provides a real negative. The target is stopped after evidence capture, and the guest is subsequently removed.
- `make tooling-test`:103 unittest methods PASS with project-local cache. The initial run hit a sandbox denial reading default Go build cache; [failure](tooling-sandbox-attempt.txt) and [successful rerun](tooling-test.txt) are preserved. Some fake-output self-tests intentionally print FAIL; the actual tooling command exited0. Shell syntax also passes.

## Execution and evidence identity

Commands used patched `.local/toolchains/go1.26.12/bin/go`, GOTOOLCHAIN=local/GOPROXY=off/GOMAXPROCS1; cross-build commands were `go build -p 1 -o <stage>/auditproof ./cmd/auditproof` and `go test -p 1 -c -o <stage>/integration.test ./internal/integration` with GOOSlinux/GOARCHarm64/CGO_ENABLED0. Guest fixture command: `integration.test -test.v -test.run '^TestLinuxDeploymentFixture$' -test.timeout 230s`; guarded driver: `AUDITPROOF_LINUX64_APPROVED=1 sh /mnt/fixture/verify_linux_service.sh`. [Executed coordinator recipe](runner.py.txt) retains actual setup/timeout/cleanup logic; it is evidence, not standing permission to execute it. Final structural checks are in [final-checks.json](final-checks.json).

Raw private inventory identities remain in ignored local evidence. Public result replaces unrelated resource identities with counts and canonical-set SHA256 values; all3 attempts compare complete raw inventories and preserve9containers/9volumes and zero pre-existing/final machines. No invocation guest remains. Source fingerprints and binary hashes are local unsigned provenance, not a release attestation. [Independent review](independent-review.txt).

## Remaining boundaries

The real production CLI used synthetic AWS configuration and denied egress; readiness503 is required, not a healthy AWS pass. Healthy authenticated retained readiness200 with intended deployment identities, independent vault/archive/decryption-key administration and the deferred security checks still require separately approved environments. Guest/kernel crash, host power loss, DB fsync failure, physical-disk/controller durability, in-flight shutdown completion, operational-scale RPO/RTO, load/soak, remote CI and production-image execution are not proved here. No OWASP compliance/external-security/release certification. Phase6.4b/6.5/final R1–R6 gates are unchanged.

Root owned execution, bounded tooling changes, integration, records and cleanup. A separate read-only reviewer assessed preflight, the final driver/checker and actual results; the reviewer did not execute runtime tests. No external/Astra participation claimed.
