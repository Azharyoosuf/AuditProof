# Financial-first release scope and revised delivery plan

Owner direction recorded 2026-12-01 (Asia/Kolkata): focus the product on finance rather than a general-purpose multi-domain auditing platform. Recommend positioning the December product as **invoice/payment reconciliation with independently verifiable audit evidence**. This accepts the domain direction, not an unbounded accounting/audit scope or permission to start Phase 2 implementation.

Phase 1 technical baseline remains valid. Its generic functional contracts do not test these new financial behaviours. The bounded financial-domain addendum and concrete fixtures are now documented/reviewed in FINANCIAL_IMPLEMENTATION_CONTRACT.md; that closes planning findings, not implementation gates. Original generic schedule/targets cannot be assumed to cover the additions unchanged. Licensing remains deferred; no GrantSupport dependency.

Owner clarified that the audit-integrity foundation must remain reusable across domains, with finance layered above it. Finance-only describes the December product workflow, not a requirement to specialize root cryptographic primitives. Current five-package phase assignments and readiness gaps are consolidated in [PHASE_PLAN.md](PHASE_PLAN.md). Other domains require future models/rules/tests and are not part of this release. The draft's references to original files outside the event chain do not select a new runtime document store: final storage must respect the PostgreSQL-only runtime boundary or receive explicit architectural review. Independent checkpoint retention remains outside PostgreSQL as required.

## December scope recommendation

Retention decision (2026-12-01): the customer business owner or authorized administrator chooses evidence retention duration, independently of reporting periods and licensing. Policy must explicitly cover original imports, history/reports, independently retained commitments and backups; policy changes are audited and cannot bypass already enforced storage locks. No automatic chain deletion or purge implementation is authorized by this choice. See [decision register](DECISIONS_AND_OPEN_ITEMS.md).

### Current reconciliation-only baseline — 2026-12-01

The owner subsequently excluded tax features and accounting edits. This supersedes the earlier India-aware GST/TDS/tax-metadata proposal recorded historically in activity E040. No tax identifiers, tax calculations, tax adjustments, statutory financial-year or filing features are required for December. The reusable integrity core remains generic; the delivered domain is invoice/payment reconciliation.

[FINANCIAL_IMPLEMENTATION_CONTRACT.md](FINANCIAL_IMPLEMENTATION_CONTRACT.md) is the current detailed design baseline, including strict CSVs, INR integer paise, cohort/cutoff semantics, immutable reviews, named permissions, PostgreSQL original-byte storage, customer retention and synthetic fixtures. Earlier open-choice wording below is resolved by that addendum unless explicitly deferred to a later phase gate. Jan–Dec reporting remains a business view, not a statutory tax assertion.

One company/workspace, one explicitly supported currency, two documented CSV input schemas: invoice register and payment/accounting export with explicit invoice references. Deterministic matching, exceptions, recorded review, period summaries, original-import evidence and offline verification. Use INR and exact integer paise as the bounded engineering default in the addendum; do not label this beta multi-currency.

Use existing records and known references, not live bank access. Provide a real working reconciliation result, not a generic audit-event demo renamed financial auditing. Complete financial-statement assurance, fraud conclusions, tax filing and full accounting are not the December claim.

## Modules and actual changes

| Module | Initial behaviour | Existing foundation / new work |
| --- | --- | --- |
| F1 — Financial workspace and source model | Company/tenant, currency, period/cutoff, invoice/payment identities, original source version and row provenance | New domain model on PostgreSQL; existing tenant integrity library remains generic. |
| F2 — Secure import and evidence capture | Two explicit CSV templates, bounded upload, validation preview/errors, preserved original bytes/digest and normalized manifest; retry-safe finalized import | New workflow; current 64-KiB JSON event endpoint does not implement uploads. Propose initial max 1 MiB and 1,000 data rows per file; limits are beta design targets, not measured scale. |
| F3 — Exact monetary normalization | Parse decimal strings into an exact representation, bind currency/scale, validate signs/dates/limits and preserve original values | New Go finance package; PostgreSQL exact numeric or explicitly scaled integer amounts, never float64 reconciliation. Reject unsupported credits/FX rather than guess. |
| F4 — Reconciliation engine | Match by explicit supplier/reference/currency, compare linked amounts, classify unmatched/duplicate/ambiguous/underpaid/overpaid/exact results with rule version | New deterministic Go domain logic and fixtures; no heuristic/AI auto-matching or automatic financial corrections. Clearly distinguish repeat import from duplicate payment. |
| F5 — Exception review | Evidence-linked cases, notes, authorized decisions, correction lineage, rerun/version history; no overwrite of original source or result | New domain API/UI/state. Reuse named identity/access work; specify preparer/reviewer/export permissions and whether independent approval is enforced or merely recorded. |
| F6 — Financial evidence commitments | Commit import manifests/digests, selected input versions, rule/result manifests and decisions through event history; per-head receipts, independent trust and export | Existing integrity plan retained; domain payloads versioned in Data without silently altering accepted primitive/event bytes. An import manifest can commit all file rows without claiming each row has a separate chain event/receipt. |
| F7 — Financial reporting | Weekly/30-day/Jan–Dec totals, exceptions/outstanding differences, source/rule/cutoff references and approved decisions; independent result recomputation | Extend planned report engine. Financial transaction dates govern financial periods; import time governs operational history. Both must be visible and reports fixed to selected inputs/as-of state. |
| F8 — Finance dashboard/API | Import/preview → choose inputs/period → reconcile → review exceptions → export/verify; audit timeline and anchoring status remain visible | Replace generic event-console-first priorities with task-oriented screens. Generic developer integration portal/many adapters are deferred. |

Preserve core hashing/proofs, PostgreSQL transactions/idempotency, signer/vault separation, durable work, offline verifier and R1–R6. Keep Go, PostgreSQL 18 and embedded HTML/CSS/JavaScript. No architectural rewrite, Rust or new runtime database is justified by the domain shift.

## Financial-domain contracts to close

- Explicit invoice/payment CSV columns, date format, currency/precision, amount bounds/signs and workspace ownership. Recommended invoice fields: invoice reference, supplier ID, invoice date, total due and currency. Payment fields: payment ID, invoice reference, supplier ID, payment date, amount and currency. These are proposed templates, not a parser already implemented.
- Single supported currency; financial cutoff and source business-date rules; treatment of partial-period records, late imports, missing references, empty periods and post-close amendments. Source time is not a trusted integrity clock. Calendar year is Jan–Dec as selected, without claiming tax-year correctness everywhere.
- Invoice total is source-provided, not an automatically computed tax/legal conclusion. For a known invoice, multiple explicitly linked supported payments may be summed exactly; variance = invoice due minus included payments. Unknown/ambiguous/duplicate identity cases require review, not silent aggregation. A difference is not proof of error/fraud.
- Import idempotency binds workspace, stable import ID, source bytes/digest and mapping version. Repeating the same finalized import does not create duplicate source records; conflicting reuse fails. Raw row provenance survives normalization. Invalid schema/value rows prevent finalization under an explicit error policy; duplicated business rows remain visible as domain exceptions rather than being silently discarded.
- Preserve immutable source files/manifests and selected dataset snapshots. Staged files/rows are not accepted evidence until finalization. Use a bounded staged workflow with atomic activation plus audit event/publication work, not a falsely atomic DB/object-store upload. Handle orphaned staged uploads and cancellation explicitly with safe storage permissions/quotas.
- Reconciliation run identity binds selected finalized input versions, period/cutoff, rule/normalization versions and exact result manifest. Persist results plus audit/publication handoff atomically or use an explicit staged completion state; do not commit financial results and audit via unrelated DB transactions. Preserve prior runs and decisions after corrections.
- Original document bytes can be encrypted/versioned outside the event chain; chain commits their digests/references/manifests. Recomputed normalized/results manifests must match independently retained commitments. Existing event schema supports versioned financial Data payloads; new authenticated fields/format changes still need vectors and review.
- CSV-only beta is explicit. It can preserve original imported evidence but does not extract or verify arbitrary PDFs/photos/bank statements. Uploaded file content is untrusted; limit size/rows, keep downloads out of active application context, never execute formulas/macros, and protect spreadsheet exports against formula interpretation. User needs PDF bill upload/OCR would trigger a separately sized scope change.

## Requirement and test extension

| ID | Required result | Named acceptance cases |
| --- | --- | --- |
| FIN-01 | Correct financial source ingestion/provenance with no accepted partial import | Valid/invalid CSV, duplicate headers/rows, missing fields, wrong currency, exact replay/conflict, tenant access and crash during stage/finalize |
| FIN-02 | Exact normalization and amounts | Fractional values, max precision/range, supported rounding policy, overflow, zero/negative/unsupported cases; independently calculated expected values |
| FIN-03 | Deterministic reconciliation | Exact match, partial/multiple payments, under/overpayment, invoice-only/payment-only, duplicate IDs, ambiguous reference and cutoff/late-import cases; no floating-point tolerance accidentally hiding differences |
| FIN-04 | Authorized review with immutable versions | Allowed/forbidden user operations, notes/decision attribution, repeated decision/retry, rerun/correction lineage and independent-approval policy where selected |
| FIN-05 | Verifiable financial output | Independent recomputation from original source + normalization/rules/selected inputs; changed file/row/rule/result/decision and truncated evidence fail appropriately; filtering completeness scoped honestly |
| FIN-06 | Bounded usable workflow | Upload/preview/reconcile/review/export in real browser; malformed content and CSV formula cases; crash/restore preserves finalized imports/runs/evidence |

Proposed new workload F1: 1,000 invoice rows + 1,000 payment rows, one currency, one workspace, explicit references and a synthetic one-year date distribution. Initial target: reconciliation computation/persistence <=10 s and <=256 MiB worker RSS on the existing proposed 2-vCPU/4-GiB reference host; independent retention delay measured separately. Proposed original CSV limits above; no capacity result exists. This complements, not replaces, generic B1/1-million-event goals; those goals require reassessment as not all benchmark envelopes may fit the time budget. No performance target is silently marked passed or dropped.

## Scope cuts required for the deadline

Defer multi-domain auditing, broad developer SDK/plugin/MCP features, universal imports, Excel/XLSX processing, OCR, bank feeds, payment initiation, FX, tax computation/filing, payroll, full double-entry ledger and automated fraud/financial-statement opinions. File ingestion plus deterministic reconciliation is still significant new work; it is not just a label or a few frontend fields. Retain mandatory authorization, transaction/durability, independent integrity and recovery checks.

## Revised seven-phase proposal

Five work packages per phase remain tracking units, not equal effort. Phase 1 baseline stays historically complete; a focused domain addendum is added before Phase 2, rather than pretending previous financial requirements were already tested.

| Phase / proposed dates | Financial-first change | Gate |
| --- | --- | --- |
| 1 addendum — Dec 1–2 | Freeze the narrow domain model/templates/rules, expected reconciliation fixtures, review policy and explicit deferred scope | Reviewed financial contract and labelled sample datasets; no assertion baseline proves finance behaviour |
| 2 — Dec 3–7 | Integrity/checked-append correctness, finance source/run schema design, atomic event/publication handoff and admission/permissions | Real DB/compatibility/rollback/idempotency/concurrency checks; durable financial-finalization integration contract |
| 3 — Dec 8–11 | Signer/vault/publication/accepted-state work unchanged; support manifest commitments | Real independent-retention path and failure/tamper tests, no weaker local-only substitute |
| 4 — Dec 12–17 | Access and strict ingestion/import API; exact money/matching/review engine; financial evidence export/offline recomputation | Two CSV inputs produce correct independently verifiable results including mismatch/duplicate/ambiguous cases |
| 5 — Dec 18–21 | Financial import/reconciliation/exception/report screens; calendar reports and safe downloads | Real browser complete workflow, fixed report source/rule scope and year/late-data correctness |
| 6 — Dec 22–26 | Add import/run failure and financial recomputation cases to crash/restore/security/load review | R1–R6 plus FIN-01–06; actual results/resource limits; resolve blocking findings |
| 7 — Dec 27–29 | Freeze, reproduce setup/financial scenario/evidence, package and hand off | Independent installation and honest runnable financial beta; owner publishes |

## Feasibility and cut rules

A narrow financial reconciliation beta by December 29 is plausible only with sustained developer time, rapid bounded decisions, one supported input/currency workflow and available independent vault/test environment. No developer-hour budget or actual financial-module velocity is known, so no probability or unconditional date promise is justified. This proposal supersedes the previous assumption of an unchanged generic release scope. Full financial auditing/accounting is not a credible promise in this window.

- By Dec 7: transactions, durable handoff and domain schema/rules fixtures must be workable; otherwise revise scope/date before UI expansion.
- By Dec 11: independent vault path must pass; if not, protected-evidence claims remain unaccepted, not silently waived.
- By Dec 17: real import → compare → review → anchored evidence → independently recompute path must work. If not, freeze extras and explicitly reassess the candidate.
- By Dec 21: no new domain features or integrations; preserve Dec 22–29 for hardening/release evidence. Fewer visual/report options are acceptable cuts; false matches, hidden data loss or false anchored status are not.

Technical sources checked 2026-12-01: [PostgreSQL numeric](https://www.postgresql.org/docs/18/datatype-numeric.html), [OWASP upload guidance](https://cheatsheetseries.owasp.org/cheatsheets/File_Upload_Cheat_Sheet.html), [existing reconciliation examples](https://docs.stripe.com/reports/payout-reconciliation). They inform mechanisms and illustrate existing solutions; they are not an assurance standard, certification or proof that this schedule is sufficient. Page installation/plugin instructions were not executed.
