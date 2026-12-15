# Phase6.4b — fanless calibration and private helper handoff

2026-12-15 Asia/Kolkata. **Ten-minute low-rate calibration PASS; full6.4b remains incomplete.** Owner explicitly reduced current Mac load and deferred longer workloads to another machine. [Contract](../../../../PHASE6_PERFORMANCE_CONTRACT.md), [original targets](../../../../MEASUREMENT_PLAN.md). No production/cryptographic/schema/finance/frontend changes, downloads/cloud/global installation, external message, commit or push.

## Observed run

[Result](calibration-10min-attempt1/result.json), [resource observer](calibration-10min-attempt1/coordinator.json), [summary](summary.json), [environment](environment.json). Real loopback HTTP/PostgreSQL/crypto/signing/publication worker/protected journal, with explicitly synthetic local custody. One tenant initially empty,1KiB data/event, fixed1event/s schedule,600seconds.600offered/attempted/accepted/committed/localpublication completions;0notaccepted,0pending. Exact acknowledged history/hash chain/protected trust and unchanged replay/conflicting-ID refusal verified after the window.

Client latency includes scheduled-arrival lateness through commit response: p50=18.835334ms,p95=26.107709ms,p99=28.580042ms. Errors would remain in attempted latency samples; unsent arrivals count as failures separately. Publication time is recorded per request separately; local custody is not independently retained AWS performance. No warmup excluded and no preexisting1000record reference dataset: this is a cold/growing small calibration, not B1.

Peak combined Go test-process RSS33.812MiB, sampled PostgreSQL Docker memory peak58.3MiB.117 resource samples,0reported thermal warnings. GoAPI/signer/worker/driver share one process; do not call this isolated service footprint or total laptop RAM. Docker stats is not summed PGprocessRSS. psCPU is an OS estimate, not integrated one-core proof. No direct temperature reading/absence-of-throttling guarantee. Actual host reports AppleM5/24GiB/10cores/macOS27.2.1arm64; Go1.26.0; cachedPG18.6;1CPU768MiB container/GoGOMAXPROCS1. fsync,synchronous_commit,full_page_writes remainedon. Exact UTC measurement start/end were not captured;600.059586s monotonic elapsed and artifact date are observed, not a fabricated UTC timeline.

## Validation and failures

[Attempt notes](attempt-notes.txt) preserve unstable Docker binding refusal and test-fixture corrections. Two-second smoke2 PASS. Metric quantile test race/compile PASS;5coordinator safety tests,4wrapper safety tests and2privacy selection tests PASS. [Final checks](final-checks.json): format/vet/build/tooling0. All source fingerprints and archive hashes checked. [Handoff compile](handoff-compile-check.txt) verifies extracted package compiles and runs quantile safety on Mac only.

No full race regression repeated after this test-only tooling increment, respecting the owner's shortened thermal/load scope; earlier full suite is not current proof. No independent performance reviewer executed: previous reviewer session reached usage limit. Root self-review/focused checks are not independent acceptance.

## Helper handoff

[Instructions](../../../../../handoff/windows-calibration/HANDOFF.md), [prompt](../../../../../handoff/windows-calibration/PROMPT.md), synthetic event/invoice/payment samples and literal financial oracle. The financial CSVs reproduce an existing correctness fixture; they are not part of the append calibration, bank statement processing or F1 performance evidence. Wrapper supports600second pilot and, with separate operator approval,3600second SAME1event/s run. It does not implement full10tenant10/s B1 or24h soak. Docker/WSL prerequisites checked against official documentation linked in instructions; actualWindowsWSL execution remains unverified.

Archive is local/ignored .local/phase64b/AuditProof-calibration-handoff.zip. [Manifest](handoff-manifest.json) records606216bytes/235entries at initial build; consult the actual manifest/hash, not this prose, if rebuilt. Explicit allowlist excludes docs,privateplanning,.git/.local/.aws/.agents/.codex and runtime data. Generated handoff AGENTS contains verification-only rules. Public synthetic signing test vectors remain intentionally included for compilation. This is private sharing preparation, not publication clearance of the repository. No upload or friend message sent.

## Cleanup and remaining work

[Cleanup](cleanup.json): owned new container+volume removed, all9baselinecontainers/9baselinevolumes preserved, private runtimeURL removed, shared cache/private plans preserved. Previously unidentified anonymous volume was absent from this run's baseline; no cause inferred and it was never selected for deletion. No service remains from this calibration.

Original B1 10/s60min/10tenants, B2 burst/concurrency/backlog/faults, F11000+1000 rows, isolated resource envelope, independentAWS timing, million-event export/report and24h soak remain NOT EXECUTED.10000event tenant/export limits remain enforced. Longer1/s run can compare that profile only, not satisfy those other targets. AWS/custody, strengthened graceful-exit and integrated release gates remain open.
