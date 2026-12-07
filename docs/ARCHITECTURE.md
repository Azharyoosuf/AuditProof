# Auditproof architecture and module boundaries

Design snapshot: 2026-12-01 (Asia/Kolkata). Proposed architecture for phase review, not a description of a finished implementation. Go application with modular internals, PostgreSQL 18 persistent state, bundled HTML/CSS/JavaScript dashboard, separately privileged signing/publication and an offline verifier. No GrantSupport, LLM, vendor telemetry or licensing-service runtime dependency. Rust, Redis, Kubernetes and a separate Node frontend server are outside the initial scope.

Product clarification after baseline: [PRODUCT_SCOPE.md](PRODUCT_SCOPE.md) distinguishes generic evidence integrity from domain audit/reconciliation modules. Financial matching/document ingestion is not implemented by this architecture merely because event data can contain amounts. Such modules should depend on the core through application interfaces, with explicit schemas/rules/tests and separately reviewed scope; keep finance rules out of generic cryptography.

Latest owner direction is financial-first. [FINANCIAL_RELEASE_PLAN.md](FINANCIAL_RELEASE_PLAN.md) adds the proposed financial workspace, secure CSV imports, exact monetary normalization, deterministic reconciliation, exception review and financial evidence/report UI. The reusable integrity core and modular/hexagonal boundaries stay intact. Multi-domain product scope and broad developer-integration work are deferred; adding finance does not imply an accounting/assurance system already exists.

## Architecture style recommendation

**A modular monolith core with layered, ports-and-adapters internals, selective asynchronous processing and isolated security components.** This is a precise combination of concerns, not a claim that all architecture styles are equivalent. It is the recommended target for owner review, not a finished architecture already enforced by the draft.

| Dimension | Recommended style | Auditproof meaning |
| --- | --- | --- |
| Main application structure | Modular monolith | One repository/release family and cohesive Go application modules for access, ingestion, verification, reports and UI. Do not split every module into an independently deployed service. |
| Logical responsibilities | Layered | Presentation/transport → application use cases → domain/integrity; infrastructure adapters implement required storage/external interfaces. These logical layers differ from the nine delivery-plan layers. |
| Dependency direction | Pragmatic hexagonal / ports and adapters | HTTP and CLI are input adapters; PostgreSQL, vault and time/scheduling boundaries use small explicit interfaces. Integrity rules do not import HTTP, database drivers or storage SDKs. Adapters depend on contracts; domain/application rules do not depend on concrete adapters. Avoid an interface or wrapper for every trivial function. |
| Background workflows | Selective asynchronous/event-driven processing | Durable PostgreSQL jobs/outbox drive publication and report work. Request-time authentication/transaction checks stay synchronous. No Kafka/RabbitMQ/event-bus dependency is implied. Report schedules can enqueue durable jobs without being a general event-stream architecture. |
| Deployment/security | Modular core plus isolated processes/trust boundaries | API, signer, publication worker and offline verifier may be modes of the same Go executable/release, with separate credentials/processes where needed. Independent vault/accepted-state administration must survive database-host compromise. This is a small hybrid deployment, not a pure single-process monolith. |
| Distributed systems | Only necessary external handoff | PostgreSQL and independent vault publication have separate failure/commit boundaries. Handle retries, duplicates, outages and reconciliation explicitly; no blockchain consensus, distributed transaction promise or multi-region coordination in the initial scope. |

"Selective" describes where asynchronous processing/interfaces are useful; it is not a separate formally specified architecture style. "Hybrid" describes the combination above; it does not permit arbitrary complexity. Storing an audit log does not mean the whole application uses event sourcing: mutable jobs/access configuration are not reconstructed from a universal business-event stream. Separate read/export views do not require a full CQRS platform or second read database.

### Why this choice

The core can share PostgreSQL transactions and in-process interfaces, reducing deployment, serialization and network-authentication work. Interfaces keep cryptographic policy independently testable and the vault replaceable through a narrow adapter. Only actual privilege/trust boundaries justify separate runtime components. Fault isolation is achieved through bounded workers/pools, least privilege and security separation, not by adding services indiscriminately.

Full microservices would add inter-service authentication, versioned network contracts, distributed tracing, deployments and failure modes without an established independent-scaling or team-ownership requirement. A pure single-process deployment giving the HTTP process signer keys would violate our agreed boundary. Neither alternative is the preferred initial design. No CPU/RAM advantage is claimed without measurement.

Consider extracting a service later only when measurements or operating requirements demonstrate independent scaling, stronger isolation, a separate release/team boundary or an adapter lifecycle that cannot reasonably share deployment. Keep contracts/versioning explicit so extraction remains possible; do not build speculative distribution in advance.

Architecture acceptance checks: no HTTP/pgx/cloud dependency in the reusable integrity package; no direct SQL/signing-key access from UI/handlers; one service policy reused by transports; atomic database append/publication handoff; contract tests for adapters plus real PostgreSQL/retention tests; explicit process credentials and independent trust deployment. Existing concrete model dependencies may need bounded extraction to meet the chosen contracts; diagram labels alone do not establish hexagonal compliance.

References consulted 2026-12-01: [architecture styles](https://learn.microsoft.com/en-us/azure/architecture/guide/architecture-styles/), [logical layering within a monolith](https://learn.microsoft.com/en-us/dotnet/architecture/modern-web-apps-azure/common-web-application-architectures), [hexagonal architecture](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/hexagonal-architecture.html), [event-driven architecture](https://learn.microsoft.com/en-us/azure/architecture/guide/architecture-styles/event-driven). These support the patterns and trade-offs; the combined choice is a project recommendation, not universal superiority.

## Component/data-flow view

```mermaid
flowchart LR
    Source[Customer application / synthetic sample] --> Capture[Source durable outbox]
    Capture --> API[Authenticated Go API]
    Browser[HTML CSS JavaScript dashboard] --> API
    API --> Service[Application service and authorization]
    Service --> Engine[Reusable integrity library]
    Service --> DB[(PostgreSQL: events and durable work)]
    DB --> Worker[Publication worker]
    Worker --> Signer[Separate signer and policy]
    DB --> Signer
    Signer --> Engine
    Worker --> Vault[Independent customer evidence vault]
    Signer --> Worker
    Vault --> Monitor[Verifier with independent trust state]
    DB --> Monitor
    Service --> Export[Versioned evidence export]
    Vault --> CLI[Offline Go verifier]
    Export --> CLI
    Trust[Independently supplied keys and accepted state] --> Monitor
    Trust --> CLI
    DB --> Reports[Bounded report worker]
    Vault --> Reports
    Reports --> Artifacts[Immutable report manifests and artifacts]
    Artifacts --> Service
```

Arrows describe data dependencies, not permission to deploy network services. Worker commands can use the same Go executable with distinct credentials and process boundaries. A modular application is sufficient; do not create a microservice per logical box. Reports/monitoring may share supervised worker infrastructure where that does not collapse key/trust separation or unboundedly couple failures.

## Sections and responsibilities

| Section | Responsibility | Boundary / current source |
| --- | --- | --- |
| Integrity engine | Canonical event commitments, hash links, Merkle calculations/proofs, signatures, checkpoint/epoch validation | Root Go package; no HTTP, database, credentials or UI dependencies. Preserve accepted v2 outputs. Receipt/schema changes require explicit versioning/review. |
| Application service | Coordinate authorized use cases and transactional storage/verification contracts | Proposed service layer; logic currently partly in internal/httpapi/server.go. Thin handlers must not independently implement crypto or SQL. Extract only as needed, not a broad rewrite. |
| PostgreSQL repository | Store ordered events, idempotency identity and durable jobs; transaction/lock semantics and migrations | internal/ledger and migrations. Current code lacks durable publication/report jobs. Do not call the draft a complete transactional outbox. |
| HTTP/auth boundary | Machine credentials, named human sessions, per-operation scopes, validation, errors, paging, event/report status | internal/httpapi. Current reader/writer token model is a baseline needing identity/role evolution, not approved individual attribution. |
| Signer | Validate history/context against trusted commitments and sign authorized receipts/checkpoints | Existing CLI checkpoint command/evidence code are starting points. API cannot read private key. Define authenticated, bounded signing requests/IPC and allowed schema/context before adding a separate signer endpoint. Never provide arbitrary-byte signing. |
| Publisher/vault adapter | Durable delivery, immutable object identity, retention verification, receipt-per-head tracking and reconciliation | Proposed narrow interface with dev filesystem and one tested production retention backend. Current internal/evidence directory publisher is local only. |
| Independent verification | Verify DB/export/report evidence using separately supplied trust and minimum accepted state | internal/evidence, root primitives and CLI; independent monitoring/state custody need completion. Must not trust only an API green flag or DB anchored Boolean. |
| Reporting | Fixed calendar windows, snapshot selection, immutable versions/manifests, reliable schedule/catch-up and bounded generation | Planned internal reporting/jobs components. Existing epoch.go is not a report engine or scheduler. |
| Dashboard | Present paginated data, integrity/delivery state, report downloads and verification results | Existing web/public assets embedded by web/assets.go. No browser database credentials, signer keys, third-party scripts or unbounded yearly data loads. |
| Deployment/operations | Configuration validation, separated roles, health/metrics, TLS, archives, restore, migrations and packaging | cmd/auditproof, scripts, Dockerfile, compose.yaml, future operational runbooks. Current Compose is a local baseline, not independent immutable custody. |

New package/table names and exact interface signatures are to be fixed in the relevant contract before implementation; boxes are responsibilities rather than a requirement to scatter files. Preserve existing working boundaries and review unavoidable dependency changes.

## Storage and trust boundaries

PostgreSQL is the sole mutable operational database. Protected vault objects and recoverable archives are deliberately separate evidence/backup storage, not a second writable source of application truth or a runtime fallback database.

| State | Ownership and rules |
| --- | --- |
| Event history | Immutable logical records per tenant with contiguous ordering; server-controlled tenant/sequence/receipt context; canonical bytes bound by hashes. Corrections append references, never overwrite. |
| Publication tasks | Durable transactional handoff with stable IDs, bounded retries/leases and explicit attempts/results. Queue metadata is mutable bookkeeping, never cryptographic proof. Exactly which roles may update it must be separately granted. |
| Receipt/checkpoint evidence | Signed, versioned, retained under an independent customer administrative boundary; pinned key/schema/tenant context and protected latest-accepted state. Each head is accounted for. |
| Report jobs/manifests | Durable schedule/attempt metadata; immutable finalized report identities, snapshot/watermark/checkpoint references, correction lineage and recomputable counts. |
| Access/configuration | Customer-provisioned named/machine identities, tenant/scopes, secret hashes, revocation/session policy and explicit calendar settings. Never place raw credentials/keys in evidence or logs. |
| Archives/backups | Retain enough actual event/configuration/key-recovery material for documented recovery; encrypt and test restoration independently of receipts. No single hidden file advertised as an undeletable vault. |

Separate runtime API, migration owner, publication worker, signer, verifier and storage-administration privileges. A signer can read history but need not update event/job tables; the publication worker can update narrowly scoped job state without receiving the private signing key. Existing direct table INSERT permissions need a reviewed decision on a controlled append function before claiming exclusive append-path enforcement. Stolen application credentials can exercise their permitted operations; PostgreSQL superuser and host-administrator limits remain explicit.

## Main flows and invariants

### Ingest

Authenticate tenant/source and scope; validate/canonicalize the event and stable ID; obtain the required trusted checkpoint; acquire the transaction/tenant lock; verify history/checkpoint within that transaction; reject conflicting reuse; atomically insert event plus durable publication task; commit. Return explicit stored/pending status under the recommended asynchronous contract, never anchored before external retention. Identical retries identify the same event and do not create conflicting jobs. Exact response schema and strict-wait behavior remain part of the API contract.

### Publish and reconcile

Worker claims bounded work; signer verifies the exact prefix/head and trusted predecessor under its policy; signed receipt is published with immutable identity and verified retention; reconciliation observes the actual retained receipt before reporting anchored. Crashes between steps are retried idempotently. DB/vault operations are not globally atomic. Per-head catch-up requires retained prefixes/receipts rather than merely signing the latest head. Vault failure yields pending/explicit errors; configured lag/backlog limits stop new intake. Missing/invalid/stale required trust state fails closed.

### Read, report and export

Authorize each request. Ordinary browsing uses indexed pagination, not a full-history scan on every refresh. Integrity status states what scope was checked, when, with which independently retained commitment, and what is pending/unavailable. Report jobs freeze window/timezone/selection/version and evidence inputs, generate bounded output, and publish immutable manifests. Offline verification checks signatures, trusted context/minimum state and committed content before recomputing the report scope; inclusion proofs alone cannot establish filtered completeness.

Calendar year is Jan–Dec; calendar weeks and consecutive 30-day windows are independent views over continuous history. Recommended timezone/week/report-time defaults remain explicit installation settings. No annual reset or silent mutation of issued reports.

### Recover

Resume jobs after process/database restart; resolve lost responses through stable IDs; restore into a clean isolated environment; recover keys via the customer process; compare restored history with independent commitments and detect rollback. A backup predating retained evidence is not silently labelled current. State actual recovery/data-loss measurements and unanchored exposure. Compact receipts cannot reconstruct missing events.

## Failure isolation and efficiency

Slow reporting must not consume all ingest connections/workers. Use bounded queues, pools, request sizes/timeouts, cancellation and job concurrency. Stop unsafe writes without falsely claiming all read/report functions are healthy; preserve safe independent operations. Start with indexed queries and streaming exports, measure CPU/memory/backlog on named workloads and review incremental authenticated processing before removing costly full-history scans. No arbitrary caches or Rust rewrite to hide correctness/performance problems.

## Contracts to finish before dependent code

Prepared baseline for these contracts: [implementation contract](IMPLEMENTATION_CONTRACT.md), [FR/NFR requirements](REQUIREMENTS.md) and [measurement plan](MEASUREMENT_PLAN.md). They specify proposed behaviour, reference workload, numeric objectives and evidence recording. Neither targets nor schemas requiring vectors are claimed validated; actual vault retention/credentials remain customer-environment configuration.

1. Versioned event/receipt/export/report fields, canonical bytes, signing context and compatibility policy.
2. Permission/identity matrix, rotation/revocation and secure operator provisioning.
3. Transaction/outbox/idempotency semantics and controlled append permission decision.
4. Actual vault test backend, retention, independent custody, bootstrap/minimum-state/key recovery and signing-request policy.
5. Stored-versus-anchored response/failure policy, lag/backlog caps, workload and recovery targets.
6. Calendar configuration, receipt-versus-source time, report snapshot/finalization/correction rules.

These are bounded Phase 1 specifications, not an invitation to redesign settled scope. No new cloud resources or irreversible retention settings are authorized here. See [phases](PHASE_PLAN.md), [engineering standard](ENGINEERING_STANDARD.md), [current decisions](DECISIONS_AND_OPEN_ITEMS.md) and [mandatory acceptance gates](RELIABILITY_ACCEPTANCE.md).
