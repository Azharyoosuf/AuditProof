# Phase5.5 — browser, accessibility and recomputation acceptance

2026-12-12 (Asia/Kolkata). Owner requests complete5.5 and separately approves one cached PostgreSQL18 isolated/tmpdata/randomlocalhost fixture, temporary localhost HTTP/TLS servers and installed browser processes/retests/cleanup. No downloads, cloud/existing database access, global browser settings, deployment, commit or push. Baseline is local commit2580373. Preserve earlier evidence and source; only reproduced/confirmed bounded defects may change production code. Redesign/shadow features remain deferred.

## Targets before code

Existing5.3/5.4 screens and backend tests are the baseline, not fresh evidence. NFR-12 requires labelled, keyboard-operable core workflows and honest loading/error/empty states; it explicitly does not infer formal accessibility conformance. This increment extends proof rather than redesigning the product.

| Workstream | Observable target and check |
| --- | --- |
| Keyboard and semantics | Actual browser Tab/Shift+Tab/Enter/Space/Escape navigation, skip-link preserving current view, visible focus, dialog open/escape/focus return, native selects and date controls without changing their types where supported. Every visible enabled interactive control has an accessible name; use actual accessibility-tree/DOM and observed focus, not only static labels. Exercise signed-out, named reader/preparer/reviewer and desktop/mobile sign-out. |
| Responsive/visual | Sevenviews at320/390/768/1440CSSpixels including long identifiers/error text; normal page content must reflow, data tables remain locally scrollable. Check reduced-motion and text contrast on actual visible rendered states, with explicit exclusions/limitations for disabled/decorative content. Inspect screenshots for visual claims. |
| Browser downloads | Allow real Chrome download manager to write only into an owned temporary directory; verify file completion and raw JSON/CSV bytes, then actual offline CLI/pinned trust. Do not intercept/prevent anchor default to substitute a Blob for a saved file. Native OS file-picker/save-dialog and real human usability/assistive technology remain distinct. |
| Financial recomputation | Nonempty independently calculated invoice/payment cohorts, partial/overpayment/exception outcomes, missing versus empty, historical report/amendments and original immutability; encode/download retained evidence and run source-built offline verify-report/verify-financial. Reject wrong tenant/report/floor and authentic-but-false financial assertions without weakening hashes/version bytes. Independently review oracles. |
| Interaction failures | Actual browser network/policy failure/expiry or revocation where isolated fixture permits; no stale success or cross-session response restoration, no customer data/credentials in storage/URLs/logs. Confirm issue-due and schedule kinds not exercised in5.4 using real control events; distinguish advancement ticks from replayable commands. Existing race/crossflow suites rerun at final gate. |
| Portability | Inventory and attempt another installed browser with existing automation configuration only. Do not enable Safari Remote Automation, change global preferences or download browser engines implicitly. A blocked engine stays explicitly unverified, not a cross-browser pass. |

Use [WCAG2.2](https://www.w3.org/TR/WCAG22/) as targeted check guidance: text contrast4.5:1 (large text3:1), keyboard/focus and320CSSpixel reflow. Computed checks are sampled engineering evidence, not WCAG certification or a substitute for assistive-technology/human evaluation. Preserve evidence of actual failures and distinguish renderer tests from real API/PG/CLI acceptance.

## Execution and ownership

Root owns environment/approval, production fixes, shared app tests, integration/gates and evidence. Browser test author owns only new acceptance harness/coordinator/driver; financial test author owns only new nonempty recomputation regressions; independent reviewer reports before edits and verifies final fixes. One writer per file, no overlapping recursive review. Root starts/removes fixtures; other agents may run no-listener pure/compile checks only until explicitly assigned.

For each confirmed defect record scenario/cause/fix/regression and actual before/after evidence when feasible. Keep the existing bug record and Codex Evidence Pack current with owner request/approval, contributions, source identity, commands/results/skips, limitations and cleanup. No model/reasoning/token data inferred. Passing helper tests or an available browser binary is not actual browser execution.

At final integration: gofmt/vet/serial-package full race with realPG/build/modules/frontend/compatibility/tooling/template/finish/local binaries, current financial/report browser workflows plus new acceptance cases and independently reviewed financial oracles. Separate blocked/unrun browser/accessibility checks from passed reference-browser scope. Full release/FIN/R1–R6, clean deployment/load/soak/independent custody/external assurance remain Phase6–7 or existing deferred gates; no guarantee about uncaptured events or source truth.
