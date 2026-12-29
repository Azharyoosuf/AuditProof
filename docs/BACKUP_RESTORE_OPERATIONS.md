# Logical backup and restore verification

Phase6.3 supplies a guarded local demonstration and repeat procedure. [Contract](PHASE6_BACKUP_CONTRACT.md), [actual results](evidence/phase6/2026-12-14/backup-restore/README.md) and [mandatory reliability gates](RELIABILITY_ACCEPTANCE.md) define acceptance. New services, restore targets, customer data access and destructive tests need their applicable authorization. The harness does not provision a customer backup service.

## Assets needed for recovery

| Asset | Why it matters | Required handling |
| --- | --- | --- |
| PostgreSQL data and schema | Original imports, normalized rows, event chain, finance runs/reviews/approvals, reports, command registries and publication work | Consistent backup, protected provenance, verified restore and exact state comparison. A compact checkpoint cannot reconstruct missing records. |
| Roles and cluster settings | Database ownership, controlled-function privileges and service separation | Separate protected global-role/configuration recovery procedure. pg_dump alone does not include global roles/tablespaces. Do not restore unknown privileges blindly. |
| Pinned public keyring and retained state | Expected tenant, policy, history floor and rollback detection | Independently trusted copies outside the database/export. Preserve the latest protected floor and signer reservations rather than deriving them from an old backup. |
| Signer private keys and journal | Continued signing without resetting history or losing fork reservations | Separate customer-controlled protected backup, pinned-public-key validation, private ownership/modes and tested recovery. Never include keys in the ordinary DB archive or public evidence. |
| Vault artifacts and access | Retained evidence availability and live readback | Retention, credentials, KMS recovery and independently administered access remain deployment responsibilities. Local mock custody is not equivalent to recovered cloud custody. |
| MFA state key, realm and authentication state | Required-mode policy marker, stable RP ID/origin, encrypted credential records, epochs/counters, revocations and enrollment/recovery capabilities | Back up the external MFA state key separately from PostgreSQL and signer keys. Preserve the matching policy/realm configuration. After restore, reconcile revocations, counters, epochs and outstanding operator capabilities against current trusted operator records **before opening intake**; do not assume an old backup restores current access decisions. Restart clears process-local sessions but does not repair rolled-back authentication state. Follow [MFA recovery](MFA_OPERATIONS.md#recovery-and-partial-failures); the operator must keep intake closed if the key is unavailable or authentication state cannot be reconciled. Arbitrary DB/key/policy rollback is not independently detectable by the application. No tested end-to-end MFA restore is claimed. |
| Identity/configuration/TLS material | Current authentication, tenant bindings and secure operation | Protect outside public artifacts, restore explicitly and rotate credentials if needed. A database restore must not silently reinstate revoked access policy. |

Use customer-controlled encrypted backup storage with a tested key-recovery procedure in a deployment. This increment exercises private test files and signer-key recovery; it does not establish deployed encryption or off-host custody. Access controls protect data differently from encryption and must both be considered.

## Why this demonstration uses logical archives

PostgreSQL18 pg_dump makes a consistent single-database export. The custom format supports pg_restore and includes application schema/functions/data/ACLs. Restoring an archive can execute SQL chosen by its producer, so only explicitly trusted controlled-fixture archives enter this harness. A hash validates bytes against a trusted expectation; a manifest from the same untrusted source supplies no authenticity by itself.

The harness binds an archive to tenant/sourceDB/size/SHA256 in auditproof-logical-backup-v1 and checks an expected manifest digest held separately before creating a restore target. Tests alter archive/manifest copies and substitute a valid foreign archive. They must be rejected before normal restoration. An explicitly labelled negative target separately receives a truncated controlled archive to show pg_restore failure and rejection of incomplete state.

This is not physical base backup/WAL recovery. Logical dumps cannot support WAL replay or point-in-time recovery. A production plan for NFR11 needs independently retained base backups and a complete protected WAL sequence, appropriate global roles/configuration and keys, monitoring of archive freshness and a separate clean-host restore drill.

## Repeat the isolated demonstration

Use only the separately approved cached PostgreSQL18 fixture. It must have the exact phase63 container/volume labels, one dedicated volume, a full selected containerID and a fixed randomly chosen127.0.0.1 mapping matching the private control URL. Never select an existing business database. Export AUDITPROOF_TEST_DATABASE_URL privately and configure the existing cached Go tool environment without printing credentials.

```sh
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_backup_restore.py -v
python3 scripts/verify_backup_restore.py \
  --container-id FULL_64_HEX_OWNED_CONTAINER_ID \
  --output /private/tmp/auditproof-backup-new
```

Use a fresh output directory. The pure safety tests use mocks without Docker and are included in make tooling-test. The live coordinator runs a fixed opt-in Go acceptance test, accepts only exact fixture database names/suffixes, refuses existing restore targets and tracks only successfully created targets for cleanup. It never uses --clean or accepts arbitrary commands from markers. It creates no container and performs no container kill/restart.

Archives and marker files remain in a private temporary directory and are removed afterward. Only sanitized results, hashes, sizes, timing and test logs become evidence. Root/operator removes the owned fixture and volume and compares all pre-existing resource inventories. Failure must remain a failure even if cleanup succeeds.

## Acceptance and interpretation

The positive fixture has known nonempty invoices/payments and original64000paise/amended69000paise report totals. Compare every application table after restore, including originals, report manifests, request registries and pending publication accounting. Exact retry must return original identities without inserting rows. Fresh restricted connections and named-policy authorization must remain effective, including role/tenant and direct mutation denials.

Expected trust comes from separately preserved public policy and the protected journal, not from restored database metadata. Resume the exact pending frozen signer result once. Restore a private signing key into a fresh protected directory and require it to match the pinned public key before signing again. Missing/wrong/insecure key material must fail. Report and financial JSON exports must verify using a CLI built from the identified source. Full proof envelopes may grow after publication while original manifests remain immutable.

A valid older backup can contain an internally consistent chain and still be unsafe as current state. Refuse it below the separately retained floor. A foreign archive must have genuine valid foreign records, then fail the expected tenant's trust/readiness/export checks. A truncated restore's nonzero exit must be an archive failure, and its incomplete state must never be accepted as a complete recovered service.

## Measurements and open requirements

Declare the incident before target restoration and end recovery measurement only after database state, trust, signing recovery and offline financial/report verification succeed. Record last acknowledged and last recovered sequence/time and any lost records. The positive fixture pauses writes after its latest backup snapshot, so zero snapshot-cohort loss does not demonstrate a15-minute operational RPO or cover writes after a backup.

Report actual fixture size and elapsed time. Do not compare a tiny same-cluster logical restore with the million-event NFR11 RTO<=60min/RPO<=15min target as a pass. Global roles remained present in the original Phase6.3 fixture. Later [Phase6.4a bounded recovery](PHASE6_RECOVERY_EXTENSION_CONTRACT.md) adds fresh-cluster/global-role, local encrypted archive and PITR evidence; those scoped results supersede this original demonstration's missing local coverage. Representative clean-host operations, independently administered off-host backup/key custody, full MFA authentication-state recovery and production disaster recovery remain unverified. Keep integrated R5/R6 release acceptance open where those requirements lack evidence.

## Primary references

- [PostgreSQL18 pg_dump](https://www.postgresql.org/docs/18/app-pgdump.html) documents consistency, global-object exclusions and restore code-execution risk.
- [PostgreSQL18 pg_restore](https://www.postgresql.org/docs/18/app-pgrestore.html) documents archive execution and failure handling.
- [PostgreSQL18 continuous archiving](https://www.postgresql.org/docs/18/continuous-archiving.html) distinguishes physical backups/WAL from logical archives.
