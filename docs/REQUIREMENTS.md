# Functional and non-functional requirements

Prepared 2026-12-01 (Asia/Kolkata) at the owner's request. This is the proposed measurable requirements baseline for the December release, not a passing assessment, SLA or authorization to resume application implementation. Numeric objectives are engineering proposals; sources support the methods, not these project-specific numbers. Licensing remains deferred. Architecture and seven phases remain unchanged.

Scope revision: owner now selected a financial-first system. [FINANCIAL_RELEASE_PLAN.md](FINANCIAL_RELEASE_PLAN.md) defines proposed FIN-01–06, source/date/money/rule/review contracts and an F1 financial workload. Generic FRs below remain infrastructure requirements where applicable; FR-08 generic sample integration is replaced in the December proposal by reliable financial CSV import, not a requirement to build both. Financial reports use explicit business-date/cutoff inputs while receipt-time remains operational history. Numeric targets below are still unmeasured and must be reviewed for the revised scope.

## Requirement terminology and status

Current detailed financial baseline: [FINANCIAL_IMPLEMENTATION_CONTRACT.md](FINANCIAL_IMPLEMENTATION_CONTRACT.md). It excludes taxes/accounting changes, scopes totals to selected invoice cohorts, defines actual report snapshot capture and customer-selected retention, and supplies synthetic expected cases. It supersedes conflicting earlier financial proposals; implementation/measurement statuses remain unverified.

- Functional requirement (FR): what the product must do, including failure-path behaviour.
- Non-functional requirement (NFR): how well it must do it under a stated workload/environment: latency, resources, availability, recovery, usability and maintainability.
- Service-level indicator (SLI): the actual measurement, such as fraction of eligible requests successfully served.
- Service-level objective (SLO): the target for that indicator over a defined window. An SLO is not measured achievement or a contractual SLA.
- SLA: a contractual service commitment, potentially with remedies; none is offered or implied for this self-hosted beta.

Requirements below are PLANNED; all numeric results are NOT MEASURED. Use planned / implemented-unverified / measured-pass / measured-fail / not-run / blocked for traceability. Do not convert a planned check or an AI assertion into measured-pass. Mandatory integrity/security gates cannot be averaged away using an error budget.

## Functional requirements and traceability

| ID | Required behaviour / expected outcome | Acceptance case group | Responsible section / phase |
| --- | --- | --- | --- |
| FR-01 | Authenticate machines and named human operators, derive tenant/scopes on the server and check each operation. No history-edit/delete permission. | C-AUTH; allowed and forbidden matrix, revocation/session/CSRF, tenant isolation | HTTP/access, phase 4 |
| FR-02 | Accept bounded, explicitly versioned events with a stable tenant-scoped ID; server assigns sequence/receipt time/hash context. Treat actor as a source assertion, not authenticated identity. | C-INPUT; malformed/duplicate keys, protected overrides, canonical vectors | API/integrity, phases 1–2/4 |
| FR-03 | Serialize same-tenant writers, validate required history/checkpoint and atomically persist event plus durable publication work. | C-TX/C-CONC; R2/R3 | Ledger/migrations, phase 2 |
| FR-04 | Same tenant/ID/canonical content resolves to the original event; conflicting content is rejected without history change, including concurrent and post-crash retries. | C-IDEM; R1/R4 | Ledger/API, phases 2/4 |
| FR-05 | Create and independently retain verifiable per-head commitments; reconcile durable publication work; expose stored/pending/anchored/unavailable truthfully. | C-PUB; R1/R6, changed head/count, outage and retry | Signer/publisher/vault, phase 3 |
| FR-06 | Verify tenant/schema/key context, history, count/root/head, trust continuity/freshness and retained minimum state; reject covered tampering/rollback. | C-TRUST; R6 | Integrity/verifier, phases 2–4 |
| FR-07 | Export scoped, versioned evidence and verify offline with independently supplied trust. State exact covered scope; do not imply event truth or capture completeness. | C-EXPORT; R6 | Evidence/CLI, phase 4 |
| FR-08 | Demonstrate generic source integration with durable capture, retries, stable IDs and reconciliation using a standalone synthetic sample, without GrantSupport dependency. | C-SOURCE; R1/R4 | Example/client, phase 4 |
| FR-09 | Generate calendar-week, consecutive 30-day and Jan–Dec annual reports over continuous history; fix timezone/window/snapshot inputs; retain issued versions and explicit amendments. | C-REPORT; period/year/leap/DST/late-event/empty-period and catch-up | Reporting, phase 5 |
| FR-10 | Show paginated events, report/evidence downloads, covered verification state and backlog without loading all history in browser memory. | C-UI; browser/accessibility/permission cases | Dashboard, phase 5 |
| FR-11 | Restart/reconcile after failures; produce backups/archives and restore into a clean environment; compare restored history with independent commitments. | C-RECOVERY; R1/R5 | Operations/ledger/vault, phases 3/6 |
| FR-12 | Provide bounded health/diagnostic metrics and reproducible setup, migration, key recovery and release instructions, without external telemetry/secrets in output. | C-OPS; clean setup, privacy-safe errors/metrics and deployment inspection | CLI/operations, phase 6–7 |

Future test files/case IDs must link these groups to actual revision-specific results in MEASUREMENT_PLAN.md and evidence/VALIDATION.md. This table assigns intended ownership; no case group is claimed implemented.

## Proposed non-functional targets

Unless stated otherwise, performance targets use profile B1 in MEASUREMENT_PLAN.md: 2 vCPU/4 GiB reference host, 1 KiB synthetic payload, 10 tenants, up to 1 million existing records. Hosted vault resources/network are additional and measured separately. No implied guarantee for arbitrary customer hardware, dataset or deployment.

| ID | Proposed objective / initial limit | Measurement and acceptance boundary |
| --- | --- | --- |
| NFR-01 Availability | 99.5% over a rolling 30-day window for each reference read and ingest journey | External authenticated probes every minute; separate read/ingest SLIs and anchor SLI. Include dependency failures and maintenance; detailed denominator below. Long-window objective is not provable by December short tests. |
| NFR-02 Commit response | p95 <= 500 ms and p99 <= 2 s at 10 new events/s sustained for 60 min; successful eligible ingestion >=99.5% during that run | Measure client-observed time through committed stored/pending response, not independent anchoring. Count timeouts/rejections/errors, do not report latency alone as a pass. Test uniform and same-tenant contention separately. |
| NFR-03 Browsing | First page of 100 events p95 <= 500 ms; dashboard usable p95 <= 2 s on reference browser/network | Measured while ingesting at B1; indexes/filters and warm/cold state recorded. Browser network <=50 ms RTT and >=10 Mbit/s for the initial reference test, not internet-wide guarantee. |
| NFR-04 Anchoring | >=99% of newly committed events independently retained within 30 s under B1 healthy vault conditions | Measure from commit to confirmed retained receipt, including still-pending events past deadline as failures. Independently observe storage; no mutable DB Boolean as proof. Record network/storage operation counts/costs. |
| NFR-05 Backpressure | Warn at oldest pending age >=30 s; stop new appends if oldest pending >=60 s OR pending count >=1,000 per deployment | Explicit provisional safety limits, not a claim that 1,000 is efficient. Atomic enforcement/defined concurrency behaviour required; bounded retries for existing work continue. Missing/invalid/stale required trust denies writes independently. Actual durable queue needs capacity tests. |
| NFR-06 Memory | Combined Go API/worker/signer RSS <=512 MiB at B1 steady state; PostgreSQL process-memory envelope <=1.5 GiB; no OOM | Measure idle/steady/peak and host/cgroup separately; avoid double-counting shared PostgreSQL memory. Count vault/browser/OS and report/export memory separately. These are targets, not installed limits or promised minimum system requirements. |
| NFR-07 CPU | Average combined API/worker/signer/PostgreSQL CPU <=1 core equivalent at B1 steady ingest/browse; bounded saturation during heavy jobs | Reference host has 2 vCPU; define 100%=one core. Report sustained/peak and interference. Do not count idle time to disguise overload. Export/report/verification runs have separate CPU statistics. |
| NFR-08 Export and verification | Export and independently verify 1 million reference events within 5 min each; each Go command/worker peak RSS <=512 MiB | Measure both stages separately with bounded streaming. Do not include external vault time in a local CLI result; full end-to-end path separately reported. No dropping checks to meet target. |
| NFR-09 Reports | Covered 1-million-event report generated and independently recomputed within 5 min each; healthy eligible jobs start within 5 min of period closure | Scope/input size recorded; incomplete anchoring yields explicit pending/partial scope, never complete success. A full-year fixture tests calendar behavior, not a year of production uptime. |
| NFR-10 Crash durability | Zero loss of acknowledged DB-committed events after tested process/DB restarts when durable storage survives; zero false anchored acknowledgements | R1/R2/R4 with fsync/synchronous_commit/full_page_writes preserved. Not a guarantee against disk loss or administrators destroying unanchored records. Failed client response may conceal successful commit; stable IDs resolve it. |
| NFR-11 Disaster recovery | RTO <=60 min and RPO <=15 min for the reference 1-million-event deployment with independent backups/WAL available | RTO begins on declared failure and includes restore, trust reconciliation and verification before claiming normal operation. RPO measures recoverable event time from actual retained data, not checkpoint count. RPO gap is still disclosed data loss. |
| NFR-12 Usability/setup | Clean documented install <=30 min after supported prerequisites/images are available; core flows keyboard-operable and clearly labelled | Independent tester; installation clock excludes explicitly listed prerequisite downloads/account provisioning, but record their elapsed time separately. Test loading/error/empty states and accessible names/focus. No claim of formal accessibility conformance from a few checks. |
| NFR-13 Security/correctness | All R1–R6 gates pass on candidate scope; no unresolved release-blocking integrity/authentication/authorization/data-loss findings | Independent appsec/crypto review plus meaningful negative tests; known dependency findings triaged/resolved by risk. Numeric availability budgets cannot excuse false proofs or cross-tenant access. |
| NFR-14 Observability/maintainability | Detect dependency failure, persistent publication failure and rejected trust within 60 s via configured local probes/alerts; versioned contracts, pinned builds and documented upgrade/restore | Measure controlled injected faults, emitted redacted diagnostics and local alert detection. No email/third-party notification is configured or authorized by this target. |

Ten events/s is a benchmark goal, not an expected customer average or annual sizing estimate. At continuous 10/s there would be 315,360,000 events in a 365-day year and corresponding per-head receipt work; a one-million-record test does not establish that scale or storage cost. Annual calendar coverage and supported annual volume are separate claims. Full-history-per-append scans are expected to threaten these targets; measure and fix design safely rather than silently lowering the security contract.

## How to describe availability

Use separate SLIs:

1. Read availability = good scheduled authenticated read probes / all scheduled eligible read probes.
2. Ingest availability = good scheduled authenticated ingest probes / all scheduled eligible ingest probes. Good means committed accepted result satisfying its contract within 2 s, not merely TCP/healthz success. Use a synthetic probe tenant and stable unique IDs.
3. Anchor timeliness = events confirmed retained within 30 s / committed events old enough to have reached that deadline. Missing/still-pending receipts count as misses once due. Anchor checks must observe independent storage and trusted signatures.

Deploy outside-process probe infrastructure every 60 s; the system under test cannot certify its own uptime. Expected invalid/unauthorized requests are excluded from customer-request SLIs; wrong rejection of valid requests, ordinary service rate limits under the stated supported load, timeouts, vault-related write denial and maintenance count as failures. Document any future changed denominator before measuring, not after an outage. Planned probes missed due to the service count as failure; missing observer data is unknown and blocks a complete-window claim, not successful uptime. Report observer outages separately.

99.5% means a 0.5% error budget. On a fully observed 30-day minute-probe window that is 216 failed probe slots (3 h 36 min of equivalent probe time), not a guarantee that every outage duration is observed to the second. A single-node deployment has no high-availability failover promise. Report customer-environment outages and product causes separately while retaining the inclusive journey SLI.

The December beta can demonstrate monitoring plus a >=24-hour soak and fault/recovery drills. That is a finite test result, not a measured rolling-30-day or annual uptime achievement. Availability can fail safely: write denial caused by required trust protection is correct security behavior but still reduces write availability. Never bypass verification to improve the SLI.

## Claim language

Say: "Proposed objective: 99.5% read/ingest availability over rolling 30 days on the stated deployment. Observed: X good probes out of Y eligible scheduled probes over Z hours; observer coverage and causes disclosed."

Say: "On revision R and profile B1, observed p95 X, p99 Y, success fraction Z and peak memory M." If a stage was not run, say NOT RUN. Do not say "enterprise uptime", "zero data loss under all failures", "handles a year's events" or "SLA guaranteed" without the scope and actual evidence.

Sources checked 2026-12-01: [Google SRE objectives](https://sre.google/sre-book/service-level-objectives/), [implementing SLOs](https://sre.google/workbook/implementing-slos/), [PostgreSQL durability](https://www.postgresql.org/docs/18/runtime-config-wal.html), [backup/WAL recovery](https://www.postgresql.org/docs/18/continuous-archiving.html). See [implementation contract](IMPLEMENTATION_CONTRACT.md) and [measurement plan](MEASUREMENT_PLAN.md). Targets can be revised with documented owner review and engineering evidence; never retroactively relabel a failed target as a pass.
