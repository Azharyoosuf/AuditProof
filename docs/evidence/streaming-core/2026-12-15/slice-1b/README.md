# Streaming Core Adoption (Slice 1B) — Evidence

Date: 2026-12-15 (Asia/Kolkata).  
Actor: Gemini / Antigravity (implementation, focused/full/PG18 verification, cleanup) + two separate read-only subagents (`auditproof-crypto-reviewer` and `auditproof-pg-http-reviewer`) for independent static reviews and re-reviews.  
Base checkpoint: `05b3a89` (plus Slice 1A root streaming primitives).  
Environment: macOS (`darwin/arm64`), pre-installed Homebrew Go `go1.27.4` (`/opt/homebrew/Cellar/go/1.27.4/libexec`, `go.mod` unchanged at `go 1.26.0`, `GOTOOLCHAIN=local GOPROXY=off`); isolated cached `postgres:18` (`4ef4dbc939d6`, PostgreSQL `18.6 (Debian 18.6-1.pgdg13+2)` on `aarch64-unknown-linux-gnu`).

## Scope and Changed Files

Zero SQL migrations, zero `go.mod`/`go.sum` changes, zero wire-format changes, zero frontend changes; financial/report limits remain unchanged (`10,000` events / `16 MiB` / `32 MiB` / `1,000` reports / `2,000` CSV rows).

| File | SHA-256 | Role |
| --- | --- | --- |
| `internal/ledger/stream.go` | `95bfc6f8bb77b028e443c1260a3f6c85dc3c1317f5e984a84abb2b93bf994cf0` | Sealed context-bound `HistorySummary`, `StreamVerify`, `SummarizeEvents`, bounded `MaxReceiptRefEntries=1001` / `MaxReceiptRefBytes=512KiB`, opt-in `ValidateEventMetadata`, `streamSem` concurrency & timeout guards. |
| `internal/ledger/store.go` | `6b1a5c6cd95a9b92bc87d8b5bb3b08b7985de77233ec14e5cf7199e906a20dbe` | `Store.streamSem` initialization and `Store.AppendStreamChecked` (tenant advisory lock, single-pass verify, callback isolation, idempotency/conflict, `AP002` backpressure, default timeout & bounded rollback). |
| `internal/ledger/reader.go` | `7ad9748e54df2df230f9559484875843d3190c750d4577fb87978f7073fc13f1` | Wrap `ErrSnapshotLimit` in `ReaderSnapshot` while preserving message text. |
| `internal/ledger/publication_queue.go` | `968760284c9b3ccd6080fd4aa7f416bd1d4c4e140bfee10f8e8bcf0eee8a8e36` | `PublicationStore.StreamVerify` delegating to restricted publisher reader. |
| `internal/ledger/stream_test.go` | `73acf3b689a988adef01dd12b0558cffa7ffc95f71d09447cbd03446d9396147` | Pure unit tests + isolated real-PG18 `TestStreamVerifyAndAppendStreamPostgres`. |
| `internal/receipts/stream.go` | `80476f567f92605d2c9eba1b01e44c271771b6371cb2c38d6dc370da14c6e7cf` | `AdvanceWithSummary` and `AdvanceWithPoliciesSummary`. |
| `internal/receipts/stream_test.go` | `46f92207e6d53ec824a7ecf8dee6a2a734c776fe71e4abbc84dd227a9fcf1e0b` | 1,000-receipt batch, key rotation, cross-key replay, rollback, fork, missing cursor/event ref negatives. |
| `internal/truststate/stream.go` | `6bb45d57468b64df94315fd6660422bd7bd84e821288f0f7e4a41004112ddee9` | `VerifyStreamHistorical`, `VerifyStreamLive`, `AdvanceStream`, `RecoverAdvanceStream`. |
| `internal/truststate/stream_test.go` | `2147feb81c71a993bab99c7a2e2f2ebe1ffa9b83824602bb62b16d3b63027372` | 1,000-receipt batch, multi-checkpoint, idle renewal, key rotation, retired key, wrong Merkle root, cross-tenant negatives. |
| `internal/evidence/evidence.go` | `48adba33fdf8a3a43f69eb3b785579461fa4b1b58b7220f3d39f4c13f9105691` | Legacy `VerifySummary` enforcing `summary.MetadataValidated()`. |
| `internal/evidence/evidence_stream_test.go` | `e4681e3b7a343eaf99d6eaebc1f7154cc84abc23bd6ff51713468f6e9c002a1a` | `VerifySummary` positive/negative and metadata enforcement tests. |
| `internal/publication/manifest.go` | `c95fa07ef32921a453870f695f703fceda1d09960c95348b734adf88f5630307` | `ValidateHistorySummary`. |
| `internal/publication/worker.go` | `8166dc9d6d23210cb2a3bcd2c79de96b4b59ae75f5129a7259cf8495fe188bac` | Single-pass streaming `Worker.RunOnce`, fail-fast journal check, self-loop idle rejection before custody publish, self-validating `receiptForLeaseSummary`. |
| `internal/publication/stream_worker_test.go` | `f2b4607d6ff06d8f5164c29b65cda539e53eaedbcb228f9c85f294f4364d3078` | Direct `streamQueue` path, error mapping, fail-fast journal, self-loop zero-publish regression, `ValidateHistorySummary` negatives. |
| `internal/httpapi/retained.go` | `e85119481aa8872ec5afeac19503baa83863320ecf58bee815ce997f7b004e6e` | Summary-only `retainedStatusSummary` and `retainedStreamCheck` while keeping `retainedSnapshot` for v1 export. |
| `internal/httpapi/server.go` | `b0a52e2eb6aa9811b7eb32fa28fa1a11d8c3393e0d3e45ba4d44b9255edc951a` | Separated `statusSummary` vs `exportSnapshot`, streaming `POST /api/events` (retained & legacy with pre-commit capacity guard), `ErrSnapshotLimit` status mapping. |
| `internal/httpapi/readiness.go` | `0725037b151cfde2e22bc78cf7f99cc7d4110597cd454a69a0a7bb5b1acde692` | Uses summary-only `retainedStatusSummary`. |
| `internal/httpapi/stream_status_export_test.go` | `d5a6dfbad5146f4e11e153b4e36f9323b3b5be3304e891a9ead19649fd557da1` | Status/readiness vs export separation, retained & legacy streaming capacity/retry/backpressure/tamper tests. |
| `cmd/auditproof-signer/main.go` | `5c478dde9be0bb995fba90c00c6b6f9eca2035188dbc59c66a78ca4c19ee0e0b` | Single-pass `db.StreamVerify` for bootstrap, retry, and advance. |
| `cmd/auditproof-signer/stream_options_test.go` | `dddc3f4312401f22505fd48cf80fd1b6e5557e5fe3fb6a671bac6069a3c64880` | `signerRetryStreamOptions` and `signerAdvanceStreamOptions` unit tests. |
| `cmd/auditproof-publisher/main.go` | `404ad883310b0cf7ac5070e1a9d4921f79d60d710f5d686783a040ca262ff3b2` | Fail-fast `bootstrap` check using `queue.StreamVerify` (`MaxEvents: 1`). |

## Independent Read-Only Reviews & Preserved Initial Failures

- **Initial focused-test catches (preserved):**
  1. `TestWorkerRejectsSelfConsistentAcceptedPrefixRewrite` caught an initial early `w.Source.Result` peek in `worker.go`; removed so tampered DB prefixes never touch signing results or cloud custody.
  2. `TestRetainedHTTPInvalidHistoryAndFreshnessFailClosed/tampered` caught `retainedStatusSummary` mapping `ErrIntegrity` to HTTP `503` instead of exposing `200` with `checkpoint_status: "invalid"` and `verification.valid: false`; corrected in both retained and legacy status views.
  3. Initial real-PG18 run of `TestStreamVerifyAndAppendStreamPostgres` hit `SQLSTATE 42601` on multi-statement parameterized SQL in the tamper setup; split into 3 single-statement `Exec` calls inside `tamperTx`.
- **Independent Reviewer 1 (`auditproof-crypto-reviewer`, strictly read-only):**
  - Caught `BUG-051` (`evidence.VerifySummary` omitted `ValidateEvents` metadata parity), `BUG-053` (`Worker` self-loop idle `signer.Result` could write irreversible external Vault objects before SQL completion failure), fail-fast journal check ordering, `receiptForLeaseSummary` self-validation, and missing negative tests.
  - Re-review confirmed all 5 findings resolved with zero remaining blockers (plus one minor rollback test-assertion nit, also tightened).
- **Independent Reviewer 2 (`auditproof-pg-http-reviewer`, strictly read-only):**
  - Caught `BUG-052` (legacy streaming `POST /api/events` omitted pre-commit `10,000`-event / `16 MiB` capacity guard), real-PG18 test fixture/trigger-mode (`ENABLE ALWAYS TRIGGER`) & cleanup gap, `BUG-051`, `AppendStreamChecked` default timeout/nil guard, `ReaderSnapshot` `ErrSnapshotLimit` wrapping, and defensive hardening (`acquireStreamSlot` pre-canceled `ctx`, 5s bounded rollback, publisher bootstrap `MaxEvents: 1`).
  - Re-review confirmed all 6 findings resolved with zero remaining blockers.

## Observed Verification Results (Real PostgreSQL 18.6 + Full Race Suite)

| Check | Command | Observed Result |
| --- | --- | --- |
| Full serial race suite against real PG18 | `GOTOOLCHAIN=local GOPROXY=off AUDITPROOF_TEST_DATABASE_URL=<isolated> go test -p 1 -race -count=1 -json ./...` | **21/21 packages PASS** (`1,145` passed tests/subtests, `0` failures, `3m43s`, exit `0`), including `TestStreamVerifyAndAppendStreamPostgres` (`0.51s`), `TestSignerPostgres` (`4.16s`), `internal/ledger` (`238` pass), `internal/integration` (`85` pass, `155.06s`), `migrations` (`21` pass), `cmd/auditproof` (`56` pass), `internal/vault` (`38` pass). |
| Vet & build | `go vet ./... && go build ./...` | PASS (exit `0`) |
| Finish check & tooling | `make finish-check && make tooling-test` | PASS (`{}`, all tooling unit suites OK, exit `0`) |

### Exact Skip Classification (`29` total skips across `21` packages)

- **Exercised child-helper skips (`7` — parent tests executed and passed in the same run):**
  - `.`: `TestMerkleExtremeTreeSizesChild` (via `TestMerkleExtremeTreeSizes`)
  - `cmd/auditproof-signer`: `TestSignerCommandWorker` (via `TestSignerPostgres`)
  - `internal/ledger`: `TestAppendProcessWorker` (via `TestPostgresSeparateProcesses`), `TestPublicationQueueChild` (via `TestPublicationQueuePostgres`)
  - `internal/integration`: `TestFinancialCommandChild`, `TestRecoveryProcessChild`, `TestReport62CommandChild` (via parent process-recovery tests)
- **Opt-in synthetic fixture generator (`1`):** `internal/financeevidence` (`TestWriteSyntheticFixture`).
- **Genuinely UNVERIFIED coverage (`21` in `internal/integration` — NOT RUN in Slice 1B):**
  - Browser / Safari UI (`12`): `TestAccessBrowser`, `TestDashboardBrowser`, `TestFinancialExportBrowser`, `TestFinancialUIBrowser`, `TestImportBrowser`, `TestReconciliationBrowser`, `TestReportUIBrowser`, `TestSafariConsoleBrowser`, `TestSystemUserBrowser`, `TestSystemLayoutBrowser`, `TestUIAcceptanceBrowser`, `TestSystemReportRecovery`.
  - Coordinated DB-restart / backup-restore / PITR (`6`): `TestBackupRestoreAcceptance`, `TestFreshClusterRestoreAcceptance`, `TestPhysicalRecoveryAcceptance`, `TestFinancialDatabaseRestart`, `TestPublicationDatabaseRestart`, `TestReportDatabaseRestart`.
  - Deployment DB-TLS / Linux guest / performance calibration (`3`): `TestDeploymentDatabaseTLSPostgres`, `TestLinuxDeploymentFixture`, `TestPerformanceCalibration`.

## Owned Fixture Inventory & Verified Cleanup

- **Image:** Cached `postgres:18` (`4ef4dbc939d6`, `--pull=never`, PostgreSQL `18.6`).
- **Owned container:** `auditproof-slice1b-pg-20261215` (full ID `374ccc64bd56e2d75301c92bcc6425c608942fb7d5a5c9bb1f7cfbc33f9060be`, `--cpus=2 --memory=768m`, bound `127.0.0.1:32768`, label `auditproof.task=slice-1b-verification`).
- **Owned volume:** `auditproof-slice1b-pg-vol-20261215` (explicitly mounted at `/var/lib/postgresql`, label `auditproof.task=slice-1b-verification`, 0 anonymous volumes created).
- **Cleanup verified:** Label- and full-ID-verified removal of owned container, owned volume, and temporary `0600` DSN file. Post-cleanup inventory matches pre-existing baseline exactly (`9` pre-existing containers, `9` pre-existing volumes, `0` running background tasks).

## Remaining Limitations

- Core streaming verification bounds retained in-flight state per scan and reduces full-history hash passes (append `3x -> 1x`, signer `7x -> 1x`, worker `9x -> 1x`), while total verification CPU per call remains `O(N)` to preserve synchronous full-history tamper detection.
- Retained operational caps (`10,000` events / `16 MiB`, `8 MiB` v1 export) and financial/report caps (`10,000` events / `16 MiB` / `32 MiB`) remain intentionally unchanged in Slice 1B.
- Streaming retained export/CLI (Slice 2), incremental Merkle/segment trust, browser/restart/restore/deployment-TLS/Linux/AWS/independent-custody suites, and Go heap/RSS profiling remain out of scope / NOT RUN.
