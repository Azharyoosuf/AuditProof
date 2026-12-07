# Governing layer-by-layer build plan

Decision date: 2026-11-30 (Asia/Kolkata). Owner approved this implementation order and an annual customer-hosted licensing model. This approves the planning method, not implementation, installation, service startup or release readiness. The detailed Layer 0 contract still requires owner review before coding resumes.

Latest owner-finalized reporting/vault direction, December 28 target and exact remaining choices are consolidated in [DECISIONS_AND_OPEN_ITEMS.md](DECISIONS_AND_OPEN_ITEMS.md). It governs those additions; technical acceptance gates remain unpassed. Reporting and vault work belong to the existing layers, not an independently authorized implementation phase.

## Product and commercial boundary

Latest owner instruction supersedes licensing work below: defer commercial license design/enforcement and terms until after evaluation. They are not Layer 0 or release gates for December. Preserve customer data independence; source-license/provenance checks for publication still apply. See [recommended implementation defaults](IMPLEMENTATION_DEFAULTS.md). Historical licensing proposals below are retained as future work, not current scope.

The customer operates Auditproof and its PostgreSQL database in its own environment, connecting existing applications through the service API. The owner charges an annual license fee with yearly renewal. There is no vendor access to customer audit data, database credentials, signing keys or infrastructure. License sales do not grant remote support access.

No mandatory runtime telemetry, activation call, usage reporting or vendor data upload. License delivery and renewal may be manual initially. Recommended implementation, pending Layer 0 approval: an offline signed license verified with a bundled public key. Its private issuance key stays with the vendor, separate from every customer checkpoint-signing key. The customer receives no vendor private key. Local license enforcement on a customer-controlled machine is not tamper-proof DRM and must never be marketed as such.

Still to decide: price, entitlement unit (for example installation or organization), renewal delivery, expiry/grace behavior, updates/support included, redistribution terms and public-source licensing compatibility. Do not silently replace existing source-license rights. A public repository alone defines neither commercial entitlement nor redistribution rights.

Recommended safety requirement, pending agreement: expiry must never delete history or prevent evidence export/offline verification. Define continued read access, ingestion and upgrade behavior explicitly before implementing enforcement. Licensing state must remain separate from integrity verification; expired entitlement does not make historical evidence cryptographically invalid.

## Ordered layers and gates

Use [PHASE_PLAN.md](PHASE_PLAN.md) to group these layers into seven delivery phases and [ARCHITECTURE.md](ARCHITECTURE.md) for responsibilities/interfaces and current-versus-planned components. Phases are a schedule; layers are architectural dependencies. Neither a proposed date nor a diagram passes an acceptance gate.

Apply the owner's [engineering standard](ENGINEERING_STANDARD.md) within each layer: requirements, analysis/design, failure anticipation, test design, implementation, verification/validation and documented evidence. Documentation continues throughout; material changes retain requirement-to-implementation-to-verification traceability.

Mandatory owner requirement added 2026-12-01: the integrated release must demonstrate all six gates in [RELIABILITY_ACCEPTANCE.md](RELIABILITY_ACCEPTANCE.md): crash recovery, transactional correctness, concurrency safety, idempotency, backup integrity and independent security verification. Evidence must identify the tested revision and independent review; none is assumed passed from existing code or earlier package tests.

| Layer | Owned deliverable | Required acceptance evidence |
| --- | --- | --- |
| 0 — Contract | First workflow, event/capture schema, threat model, permissions, licensing, encryption/key ownership, checkpoint custody and failure policy | Owner-reviewed decisions, acceptance matrix, draft-code inventory and one approved environment; resolve blocking unknowns before coding |
| 1 — Integrity library | Canonical commitments, hash chains, Merkle proofs and checkpoint verification; preserve compatible existing outputs | Golden vectors and independent/negative checks for changed semantic fields, tenant/sequence/ID binding, malformed proofs/signatures and inconsistent checkpoints |
| 2 — PostgreSQL storage | PostgreSQL 18 schema/migrations, separated roles, transactions, serialization and idempotency | Real DB permission denials, rollback/retry/conflict cases and concurrent appends with no inconsistent history; privileged tamper tests remain distinct from runtime permission tests |
| 3 — Checkpoint custody | Separate signing component, independently retained checkpoints, pinned trust, continuity/freshness and key lifecycle | Anchored changes detected; rollback/fork/replay/stale/missing-anchor and signer-outage cases; documented unanchored window and recovery |
| 4 — Application API | Scoped server credentials, human sessions, authorization, validation, pagination and versioned API/export contracts | Cross-role/tenant denials, revocation, CSRF/session cases, injection and resource-limit tests; no client override of protected chain context |
| 5 — Reliable integration | One real application adapter/example, durable source capture, retries and reconciliation | Delivery survives agreed outages; duplicate/conflicting IDs handled; capture gaps and backlog visible; no claim of exactly-once business capture |
| 6 — Evidence and CLI | Versioned evidence packages and offline verification using independent trusted inputs | Separate-machine verification without trusting a running server; altered/truncated/malformed packages fail; export scope and committed/anchored coverage explicit |
| 7 — Dashboard | Search, details, corrections, export and honest integrity states | Real API/browser/accessibility flows; malicious event content handled safely; distinguish stored, anchored, failed and unavailable; no browser DB/writer secrets |
| 8 — Deployment and release | Clean setup, supported versions, backups/restore, monitoring, upgrades and release evidence | Independent install and restore drills, workload limits, dependency/security checks, resolved release-blocking findings and reproducible runnable release |

Added scope mapping: Layer 0 fixes report/calendar, receipt and expiry contracts; Layers 1–3 implement compatible receipt verification and protected custody; Layers 4–5 expose honest ingest state and durable publication/capture; Layer 6 verifies reports and evidence manifests; Layer 7 displays/downloads weekly, 30-day and Jan–Dec annual reports; Layer 8 validates scheduler catch-up, annual fixtures, archive/key recovery and performance. Per-head vault receipts and reports are not present merely because monthly epoch primitives exist.

Every layer is currently unaccepted under this plan. Existing files and earlier package passes are inputs to review, not automatic acceptance. No layer is marked complete merely because code exists.

Build a minimal vertical slice through layers 1–6 first: one workflow, one source, one tenant, one event, a real database commit, an independent checkpoint and an offline verified export. The API at that stage may be minimal but must enforce its agreed security contract. Layer 7 polish follows that evidence path. Broader product claims wait for the complete release gate.

## Security across every layer

Use docs/APPLICATION_SECURITY_PLAN.md as the detailed verification matrix. Layering organizes dependencies; it does not itself prove security. Each layer must address applicable application, database, cryptographic, privacy, availability and operational controls as it is built.

- Application: authentication, role/tenant authorization, credential revocation, sessions/CSRF, injection/XSS, strict request parsing, rate/resource limits and safe errors.
- Database: non-owner runtime roles, append-only permissions, protected migrations, transactions/concurrency, network isolation, TLS where applicable and encrypted storage/backups under customer-owned keys.
- Cryptography: hashing provides integrity, signatures authenticate commitments, and encryption protects confidentiality. None substitutes for the others. Specify canonical bytes and trust before code; use reviewed standard implementations, never custom cryptographic algorithms.
- Encryption: decide TLS termination and certificate checks, database/storage and backup encryption, whether selected payload fields need application-level authenticated encryption, and exactly which ciphertext/metadata is committed. Resolve search/export implications before adding field encryption.
- Keys: independent vendor-license, customer-checkpoint and encryption keys; least-privilege access, rotation, retention, compromise response and tested recovery. Losing encryption keys can make retained data unreadable; encryption does not protect data from a runtime already authorized to decrypt it.
- Privacy: minimize data before ingestion, keep secrets out of audit records/logs, and settle retention/deletion requirements without silently rewriting committed history.
- Operations: bounded delivery/retry queues, disk/backlog/anchor-lag monitoring, failure policies, restore tests and dependency/release maintenance. No external telemetry or third-party runtime scripts.

The orchestrator maintains requirement ownership and acceptance evidence. Implementers supply relevant tests; an independent application-security or crypto reviewer assesses the corresponding boundary. A layer cannot pass with unresolved release-blocking integrity, authentication, authorization or data-loss issues. Risk acceptance and requirement exceptions require explicit owner decisions; do not hide them behind a passing scanner.

## Change and parallel-work rules

1. Before implementation, name the current layer, prerequisites, task scope, owned files, reviewer and acceptance checks.
2. Advance only when prerequisite gates pass. Parallel agents may work on bounded tasks within accepted contracts, not invent conflicting schemas or bypass earlier gates.
3. Record observed results, failures, skipped checks and remaining risks in the evidence pack. Do not fabricate tests, models or completion.
4. Any change to layer order, trust boundaries, licensing policy, dependencies or release scope needs a documented reason and owner review before dependent work.
5. Preserve the existing draft until inventoried. No random rewrites or deletions to make the plan look complete.
6. All commits remain local when authorized. Agents never push or use remote APIs to publish branch changes.

Keep one Go service with bundled frontend, PostgreSQL 18, a distinct signing trust boundary, offline verifier and one application integration. Defer hosted billing/signup, multiple databases, broad SDK/plugin distribution, MCP and multi-region infrastructure until core acceptance and actual customer demand justify them.
