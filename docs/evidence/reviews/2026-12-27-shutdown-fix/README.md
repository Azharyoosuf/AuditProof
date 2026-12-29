# BUG-090 shutdown correction — December 27, 2026

**Scoped shutdown correction and strict launcher retest passed. Broader release acceptance remains open.** Owner authorized the focused fix after the [source diagnosis](../2026-12-26-shutdown/README.md). Attempt1 reproduced the old fifteen-second forced stop and observed fixed application-owned exit at about ten seconds. The first strict coordinator rejected a missing restart-unit identity record; the corrected fixed-only retest below now passes. This is reference-mode acceptance, not complete production deployment acceptance.

## Change and acceptance

Root implemented `cmd/auditproof/shutdown.go` and the `serve` wiring in `main.go` under the [shutdown contract](../../../PHASE6_SHUTDOWN_CONTRACT.md):

- The existing ten-second HTTP drain is preserved. Request BaseContext is independently cancellable; the first stop signal does not immediately cancel ordinary in-flight requests.
- On HTTP shutdown return, deferred teardown cancels requests, then closes HTTP connections and the acquired ledger/MFA pools concurrently under one shared three-second wait budget. Teardown is registered before pool acquisition and reads the final closer list, covering later startup failures too.
- Named return/error joining preserves the original shutdown error. HTTP-close error or cleanup timeout is also a failure. A timed-out closer can remain in its bounded process-owned goroutine until command exit; rollback completion is not claimed. No database/schema/crypto/authentication/finance rule changed.

The intended stop envelope is ten seconds of draining plus three seconds of cleanup, below the existing fifteen-second supervisor limit; timers are not hard real-time guarantees. Increasing the supervisor timeout or reducing all HTTP budgets is not this fix.

`shutdown_regressions` owned only the new pure cleanup tests and the existing PostgreSQL deadline acceptance test. `handoff_independent_review` independently reviewed design, implementation, tests and prepared fixture guards. Internal-agent review is not an external security assessment; model/effort/token metrics are not inferred.

## Observed checks

All Go checks used the existing local Go1.26.12, offline modules/cache and one Go execution thread. No listener, database, guest or cloud service was started during this implementation stage.

| Check | Actual result |
| --- | --- |
| `go test -p 1 -race -count=1 -json -run '^TestCleanupAPI' ./cmd/auditproof` | PASS: six functions plus three startup-subset subtests; zero failures/skips. [Raw output](pure-race.jsonl). |
| `make check` | PASS: project formatting, repository vet and module verification. [Output](make-check.txt). |
| `go build ./...` | PASS, exit0; build only, not service execution or release artifact acceptance. |
| `make finish-check`, `git diff --check` | PASS. [Finish output](finish-check.txt). |
| Independent source review | No correctness defect found; tight timing-test budgets widened before final passes. No fake lifecycle test is presented as actual `serve`/PostgreSQL acceptance. |

Pure tests verify cancellation before any close, each acquired pool exactly once, no-HTTP/partial-startup subsets, close-error propagation, one shared deadline including blocked HTTP/pool closers, and timeout accounting before cancellation. Blocked fakes are released/awaited; this is not a runtime datastore fallback. The original pre-fix failure is the [actual December26 Linux run](../../phase6/2026-12-26/linux-shutdown/README.md), not an invented unit failure before the helper existed.

The strengthened PostgreSQL held-lock test now rejects fifteen-second termination, requiring exit1 and elapsed at least9s but below14s, retaining no-false2xx/no-persist and normal acknowledgement/restart/idempotency cases. It ran in attempt1; both fixed Go cases passed, but the strict coordinator rejected the incomplete restart-unit record as described below. When a launcher wraps the API, its exit1 alone is insufficient: the prepared Linux coordinator additionally requires the actual unit Result=exit-code/ExecMainCode=1/ExecMainStatus=1 and rejects timeout/SIGKILL.

## Initial verification plan (executed as attempt1)

The fresh private coordinator is guarded by explicit `--approved` and no-automatic-rerun checks. Proposed scope: one Ubuntu24.04 arm64 guest,1CPU/1GiB/8GiB, lifecycle<=600s including cleanup; guest-only PostgreSQL18 prerequisites if needed; temporary host loopback HTTP/TLS tests for the serial no-DB full race suite. No AWS, browsers, host installs, existing DBs, extra containers, long load or publication.

Planned sequence: run the host no-DB race suite; reproduce the strengthened deadline failure with the independently recorded old API binary; install the current-source fixed API; run normal and deadline PostgreSQL cases and inspect actual systemd exit metadata. Each case uses isolated synthetic databases. Source snapshots precede testing and are rechecked afterward; host Go sessions have owned process-group timeout/interruption cleanup, guest cleanup has its own reserved budget, and unrelated inventories/credential removal are checked. A preflight reviewer caught the initial parent-only host timeout cleanup gap; it was corrected before any execution.

The initial implementation stage alone did not establish runtime acceptance; the follow-up below records the later before/after and host results. Active MFA shutdown, complete strict fixture acceptance and broader release acceptance remain unverified. [Results](results.json) and [source identity](sources.json) describe this uncommitted implementation. The December26 Phase7.1 identity is now historical/stale after the code change; refresh it and release binaries only after affected verification. All broader gates remain open. No commits, tags or pushes were made.


## Runtime attempt1 and test-only correction

Owner explicitly approved the fresh fixture and temporary host loopback checks. [Attempt1 summary](runtime-attempt1/results.json), [original coordinator FALSE result](runtime-attempt1/coordinator.json), [before failure](runtime-attempt1/before-deadline.txt), [fixed Go transcript](runtime-attempt1/after-systemd-acceptance.txt) and [actual unit records](runtime-attempt1/service-results.jsonl) preserve the outcome:

- Host no-DB/external-opt-in race suite:24packages,1125tests/subtests passed,118skipped,0failed. [Exact package/test/skip list](runtime-attempt1/host-summary.json) preserves the skipped DB/browser/AWS/other opt-in coverage; no whole-system runtime claim.
- Pinned old API failed the strengthened deadline test at15.170851776s, with actual systemd timeout/Code2/Status9. Fixed API passed both Go cases; its deadline unit exited itself with Result=exit-code/Code1/Status1 after10.041075709s (Go10.154789182s), no supervisor kill. Normal draining and exact restart/retry Go assertions passed.
- Overall coordinator remains **FALSE**: the fast restart completed before its launcher captured executable/namespace evidence, producing a missing `actual_api_sha256` record. This required invariant was not bypassed. The launcher error is not a new product shutdown failure.
- Guest lifecycle77.499265s, owned guest/credentials removed, exact0machine/9container/9volume baseline restored; all three host Go process groups reaped. Independent raw/sanitized review agrees. Application code remains unchanged after this run; only the test helper changes below postdate it.

BUG-091 test-only correction adds an explicit opt-in per-launch readiness file. A fresh owned temporary path is passed to the launcher, which exclusively publishes a complete0600 marker only after every isolation and binary-hash check. The parent checks early exit and waits for the marker before health checks or test actions, within the existing startup timeout. Missing marker waits; invalid/read-error marker fails; direct API tests without the launcher opt-in are unchanged. Five marker-state pure subtests plus their parent passed with race detection, no service. This is not a new application API or authentication path.

A reviewed fixed-only retest is prepared with the same bounded one-guest envelope and all strict unit identity/status oracles intact. It reuses the original before-failure and host-regression evidence rather than claiming those ran again. The previous guest was removed, so fresh startup authorization is required. At that preparation stage no second guest had been started; the later approved retest is recorded below. [Handshake source/check identity](harness-retest-sources.json) records the newer test-only version; the initial source and implementation records are preserved.


## Final fixed-only Linux retest — PASS within scope

Owner explicitly approved the second bounded guest. [Retest summary](runtime-retest/results.json), [raw Go transcript](runtime-retest/after-systemd-acceptance.txt), [all service records](runtime-retest/service-results.jsonl) and [coordinator PASS](runtime-retest/coordinator.json) record two passing PostgreSQL Go cases/zero skips and all three strict identity/readiness/isolation proofs. Both normal units exited cleanly. The held-lock unit exited itself with Result=exit-code, ExecMainCode=1, ExecMainStatus=1 after10.046692014s (Go elapsed10.125295045s), without supervisor timeout/SIGKILL. The deadline error remains correctly nonzero; blocked work produced no false acknowledgement or persisted event. Normal acknowledgement, process restart and exact idempotent retry passed.

The installed API hash `3d77145d76991338fbd4ae0d39e9b95b018f356fe537179d74ea616aa4dca4fa` is byte-identical to attempt1's fixed API. Only test coordination changed between runs. All recorded source and stage hashes match the retest input version. Guest lifecycle37.926449s, active tests10.915615s, total coordinator42.290675s; owned guest/credentials removed, host build groups reaped, exact0machine/9container/9volume baseline preserved. Independent raw review accepts scoped BUG-090 reference-SQL and BUG-091 test-gate closure. The first coordinator remains FALSE and unmodified.

No host full-suite rerun is claimed after the handshake: the earlier24-package/1125-test/118-skip result belongs to its original source, with the identical product API; the newer test gate has its separate pure race and actual Linux checks. Active MFA/TLS/hardened-retained shutdown, a separate lost-response ambiguity drill, physical durability, broader security/performance/custody and final release gates remain open. Phase7.1 selected identity and release binaries still need refresh. No commits, tags, pushes or publication occurred.
