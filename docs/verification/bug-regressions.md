# Confirmed bugs and regression protection

Current fix evidence: [2026-12-07 five-finding increment](../evidence/reviews/2026-12-07-fixes/README.md). These entries track specific covered behavior, not a zero-bug or release-security certification. Preserve earlier review failures and source fingerprints. Original findings: [pre-4.1 review](../evidence/reviews/2026-12-07-pre41/README.md).

## BUG-001 — Browser audit submission changed JSON numeric data

- Scenario/cause: JSON.parse followed by JSON.stringify rounded large integers, normalized number lexemes and collapsed duplicate keys before strict server validation.
- Fix: validate top-level JSON object, retain raw data text and embed it alongside separately JSON-encoded metadata; duplicate keys reach the server and are rejected.
- Regressions: web/helpers_test.mjs and web/app_test.mjs, actual append handler raw body/safe metadata tests; internal/integration/dashboard_browser_test.go + saved Chrome driver verifies real submission and exact PostgreSQL bytes.
- Status: implemented; final gate outcomes recorded in linked increment report. No migration or accepted-history rewrite.

## BUG-002 — Restricted credentials could switch into privileged database roles

- Scenario/cause: constructor effective-role checks missed non-inherited but SET-capable privileged memberships, including transitive paths.
- Fix: scan PostgreSQL USAGE and SET reachability for administrative flags, owner/table/column-write and publisher capabilities; reader checks reachable accepted-write function privileges too.
- Regression: internal/ledger/role_guard_test.go :: TestPostgresRoleReachabilityGuards (21 subcases); restricted app/reader/publisher positives and existing identity-masking tests preserved. Pre-fix source-overlay failures retained.
- Status: implemented; final realPG outcomes in linked report. Requires operator/admin misgrant; no hostile-DBA prevention or unauthenticated escalation claim.

## BUG-003 — Extreme tree size hung exported inclusion verifier

- Scenario/cause: left-shifting signed int overflowed in largestPowerOf2LessThan at extreme positive sizes, eventually looping on zero.
- Fix: use division-bound loop before shifting; valid ordinary split and v2 bytes unchanged.
- Regression: merkle_limits_test.go :: TestMerkleExtremeTreeSizes, bounded subprocess at largest split, split+1 and math.MaxInt with first/last index; existing position/proof vectors retained. Before-fix child timed out, after-fix returns.
- Status: implemented; no current HTTP caller for this exported function. Final tests in linked report.

## BUG-004 — Dashboard discarded problem-response titles

- Scenario/cause: readableError ignored the API's RFC7807 title field.
- Fix: select safe nonempty string details/titles/messages, retaining fallback.
- Regressions: web/helpers_test.mjs problem-shape tests; actual Chrome conflict displays event conflict; duplicate-key attempt displays invalid event.
- Status: implemented; source/evidence independently reviewed, final checks in linked report.

## BUG-005 — Recent events showed an old page after100 entries

- Scenario/cause: overview reused last5 of oldest-first ledger page1; refresh omitted the newly appended event.
- Fix: separate bounded newest5 query at observed status count, independent ledger pagination; clear failed/stale/logout responses. Related review found older status responses could replace newer verification failure; status request-order guards now cover both success/error paths.
- Regressions: web/app_test.mjs actual refresh/append/pagination, empty/short history, outage/logout/overlap and both status-order tests; actual Chrome101→102events with real API/PostgreSQL confirms refresh/pagination/recent behavior.
- Status: implemented; final verification in linked report. Concurrent appends after the observed count appear on next refresh; no cross-request snapshot or live-stream guarantee.

## BUG-006 — Operator token file could use an untrusted ancestor

- Scenario/cause: new identity CLI checked only private immediate-directory mode and symlinks, allowing a newly generated credential beneath another writable ancestor. Independent reviewer found the local path-substitution risk during4.1.
- Fix: common trusted owner/ancestor/private-path validation before secret creation, normalized paths used consistently, updater path checked before lock and lock ownership validated. No policy guard weakened.
- Regression: cmd/auditproof/identity_path_test.go :: TestIdentityRejectsWritableTokenAncestors fails before fix and passes after; policy ancestor/mode tests and real CLI lifecycle remain passing. [Actual before/after and review](../evidence/phase4/2026-12-07/access/README.md).
- Status: fixed; separate internal source/evidence review confirms closure. Final cachedGo1.26/PG18.6/race and operator suites pass2026-12-07. Trusted same-UID/root administrators and deployed read-only mount/UID isolation remain documented boundaries.

## BUG-007 — Multipart upload could silently decode quoted-printable

- Scenario/cause: the new4.2 handler initially used multipart.Reader.NextPart, which transparently decodes quoted-printable and removes its transfer-encoding header before validation. This undermined the exact-upload-byte contract.
- Fix: NextRawPart and explicit Content-Transfer-Encoding rejection; encoded parts never reach staging.
- Regression: internal/httpapi/imports_test.go :: TestImportHTTPMultipartStrictAndBounded/quoted_printable_file. Restoring NextPart causes201 instead of400; fixed version400/no storage call. [Before/after evidence](../evidence/phase4/2026-12-08/imports/README.md).
- Status: fixed during4.2 independent source review; actual before/after race tests pass. No accepted production data involved.

## BUG-008 — Multipart epilogue could evade whole-body limit

- Scenario/cause: multipart parsing stops at its closing boundary; MaxBytesReader alone only caps consumed bytes, allowing a large trailing epilogue past the2MiB request contract.
- Fix: reject oversized known ContentLength and bounded-drain the remaining transport body, including unknown-length requests. Malformed multipart reads map400 rather than unavailable503.
- Regression: internal/httpapi/imports_test.go :: TestImportHTTPMultipartTruncationAndBodyLimit. Restoring initial body handling causes201 for known/unknown oversized epilogues instead of413; fixed version413/no storage call; truncated MIME400. [Evidence](../evidence/phase4/2026-12-08/imports/README.md).
- Status: fixed during4.2 review; independently reviewed implementation and meaningful failing-before/passing-after checks retained.

## BUG-009 — New run/review adapter supplied SQL NULL original bytes

- Scenario/cause: Phase4.3 reused the transaction-level finance helper directly; unlike the public acceptance wrapper, the new adapter initially left Original nil. The existing SQL contract requires a non-null empty bytea for commands without originals, so valid reconciliation runs failed with invalid input.
- Fix: explicitly supply []byte{} for run/review commands. Existing SQL1–5 and accepted encodings remain unchanged.
- Regression: internal/ledger/reconciliation_store_test.go :: TestReconciliationPostgres accepts computed runs/reviews and verifies unchanged financial results; the initial realPG run failed at CreateRun, then passed after normalization. [Failure/closure evidence](../evidence/phase4/2026-12-08/reconciliation/README.md).
- Status: fixed during4.3 development; independent source review confirms cause/correction. Final root gate determines current verification, not the earlier failed attempts.

## BUG-010 — Reconciliation retry registry could alias another accepted command

- Scenario/cause: a privileged database rewrite could rename a retry registry key to a new requestID while pointing at an accepted run/approval with the same canonical semantics. Content/event-resource checks alone did not prove that the event was accepted under the requested operation/requestID.
- Fix: run/review retries require event.ID=finance:<operation>:SHA256(requestID); approval retries also compare the accepted eventID to the expected command eventID. Source raw-content aliases remain intentionally separate behavior.
- Regression: internal/ledger/reconciliation_store_test.go :: TestReconciliationPostgres/rewritten_request_binding_cannot_alias_another_command. Removing the guards accepts the forged run alias; final guarded source refuses run/approval aliases with ErrIntegrity. [Failing-before/passing-after evidence](../evidence/phase4/2026-12-08/reconciliation/README.md).
- Status: fixed and independently reviewed during4.3. Private fixture uses privileged tampering only to demonstrate detection; this does not prevent administrators destroying data or forge external trust.

## BUG-011 — Derived financial CSV omitted the selection window

- Scenario/cause: new Phase4.4 CSV showed run totals and approval state without invoice_from/invoice_to/payments_before or the invoice-cohort basis, allowing a downloaded view to be mistaken for a broader company balance.
- Fix: repeat verified cohort boundaries, cutoff, rule version, INR and invoice-cohort basis on every summary/result/review row. JSON evidence remains the authoritative machine proof.
- Regression: internal/financeevidence/verify_test.go :: TestFinancialCSVIncludesCohortMetadata checks columns by header name and literal selected boundaries; the initial view failed six required metadata fields, final view passes. [Before/after evidence](../evidence/phase4/2026-12-09/financial-export/README.md).
- Status: fixed after independent review during4.4. Negative paise are deliberately spreadsheet-safe text in CSV; exact numeric strings remain in verified JSON.

## BUG-012 — Strict financial wire decoder accepted duplicate raw event keys

- Scenario/cause: canonical re-encoding rejected duplicate typed/envelope fields, but unrelated ledger.Event.Data is json.RawMessage; duplicate object keys inside that signed byte payload survived re-encoding and violated the new strict-wire contract.
- Fix: bounded object-local decoded-key validation for raw event JSON, including escaped/nested duplicates and depth limits; UseNumber preserves exact numeric lexemes. No root primitive/accepted bytes rewritten.
- Regression: internal/financeevidence/verify_test.go :: TestFinancialEvidenceRejectsRawEventDuplicateKeys fails on plain/escaped/nested raw duplicates before fix and passes after. Distinct-object same keys and large numeric lexemes remain allowed. [Evidence](../evidence/phase4/2026-12-09/financial-export/README.md).
- Status: fixed and independently reviewed. The finding was a strict-decoding contract gap; no financial authorization bypass was demonstrated, since financial event summaries already require exact expected bytes and signatures still bind raw data.

## BUG-013 — Recovery test harness reused a stale ephemeral Docker port

- Category: test-harness defect; no application defect demonstrated.
- Scenario/cause: the Phase4.5 container retained its volume across SIGKILL/start, but Docker reassigned its automatically published localhost port. Internal pg_isready succeeded while test reconnect/cleanup still used the old endpoint; the initial financial restart run failed before state assertions.
- Fix: coordinator refreshes only the owned fixture's private endpoint, verifies external TCP readiness and same labelled volume, passes a validated port-only marker; the test updates fixture URL hosts before fresh pools. Shared fixture cleanup preserves its original control database/user while using its current host.
- Regression: internal/integration/financial_restart_test.go :: TestFinancialDatabaseRestart, actual before failure and corrected same-container/same-volume pass, including cleanup. [Evidence](../evidence/phase4/2026-12-09/financial-acceptance/README.md). No proxy/newcontainer/globalnetwork configuration or production source change.
- Status: corrected and independently source/evidence-reviewed. This protects the controlled test, not host power-loss or backup/restore guarantees.


## BUG-014 — Controlled report SQL accepted an unsupported exclusive end

- Scenario/cause: the new schedule function checked its first date and future close, but did not restrict the calculated exclusive end to the supported1900–9999date range. A direct controlled call with annual first_from9999-01-01 could persist an end in year10000; the ordinary Go/API path already rejected it. This was a SQL/Go validation inconsistency, not a demonstrated HTTP authorization bypass.
- Fix: migration007 validates the computed exclusive end with finance_date, and independently validates capture end dates. No earlier migration or accepted hash format changed.
- Regression: internal/ledger/report_schedule_test.go :: TestReportSchedulesPostgres constructs the direct controlled call and requires ErrInvalidInput. [Before](../evidence/phase5/2026-12-10/schedules/upper-bound-before.txt) failed specifically because SQL returned nil; [after](../evidence/phase5/2026-12-10/schedules/upper-bound-after.txt) passed. The separate malformed-watermark case uses an otherwise valid next period and checks exactAP004/capture-watermark-mismatch so a wrong earlier error cannot satisfy it.
- Status: fixed and independently source/test-oracle reviewed during5.1. Final full-suite outcome is recorded with the [increment evidence](../evidence/phase5/2026-12-10/schedules/README.md).


## BUG-015 — Manual report requests could occupy automatic issuance IDs

- Scenario/cause: initial report creation accepted the internal `auto:<capture UUID>` request namespace. A manual request for capture A could consume capture B's automatic key, causing later automatic B issuance to conflict instead of progressing. No worker outage in production is claimed.
- Fix: reserve exact `auto:` at public HTTP/service entry points; internal bounded issue-due retains its separate automatic path. Successful existing manual retry bindings remain unchanged.
- Regression: internal/ledger/report_snapshot_test.go :: TestReportSnapshotsPostgres checks cross-capture alias refusal with no report/event/task mutation and then successful automatic issuance. [Before](../evidence/phase5/2026-12-10/reports/auto-alias-before.txt) failed because the reserved manual request returned nil; [after](../evidence/phase5/2026-12-10/reports/persistence-focused.txt) passes. HTTP integration also requires400 for reserved IDs.
- Status: fixed after independent review; final-source full-suite evidence recorded in the [increment](../evidence/phase5/2026-12-10/reports/README.md).

## BUG-016 — Report verifier expected the wrong committed JSON field order

- Scenario/cause: ledger report events commit a typed summary in fixed field order. The offline verifier and its original synthetic fixtures encoded the same fields through a sorted map, so exact-byte verification rejected genuine application-produced report events. The real retained HTTP export returned409 despite model tests passing. Earlier static review missed this interoperability defect.
- Fix: verifier expects the actual typed production field order; no byte comparison was relaxed and no producer/event/hash format was rewritten. Fixtures now use producer-order serialization, with a literal golden-order test.
- Regression: actual HTTP failure in [initial integration](../evidence/phase5/2026-12-10/reports/http-focused-second.txt); [focused failing-before](../evidence/phase5/2026-12-10/reports/event-order-before.txt) and [passing-after](../evidence/phase5/2026-12-10/reports/event-order-after.txt). internal/integration/report_snapshots_test.go :: TestReportSnapshotsHTTPAndOfflineCLI exercises the real retained download, verifier, source-built CLI and localhost worker; [completed workflow](../evidence/phase5/2026-12-10/reports/http-focused-complete.txt) passes.
- Status: corrected and independently compared with an actual synthetic exported proof. Private diagnostic files were local only; temporary diagnostic code removed. Initial unused-import and worker private-directory/origin fixture failures are retained as separate attempts, not additional application defects.


## BUG-017 — Dedicated signer source image omitted the report model dependency

- Scenario/cause: Dockerfile.signer copied ledger and finance sources but omitted internal/reports after report_snapshot.go began importing it. Whole-repository builds passed, while the dedicated signer source closure could not build.
- Fix: copy internal/reports into the signer build stage. No dependency/toolchain/image version change.
- Regression: scripts/test_signer_build_context.py stages the actual first-stage COPY inputs and builds the signer offline for Linux with CGO disabled. A second case rejects source ancestor symlinks escaping the repo. [Before](../evidence/reviews/2026-12-11-system/signer-context-before.txt) fails for the exact missing package; [after](../evidence/reviews/2026-12-11-system/signer-context-after.txt) and [final Linux check](../evidence/reviews/2026-12-11-system/final/signer-context.txt) pass. make tooling-test includes the check. This is source-closure proof, not a Docker image/runtime build.
- Status: fixed and independently inspected/executed offline by application-security reviewer; final system gates pass.

## BUG-018 — Mobile grid/table intrinsic width expanded the document viewport

- Scenario/cause: a mobile 1fr grid track retained an intrinsic minimum, and the wide event table could still enlarge the root viewport despite its scroll wrapper. At a390px phone width, initial public layout expanded to650px; after the grid/header fix the actual signed-in table still expanded to705–740px. The initial security-page-only layout check missed that second case.
- Fix: mobile minmax(0,1fr) track, wrapping bounded account/header content and layout+inline-size containment on the existing horizontally scrollable table wrapper. No column hiding or financial-screen redesign.
- Regression: scripts/verify_layout_browser.py/.mjs and opt-in TestSystemLayoutBrowser wait for actual assets/intended content, check four existing view layouts with long tenant text at390/768/1440, require visible table width/overflow and working scrollLeft. [Initial before](../evidence/reviews/2026-12-11-system/layout-before/layout-measurements.json), [signed-in failure](../evidence/reviews/2026-12-11-system/person-confirmed/person-browser.json), [measured fresh containment alternatives](../evidence/reviews/2026-12-11-system/layout-fresh-probes/layout-measurements.json), [final12cases](../evidence/reviews/2026-12-11-system/layout-verified/layout-measurements.json). Actual user replay independently checks signed-in mobile layout and exact PG103 state in [person-verified](../evidence/reviews/2026-12-11-system/person-verified/person-browser.json).
- Status: fixed; screenshots inspected and independent test-oracle review retained. Initial false hypothesis about viewport switching was ruled out by fresh static table reproduction; failed attempts preserved.

## BUG-019 — Recovery coordinator did not propagate a failed Go result

- Category: test-harness reporting defect; does not invalidate a recorded Go PASS with exact state oracles.
- Scenario/cause: the owned recovery coordinator recorded p.wait() exit_code but could finish with process exit0 when the Go test failed. Consumers relying only on coordinator status could report a false pass.
- Fix: propagate the stored test exit code after cleanup; final system gate runner also returns failure if any recorded check fails.
- Regression: [exit gate](../evidence/reviews/2026-12-11-system/recovery-exit-gate.json) executes the actual terminal AST exit node with simulated Go0/7 and requires coordinator0/7. The final coordinator/test rerun passes with matching source hashes and cleanup in [recovery result](../evidence/reviews/2026-12-11-system/recovery-1796963601159560000.json). [Preserved coordinator source](../evidence/reviews/2026-12-11-system/run_system_recovery.py.txt). No invented full failed-run replay is claimed beyond the retained fixture failures and code-level finding.
- Status: corrected and independently reviewed. Truncated archive checks remain restore-failure/incomplete-snapshot checks; power-loss/independent-custody guarantees are not inferred.


## BUG-020 — Delayed unauthorized response cleared a newer browser session

- Scenario/cause: a request started under an older session returned401 after logout/relogin; the shared API helper unconditionally cleared the replacement session.
- Fix: capture the application generation when sending the request; only the current generation may clear a session on401.
- Regression: web/app_test.mjs, `an old-session unauthorized response cannot clear a replacement session`; actual failing-before against the preserved pre5.3 app source in [stale401-before](../evidence/phase5/2026-12-11/financial-ui/stale401-before.txt), final frontend pass.
- Status: fixed; independent final appsec review and current checks in [5.3 evidence](../evidence/phase5/2026-12-11/financial-ui/README.md).

## BUG-021 — Ambiguous financial mutations lost their exact retry command

- Scenario/cause: review/approval POST500/503 handlers cleared loaded state and deleted a command that the sender had intentionally retained; temporary same-identity capability-check failures also erased it. A committed-but-lost response could be retried as a new review command.
- Fix: retain frozen payload/request ID through transport/server ambiguity and temporary authorization-check unavailability; disable actions until the same identity is revalidated. Confirmed identity change/logout clears all commands; failed explicit run reads/conflicts still invalidate actionable state.
- Regression: web/finance_test.mjs actual-controller review/approval ambiguous-response and same-identity outage cases require byte-identical outgoing bodies. Real Chrome Fetch interception loses a committed finalize response and retries the exact body; the Go/PG oracle requires exactly two accepted sources and six total events/tasks.
- Status: independently source-confirmed during implementation, fixed and final checks pass. No separate original pre-fix controller file is claimed.

## BUG-022 — Old-session callbacks erased replacement-session commands

- Scenario/cause: delayed POST success unconditionally deleted a command by name; delayed403 could suspend a newer identity. A later retry could silently acquire a new request ID.
- Fix: command cleanup and suspension require both the captured generation and the exact command object to remain current.
- Regression: web/finance_test.mjs actual-controller delayed old-session success/403 cases preserve the replacement command and identical retry body. Deferred run GET after logout separately cannot restore UI/actions.
- Status: independently source-confirmed, fixed and final Node regression pass; not a claim that all browser race interleavings were exercised.

## BUG-023 — UI refused an approvable unresolved review state

- Scenario/cause: an unresolved_count==0 UI gate prevented explicit approval even when all required exceptions had eligible `needs_information` dispositions. Backend semantics permit that approval while preserving the unresolved variance.
- Fix: the UI requires explicit confirmation/current authority; the server determines disposition and independence eligibility. Display unresolved count separately from approval.
- Regression: actual-controller approval submits despite unresolved1; actual Chrome reviewer records needs_information and approves, and the real PG oracle requires approved=true, unresolved1 and variance1paise without changing source data.
- Status: fixed before final browser acceptance; no financial/backend rule was weakened.

## BUG-024 — Approved runs could not receive follow-up review in the UI

- Scenario/cause: review controls/handler incorrectly rejected approved runs, although the backend accepts new append-only reviews and invalidates current approval when the review head advances.
- Fix: remove only the review's approved-state gate; retain approval's separate explicit gate and backend enforcement.
- Regression: web/finance_test.mjs `an approved run permits follow-up review and reloads the server approval state`; existing real-PG reconciliation tests verify the server's historical approval/new-head semantics.
- Status: independently confirmed and final-source regression/review pass.

## BUG-025 — Failed permission refresh left a misleading Working status

- Scenario/cause: pre-command session refresh failed and suspended the controller, incrementing its generation; the old work catch was correctly fenced but therefore never replaced Working with the error.
- Fix: suspension directly renders the specific error in safe status regions and disables actions, while preserving an ambiguous command for the same identity.
- Regression: web/app_test.mjs verifies the session503 message is passed to suspension and no POST occurs; web/finance_test.mjs actual-controller refresh503 checks visible error/disabled controls/no mutation. [Actual before failure](../evidence/phase5/2026-12-11/financial-ui/refresh-error-before.txt), final frontend pass.
- Status: fixed and independently re-reviewed on final source.

## BUG-026 — Long CSV header guidance widened the mobile viewport

- Scenario/cause: unbroken comma-separated header guidance overflowed its financial panel. Actual Chrome requested390px but measured innerWidth/document scroll404 despite correctly contained tables.
- Fix: allow financial panel-note words to wrap anywhere; do not hide overflow or clip tables.
- Regression: scripts/verify_financial_ui_browser.mjs checks both financial screens at390/768/1440, document width and actual internal table scrolling. [Before diagnosis](../evidence/phase5/2026-12-11/financial-ui/layout-diagnosis/layout-diagnosis.json), [passing browser and PG](../evidence/phase5/2026-12-11/financial-ui/browser-layout-fix/result.json).
- Status: fixed with one CSS rule, independently inspected and real Chrome retested; screenshot inspection recorded.


## BUG-027 — Malformed successful report/schedule responses retired frozen retry commands

- Scenario/cause: Phase5.4 send() deleted a command immediately after a parsed2xx response, before the caller validated the schedule ID or report shape. A2xx{} response produced unknown-outcome/reuse-ID instructions but an unchanged second submission received a new request ID, potentially duplicating an already accepted immutable operation.
- Fix: retain the exact command until the caller validates and accepts the successful response; delete only the still-current matching command. Known rejected requests retain their existing error rules.
- Regression: web/reports_test.mjs `malformed 2xx registration and issuance responses retain the exact frozen command for retry` asserts identical outgoing bodies and messages for both workflows. Independent correctness reviewer reproduced different request IDs on the original implementation, then verified final fix and11report tests; no historical pre-fix source/log artifact was saved and none is claimed.
- Status: fixed, independently re-reviewed on reports.mjs SHA256a7412401e5d1b411ea136f5dce03bcc753f96501aff8ef90dd9e79a48cc9af7d; actual final frontend checks in [5.4 evidence](../evidence/phase5/2026-12-12/report-ui/README.md). A malformed production-server response or production duplicate is not claimed to have occurred.

## BUG-028 — Permission changes during report preflight left Working displayed

- Scenario/cause: refreshing permissions could change scopes and increment the report generation before a command. The correctly fenced old work catch then suppressed its error, leaving Working instead of explaining revoked access. Controls were already protected; no authorization bypass occurred.
- Fix: the current sessionChanged scope branch renders a specific permission-change/disabled/reload message while invalidating actionable selection and stale callbacks.
- Regression: web/reports_test.mjs `scope revocation during precommand refresh sends no POST and replaces Working with a permission message` checks zero POST, explicit message and hidden/disabled mutation controls. Source-confirmed before fix, final actual-controller regression and independent final appsec/correctness review pass.
- Status: fixed in the same final report-controller revision; source identity/results/remaining limits recorded in [5.4 evidence](../evidence/phase5/2026-12-12/report-ui/README.md).


## BUG-029 — Skip link changed the current financial view

- Scenario/cause: href #main triggered the SPA hash router, which treated main as an unknown view and selected overview. Keyboard users lost their current Reports view instead of skipping navigation.
- Fix: the skip link explicitly focuses main and prevents route mutation; navigation remains unchanged.
- Protection: web/app_test.mjs `skip link focuses main without changing the financial route`; real Chrome native Enter probe checks current Reports plus main focus. [Actual before probes](../evidence/phase5/2026-12-12/ui-acceptance/browser-before2/acceptance-probes.json), [final acceptance](../evidence/phase5/2026-12-12/ui-acceptance/README.md).
- Status: fixed and independently reviewed; no blanket assistive-technology certification.

## BUG-030 — Mobile layout hid the only sign-out control

- Scenario/cause: max-width820 CSS hid sidebar-bottom containing the sole logout button, preventing normal visible mobile sign-out.
- Fix: hide only sidebar metadata/copy at narrow widths; retain the authenticated sign-out button.
- Protection: actual browser keyboard/visibility probes at320/390/768/1440 and ordinary authenticated logout/session clearing, plus existing Node lifecycle checks. Source-confirmed before change; final rendered checks pass.
- Status: fixed; [evidence and samples](../evidence/phase5/2026-12-12/ui-acceptance/README.md).

## BUG-031 — Delayed ledger export could download after logout or revoked authority

- Scenario/cause: the older generic ledger-export handler lacked the generation/body-await/scope guards already used by financial/report exports. Deferred old-session responses could still create a file after logout.
- Fix: fence before and after fetch/body, then refresh current session policy and recheck generation/export scope before creating a download; suppress stale errors/feedback.
- Protection: web/app_test.mjs `ledger export cannot download after logout during fetch or response body` and `ledger export rechecks permission after body and preserves ordinary authorized downloads`. Actual Node failure-before and final49passes are retained under [5.5 evidence](../evidence/phase5/2026-12-12/ui-acceptance/README.md); independent reviewer reproduced old handler downloadClicks1 after logout.
- Status: fixed/independently verified. Already delivered authorized bytes cannot be recalled from memory; this prevents stale file creation, not network time travel.

## BUG-032 — Logout intent left browser authority active until DELETE completed

- Scenario/cause: local generation/session stayed active while waiting for server sign-out, allowing old callbacks to act during that interval. An overlapping new login also risks a late old cookie-clearing response.
- Fix: start DELETE with the current CSRF header, clear local authority immediately, block login until it settles and report unconfirmed server sign-out truthfully on failure.
- Protection: web/app_test.mjs `logout intent clears browser authority and blocks login until server reply settles`; deferred DELETE proves immediate local clear/zero overlapping login requests. Before failure and final pass retained.
- Status: fixed/independently reviewed; backend logout failure is not falsely presented as confirmed server-session termination.

## BUG-033 — Old append completion restored stale UI feedback after logout

- Scenario/cause: append success/error callbacks reset dialogs, displayed the old sequence and refreshed after the originating session ended.
- Fix: fence append result/error handling by captured application generation; do not try to reverse an already accepted transaction.
- Protection: web/app_test.mjs `old append completion after logout cannot restore dialog feedback or refresh a session`; actual before failure sent extra refresh requests and final case suppresses stale feedback/requests.
- Status: fixed, final-source review passed; no cross-tenant backend write is claimed from this frontend race.

## BUG-034 — Long tenant context overflowed desktop header

- Scenario/cause: desktop flex account/tenant content retained automatic minimum width; a128character tenant stress value pushed the avatar/header outside the1440viewport (document scroll1444). Narrow-only wrapping rules did not cover desktop.
- Fix: global shrinking/wrapping account and tenant bounds, flexible header height and a fixed-size avatar.
- Protection: actual populated7view×4width browser probes with long tenant labels, document width and screenshots. [Before](../evidence/phase5/2026-12-12/ui-acceptance/browser-after1/acceptance-probes.json) and final source-linked acceptance retained.
- Status: fixed; no clipping/overflow hiding used.

## BUG-035 — Recent activity layout overflowed at320CSSpixels

- Scenario/cause: narrow recent-activity rows kept icon/text/nowrap timestamp columns and unbreakable resource IDs, widening the page to323. An initial single-column metrics experiment did not fix the failure and was reverted.
- Fix: allow resource text to wrap; use a narrow two-column activity layout with timestamp on its own line. Keep the original metric arrangement.
- Protection: actual320overview before width323/scroll323 and final width320/scroll320; all populated7view×4width probes and local table scrolling remain asserted.
- Status: fixed after measured failure; failed metric hypothesis is not recorded as a successful fix.

## BUG-036 — Reduced-motion preference disabled unrelated financial styles

- Scenario/cause: missing closing brace after reveal keyframes left typography, financial forms/layout/focus rules inside prefers-reduced-motion:no-preference. Under reduce, focused export selects fell back to auto1px outline/default19px height despite real focus-visible=true.
- Fix: close only the animation media block before print/shared rules; reduced motion still suppresses transitions while retaining form/layout/focus styling.
- Protection: actual reduced-motion browser focus checks initially failed four times with computed style/screenshot evidence in browser-diagnostics, then passed after the one-brace fix. Independent reviewer confirmed baseline unmatched media depth1 versus final0.
- Status: fixed/independently reviewed; final rendered accessibility/reflow/download proof and explicit remaining limits in [5.5 evidence](../evidence/phase5/2026-12-12/ui-acceptance/README.md).

## BUG-037 — Contrast sampling excluded animated main content (test harness)

- Scenario/cause: audit ran40ms into a200ms reveal animation; nonunit-opacity exclusion removed most core content despite a passing contrast result. Reports sampled16 nodes and excluded231.
- Fix: await finite animations with a bounded wait, independently require visible view opacity1, retain before/after settlement diagnostics and original contrast thresholds/exclusions.
- Protection: actual settled seven-view/four-width run samples247–250 report nodes and276–279 reconciliation nodes with zero exclusions in those views; each audit records counts and fails on low contrast. Reviewer independently checks coverage rather than treating zero failures as sufficient.
- Status: sampling corrected; [preserved attempts and final acceptance](../evidence/phase5/2026-12-12/ui-acceptance/README.md). No production change for this issue.

## BUG-038 — Chrome profile cleanup raced owned process shutdown (test harness)

- Scenario/cause: after successful browser probes, immediate recursive profile removal raised ENOTEMPTY while Chrome was still exiting; coordinator and Go acceptance correctly failed.
- Fix: observe actual owned-child exit after bounded TERM, escalate only that child to KILL if needed, refuse deletion before exit and retry transient removal failures on the unique owned profile. Always record cleanup outcome and fail completion if cleanup fails.
- Protection: the full actual acceptance rerun asserts successful coordinator/Go exit and recorded child-exited/profile-removed results. The original failure remains in browser-settled/driver.txt; no filesystem mock substitutes for runtime cleanup proof.
- Status: fixed and independently reviewed; actual final coordinator/Go exit0 and cleanup records child exit/profile removal, TERM only/no KILL. [Final run and limits](../evidence/phase5/2026-12-12/ui-acceptance/README.md).

## BUG-039 — New deployment secret loader omitted file-owner validation

- Scenario/cause: initial6.1 loader checked trusted parents and0400/0600 file permissions but did not verify the file owner. A foreign-owned file readable through privileged access/ACL could remain mutable by that owner. Independent review identified the missing check; no full foreign-owner filesystem exploit was reproduced.
- Fix: Linux/macOS require root/currentEUID ownership before opening, on the opened descriptor and in final metadata checks. Other platforms fail closed for private deployment files.
- Protection: TestDeploymentFileOwnershipPolicy covers root/current/foreign/missing ownership metadata without chown; existing unsafe path, permission, symlink, size and key tests remain.
- Status: implemented and independently reviewed. [Evidence and limits](../evidence/phase6/2026-12-13/deployment/README.md).

## BUG-040 — New probe CA loader allowed replaceable trust paths

- Scenario/cause: initial probe read CA files using public-file rules that did not validate parent trust. An actor able to replace a configured trust anchor could cause the probe to trust an unintended endpoint. CA certificates are public data but their integrity is security-sensitive.
- Fix: use the same trusted private path, owner and0400/0600 mode policy as deployment secrets for optional CA files. Document the intentionally restrictive configuration.
- Protection: actual valid-CA probe positive plus TestProbeRejectsReplaceableCATrust publicfile/writabledirectory/symlink negatives. Controlled isolated prior-policy copy fails specifically on publicfile/writabledirectory; finalcode passes. No realcredential exfiltration attempted.
- Status: fixed and independently reviewed. [Before](../evidence/phase6/2026-12-13/deployment/ca-regression-before.txt), [after](../evidence/phase6/2026-12-13/deployment/extra-security-regressions.txt).

## BUG-041 — Recovery coordinator dropped blank database URL options

- Scenario/cause: new6.2 fixture URL parser used parse_qs without keep_blank_values. Unknown blank options such as host= disappeared before exact-query validation, allowing unexpected connection options to reach fixture inspection. This was a coordinator safety defect, not an application mutation endpoint.
- Fix: retain blank values and require exactly one sslmode=disable option. Reject unknown, blank and duplicate options before Docker inspection or mutation.
- Protection: test_wrong_target_urls_never_inspect_or_mutate covers blank host/unknown/sslmode and duplicates. Independent pure reproduction and before-fail/after-pass logs retained. No foreign database or container was touched.
- Status: fixed and independently reviewed. [Evidence](../evidence/phase6/2026-12-13/reliability/README.md).

## BUG-042 — New restart coordinator omitted legacy endpoint handshake

- Scenario/cause: financial database restart test recovered PostgreSQL but failed because the coordinator signalled restarted without the existing harness's required restarted.json endpoint file.
- Fix: write the validated pinned port as endpoint metadata before signalling restart. The coordinator still rejects changed bindings and never accepts target instructions from markers.
- Protection: test_restart_endpoint_is_published_before_restart_signal checks the file content at signal time. Actual financial restart attempt1 fails at the missing endpoint; attempt2 passes.
- Status: fixed and independently reviewed. [Before/after and limits](../evidence/phase6/2026-12-13/reliability/README.md).

## BUG-043 — New report restart fixture published an already published event

- Scenario/cause: root added fin55Publish after h.upload, overlooking upload's existing automatic publication. The synthetic signing helper indexed a nonexistent next event and the test failed before authorizing a database kill.
- Fix: remove the redundant test setup call. No production signer or validation changes.
- Protection: TestReportDatabaseRestart now completes real crash/recovery with exact8committed/9afterretry event expectations, pending work and original frozen-result verification. The original panic and passing retry are preserved.
- Status: test-only fix, independently reviewed. [Attempt1/2](../evidence/phase6/2026-12-13/reliability/README.md).

## BUG-044 — New restore fixture tried to remove a persistent identity

- Scenario/cause: the new Phase6.3 acceptance test deleted checker from its policy and called UpdatePolicyFile. Existing identity history deliberately prohibits removal, so the actual restore test failed with "identity records cannot be removed" after reaching restored financial verification.
- Fix: retain the identity with Revoked=true, assert401 for its command and never reactivate it. No production authorization change.
- Protection: TestBackupRestoreAcceptance now exercises persistent revocation on the recovered service and completes the remaining old/foreign/corrupt archive negatives. Attempt1 fails for the intended policy violation; attempts2/3 pass with the corrected fixture.
- Status: test-only fix; independent final review recorded in the [Phase6.3 evidence](../evidence/phase6/2026-12-14/backup-restore/README.md).

## BUG-045 — Physical recovery log state omitted required counters

New coordinator passed empty log counters, causing capture_log to fail on its first ordinary line; actual physical attempt1 did not produce valid recovery proof. Initialize counters, join pump before closing log, preserve primary failure and fail cleanup/log errors. Regression checks ordinary first-line capture and cleanup error propagation. Actual attempt3 passes. Test-tool defect only.

## BUG-046 — PITR sentinel reused an accepted source

New physical test reused original invoice CSV and expected201; actual attempt2 correctly returned idempotent replay200. Use distinct PART300 versus original200/postbackup250. Preserve201/new ninth-event and sentinel-exclusion assertions. Actual attempt3 proves selected8-event recovery excludes9. No production change.

## BUG-047 — Recovery reset lacked cross-cluster volume exclusion

Independent review found labelled source/target could alias a volume, making destructive target reset unsafe. Require distinct ports/identities and disjoint owned volume sets before process/mutation; validate reset mode/WAL name before removal. Pure fresh/physical safety regressions reject shared volumes before Go or mutation. No actual source deletion observed. Fixed before live physical restore.

## BUG-048 — Storage helper timeout cleanup could interrupt result/restart

New bounded tmpfs helper initially lacked invocation-owned timeout cleanup; review caught possible surviving helper. Unique name, label-checked removal, independent restart attempt and explicit cleanup/restart failure reporting now protect timeout paths. Nine pure tests include cleanup inspection timeout and restart timeout with persisted FAIL results. Actual storage2 passes normal OS fault recovery; no PostgreSQL fsync claim.

## BUG-049 — Streaming checkpoint verifier masked unrequested tail deletion

- Scenario/cause: During independent read-only review of Slice 1A (`verify_stream.go`), `HasRequestedTarget(cp.RecordCount)` ran before `TotalEntries() < cp.RecordCount`. A truncated or wiped history whose scan had not pre-registered `cp.RecordCount` still failed closed, but reported `CHECKPOINT_BOUNDARY_NOT_CAPTURED` instead of `TAIL_DELETION_DETECTED`.
- Fix: Check `summary.TotalEntries() < cp.RecordCount` before `!summary.HasRequestedTarget(cp.RecordCount)`, preserving parity with `VerifyChainWithCheckpoint` while still rejecting unrequested boundaries at `<= TotalEntries()`.
- Protection: `verify_stream_test.go :: TestVerifyCheckpointAgainstSummaryNegativeCases/tail_deletion_unrequested_and_full_wipe` asserts exact `TAIL_DELETION_DETECTED` parity for both unrequested truncation and full-table wipe (`0` records).
- Status: fixed before integration and independently re-reviewed. [Evidence](../evidence/streaming-core/2026-12-15/slice-1a/README.md).

## BUG-050 — Streaming checkpoint verifier did not enforce v2-only policy on legacy-scanned summaries

- Scenario/cause: Independent read-only review of Slice 1A (`verify_stream.go`) found that `VerifyCheckpointAgainstSummary` and `VerifyCheckpointPolicyAgainstSummary` did not check `summary.UsedLegacyV1()`, allowing a `ChainSummary` produced by a `legacyV1Fn`-enabled scanner to pass a strict v2-only checkpoint caller.
- Fix: Reject `summary.UsedLegacyV1() == true` fail-closed (`LEGACY_V1_NOT_ALLOWED`) in `VerifyCheckpointAgainstSummary` and `VerifyCheckpointPolicyAgainstSummary`, and expose explicit opt-in `VerifyCheckpointWithLegacyAgainstSummary` and `VerifyCheckpointPolicyWithLegacyAgainstSummary` for callers permitting verified legacy prefixes.
- Protection: `verify_stream_test.go :: TestVerifyCheckpointAgainstSummaryNegativeCases/legacy_v1_summary_v2_only_vs_opt_in` verifies strict rejection and explicit legacy opt-in parity against `VerifyChainWithCheckpoint*`.
- Status: fixed before integration and independently re-reviewed. [Evidence](../evidence/streaming-core/2026-12-15/slice-1a/README.md).

## BUG-051 — Legacy streaming `evidence.VerifySummary` omitted `ValidateEvents` metadata checks

- Scenario/cause: Both independent read-only reviewers of Slice 1B found that `evidence.VerifySummary` relied solely on `StreamVerify`'s hash-chain check and omitted `evidence.ValidateEvents` metadata invariants (non-empty `ID`/`Actor`/`Action`/`Resource`, non-zero `OccurredAt`, valid JSON `Data`, and duplicate `ID` rejection), allowing malformed metadata such as `0001-01-01T00:00:00Z` to pass `/api/status` and `/api/events` while failing `/api/export`.
- Fix: Added opt-in `ValidateEventMetadata` to `ledger.StreamOptions` (enforcing all per-event checks plus bounded SHA-256 duplicate-ID tracking up to `MaxMetadataIDEntries=10000`), sealed `HistorySummary.MetadataValidated()`, required `summary.MetadataValidated()` in `evidence.VerifySummary`, and enabled `ValidateEventMetadata: true` in legacy streaming HTTP paths.
- Protection: `internal/ledger/stream_test.go :: TestStreamMetadataValidationAndDefensiveGuards` (all 7 malformed-metadata cases on self-consistent chains + cap check) and `internal/evidence/evidence_stream_test.go :: TestVerifySummaryParityAndMetadataEnforcement`.
- Status: fixed before integration and independently re-reviewed. [Evidence](../evidence/streaming-core/2026-12-15/slice-1b/README.md).

## BUG-052 — Legacy streaming `POST /api/events` omitted pre-commit capacity guard

- Scenario/cause: Independent PostgreSQL/HTTP review of Slice 1B found that legacy streaming `POST /api/events` scanned existing history with `MaxEvents=10000`/`MaxBytes=16MiB` without checking headroom before committing a new event, allowing event #10,001 to commit and then fail subsequent `/api/status` and retry scans with `ErrSnapshotLimit`.
- Fix: Added the `!exists` pre-commit `10,000`-event / `16 MiB` capacity guard to the legacy streaming append check in `internal/httpapi/server.go`, preserving identical retry-at-capacity (`201`) and conflict (`409`).
- Protection: `internal/httpapi/stream_status_export_test.go :: TestLegacyModeStreamingStatusExportSeparationAndCapacityGuard` verifies refusal (`503 history_snapshot_limit`) for a new event at 10,000 events, `201` for identical retry at cap, and unaffected `/api/status` and `/api/export`.
- Status: fixed before integration and independently re-reviewed. [Evidence](../evidence/streaming-core/2026-12-15/slice-1b/README.md).

## BUG-053 — Publication worker accepted self-loop idle `signer.Result` prior to external custody upload

- Scenario/cause: Independent crypto/trust-state review of Slice 1B found that under an idle lease (`lease.Sequence == 0`), a non-advancing `signer.Result` (`frozen.State == current.State`, `len(Receipts) == 0`) passed `RecoverAdvanceStream`'s idempotent replay branch and performed irreversible external Vault/custody uploads before failing SQL completion (`PreviousStateSHA256 == StateSHA256`).
- Fix: Added an explicit forward-progression check (`frozen.State.Checkpoint.Sequence != current.State.Checkpoint.Sequence+1 || workerSHA(stateBytes) == previous`) in `internal/publication/worker.go` strictly before any `w.Custody.Publish` call.
- Protection: `internal/publication/stream_worker_test.go :: TestWorkerStreamQueuePathAndSelfLoopRejection` asserts `ErrTrust` and `0` external custody publishes on a self-loop idle result.
- Status: fixed before integration and independently re-reviewed. [Evidence](../evidence/streaming-core/2026-12-15/slice-1b/README.md).


## BUG-054 — Copied active streaming verifier shares prefix commitments

- Scenario/cause: `b := *a` copies an active exported ChainVerifier but shares its mutable prefix map. Separate valid chains A/B overwrite the shared boundary; Finish on A seals B's prefix alongside A's head.
- Impact: authentic checkpoint for B passes streaming summary verification against the inconsistent A summary while slice verification rejects it. No remote HTTP exploit demonstrated.
- Reproduction: [independent review and deterministic race-enabled failing test](../evidence/reviews/2026-12-16-streaming/README.md). Expected-behavior test kept as an overlay artifact; production and existing test source unchanged.
- Initial status: confirmed OPEN on 2026-12-16 during the test-only task; original suite did not cover the case.
- Resolution: owner authorized fix; active prefixes now use independent inline fixed-capacity storage. Permanent `verify_stream_copy_test.go::TestChainVerifierCopiesKeepIndependentPrefixCommitments` fails before/passes after, including intermediate prefixes and authentic wrong-branch checkpoints. Independent crypto review has no actionable finding; fresh real-PG18 full race/vet/build/tooling checks pass. [Fix evidence and retained limitations](../evidence/reviews/2026-12-16-bug054/README.md). Status: fixed and regressed within scope.


## BUG-055 — Streaming offline verification retained mutable caller key policy

- Scenario/cause: VerifyStream held caller-owned ring.Keys across Reader callbacks; changing it after header validation changed the final decision on an otherwise valid stream.
- Fix: clone Keys before any read. Regression TestVerifyStreamFreezesCallerKeyring fails before/passes after; final full race run includes it.
- Status: fixed during Slice2 before acceptance; independent review has no remaining finding. [Evidence](../evidence/streaming-core/2026-12-16/slice-2/README.md). No remote signature bypass demonstrated.

## BUG-056 — Streaming verifier rejected existing report-event JSON field order

- Scenario/cause: comparing stored Data with generic ingestion's sorted-map output rejected compact declared-order JSON from existing reportEvent producers.
- Fix: validate payload without replacing its bytes, require RawMessage transport to preserve them exactly, and feed original Data into the chain verifier. Production history/format unchanged.
- Regressions: TestHistoryVerifierPreservesReportEventFieldOrder fails before/passes after on actual production reportEvent; TestRetainedStreamReportEventCompatibility verifies actual controlled report schedule/sign/publish/stream and default-v1 exact Data bytes. Duplicate/malformed/transport-rewrite negatives remain protected.
- Status: fixed during Slice2; independent review and final real-PG18 race run pass. [Evidence](../evidence/streaming-core/2026-12-16/slice-2/README.md).


## BUG-057 — Performance preflight rejected a valid random localhost port

- Scenario/cause: Docker retains an empty HostPort in HostConfig when asked to allocate a random port, while NetworkSettings contains the actual resolved port. Calibration required both to equal the resolved value, rejecting the explicitly approved isolated fixture before workload startup.
- Fix: accept either the exact fixed request or the localhost-only empty-port request; still require the exact resolved localhost port, full container identity, owned volume, PG18 and approved CPU/RAM limits.
- Regression: `scripts/test_performance_calibration.py::PerformanceSafety.test_random_port_request_requires_exact_resolved_localhost_binding` accepts the valid allocation and rejects a wildcard resolved listener. Initial failed preflight and subsequent passing smoke are retained in December17 performance evidence.
- Status: fixed in test tooling; production unchanged. Other guard cases remain covered.

## BUG-058 — Calibration progress could be read while truncated

- Scenario/cause: the earlier Go harness overwrote progress JSON in place while Python read it. A reader could observe incomplete JSON and abort a healthy workload; failed runs also lacked complete partial counters. This is an instrumentation reliability defect, not a demonstrated product failure.
- Fix: publish complete Go snapshots by temporary-file rename, tolerate unavailable progress samples in Python, persist partial observations and triggering resource samples. Keep full observations in one partial-result artifact rather than duplicating them in every resource sample.
- Regression: `TestCalibrationAtomicSnapshots` concurrently parses snapshots and checks failure retention; Python `test_partial_progress_is_unavailable_not_a_failed_workload` covers malformed/unavailable-to-valid transitions. Static race identified during independent review; no fabricated prior runtime failure is claimed.
- Status: fixed in harness. Independent read-only review also confirms separate arrival scheduling and streaming signing adoption; in-flight cancellation, reversed response order and timeout persistence combinations remain additional test coverage opportunities.


## BUG-059 — Shared HTTP JSON decoder accepted ambiguous fields

- Scenario/cause: encoding/json DisallowUnknownFields still accepts repeated fields, case aliases and invalid UTF8 replacement. Generic event/login/bundle requests did not meet the existing strict-schema target. Original-decoder tests reproduce201 event acceptance (duplicate ID/actor/action/data and invalidUTF8 actor),200 login/session creation and200 nested bundle acceptance. No authorization bypass demonstrated; low severity.
- Fix: bounded UTF8/token/depth/exact reflected-field preflight rejects duplicate keys and typed field aliases before typed decoding or side effects. Dynamic Data key case and original RawMessage bytes remain intact; existing ledger canonicalization and v2 hashes/wire responses are unchanged. Valid clients retain whitespace/order/numeric spelling behavior.
- Regressions: internal/httpapi/decode_security_test.go TestDecodeSecurityEvents/Session/Bundle/Parser/ValidEventBytes and legacy compatibility. Requests reject400 without store calls/session creation; nested escaped duplicate keys, unknown/case fields, invalidUTF8, trailing/oversized/deep input covered. Existing-decoder overlay reproduces added negatives without reverting shared source. Initial incorrect new handler byte expectation was corrected to existing ValidateInput canonicalization; failure retained.
- Independent review/focused offline race pass on frozen files; broader offline and pending realPG/transport status are recorded in [Phase6.5 evidence](../evidence/phase6/2026-12-17/security/README.md). No external certification or all-system security claim.


## BUG-060 — Financial browser failure discarded diagnostic observations

- Test-tooling defect: original financial browser driver wrote collected checks/responses only on successful journey; its first proposal-readback timeout retained no such observations. That timeout's underlying cause remains unproven, and no product defect is asserted.
- Fix: persist diagnostic observations before cleanup on either outcome, even if optional CDP state/screenshot capture fails. Added native click hit-testing, focus/select-all/exact-value and form-submit assertions to make future interaction failures explicit; no DOM click/submit bypass or credential-value logging.
- Protection: existing browser journey now enforces those input/submit guards and durable review readback. [Diagnostic-capture regression](../evidence/phase6/2026-12-17/security/runtime/diagnostic-capture-check.mjs) executes the actual capture block with an unavailable CDP channel; committed source fails for absent financial-probes.json, final source retains observations and passes. Before/after outputs retained. Independent test-engineer review accepts closure; final guarded browser run passes.
- Limits: closes diagnostic/tooling weakness, not the original intermittent timeout cause or any application-security finding. [Runtime evidence](../evidence/phase6/2026-12-17/security/runtime/README.md).


## BUG-061 — Candidate build toolchain had reported upstream vulnerabilities (resolved for rebuilt candidates)

- Scanner: existinggovulncheckv1.10.0, officialGoDBlastmodified2026-12-16. CompletedDarwinproductionpackage/Linuxamd64package/Darwintestpackage scans report sixunique Go1.27.4stdlib advisories: GO-2026-7037/7038/7039/7049/7051/7052. Core/finance/report symbolscan reportsGO7038 JSONcallpaths. Staticreachability/exposure, not reproducedapplicationexploit; no inventedseverity.24selectedthirdpartymodules have no reportedfinding inthatcoverage.
- Initial OPEN remediation on December17: ownerapproval forisolatedfixedGo1.26.12 (declaredbaseline) orpatchedcurrentbranch1.27.5, thenrebuildbinary/retest andalignreleasebuilders. Officialstablemetadata/checksumverified; no toolchaininstalledorchanged yet. Existing1.27.4binaries remainaffected. Fullsymbolscan stoppedonmemoryguard andisnot a pass.
- Deterministic protection: installedgovulncheck package reports plus scripts/check_govulncheck_report.py gate advisoriesevenwhenJSONexit0; sevenregressiontests integratedin make tooling-test. Actualreportblockswithgate3/sixadvisories. No suppression or handwrittenstdlibworkaround added. [Evidence/remediation](../evidence/phase6/2026-12-17/security/supply-chain/README.md).


BUG-061 resolution, December18: owner-approved checksumverifiedGo1.26.12 installed project-locally, global1.27.4 untouched. All4candidate executables rebuilt/metadataattest1.26.12; completednative/Linux/testpackage andcore-symbolscans+reportgates0findings. RealPG21packages1126passes18skips,44safeTLSchecks,5browserlanes,format/vet/build/modules/frontend/tooling/cross-builds pass; independentreview no scopedblocker. CI/buildpins fixed. Sixreportedpriorfindings closed ONLY forrebuiltcandidates; historical/unrelated1.27.4binaries remainaffected. FullSSA memory-stop, remoteCI/Dockerbuild/deployment/custody/performance/release remainunverified. [Final evidence](../evidence/phase6/2026-12-18/toolchain-fix/README.md).

## BUG-062 — Linux clean-exit verifier lost authoritative process metadata

- Verification-tooling defect, not an application shutdown failure: actual systemd service stopped successfully but later queried ExecMainCode0, so the original driver could not prove normal exit. Unit garbage collection is plausible, not independently established as the cause. Historical failure is preserved.
- Fix: retain the service through a fixture-only active target; capture one properties snapshot before releasing it. New scripts/check_linux_service_exit.py requires exact observed restarted PID, nonzero ordered timestamps, inactive/dead/MainPID0, Resultsuccess, code1 and status0. Default metadata is never accepted.
- Deterministic protection: scripts/test_linux_service_exit.py six methods cover the observed default0, wrong/missingPID, bad/defaulttimestamps, killed/nonzero/runningprocess and duplicates; integrated in make tooling-test. Real driver additionally verifies SIGKILL code2/status9/originalPID and rejection by the same oracle, then restart and normal exit.
- Final runtime passed on Go1.26.12/Ubuntu24.04/systemd255/PG18.7; tooling103methods pass. Independent final review and exact evidence are in [Linux deployment verification](../evidence/phase6/2026-12-19/linux-deployment/README.md). No Go/product changes; normal exit does not prove in-flight request draining.

## BUG-063 — New live-AWS fixture omitted protected journal parent

- Test-tooling defect: second live attempt completed one-event publication/accounting, then backup63CopyTree could not create its accepted leaf because trust parent was absent. No product failure or accepted deployment was claimed.
- Fix: healthyExportJournal creates private parent first. TestHealthyAWSJournalExportCreatesParent verifies exact copied bytes and0700/0600 modes; overlay removing parent preparation reproduces the original directory failure, final focused race passes. [Evidence](../evidence/phase6/2026-12-19/aws-healthy/README.md).

## BUG-064 — Readiness and probe deadlines rejected valid real-AWS verification

- Confirmed availability failure: real retained-provider verification reaches5sdeadline, same artifacts/credentials complete in9.986445s under60sdiagnostic cap. Original readiness5s and probe5sheader/10stotal cannot accommodate this valid workload; no authentication/integrity bypass demonstrated.
- Fix: readiness15s inside existing20shandler; readiness CLI20sheaders/25stotal; liveness10s/5s and all trust/security/freshness checks preserved. Deterministic API work-budget test fails before/passes after; probeTLS6sresponse fails before/passes after, parent cancellation remains effective. Full native serial race suite passes with environment opt-ins absent.
- Status: source/regression review and Dec20 real Linux/liveAWS readiness/probe/export paths pass within the bounded fixture. Post-restart generic503 observation is preserved; no universal latency guarantee. [Evidence and remaining limits](../evidence/phase6/2026-12-19/aws-healthy/README.md).

## BUG-065 — Restored healthy-test fixture omitted required runtime assets

- Test-harness failures, not accepted deployment passes: private snapshot deliberately excluded signer material, so required isolation-oracle path was missing and systemd rejected mount setup226/NAMESPACE; original one-hour testTLS certificate expired during ownerpause and curl correctly refused it. Later actualCLI probe rejected CA staged under0755 and the old13character demo token was unsuitable for its32minimum; a childfile-only archive recreated auth/private parentdirs0755, correctly rejected by policyloader.
- Fix: explicitly reconstruct source-known synthetic signer oracle0700/0600, regenerate localtestTLS pair before ready, prepare CA/token0600 in tightened0700fixture dirs, and add a tenant-scoped reader credential through existing policy update API. Production validation is not relaxed. Tests cover signer path/modes, privateprobeinputs/scopedhash and restored0755parents; the latter fails before/pass-after. Read-only recovery publisher rejects all uploads. [Evidence](../evidence/phase6/2026-12-19/aws-healthy/README.md).

## BUG-066 — Live deployment driver expected the wrong missing-trust write status

- Harness defect: with only the protected current-journal pointer removed, readiness correctly returned503 and POST `/api/events` returned409 `trusted_history_required`. The live script incorrectly expected503 for writes and stopped after successful export/offline checks. No accepted write or product defect was observed.
- Fix/protection: preserve readiness503; assert write409 plus exact problem type. Existing `TestRetainedHTTPMissingTrustNeverFallsBackToLegacy` protects409/no unchecked append/no legacy fallback. Focused contract/fixture race rerun passes; live zero-upload retest pending. [Failure/evidence](../evidence/phase6/2026-12-20/export-continuation/README.md).

BUG066 follow-up: after the corrected409 step/recovery passed, the stale observer assumed every503 had `checkpoint_status` and crashed on a generic `readiness_unavailable` response. Require an explicit stale/readyfalse result over at most3 recorded attempts; unavailable never counts. All failed outputs remain in the linked evidence. This is a test-oracle correction, not a demonstrated production stale-policy bypass. Final live retest pending.

BUG065/066 final verification,2026-12-20: final source-bound zero-upload fixture passes all healthy/offline/negative/recovery/exact-exit assertions. Explicit stale result observed on first final-run attempt; prior unclassified503 remains recorded. One-event history and3completions unchanged;22cloudversions25333B unchanged; independent evidence review accepted. [Final proof](../evidence/phase6/2026-12-20/export-continuation/final-readonly/status.json). No production validation relaxed.

## BUG-067 — Performance coordinator rejected its own successful load status

- Test-tooling defect found in independent pre-run source review: coordinator allowed PASS/PASS_CALIBRATION_ONLY, while new load lane emitted PASS_SHORT_OBSERVATION_ONLY. This would falsely fail every successful B1/B2 lane.
- Fix: explicit lane_passed classifier still requires exit0 and a known successful measured result. Five Python safety methods include known-shortstatus acceptance, nonzero/missing/failed/capacity result rejection; registered in make tooling-test. Reviewer independently reran5methods and final live shortB1 is accepted. [Evidence](../evidence/phase6/2026-12-21/performance/README.md).

## BUG-068 — Slow performance monitors could delay workload abort

- Test-tooling defect found before live execution: one polling loop could spend tens of seconds in Docker calls beyond the600s active limit or after detecting excess disk/thermal usage; a later lane could launch without enough budget.
- Fix: independent ActiveBudget timer owns only the current processgroup, prelaunch remaining-time reservation, independent process-tree RSS sampler, immediate detected disk/thermal enforcement with triggering sample persistence. Pure tests prove expiration blocks later launches, insufficientbudget never spawns, and abort signals only the registered group; foreign cleanup guards also tested. Final run259.979s/no abort is not an actual resource-trigger fault test. Source review accepts; no deliberate real process-kill test performed. [Evidence](../evidence/phase6/2026-12-21/performance/README.md).

## BUG-069 — Final publication scan could race the last acknowledged write

- New load-harness review concern: a scan begun before the last HTTP commit could see no pending work, then observe requestsDone close and return without another scan. The final strict zero-pending/history oracle would reject the incomplete publication.
- Fix: completion must be observed before a full durable tenant scan; only that post-completion scan can finish as drained. Independent source review and shortB1 final exact-history/publication/replay oracles pass. A dedicated deterministic interleaving reproduction was not added; do not claim that negative case executed. B2 timed out before final oracles and remains open. [Evidence](../evidence/phase6/2026-12-21/performance/README.md).

## BUG-070 — New candidate sample copy followed a parent directory redirect

- Pre-release tooling issue: checking only the allowlisted leaf did not reject an intermediate symlink into ignoredprivate files bearing an allowed sample name. No candidate build used this unguarded path.
- Fix/protection: canonicalize the supplied repository root, require the complete sample path to match its literal path below that root, and reject leaf/ancestor redirects before copy. A guard-removed in-memory overlay copies only synthetic sentinels; actual regression refuses beforecopy. Four packaging tests independently pass. macOS /var tempalias fixture correction preserves the parentguard. [Evidence](../evidence/phase7/2026-12-21/preparation/README.md).

## BUG-071 — Format target recursively scanned ignored toolchain compiler fixtures

- Actual `make check` failed after gofmt recursively entered .local/toolchains/go1.26.12/test invalidsyntax fixtures from rootpackage directory. Production builds were unaffected.
- Fix/protection: check_go_format.py gets registeredlocal package directories, selects only direct*.go files, passes filenames as arguments and rejects pathescapes/symlinks. Two regressions include spacedpaths and invalid nestedcache/testdata; independently pass. Original makefailure retained, final makecheck/tooling PASS. Active go list configuration defines package discovery. [Evidence](../evidence/phase7/2026-12-21/preparation/README.md).

## BUG-072 — Local systemd fixture base directives were overridden

- Verification-harness defect, not an application bypass: actual guest generic service drop-in reset NoNewPrivileges/ProtectSystem/PrivateTmp after base-unit directives. Attempt1's effective-property assertions rejected it before health/acceptance.
- Fixture correction: late per-unit zzzz-required.conf restores required settings; attempts2–3 observed correct effective values. Same deterministic assertions preserve rejection protection. Overall Linux runtime remains blocked by BUG-073; no completed test claim. [Evidence](../evidence/phase6/2026-12-22/linux-shutdown/README.md).

## BUG-073 — Local launcher diagnostics corrected in the December26 rerun

- Confirmed harness diagnostic gap: bare UID/NNP/namespace assertions become an empty str(AssertionError), without stage, observed proc fields or namespace return/stderr. Actual final run failed before API health; exact failed assertion cannot be attributed.
- Potential Type=simple startup/readiness race remains unproven. Required next fix: explicit diagnostic stages and bounded actual PID/executable/readiness convergence, preserving isolation requirements. Stopped this path after two correction attempts; no additional runtime retry or claimed fix. Final positive/negative acceptance remains pending. [Evidence](../evidence/phase6/2026-12-22/linux-shutdown/README.md).

- December26 scoped correction: fresh private launcher adds named stages, bounded exact API executable/all4UID/NNP convergence, explicit namespace return/stderr and strict absence classification; coordinator reserves cleanup and rejects overbudget/credential-cleanup failure. All isolation assertions retained. Three real service observations and both reference-mode Linux shutdown tests now reach their oracles; the old pre-health failure did not recur. Original cause is still unproven; Type=simple timing remains a hypothesis. Deadline run needed systemd SIGKILL at15s rather than10s graceful completion; no production shutdown fix or retained-mode acceptance claimed. [Rerun proof and exact harness](../evidence/phase6/2026-12-26/linux-shutdown/README.md).

## BUG-074 — Security runtime coordinator could strand nested fixture processes

- Prelaunch review confirmed interruption/timeout could skip lane cleanup or terminate only the coordinator group while separately-sessioned Go/browser children survived; a failed source/Docker check could also skip key/resource cleanup. No live fixture used that unguarded version.
- Correction: finally-based cleanup,75s coordinator cleanup grace, observed descendantPID+birth checks, targeted termination with personalSafari excluded, independent container/volume/key cleanup and explicit survivor checks. Two synthetic cases exercise actual lane AST: detached owned child removed; foreign/reusedPID untouched. Actual run had no observed survivors and exactbaseline restore. Original unguarded version was not runtime-reproduced; no deliberate interruption fault test claimed. [Evidence](../evidence/phase6/2026-12-22/security/runtime/README.md).

## BUG-075 — Cookie and idle-session hardening gaps

- Security profile deltas, not demonstrated external exploits: HTTPS lacked host-prefix enforcement and sessions had only absolute expiry. Owner authorized host-prefix cookies, fifteen-minute authenticated-request idle expiry and opt-in HSTS; MFA remains deferred.
- Recorder/fake-clock/overlapping-goroutine races cover cookie modes/CSRF/absolute+idle expiry/neweractivity/logout/cancel. Compatible before-source overlay fails intended cookie/legacy/idle assertions and current overlay passes. Independent source review accepted; fresh finalTLS/PG/race/Chrome/Safari verification passed, including actualTLS cookie/HSTS assertions. Browserprefix/HSTSenforcement and completeASVS remainunverified. [Evidence](../evidence/phase6/2026-12-22/security/hardening/README.md).


## BUG-076 — MFA startup missed cross-schema capability misgrants

- Source-confirmed by independent review: authentication-only function checks did not reject runtime publication functions or MFA-admin business append capabilities granted directly or through reachable roles.
- Fixed exact auth-function identity allowlists and cross-schema EXECUTE inspection across direct/inherited/SET ROLE reachability. Prepared `TestPostgresRejectsCrossSchemaFunctionMisgrants` covers the role scenarios. Pure checks pass; real PostgreSQL regression remains unrun. Independent source re-review accepted the fix. [Evidence](../evidence/phase6/2026-12-23/security/README.md).

## BUG-077 — MFA SQL expiry used time captured before row-lock waits

- Source-confirmed: a request entering before expiry could wait past expiry and compare against stale pre-lock time.
- Refresh database time after principal/credential/challenge locks; grant checks also use fresh clock. `TestPostgresAdmissionAndExpiryAfterLockWait` observes blocked SQL using a separate connection before setting/awaiting expiry. This is a prepared deterministic regression, not yet runtime-proven. Independent source re-review accepted production resolution.

## BUG-078 — Invalid enrollment grants escaped durable begin throttling

- Source-confirmed: invalid/expired/reserved grants returned before principal admission accounting, so repeated failures did not consume the ten-begins/minute allowance.
- Persist begin accounting before denial; prepared PostgreSQL admission regression sends ten invalid grants and expects capacity on the eleventh. Pure checks pass; actual SQL execution pending. Independent source re-review accepted production resolution.

## BUG-079 — Existing session CSRF overwrote the MFA ceremony header

- Independent review identified a concrete frontend path: the shared API wrapper replaced an explicit preauthentication CSRF header when an old local session existed, causing valid ceremony completion to fail.
- Preserve explicitly supplied headers while retaining ordinary session-CSRF defaults. Actual-wrapper/real-MFA-helper regression passes, and the author confirmed it fails with the previous unguarded behavior. Root observed57frontend tests pass; separate source re-review accepted. Browser execution pending.

## BUG-080 — Partial MFA enablement returned an opaque policy error

- Independent source review: realm initialization commits before filesystem policy replacement; later cancellation/write/rename/sync failure could leave a committed realm without an activated marker and no reconciliation guidance.
- Sanitized diagnostic now identifies possible partial enablement and instructs operators to preserve key material, inspect the marker and retry the same realm. Fault injection through real `UpdatePolicyFile` cancellation checks unchanged policy and successful same-config retry; separate initializer-error case checks redaction. Root final CLI race checks8pass; independent source re-review accepted. Initializer is stubbed: actual DB commit uncertainty/idempotence remains unverified.


## BUG-081 — MFA Begin used a scalar PostgreSQL JSON path

- RealPG18.6 reproduced `malformed array literal: "expires_at"`; initial MFA database lane10fails/14passes. This prevented challenge creation.
- Fixed schema009 `jsonb_set` path to `ARRAY['expires_at']`. Existing001–008 unchanged; no applied registry checksum rewrites. Fresh targetedDB34passes/4unrelatedskips, real WebAuthn enrollment/login and scoped regression pass. Independent source review accepted. [Runtime evidence](../evidence/phase6/2026-12-23/security/mfa-runtime/README.md).

## BUG-082 — MFA migration rejected safe cluster-wide role reuse

- Actual populated8→9 upgrade in another owned database failed because `auditproof_mfa_admin` already existed from the first installation. All20compared business tables stayed unchanged and registry stayed8.
- Reuse only safe unprivileged NOLOGIN role; reject parent membership and reserved business-role descendants. Apply checks the same guard on migration/reapply. Two fresh databases/reapply and unsafe-role regressions pass; populated8→9 retry preserves all20tables and reaches9. Independent source review accepted. No existing role settings broadened.

## BUG-083 — Browser negative MFA test stopped at client refusal

- Driver correctly failed because a UV-capable virtual authenticator with verification disabled produced browser refusal, not a server-side missing-UV assertion; no server rejection was established by that attempt.
- Use a separate UV-incapable CDP authenticator with ephemeral synthetic credentials; preserve required server-finish oracle. Final native assertion reaches server and receives401;33browserchecks pass. No credential keys/assertions written to evidence. This fixes a test oracle, not authentication logic.

## BUG-084 — Recovery coordinator inspected a stale fixture database

- Root's SQL helper defaulted to the first failed `mfa` database after API/repository tests switched to `mfa_fixed`. Recovery count assertion failed before reset. The earlier expired-ticket diagnosis used this stale target and is unproven for the live API.
- SQL now derives the selected database from its migration URL. Actual same saved session200→401 plus epoch4→5/active1→0 verifies reset against the live database. Root disclosed the mistake. No existing/customer database was accessed; all databases belonged to the owned disposable fixture.

## BUG-085 — Machine finance test expected input validation before trust gating

- Root's reference-mode runtime oracle expected400 from an authorized machine run with empty JSON; actual behavior was typed503 `financial_import_unavailable`, as importContext requires retained trust before parsing financial input.
- Correct the oracle to assert the exact503problem type and preserve approval403. This establishes scope/trust separation only; no successful retained-finance/MFA workflow is inferred. Production checks unchanged. [Failures, proof and limits](../evidence/phase6/2026-12-23/security/mfa-runtime/README.md).


## BUG-086 — Historical browser drivers submitted login during protected logout

- Four older access/import/reconciliation/export drivers waited only for the cleared tenant label, then clicked a deliberately disabled login button while server logout was still pending. Actual browser runs timed out waiting for reviewer identity; Go side-effect subsets alone were not accepted as full passes.
- Private reusable copies now wait until login is enabled, then await submission. Original role/CSRF/import/reconciliation/evidence assertions and product session guards are unchanged. All four browser+Go lanes fail before/pass after in retained raw evidence. [Results and exact repro code](../evidence/phase7/2026-12-24/browser-regression/README.md).

## BUG-087 — Report browser helper lacked stable native target synchronization

- First actual phase55driver failed its second schedule201count: no second POST observed despite correct displayed fields. Precise missed-activation cause remains unconfirmed; this is not a demonstrated financial/application defect.
- Helper now instant-scrolls, checks two-frame stable geometry/idle-enabled unobstructed hit target, dispatches native mouse events and records trusted click/submit/validity diagnostics. Every business assertion remains. Full report journey and Go schedule/report-count oracle pass. Exact passed helper promoted into scripts/verify_report_ui_browser.mjs; independent review confirms byte identity and assertion preservation. First failure preserved in linked evidence.

## BUG-088 — Fresh-checkout handoff omitted canonical bootstrap preparation

- Operator instructions required an internal Go `EncodeKeyring` call without a complete recipe and did not explain extracting canonical receipt/state files from signer stdout. Redirecting the outer envelope into publisher input fails the existing strict decoder. Current runbooks also contained stale schema/toolchain instructions and assumed an ignored personal compiler directory.
- Added the ordered fresh-checkout guide and offline `scripts/prepare-trust-inputs` utility using existing encoders/decoders. Corrected current schema009, Go1.26.12 and mode/platform directions. `TestStateEnvelopePreservesCanonicalBytes` explicitly proves outer-envelope rejection and exact canonical output acceptance; keyring/receipt fixture and invalid/no-output regressions cover the helper. Link/shell-syntax checks and independent review support the documentation fix. No signer/protocol/runtime behavior changed. Full installation remains unverified. [Evidence](../evidence/phase7/2026-12-26/handoff/README.md).

## BUG-089 — Readiness monitoring instructions omitted MFA bearer restriction

- Deployment instructions suggested an existing reader/auditor bearer token for readiness without qualifying required-mode MFA. Central authorization rejects human/legacy bearer requests with403 `mfa_required`; machine policy has no events:read scope, so no allowed token exists for that CLI in required mode.
- Documented token-only readiness CLI versus enrolled same-origin session readiness and unauthenticated liveness. Added `/api/readiness` to `TestMFARequiredCentralBearerAndOldCookieFence`; targeted in-memory race test passes and confirms rejection without starting a listener. This corrects operator guidance, not authentication policy. A noninteractive MFA readiness identity remains unimplemented. [Evidence](../evidence/phase7/2026-12-26/handoff/README.md).


## BUG-090 — Fixed and verified within reference-SQL shutdown scope

- Existing Linux deadline run required systemd SIGKILL after15s. Focused source review confirms Shutdown's10s context does not cancel the active HTTP request's20s context; deferred ledger pool Close waits for its acquired transaction connection after HTTP grace expires. Exact runtime goroutine stacks were not captured. No source-truth/integrity bypass or data loss is claimed.
- Proposed correction: preserve normal drain with an independent request lifecycle, cancel/close outstanding requests only after grace exhaustion, and account for rollback plus ledger/MFA cleanup under an explicit total budget. Preserve nonzero exhaustion and exact retry after ambiguous commit; do not merely extend supervisor timeout. No implementation authorized or performed during the quick check.
- Existing TestDeploymentShutdownDeadlinePostgres reproduces the held-write failure classification but currently accepts the forced supervisor outcome. A fix must strengthen it to require application-owned exit within budget, no systemd timeout/SIGKILL and no persisted blocked write, while retaining normal drain/restart/idempotency acceptance. [Diagnosis and inspected sources](../evidence/reviews/2026-12-26-shutdown/README.md).

- December27 BUG-090 implementation follow-up: independent request BaseContext, preserved10s drain, shared3s cancellation/HTTP/pool cleanup and original-error preservation are applied. Six pure cleanup functions/three subtests pass with race detection; make check/build pass; independent source review has no correctness finding. Held-lock acceptance is strengthened to reject15s outcomes but unrun. Fresh before/after PG/Linux and full loopback regression are pending; BUG-090 remains OPEN for runtime acceptance. [Implementation and checks](../evidence/reviews/2026-12-27-shutdown-fix/README.md).

- December27 runtime attempt1: pinned old API fails strengthened deadline bound at15.17s/systemdSIGKILL; fixed API exits itself at10.04s/exit-code1 and both Go cases pass. Overall strict fixture FALSE because a fast restart outpaced launcher identity capture (BUG-091). Core behavior observed; final strict acceptance remains pending. Original FALSE report is preserved; no product change followed the run.

- Final BUG-090 scoped verification: fixed-only Linux retest now passes all strict process proofs and both Go cases. Held-query API exits itself at10.0467s/exit1, no supervisor kill; normal acknowledgement/restart/exact retry remains valid. Prior forced before-result and rejected attempt are preserved. Broader active-MFA/TLS/hardened-retained and independent lost-response acceptance remain separate. [Final evidence](../evidence/reviews/2026-12-27-shutdown-fix/README.md).

## BUG-091 — Fixed and verified: launcher proof raced fast restart

- The API could become healthy, complete its exact retry and stop before the launcher finished process/namespace/hash capture. Go assertions passed, but the coordinator correctly rejected the missing restart-unit identity instead of weakening isolation acceptance.
- Test-only correction: launcher opt-in creates a unique per-start readiness path; parent waits for exact marker before health/actions and fails early child exit/read errors. Launcher atomically/exclusively publishes0600 marker only after every proof/hash check. Disabled/missing/valid/invalid/read-error pure cases pass with race detection. Product API unchanged. The corrected Linux retest is prepared but unrun pending fresh fixture approval. [Attempt and correction](../evidence/reviews/2026-12-27-shutdown-fix/README.md).

- December27 final scoped acceptance: readiness-handshake retest Go2PASS/0skips with all3strict service proofs. Normal units exit cleanly; deadline unit actual API exit-code/Code1/Status1 at10.0467s, no supervisor kill and no persisted blocked write. APIbyte-identical to first fixedrun; source/stage/cleanup independently verified, guest37.926s/exactbaseline. BUG-090 reference-SQL and BUG-091 test-gate are accepted within this scope. Active MFA/TLS/hardened-retained/independent lost-response and broader release acceptance are not inferred. [Final evidence](../evidence/reviews/2026-12-27-shutdown-fix/README.md).


## BUG-092 — Operator handoff omitted MFA recovery assets and retained stale phase status

- Confirmed documentation finding: backup assets did not explicitly include the separate MFA state key/realm/required-mode marker or restoration of epochs, counters, revocations and capabilities. Backup/deployment status and migration feature notes also retained superseded phase limitations. No demonstrated runtime defect or deployed recovery incident.
- Fixed the recovery checklist and linked current MFA recovery/implementation boundaries, later bounded recovery/deployment evidence and implemented financial operations. Clarified that arbitrary authentication rollback is not independently detectable and operators must hold intake closed until reconciled. Before-bytes preserved privately.
- Regression protection: explicit asset/job checklist in [operator handoff](../OPERATOR_HANDOFF.md), source/CLI/contract cross-check and deterministic document-link/hash checks, plus independent reviewer verification. This is documentation-level protection, not a new automated MFA restore test; end-to-end authentication restore remains unverified. [Evidence](../evidence/phase7/2026-12-28/operations/README.md).

- December28 Phase7.5 follow-up: stale Phase7 contract status/rebuild guidance now credits the current twelve artifacts and later scoped SSA/reference drain, without closing unverified gates. Current decision-register references and source/artifact hash checks protect readiness wording; no new runtime defect or test pass is claimed.

## BUG-093 — Future proposals remained in Git-eligible current planning documents

- Owner required future ideas to stay private. Independent local review identified two current proposal documents and three reachable historical versions; this is a confidentiality/publication issue, not a confirmed credential leak.
- Root preserved exact current bytes in ignored private records, checked original hashes and replaced public current prose with neutral implemented-state pointers. No private proposal contents appear in this record. Historical copies remain reachable; no rewrite or publication was authorized/performed.
- Regression protection: byte-identity preservation and current-pointer verification, ignore-boundary probes, bounded privacy scanning and explicit owner history-disposition gate. These are snapshot/pattern checks, not automatic semantic detection of future business ideas. Historical privacy remains **OPEN** until owner disposition. [Evidence](../evidence/phase7/2026-12-28/operations/README.md).

## BUG-094 — Selected dependency graph retained known advisory versions

- First hosted CI run correctly rejected four module-only advisories against x/crypto0.52.0 under the existing strict any-finding policy; later steps were skipped. No imported affected package or exploitable application path was established. The YAML/gate were functioning as documented.
- Updated x/crypto to0.59.0 plus its required x/sys0.50.0, x/text0.44.0 and x/sync0.25.0. Go1.26.12, application source, committed record formats, CI policy and gate tests are unchanged. Rebuilt executable bytes change with their dependencies. Notices are refreshed without rewriting historical artifact claims.
- Deterministic protection: the unchanged strict gate reproduces before scanner0/gate3 and after scanner0/gate0; existing gate tests preserve rejecting module findings and incomplete scans. Local24package race pass/1,345test passes, separate34MFA passes, native/Linux package scans and builds pass. Full-suite46skips/11subsequently covered/35remaining are recorded; this does not close all acceptance gates. [Evidence](../evidence/ci-dependency-update/2026-12-29/README.md).

## BUG-095 — Hook tests inherited runner Git filters

- Hosted CI correctly refused effective clean/process filters, but five tests expected a clean Git fixture and failed before their intended assertions. Production filter protection was correct. The exact ambient runner filter names were not captured; controlled global/env-filter injection reproduces the failure.
- Isolate GIT_* variables, system/global configuration and init templates only in each unittest fixture; register environment restoration before applying it. The production hook, workflow, Makefile and application remain unchanged.
- New subprocess regression fails before and passes after; a separate global-filter test verifies refusal with no execution marker. All12hook tests and full tooling pass with ambient filters injected. [Observed checks](../evidence/ci-hook-isolation/2026-12-29/README.md). No container/global-setting change or repeated application runtime claim.
