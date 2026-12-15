# Phase6.2 reliability demonstrations

2026-12-13, Asia/Kolkata. Owner authorized6.2 and separately approved one cached PostgreSQL18 container with isolated temporary volume/random localhost port, temporary local HTTP/TLS/browser processes, intentional kill/restart only owned processes/container, retests and cleanup. No downloads, cloud operations, existing databases, global settings, commit or push. Prior dirtytree work remains preserved.

[Pre-code contract](../../../../PHASE6_RELIABILITY_CONTRACT.md), [repeat procedure](../../../../RELIABILITY_DEMONSTRATIONS.md) and [mandatory release gates](../../../../RELIABILITY_ACCEPTANCE.md) define the boundary. This increment extends actual current-code R1–R4 demonstrations. R5backup/restore, R6independentsecurity, deployment/custody and load/soak remain later or deferred gates.

## Added proof

| Demonstration | Actual mechanism and oracle |
| --- | --- |
| Ten report/schedule crash cases | Fivecommand kinds×pre/postcommit SIGKILL of actual restricted child processes. Production HTTP handlers, policy/trust callbacks and PostgreSQL stores execute through test-only boundary wrappers. Precommit stops after entire tentative batch; all-table snapshot must roll back. Postcommit stops after Store return before response; exact public result identities and accepted rows must survive. |
| Four crossprocess cases | Identical initial request/replay plus changedcapture conflict, competing amendment predecessorCAS, two capture ticks and concurrent issue-due. Independent processes/stores, exact rows/work/accounting, unchanged prior manifests and contiguous hashchain. |
| Publication DB restart | [Current run](restart-publication-attempt2/result.json) and [oracle log](restart-publication-attempt2/go.txt). OnlyselectedPG SIGKILL, unavailable writes refused, samevolume/port restored, original event/frozen publication consumed. |
| Financial DB restart | [Current run](restart-financial-attempt2/result.json) and [oracle log](restart-financial-attempt2/go.txt). Exact committed finance/event/request/draft/work state preserved; interrupted uncommitted run rolls back and original retries replay. |
| Report DB restart | [Current run](restart-report-attempt2/result.json) and [oracle log](restart-report-attempt2/go.txt). Fullschema8 snapshot preserved, nonempty original report and pending amendment remain intact, another tentative report rolls back. Fresh pools replay accepted command, publish original frozen bytes and source-built offlineCLI verifies original/v2/v3 reports with literal due64000→69000 and variance14000→19000. Exportcheckpoint matched against protected local journal before verification. |

Capture and issue-due are advancing ticks. Capture retries may accept later periods, while issue-due processes only not-yet-issued captures. They are not commandID replays or exactly-once source capture. The tests preserve existing identities without incorrectly requiring identical batch responses.

Database fsync/synchronous_commit/full_page_writes are asserted on before each coordinated crash. Explicitly pinned random localhost mapping remains unchanged across restart. Full export bytes are compared across crash only while retained trust is unchanged. New publication legitimately expands proof envelopes; original report manifests remain immutable and expanded evidence must verify.

## Regression and review

All14 final gates exited0. [Final command ledger](final/checks.json) records each actual gate. [Full serial-package realPG race log](final/race-postgres.txt) reruns earlier core/publisher/finance/SQL/API concurrency, error/cancellation, idempotency and process-recovery protection plus the strengthened new report cases. [Skips](skips.json) distinguish parent-exercised helpers, separately coordinated lanes, current browser lanes and checks not executed. Frontend tests and financial/report/layout browsers provide broader regression coverage. Existing crypto/schema/finance/frontend production bytes remain unchanged.

The coordinator's14safe unit tests are included in make tooling-test, so targetguard and failure-propagation regressions remain repeatable without Docker. [Independent review](independent-review.txt) checks design, source/oracles, actual results and remaining limits. Internal agent review is not external security certification.

## Findings and preserved failures

[Attempt notes](attempt-notes.txt), original logs and [BUG041–043](../../../../verification/bug-regressions.md) retain the failures and corrections:

- URL validation dropped blank query options. Before/after negatives and independent pure reproduction led to exact query validation before inspection/mutation.
- Initial financial coordinator run omitted required endpoint metadata after restarting. The corrected coordinator publishes only the validated pinned port before restart signal; ordering regression and actual retry pass.
- Root's initial report fixture duplicated publication already performed by an upload helper. It panicked before authorizing a crash. Removing the redundant setup call preserved production checks; actual report restart retry passes.
- Reviewer strengthened publication_tenants byte equality in the all-table oracle. The earlier passing process attempt used the weaker assertion; current final suite uses the strengthened one.
- The first broader report-browser attempt timed out on secondCSV submission. Evidence showed no accepted second submit, no JS exception, and a successful firstJSON. Exact mouseactivation failure cause remains unproven. A new driver uses idle/focus-asserted nativeTab/Enter submission, keeping existing select setters, rawBlob and exact-byte/CLI checks. The rerun passes browser/Go acceptance, all four raw exports and source-built offline verification. It is keyboard submission proof, not nativeOS-save or a claim the original pointer failure was fixed.

## Identity and ownership

[Baseline273-file comparison](baseline-comparison.json) and [278source hashes](source-hashes.json) identify an unsigned local working-tree revision, with prior attempt identities preserved. Only Makefile and the report-browser driver change among existing source files, plus five new test/coordinator files. Application production code, dependencies, migrations and signed formats remain byte-identical to pre6.2.

Root owns contracts, report DB-restart test, browser-submit driver correction, Makefile tooling integration, fixture lifecycle, all actual DB/process/browser/gate execution and public evidence. report_process_recovery owns two report command/process test files. recovery_coordinator owns the coordinator/safety tests. reliability_review remains read-only and independently inspects requirements/source/oracles/results, with pure no-service tests. Active runtime identifies root as GPT-6.1 Sol; agents inherit configuration. No unobservable reasoning/token/cost totals or external auditor claimed.

Cached Go1.26.0/PostgreSQL18.6 and installed browser identities are recorded in artifacts. No maintenance patch or major version was downloaded. Source baseline is the pre6.2 dirtytree, not a new commit.

## Remaining boundaries and cleanup

Same-volume container/process SIGKILL does not establish host power-loss or storage-controller durability. Synthetic local custody/signing is not independently administered AWS retention. This phase does not close backup restoration, wrong-tenant/corrupt archives, fullcluster/global-role/key disaster recovery, live hardened deployment, actual Linuxservice/mount/key isolation, production load/uptime or independent security acceptance. Current finite demonstrations do not waive unresolved mandatory release gates.

[Cleanup](fixture-cleanup.json) records removal of only owned container/volume and invalidation of its ephemeral credentials, preservation of all prior resources/shared toolcache and end of startup authorization. [Structural checks](structural-checks.json) cover source identity, local links, syntax, targeted evidence secret patterns and whitespace, not universal security certification. Next planned increment is6.3, requiring owner instruction and applicable fixture authorization.
