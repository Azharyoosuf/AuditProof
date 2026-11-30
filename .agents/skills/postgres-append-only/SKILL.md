---
name: postgres-append-only
description: Implement or verify Auditproof PostgreSQL 18 schema, transactional appends, role permissions and concurrent-writer behavior.
---

Use a disposable PostgreSQL 18 database; never a production URL. Read migrations/001_audit_log.sql and internal/ledger/store.go. Keep owner, runtime writer and signer-reader roles separate. Runtime must refuse superuser/owner/mutation credentials. Verify all existing history and the expected external checkpoint inside the same tenant-serialized append transaction; process-local mutexes are insufficient. Test two pools appending concurrently, idempotent retries, conflicting IDs, failed inserts and contiguous sequences. Attempt UPDATE, DELETE and TRUNCATE using restricted runtime credentials; test privileged tampering separately and show that verification/signing refuses it. Document that privileged administrators can bypass guards. If AUDITPROOF_TEST_DATABASE_URL is absent, report database verification as skipped. Do not change target major versions, run destructive SQL outside isolated fixtures, or install database services globally.
