# 6.4a active-request shutdown — December 22, 2026

**Scoped PASS; full 6.4a remains open.** Real source-built API SIGTERM drains one database-proven in-flight append, returns HTTP 201, exits successfully, restarts and serves/retries the identical acknowledged event without duplication. No application implementation changed.

## Method and identity

Owner approved isolated cached PostgreSQL18, one CPU/768 MiB/random localhost, temporary HTTP servers, owned-process stop/restart and cleanup under ten minutes. Test engineer authored only `internal/integration/shutdown_acceptance_test.go`; root reviewed/executed and owns coordinator/evidence; independent release/reliability reviewer checks final source/outcomes. Review-fix-verify workflow applied; no external model/security assessment is implied.

Test `TestDeploymentInFlightShutdownPostgres` holds the tenant advisory lock on a separate connection. PostgreSQL activity/blocking-PID observations prove the tagged restricted API request is active and blocked before SIGTERM. Listener closure proves Shutdown started; process/request must remain unfinished before lock release. Release requires HTTP201, exact acknowledged/persisted event, successful process exit, fresh process GET and exact idempotent retry, still one event.

Go1.26.12 darwin/arm64; parent integration executable race-enabled, production child built normally from source. Child SHA256 `2899a48cf00e8e3bab436773b746353272b65b7a569991752fa11b217d70fdb5`. PostgreSQL18.6 with fsync/synchronous_commit/full_page_writes on. HEAD05b3a89 plus existing dirty working tree and new test; not the Phase7 packaged candidate. Per-attempt pre-run Go/web/module hashes are in JSON; all match post-run. [Post-run manifest](source-after.json) additionally records migration SQL (SQL was not pre-hashed). Child digest binds executed bytes; no immutable complete source snapshot is claimed.

## Attempts and checks

1. Setup-only failure: socket pg_isready observed temporary initialization server; subsequent settings query failed before tests. Changed readiness to final TCP server. Owned fixture/volume removed; exact nine-container/nine-volume baseline preserved.
2. Harness working-directory failure: compiled integration binary launched from repository root, while existing child build expects package directory. Child build failed before request/SIGTERM. Corrected coordinator cwd to internal/integration. Cleanup/baseline exact.
3. PASS: test2.62s; coordinator6.443s; race parent exit0, no skips. One-at-a-time replacement fixtures remained within original resource scope; all owned resources removed after each attempt. Three coordinator elapsed times aggregate under20s. Existing resources untouched. Raw attempt logs/failures preserved.

Final `gofmt -l` empty, `go vet ./internal/integration`, `make finish-check` (`{}`) and `git diff --check` PASS. No full repository/PG/browser/security/load suite rerun: test-only scoped change, previous results retain original identities. No production defect demonstrated or fixed; setup failures are harness execution records rather than invented product bug entries.

## Remaining boundaries

One promptly released request within the existing ten-second grace period; no timeout-exhaustion/multi-request backlog guarantee. Same running PostgreSQL persists through API restart; no DB restart/power-loss/fsync durability test. Synthetic reference-mode legacy checkpoint trust, not hardened retained AWS/systemd shutdown. Independent account administration/custody/recovery, representative operational RPO/RTO, physical/kernel/storage failure and final release acceptance remain unverified. No AWS calls/writes, downloads, global installs, commits or publication. Fixture startup approval is consumed by completed cleanup; new services need appropriate authorization.

Independent final read-only review accepted the bounded source/oracle/evidence. All 229 recorded pre-run source hashes match current files; both initial failures and cleanup results were checked. The reviewer confirmed the SQL prehash limitation and all remaining boundaries.
