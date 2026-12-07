# Transferable design points: separate projects

2026-11-30. Owner clarified that Auditproof has no required connection to GrantSupport. GrantSupport is reference material, not Auditproof's first integration or a required dependency. Share selected engineering ideas; do not merge projects, databases, identity realms or event formats by assumption. No GrantSupport edits are authorized by this document.

Evidence basis: static review of GrantSupport bundle release-beta5 commit 2c54411 and the Auditproof planning conversation. Source-visible implementation is not execution evidence; beta5 tests were not run. Auditproof proposals below are not completed features.

## Existing GrantSupport foundations worth adapting

| Foundation visible in reviewed bundle | Transfer/adaptation boundary |
| --- | --- |
| Transaction-bound audit writes for grant creation and successful login | Use atomic business-change/audit capture where possible; external delivery still needs durable handoff, not a two-system transaction assumption. |
| Tenant-scoped ordered chains and PostgreSQL transaction locking | Adapt cross-process serialization and context binding to Auditproof's own schema and role contract. |
| Length-prefixed v2 event commitments binding event identity/context | Preserve canonical bytes and protocol compatibility; GrantSupport and Auditproof timestamp/event encodings are not interchangeable. |
| Embedded checkpoint capture and verification against a retained head | Extend independent custody/lifecycle; do not claim checkpoint support was absent in GrantSupport. |
| Fail-closed revocation-store errors, strict JWT checks, proxy trust and strict environment validation | Reuse principles and negative-case designs; keep GrantSupport JWT/delegation functionality in its own product. Auditproof need not acquire that subsystem. |

## Auditproof plans that can inform either project

1. Independently retained signed commitments binding chain identity, count/sequence and head/root; independently protected latest-accepted state for rollback detection.
2. A protected evidence vault with separate signer/publisher/verifier identities, actual write-once retention, encryption/key recovery and honest administrator limits. Hidden files alone do not provide this.
3. Durable publication/capture queues, stable IDs, retry-safe delivery, backlog reconciliation and explicit stored/pending/anchored status. Never imply unanchored records already have independent protection.
4. Continuous history with calendar-week, consecutive 30-day and Jan–Dec annual reports; fixed timezone/boundaries, source-versus-receipt time rules, immutable report versions and late-arrival visibility.
5. Portable evidence and an offline verifier with trusted keys/checkpoints. Membership proofs alone do not establish filtered-report completeness; independently recalculate summaries from verified scope.
6. Separate named human permissions from machine credentials, authorize each operation and keep key/admin powers outside the API process. No vendor access to audit data.
7. Recoverable compressed/encrypted full archives separate from compact commitments. Commitments help detect disagreement; only retained data supports reconstruction.
8. Bounded streaming, indexed pagination, controlled workers and measured resource use. Retain verification guarantees while improving repeated whole-history work; no language rewrite or cache as a substitute for correctness.
9. Layer acceptance gates and truthful evidence: unit/property/DB/browser/authorization tests, tamper/rollback cases, outage/crash injection, key recovery and real restore drills.

These are portable requirements to evaluate separately for each product, not automatic approval to add every feature to GrantSupport or change Auditproof's frozen release scope.

## Reviewed GrantSupport issues to address before stronger claims there

- Revalidate grant eligibility/expiry at consumption under coordinated login/revocation state transitions; reviewed stale-read interleaving could issue a session after revocation. Reproduce with a concurrency test before asserting a verified fix.
- Replace separate read-plus-write token-version bumps with a truly atomic increment/transition contract. Monotonic floors alone do not eliminate coalesced concurrent revocations.
- Replace or explicitly bound crash-loss exposure of in-memory deferred audit writes for successful revocation/logout/termination. Durable capture must not make revocation unsafe or falsely atomic across stores.
- Isolate embedded-engine signing/trust contexts where separate security domains share a process; choose recipient/audience policy explicitly.
- Document revocation-state retention/recovery, including Redis key loss, and require hosts to enforce live revocation and domain permissions.
- Correct integration options/examples and Compose profile instructions; rerun beta5-specific build/security/integration checks. Earlier public-branch CI does not validate the bundle.

Recommended sequence for applying ideas elsewhere: fix lifecycle correctness and durable capture, then independent custody/verification, then reports/UI/performance. Preserve project-specific schemas and trust assumptions; review licensing/provenance before sharing source. This is a handoff checklist, not a new implementation task.
