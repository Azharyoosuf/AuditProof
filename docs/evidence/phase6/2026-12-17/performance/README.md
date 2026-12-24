# Phase6.4b — current streaming-baseline calibration

December17,2026. The approved two-second smoke and ten-minute low-rate calibration passed. **This closes the bounded Mac calibration increment, not all Phase6.4b performance acceptance.** The other machine is not ready. No incremental trust implementation, history-limit increase, production-code change, AWS operation, download, global configuration change, commit or push was performed in this increment.

## Scope and measured result

[Contract](../../../../PHASE6_PERFORMANCE_CONTRACT.md), [summary](summary.json), [raw workload](calibration-10min/result.json), [resource observations](calibration-10min/coordinator.json), [environment](environment.json), [source fingerprints](source-hashes.json).

One tenant, initially empty,1KiB event data, fixed1event/s for600seconds; real localhost HTTP and cached PostgreSQL18.6, container1CPU/768MiB, GoGOMAXPROCS1. Runtime used the preinstalled Go1.27.4; go.mod remains minimum1.26.0 and no dependency/toolchain download was allowed. Workload UTC07:57:33.122516Z–08:07:33.177950Z on December17. No warmup excluded. Two bounded HTTP workers allow scheduled arrivals independently of serial signing/publication.

600offered,600attempted,600accepted,600committed and600locally retained; zero unsent/rejected/timeouts/transport errors or final pending work. Final checks verified exact acknowledged events, valid complete chain/local protected trust, replay without duplication and conflicting-ID rejection without history changes. Commit scheduled latency p95=22.422833ms/p99=24.5885ms. Scheduled-to-local-retained p95=146.838125ms; signer and publication-worker service times are separate observations. These are synthetic local-custody timings, not independentAWS retention-age proof.

120 resource observations: peak combined Go test-process RSS30.453125MiB, approximate peak PostgreSQL Docker-reported memory71.61MiB, PG data approximately66.14MiB. Zero reported thermal warnings; no resource stop triggered. API/driver/signer/worker share one Go process, so this is not per-service RSS or total laptop usage. ps CPU is an OS estimate, Docker memory is its own accounting, and pmset is not direct temperature measurement. Short-run memory observations do not establish leak freedom or a24h soak result.

The signing adapter calls current StreamVerify/AdvanceStream and actual signed receipt/checkpoint commit operations. It does not measure separately deployed signer CLI processes, startup, retry deployment or private-key custody. December15 remains historical evidence; changed toolchain/instrumentation prevents attributing timing differences solely to streaming.

## Harness corrections and review

The earlier arrival loop waited for signing/publication. The revised scheduler uses two HTTP workers and two queued requests independently of a serial publication worker; saturation/late arrivals count as failures. Replaced full-history test-helper signing with the current streaming signing operations. Added UTC boundaries, atomic progress, retained failure counters and partial results. Resource samples retain compact progress rather than repeatedly embedding all request samples.

BUG057 fixes rejection of valid randomly assigned localhost ports while preserving exact resolved-port, ownership, version and resource guards. BUG058 fixes the progress write/read race. [Attempts](attempt-notes.txt) preserve failed preflight/setup history; [bug record](../../../../verification/bug-regressions.md) names the regressions. Pure Go tests cover independent arrivals, bounded queue, quantiles and concurrent complete snapshots; Python covers invalid endpoints/ownership/resources, random binding, transient progress and stop thresholds. [Independent static review](independent-review.txt) found no material blocker. It explicitly leaves in-flight cancellation/publication-failure, reversed response order and timeout-persistence combinations as additional regression opportunities; reviewer did not run runtime checks.

[Final checks](final-checks.json) pass formatting, vet, build, tooling and the explicitly scoped real-PG race suite:21packages,1112test/subtest passes,18skips,0failures. [Scope validation](scope-validation.json) records excluded patterns; omitted tests are not counted as passes. The timed binary is non-race; correctness/race checks run outside the timing window. Root initially launched the unfiltered suite, overlooked its default process-kill recovery tests and stopped it after those cases executed. This exceeded the no-crash restriction and was disclosed to the owner. [Interrupted result](interrupted-checks.json) and raw interrupted-unfiltered-race.txt are retained; they are not a full-suite pass. The corrected race command excludes Recovery|Process|Restart|Crash|Kill|Deployment|Backup|Restore|PITR. No database/container crash, browser, restore, Linux deployment or cloud run was performed. Final acceptance here relies on the corrected non-crash subset, not fresh recovery coverage.

## Private helper handoff

[Instructions](../../../../../handoff/windows-calibration/HANDOFF.md), [prompt](../../../../../handoff/windows-calibration/PROMPT.md), [archive manifest](handoff-manifest.json). Ignored local archive: .local/phase64b/AuditProof-calibration-handoff-20261217.zip. All source hashes and excluded roots were checked. No docs/Git/private plans/runtime credentials/customer data are included; synthetic public test vectors remain. No message or upload was sent. Actual Windows/WSL execution remains unverified.

The helper can run a600second1Hz pilot, then a separately approved3600second SAME1Hz run. This is not a ready-made B1/multi-tenant/burst/soak driver. Operator must approve downloads, services and sustained load on that machine and return sanitized results plus cleanup proof.

## Remaining acceptance

Original B1 uniform10tenants/aggregate10Hz60min and its retained-history profiles; B2 burst/concurrency/backlog/fault profiles; F11000invoices+1000payments with persisted report/export/verification; separate-process resource budgets; independently administered AWS retention timing; million-event export/report and24h soak remain unverified here. Current10000-event/16MiB runtime bounds remain enforced; profiles exceeding them are blocked pending separately authorized design/implementation, not passed by this run. Preserve independent-custody, deployment/graceful-exit, security and release gates. Next work must distinguish bounded local completion from full6.4b acceptance.

[Cleanup](cleanup.json) confirms removal of the owned container, named volume and temporary DSN. Exact baseline inventory restored: all9existing containers and9existing volumes preserved. No fixture from this task remains. [Packaged-source check](handoff-check.json) passed compile/pure calibration race tests from an extracted archive on Mac; Windows/WSL remains unverified.
