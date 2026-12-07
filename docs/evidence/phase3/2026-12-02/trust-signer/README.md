# Phase 3.1 and 3.2 completion — 2026-12-02

Owner authorized completing3.1/3.2 and separately approved one cached-image PostgreSQL18 fixture through retests. [Contract](../../../../PHASE3_TRUST_SIGNER_CONTRACT.md) preceded implementation; [operations/limits](../../../../SIGNER_OPERATIONS.md). Both pass within this local-reference contract. This is not independent custody, queue/API adoption, image deployment or complete Phase3/release acceptance.

## Ownership and independent review

Root authored contract/integration, restricted reader/snapshot, standalone command and real-process PG tests, build/operations/evidence and final checks. finance_persistence authored truststate, cross-key transition and independent vectors/tests. finance_manifest_models authored secure key files and local CAS/journal/tests. finance_security_design_review independently reviewed contracts/source/tests read-only; it ran no tests/services/keys/provisioning. Final review found no remaining source blocker within scope. Exact model/effort/token telemetry unavailable; roles are not model metadata. Integrity-review skill used; no external certification.

Review corrections: embed old keyring rather than claiming continuity from SHA alone; recover stale frozen results without timestamp refresh; empty ranges for checkpoint-only key revocation; policy-scoped journal identity/quarantine; production clock refresh; bounded direct decoding; original/current/session DB identity; directory modes and narrow Docker inputs/runtime exclusions. Tests cover each material boundary.

## Outcome and actual results

3.1 implements canonical complete accepted state/keyring, checkpoint/receipt/digest/fingerprint coupling, explicit external pins, full-prefix validation, monotonic checkpoint cycles and idle freshness. Historical recovery is distinct from live trust. Historical mappings/cutoffs remain immutable; authentic forks/rollback/inconsistent commitments fail.

3.2 implements operator-only auditproof-signer, secure pinned key loading/no-clobber generation, rotation/retirement/revocation/recovery rules, immutable result reservation before local CAS, cross-process locks and interrupted retry recovery. It uses restricted readonly PG credentials and has no HTTP service. New-policy quarantine preserves old unaccepted artifacts; already advanced state never rolls back. Local state is not WORM or independent trust authority.

[Authoritative results](results.json), [final commands/results](final-check-results.json), [source hashes](source-hashes.json), [protected formats](protected-hashes.json), [binary hashes](binary-hashes.json), [independent vectors](independent-vector-reproduction.json), [actual UID process check](process-isolation.json), [narrow COPY compilation](narrow-build-inputs.json).

CachedGo1.26.0 fetchingoff + realPostgreSQL18.6: final focusedDB, fullrace -p1, build/vet/modverify, six Node helpers and ten tooling tests/manualfinish-check exit0. Only standalone TestSignerCommandWorker/TestAppendProcessWorker intentionally skip; their parents actually run processes. No absent-DB skip. Package serialization isolates role-changing fixture packages; internal multiwriter/CAS/process concurrency remains enabled.

The actual standalone binary tested genesis pin/bootstrap, exactly one next-event receipt, exact retries afterCAS, interrupted reservation recovery beforeCAS, stale retries returning livefalse without changed bytes, fresh catchup/idle checkpoints, planned rotation, repeated idle key revocation and emergency policy quarantine. Already advanced old state rejects forced rewind. Wrong private keys fail; history/task/work/count remain unchanged. Read-only tests refuse writer/direct write-function grants and admin credentials masked by SET ROLE/SESSION AUTHORIZATION; bounded snapshots reject rather than truncate.

Pure tests cover authentic wrong root/count/head/context, policy/fingerprint changes, stale/future state, missing/truncated/self-consistently rewritten history and strict encodings. Signer tests cover secure modes/symlinks/seed-public mismatch, partial creation/no overwrite, real child-process locking/cancellation/CAS and policy-context conflicts. Agent-reported focused signer coverage78.9%, not whole-product coverage. Root final fullrace logs determine acceptance.

Root independently reproduced eight frozen keyring/checkpoint/state/frame/metadata files using Python stdlib/OpenSSL with the public RFC8032 TEST1 synthetic seed, exactly matching bytes. No production Go helper generated expectations. Temporary DER/key files removed; no live operator keys.

Actual Linux/arm64 static signer as UID10001 in the same approved fixture produced the independent literal genesis digest. UID65532 could not use that private fixture and returned sanitized error. This tests specified process/filesystem separation, not deployed API mounts or host-admin resistance. Dedicated Dockerfile uses10001, directories0700 and narrowed Go copies; COPY completeness compiled but image was not built/pulled. Local bin/auditproof-signer built via make signer-build is ignored, not published.

## Failures and retests preserved

- Signer agent reported an initial synthetic0400-file rewrite failure in its test helper, corrected by chmodding its own fixture; no raw agent failure log was saved. Later focused runs pass.
- First realPG run: ledger passes, signer migration fails because two packages race creation of shared cluster roles across databases. Initial group provisioning must be serialized; no001 rewrite or silent role takeover.
- Second focused DB passes; un-serialized fullsuite has a signer child-command failure. Shared cluster-role changes are an identified fixture-interference risk, but the precise failing interleaving was not captured. Final -p1 suite passes; Makefile/AGENTS encode that fixture constraint without disabling internal concurrency.
- Earlier passing runs before final reader/session hardening are retained under before-* names. Final authoritative logs end in -final.txt. Original harness summary is harness-results.json and still contains its earlier failure status; results.json combines final success with observed cleanup. No failure erased/relabelled.
- An inline evidence-writing helper initially had a syntax error before any writes. Corrected artifact creation succeeded; this was not a product/test failure.

One approved cached container through retests, no imagepull/globalPGinstall. Temporary fixture-only test admin credentials enabled serialized rechecks without extracting the original harness secret; roles removed after each run. Final container removal exit0/absenceverified/preexistingIDs preserved. Approval consumed. No project commit/push, external publication, cloud-retention change or long-running signer/API service.

## Limits and next gates

Every output remains locally_signed_pending_custody even if live:true. That field means local signature/history/freshness checks pass now, not independently retained/source-true/capture-complete. Protect expected policy/state digests independently. Default freshness60s/skew5s; historical receipt age alone never expires it. Darwin/Linux local fsync/locks cannot prove host power-loss recovery or defend against the host/signer administrator. Context cannot interrupt filesystem syscalls already in progress.

Snapshots cap10000events/16MiB, keyring16epochs: bounded reference limits, not million-event/CPU/RSS/SLO support. Those targets remain open. Legacy serve/checkpoint/Compose do not use the new state path until3.4. Jobs still accumulate to1000; the signer does not complete queue jobs.3.3 requires selected customer-owned independent retention,3.4 durable publisher/API/status adoption,3.5 integrated outage/recovery; backup/browser/load/external security/release gates remain later work.
