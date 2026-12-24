# Slice 2 retained streaming export — 2026-12-16

Owner authorized Slice2 after independent verification/fix of Slice1A/1B, and separately approved one cached PostgreSQL18 fixture (2CPUs/768MiB, isolated temporary volume, random localhost port) plus temporary localhost HTTP/TLS servers. This is scoped feature acceptance, not Phase6.4b/6.5/7 or release acceptance. No commit or push.

## Ownership and implementation

Codex root owned contract, HTTP/DB implementation, tests, integration/final checks and evidence. Separate bounded backend agents owned protocol/ledger-builder and CLI implementation; a test-engineer owned the real-PG test additions. Two separate read-only reviewers assessed protocol/CLI and HTTP/DB and re-reviewed relevant fixes. Reviewers did not edit or run tests. Existing Gemini Slice1A/1B changes and Codex BUG054 fix were preserved.

- `internal/publication/stream_bundle.go`: bounded canonical versioned NDJSON encoder/verifier, trusted header authentication, ordered events, complete signed-prefix verification, exact SHA256(header+event LF bytes), trailer and EOF before success.
- `internal/ledger/history_verifier.go`: terminal bounded incremental builder returning sealed context-bound summaries, preserving accepted finance/report namespaces and original committed bytes.
- `internal/ledger/export_page.go`: tenant-scoped pinned-prefix keyset reads, max64events/page,3s timeout, query closure before network writes.
- `internal/httpapi/stream_export.go` and additive `server.go` dispatch/configuration: opt-in `GET /api/export?format=stream-v1`, full-history/tail live-trust preflight, bounded concurrent downloads/deadlines, observation confirmation before successful trailer. Existing default JSON unchanged.
- `cmd/auditproof/retained.go`: explicit `--format=stream-v1`, trusted policy digest/minimum cycle, bounded regular-file streaming, symlink/path/descriptor checks and success output only after complete verification.

[Contract](../../../../STREAM_EXPORT_CONTRACT.md), [operator commands/limits](../../../../STREAM_EXPORT_OPERATIONS.md), [source identity](source-manifest.json). Source base05b3a898bcbeab552ff304cfef48803f725c96b9 plus the identified uncommitted changes. No dependencies, migrations, runtime history-cap increase, finance/report bundle redesign, caching or incremental trust introduced.

## Failures, fixes and independent reviews

**BUG-055:** offline verifier initially retained caller-owned key-policy slice. A reader callback could change the policy used at final verification. Backend agent reproduced rejection of a valid stream after mutation ([before](key-freeze-before.log)); VerifyStream now clones Keys before any reader invocation ([after](key-freeze-after.log)). Permanent `TestVerifyStreamFreezesCallerKeyring` is included in root's final run. This demonstrated decision instability, not an established remote signature bypass.

**BUG-056:** root compatibility inspection found sorted-map validation rejected legitimate report-event struct field order. Actual production reportEvent with valid v2 hash [fails before](report-order-before.log); verifier now discards ingestion's sorted output, validates exact transportability without rewriting and hashes ORIGINAL Data ([passes after](report-order-after.log)). Permanent unit regression and real controlled report-schedule/sign/publish/stream/default-v1 exact-byte test pass. Nested duplicates, whitespace and HTML transport-rewrite negatives remain rejected. No accepted history was rewritten.

Initial HTTP real-transport test returned400 because its request Host did not match configured localhost origin; fixture Host corrected. Page-release test originally claimed pool_max_conns=1 although constructor forces10; corrected to actual ten-connection pool with twelve timed reads. Cancellation can also release resources, so this is continued availability evidence; explicit query closure is additionally established by source inspection.

Protocol review requested authentic correctly signed but inconsistent head/root/count/receipt-ID tests; fixtures now prove initial signatures/accepted shape valid and final semantic verification rejects. Final protocol/CLI and HTTP/DB reviews reported no remaining actionable findings. Review limitations are preserved below.

## Final-version verification

Actual existing toolchain Go1.27.4 darwin/arm64, cached PostgreSQL18.6. GOTOOLCHAIN=local/GOPROXY=off; go.mod target1.26.0 unchanged, no downloads/upgrades. Go1.26 runtime execution was not separately verified.

| Check | Actual result |
| --- | --- |
| `go test -p 1 -race -count=1 -json ./...` with isolated PG URL | Exit0; 21 packages pass, 1211 test/subtest pass events, zero failures, 29 classified skips. |
| `go vet ./...`, `go build ./...`, `go mod verify` | Exit0 each. |
| `make tooling-test`, `make finish-check` | Exit0 each. |
| Formatting and `git diff --check` | Clean. |

[Results](results.json), [package/skip inventory](test-summary.json). Raw command logs remain locally under `.local/verification-20261216-slice2/`. The first broad run passed but overlapped the report compatibility correction; it is retained as preliminary rather than final-version proof. Final source hashes were checked unchanged for all Go files after the rerun.

Observed workflows include real PostgreSQL ingestion→commit→sign→publication→HTTP streaming download→source-built offline CLI, default JSON verification, corrupt/truncated output refusal, concurrent append exclusion, actual report-domain bytes, multi-page/empty streams, resource/authorization/trust/format negatives, bounded blocked writes and actual HTTP/1 connection reuse. Synthetic custody transport is used; this is not AWS/independent-custody proof.

A bounded codec acceptance test signs140events with65536-byte payloads once and verifies a9,223,548-byte stream. The old8,388,608-byte bundle encoder rejects it. This demonstrates encoded-over8MiB support within existing runtime bounds, not throughput, heap/RSS or larger operational capacity.

Seven child helpers are exercised by passing parents, one optional synthetic fixture generator skipped, and21 opt-in browser/UI, coordinated DB restart/backup-restore/PITR, deployment-TLS/Linux and performance suites remain unverified. The blocked-writer test uses net.Pipe and50ms deadline; it does not establish the5s ceiling under a real slow HTTP client or blocked HTTP flushing. HTTP/1 reuse test does not isolate handler reset from net/http cleanup. HTTP/2 remains unverified.

## Resources and cleanup

[Owned fixture](fixture.json), [baseline](inventory-before.json), [after cleanup](inventory-after.json): labelled cached PostgreSQL18 container and named volume removed after tests/retests, private0600 DSN deleted, exact pre-task container-ID/volume-name inventory restored. Existing resources untouched. Two task-created temporary agent build caches (~862MiB combined) removed; existing project cache preserved ([record](cache-cleanup.json)). No AWS operations, provisioning, global changes, deliberate coordinated database crash tests or external uploads.

## Scope and next step

Slice2 complete within recorded scope. Default stream10000events/64MiB, per-line512KiB, HTTP default30s/two slots; embedding/CLI bounded settings do not raise runtime10000events/16MiB history limits. Financial/report bundles remain unchanged. Export proves pinned historical evidence under independent policy, not latest state, source truth/completeness, business approval or independent custody. Incremental processing/segments/optional caching require their separate reviewed design; full load/security/release gates remain open.
