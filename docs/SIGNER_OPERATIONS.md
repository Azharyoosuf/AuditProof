# Operator trust and signer reference

Implemented for Phase3.1/3.2 on2026-12-02; [contract](PHASE3_TRUST_SIGNER_CONTRACT.md). This is an isolated one-shot signer and local fsync/CAS reference, not a completed vault or publication service. Existing `auditproof serve/checkpoint/init` and Compose remain legacy/draft until3.4 adopts the new trust path. Do not claim the API currently enforces the new accepted-state/keyring contract.

## Separation and build

`make signer-build` produces `bin/auditproof-signer`; no HTTP or socket listener. `Dockerfile.signer` is a separate blueprint, user10001, containing only the signer executable and empty state directories. The API image uses65532. Private key/journal directories are0700; private files0600 or0400. Mount only public policy/evidence into the API, never the signer key. Restrict database networking and run signer under a separate customer identity; container names, filenames and a same-UID local process are not isolation.

The dedicated image was not built/pulled in this increment. A cross-compiled Linux signer was actually run in the approved cached fixture as10001; it matched the independent signed-genesis vector. The same command as65532 could not read its private fixture and failed with sanitized output. This tests those filesystem identities, not a deployed API mount layout or protection from host/container administrators. Keep keys/customer files outside source/build context; Dockerignore also excludes known runtime/secret paths and signer COPY is narrowed to Go build inputs.

## Provisioning preconditions

Provision cluster owner/app/reader group roles with a separate migration administrator. Initial cluster-wide group bootstrap must be serialized: PostgreSQL advisory migration locks are database-scoped, while roles are cluster-wide. An overlapping first initialization may safely fail/roll back and require retry. Runtime writer/process concurrency tests do not prove concurrent cluster provisioning. Never rewrite001–003 or delete history to get past setup.

Signer database login must inherit only auditproof_reader, have no unsafe admin flags, history/finance mutations or SECURITY DEFINER function execution, and no app membership. NewReader verifies the original resolved connection username as well as current/session identity, refusing administrator credentials masked through SET ROLE or SESSION AUTHORIZATION. Use the login directly; do not downscope privileged credentials with startup options. Credentials span tenant rows; this is not database RLS isolation from a compromised signer.

One-shot input is a ReadOnly RepeatableRead snapshot, capped at10000 events/16MiB semantic text and30s command context. Oversize input fails, never truncates. This is the currently verified reference envelope, not the million-event throughput/RSS target; streaming/incremental support and resource measurements remain later work.

## Key lifecycle and policy

Keyring format `auditproof-keyring-v1` binds tenant/domain and at most16 ordered public-key epochs. Key IDs and public fingerprints cannot be reused or historical entries dropped. Retired/revoked receipt cutoffs are fixed; checkpoint-only keys may have an empty receipt range. The complete previous keyring is committed in accepted state, enabling policy continuity checks. The active key issues new checkpoints; a retired/revoked old issuer cannot establish live state. Historical verification remains possible within the accepted state and immutable mapping/cutoffs.

Creation/import: operator explicitly invokes keygen or supplies canonical rawURL private64 plus optional LF. Loader checks regular file/no symlinks, secure mode, seed/public-half consistency and exact pinned public key. Existing names never overwrite. A partial generation error reports that a private output may already exist; inspect it securely, do not blindly rerun or delete existing key material. This task generated keys only inside disposable synthetic tests, never operator live keys.

Planned rotation: retain public history, finish pending operations, create/review the new externally pinned keyring, close the old active receipt range at the accepted receipt count and activate the next key at count+1. Public policy fingerprint changes require explicit operator authorization; no artifact/browser selects a key. Idle rotation issues a fresh checkpoint under the new key without inventing an event receipt. Repeated idle rotation/revocation works even when the intermediate key issued no receipts.

Emergency revocation before CAS: the new independently pinned policy quarantines the old pending result under its original immutable policy identity; no deletion or fallback to the revoked policy. A new-policy result may advance only if current still equals the independently expected old digest. If a prior result already advanced state, stop and reconcile against independent evidence; never force the pointer backwards. Actual independent recovery authority/custody is3.3/3.5, not a local-file guarantee.

Loss/recovery: restore the correct private key from customer-controlled protected backup and verify it against the pinned public key; without the private key new signatures cannot be produced. Historical verification needs public keys, not private keys. Do not auto-generate replacement keys or bootstrap an existing nonempty history. Retain old public mappings/artifacts; archival/deletion decisions are not automated. More than16 epochs requires a reviewed versioned extension, not silently dropping history.

## Operator command sequence

These commands are examples, not authorization to create live keys/start services. Paths should be canonical physical paths outside the source/build tree, with existing private parent directories. Local adapter rejects symlink path components (including common symlinked temp aliases).

```sh
# Explicit operator action only; no overwrite.
auditproof-signer keygen --private-key /secure/signer/private.key --public-key /secure/operator/public.key
```

Construct/review canonical public keyring with EncodeKeyring and independently retain its SHA256. The program never discovers policy from a receipt. Obtain the deterministic genesis receipt first, retain its digest through a trusted channel, then bootstrap only an empty database:

```sh
auditproof-signer genesis --tenant tenant-id --keyring /public/keyring.json --policy-sha PINNED_POLICY_SHA --private-key /secure/signer/private.key
# Supply AUDITPROOF_SIGNER_DATABASE_URL securely to this process only.
auditproof-signer bootstrap --tenant tenant-id --keyring /public/keyring.json --policy-sha PINNED_POLICY_SHA --private-key /secure/signer/private.key --state-dir /secure/signer/journal --genesis-sha PINNED_GENESIS_SHA --issued-at STABLE_UTC_MICROSECOND_TIMESTAMP
```

The signer returns state/digest, but local persistence alone is not independently accepted custody. Preserve/reconcile that digest through the later protected trust adapter; never derive authority solely from a mutable current pointer. Sign one next event receipt or an idle checkpoint:

```sh
auditproof-signer sign --tenant tenant-id --keyring /public/keyring.json --policy-sha PINNED_POLICY_SHA --private-key /secure/signer/private.key --state-dir /secure/signer/journal --expected-state-sha INDEPENDENTLY_EXPECTED_STATE_SHA --issued-at STABLE_UTC_MICROSECOND_TIMESTAMP
```

Use the same timestamp/expected-state/policy for an ambiguous retry. Private key and DSN are never JSON request fields. Flags contain paths/pins, not secret key bytes. Default max-age60s/future-skew5s, explicit positive policy required. The command rechecks actual clock after I/O and after CAS; do not treat a process-start freshness decision as current.

## Trust and crash semantics

Accepted state format `auditproof-accepted-state-v1` commits checkpoint bytes/digest/fingerprint, receipt cursor/head/digest/fingerprint and exact keyring. Checkpoint cycle sequence is distinct from event/receipt count. Signed Merkle root/count/head must match the verified prefix. Full supplied history is verified; receipts cannot skip a head. Same-cycle altered bytes fork; lower state rolls back; idle fresh cycles are allowed.

The journal uses immutable `state-SHA.json` and `result-PREVIOUS-POLICY.json` objects plus an atomically replaced current pointer. Cross-process flock is context-cancellable; object writes/fsync precede no-clobber publication, directory fsync and pointer CAS. Same request returns identical signature/time/key bytes. A result published before pointer update recovers after restart even if its checkpoint is now stale: historical verification completes exact CAS and returns `live:false`, never refreshes that result. A subsequent fresh operation is required for live trust. Local filesystem syscalls themselves cannot be cancelled by Go context; power-loss/host-destruction claims require later drills.

Output always says `locally_signed_pending_custody`, even when `live:true`. Live means the local observation passes configured signature/history/freshness checks now; it does not mean independently retained, source-true or capture-complete. Required live state fails closed when stale, malformed, missing or inconsistent. Errors are sanitized; API/queue/status adoption and true protected retention remain3.3/3.4. Compression/encryption/backup storage are not implemented by compact signed commitments.

See [execution evidence](evidence/phase3/2026-12-02/trust-signer/README.md) for actual commands, failures, retests, supported adapters and remaining release gates.
