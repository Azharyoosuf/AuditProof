# Linux service verification — 2026-12-15

**Bounded Linux service checks pass; healthy AWS deployment and stronger shutdown/fault acceptance remain open.** Owner authorized a disposable OrbStack Linux machine, its image and in-guest setup. No push, commit, host installation or AWS operation. Earlier [recovery demonstrations](../README.md) remain separate proof.

## Environment and failures preserved

Isolated Ubuntu24.04 noble arm64 machine, requested2CPUs/1GiB/8GiB, sharing only an invocation-owned temporary directory. OrbStack reports LXC on a shared Linux kernel: this is not a separate-kernel VM or physical power-loss experiment. systemd255; official PGDG PostgreSQL18.7 installed only in the guest. CachedPG18.6 root-filesystem startup first failed on device access; that approach was abandoned without changing API security. [PostgreSQL Ubuntu package instructions](https://www.postgresql.org/download/linux/ubuntu/) were checked before selecting explicit major18.

Initial [canary evidence](sandbox-canary.txt) and [unit/drop-in](canary-unit.txt) show OrbStack's managed zzz-lxc-service.conf cleared LoadCredential/ReadOnlyPaths and reset network/NNP/system protection. Thus initial service got no credential directory and correctly refused unsafe TLS startup. The first guest was deleted. A single replacement guest tested a service-specific lexically-later zzzz-required override; the managed global override and host settings were untouched.

[Secured attempt1](secured-api-attempt1.txt) failed because the fixture executable directory was root0700. Fixed to executable0755. [Attempt2](secured-api-attempt2.txt) failed because auth policy was group-readable, correctly refused by existing policy validation. Fixed auth to service-owned0700/0600 behind an enforced read-only mount. [Attempt3](secured-api-attempt3.txt) then passed. These are fixture/deployment setup corrections, no application validation was relaxed.

## Observed behavior

Source-built production hardened CLI used real restricted guest PostgreSQL via password-authenticated absolute Unix socket and directTLS. Dedicated APIuid, empty capabilities, NoNewPrivs1, distinct network namespace, readable systemd credentials, signer masking and actual root write failure with EROFS were checked. HTTPS liveness200; authenticated retained readiness503 during deliberately isolated custody outage. SIGKILL of only the API process led to a new systemd process with HTTPS liveness200. [Effective unit](effective-api-unit.txt), [structured result](result.json), [binary hashes](binary-hashes.json).

No healthy AWS/readiness200 claim: the production adapter uses pinned AWS endpoints, and the test's private network prevents egress. The fixture exporter Go PASS proves nonempty financial setup/export/cleanup, not API correctness; separate driver supplies the runtime assertions. No guest-kernel crash, physical power-loss, DBfsync fault or independent off-host custody proved. The original stop check observed stop/inactive but did not capture clean exit status; its GRACEFUL_STOP label must not be treated as graceful-exit proof.

## Delivered tooling and verification

[Guest driver](../../../../../../scripts/verify_linux_service.sh) now requires explicit approval, matching guest hostname and private ownership marker before mutations. It also adds explicit signer existence before namespace masking and clean exit code/status assertions. Those extra runtime assertions were added after guest deletion and remain unexecuted; shell syntax/negative approval guard were checked. [Fixture](../../../../../../internal/integration/linux_deployment_fixture_test.go) now requires empty nonsymlink absolute0700 root before database/writes; five root-safety subcases pass under race. Actual guest setup used a known empty private root before that guard was added. No false final-version runtime claim.

[Optional systemd override](../../../../../../deploy/systemd/auditproof-api.service.d/zzzz-required.conf.example) restores base service protections on runtimes that reset them. It intentionally does not impose PrivateNetwork on normal production: real AWS access needs its reviewed network policy. Test-only private networking is in the actual guest unit. Auth policy must remain private service-readable0700/0600 plus root-controlled read-only runtime mounting; group-readable auth is rejected.

[Final checks](final-checks.json): formatting, focused root-safety race tests, vet/build and shell syntax. Earlier broader regression remains [identified separately](../regression-attempt1/checks.json), not a newly repeated full suite. [Current source hashes](source-hashes.json) supplement the earlier291-source snapshot.

## Review and cleanup

Independent read-only guest_sandbox_review assessed source and actual namespace/NNP/credential/EROFS/TLS/crash evidence. It identified the stop-status and outside-signer existence oracle improvements above. Reviewer session then hit its usage limit; no final independent signoff of those last driver guards is claimed. Root completed checks and records. Go fixture author linux_deployment_fixture owned its new file/guard tests only; root owned lifecycle, actual driver, deployment override, records and cleanup.

[Cleanup](cleanup.json): both sequential disposable guests removed, owned host fixture directory/files and private runtime metadata removed. All9 original containers/9 original volumes preserved. One extra anonymous Docker volume remained after export. Lifecycle events were unavailable and ownership could not be conclusively proven; it is **left untouched**, not marked cleaned. [Provenance check](export-volume-provenance.json). Shared tool cache and private product plans preserved. No services restarted for final closeout. Independent AWS/customer custody, clean-exit assertion rerun, physical failure and release gates remain explicit rather than automatically passed.

2026-12-19 follow-up: the [current-candidate rerun](../../../2026-12-19/linux-deployment/README.md) executes strengthened signer isolation and corrects/retests normal-exit evidence retention with exact PID/timestamps and live killed-process rejection. That later bounded run passes; historical results and limits above remain unchanged. Healthy AWS, independent custody, in-flight draining and physical failure remain unverified.
