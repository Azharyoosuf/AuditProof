# Phase6.4b — bounded performance results,2026-12-21

**F1 and short B1 pass; B2 failed/incomplete. Full6.4b remains OPEN.** [Summary](summary.json), [coordinator/cleanup](coordinator.json), [resource observations](resource-observations.json), [environment](environment.json), [selected source identity](source-sha256.json), [independent review](review.md).

Owner separately approved one cachedPG18 container1CPU/768MiB/randomlocalhost port, isolated new labelled volume/local test processes, <=10min aggregate active workload and stated stops. Patched project-localGo1.26.12, cachedPG18.6 and GOMAXPROCS1 were used. Actual workload wall259.979s; no resource abort. No cloud/download/majorupgrade/production/schema/dependency/global change, deliberate crash, commit or push.

| Lane | Actual result |
| --- | --- |
|2second1Hz smoke |2/2 acknowledged/committed/locally retained; replay/conflict/history oracle passes. |
| F1 |1000 invoice+1000 payment originals imported/finalized and persisted;2000 literal result rows, INR100000.00 due and paid, zero variance/overpayment/exceptions. Actual report stays unapproved/not_assessed. Report/run exports independently recomputed by libraries and both actual offline CLI commands, with minimal CLI environment. Reconciliationcompute/persist0.23296425s meets <=10s in this fixture. |
| Short B1 |120s scheduled arrivals, aggregate10events/sec/10distincttenants sharing one database/1KiB payloads/10HTTPworkers.1200offered/attempted/acknowledged/verified/locallyretained,0unsent/rejected/timeouts/finalpending. Per-tenant120events; exact bytes/IDs/sequence/head/publication/replay/conflict pass. Scheduledcommit p95=76.857458ms,p99=96.0825ms;100%offeredacceptance meets short-window thresholds. Original60minute acceptance remains false. |
| B2 burst |60s50events/sec/50HTTPworkers/one fresh tenant database.3000scheduled=1380acknowledged+1529rejected+91unsent. Rejections:1528HTTP503 and1HTTP409;0transport errors/timeouts. Publication did not drain before120s context expired. Final history/receipt/pending/replay checks **did not run**, so this is not a burst correctness/recovery pass. Rejection response problem types and final pending counts were not captured; exact denial/bottleneck cause and durable final outcomes remain unverified. |

[F1 stages](f1/result.json), [B1 exact results](b1-short/result.json), [B2 failure](b2-burst/result.json), [B2 command output](b2-burst/go.txt). B2 latency distribution includes rejected responses and must not be marketed as successful-commit latency. Late/unsent arrivals remain in offered denominators. One attempted post-run count observation refused because the owned container had already been removed; no database was reached and it supplies no additional evidence.

## Resources and verification

Observed process-tree GoRSS peaks: smoke22.094MiB,F138.641MiB,B134.313MiB,B254.422MiB; samples3/3/127/119 respectively. These are sampled combined process values, not continuous peaks or separate deployed-service budgets. PG Docker memory/CPU, disk, connection/lock/WAL observations are separate. Fsync/synchronous_commit/full_page_writes all on. No reported thermal warning; telemetry is not proof of chip temperature or absence of throttling. This Mac/fixture is not the reference2vCPU4GiB deployment.

Before live execution, independent review corrected new test-tool defects: status classification (BUG067), independent deadline/resource abort (BUG068), and post-completion final publication scan (BUG069). Five Python guard tests independently pass; Go pure scheduler/literal-finance/oracle checks pass with race instrumentation. No production optimization was attempted from an unprofiled hypothesis. [Final native serial race](full-race-no-db.txt) passes21packages with DB/load/cloud/browser/recovery opt-ins absent; the real-PG timing lanes above were non-race. Vet/build/tooling/format/finish checks pass. Historical/source-only findings and the actual runtime B2 failure remain recorded.

## Cleanup and remaining work

Owned container, labelled volume and temporary compiled binaries removed; original9containers/9volumes preserved, matching before/after inventory digests. No new startup permission survives cleanup; no existing database or anonymous volume was selected. Private runtime inventories/build artifacts remain ignored where retained; shared tool cache is preserved.

Next: bounded diagnosis of B2 rejection types, admission/pending and signed/publication service times, then an explicitly budgeted recovery observation. Do not remove backpressure/durability/trust checks, raise capacities or silently enlarge the60s drain window to manufacture a pass. A subsequent run needs separate fixture/workload approval. Original60minute B1, larger-history/year workloads,24h soak, separately deployed resource budgets, independently administered AWS retention timing, and full6.4b acceptance remain unverified. F1's all-balanced synthetic data does not establish every financial edge case or professional audit assurance.

## Earlier preparation

# Phase6.4b resumed —2026-12-21

Preparation only; no new performance workload or service has started. Owner paused for AWS support and subsequently explicitly resumed6.4b. [Prepared bounded increment](../../../../PHASE6_PERFORMANCE_CONTRACT.md#december21-bounded-acceptance-increment--prepared-startup-pending).

Earlier same-day preflight is reused: cachedpostgres18image SHA4ef4dbc939d61acea57712655ddb4b4ab27419c913f94cca0cd57cb3ea3c2280 present; project-localGo1.26.12 available. Pure calibration dispatch/quantile/atomic-snapshot race checks PASS1.691s, and9Python safety tests PASS. These are instrumentation results, not measured application throughput. The initial sandboxDocker-socket refusal was resolved by authorized read-only image inspection; no image download/containerstart occurred.

Existing harness implements only1Hz/singletenant calibration. Short B1, B2 and F1 lanes require bounded tooling extensions and actual realPG/HTTP acceptance; no pass is claimed. Separate fixture and changed short-burst workload approval is pending underAGENTS.md. No AWS/CI/browser/crash/longrun/globaltool/commit/push action authorized by this preparation. The original60min/largehistory/24h and independentcustody requirements remain open.
