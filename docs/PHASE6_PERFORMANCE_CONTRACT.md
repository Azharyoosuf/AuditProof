# Phase6.4b performance, resource and soak contract

## Current status — December 21, 2026

December 21 F1 and short B1 passed: 1,000 invoices + 1,000 payments, and 1,200/1,200 verified/locally retained events across ten tenants. B2 failed its 120s context before final durability/drain checks: 1,380 acknowledgements, 1,529 rejections, 91 unsent of 3,000 scheduled. Denial cause and final pending state remain unknown. Original long-run/large-history/soak targets remain open. Earlier startup/results-pending wording below describes dated preparation, not current completion. See the [release readiness matrix](RELEASE_READINESS.md) for current gate status and evidence. This documentation consolidation runs no tests and grants no service or account authority.

## Original contract and dated amendments

The requirements and dated observations below are preserved; historical preparation statements are not current acceptance.

Owner requested start after6.4a. Design-first preparation only until separately approved fixture startup/load. No production data, AWS, downloads/global tooling, anonymous-volume mutation, commit or push. Preserve private plans and existing work. Original requirements and workloads in MEASUREMENT_PLAN.md remain authoritative targets, not measured results.

## Baseline and limits

Existing retained HTTP/publication snapshots enforce10000events/16MiB per tenant; shared encoded bundles8MiB; financial/report exports also bound10000. Source references: internal/httpapi/retained.go, internal/ledger/reader.go, publication_queue.go, finance_export.go, report_snapshot.go and internal/publication/bundle.go. Do not bypass these controls or rotate/purge histories to claim a large-history pass. B1 uniform10tenant smallhistory60min can fit; same-tenant10/s60min, larger profiles/million events and24h continuous10tenant10/s exceed supported history limits. Establish and report expected limit behavior rather than run known impossible profiles for hours. Keep targets unchanged and mark blocked/not met where applicable.

## Measured increments

1. Pure instrumentation verification before load: open-loop scheduled arrivals, fixed deterministic seed and unique request IDs, bounded50workers/queue/request deadlines, offered/attempted/completed/accepted/rejected/timeout counts, warmup excluded explicitly, p50/p95/p99 from actual attempt observations. Unsent saturated arrivals stay failures; no coordinated-omission or dropping timeouts from success denominator. Duration uses monotonic clocks.
2. Real isolated PG18 small calibration then B1 uniform10tenants/1KiB events/aggregate10events-sec for60min only when approved resource budget and calibration permit. Match exact expected committed event IDs/order/count/head and atomic publication work. B1 commit p95<=500ms/p99<=2s/eligible success>=99.5% unchanged. Local synthetic custody publication age is not independentAWS NFR04 performance proof.
3. Same-tenant contention and B2 burst50events-sec60s/50concurrent writers; duplicate/conflicting IDs and oversized rejections; deliberate test-only custody outage/backlog cap and recovery drain with no false anchored success. Stop on predetermined source/history/storage bounds; test rejection explicitly at cap. Do not compare intentionally rejected requests to healthy eligible throughput as success.
4. F1 synthetic1000invoices+1000payments, exact known totals/matches and actual persisted/report/export/offlineverify workflow. Target<=10scompute/persist andworkerRSS<=256MiB remains a target; identify measured stages/currency/versions/fixture. Do not use a timer around a pure helper to imply complete pipeline performance.
5. Resource samples eachsecond: API/signer/worker processRSS/CPU separate from driver, PGcgroup process/memory/CPU separate, Goheap/goroutines and DBconnections/locks/pendingcounts/disk/WAL as available. CPU100%=onecore, report peak/steady/startup separately and sharedmemory accounting. macOSdevelopmenthost +container is not automatically reference2vCPU/4GiB Linuxhost. Record unavailable statistics and actual allocation.
6. Short endurance/calibration observes leak/backlog signals but is not B4>=24h proof. Full24h and million-event workloads remain blocked by currenthistory bounds unless separately designed scalable changes are approved and verified; do not silently reduce original targets. A long test requires explicit time/storage/workload authorization, not merely OrbStack running.

## Failure, review and acceptance

Meaningful correctness oracles accompany timing; accepted events cannot disappear and replay cannot duplicate state. Abort unsafe resource use, identity changes or deadline overruns, retain partial failures and clean only owned fixtures. No deliberate database/VMkill in initial performance envelope. Performance fixes need reproduced bottleneck, bounded compatible changes/regressions and independent final review. Never remove cryptographic verification or durable fsync to improve numbers. Fullsource gates at material integration, focused checks during edits. Record actual source fingerprints/tools/commands/timing/skips/limitations in EvidencePack. Existing AWS/custody/gracefulexit and release gates remain open. Independent reviewer availability must be stated honestly.

## Proposed initial authorization envelope

One cachedpostgres18container,2CPUs/1.5GiB, isolated labelled temporary volume/random127port; temporary localhostHTTP/TLS and bounded API/signer/worker/test processes. Synthetic data only, no downloads/cloud/existing databases. At most90minutes total active load including60min healthy uniform smallhistory run and bounded burst/calibration; up to2GiB owned fixture disk, stop before supported per-tenant history cap except explicit rejection check. Sample-only short endurance; no24h job. Final cleanup includes only this new fixture, never the unconfirmed anonymous volume. Approve separately before startup. Exact live commands and calibrated bounds must be recorded before each run.

## Owner-approved fanless calibration revision —2026-12-15

Owner reduced current machine's active load to10minutes and plans longer runs on another machine. Currentprofile: one tenant initially empty,1event/s/1KiB event data,600scheduled events, one Go execution thread and1CPU/768MiB cachedPG18. A2second harness smoke check precedes the window. Native API/signer/worker/driver share one process; memory/CPU combined, PG sampled separately. Monitor5second intervals, stop combinedGoRSS>512MiB or reported thermal warning/CPU speed limit<80percent; telemetry absence is not temperature proof. No longrun/24h task on currentlaptop. B1 original10/s60min/10tenant and financial/largehistory/soak targets remain unexecuted, not revised downward. Windows/WSL helper handoff contains only allowlisted source and synthetic samples, no Git/history/privateplanning/runtimecredentials; source handoff is not evidence of Windows compatibility. No external message or upload authorized.

## Streaming-baseline rerun —2026-12-17

Owner renewed the same bounded fixture/smoke/ten-minute authorization; no other machine is ready. Reuse the current verified streaming implementation without implementing incremental trust or increasing history limits. Independent scheduled arrivals use two HTTP workers and a two-slot request queue; signing/publication runs serially alongside them. Late or saturated arrivals remain explicit unsent failures. The in-process signer adapter uses StreamVerify/AdvanceStream and actual signed receipt/checkpoint commits; it is not CLI/deployment/custody performance proof. Scheduled-to-retention latency is distinct from signer and worker service times. Persist partial observations atomically, record UTC workload boundaries, and retain monitor-triggering samples. Resource summaries omit repeated full event-sample arrays. Preserve the December15 results as historical measurements; toolchain and harness changes prevent attributing differences solely to streaming.

## December21 bounded acceptance increment — prepared, startup pending

Owner resumed6.4b while AWS project support is pending. The existing low-rate measurements remain historical passes. Use patched project-local Go1.26.12 and the already cached PG18 image; no compiler/dependency/image downloads. No cloud access is needed. Production limits, durability and integrity checks stay unchanged.

Proposed current-Mac envelope, requiring separate approval: one new labelled PG18 container/volume,1CPU/768MiB, random127.0.0.1port, GoGOMAXPROCS1 and temporary localhostHTTP/TLS processes. At most10minutes aggregate active workload, with independent cancellation/monitoring. Stop GoRSS>512MiB, fixturedata>2GiB, reportedthermalwarning or CPUspeedlimit<80percent. Remove only owned fixtures/session files; preserve all existing resources. No crash/restart/destructive fault, global change, AWS operation, commit or push.

| Lane | Proposed workload and observable success |
| --- | --- |
| Preparation/smoke | Check exact fixture ownership/allocation and run a two-second smoke. Compile/timing runs use non-race binaries; pure/race checks run separately. |
| Short B1 observation | Up to120seconds, aggregate10scheduled1KiB events/sec across10tenants, bounded10HTTPworkers/queue. Report scheduled/offered/attempted/accepted/rejected/unsent/timeouts and p95/p99; compare acknowledged bytes/IDs/per-tenant sequence, final history and actual locally retained state. This does not replace the original60minute B1. |
| B2 burst | Up to60seconds at50scheduled events/sec with at most50HTTPworkers/queuedrequests. Keep unsent arrivals/failures in the denominator. Report all backpressure separately, validate every acknowledged event and bounded recovery/drain; duplicates/conflicts must preserve exact history. No low-latency pass is promised at burst. |
| F1 finance |1000invoices+1000payments with literal expected totals/classifications, actual import/finalize/reconciliation persistence/report/export/offline verification. Measure stages separately: <=10s applies to reconciliationcompute/persist; setup/import/report/export remain separately timed. Reports remain unapproved unless an actual authorized approval workflow occurs. No bank/AI/intake extensions. |

The existing coordinator supports only1tenant/1Hz and twoHTTPworkers; it must not be relabelled as the new B1/B2/F1 driver. Extend only test/tooling modules, preserving the old calibration and source/financial semantics, with independent correctness/safety review and regression protection for confirmed bugs. Bound the entire increment and retain partial failures. If a lane cannot finish within the approved envelope, stop/report incomplete rather than raising limits or starting a longer run.

Measure Goheap/goroutines/DBconnections/backlog and RSS/CPU/disk/WAL where available. In-process service timings/resource totals cannot establish separately deployed process budgets; record that limitation. Longer B1, larger retained-history profiles,24hour soak, representative operational recovery, separate-service resource budgets and independently administered AWS latency remain open. No same-tenant history reset/purge or capacity increase to manufacture a pass.

December21 authorization follow-up: owner explicitly approved the proposed fixture/workloads (“go”) after the scoped request. Root may start one cachedPG18 fixture1CPU768MiB/temporarylocalHTTP-TLS/isolatedvolume and run the bounded10min aggregate increment with the stated stops, then remove only owned resources. Sequence:2secondsmoke, F1, shortB1, B2. Independent timer aborts only owned workload processgroups; this safety abort is not a crash/recovery acceptance test. No AWS/download/global/existingdatabase/commit/push permission follows. Source review and pure safety/fixture tests pass; live results pending.


December23 preference update: owner is willing to run approximately one-hour testing on the current Mac later, superseding the earlier personal ten-minute preference. No workload or fixture is started by this decision; agree on concrete CPU/memory/thermal/disk stops, workload and cleanup before execution. Existing short runs retain their original scope, and original large-history/24-hour/separate-service targets remain open. Prior consumed fixture authorization is not renewed. Phase7 is the current priority.
