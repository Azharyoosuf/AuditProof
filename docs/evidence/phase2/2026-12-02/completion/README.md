# Phase 2 completion evidence — 2026-12-02

Phase2 storage/model/concurrency gates pass within the [completion contract](../../../../PHASE2_COMPLETION_CONTRACT.md). This is not full financial-product, R1–R6, independent custody or security certification. Source base is local commit6e08b559e4ad9857554a11f53845401287b8b191 plus the identified working tree; no assistant commit/push.

## Ownership and review

- Root wrote the completion contract, subprocess tests, integration/replay/read and namespace/privilege hardening, tamper regressions, final checks and this record.
- `finance_manifest_models` authored `internal/finance` models, tests and Python-constructed literal vectors.
- `finance_persistence` authored migration003, registry integration, initial finance store/tests, then separately assigned SQL validation and `finance_integrity.go` changes.
- `finance_security_design_review` independently reviewed design and implementation read-only. Findings included dependency/projection/event binding, unchecked replay metadata, missing/null SQL shapes, operation namespace, generic impersonation, omitted/relocated reviews. Root/implementer fixed them and added negative cases. Final source review, including the separate final privilege delta, reported no remaining blocker within this scope. Reviewer ran no tests/services; execution below is root's observation. This is internal independent authorship review, not external certification. Exact model/effort/token telemetry is unavailable; agent roles are not model evidence.
- Relevant project skills: postgres-append-only and auditproof-integrity-review. No plugin writes or customer data were used.

## Executed results

[Results](results.json), [commands](commands.json), [identified sources](source-hashes.json), [structural checks](structural-checks.json).

Final attempt5: cached Go1.26.0, PostgreSQL18.6 Debian arm64, fetching disabled. Focused realDB suite, full-package race suite, build, vet, module verification and six Node helpers all exit0. Gofmt reports no files; diff whitespace passes. Protected root crypto, migrations001/002 and module bytes match the prior atomic-append snapshot. Python independently checks three literal document hashes, three domain-separated request hashes and original-file binding. These checks do not compute reconciliation.

The only full-suite SKIP is `TestAppendProcessWorker` when not invoked in child-worker mode. Its parent test actually starts the same compiled test binary as separate OS processes with restricted credentials. All required DB parent tests ran; no absent-DB skip. Four child writers accept20 unique events plus one shared-ID event (21 contiguous events/tasks/work), then a child is killed after its uncommitted event/job insertion. The following append succeeds at sequence22 with no killed event or extra work. This covers client-process death and database transaction rollback, not database-server kill, machine/power loss, disk corruption or backup restoration.

Finance cases include schema2→3 preserving a real event/task, reserved legacy namespace refusal without registry adoption, literal manifest/digest validation, raw source binding, idempotent retries, different-principal raw-content aliases, alias/content conflicts, operation-scoped request IDs, source/result provenance, review head races, cross-tenant dependency/read denial, rejected direct mutations, individual table/column grant startup refusal, malformed directSQL calls with unchanged counts, injected-detail rollback and capacity behavior. Tamper regressions rewrite source manifests/projections/results, redirect a command, remove/relocate a review, or change event data; checked reads/acceptance reject them. Administrator guards are explicitly disabled only inside the disposable database for these simulations, then restored.

## Failures and retests retained

1. Attempt1: finance run rejected because nil original bytes became SQL NULL after SQL validation was strengthened. Source/run/review paths now pass non-source originals as empty bytea. Separate-process and generic DB cases passed; no overall pass claimed.
2. Attempt2: tamper fixture tried session_replication_role=replica, but ENABLE ALWAYS immutable triggers correctly still rejected mutation. Fixed the test to explicitly disable/re-enable named row guards in the isolated DB and use the subtest's testing handle.
3. Attempt3: finance and subprocess cases passed. Generic DB setup correctly refused a changed migration003 checksum retained in the same fixture default database. Root reset only that task-owned database (not existing host/customer data), preserving the same approved container. No checksum bypass or migration001/002 edit.
4. Attempt4: DB/fullrace/build/vet/modules/helpers passed after reset. Root then added direct finance table/column privilege startup checks and cross-tenant regressions.
5. Attempt5: final source passes every check above. No code changes after these results; documentation/evidence updates followed.

All attempt logs are retained. Command elapsed seconds in results are execution times, not workload benchmarks, model latency, token savings or reliability SLO evidence.

## Fixture custody and limitations

Owner separately approved one fresh cached-image PG18 fixture through tests/retests. Image sha256:4ef4dbc939d61acea57712655ddb4b4ab27419c913f94cca0cd57cb3ea3c2280, no pull/global installation; random localhost port, isolated temporary storage and uniquely named test databases. Children receive restricted credentials only, not the admin URL. Final removal exit0, absence verified, pre-existing container IDs preserved. The approval is consumed; no service remains from this increment.

The finance store is an internal service interface. Tenant/principal policy enforcement, CSV reparsing against stored rows, financial matching, human permissions, UI/API workflows, reports, offline financial recomputation, signer/vault publication, protected retention and backup/browser/load/external security acceptance remain later phases. Source aliases retain the original principal/event; command alias mappings do not create separately anchored attribution events. SQL validates shapes/relationships; Go adds strict canonical decoding and checked history. Stolen runtime SQL credentials are a trusted-service compromise. ReadCommitted/tenant locking serializes trusted writers; no absolute prevention of active privileged DBA changes is claimed. Full-history and parent hashing cost grows with history and needs later measurement.
