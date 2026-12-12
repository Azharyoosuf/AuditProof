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
