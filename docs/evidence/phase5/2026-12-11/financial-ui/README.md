# Phase 5.3 — Financial workflow screens

2026-12-11, Asia/Kolkata. Owner authorized continuing 5.3 and separately approved one cached PostgreSQL18 fixture, temporary localhost HTTP/TLS/browser processes and cleanup. **Phase5.3 passes its bounded contract after fixes.** Phase5.4/5.5, independently administered custody and release gates remain open. This supersedes the owner's earlier hold on5.3; it does not rewrite historical review evidence.

[Pre-code contract](../../../../PHASE5_FINANCIAL_UI_CONTRACT.md) · [Operating guide](../../../../FINANCIAL_UI_OPERATIONS.md) · [Bug record](../../../../verification/bug-regressions.md).

## Delivered behavior and source

Imports stages invoice/payment CSV, renders bounded exact previews/errors/digests, requires explicit digest confirmation, accepts immutable sources and hands their IDs to reconciliation. Reconciliation creates/loads immutable runs, displays exact-paise summaries/results/flags, supports proposals/notes, separate reviewer dispositions and explicit human approval. It preserves unresolved variance independently of approval and permits follow-up review after an approval. Named scopes, CSRF, current server trust, expected review head and maker/checker enforcement remain backend authorities.

New modules are same-origin embedded assets, with no dependency/framework/schema/protocol addition. Existing API has no complete source/run catalog: known stage/run IDs can be reopened and newly accepted source IDs are shown only for the current session. No customer data or credentials are persisted in browser storage. Changing inputs expresses a new command; transport/server ambiguity retains exact retry binding. Logout/identity change clears workflow state; temporary capability outages disable actions and show errors.

[Source inventory](source-hashes.json), [baseline](baseline-source.json), [preserved source bytes](preserved-bytes.json) identify the dirty working tree on HEAD93cfbb051fe1e1c54edcd88589c73876dff5b75f. No commit/push. Backend implementation, migrations and core primitives remain byte-identical to the pre5.3 baseline; new integration tests and embedded web assets are intentional additions.

Root owned contract/integration, asset handler/tests, app VM regressions, actual fixture/browser/PG execution, mobile CSS correction, final checks and evidence. `finance_ui_implementation` owned web implementation/helper/controller tests; `finance_ui_tests` independently authored the initial browser/PG harness. Separate `finance_ui_security_review` and `finance_ui_correctness_review` inspected requirements, real API/model context and final changes. [Review findings, corrections and limits](independent-reviews.txt). These are internal independent judgments in a shared runtime, not external security assurance or enforced read-only sandboxes. No model/effort/token identity inferred.

## Observed verification

| Workflow/gate | Environment and expected outcome | Result/evidence |
| --- | --- | --- |
| Baseline | Existing frontend/build and realPG import/reconciliation API checks | Passed; frontend-baseline.txt, build-baseline.txt, backend-baseline.txt |
| Final integration gates | gofmt, vet, full serial-package race/realPG suite, build, module verification, frontend, compatibility, tooling, vault template, finish and four binaries | All11exit0; [command manifest](final/checks.json) and [full race output](final/race-postgres.txt) |
| Frontend logic | Actual app/controller execution in lightweight DOM fakes, plus pure helpers; exact money, multipart/CSRF, ambiguous retries, session races, failed reads/refresh, file/kind confirmation invalidation, follow-up review | 32passed,0failed/skipped; [frontend](final/frontend.txt). Fakes are not browser or DB acceptance |
| Real financial controls | Actual Chrome with real named sessions/API/PG: invalid CSV refusal, valid upload/confirmation, accepted IDs, run/proposal, separate reviewer needs_information/approval, auditor reads, logout clearing | Browser+Go exit0; [accepted run](browser-layout-fix/result.json), [browser checks/network](browser-layout-fix/financial-browser.json), [durable Go oracle](browser-layout-fix/go.txt) |
| Lost response/idempotency | Chrome response interception fails a committed finalize201; retry sends identical body and original request ID | Passed; no duplicate source/event/task in independent PG counts |
| Exact financial effects | Two91-row sources,182physical rows/results, one run, two attributed reviews, one approval, five finance commands/one approval command, six events/tasks | Passed; due9099999999999909paise, applied9099999999999908, variance1; unresolved1 remains while approved=true. No publication completion claimed from these pending tasks |
| Responsive layout | Imports and reconciliation at390/768/1440; document width stays within viewport and overflowing tables actually scroll | Sixcases passed. Root inspected both390screens and reconciliation1440screenshots; other captures retained. [Measurements](browser-layout-fix/financial-browser.json) |
| Independent review | Separate final appsec and correctness source/context/relevant Node checks; narrow follow-up on CSS and test oracle | No remaining scoped finding after fixes; stale truncation concern explicitly withdrawn on actual final source |
| Fixture cleanup | Remove only owned tmpfs test container; preserve existing OrbStack state | [Cleanup](fixture-cleanup.json): all9prior containers/9volumes preserved, no additions, owned fixture removed |

Cached Go1.26.0, PostgreSQL18.6 and installed Chrome158.0.8127.109 were actually used. [Environment](environment.json). Nothing downloaded/installed globally; no AWS operations, existing database access or deployment. Binaries are local verification outputs, not a published release.

## Findings, attempts and regression protection

Seven confirmed defects were corrected and recorded as BUG020–026: stale401 clearing a replacement session; ambiguous review/approval retry loss; old-session callback command cleanup; incorrect unresolved approval gate; incorrect post-approval review gate; hidden permission-refresh errors; mobile CSV guidance overflow. [Actual stale401 before failure](stale401-before.txt), [refresh error before failure](refresh-error-before.txt), [mobile before diagnosis](layout-diagnosis/layout-diagnosis.json), final frontend/browser checks and the bug record map their protection. Some controller defects were source-confirmed during initial implementation; no fabricated historical pre-fix controller snapshot is claimed.

[Attempt notes](attempt-notes.txt) preserve initial fixture readiness/private policy-directory failures, navigation timing and two failed native-select keyboard approaches. The earlier `browser-final` directory is a failed candidate, not final acceptance. The accepted browser run is `browser-layout-fix`; logs were not overwritten. No runtime authorization or policy restriction was relaxed to make a fixture pass.

## Actual limits and next gate

- [Full-suite skips](skips.json) records18standalone opt-in/helper skips. The new financial UI test was separately run and passed; child helpers are exercised by passing parents. Older browser/coordinated restart fixtures were not all rerun and are not claimed as current passes. This increment does not repeat the earlier clean restore/container crash demonstration.
- Browser selects use DOM selectOption-equivalent input/change events after native macOS popup keyboard automation failed. Uploads use DOM.setFileInputFiles; text/clicks use CDP mouse/keyboard. Date controls are converted to text before typing ISO dates. Thus native OS file-picker, native date/select keyboard entry, complete keyboard navigation, assistive technology and cross-browser acceptance remain unverified for5.5.
- Session races/conflicts/unavailable reads and changed-file confirmation are covered by actual-controller Node checks; not every such case was repeated against Chrome. Approval-follow-up UI logic has controller protection plus existing realPG backend coverage, not an additional browser follow-up journey.
- This browser fixture uses local reference trust/custody and leaves six pending tasks; final compatibility tests exercise broader signer/publication/export flows. New UI acceptance is not proof of independent custody, latest source truth, deployed TLS/security, load/soak/uptime or external security certification. Full R1–R6/FIN release acceptance remains conditional.
- Report/history/status screens are5.4; broader browser/accessibility/recomputation is5.5. Postdevelopment visual redesign and shadow mode remain deferred. No licensing/tax/accounting-writeback/native-app scope added.
