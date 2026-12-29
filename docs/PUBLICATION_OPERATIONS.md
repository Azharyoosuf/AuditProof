# Retained publication operations (Phase3.4)

2026-12-04. This path adds durable publication and explicit retained-trust API mode. The legacy Compose/checkpoint example is not a retained-mode installer. Deployment hardening, image/mount proof and complete recovery/release acceptance remain later gates. [Contract](PHASE3_PUBLICATION_CONTRACT.md), [deferred security checks](DEFERRED_SECURITY_VALIDATION.md).

## Identities and trust inputs

Use separate PostgreSQL logins granted exactly one of auditproof_app, auditproof_reader or auditproof_publisher. For the current application, apply checksummed migrations through009 with a separate administrator using `auditproof migrate`; migration004 originally introduced this publication protocol. Never replay001 over an upgraded schema. API/reader startup rejects queue function EXECUTE even if granted directly; publisher startup rejects app/reader/owner, role masking, privileged inheritance and direct table writes. Existing signed/history encodings are unchanged. See [getting started](GETTING_STARTED.md) for ordered fresh setup and separate MFA administration.

Keep these responsibilities separate:

| Process | Inputs/capability | Excluded |
| --- | --- | --- |
| Signer | Reader DB URL, pinned public keyring/state, signer-only private key, signing journal | API credentials, queue writes, vault administration |
| Publisher | Publisher DB URL, read-only public signer result journal, protected accepted journal, scoped publisher/verifier AWS profiles | Private signing key, event append, direct queue/accounting DML |
| API | App DB URL, credential hashes, read-only protected accepted journal/public keyring, verifier AWS credentials only | Signing key, publisher DB/AWS credentials, writable trust journal |
| Offline verifier | Export, independently trusted public keyring/digest/minimum cycle | DB/cloud/signing credentials |

Files/directories must retain their required ownership and modes. Both local journals require real0700directories and reject symlink components; public immutable files remain0600. A read-only mount does not grant another UID read permission. Match reader UID/mapped ownership to the public journal while withholding private-key mounts, or provide a separately reviewed transfer/mount arrangement. Existing Docker/Compose defaults do not establish this new deployment. Do not loosen private-key permissions or run an API with host-admin privileges to bypass access failures. Same-account/operator development is not independent custody.

## Operator configuration

Store the retained configuration outside Git, for example `.local/runtime-trust.json`. It has format `auditproof-runtime-trust-v1` and a `tenants` array (1–32 distinct tenants). Each entry contains:

```json
{
  "tenant_id": "OWNER_TENANT",
  "journal_dir": "/OWNER/PROTECTED/accepted-journal",
  "genesis_state_sha256": "INDEPENDENT_INITIAL_STATE_SHA256",
  "policy_path": "/OWNER/PUBLIC/keyring.json",
  "policy_sha256": "INDEPENDENT_KEYRING_SHA256",
  "minimum_retention": "OWNER_SELECTED_FUTURE_UTC_WHOLE_SECOND",
  "max_age_seconds": 60,
  "future_skew_seconds": 5,
  "vault": {
    "region": "OWNER_REGION",
    "owner_account": "OWNER_ACCOUNT",
    "bucket": "OWNER_BUCKET",
    "prefix": "OWNER_PREFIX",
    "kms_key_arn": "OWNER_FULL_KMS_KEY_ARN",
    "publisher_role": "OWNER_PUBLISHER_ROLE_NAME",
    "verifier_role": "OWNER_VERIFIER_ROLE_NAME",
    "profile": "OWNER_VERIFIER_PROFILE",
    "tenant_id": "OWNER_TENANT"
  }
}
```

This is the entry shape, not a runnable config; replace placeholders and wrap it in `{ "format": "auditproof-runtime-trust-v1", "tenants": [ ... ] }`. Durations above are examples, not mandates. Max age1..86400s, future skew0..300s; use policy appropriate to the customer. Provide a real configured absolute retention date, never a licensing-derived default. Future date/retention policy and existing artifact protection must satisfy the S3 adapter. An immutable object already retained for a shorter interval cannot silently be overwritten to extend it; owner administration/new custody policy must be reviewed separately. Expiry never purges records automatically.

Initial full-state SHA, public-policy SHA and genesis-receipt SHA must come from independent operator pinning, not an untrusted export/DB/latest-S3 listing. The protected current pointer selects later accepted state. Merely retaining a genesis file does not prove ancestry or protect the latest pointer from its host administrator. Protect restart floors/pointers independently; process-local observed floors alone do not survive a host rollback. Public source artifacts and operator profiles never contain signing private keys; owner-controlled credential_process commands are trusted executable configuration, not browser inputs.

## Explicit command order

Build locally with `make build signer-build vault-build publisher-build`. None of the examples below was executed against a live AWS account for3.4; AWS writes/provisioning need their own scoped authorization. Use real owner-selected paths/profiles/retention, not placeholders. All environment URLs are provisioned privately; never paste passwords into logs or Git.

1. Apply current migrations through009 using the separate migration administrator. Provision the three restricted service DB logins outside the application and the separate MFA operator if enabling required-mode MFA. Populate API named credentials and public policy; bootstrap the separate signer as described in [getting started](GETTING_STARTED.md) and [signer operations](SIGNER_OPERATIONS.md). Do this on empty history before the API can accept the first event. Signer stdout wraps state/receipt in a JSON envelope. Extract the canonical fields with `prepare-trust-inputs state` and `receipt`; do not pass the whole envelope or newline-terminated/pretty-printed JSON to the publisher. These files do not establish custody.
2. Set AUDITPROOF_PUBLISHER_DATABASE_URL privately and retain/verify the independently pinned genesis before enabling API intake:

```sh
bin/auditproof-publisher bootstrap --config /OWNER/PRIVATE/runtime-trust.json \
  --tenant OWNER_TENANT --publisher-profile OWNER_PUBLISHER_PROFILE \
  --state /OWNER/PUBLIC/canonical-genesis-state.json \
  --receipt /OWNER/PUBLIC/canonical-genesis-receipt.json \
  --genesis-sha INDEPENDENT_GENESIS_RECEIPT_SHA256 --confirm-retained-writes
```

Bootstrap requires empty history, exact independent state/policy/genesis pins and successful retained readback of keyring/receipt/state before protected pointer initialization. It never signs, invents timestamps/retention or rewinds an advanced journal.

3. Set AUDITPROOF_DATABASE_URL privately and start the API explicitly in retained mode:

```sh
bin/auditproof serve --config /OWNER/API/auth-config \
  --retained-config /OWNER/API/runtime-trust.json \
  --origin https://OWNER_HOST --addr 127.0.0.1:8080
```

Only verifier credentials and read-only public journals belong in this process. Retained mode does not load the legacy public.key/checkpoint directory and never falls back to it on trust failure. Legacy serve without this option remains labelled legacy_checkpoint/local_reference_not_independent. Healthz checks DB liveness, not custody or readiness to append.

4. Have the separate signer create its next frozen result with the exact expected previous-state SHA/policy/issued-at. Run a bounded publisher pass:

```sh
bin/auditproof-publisher run-once --config /OWNER/PUBLISHER/runtime-trust.json \
  --tenant OWNER_TENANT --publisher-profile OWNER_PUBLISHER_PROFILE \
  --signer-journal /OWNER/READ_ONLY/public-signer-journal --confirm-retained-writes
```

`run` uses the same flags and optionally `--poll 5s` (1s–1min). RunOnce is bounded5min; default lease10min, DB transition calls30s, release cleanup3s. Pending signatures/competing leases are polled; other failures terminate the command with a static sanitized error. Use an operator-managed supervisor with bounded restart backoff for service/credential outages; a pending row survives termination and retry uses the same immutable result. Do not regenerate a timestamp/signature to hide a failed attempt. Supervision/deployed restart behavior was not proven by unit tests. No server automatically starts the signer or obtains its key.

## Recovery and truthful status

The order is claim → load frozen result → retain/readback → protected CAS → fenced SQL acknowledgment. There is no atomic transaction across PostgreSQL, filesystem and S3. A crash after CAS but before SQL commit leaves the pointer ahead. The next worker validates/reuses that exact result/version references and acknowledges once. If an event arrives after a failed idle acknowledgment, explicit IdleRecovery advances only the checkpoint floor and leaves that event pending for the following pass. Failed/pending work releases only its current lease; crashes rely on expiry. SQL completed flags are reconciliation/accounting metadata, not trust authority.

A historically valid frozen result may be retained even when its checkpoint is stale. API writes remain blocked until a subsequent independently signed fresh observation passes policy. Worker never refreshes the timestamp itself. Retain signer reservations and accepted objects; do not delete them to bypass a conflict. Idle key rotation/revocation follows the existing pinned policy/continuity contract.

Status exposes trust_mode, checkpoint_status, custody_status, independent_custody_verified:false and unanchored_count. A database commit acknowledges intake; it is not signed/retained/independently anchored. `retained` means exact stored references/content and live signed history policy were verified. An invalid or unavailable required provider never reports verification valid. Full-chain snapshots are bounded10000events/16MiB semantic text; retained intake refuses a new record that would exceed those signing bounds while preserving existing-ID retry checks. This is a prototype workload cap, not a demonstrated production capacity or annual record target.

Retained exports are bounded by8MiB **encoded JSON**, shared with HTTP/offline verification. JSON escaping can make a semantically smaller snapshot exceed this bound: export fails explicitly with export_snapshot_limit rather than truncating or returning an unverifiable file. The export contains only the retained prefix, full accepted envelope/public policy and version references. No source truth/capture completeness/latest-state or independent-administration claim follows.

```sh
bin/auditproof verify-retained --bundle /OWNER/PRIVATE/export.json \
  --tenant OWNER_TENANT --keyring /OWNER/TRUSTED/keyring.json \
  --policy-sha INDEPENDENT_KEYRING_SHA256 --min-sequence TRUSTED_MINIMUM_CYCLE
```

This is historical/offline verification of signed content. It does not contact S3, prove current storage retention/availability, or authenticate a version locator without separately trusted reference pins and online readback. A verifier must independently maintain its minimum/latest-state pins when recency matters. Legacy verify remains for old bundle format only. Do not trust a bundle's own keyring as policy.

## Verification limits

See [Phase3.4 evidence](evidence/phase3/2026-12-04/publication/README.md). Real PostgreSQL tests exercise separate roles/processes, leases/recovery/accounting, signer public journal, protected accepted journal, worker and HTTP paths. Integration custody is a test-only transport; actual SDK S3/STS behavior has separate TLS tests and earlier same-account AWS evidence. The publisher executable was built and its CLI validation/help tested; no full publisher-executable/AWS deployment or image/mount test is claimed. These limits and deferred independent custody remain explicit;3.5/phase6 add broader integrated recovery and release checks.
