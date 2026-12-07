Latest Phase3.1/3.2 status2026-12-02: canonical accepted-state/keyring with fingerprint/history continuity, fresh idle checkpoints and standalone signer/local CAS journal now pass scoped realPG/process/race checks and independent internal review. [Evidence](evidence/phase3/2026-12-02/trust-signer/README.md), [operator boundaries](SIGNER_OPERATIONS.md). NewReader refuses original/current/session identity masking and accepted-write authority. Existing root/event/checkpoint/receipt bytes unchanged. This is a local reference, not independent custody; legacy serve/checkpoint/Compose do not adopt it until3.4. Vault retention, durable publisher/API status, deployed key mounts and full release acceptance remain open. Earlier unfinished3.1/3.2 statements below are historical, not current status.

Latest Phase2 completion, 2026-12-02: immutable financial source/run/review records now share the atomic event/publication transaction. Checked finance reads/acceptance bind canonical manifests, projections, dependencies and retry resources to verified events, including omitted/relocated review detection; generic ingestion reserves internal finance events, and runtime startup rejects accepted-table/column mutation grants. RealPG/process/race checks and independent internal source review pass within the [completion evidence](evidence/phase2/2026-12-02/completion/README.md). No CSV truth/reconciliation computation, financial human-auth workflow, independent custody or concurrent privileged-DBA prevention follows. This status supersedes unfinished financial-storage/process statements below; their earlier evidence remains historical. Signing/publication completion and release gates remain open.

# Security model and boundaries

Latest Phase 2.3 status, 2026-12-02: events, immutable publication tasks, pending work and global admission count now commit atomically through a restricted SQL function; [real DB evidence](evidence/phase2/2026-12-02/atomic-append/README.md). Runtime direct event INSERT is revoked/refused. Worker signing/completion, independent retention and financial transactions remain incomplete; pending work accumulates to the cap until a publisher is implemented. [Migration restrictions](DATABASE_MIGRATIONS.md) refuse unsupported legacy adoption/populated upgrades without changing their history. This supersedes draft-only/outbox-missing status below for the tested handoff only; no release acceptance follows.

> Draft implementation/design document. Phase 1 now compiles and passes executed baseline checks, including a separately approved real PostgreSQL fixture; application-security/recovery validation remains incomplete. Statements below describe intended controls or draft code, not a validated release. See [Phase 1 baseline](PHASE1_BASELINE.md), [application security plan](APPLICATION_SECURITY_PLAN.md) and [validation register](evidence/VALIDATION.md). Later-phase feature implementation has not begun.

Latest direction and limits: [reporting/vault contract](DECISIONS_AND_OPEN_ITEMS.md) and [Phase 1 contract review](PHASE1_CONTRACT_DECISIONS.md). Per-head independent vault receipts, protected retention, durable publication and immutable reports are planned requirements, not implemented guarantees. Tables headed implemented control describe draft source intent. Phase 2.2 now has passing real-DB regressions for isolated AppendChecked callbacks, rejection/retry behavior, lock-wait cancellation and timestamp roundtrip; [evidence](evidence/phase2/2026-12-02/checked-append/README.md). Publication/financial transactions and broader security/recovery gates still block release claims.

Financial planning addendum: [FINANCIAL_IMPLEMENTATION_CONTRACT.md](FINANCIAL_IMPLEMENTATION_CONTRACT.md) defines the planned named preparer/reviewer/auditor roles, tenant-scoped original imports/deduplication, attributed versioned financial payloads and independent report evidence. These supersede the old reader/writer-only target for finance but are not implemented by the draft credentials/session code described below. It excludes tax calculations and accounting writeback. Internal agent design review is not runtime validation or external certification.

Auditproof is a self-hosted PostgreSQL 18 audit-integrity tool. Its security claims are conditional on the deployment's trust boundaries; no independent external security certification has been obtained.

## Threats and protection

| Threat | Implemented control | Remaining boundary |
| --- | --- | --- |
| API client edits/deletes past events | No mutation endpoints; API derives tenant from credentials | Authorized clients may append false claims |
| Runtime DB credentials mutate history | SELECT plus restricted accepted-write EXECUTE; direct event INSERT/owner/superuser/mutation credentials refused; immutable event/task guards | Stolen service credentials can still call accepted-write functions with false assertions; SQL is not source authentication or independent signature verification |
| Concurrent writers fork a tenant chain | Cross-process transaction advisory lock and unique tenant/sequence | All trusted writers must use the store contract |
| Stored fields or ordering changed | Versioned hash schema commits every semantic field, ID and sequence | Internally consistent rewrites need an external anchor to expose them |
| DB administrator rewrites committed history | Independent Ed25519 checkpoint head/root/count checked before append/sign/export | Administrator can destroy data; backups and external commitments are still needed |
| Database rolled back | Latest independently stored checkpoint requires its committed prefix | Deletion/rewrite of records after the last checkpoint cannot be established from that checkpoint |
| Older signed checkpoint replay | Service reads highest sequence in trusted checkpoint directory and enforces freshness; CLI accepts trusted minimum sequence | Rolling back the checkpoint directory itself defeats this unless protected externally |
| Stolen signing key or compromised signer | Signing key separate from API process; signer first validates prior commitment | Attacker controlling signer + checkpoint authority can forge future accepted commitments |
| Browser CSRF/XSS | HttpOnly SameSite=Strict cookie, CSRF token, exact origin/host checks, CSP, safe DOM rendering | No protection against compromised host/browser or stolen API credential |

## Committed bytes

The root primitive remains v2: SHA-256 of uint32 big-endian length-prefixed domain, previous hash and ordered strings. The standalone event schema domain is `auditproof-events-v1:<tenant>`; fields are tenant, decimal sequence, ID, actor, action, resource, UTC microsecond timestamp and deterministic JSON data bytes. IDs and all semantic fields enter the hash. JSON objects reject duplicate keys and excessive nesting, sort object keys, and preserve number lexical representation (`1` differs from `1.0`). This is a documented Go event encoding, not an RFC 8785 claim. Original canonical text is stored in PostgreSQL text; jsonb must not rewrite committed bytes.

## Append and signing flow

1. Authenticate tenant and writer role. Ignore no unknown fields: reject them.
2. Read the current external checkpoint, then enter the database transaction and tenant lock.
3. Read and validate the entire tenant chain and that checkpoint against the same transaction snapshot used by append.
4. Controlled append rechecks predecessor, gates global pending capacity and atomically inserts the event, publication task, pending work and accounting increment; then commit. Identical retries return the original event without new work, including at capacity; conflicting content fails. Backpressure returns retryable503. Commit does not mean a signed receipt has been retained.
5. A separate reader-only signer process validates the prior checkpoint and full current history, then publishes an immutable, atomically visible checkpoint file. New files never replace an existing sequence.

API appends acknowledge a database commit, not independent publication. The dashboard reports the number of unanchored records. Checkpoint-backed export includes only the committed prefix. Historical offline verification does not assert that an export is the latest state; the verifier must retain a trusted minimum checkpoint sequence separately when recency matters.

## Authentication and deployment

This first release is an operator-managed self-hosted tool. Operators provision high-entropy reader/writer tokens. Only SHA-256 token hashes are used by the API auth policy. Initialization also saves original tokens in a private operator credentials file; distribute securely, then remove or protect that file outside the API mount. There is no public signup, password database, SSO, billing or customer administration. Reader/writer are service roles, not independently audited human identities: the actor field is caller-supplied.

Browser sessions expire after eight hours and are held in bounded process memory. Restart invalidates sessions; API credentials remain valid until the operator changes policy/restarts. Login throttling is process-local and uses the socket peer, not untrusted forwarded headers. Deploy behind TLS and an independently configured ingress rate limiter for internet access. Exact HTTPS public origin is mandatory outside loopback; proxy headers never decide trust. No CORS wildcard is offered.

PostgreSQL credentials are trusted service secrets and can read all tenants. HTTP credentials scope tenant authorization; this release does not claim database RLS isolation against a compromised API process. The signer is also a trusted service. Use separate host/account/object storage for checkpoint replication and backups in production; Docker read-only volumes alone are not protection from host administrators. This filesystem publisher is a local deployment adapter, not certified WORM storage or an independently witnessed transparency log.

## Limitations and release gates

- No exactly-once capture guarantee: instrument the source transaction or use a transactional outbox in the integrating application.
- No proof of event truth, capture completeness, legal compliance or trusted wall-clock time.
- Full verification and append scan history; large-volume production use needs measured limits and an incremental authenticated index.
- Key rotation/revocation workflow, external witness/object-lock adapter, distributed session/rate limiting and automated restore drills remain production-hardening work.
- Availability failures and invalid/missing/stale anchors deny appends/signing/exports; read views expose the failure instead of claiming integrity.
- Base cryptography uses standard-library primitives. Protocol integration still requires independent review before security-critical production reliance.

## Phase3.3 local adapter boundary — 2026-12-03

The [AWS vault contract](PHASE3_VAULT_CONTRACT.md) adds a separate operator client for conditional COMPLIANCE/SSE-KMS uploads and exact-version readback with independently expected SHA. Actual SDK loopback tests exercise protocol behavior; they do not prove real AWS policy enforcement or independent administration. The [template/runbook](VAULT_AWS_SETUP.md) is unexecuted. No real account/profile/credentials/upload were accessed. Canonical retained commitments do not authenticate signatures, establish newest state or restore source data. Durable worker/API adoption remains Phase3.4; required custody still blocks release acceptance. KMS loss, account closure, independently managed trust and owner-selected retention remain explicit assumptions/limits.

## Later Phase3.3 live AWS increment — 2026-12-03

The earlier local-only boundary above is historical. Owner-approved dedicated Sydney S3/KMS/IAM fixture now passes actual publisher/verifier preflight, one two-day synthetic COMPLIANCE publication/exact-version readback, retry/conflict, recorded denial cohort and separate AWSCLI readback. Final inventory is one original version/no markers; [results/failures/limits](evidence/phase3/2026-12-03/aws-live/README.md). Raw-header KMS pin behavior and native-denial causation were not independently established by the tested error codes. Four test roles, bucket/key/stack remain; expiry2026-12-05T07:50:38Z is not automatic cleanup. Same account/operator does not prove independent administration/custody/recovery or full3.3/release acceptance. API/worker adoption remains3.4; no production source/SQL/root format changed.

## Phase3.4 retained worker/API adoption — 2026-12-04

The explicit retained-config path now uses verified external accepted manifests/pinned policy, not DB completion flags. New schema4 publisher capabilities are separate from API/reader credentials (including individual EXECUTE misgrants). Tenant fences, bounded Release, idempotent accounting and idle-CAS/new-event reconciliation pass realPG tests. API refreshes freshness/history checks inside AppendChecked, refuses absent/invalid retained trust without legacy fallback and exposes independent_custody_verified:false. Protected current-pointer administration remains an assumption; the pinned genesis file alone is not an ancestry/latest-state proof. Provider observation floors commit only after policy/history validation and are process-local.

[Operations](PUBLICATION_OPERATIONS.md) and [evidence](evidence/phase3/2026-12-04/publication/README.md) state the bounded10000/16MiB history and8MiB encoded-export limits. Offline signatures do not prove current storage retention, authentic version locators, latest state or source truth. Legacy mode is labelled separately; legacy Compose is not new-mode installation. Same-account custody, actual deployed credential/key mounts, publisher-executable/AWS integration, browser, backup/restore, load and external security/release acceptance remain unproven or later gates. No v2/signature/history-schema1–3/module version changes.
