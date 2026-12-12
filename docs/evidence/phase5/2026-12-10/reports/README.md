# Phase 5.2 — Immutable financial report snapshots and amendments

2026-12-10, Asia/Kolkata. Bounded [pre-code contract](../../../../PHASE5_REPORT_CONTRACT.md), [operations](../../../../REPORT_OPERATIONS.md). Reports are unapproved and review status is not assessed. This increment does not issue accounting/tax advice, assert source truth or complete the financial GUI/release.

## Implementation and ownership

- Root: contract/interfaces, shared schema8 registry/unsafe-role/namespace and named scope integration, HTTP read/issue/export, offline CLI and opt-in worker, migration7→8/collision tests, actual HTTP→proof→CLI/worker integration, final checks/evidence/cleanup.
- `phase52_model_evidence`: new reports model and reportevidence packages, pure/signed-negative/golden/CSV tests; exact verifier event-order correction after actual root integration failure.
- `phase52_persistence`: new ledger report methods/tests and SQL008; atomic immutable report/request/event/publication, frozen first selection/fresh amendment CAS, projected-history validation, budgets and reserved automatic request fix.
- `phase52_review`: independent internal read-only design/source/test-oracle review, no test/service execution or implementation edits. [Review and corrections](independent-review.txt). Shared runtime, not an independently enforced filesystem sandbox; no external certification or fabricated model/time/token claim.

New report manifests commit the original capture, exact business period, selected source versions/watermark/time, deterministic invoice/payment rows/paise summary and predecessor chain. Initial reports use the original selection even after late imports. Explicit amendments take a new selection without changing old reports/captures or advancing the schedule cursor. Missing inputs have unavailable totals; valid empty datasets can have actual zero totals. Compact ordinary events commit full manifest digests, preserving the event envelope and all older formats.

Named reviewer/explicit-machine `finance:report` issues; `finance:view` reads and `finance:export` downloads. Cookie CSRF/current policy/tenant/strict input and required trust remain enforced. Automated issue-due handles oldest unreported captures; `schedule-worker --issue-reports` opts in. Its batches advance work; manual commands have stable request replay. Worker failure exits and requires customer supervision.

## Evidence

- [Final source hashes](source-hashes.json), [preserved prior bytes](preserved-bytes.json), [actual environment](environment.json).
- [Focused PostgreSQL persistence/race](persistence-focused.txt): frozen missing selection, late imports/fresh amendment, parent CAS race, zero-change version, callback rollback/publication accounting, tenant/ACLs, registry tamper, historical prefix export, fresh pool, nonUTC periods, pre-allocation byte budget.
- [Schema7→8 upgrade/collision](migration-focused.txt): ordinary accepted bytes preserved, repeated application, action/ID collision rollback.
- [Actual HTTP→offline CLI and worker](http-focused-complete.txt): literal10000due/4000applied/6000variance; late invoice amendment20000due/16000variance; old report unchanged; named roles/foreign tenant/strict input/replay/pending export, rejected reasons with unchanged durable counts, cookie CSRF/live downgrade, JSON/CSV/formula safety, actual source-built verifier with independently expected policy/floor and actual source-built worker over a correctly configured localhost API.
- [Root worker/API unit checks](root-unit-initial.txt); model/proof targeted tests and normal final-version race results in [event-order-after.txt](event-order-after.txt). Final full-suite results cover all final source changes.
- [BUG-015 alias before](auto-alias-before.txt) and [passing focused protection](persistence-focused.txt); [BUG-016 exact-wire before](event-order-before.txt), [after](event-order-after.txt). [Bug record](../../../../verification/bug-regressions.md).
- [Final command/result manifest](checks.json), [full realPG race log](race-postgres.txt), companion raw `.txt` command outputs and [actual skips](skips.json).
- [All attempts and fixture corrections](attempt-notes.txt), [owned fixture cleanup](fixture-cleanup.json), [private diagnostic/cache cleanup](private-artifact-cleanup.json), [structural validation](structural-checks.json).

The new workflow uses in-process synthetic signature generation plus the real publication worker/test custody. It actually executes source-built `verify-report` and `schedule-worker`; standalone signer behavior is covered by the existing compatibility/full regression, not relabelled as a new independently deployed signer demonstration. Historical schedule seeds are isolated setup to avoid waiting for annual close; production registration still refuses already-closed first periods.

## Failures retained and limitations

BUG-015 allowed a manual command to occupy another capture's automatic request key; public `auto:` reservation now has cross-capture/nonmutation/automatic-progress regression protection. BUG-016 made the verifier expect sorted-map summary bytes instead of actual producer struct order. The real export returned409 despite synthetic tests and initial static review; exact-order fixtures/golden plus actual integration now protect the fix without relaxing byte binding. Earlier review's limitation and later reassessment are recorded.

Initial unused-import failure, conditional private synthetic proof diagnosis and worker fixture failures (private parent directory; exact listener origin) are retained. Those worker checks were kept intact. Temporary diagnostic code was removed; diagnostics contained only synthetic proof/public keyring and stayed local. No private signing key or DB credential is in the report proof.

Report evidence includes canonical metadata for all source/report events in the retained prefix. Other same-tenant source metadata can appear; originals and recomputation are limited to the selected report and its ancestors. There is no latest-state/live-freshness/independent-custody/business-approval/source-truth claim. Larger proofs or stored-manifest budgets fail explicitly rather than omit context or purge history.

No report-specific process kill/DB restart, backup restore, deployed worker/TLS/browser/financial GUI, maximum capacity/performance measurement or independent administration is claimed. Existing contained child recovery regressions run in the full suite; coordinated restart/browser guards are not enabled. Full FIN/R1–R6, retention governance, deployed security/custody and release remain separate gates. Next5.3: import/reconciliation/exception screens; postdevelopment frontend redesign/shadow expansion stay deferred.

No dependency/global installation, downloads, AWS operations, customer database change, commit or push occurred. Only approved disposable fixtures are removed; pre-existing resources are preserved.
