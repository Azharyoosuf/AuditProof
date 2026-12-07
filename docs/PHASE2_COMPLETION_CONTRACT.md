# Phase 2 completion contract

2026-12-02. Owner explicitly requested finishing Phase 2 and separately approved one new cached-image PostgreSQL18 fixture through necessary retests. Root coordinates disjoint manifest, persistence and process-test lanes; independent review before acceptance. Existing raw evidence/primitivev2/events-v1/001/002 bytes stay compatible. No frontend, financial matcher, auth UI, publisher/signing or cloud provisioning in this phase.

## Implementation boundaries

1. `internal/finance` is a pure, versioned manifest/model package using only standard-library types/encoding/hash/validation. Freeze concrete source/run/review JSON structs and literal UTF8 bytes/digests before accepting persistence. No RFC8785 claim: struct order/JSON escaping/decimal-string fields are explicitly versioned Go encoding. Amounts and differences are exact signed decimal **paise strings**, not floats; ordinals are bounded JSON integers. Arrays retain source-row order. Format versions are `auditproof-finance-source-v1`, `auditproof-finance-run-v1`, `auditproof-finance-review-v1`; parser `csv-v1`, rules `invoice-payment-v1`.
2. Migration003 provides tenant-scoped workspaces, immutable original sources/normalized rows, selected runs/results, review entries and command-result bindings; controlled finance acceptance reuses atomic generic append/outbox/admission. Runtime accepted table INSERT/UPDATE/DELETE/TRUNCATE remain denied. Reports/staging/UI approval orchestration stay in later phases; no claim of completed financial workflow from storage primitives.
3. Store exposes checked finance acceptance and scoped reads, validates manifest type/tenant/size/digest/relationships and required checked history in the same tenant transaction. Source/raw/manifest, results/review, one audit event and publication work must be all-or-nothing; aliases/retries create no extra history/job. Existing generic append remains compatible. Pure schema/model validation does not calculate reconciliation: the financial engine and independent financial recomputation remain Phase4.
4. True subprocess writers test same-tenant serialization/shared-ID retries; killing a child holding uncommitted writes must roll back and release locks. Preserve actual fixture/source/logs and distinguish these cases from full crash/backup/host-loss release acceptance.

## Shared Go interface (manifest lane owns these definitions)

Package `internal/finance`:

```go
type SourceRow struct { Ordinal int; InvoiceID, PaymentID, PartyID, Date, OriginalAmount, AmountPaise string }
type Source struct { Format, TenantID, ID, PrincipalID, SourceType, ParserVersion, OriginalSHA256 string; Rows []SourceRow }
type ResultRow struct { SourceType string; Ordinal int; Status string; DuePaise, AppliedPaise, VariancePaise *string; Flags []string }
type Run struct { Format, TenantID, ID, PrincipalID, InvoiceSourceID, PaymentSourceID, InvoiceManifestSHA256, PaymentManifestSHA256, InvoiceFrom, InvoiceTo, PaymentsBefore, RuleVersion string; Rows []ResultRow }
type Review struct { Format, TenantID, ID, PrincipalID, RunID, PreviousSHA256, Kind, ProposalID, SourceType string; Ordinal int; Decision, Reason string }
type Document struct { Kind, TenantID, ID, PrincipalID string; Canonical []byte; Source *Source; Run *Run; Review *Review }
func EncodeSource(Source) ([]byte, error)
func EncodeRun(Run) ([]byte, error)
func EncodeReview(Review) ([]byte, error)
func Decode([]byte) (Document, error)
func RequestDigest(Document) [32]byte
func Digest([]byte) string
```

Use snake_case JSON field names; ID fields encoded as `id`. Required keys are retained even empty; no omitempty. Decode rejects unknown/duplicate keys, trailing data/invalidUTF8/noncanonical bytes. Document.Kind is `source/run/review`. UUIDs are canonical lowercase valid nonzero UUID strings. SQL parses already-canonical manifest JSON but stores original bytea; SQL must check digest equality and required field binding, not reserialize bytes. Source original SHA binds supplied originalCSV bytes; all rows/amounts/dates/IDs are shape-validated and original row provenance retained. Actual CSV reparsing/normalization-vs-original validation belongs to ingestion in Phase4, explicitly not asserted by accepting trusted internal model inputs here.

Max original1MiB/1000rows; max canonical manifest2MiB (1000 rows of two64byte IDs +64byte party +10date +bounded amount/flags fit; result manifests up to2000rows at bounded representation also fit). Fixed field bounds/checked sums must prevent oversize representations. Original decimal amounts are positive <=999999999999.99 INR, max2 decimals and exactly match AmountPaise; run row nullable/excluded semantics follow financial contract. No truncation/rounding or deduplication of duplicate business IDs. Review reason <=2000UTF8bytes; required server-attributed principal; proposal/disposition/note with explicit previous digest and optional row target/proposal reference.

RequestDigest hashes a domain-separated canonical document with only generated `id` blanked. This binds principal and all semantic caller inputs while allowing stable-ID retries after server UUID regeneration. Document digest always commits the actual stored ID. Original bytes are bound by Source.OriginalSHA256. Source dedup key `(tenant,source_type,original_digest,parser_version)` returns original resource, but reject changed normalized content under the same raw/parser identity (compare canonical model excluding generatedID/principal for alias checks). Alias request identity is persisted and immutable; different content reused under a request ID conflicts.

## Store / SQL protocol (persistence lane owns implementation)

Add `internal/ledger/finance_store.go`:

```go
type FinanceInput struct { RequestID string; Manifest, Original []byte }
type FinanceResult struct { ID string; Event Event; Replay bool }
func (s *Store) AcceptFinanceChecked(context.Context, string, FinanceInput, func([]Event) error) (FinanceResult, error)
func (s *Store) FinanceRecord(context.Context, string, string, string) (FinanceInput, error)
```

Internal service boundary only; tenant/principal must come from future authenticated policy, not browser selection. Server-facing orchestration generates UUIDs before encoding; this storage interface is not a public API. Nil callback is invalid. Copy callback events/Data as in checked append. Authentication/revocation is a future service precondition; SQL is not proof of distinct humans or independent signatures.

Proposed SQL `auditproof.accept_finance_v1` accepts generic event10args followed by requestID text, requestDigest bytea, manifest bytea, original bytea; returns resource UUID, event_sequence bigint, replay bool. Lock tenant first; typed request lookup/dedup/expected review head before new admission. Validate metadata before resolving aliases. On new accepted command, call `append_event_v1`, then insert immutable finance parents/details and command mapping in the same statement/outer transaction. On failure all event/task/work/count/financial rows roll back. No custom event-format changes.

Event ID is `finance:<kind>:<sha256(requestID)>`, actor is document.PrincipalID, action `finance.<kind>.accepted`, resource document.ID. Event Data canonical JSON binds `finance_format`=`auditproof-finance-event-v1`, kind, id, principal_id and manifest_sha256. SQL verifies these match decoded document and manifest SHA; bounded summaries, not full manifests in events. Idempotent/alias returns original event, not newly computed candidate. Errors AP003 conflict → ErrConflict; AP004 bad finance input → ErrInvalidInput; AP001/AP002 retain generic semantics; SQL relationship/constraint failure cannot accept partial state.

Finance sources/runs/reviews/row keys include tenant. Composite FKs enforce source kinds and run selected-source row relationships. UUID uniqueness never authorizes cross-tenant references. Source rows preserve duplicates by ordinal. Run acceptance requires exactly one primary result row per selected original row and matching source-manifest digests/cutoff/rule context; no claim it recomputed finance mathematics. Review acceptance requires current review-head digest (empty genesis), valid same-run proposal/row references, immutable attribution and appended version. No approvals/amount edits hidden in notes. Command results use typed nullable FKs/check exactly-one-kind, no dangling generic UUID.

003 is added through existing ordered/checksummed Apply; never replay001/002 or delete old history. Fresh setup + normal registered schema2 upgrade supported; existing events/outbox remain intact. No unsafe legacy adoption.

## Acceptance / scope of completion

Literal source/run/review canonical bytes+SHA vectors and mutation/invalid UTF8/duplicate-key/unknown-field/amount/date/bound tests; raw/source digest binding; same-ID replay/conflict and new-ID content alias/alias conflict; cross-tenant sources/results/review denial; complete result-row provenance; review-head races/attribution; restricted-write/immutable guards; all-or-nothing financial/event/job/admission rollback including injected detail failure/cap exhaustion; schema2→3 preserves event bytes/jobs and runner checksums; true child-process concurrency/idempotency/death rollback. Full build/vet/race/realPG/helpers + independent security review on final source. Preserve failures and fixture cleanup evidence.

Phase2 completion means these storage/model/concurrency gates pass, not that FIN01–06 or R1–R6 whole-product release gates pass. CSV ingestion matching/permission workflow, final financial correctness/reports, independent verifier recomputation and signing/vault remain later phases. Any unmet case remains explicitly open; do not silently redefine completion.

## Review-derived boundary clarifications

- Generic ingestion reserves `finance:` event IDs and the three `finance.{source,run,review}.accepted` actions. Migration003 refuses conflicting legacy generic events without changing them. This is a namespace restriction at service/store ingestion; stolen runtime SQL credentials remain a trusted-service compromise, not source authentication.
- Finance reads verify the event chain and records in one readonly RepeatableRead snapshot. Acceptance uses tenant-serialized ReadCommitted, matching the existing trusted-writer protocol. Bind referenced canonical records, parent digests, projections, returned resources and replay semantics to that verified history. Check all accepted finance-event parents for omissions; bind review run metadata before a run-filtered head query so relocation cannot hide an accepted review. A hostile DBA ignoring locks is outside prevention guarantees; quiescent tampering is tested.
- App/signer startup refuses direct mutation privileges, including column INSERT/UPDATE grants, on present accepted history/finance/publication tables. Schema2 startup remains supported for the controlled upgrade test. Migration privileges are separate from runtime.
- Request identity is `(tenant,kind,request_id)`. Source aliases preserve the original accepting principal/event and persist an immutable command mapping; they do not create a separately anchored alias-attribution event. SQL validation enforces structure/relationships; the Go service additionally enforces exact canonical bytes. Do not equate direct SQL execution with the checked Go trust boundary.

## Closure regressions — 2026-12-02

Owner authorized closing the follow-up review gaps; a fresh cached-image fixture has separate approval. Before implementation, acceptance is:

- An already accepted review retries successfully after later reviews have advanced its run head; it returns the exact original event/resource without changing any accepted finance/history/work/admission counts.
- Source, run and review retries with a regenerated top-level UUID and the same operation/request/principal/semantic inputs return their original resource/event. Changed semantics remain conflicts. Generated IDs are not request identity.
- With the tenant advisory lock held by a separate connection, finance acceptance must actually wait, honor context cancellation before its callback, leave all accepted rows/work/accounting unchanged, and allow that same command to succeed after releasing the lock. Use observed database lock-wait state rather than a scheduling sleep as proof of contention.
- Generic and financial writers from independent restricted pools start together for one tenant. All expected commands commit once into one contiguous verified chain, with matching immutable tasks/pending work/admission and no lost finance parent/details. This mixed-pool case supplements the existing true-process test; it is not described as mixed OS-process verification.
- The older persistence proposal is explicitly superseded where current schema/encoding differs. Staging, identity/approval workflow, reports, retention and worker completion receive named later-phase owners/gates; they are not silently dropped or marked implemented.

This increment changes tests and status/traceability documentation unless a regression proves a product defect. No runtime optimization, independent custody, benchmark or broader release claim is introduced.
