# Broader browser regression — December 24, 2026

**All 11 selected browser workflows and the real signer parent test passed across preserved first/retry attempts.** Owner approved a fresh cached PostgreSQL 18 fixture at 1 CPU/768 MiB, temporary loopback servers, installed Chrome/Safari and owned cleanup. The first fixture was removed before the affected cases were retested in a sequential replacement fixture with the same limits. No two owned database containers ran together. No downloads, AWS/cloud operations, global browser changes, crash/load workload, commits or publication.

[Results and skip disposition](results.json), [first run](first-run.json), [retest](retry-run.json), [current input hashes](current-source-sha256.json). Root used `review-fix-verify`, `audit-console-qa` and release-check guidance. This is reference-mode regression evidence, not a frozen release or complete MFA-enabled finance installation.

## What ran

| Workflow/test | Accepted attempt | Evidence |
| --- | --- | --- |
| Actual signer/reader command behavior — TestSignerPostgres | First | [Go parent log](first-attempt/signer-parent.txt) |
| Access, live role downgrade/revocation — TestAccessBrowser | Retry | [Browser observations](retest/access/browser.json), [Go side effects](retest/access/go.txt) |
| Ledger append, pagination, exact numeric bytes — TestDashboardBrowser | First | [Browser](first-attempt/dashboard/browser.json), [Go](first-attempt/dashboard/go.txt) |
| Import preview/finalize/retry and denied requests — TestImportBrowser | Retry | [Browser](retest/imports/browser.json), [Go](retest/imports/go.txt) |
| Reconciliation maker/checker — TestReconciliationBrowser | Retry | [Browser](retest/reconciliation/browser.json), [Go](retest/reconciliation/go.txt) |
| Financial evidence JSON/CSV — TestFinancialExportBrowser | Retry | [Browser](retest/financial-export/browser.json), [Go](retest/financial-export/go.txt) |
| User journey, conflict/hostile text, offline status, publication — TestSystemUserBrowser | First | [106-command replay](first-attempt/system-user/person-browser.json), [Go 103-event oracle](first-attempt/system-user/go.txt) |
| Financial visible controls — TestFinancialUIBrowser | First | [Browser](first-attempt/financial-ui/financial-browser.json), [Go](first-attempt/financial-ui/go.txt) |
| Report schedule/issuance/amendment/permissions/evidence — TestReportUIBrowser | Retry | [Browser](retest/report-ui/report-browser.json), [native event diagnostics](retest/report-ui/native-input.json), [Go](retest/report-ui/go.txt) |
| Responsive static asset layout — TestSystemLayoutBrowser | First | [Measurements](first-attempt/layout/layout-measurements.json), [Go](first-attempt/layout/go.txt) |
| Actual downloads and offline verification — TestUIAcceptanceBrowser | Retry | [Browser](retest/ui-acceptance/acceptance-browser.json), [Go/download byte oracle](retest/ui-acceptance/go.txt), [financial verifier](retest/ui-acceptance/run-offline-verifier.txt), [report verifier](retest/ui-acceptance/report-offline-verifier.txt) |
| Safari console/native keyboard/roles — TestSafariConsoleBrowser | Retry | [Safari result and limits](retest/safari/result.json), [Go](retest/safari/go.txt) |

Each accepted browser lane requires successful browser execution **and** its Go fixture's database/effect oracle. A passing Go fixture after an interrupted browser script is not accepted as the whole journey. Layout uses actual embedded assets with an unauthenticated test session response; it is not a substitute database workflow. Several legacy drivers exercise APIs through the rendered browser; newer user/acceptance/financial/report/Safari lanes also drive visible controls. Do not describe every legacy probe as a human-native interaction.

## Original 26 skips reconciled

- 9 MFA tests/subtests passed separately in the [dedicated MFA run](../../../phase6/2026-12-23/security/mfa-runtime/README.md).
- 11 broader browser workflows now have fresh accepted results here.
- 5 standalone subprocess helpers are intentionally skipped when not launched in their parent protocol. `TestSignerCommandWorker` belongs in this group; root's earlier chat incorrectly classified it as a missing standalone signer fixture. The actual signer parent passed previously and freshly here.
- 1 optional synthetic-fixture generator is not a runtime feature test and was not invoked to mutate fixtures unnecessarily.

Crash/load/deployment suites were excluded separately from the earlier scoped regression; they are not among these 26 skips and are not closed here. No requirement to run child helpers standalone or manufacture a zero-skip report is inferred.

## Preserved failures and fixes

**BUG-086 — four historical drivers raced logout completion.** Their old helper clicked the next login once the tenant label cleared, while the application intentionally kept login disabled until server sign-out settled. Access/import/reconciliation/export scripts timed out waiting for the reviewer. Updated private driver copies await an enabled login button before entering/submitting the next token; current session protections and all authorization assertions remain. All four browser and database oracles pass after the change. Original failures remain under `first-attempt/`.

**BUG-087 — report native-input synchronization.** The initial report driver observed no second schedule POST and failed its required 201 count, despite correct visible fields. The precise old missed-activation cause is not conclusively established. The updated driver requires instant scroll, stable geometry, an unobstructed/idle/enabled hit target and real native mouse events, with trusted click/submit/form-validity diagnostics. It preserves all registration/kind/count assertions; week/30_day/year registrations and the complete report journey now pass. The exact passed private driver was promoted byte-for-byte into `scripts/verify_report_ui_browser.mjs` (SHA256 `5b87cc27644b83119c43c0ed1ec3a546e2f7db5fbcbf2a8a5c19193e2b703d84`). No application behavior was changed. [Initial failure](first-attempt/report-ui/failure.json).

**Memory stop preserved, not relabelled.** First acceptance-browser actions passed, but the later Go verification phase reached 538.97 MiB sampled owned GoRSS, exceeding the 512 MiB stop limit. The coordinator stopped and cleaned up; that attempt is not a pass. After separately warming the offline API build cache and setting per-command GOMEMLIMIT=128MiB/GOGC=40, the affected lanes passed with the same512MiB stop threshold; highest sampled retry Go RSS 446.61 MiB. Race instrumentation, assertions and durability settings remained enabled. No performance benchmark claim follows from these functional checks.

## Identity, review and cleanup

First coordinator 239.977808 s + retry 142.484489 s = 382.462297 s, within the supplied 20-minute coordinator ceiling. Separate offline cache warming also ran; this sum is not total human/session time. PostgreSQL 18.6 fsync/synchronous_commit/full_page_writes were on. Both runs used project-local Go 1.26.12, offline cached modules, one Go execution thread and serial database fixtures. Original failed outputs remain; no destructive source/accepted-history reset was used to manufacture success.

Selected input hashes match between and throughout both runs. The only later source change is promotion of the exact already-executed report test helper; [current hashes](current-source-sha256.json) bind that version. All application Go/web/migration bytes remained unchanged. An independent read-only reviewer checked raw outcomes, assertion preservation, helper byte identity, resource stops, scope and cleanup. Root inspected mobile, offline-unavailable, report and Safari screenshots; these support only the shown states, not a full accessibility audit.

Both labelled containers/volumes were removed, all observed owned test/Chrome/driver processes exited, and the original 9 containers/9 volumes matched exactly after each attempt. Invocation-owned temporary directories, including generated test key/policy material, were removed. Safari's WebDriver session was deleted; personal/shared Safari application processes and preferences were preserved.

## Limits and reproduction

Safari 27.3 passed 17 bounded checks using documented Option-Tab when plain Tab skipped the submit control. Native select typeahead did not establish every intended selection: `native_select_verified:false` remains unverified. No Safari downloads/OS save dialog, human screen-reader, complete accessibility, production MFA TLS/Safari/physical-authenticator or independent custody claim. Person replay layout/focus diagnostic objects alone are not assertions; separate measured checks provide their own scope. Report ISO date entry uses text-input/selectOption harness techniques; the acceptance lane provides separate native-input evidence.

Exact approved plans, coordinators, input replay and before/after driver code are preserved as text under [reproduction/](reproduction/). They contain synthetic fixture data and source expressions, not live credentials or private planning. Inspect/copy into a fresh ignored private directory and obtain service approval before reuse; change historical paths and preserve new output directories. Production paths must never be supplied as test database targets.

Remaining6.4/security/custody/load and final-candidate clean reproduction/platform acceptance stay open. This evidence strengthens Phase7 preparation but does not freeze a candidate, accept all ASVS controls, complete Phase7 or authorize publication.
