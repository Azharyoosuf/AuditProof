# Streaming Core Primitives (Slice 1A) — Evidence

Date: 2026-12-15 (Asia/Kolkata).  
Actor: Gemini / Antigravity (implementation and integration checks) + separate read-only subagent `auditproof-crypto-reviewer` (independent static cryptographic review and re-review).  
Base checkpoint: `05b3a89`.  
Environment: macOS (`darwin/arm64`), Go `go1.27.4` from pre-installed Homebrew `/opt/homebrew/bin/go` (`GOROOT=/opt/homebrew/Cellar/go/1.27.4/libexec`, installed `2026-11-26`); `go.mod` (`go 1.26.0`, no `toolchain` directive) and `go.sum` are unchanged, and no toolchain config was changed or downloaded. No PostgreSQL containers, AWS operations, downloads, global settings changes, commits, or pushes.

## Scope and Changed Files

Root package `auditproof` only; existing `merkle.go`, `chain.go`, `checkpoint.go`, `epoch.go`, `sql_guards.go`, and all `internal/*`, `cmd/*`, `migrations/*`, `web/*` files are unchanged.

| File | SHA-256 | Purpose |
| --- | --- | --- |
| `merkle_stream.go` | `8ce11170d0aac283e80fe91f107243bb0eb689f178de29558a55c916ff715951` | Streaming RFC 6962 `MerkleHasher` (`[64][32]byte` raw digest peak storage, non-destructive `Root()`, overflow fail-closed). |
| `verify_stream.go` | `2841df22b1a0426b106766e05748ee605046367c560a6242f4de4353bd5d4a2e` | Streaming `ChainVerifier` (explicit lifecycle, overflow protection, multi-boundary `PrefixTargets <= 16`, `legacyV1Fn` & downgrade parity), sealed context-bound `ChainSummary`, and `VerifyCheckpoint[Policy][WithLegacy]AgainstSummary`. |
| `merkle_stream_test.go` | `6a3e3c2af9f70d66416225bcbcafb9787560cdbf30ce088e6928d31d10c6cf7b` | Exhaustive `N=0..1025` equivalence, `2047..4097` power-of-two boundaries, golden vectors, `(1<<62)-1` carry depth, `MaxInt64` overflow/failure states. |
| `verify_stream_test.go` | `4d34ff11a84f56cd85ded97e1e5eb4849565a7f84abe6d295183d98fb315e060` | Parity tests vs `VerifyChain`/`VerifyChainWithCheckpoint`/`VerifyChainWithCheckpointPolicy`, multi-checkpoint boundaries, malformed checkpoints/policies, legacy-v1 v2-only vs opt-in, context-binding/immutability, lifecycle/overflow. |

## Independent Read-Only Review

Separate read-only subagent (`auditproof-crypto-reviewer`, no write tools) reviewed all four files against `merkle.go`, `chain.go`, `checkpoint.go`, `docs/SECURITY_MODEL.md`, and `auditproof-integrity-review` skill:
- **F1 (Medium, BUG-049):** `HasRequestedTarget` ran before `TotalEntries < cp.RecordCount`, masking `TAIL_DELETION_DETECTED` as `CHECKPOINT_BOUNDARY_NOT_CAPTURED` on unrequested truncated/wiped histories. Fixed by checking `TotalEntries < cp.RecordCount` first; regressed in `verify_stream_test.go`.
- **F2 (Medium, BUG-050):** `VerifyCheckpoint[Policy]AgainstSummary` did not enforce v2-only policy on summaries with `UsedLegacyV1() == true`. Fixed by failing closed (`LEGACY_V1_NOT_ALLOWED`) by default and adding explicit opt-in `VerifyCheckpoint[Policy]WithLegacyAgainstSummary`; regressed in `verify_stream_test.go`.
- **F3 (Low):** Added `v.count < 0` fail-closed guards, `v.hasher.Count() == v.count` check in `Finish`, and `clampCountInt` for 32-bit safety.
- **F4 (Test gaps):** Added all 8 requested negative/boundary tests (`CHECKPOINT_DOMAIN_MISMATCH`, unrequested tail deletion + full wipe, full-tree root on shorter prefix, all 7 incomplete `CheckpointPolicy` fields, legacy-v1 strict vs opt-in, `MaxPrefixTargets` exact 16 / duplicate 17, failed summary refusing earlier captured boundary, and max legal carry depth `(1<<62)-1` / `MaxInt64-1 -> MaxInt64 -> overflow`).
- **Re-review:** Confirmed F1–F4 resolved with zero new findings (static inspection only; runtime checks executed by root).

## Observed Verification Results

| Check | Command | Observed Result |
| --- | --- | --- |
| Formatting | `gofmt -l merkle_stream.go verify_stream.go merkle_stream_test.go verify_stream_test.go` | Clean (empty output, exit `0`) |
| Vet | `go vet ./...` | Pass (exit `0`) |
| Root race tests | `go test -v -race -count=1 .` | PASS (`4.972s`, exit `0`; 1 standalone child-helper skip `TestMerkleExtremeTreeSizesChild`, invoked via parent `TestMerkleExtremeTreeSizes`) |
| Repo-wide race tests (initial sandboxed run) | `go test -p 1 -race -count=1 ./...` (sandboxed, preserved) | 17/19 packages PASS; 2 loopback-listener packages (`cmd/auditproof`, `internal/vault`) failed strictly due to sandbox loopback block (`dial tcp 127.0.0.1:...: connect: operation not permitted`). |
| Unblocked loopback packages (authorized localhost HTTP/TLS test servers) | `GOTOOLCHAIN=local GOPROXY=off go test -v -race -count=1 ./cmd/auditproof ./internal/vault` | PASS (`cmd/auditproof` & `internal/vault`, exit `0`, 0 failures, 0 skips; temporary `httptest` servers closed by test exit) |
| Repo-wide race tests (final, authorized localhost `httptest` only) | `GOTOOLCHAIN=local GOPROXY=off go test -p 1 -race -count=1 ./...` | **20/20 test packages PASS** *(correction: previously miscounted as 19/19; repository contained 20 test packages + 1 no-test package `internal/evidence` = 21 total)* (`51s`, exit `0`, 0 failures). Skips preserved separately below: DB/browser/recovery/opt-in tests remain **unverified**. |
| Build | `go build ./...` | Pass (exit `0`) |
| 32-bit safety | `GOOS=linux GOARCH=386 go vet . && GOOS=linux GOARCH=386 go build .` | Pass (exit `0`) |
| Finish check & tooling | `make finish-check && make tooling-test` | Pass (`{}`, all tooling unit suites OK, exit `0`) |

### Skip Disposition (Explicitly Unverified)

- **Root (`.`):** 1 skip — `TestMerkleExtremeTreeSizesChild` (standalone child helper; exercised by parent `TestMerkleExtremeTreeSizes`).
- **Opt-in fixture generator (`internal/finance` / `internal/financeevidence`):** 1 skip — `TestWriteSyntheticFixture`.
- **Database / browser / process-recovery / opt-in (`AUDITPROOF_TEST_DATABASE_URL` unset; no PG18, browser, or cluster fixture started):**
  - `internal/ledger`: 12 skipped tests (`TestPostgres*`, `TestFinance*`, `TestImportPostgres`, `TestReconciliationPostgres`, `TestReport*Postgres`, `TestPublicationQueue*`, `TestAppendProcessWorker`).
  - `internal/integration`: 69 skipped tests/subtests (real PostgreSQL, browser UI/layout/Safari, backup/restore/PITR, process-kill/DB-restart recovery, Linux deployment, performance calibration).
  - `migrations`: 4 skipped PostgreSQL migration tests.
  - `cmd/auditproof-signer`: 2 skipped tests (`TestSignerCommandWorker`, `TestSignerPostgres`).
- **Zero background processes left running** after test exit.

## Limitations and Open Scope

- Root cryptographic primitives only (Slice 1A). Database streaming readers, `AppendStreamChecked`, signer/worker adoption, HTTP status/export separation, streaming export/CLI, and financial/report scalability remain unimplemented.
- Database, browser, recovery, AWS/independent custody, and heap/RSS profiling tests were **NOT RUN**; this result does **not** establish whole-system verification.
- `ChainVerifier` is push-based: downstream callers must still feed the full ordered snapshot (including unanchored tail) and check all DB/context errors before `Finish()`.
