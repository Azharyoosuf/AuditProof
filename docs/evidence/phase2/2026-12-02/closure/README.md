# Phase 2 follow-up closure — 2026-12-02

Owner authorized closing four review gaps and separately approved one cached-image PostgreSQL18 fixture through retests. These are additional verification/documentation gates after the [original completion run](../completion/README.md), whose files/failures/hashes remain unchanged.

## Scope and observed results

Root added acceptance criteria before tests in [completion contract](../../../../PHASE2_COMPLETION_CONTRACT.md), extended only `internal/ledger/finance_store_test.go`, clarified the old [persistence proposal](../../../../PHASE2_PERSISTENCE_CONTRACT.md) and maintained state/evidence. Only that test file differs from the39 previously identified source files; production code/migrations/module bytes are unchanged. Root ran the commands; `finance_security_design_review` independently reviewed tests read-only and reported no blocking test-quality/concurrency issue. Reviewer ran no tests/services. Exact model/effort/token telemetry remains unavailable.

[Results](results.json), [source hashes](source-hashes.json), [commands](commands.json). First attempt on cached Go1.26.0 + PostgreSQL18.6 passes focused realDB, full-package race, build, vet, module verification and six Node helper tests. All four new named regressions ran in both focused/full suites:

- `old_review_retry_after_head_advances_returns_original`: old proposal retries after disposition/newer note; exact original ID/Event returned, all accepted finance/history/work/admission counts unchanged.
- `regenerated_resource_uuid_keeps_original_command_result`: source/run/review top-level UUID changes with same operation/request/principal/semantic input; original exact resource/Event returns with no new accepted rows/work.
- `finance_lock_wait_cancellation_preserves_state_and_retry`: separate connection holds tenant lock; observer sees actual restricted worker advisory-lock wait before cancellation. Callback is not reached, all accepted counts remain unchanged, same command succeeds after release then replays exactly. Parent waits for worker completion before observing callback state.
- `mixed_generic_and_finance_writers_share_one_chain`: two restricted pools start four generic and four financial commands together for one tenant. Exact chain growth/preserved prefix, canonical finance reads/projections and event/task/work/pending equality verified. This is a mixed-pool test, not mixed OS-process verification; existing genuine subprocess/death tests also ran successfully.

The sole full-suite skip is the standalone child-worker helper; its parent invokes real child processes. No absent-DB skip. There were no failed closure test attempts, no runtime fix or optimization needed. Execution times are not throughput/resource benchmarks.

## Documentation reconciliation and remaining work

The earlier persistence document now labels historical statements as superseded and maps physical schema/encoding differences. Staging/identity/approval/configuration prerequisites belong to Phase4, reports to Phase5, independent retention and worker state transitions to Phase3. Customer retention remains a requirement and existing locks cannot be bypassed; policy/interface work is not claimed implemented. Populated legacy001 adoption remains deliberately unsupported, never handled by dropping history. Existing Phase2 completion and later R1–R6/FIN release boundaries remain unchanged.

One owner-approved container, cached image only, random localhost port, temporary storage and unique databases. Final removal exit0; absence verified and pre-existing container IDs preserved. No download, global install, remote publication, commit or push. The fixture authorization is consumed. No browser/security/backup/load or independent custody acceptance is added by these regressions.
