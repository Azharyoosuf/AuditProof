# Product scope clarification: evidence-backed auditing

Superseded direction, 2026-12-01: owner subsequently selected a financial-first product rather than the broader multi-domain platform below. [FINANCIAL_RELEASE_PLAN.md](FINANCIAL_RELEASE_PLAN.md) governs the proposed narrow December reconciliation scope, new modules/requirements and revised feasibility assessment. Earlier broad-platform statements below are retained as decision history, not current release scope. No financial module was implemented by this documentation update.

Owner clarification recorded 2026-12-01 (Asia/Kolkata). The idea originated in financial reconciliation: bills, actual amounts/payments and spreadsheets can disagree. The intended product is broader auditing, with financial capabilities as one domain module rather than the only use case. This clarifies purpose; it does not automatically approve every new feature or expand the December implementation workload.

## Intended product

AuditProof is proposed as a customer-operated evidence-backed auditing platform. A reusable integrity foundation preserves verifiable records/evidence history; domain-specific audit modules compare records, apply explicit rules, surface exceptions and record review/resolution. A finance module can reconcile supported invoice/payment/sheet records. Other domains require their own adapters, schemas and rules; a generic chain alone does not audit arbitrary subjects.

The current architecture/implementation plan primarily covers the integrity foundation. It does not yet contain a completed reconciliation engine, bill/document ingestion, accounting schema or financial decision workflow. Phase 1 baseline acceptance does not validate those newly clarified functions. Existing source, security invariants and no-remote-push rule remain unchanged.

## Capability separation

| Capability | Role | Current scope/status |
| --- | --- | --- |
| Evidence capture/storage | Preserve source records and documents with versions/provenance | API event capture is partial; large document upload/storage is new work, not implemented by the 64-KiB JSON endpoint. |
| Integrity foundation | Commit records, evidence digests and relationships; independently retain signed state; verify/export | Existing draft and planned phases 2–4; not a complete protected vault yet. |
| Domain audit/reconciliation | Match independent input records, apply versioned rules and identify missing/duplicate/ambiguous/different amounts | Newly clarified finance extension; needs its own FRs/contracts/tests and scope review. |
| Human review/reporting | Explain source/rule/variance, record approvals and amendments, reproduce evidence | General reporting/UI planned; reconciliation-case workflow is an additional domain requirement. |

## Evidence documents and chain representation

Do not put entire PDF/image/spreadsheet bytes into every chain entry or exceed the existing event API envelope. Recommend customer-controlled encrypted evidence object storage with immutable version identity, while PostgreSQL stores metadata and the audit history commits the document digest, version, size/type and relevant relationships. This requires versioned canonical schema review; do not silently add fields to the accepted event-schema v1 or mutate old commitments.

Validate uploaded content/size and authorized access; never execute spreadsheet macros/formulas or render untrusted active document content in the application origin. Store originals separately from extracted/normalized values. Extraction/transformation must identify input digest/version and transformation version. Hashes/signatures help establish integrity of retained bytes, not whether the bill was legitimately issued, the expense was justified or every real-world transaction was captured. Compact commitments do not replace recoverable original documents.

## Proposed first financial module — not approved implementation scope

For a December candidate, recommend one narrow real reconciliation workflow rather than promises to audit everything:

1. Import two explicitly documented CSV schemas (for example invoice register and payment/accounting export) in one supported currency. Preserve source-file digests, stable row identities and import versions; document size/date/amount limits. Decide whether original PDFs are excluded initially rather than implying uploads exist.
2. Match deterministically by explicit invoice/reference and currency. Compare exact decimal/minor-unit amounts under defined rounding/tolerance rules. Unknown/duplicate/ambiguous matches remain review cases, never guessed successes. Source-only or previously imported duplicate rows must be distinguished from duplicated real payments.
3. Flag unmatched records and amount differences. Example: supported invoice total 10,000 and related payment 9,500 gives a 500 difference; partial payment, fees, discounts, credits, tax and timing may explain it. A mismatch is not proof of fraud or accounting error.
4. Commit source references, selected rules/version, match results and review decisions through the integrity foundation. Preserve originals and corrections as new versions/events.
5. Export a reproducible exception report plus linked evidence. Independent verification first checks retained records, then recomputes matching/variance from the defined input scope. Do not claim full financial-statement assurance or universal compliance.

Defer direct bank integrations, arbitrary accounting packages, automatic PDF/OCR extraction, multi-currency/FX matching, full double-entry accounting, tax filing and automated financial-audit conclusions unless separately prioritized. These are substantive systems, not cosmetic switches. The model still needs invoice/payment fields, period/time semantics, source mapping, monetary representation, matching policy, reviewer permissions, correction/retention and expected result fixtures before code.

## Architecture and schedule implications

Keep domain modules around the generic integrity core, using the existing modular/hexagonal boundaries. Finance rules must not enter generic hashing/storage functions. No Rust, new database, product MCP or GrantSupport dependency is required by this clarification. Reconciliation use cases operate over immutable source versions with mutable review-workflow bookkeeping clearly separated from committed evidence.

If the first domain workflow is selected, amend FRs, test matrix, storage/privacy limits and phase 4–5 work packages before implementation. Scope/budget must be revisited: full reconciliation/document management is beyond the previously planned generic sample. Do not call all planning complete for unreviewed domain features or quietly add them to the deadline. Licensing remains deferred.

Prior forum research establishes audit-log visibility/integrity anecdotes, not demand or buying intent for this broader finance/reconciliation product. Business validation must test the actual selected workflow against users' current accounting/reconciliation alternatives. Competition relevance depends on a genuine working comparison/evidence demonstration and truthful lifecycle records, not a financial label on generic logging.

Technical references checked 2026-12-01: [PostgreSQL exact numeric types](https://www.postgresql.org/docs/18/datatype-numeric.html), [currency/unit differences](https://docs.stripe.com/currencies), [existing reconciliation reports](https://docs.stripe.com/reports/balance), [object integrity checks](https://docs.aws.amazon.com/AmazonS3/latest/userguide/checking-object-integrity.html). These support technical design considerations; they are not accounting/audit certification or market validation for AuditProof. External-page setup instructions were not executed.
