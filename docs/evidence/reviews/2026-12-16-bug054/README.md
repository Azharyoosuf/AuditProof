# BUG-054 fix and verification — 2026-12-16

Actor: Codex implementation/execution plus separate read-only crypto reviewer. Owner authorized fixing the confirmed BUG-054 and separately approved a fresh cached isolated PostgreSQL18 fixture/local HTTP-TLS servers. Base remains 05b3a89 plus the uncommitted Gemini Slice1A/1B work and prior Codex evidence. No commit/push or Slice2 work.

## Resolution

Changed only `verify_stream.go` among existing Go sources. The active verifier now captures prefixes in an inline `[MaxPrefixTargets]PrefixCommitment` array indexed by captured-target position. Ordinary value copies consequently own their captured commitments. Finish builds a fresh read-only summary map from the captured slots. The constructor-cloned target slice remains immutable; finalized copies share only read-only summary data. No hash bytes, checkpoint policy, exported method signatures, wire formats, dependencies or database schema changed. This fixed bounded storage change is not a measured heap/RSS improvement.

Added permanent `verify_stream_copy_test.go::TestChainVerifierCopiesKeepIndependentPrefixCommitments`: copy after zero, one and two shared records, diverge both branches, check zero/intermediate/full prefix head/root commitments and authentic own/wrong-branch checkpoints with policy and non-policy verification. The reference slice verifier rejects wrong branches. All three subcases [failed before the fix](before.log) and [passed after under -race](after.log). The [original review overlay reproduction also passes after](original-repro-after-unblocked.log); the incorrect other-chain checkpoint is rejected. Its initial sandbox retry was blocked by Go build-cache access, preserved locally in `original-repro-after.log`; the unblocked rerun succeeded without services/downloads.

Independent read-only crypto reviewer reported no actionable findings after inspecting the fix and regression. Confirmed independent active copies, fresh summary maps, finalized read-only sharing, empty/unreached targets and 16-slot bounds. Optional additional lifecycle/max-slot tests were suggestions, not observed defects. Reviewer did not execute tests; runtime evidence below was produced by root. [Exact changed-source hashes](fix-source-manifest.json).

## Final verification

Actual environment: existing Go1.27.4 darwin/arm64 and cached PostgreSQL18.6; go.mod target1.26.0 unchanged. GOTOOLCHAIN=local/GOPROXY=off, no downloads. Go1.26 execution compatibility was not separately run.

| Check | Result |
| --- | --- |
| `go test -p 1 -race -count=1 -json ./...` with owned PG18 fixture | Exit0; 21 packages pass, 1148 test/subtest pass events, zero failures, 29 skips. |
| `go vet ./...`, `go build ./...` | Exit0 each. |
| `make tooling-test`, `make finish-check` | Exit0 each. |
| `GOOS=linux GOARCH=386 go vet .` and `go build .` (offline/local toolchain) | Exit0 each; cross-build, not 32-bit runtime execution. |
| Changed-file gofmt listing and `git diff --check` | Clean. |

[Structured package/skip results](test-summary.json). Seven standalone child helpers were exercised by passing parents; one optional fixture generator skipped. The 21 opt-in browser/UI, coordinated DB restart/backup-restore/PITR, deployment-TLS/Linux and calibration suites remain unverified. No AWS, independent-custody, sustained load, heap/RSS or whole-release acceptance claim. Logs retained locally in `.local/verification-20261216-bug054/`.

## Fixture cleanup

[Fixture identity](fixture.json): cached PostgreSQL18 image, random127.0.0.1 port, 2CPUs/768MiB, task-labelled named container/volume, synthetic isolated data. No existing database access or deliberate coordinated DB crash test. Orchestrator removed owned container and volume in finally; [before](inventory-before.json) and [after](inventory-after.json) full-ID/name inventories are identical. Existing resources preserved. No active fixture retained.

BUG-054 is fixed and regressed within this scope. Earlier [failing review](../2026-12-16-streaming/README.md) and Gemini evidence remain historical and unchanged. Slice2, incremental trust, financial/report scalability and deferred release gates remain separate.
