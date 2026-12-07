# Phase 2.2 — checked-append snapshot isolation

2026-12-02 (Asia/Kolkata). Owner resumed project work and separately approved one cached-image disposable PostgreSQL fixture while starting OrbStack themselves. No broad service/cloud/global-install authorization is inferred.

Root designed/implemented a separate Event slice with cloned Data bytes before the trusted-history callback. The original verified transaction snapshot remains authoritative for idempotent comparisons and next sequence/predecessor. Callback failures preserve errors.Is and roll back. No changes to primitive v2/event-schema v1 bytes, financial matching, publication tasks, grants or SQL migrations.

`checked_append_regressions` owned store_test.go additions, separate from root's store.go implementation. `finance_security_design_review` independently inspected implementation/tests read-only and reported no blocking source/test issue. The reviewer did not execute SQL; root ran all checks below. Model/effort settings were inherited, exact telemetry unavailable.

## Observed failure and fix

Root copied only root Go/module files, internal/ledger and migrations into task-owned temporary source. That copy replaced the isolated callback call with the prior shared-slice behavior; the actual workspace stayed fixed. New tests failed on both mutable Event fields and Data backing bytes, causing idempotent retry conflicts. New-append callback mutation also changed next sequence to 124 instead of expected 24. [Negative reproduction log](before-isolation.txt) exited 1 due to these runtime assertions, not a compilation/setup failure.

The fixed workspace then passed the same [real PostgreSQL tests](checked-postgres.txt), including rejection on new/retry/conflict paths, callback alias isolation, cancellation while waiting for tenant advisory lock, unchanged predecessor and UTC-microsecond data/time roundtrip. Existing concurrent/two-pool append, tenant/pagination, privilege denial and privileged-tamper tests also passed. This is not a cross-process acceptance claim: existing concurrency case name overstates its goroutine/two-pool coverage.

## Actual environment and checks

- Cached Go 1.26.0 darwin/arm64; temporary writable GOCACHE; GOTOOLCHAIN=local, GOPROXY=off, GOSUMDB=off. No dependency/compiler downloads or global configuration change.
- Existing cached image `sha256:4ef4dbc939d61acea57712655ddb4b4ab27419c913f94cca0cd57cb3ea3c2280`; actual PostgreSQL 18.6 (Debian 18.6-1.pgdg13+2), arm64. Earlier observed/pinned CI versions are not relabelled as this actual version.
- One unique labelled container; `--pull=never`; random localhost-only port; tmpfs database directory, no persistent volume; generated temporary password in process memory/environment only. Runtime/fixture Docker access required approved escalation to its socket. No other database or app service was started.

| Command / check | Result |
| --- | --- |
| Previous callback behavior, real DB suite | Expected FAIL; specific regression assertions reproduced |
| Fixed `go test -race -count=1 -v -run '^TestPostgresIntegration$' ./internal/ledger` | PASS, no skips |
| `go test -race -count=1 -v ./...` with fixture URL | PASS for executed tests, no DB skip; [log](race.txt) |
| `go build ./...` | PASS; [log](build.txt) |
| `go vet ./...` | PASS; [log](vet.txt) |
| `go mod verify` | PASS; [log](module-verify.txt) |
| `node --test web/helpers_test.mjs` | PASS, six helper tests; [log](frontend.txt) |
| Cleanup | Task container removal exit 0, absence confirmed; all pre-existing container IDs preserved |
| Independent source/test review | No blocking finding reported; not external certification or runtime execution by reviewer |

[Results](results.json) preserve actual exit codes, execution durations, version and cleanup. [Source hashes](source-hashes.json) identify tested working-tree source over base 6e08b55; no new commit. Home/temp paths are redacted in saved logs. Earlier skipped/failing baseline records remain intact.

## Limits / next boundary

This closes the targeted checked-callback regression increment, not Phase 2 or R1–R6. Trusted callbacks are synchronous code and must return; the API does not interrupt arbitrarily hung callback code. DB-administrator destruction, unanchored tail loss and signer compromise remain outside this fix. Full-history verification/copy cost remains a measurement concern; no benchmark claim.

Next: exact controlled-append/publication/admission migration and function contracts, coordinated Go writer/grant transition, and canonical financial manifest vectors. Financial schema/engine, outbox crash atomicity, independent vault, backup/restore, true process concurrency, browser/security scans and performance gates remain unimplemented/unverified. The approved fixture is removed; no service is kept running by this task.
