# Recommended defaults for the December release

2026-11-30 (Asia/Kolkata). Owner explicitly deferred licensing and prioritized a working evaluated release by December 29. Licensing implementation/terms are not release gates. Evaluation on December 29/30 is owner-reported, not independently confirmed. Application implementation remains paused during planning. The defaults below are recommendations answering the owner's questions, not fabricated approval or measured performance.

## Access and first integration

- Separate machine ingestion identities from named human operator identities. Tenant and scopes derive from server policy, never editable browser fields. Deny by default and authorize every read/write/export/admin operation.
- Propose ingestion-only machine credentials, human viewer, human auditor/exporter, and operator/admin permissions. Administration does not grant permission to rewrite history. Separate DB migration, signer, vault publisher and verifier credentials.
- For the beta, use individually provisioned high-entropy operator credentials exchanged for short-lived secure browser sessions, with identity attribution, revocation and no public signup. Do not retain the current shared reader/writer login as if it identified individual people. Existing customer OIDC/SSO is a follow-up integration, not a new identity platform required for this deadline. Provisioning credentials still requires secure customer distribution.
- Owner correction: GrantSupport is separate reference material, not the first integration, dependency or target application for Auditproof. Use a small standalone sample application with synthetic business events to validate the generic HTTP integration; any real first customer/source remains to be selected independently.
- Source capture requires a durable outbox or equivalent transaction-bound record, stable event IDs, retries and reconciliation. No unaudited network-only callbacks advertised as complete capture. See TRANSFERABLE_DESIGN_POINTS.md for concepts that can inform either project without coupling them. GrantSupport modifications remain outside current authorization.

## Reporting defaults

- Annual report: January 1 through next January 1, end exclusive; continuous history never resets.
- Recommend Monday-to-Monday calendar weeks and customer-selected IANA timezone, explicitly selected at setup; UTC is the suggested default. Do not silently infer a customer's timezone from an operator browser.
- Recommend consecutive 30-local-calendar-day periods from a fixed configured reporting start (default installation date at local midnight), continuing across year boundaries. This differs from calendar months and fixed 720-hour intervals.
- Base default inclusion on Auditproof server receipt time. Keep source-reported action time separate when needed. Late delivery enters the receipt-time period and carries its original source time; it does not silently mutate issued reports. Occurrence-time reports need explicit separate rules.
- Generate after each period closes, bind each report to fixed evidence/checkpoint inputs, expose pending coverage, and finalize only the scope actually verifiable. No arbitrary fixed wait interval advertised as proof that all source events arrived.
- Durable retry-safe jobs catch up after downtime and create explicit empty-period reports. Provide dashboard downloads plus machine-readable signed manifests/evidence; CSV must protect spreadsheet interpretation of untrusted cells. Amendments get new IDs/versions. PDF and email delivery are optional later work, not automatic external writes.

## Ingestion acknowledgements

Recommend asynchronous anchoring with explicit status rather than holding every caller for external storage latency:

1. Authenticate and validate; atomically persist the event and publication work under the transaction/locking/integrity contract.
2. Return HTTP 202 with event ID, stored/pending-anchor state and authenticated status URL only after successful database commit. Failure/ambiguous timeout is handled by retrying the same event ID, not generating duplicates.
3. A separately authorized signer/publisher creates and durably retains each head receipt, validates retention and receipt identity, then makes anchored status discoverable. Every head is accounted for; worker catch-up must retain access to required prefixes, not sign only the newest head and claim individual receipts exist.
4. An unavailable vault never produces anchored success. Retry with bounded workers/backoff, alert on lag, and stop additional ingestion at configured age/backlog/integrity limits. Unavailable database or missing/invalid required trust state fails closed under the existing security invariant.
5. Status/verification checks must be tied to independently verifiable receipts, not a mutable database Boolean alone. Critical workflows can wait/poll for anchored state; a dedicated bounded wait option is secondary and must not weaken idempotency.

Asynchronous acceptance means a DB administrator can still destroy unanchored records/publication work. It preserves low coupling/latency, not immediate protection. If owner instead requires every successful ingestion acknowledgement to mean independently anchored, choose synchronous anchoring and accept its latency/availability consequences. This policy choice still needs explicit agreement.

## Vault deployment

Recommend one production adapter for customer-controlled object storage with tested write-once retention. A concrete reference option is Amazon S3 Object Lock in compliance mode, subject to customer approval, retention/privacy requirements and an actual test account. No account, bucket, charge, cloud dependency or retention lock is created by this recommendation.

Use a separate customer-controlled account/administrative boundary from the database host, private access, TLS, customer-controlled encryption, version-specific retained objects and separately held signing keys. Publisher can add new receipts but cannot delete/overwrite retained versions or change retention policy. Verifier pins trusted keys and maintains independently protected latest accepted state; object versioning alone does not prevent rollback presentation. Define trusted bootstrap and tested recovery.

Keep a filesystem adapter for local synthetic development and a runnable demonstration, conspicuously labelled as lacking host-administrator independence. A separate on-premises retention-capable appliance is a deployment alternative, not something a generic file cannot-change flag supplies. Do not implement several backends before one real retention/rollback test passes. Per-head objects have request/capacity costs; measure them. Avoid deploying a new full storage cluster or secrets-manager platform solely for the demo.

## Language and resource use

Recommend Go only for backend, signer, scheduler and offline CLI. Reuse standard-library crypto and bounded Go interfaces. Do not add Rust/FFI/WASM or duplicate integrity implementations before profiling demonstrates a need. Rust is an option for a later measured bottleneck, not an automatic RAM/CPU improvement for the whole system.

For frontend, preserve the existing embedded HTML/CSS/small JavaScript modules in web/public, served by Go. No mandatory Node runtime, separate frontend server, framework migration or browser-side full-history verification. Go is the backend language; the browser still uses HTML/CSS/JavaScript. A small frontend can still have poor performance if it loads unbounded data, so enforce paging and cancellation.

Resource priorities: indexed server-side search; bounded visible rows; no accumulation of a whole year's events in browser memory; no repeated full-history verification on dashboard refresh; streamed exports/reports; bounded worker queues and DB pools; idle-aware polling; batch compression; no extra distributed cache until measured need. Reduce the current per-append whole-history scanning cost through a reviewed authenticated incremental design if required by workload, retaining independently checked commitments and scheduled full checks. Do not bypass verification to meet a benchmark.

Measure service and PostgreSQL memory, CPU per ingest/verify/report, browser heap, queue/anchor lag and throughput under named workloads. Include separate signer/storage costs. Go's memory limit controls Go runtime behavior, not total system memory or an absolute process RSS cap. Do not promise a universal RAM floor before profiling or arbitrarily starve PostgreSQL.

## References checked for this planning task

- [OWASP authorization](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html).
- [Transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html).
- [HTTP 202 semantics](https://www.rfc-editor.org/rfc/rfc9110.html#name-202-accepted).
- [Object Lock](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html).
- [Go embedded assets](https://pkg.go.dev/embed), [diagnostics](https://go.dev/doc/diagnostics), [garbage collector guidance](https://go.dev/doc/gc-guide).

These sources support mechanisms, not universal superiority or benchmarks for Auditproof. Defaults do not authorize product implementation, installs, source-project edits or external account changes. Source-license/provenance suitability for publication still requires review even though commercial licensing is deferred.
