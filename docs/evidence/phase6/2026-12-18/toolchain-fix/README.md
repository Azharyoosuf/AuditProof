# Go 1.26.12 security patch verification

**BUG-061 is resolved for the four rebuilt AuditProof candidates. Full Phase 6/security/release acceptance remains open.** The owner approved a checksum-verified project-local toolchain and one isolated PostgreSQL 18 fixture with localhost HTTP/TLS/browser tests. No global Go/PATH/config change, AWS operation, deliberate crash/load test, commit or push.

## What changed

- Installed official Go **1.26.12** under ignored `.local/toolchains/go1.26.12`. The approved archive matched SHA-256 `8b4ad658d0e26c675a8ea1577dd19720e0abaa71d1b74745fb780e271889674d`; archive and staging were removed. Default system Go remains **1.27.4**, intentionally untouched.
- Raised the module minimum to 1.26.12, pinned CI to 1.26.12 and both Docker builder images to the verified official tag and multiarch digest. Dependency versions, go.sum, production Go/SQL/frontend source and committed formats were unchanged.
- CI installs pinned govulncheck v1.10.0 only under runner temp, captures its actual exit/timeout status and invokes the fail-closed report gate. Neither remote CI nor Docker image builds ran here.
- Rebuilt the checker from existing cached source using Go 1.26.12, into project-local tools. The first offline `go install @version` attempt required a deprecation metadata lookup; that failure is retained as build-checker-attempt1.txt. Direct read-only cached-source build succeeded without fetching code.
- Rebuilt all four project executables: API, signer, publisher and vault CLI. [Actual binary metadata/hashes](binary-metadata.json) identify Go 1.26.12; [toolchain/checker identity](toolchain-identity.json) records the compiler and unchanged global Go.

A module minimum does not reject an affected newer compiler such as 1.27.4. Exact build environments, scans and actual binary metadata establish this result. Existing historical test binaries or unrelated system binaries are not repaired by these source edits. [Operator guidance](../../../../SECURITY_TOOLCHAIN.md), [source manifest](source-hashes.json), [official builder metadata](builder-tag-metadata.json).

## Vulnerability results

[Execution and observed RSS](scans/execution.json). Completed reports identify Go 1.26.12 and the official Go vulnerability database. Each passed the report gate with **zero advisory findings**:

| Completed scan | Coverage | Gate |
| --- | --- | --- |
| Darwin production packages | Root + stdlib + 24 selected third-party modules | [0 findings](scans/darwin-packages-gate.json) |
| Linux amd64 packages, CGO disabled | Selected Linux package graph | [0 findings](scans/linux-packages-gate.json) |
| Darwin packages including tests | Selected test/package graph | [0 findings](scans/darwin-test-packages-gate.json) |
| Core/finance/reports symbols | Targeted source call-graph analysis | [0 findings](scans/core-symbols-gate.json) |

These results clear the [six earlier Go 1.27.4 version/exposure findings](../../2026-12-17/security/supply-chain/README.md) for these rebuilt candidates. No exploit reproduction or numeric severity was invented. The completed scans do not prove absence of unknown vulnerabilities or every inactive platform/build-tag configuration.

Whole-project native symbol analysis again crossed the reactive 512 MiB RSS stop threshold and was stopped (observed peak **669.8 MiB**, exit -15). Its partial report is **incomplete, not clean**. The RSS sampling threshold is not a hard memory quota. One Go execution thread and a 384 MiB soft heap target were retained; no larger memory budget was silently selected. Package scans provide the completed conservative known-advisory gate; full-application SSA remains unverified.

## Compatibility and real workflows

| Check | Observed result | Evidence |
| --- | --- | --- |
| Module integrity, vet, full build and native binaries | Pass | [Preflight](preflight.json) |
| Scoped serial real-PG race suite | **21 packages, 1,126 test/subtest passes, 18 skips, zero failures** | [Results/exact skips](runtime/race-result.json) |
| Test inventory across compiler change | Same 334 top-level tests and explicit exclusions | [Comparison](runtime/test-selection-comparison.json) |
| Safe TLS/config/private-file/readiness checks | **44 passes, zero skips/failures** | [Results](runtime/tls-readiness-result.json) |
| Browser journeys | All five lanes passed first attempt under the patched compiler | [Coordinator results](runtime/browser-checks.json) |
| Formatting, 49 frontend units, tooling and vault template | Pass | [Postflight](postflight.json) |
| Linux amd64 full cross-build; root Linux386 vet/build | Pass; not Linux/32-bit runtime execution | [Postflight](postflight.json) |

The scoped Go selector excludes Recovery/Process/Restart/Crash/Kill/Deployment/Backup/Restore/PITR; no excluded-pattern test ran. The 18 ordinary skips include opt-in browser/calibration/helpers/generator cases. Five corresponding browser tests were then executed through their coordinators. Other standalone browser variants were not independently rerun; consolidated journeys overlap their behavior. No fresh recovery/load/backup result is implied.

Browser evidence: [Chrome native acceptance](runtime/browser-acceptance/acceptance-browser.json), [financial workflow](runtime/browser-financial/financial-browser.json), [extended reports](runtime/browser-reports/report-browser.json), [layout](runtime/browser-layout/layout-browser.json), [Safari](runtime/browser-safari/result.json). Acceptance includes actual downloads and source-built financial/report offline CLI verification. Financial tests assert exact amounts, import retries, native input/submission, distinct review/approval and auditor restrictions. Report mode is phase55 and includes live policy downgrade. Both browser and Go fixture exit successfully in every lane.

Root inspected fresh financial390 and report1440 PNGs: the main controls/content are readable in those snapshots, and the report screen honestly reflects permission changes. No exhaustive visual/accessibility claim. Layout manipulates visibility for geometry; report controls include scripted selectOption/text ISO dates/Blob interception. Native Safari select, human screen reader, physical mobile hardware, all-platform compatibility and OS Save dialog remain unverified. The earlier financial timeout's original cause remains unproven; no recurrence in this first-pass patched-compiler run, and no claim the compiler caused or fixed it.

## Independent review and cleanup

[Independent review](independent-review.md) assessed frozen pins, report handling, raw scans, actual binary metadata and compatibility evidence. No actionable blocker in the bounded patch. It supports candidate-specific closure of BUG-061, not external certification or broad security acceptance.

[Fixture health](fixture-health.json) shows no OOM/restarts and zero remaining test-profile process matches. [Cleanup](cleanup.json) confirms removal of the owned PG container, named volume and temporary DSN; exact preexisting inventory restored (**9 containers and 9 volumes**). No personal browser processes terminated. Toolchain and local checker remain as approved development tools; shared/preexisting caches and private plans were preserved. All recorded evidence was checked against the actual fixture password before deletion, with no match. Local toolchains and binaries remain Git-ignored.

## Remaining gates

- Full source symbol analysis beyond the memory-bounded completed subset.
- Actual CI execution and Docker image builds/scans; source pins and metadata do not establish either.
- Deployed Linux UID/capability/NoNewPrivs/read-only mount/signer isolation, strengthened clean-exit assertions, healthy retained HTTPS/readiness with verified DB transport, and independent AWS custody/recovery.
- Full 6.4b load/burst/financial-performance/large-history/soak targets and integrated release R1–R6. Previous performance measurements are historical and were not repeated with this compiler; no load test was approved here.
- Complete ASVS applicability/compliance, external/Astra assessment and production readiness. No automatic Phase 7 execution or publication.

The isolated patch and its local verification are complete; these remaining requirements were not waived.
