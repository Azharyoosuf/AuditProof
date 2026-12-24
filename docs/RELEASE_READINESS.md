# Release readiness matrix

As of December 24, 2026. This is the current status index, not a test result or permission grant. A build, historical scoped pass, runtime observation and release acceptance are separate evidence types. Requirements remain in the linked contracts; mandatory failed/unverified gates are not waived by this table or the deadline.

| Gate | Current status | Remaining work | Evidence / contract |
| --- | --- | --- | --- |
|6.1 secure deployment | Bounded checks passed | Final-candidate clean deployment/operating validation | [Deployment contract](PHASE6_DEPLOYMENT_CONTRACT.md) |
|6.2 crash/transaction/concurrency/idempotency | Scoped demonstrations passed | Integrated R1–R6 release-candidate evidence and representative objectives | [Reliability](PHASE6_RELIABILITY_CONTRACT.md), [R1–R6](RELIABILITY_ACCEPTANCE.md) |
|6.3 backup/restore | Bounded logical restore passed; 6.4a adds fresh-cluster/PITR/encrypted recovery | Independent custody and representative operating recovery objectives | [Backup](PHASE6_BACKUP_CONTRACT.md), [extension](PHASE6_RECOVERY_EXTENSION_CONTRACT.md) |
|6.4a deployment/recovery extension | Linux isolation/restart/normal exit and healthy local API with live AWS backend passed; December 22 native reference single in-flight SIGTERM/restart/retry passed; later Linux/systemd attempt FAILED before health (BUG-073) | Hardened retained/systemd in-flight draining and deadline exhaustion; representative RPO/RTO; independent custody/recovery; physical/kernel/fsync durability remain unverified | [Live AWS](evidence/phase6/2026-12-20/export-continuation/README.md), [native in-flight](evidence/phase6/2026-12-22/shutdown/README.md), [Linux blocked](evidence/phase6/2026-12-22/linux-shutdown/README.md) |
|6.4b performance | F1 and short B1 passed; B2 failed/incomplete | B2 diagnosis and final history/drain proof; original 60-minute, large-history/year, 24-hour and separate-process/AWS measurements | [Results](evidence/phase6/2026-12-21/performance/README.md), [contract](PHASE6_PERFORMANCE_CONTRACT.md) |
|6.5 security | December22 hardening runtime/scans are historical. December23 ASVS source assessments complete; bounded MFA PostgreSQL/virtual-Chrome runtime and scoped regressions pass after two fixes | MFA TLS/physical-device/Safari/outage/concurrent-recovery coverage and refreshed dependency/source scans; assessed ASVS gaps/operator evidence; independent custody; candidate/platform and final security acceptance | [Security contract](PHASE6_SECURITY_CONTRACT.md), [deferred checks](DEFERRED_SECURITY_VALIDATION.md) |
|7.1 candidate/scope freeze | December23 scope/identity preparation recorded301inputs; snapshot now predates MFA runtime fixes; candidate **not frozen** | Resolve/disposition mandatory blockers, validate final candidate and rebuild artifacts before explicit freeze acceptance | [Scope and freeze protocol](PHASE7_CANDIDATE_SCOPE.md), [identity checks](evidence/phase7/2026-12-23/scope/README.md) |
|7.2 clean reproduction | December24 broader browser/user/report/download/offline subset passed:11browser workflows plus signer parent; final clean reproduction **pending** | Final-candidate clean installation and integrated MFA-enabled workflows; platform/container/CI evidence where applicable | [Browser results](evidence/phase7/2026-12-24/browser-regression/README.md), [runbook](DEPLOYMENT_OPERATIONS.md), [demo](DEMO_WALKTHROUGH.md) |
|7.3 runnable artifacts/demo | Prior-source local builds passed:12binaries/three targets; stale afterauthhardening | Rebuild from finalsource, tested runnable setup and complete demo; platform builds are not runtime proof | [Preparation](evidence/phase7/2026-12-21/preparation/README.md) |
|7.4 operations/evidence | Documents, demo instructions and submission checklist prepared | Validate commands against frozen candidate; complete source/dependency license/provenance and repository/history privacy review | [Submission checklist](evidence/SUBMISSION.md), [repository policy](REPOSITORY_POLICY.md) |
|7.5 readiness/handoff | **Pending** | Independent final acceptance, owner handoff and owner-controlled publication/submission | [Release contract](PHASE7_RELEASE_CONTRACT.md) |

## Ownership and acceptance

Root maintains this matrix and binds results to source/artifact identity. Test engineers supply reproducible oracles and observed results. Independent reviewers assess boundaries they did not solely author; the release/reliability reviewer assesses installation, artifacts and evidence. The owner supplies operating/account authority and controls publication. Neither a role file nor this matrix enforces an OS sandbox or grants new resource permissions.

Use separate statuses for **passed within scope**, **failed**, **not run**, **blocked**, **historical** and **prepared only**. Link detailed records; do not duplicate long logs here or mark an entire gate passed from a subset. Record internal-agent review separately from external assessment/certification. The broader external assessment and post-development features remain separate planned work.

## Verification categories

- **Pure/static/build:** parser/oracle/format/vet/modules, compilation and artifact checksums; no service/runtime proof.
- **Database/browser/integration:** real approved environments and defined user journeys, with actual skips/errors.
- **Failure/recovery:** exact failure mechanism, acknowledged state, independent trust and post-recovery oracle; normal exit alone is not active-request draining or physical durability.
- **Release acceptance:** one identified candidate with required combined evidence, reviewed unresolved findings and explicit handoff/publication decisions.

This documentation update runs no services or runtime tests. Historical results retain their original dates, source identities, constraints and failures.
