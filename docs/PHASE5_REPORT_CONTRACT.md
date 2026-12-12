# Phase 5.2 — Immutable report snapshots and amendments

2026-12-10. Owner-authorized implementation after bounded5.1. Requirements and acceptance precede affected code. [Financial requirements](FINANCIAL_IMPLEMENTATION_CONTRACT.md#6-reports-retention-and-independent-custody-fin-05) and [security model](SECURITY_MODEL.md) remain authoritative; Phase5.3/5.4 GUI and5.5 user-workflow review follow.

## Scope and existing behavior

Phase5.1 persists fixed calendar series and frozen input captures. Existing parser/matcher/summary, historical financial evidence and signer/publication remain reusable. This increment issues reproducible immutable reports from captures, explicitly amends them, downloads bounded JSON/CSV and independently verifies report commitments/results. It does not implement accounting edits, taxes, PDF/email or report approval. Reports with complete inputs are unapproved; review_status is not_assessed. Review watermarks preserve the captured history context but do not assert that exceptions were resolved or approved. Missing input means unavailable totals, not a confirmed zero. Header-only valid datasets are distinct and may produce actual zero totals.

## Report model and amendment selection

New canonical auditproof-financial-report-v1 contains tenant/server UUIDv7/principal/request ID, base capture ID, version, previous report ID/digest, reason, DB issue time, period, immutable selection (actual capture time, full-prefix watermark, selected source IDs/digests/missing flag), status/review status and derived run/summary/exception count. Run uses the existing invoice-payment-v1 rules with the report ID as computation identity; it is not an accepted finance_runs record or an approval. Exact paise and originals are preserved.

Version1 uses the original5.1capture selection even when issuing after later imports. An explicit amendment keeps the same base capture and period, takes a new selection at actual DB issue/capture time under the existing tenant lock, and references the latest report ID/digest. Selection is a distinct immutable component of the new report manifest; it neither modifies the old report nor inserts another5.1scheduled capture for the same period. The scheduled cursor is unchanged. Initial reports use an empty reason; changed or zero-change amendments both require a nonempty reason. Version limit20per base capture; no silent replacement or purge.

Expected previous digest provides CAS: concurrent distinct amendments against the same predecessor yield one successor/one conflict. Manual request IDs beginning auto: are reserved for internal automatic issuance. Request identity is tenant-wide and bound to principal/request/capture/expected previous digest/reason. Identical accepted retries return the same immutable report before evaluating a now-stale CAS, but only after current authority/trust checks. A repointed request registry must fail integrity validation.

## Persistence and automation

Schema8 adds immutable report_snapshots/report_commands, guarded owner tables and a narrow controlled SQL accept function; runtime has no direct table/column mutation. Reader/publisher cannot issue reports. Complete canonical report manifests stay outside the unchanged64KiB event envelope. A bounded event summary commits format/report/principal/base capture/manifest SHA256; report, request binding, event and existing publication work commit atomically. New report-version: IDs/report.snapshot.issued namespace collisions refuse migration rather than adopting old generic events.

Limits:16MiB aggregate stored report manifests preflighted before allocation,2MiB report manifest,20versions/capture,1000reports/tenant,10000global,10initial reports per automated issue tick; existing10000event/16MiB history and publication admission apply. Capacity refuses visibly without dropping accepted data. Pre/post callbacks/current authorization/required trust fail closed and rollback the whole transaction, including amendment selection and publication accounting.

Initial report creation is explicit or bounded automatic issue of oldest unreported captures. The optional schedule worker flag --issue-reports performs capture plus an issue-due tick; retries also find previously captured but unreported work. Manual commands are independently replayable; automatic issue batches advance work rather than replaying an original batch response. Previously issued report IDs/versions remain readable through authorized report history; issuance does not mark it independently anchored. Existing capture-only worker behavior remains the default. Worker exits on failure and needs customer-owned supervision; no runtime service is installed here.

## Access and downloads

New named finance:report scope: human reviewer and explicitly opted-in machine only. Legacy/preparer/auditor/previous machine scopes do not gain issuance. Named finance:view reads; finance:export downloads. Mutations retain live policy and cookie CSRF checks, with tenant/principal solely from server policy. Strict flat JSON rejects duplicate/unknown fields and client time/hash/source overrides.

POST /api/finance/reports accepts request_id,capture_id,expected_previous_sha256,reason. POST /api/finance/reports/issue-due accepts bounded limit and returns compact IDs/digests. GET /api/finance/reports/{id} and GET /api/finance/captures/{id}/reports read. GET /api/finance/reports/{id}/export?format=json|csv downloads a retained historical selected report; pending selected report commitments return409, not protected success. No edit/delete endpoint. Attachment headers, safe CSV formula handling, no-store/nosniff and sanitized errors remain mandatory.

## Independent verification

New auditproof-report-evidence-v1 wraps a complete signed retained event prefix, canonical report manifests bijective with all report events in that prefix, canonical source metadata bijective with all source events, and original bytes only for selected report/ancestor sources. All-source metadata is necessary because existing source event summaries do not commit source type directly. This can expose other same-tenant source metadata; disclose it and refuse oversized proofs. Raw transfer budget16MiB/wire32MiB; parser/depth/count/version limits enforced.

Verifier uses independently expected tenant/report ID, pinned public keyring and minimum checkpoint cycle. It verifies complete prefix/projection correspondence, report ancestry/latest predecessor at issue, base schedule/capture calendar and watermark, latest source selection through each capture watermark, original CSV reparse and deterministic rows/summary/exceptions. Selected report must be included in retained prefix. Exporter-provided keys/floors cannot authorize themselves. Older versions remain historical exports even if later amendments exist. Latest state, live freshness, independent custody, source truth and business approval are not established. Signed machine evidence is JSON; CSV is a derived human view with cohort/version/source/capture/status metadata on every row.

## Acceptance before completion

- Literal complete/empty/missing report calculations; source/period/digest/amount/row corruption refusal; strict wire/CSV safety and all-source/parent omission negatives, including authentically re-signed false data.
- Real PG schema7→8 and namespace collision rollback, role/direct mutation denial, parent/request/projection tamper refusal, retry/conflicting reuse, two-pool CAS, frozen version1 after late import, amendment new-selection/old-bytes unchanged, missing→complete, zero-change amendment, postcheck rollback/publication accounting and fresh-pool reads/retries.
- HTTP role×tenant/strict-body/query/CSRF/current-policy/pending/download behavior, source-built offline CLI recomputation and opt-in worker behavior. No GUI proof is inferred from API tests.
- Focused checks then final gofmt/vet/full serial-package realPG race/build/modules/frontend/tooling checks, independent final-source/test-oracle review, source/evidence/skip records and owned-fixture cleanup. Schedule/report-specific crash injection, deployed TLS/worker, backup restore, quota/load benchmarks, independent custody and full FIN/R1–R6 release remain separate unpassed gates.

Root owns interfaces/shared integration/docs/final checks. Model/evidence author and ledger/SQL author own disjoint new files. Reviewer is read-only and reports before any fixes. No dependency/global install, cloud/customer database change, commit or push is authorized.
