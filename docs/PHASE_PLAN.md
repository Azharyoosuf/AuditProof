# Delivery phases and gates

Current completion/blockers: [release readiness matrix](RELEASE_READINESS.md). Detailed historical evidence and original acceptance requirements remain authoritative for their stated scope.

Current progress: [PROJECT_STATE.md](PROJECT_STATE.md). This page defines the execution order; it does not grant implementation, service or provisioning permission. The nine layers (0–8) remain governed by [LAYERED_BUILD_PLAN.md](LAYERED_BUILD_PLAN.md). The seven-step [engineering workflow](ENGINEERING_STANDARD.md) applies within every phase; security/tests/docs start with each increment.

## Current execution baseline

Reusable Go/PostgreSQL audit foundation, finance above it, embedded dashboard and isolated signer/vault. December delivers bounded reconciliation, not tax/accounting or additional auditing domains. Five work packages per phase are tracking units, not equal effort or automatic acceptance. Original baseline and financial addendum are complete within their recorded limits; Phase2 storage/model/concurrency gates now pass within the completion contract; the financial engine and product workflow remain later work. See current state/evidence rather than counting every later package unstarted.

Dates are conditional planning windows: Dec 28 candidate, Dec 29 handoff contingency. Owner-reported evaluation Dec 29/30 is not organizer confirmation. Phase 2 actually began Dec 2; a proposed date is not an execution measurement or a reason to delay authorized work.

| Phase / target window | Five current work packages | Required outcome |
| --- | --- | --- |
| 1 addendum / Dec 1–2 | A1 financial source schemas and exact money; A2 reconciliation/cutoff/exception rules; A3 preparer/reviewer/export permissions; A4 independently calculated expected datasets and FIN test matrix; A5 domain/storage contracts and readiness review | Reviewed bounded financial contract; preserve original technical baseline results without claiming they test finance |
| 2 / Dec 3–7 | 2.1 compatible core vectors/regressions; 2.2 checked append/callback isolation; 2.3 financial source/run/review schema plus atomic audit/publication handoff; 2.4 admission/idempotency/lock order and DB grants; 2.5 real-DB rollback/concurrency/retry review | Generic integrity remains compatible; no accepted financial state without its required audit/work transaction; migrations and permissions verified |
| 3 / Dec 8–11 | 3.1 canonical receipt/checkpoint/trust vectors; 3.2 isolated signer/key lifecycle; 3.3 one real independent-retention adapter; 3.4 durable publication/reconciliation and truthful status; 3.5 fork/rollback/staleness/outage/recovery review | Independently retained commitments protect the recorded history within the stated trust model |
| 4 / Dec 12–17 | 4.1 identities/scopes/sessions; 4.2 bounded CSV stage/preview/finalize with provenance; 4.3 exact monetary reconciliation and versioned exception review; 4.4 financial evidence export/offline recomputation; 4.5 authorization/end-to-end/crash/retry review | Import → reconcile → review → anchor → independently recompute works through real service interfaces |
| 5 / Dec 18–21 | 5.1 financial period/cutoff and durable schedules; 5.2 immutable weekly/30-day/annual report snapshots/amendments; 5.3 import/reconciliation/exception screens; 5.4 bounded evidence/report/history/status UI; 5.5 browser/accessibility/report recomputation review | Complete financial user workflow, honest anchoring status and reproducible reports |
| 6 / Dec 22–26 | 6.1 TLS/secrets/deployment/monitoring; 6.2 crash/transaction/concurrency/idempotency demonstrations; 6.3 clean backup/restore plus financial evidence checks; 6.4 measured load/memory/soak; 6.5 independent appsec/crypto findings, fixes and retests | R1–R6 and FIN-01–06 evidenced against identified candidate code; unresolved mandatory failures block acceptance |
| 7 / Dec 27–29 | 7.1 freeze candidate and scope; 7.2 reproduce clean installation/checks; 7.3 package runnable artifacts and synthetic financial demo; 7.4 operating/recovery/limitations/evidence documentation; 7.5 final readiness review and owner handoff | Reproducible runnable financial beta; owner handles remote publication |


Phase3 started2026-12-02. Its3.1/3.2 trust formats/coupling/freshness and isolated signer/key lifecycle now pass the local-reference contract with realDB/process checks; [actual evidence](evidence/phase3/2026-12-02/trust-signer/README.md).3.3 now has a locally tested AWS adapter/operator CLI and a blueprint deployed to a dedicated test fixture; real same-account AWS behavior passes scoped live tests ([evidence](evidence/phase3/2026-12-03/aws-live/README.md)); independent custody/recovery acceptance remains pending.3.4 durable publisher/API adoption now passes its bounded [contract](PHASE3_PUBLICATION_CONTRACT.md) and [realPG/local-custody integration checks](evidence/phase3/2026-12-04/publication/README.md);3.5 now passes bounded real process/database crash, outage/tamper/fork/rollback checks with separate read-only internal review ([evidence](evidence/phase3/2026-12-04/recovery/README.md)); next planned Phase4. Deferred3.3 and candidate-level reliability/security gates prevent complete Phase3/release acceptance.

## Gates and scope cuts

- Phase 2: compatible bytes, checked callback isolation, controlled atomic event/publication writes and DB permissions before dependent product work. Exact financial manifest vectors/schema and actual separate-process acceptance now pass; [completion evidence](evidence/phase2/2026-12-02/completion/README.md) records scope, failures, reviews and remaining release gates. [Follow-up closure](evidence/phase2/2026-12-02/closure/README.md) adds regenerated-ID/old-review retries, finance cancellation, mixed-writer tests and proposal disposition.
- By Dec 7: transactional/core/domain foundations; by Dec 11: real independently protected retention; by Dec 17: complete import/reconcile/review/anchor/export/recompute path; Dec 21: feature freeze. If a gate slips, disclose impact and cut optional breadth, never security/correctness.
- Phase 3 begins with canonical receipt/trust vectors and actual customer custody/retention access. Local filesystem demos do not pass independent-retention acceptance. Financial contract, customer retention, supported tool pins and task-specific API/browser contracts are verified at their affected phase gates, not presumed already implemented.
- Mandatory [R1–R6](RELIABILITY_ACCEPTANCE.md), financial acceptance and quantitative [measurement targets](MEASUREMENT_PLAN.md) need observed results on identified candidate code. Failed/unverified mandatory gates mean an incomplete prototype, not a validated release.
- Defer licensing implementation, broad SDK/MCP/plugin adapters, OCR, tax, bank feeds, Rust, caches and new infrastructure. Scope/trust/order changes require documented owner review. GrantSupport is a separate reference, not a runtime integration.

## Coordination and records

Root owns contracts/integration/final checks; [role boundaries](../.agents/ROLE_PERMISSIONS.md) govern bounded disjoint work. Reviewers cannot be sole authors of material boundaries they accept. Fixture startup/provisioning has separate scoped approval; consumed approvals are in current state. All publication remains owner-only.

Use [financial contract](FINANCIAL_IMPLEMENTATION_CONTRACT.md), [atomic-write contract](PHASE2_ATOMIC_APPEND_CONTRACT.md), [architecture](ARCHITECTURE.md) and [Evidence Pack](BUILD_EVIDENCE.md) on demand. Original generic phase tables, prior dates, superseding status notes and unfinished-source chronology remain intact in [pre-cleanup snapshot](evidence/context-optimization/2026-12-02/instructions-before.json) and the activity/validation history. That archived text is historical, not current authority. No gate or evidence was deleted by this navigation cleanup.

Owner decision2026-12-03: continue relevant development checks using roles in the current account; independent administration/custody testing returns when the owner arranges access. Phase3.3 final security acceptance is deferred/pending, not waived or complete. [Outstanding checks and resumption criteria](DEFERRED_SECURITY_VALIDATION.md).


Phase4.1 completed within its [access contract](PHASE4_ACCESS_CONTRACT.md) on2026-12-07: namedrole/machine/cookie/livepolicy/CLI foundations, realPG and Chrome checks with separate internal review. [Evidence and limits](evidence/phase4/2026-12-07/access/README.md). Next4.2 CSV staging/preview/finalization has not started. Phase3.3 deferred security/independent custody remains open; identity foundation is not full FIN approval or release acceptance.


Phase4.2 completed within its [CSV import contract](PHASE4_IMPORT_CONTRACT.md) on2026-12-08: strict exact-byte preview, schema5 restricted staging/UUIDv7/quotas/TTL, current-authority/trust checked atomic finalization and acceptedcanonicalreads. [Actual realPG/API/browser/fullregression/review evidence](evidence/phase4/2026-12-08/imports/README.md). Earlier4.2-not-started statement is the4.1 checkpoint. Next4.3 reconciliation/versionedexceptionreview, then4.4financialevidence and4.5crossflowgate; importGUI remains5.3. Deferred3.3/independentcustody/release gates are unchanged.


## Deferred product expansion — owner decision, 2026-12-08

Revisit after completing the currently planned development. This is a recorded idea, not implementation authorization or an added release gate. Phase4.3 reconciliation and exception review remains next; the existing build scope/order is unchanged.

- Expand AuditProof into an optional continuously running background/shadow-mode offering: observe explicitly integrated business events without modifying the customer's business transactions, with the dashboard opened when investigation is needed.
- Keep the audit-integrity engine reusable. Financial reconciliation remains the first focused application; additional domain modules such as inventory or approvals are future candidates, not committed features.
- Consider recording AuditProof's own operational/security events. Self-auditing does not replace independently held checkpoints, signer separation or external verification.
- Before expansion, design reliable source capture/retry and integration boundaries, then measure idle/active CPU, process and PostgreSQL RAM, verification costs and storage growth under explicit workloads. Earlier executable sizes are local build observations; runtime budgets are unverified targets, not customer guarantees.
- Validate customer demand and integration effort before committing to broader modules. No automatic discovery of all customer activity or proof of uncaptured/source-truth events is implied.


Phase4.3 completed within its [reconciliation/review contract](PHASE4_RECONCILIATION_CONTRACT.md) on2026-12-08: deterministicmatching/exactsummary, sharedexceptionscope, immutableproposals/dispositions and independentmaker/checker approval-v1, currentpolicy/trust/retry/atomicpublication enforcement. [Actual tests/review/failures/cleanup](evidence/phase4/2026-12-08/reconciliation/README.md). Next4.4 financialexport/recompute then4.5crossflowFINgate; GUI/laterreports/deferredcustody/release remain. Earlier4.3-next statements describe prior checkpoints. Postdevelopmentshadowexpansion remainsdeferred.


Post-development frontend redesign — owner request2026-12-08: revisit after completing the current development; use https://github.com/emilkowalski/skills and https://www.tasteskill.dev/ as design references, evaluate applicable installed skills then. This records supplied links, not a claim that their latestcontents were reviewed or installed. Currentphaseorder/security/accessibility requirements unchanged;4.4 is financialevidence, not redesignauthorization fornow.


Phase4.4 completed within its [financialexport contract](PHASE4_FINANCIAL_EXPORT_CONTRACT.md) on2026-12-09: readonlyconsistent retainedproof export, exactoriginals/completeprefixreviewmetadata, independentselected-run recomputation/approval verification, namedJSON/safeCSVdownloads andstandaloneCLI. [Actual tests/source/process/browser/review/cleanup/limits](evidence/phase4/2026-12-09/financial-export/README.md). Next4.5wholeFINauthorization/end-to-end/crash/retryreview; GUI/reportissuance/deferredcustody/release remainlatergates. Earlier4.4-next statements are priorcheckpoints. Deferredpostdevelopment frontendredesign/shadowexpansion unchanged.


Phase4.5 backend integration gate completed within its [acceptance contract](PHASE4_FINANCIAL_ACCEPTANCE_CONTRACT.md) on2026-12-09. Actualfinancialcommandprocessdeaths/races, full31rowservice+review+proof/currentauthmatrix, controlledPGfinancialcrash/restart andnewproofomissionnegatives pass finalrealPG/race/browser/compatibility andindependentreadonlyreview. [Actual evidence/attempts/source/cleanup/limits](evidence/phase4/2026-12-09/financial-acceptance/README.md). No productionchanges; testharnessportrefresh corrected. Phase4 servicepipeline gate iscompletewithinscope; next5.1periods/cutoffs/durableschedules. GUI/reportissuance/retentiongovernance/deferredindependentcustody/backuprestore/performance/fullR1–R6/FIN06/release remainfuturegates, notsilentlypassed. Earlier4.5-next statementsarepriorcheckpoints.


Phase5.1 completed within its [calendar/durable-capture contract](PHASE5_SCHEDULE_CONTRACT.md) on2026-12-10. Literal calendars, actual DB capture/source watermark, frozen selections/missing inputs, independent immutable series, named HTTP/worker access and schema7 pass focused/final realPG/race/compatibility/build/tooling checks and separate read-only review. BUG-014 reproduced/fixed with exact regression. [Evidence and remaining limits](evidence/phase5/2026-12-10/schedules/README.md). Next5.2 immutable report snapshots/amendments;5.3/5.4 financial UI,5.5 review and later deployment/restore/load/custody/release remain unpassed. Independent series have no replacement/retirement endpoint; opt-in worker requires supervision after failure. Dates remain conditional; no full-product completion claim.


Phase5.2 completed within its [immutable-report contract](PHASE5_REPORT_CONTRACT.md) on2026-12-10. Frozen first selections, explicit amendments/request replay/CAS, unavailable missing-input totals, retained historical JSON/CSV, independent report recomputation/CLI and opt-in worker pass scoped realPG/actual HTTP/source-built executable tests and final11gates. BUG-015/016 before/after evidence and independent follow-up review retained; no business approval/live-custody claim. [Evidence](evidence/phase5/2026-12-10/reports/README.md). Next5.3 import/reconciliation/exception screens,5.4 report/evidence/history/status UI,5.5 browser/accessibility/report review. Remaining report-specific crash/restore/load/deployment/custody/fullFIN/R1–R6/release and owner postdevelopment deferrals are unchanged. No automatic next-phase execution authorization.


Owner decision2026-12-11: pause feature progression before5.3 for combined system/unit/functional/integration/E2E/web and person-style checks. Review now has [current evidence](evidence/reviews/2026-12-11-system/README.md), deterministic BUG017–019 protection, strict browser/PG105-step user replay, bounded crash/clean database restore and final12gates. Broader release gates remain unpassed as recorded. **Phase5.3 remains on hold; only a later owner instruction starts it.** No frontend redesign/shadow expansion added.


2026-12-11 — Phase5.3 completed within its [financial UI contract](PHASE5_FINANCIAL_UI_CONTRACT.md), superseding the earlier hold following the owner's continue instruction. Imports/reconciliation/review/approval screens consume existing APIs; no backend/schema/protocol change. [Evidence](evidence/phase5/2026-12-11/financial-ui/README.md): final11gates,32frontend tests, realChrome/PG workflow, six viewport cases, seven regressions and independent reviews; fixture removed. Next5.4, then5.5; Phases6–7 and deferred independent custody acceptance remain. Native date/select keyboard/full accessibility/cross-browser and postdevelopment redesign/shadow work are not claimed complete.


2026-12-12 — Phase5.4 completed within the [report UI contract](PHASE5_REPORT_UI_CONTRACT.md). Existing APIs now drive bounded schedule/capture/report history, issuance/amendments, status and raw report/run evidence downloads. [Evidence](evidence/phase5/2026-12-12/report-ui/README.md): final13gates/frontend44/newrealChrome-PG-CLI/currentpriorfinancial/layout checks, BUG027–028 and independent review; onlyownedfixture removed. Next5.5 broader browser/accessibility/recomputation; Phases6–7 and independent custody/release acceptance remain open. No automatic redesign/shadow mode/deployment/commit/push.


2026-12-12 — Phase5.5 completed within its [UI/recomputation contract](PHASE5_UI_ACCEPTANCE_CONTRACT.md). [Evidence](evidence/phase5/2026-12-12/ui-acceptance/README.md): final13gates/frontend49/fullrealPGrace, actual nativeChrome keyboard/28reflow/settledcontrast/realfiledownloads/sourcebuiltCLI, Safari17coreconsole checks with native select unverified, literal nonempty/amendment and authentic-false semantic negatives, independent review and isolatedcleanup. Eightproduction and twoharness findings recorded with protection. Phase5 scoped product workflow gate complete; next6.1 TLS/secrets/deployment/monitoring. Phase6–7/fullrelease/deferred3.3independentcustody/formalaccessibility/allplatform and postdevelopmentredesign/shadow remain unpassed. No automatic next-phase execution/deployment/commit/push authorization.

## Post-Phase 7 parallel work

Owner decision on 2026-12-12. Finish Phase 6, then Phase 7, including their existing reviews and tests. Preserve the identified Phase 7 candidate and its evidence. Start the following work in parallel after handoff. The redesign moves ahead of both proposed extensions.

**GPT-6.3 Astra — independent assessment and remediation review**

Use a fresh review context with the frozen revision, requirements, threat model and acceptance criteria. Form an initial assessment before comparing prior conclusions. The five responsibilities are

1. Review the review-fix-verify skill and security skills for missing checks, weak evidence and failures they could overlook.
2. Conduct an independent code review across the entire project, including module interactions, failure handling and test coverage.
3. Assess application, database and cryptographic security independently, including authorization, tenant isolation, signing and vault custody.
4. Challenge architectural decisions, trust assumptions and failure boundaries. Document alternatives, trade-offs and the reasoning behind recommendations.
5. Reproduce critical tests for crash recovery, transactions, concurrency, idempotency, backup integrity and financial recomputation. Assess production readiness and identify blockers or missing evidence.

**GPT-6.1 Sol — responsive frontend redesign and broader refinement**

Develop separately from the frozen candidate. Cover mobile, tablet, laptop and desktop widths, keyboard access, reduced motion and real financial workflows. Preserve authorization, session handling, evidence downloads and accurate integrity status. Use the previously recorded design references.

**Owner — second AWS account preparation**

Prepare separate access alongside both tracks. Resume the [deferred custody and recovery checks](DEFERRED_SECURITY_VALIDATION.md) when the environment and permissions are ready. Record what administrative separation was actually demonstrated.

**Integration and remediation**

Log confirmed findings, assign fixes without overlapping edits and add deterministic regressions where practical. Have a reviewer other than the fixer verify each correction. Identify the combined revision after integrating the redesign and fixes. Review the changes since the freeze, repeat affected checks and run the final regression suite on that revision. Update the Codex Evidence Pack with actual reviewers, results, failures and unresolved limits. The earlier assessment applies only to the revision it covered.

### Proposals only

- **Phase 8** would add optional shadow mode, integration interfaces and AI activity capture without changing customer transactions.
- **Phase 9** would add an AI governance engine above the reusable audit core, including agent identity, action and approval history, policy checks, incident review and verifiable reporting.

Both proposals require a later scope decision. No implementation or release date is assigned.

## Future intake pipeline — owner decision, 2026-12-12

Schedule design and implementation after Phases 6 and 7, the independent security assessment and remediation, responsive frontend redesign and verification of the combined candidate. This is an additional future work item. Phases 8 and 9 remain proposals. No current implementation or submission deadline commitment is added.

The owner wants broad input compatibility and clean output. Define a supported-format matrix during design instead of promising arbitrary input. Candidate adapters include differently ordered or named CSV columns, spreadsheets, JSON, PDF and scanned documents. Document extraction and OCR require their own evaluation before adoption.

The intended flow is secure receipt and file checks, immutable original and digest capture, format detection, extraction, explicit field mapping, normalization, structural and business validation, review of ambiguities, owner confirmation, and conversion to the existing strict invoice/payment contract. Only confirmed valid records enter reconciliation and accepted audit history. Preserve rejected submissions under a separately defined retention policy.

Clean output means a documented schema, exact monetary values, explicit dates/currency/identifiers, source locations, transformation versions and validation results. Preserve source-to-output lineage. Never silently invent missing payments, identifiers or financial values, discard duplicates, relabel foreign currency as INR or correct ambiguous data. Unsupported, encrypted, corrupted, incomplete or low-confidence inputs must produce an actionable rejection or review request. Extraction confidence alone cannot establish financial correctness.

Design acceptance before code. Use independently checked expected outputs across supported formats and include malformed files, ambiguous dates, duplicate records, hostile content and resource-limit cases. Treat uploaded content as untrusted data. Retain existing application/database/tenant security boundaries and keep optional extraction components outside the reusable audit core.

## Future report pagination guidelines — owner decision, 2026-12-12

Apply these requirements when designing printable or PDF output alongside future intake/report refinement. This records requirements only and does not claim a PDF generation capability or change the current build scope.

- Break long tables at row boundaries. Finish a page with complete rows and continue remaining rows on the next page, for as many pages as necessary. Avoid cutting a normal row across pages.
- Repeat the table title or identifier, column headings and currency/units on continuation pages. Mark the table as continued and include report/page identifiers so detached pages remain understandable.
- Keep headings with at least one data row. Reserve space for page headers and footers. Keep table borders clean at each page boundary, without clipping, overlap or excessive shrinkage.
- Preserve row order and every row exactly once. Display final totals only where their meaning is clear. Label any page subtotal explicitly and prevent it from being mistaken for the report total.
- Wrap long content within cells. Define a fallback for a single row taller than the printable page, such as a clearly marked continuation block with repeated row identity. Never truncate or omit financial evidence merely to fit the page.
- Preserve readable type sizes, labels and accessible document structure where the selected renderer supports it. Responsive screen tables and printable pagination need their own layout and verification.
- Before implementation, specify page size, margins and renderer support. Acceptance covers a table fitting one page, exact-boundary breaks, multiple continuation pages, long cells and oversized rows. Compare rendered row identities/counts/totals against source data and inspect generated pages for clipping and repeated headings.

## Financial test data candidates — discussion recorded, 2026-12-12

These are external data sources for possible verification, not runtime databases. PostgreSQL18 remains the sole persistent runtime store. None of the candidates below has been installed, imported or used to claim a passing AuditProof test.

- [ERPNext payment tests](https://github.com/frappe/erpnext/blob/develop/erpnext/accounts/doctype/payment_entry/test_payment_entry.py) and [Odoo accounting payment tests](https://github.com/odoo/odoo/blob/19.0/addons/account/tests/test_account_payment.py) are promising sources of linked synthetic invoice/payment scenarios. They generate application-specific records and require selection, mapping and independent expected results. The inspected branches are research references, not a decision to adopt those versions or install either application.
- GnuCash and Apache OFBiz remain candidates. No complete linked fixture from either has been validated in this investigation. Kaggle requires evaluation of an individual dataset, its provenance and reuse terms.
- Permission-cleared anonymized business invoice/payment exports for the same period would test operational compatibility. Preserve relationships and exact amounts while minimizing personal data. Independently verify expected matches, outstanding balances and exceptions. Never put private customer data into the public repository or connectors.
- [SEC statement data](https://www.sec.gov/data-research/sec-markets-data/financial-statement-data-sets), [Companies House accounts](https://download.companieshouse.gov.uk/en_accountsdata.html), NSE/BSE results and SEC enforcement releases are useful future document/version/scenario references. They generally lack the paired transaction-level invoice/payment records needed by the current matcher. NSE was accessible in the investigation, BSE was not.
- [UCI Online Retail II](https://archive.ics.uci.edu/dataset/502/online+retail+ii) has retail line items, cancellations and missing values, but its documented fields have no corresponding payment records and its prices are GBP. Generated payments must be labelled synthetic. Do not silently treat GBP as INR or assume line items are distinct invoices.

Keep existing literal deterministic fixtures for exact supported outcomes and add external cases only after checking applicable file/data licensing, source revision, transformation provenance and independently calculated expected results. Initial recommendation is a small compatible ERPNext-inspired scenario set, not a committed implementation. Preserve the current supported INR/CSV rules and flag upstream tax/FX/write-off/allocation cases outside them. Source and transformation hashes identify inputs, but do not prove original financial truth. No bulk downloads or new parsing scope is approved by this record.

Future intake/reporting security controls are recorded in [implementable requirements IN-01–IN-10](FUTURE_INTAKE_SECURITY_REQUIREMENTS.md). They separate shared application protections, financial validation and conditional AI-extraction safeguards. Future implementation must establish exact supported formats, budgets and acceptance thresholds first.

2026-12-13 — Phase6.1 completed within its [deployment contract](PHASE6_DEPLOYMENT_CONTRACT.md), with [operator guide](DEPLOYMENT_OPERATIONS.md) and [actual evidence](evidence/phase6/2026-12-13/deployment/README.md).14finalgates, sourcebuiltTLSserve/probe, actualPGverify-full andretainedreadiness pass. Linuxservice/UID/mount enforcement andhardenedretainedCLI/liveAWS/independentcustody remainunverified. Next6.2 crash/transaction/concurrency/idempotency demonstrations. No automaticnextphase/service/cloud/commit/pushauthorization. Futurefrontend/intake/AIgovernanceplanning unchanged.

2026-12-13 — Phase6.2 completed within its [reliability contract](PHASE6_RELIABILITY_CONTRACT.md). [Repeat procedure](RELIABILITY_DEMONSTRATIONS.md), [actual evidence](evidence/phase6/2026-12-13/reliability/README.md).10report/scheduleprocesskills+4crossprocesscases+3PGcrash/restartlanes pass exactdurableoracles.14finalgates/fullrealPGrace/frontend49/currentfinancial-report-layout browsers pass. Threeharnessfixes recorded; reportbrowserpointerfailurecauseunproven withsuccessfulkeyboardrerun. Noapplicationproduction/schema/format change. Next6.3 cleanbackup/restore andfinancialevidence. FullR5/R6/independentcustody/powerloss/load/deployment andpostdevelopmentdeferrals remainopen. No automaticnextphase/service/cloud/commit/pushauthorization.

2026-12-14 — Phase6.3 completed within its bounded [logical backup/restore contract](PHASE6_BACKUP_CONTRACT.md). [Repeat guide](BACKUP_RESTORE_OPERATIONS.md), [actual results](evidence/phase6/2026-12-14/backup-restore/README.md). Fresh database exact schema8 restoration, protected artifact/key recovery/new signing, pending publication, financial/report CLI and stale/foreign/corrupt negatives pass. All14 final gates and independent review pass. No production/schema/frontend change. Small8-event/3.672692s measurement is not operational RPO/RTO acceptance. Next6.4 load/memory/soak, then6.5 security. Full clean-host/global-role/PITR/encrypted off-host recovery, independent custody/R5/R6 and post-Phase7 deferrals remain open. No automatic next-phase/service/cloud/commit/push authorization.

2026-12-15 — Owner split6.4: **6.4a** deployment/recovery gaps from6.1–6.3, **6.4b** original load/memory/soak work. [Recovery contract](PHASE6_RECOVERY_EXTENSION_CONTRACT.md), [actual evidence](evidence/phase6/2026-12-15/recovery/README.md). Container fresh-cluster/encrypted/PITR/storage simulations pass; actual Linux systemd/full hardened deployment remain open without suitable VM. No physical power-loss/DBfsync/independent custody/continuous production RPO/RTO proof.3.3 independent AWS deferred separately;6.5 security and integrated release acceptance not waived.

2026-12-15 — Linux6.4a continuation demonstrated actual systemd protections via per-unit override plus hardenedTLS/outage503 and APIprocess crash/restart. [Evidence](evidence/phase6/2026-12-15/recovery/linux-guest/README.md). SharedkernelLXC is not physicalpowerloss; healthyAWS and strengthened clean-exit assertions not proved. Guests removed; anonymous-volume ownership unresolved/untouched. Local6.4a evidence available; no automatic release acceptance or6.4b startup authorization.

2026-12-15 —6.4b shortMac calibrationPASS within owner-reduced600second1Hzscope; fullphase remainsOPEN for B1/B2/F1/largehistory/soak andindependentacceptance. [Exact evidence/limits](evidence/phase6/2026-12-15/performance/README.md). Longerhelpermachine handoffpreparedprivately, actualWSLexecution notverified. No automaticlongrun/service/download authorization.

December21 owner-approved partialPhase7 preparation ahead of completePhase6: [release contract](PHASE7_RELEASE_CONTRACT.md), [actual localbuild/docs evidence](evidence/phase7/2026-12-21/preparation/README.md). Localbinary/checksum/syntheticdemo-documentation portions completed; candidatefreeze, cleaninstall/fullruntime/demo/finaloperatorvalidation/readiness still open. This changes scheduling of independent preparation only; no Phase6 reliability/security/performance/custody gate is waived.
