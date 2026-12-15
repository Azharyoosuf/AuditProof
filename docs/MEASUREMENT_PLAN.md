# Measurement and acceptance test plan

Prepared 2026-12-01. Proposed experiments for REQUIREMENTS.md and IMPLEMENTATION_CONTRACT.md. No benchmark, load test, monitoring period, backup or fault injection has been run for this plan. All result cells remain NOT RUN. Performance numbers are project objectives, not published industry norms or observed results.

Financial-first extension: [FINANCIAL_RELEASE_PLAN.md](FINANCIAL_RELEASE_PLAN.md) adds FIN-01–06 and proposed F1 (1,000 invoice + 1,000 payment rows; <=10 s compute/persist; <=256 MiB worker RSS on reference host). These are new objectives, NOT RUN, and do not establish financial accuracy or scale. Preserve B0–B4 as applicable; record explicit scope/target revisions instead of silently dropping old goals.

## Reference profiles

| Profile | Proposed fixture / environment | Purpose |
| --- | --- | --- |
| B0 correctness | Isolated PostgreSQL 18, synthetic tenants, exact named small fixtures; deterministic data and failpoint synchronization | Reproduce invariants and failure boundaries, not benchmark speed under race instrumentation. |
| B1 interactive | Reference 2 vCPU/4 GiB host with SSD-backed durable PostgreSQL and Go processes; 10 tenants; 1 KiB data/event; 1,000 / 100,000 / 1,000,000 pre-existing records; 10 new events/s; 10 concurrent interactive clients; 60-min load period after explicit warmup | Target normal envelope. Run uniform-tenant and single-tenant contention separately. External vault/network, process isolation, receipt-write counts and latency are recorded. Hardware is a proposed reference, not allocated or a guaranteed minimum. |
| B2 burst / limits | B1 plus 50 events/s for 60 s, 50 concurrent writers, maximum legal payloads, oversized/rejected payloads, slow reads and backlog threshold transitions | No promised low latency at burst; preserve correctness, bounded resources and explicit rejection. Track recovery to normal load. Test mixed-size fixtures separately from 1 KiB goals. |
| B3 recovery / long history | 1-million-event fixture spanning >=one calendar year including empty and high-activity periods; independently retained checkpoints, archives and key recovery material; inject API/worker/signer/DB failures | Annual date handling, R1–R6, restore and full export/recompute. Synthetic year is not year-long uptime or continuous-year volume proof. |
| B4 soak | >=24 hours mixed healthy B1-rate/idle intervals, periodic reports/status probes, finite scheduled failures labelled separately | Detect leaks, queue growth and recovery problems. Report healthy and injected-fault intervals separately plus inclusive availability; short soak never establishes 30-day SLO. |

Record CPU model/architecture, OS, actual cgroup/container allocation, RAM, SSD/storage/fsync latency, compiler/build flags, PostgreSQL settings, dataset bytes/distribution, exact vault location/retention/key mode and network delay. Mark warm/cold caches and fixture-build duration separately. Do not run production data, attach to unknown databases or silently start services under planning authorization.

At 10 events/s a 24-hour soak creates 864,000 new events and potentially that many per-head retention operations; budget disk/storage requests and obtain authorization for actual resource usage before running. Use isolated short-retention synthetic storage where allowed; never silently set irreversible production WORM policies. Sampling or a local fake may test instrumentation but cannot establish production vault performance/retention targets.

## Experiment order and pass/fail mapping

| Case group | Experiment / oracle | Requirement linkage |
| --- | --- | --- |
| C-INPUT | Golden vectors; strict field limits and duplicate keys; invalid types/UTF-8/depth/JSON; protected-context overrides | FR-02; primitive compatibility/security |
| C-AUTH | Route×tenant×scope allow/deny table; invalid/revoked/expired credentials and sessions, cookie/CSRF/origin cases; user attribution claims | FR-01; NFR-13 |
| C-TX | Fail after each transaction stage; inspect committed event IDs/counts/sequence plus durable jobs; reject required trust failure and cancellation | FR-03; R1/R2; NFR-10 |
| C-CONC | Two independent processes/pools, same and different tenants, duplicate IDs, concurrent workers and publication; compare exact oracle set/order/head | FR-03/04/05; R3; NFR-02/05 |
| C-IDEM | Lost response after commit, restart and concurrent identical/conflicting retries; compare event bytes/time/sequence and job identity | FR-04; R1/R4 |
| C-PUB | Crash before/after signing/write/ack; unavailable/slow vault, retained object conflicts and count/age caps; reconcile actual signed receipt objects | FR-05; R1/R4; NFR-04/05 |
| C-TRUST | Signed inconsistent count/root/head, changed tenant/fields/key, truncated history, stale/future/older anchor, independently retained minimum sequence | FR-06; R6; NFR-13 |
| C-SOURCE | Source commit/outbox failure, delivery duplicate/outage, restart and backlog reconciliation using standalone sample | FR-08; R1/R4 |
| C-EXPORT | Stream million-event fixture, verify on separate machine/process with independently supplied trust, malformed/truncated/compressed bomb inputs | FR-07; R6; NFR-08/13 |
| C-REPORT | Fixed boundaries/snapshots, Jan 1/leap/year/clock changes, late delivery, empty periods, duplicate job/catch-up and immutable amendments; independently recompute | FR-09; NFR-09 |
| C-UI | Real login/search/pagination/download/error/empty flows, keyboard/focus, safe untrusted content; browser memory/profile | FR-10; NFR-03/12/13 |
| C-RECOVERY | Process restart preserving storage, then separate host-loss clean restore with backups/WAL and keys; compare evidence independently; corrupted and old backup cases | FR-11; R1/R5; NFR-10/11 |
| C-OPS | Independent clean install, readiness beyond ping, durable settings, private ports/roles/key mounts, fault-to-alert and dependency/security review | FR-12; NFR-12/13/14 |

After baseline build/targeted correctness, measure B1 before optimizing; then address demonstrated bottlenecks without changing integrity claims. Run meaningful adversarial checks per layer and combined R1–R6 against a named release candidate. Do not repeatedly run broad tests without new changes/failures or an unresolved acceptance question. Parallel processes must not share destructive fixture cleanup or disable triggers on another lane's dataset.

## Measurement definitions

- Use monotonic client clocks for durations; synchronized clocks or a single measurement observer for commit-to-anchor age. Record clock-skew assumptions; local timestamps are not trusted timestamping evidence.
- Capture latency histogram/sample counts, p50/p95/p99, offered/completed/rejected rates, errors/timeouts and pending-event age/count. Use a scheduled arrival rate rather than reducing offered load whenever the server slows; retain timed-out requests in failure counts. Keep load-generator resource usage outside the measured service budget.
- Sample process/cgroup CPU and memory each second; state one-core CPU units, peak/steady window and shared-memory accounting. Capture Go heap/goroutines, PostgreSQL connections/locks, disk/WAL growth and queue drain. Do not confuse Go heap with RSS or sum shared PostgreSQL pages repeatedly.
- For availability, preserve scheduled probe ledger, results and observer gaps per NFR-01. A green /healthz or in-process status alone is not a user-journey SLI. Keep read, ingestion and independent anchoring measurements separate.
- Backup reference approach: periodic base backups plus continuous independently retained WAL, with encrypted/key-recoverable configuration and actual restore verification. Proposed operational freshness goal: WAL/archive last-success age <=5 min to support the <=15 min RPO objective; a configuration knob alone is not recovery evidence. Full backups/checkpoints alone cannot reconstruct missing event data.
- Test RTO from declared incident to verified restored service, not simply PostgreSQL startup. State timestamps of final acknowledged/recoverable event and unavailable window. Safe rollback detection may prolong recovery; do not bypass it to meet RTO.

## Target-to-result register

Populate one row per run/metric, link its requirement and original target. Keep all failures and skipped/unavailable measurements visible. Do not overwrite targets after seeing results; revisions need a dated reason and approval.

| Run / revision | Profile / requirement | Original target | Observed result | Status | Evidence / limitations |
| --- | --- | --- | --- | --- | --- |
| Not executed | B1 / NFR-02 | p95 <=500 ms; p99 <=2 s; success >=99.5% at 10/s | No measurements | NOT RUN | Build/runtime baseline and isolated test environment required |
| Not executed | B1 / NFR-04 | >=99% anchored <=30 s | No measurements | NOT RUN | Real independently protected vault required |
| Not executed | B1 / NFR-06/07 | Go processes <=512 MiB; PG envelope <=1.5 GiB; steady total CPU <=1 core | No measurements | NOT RUN | Actual host and accounting required |
| Not executed | B3 / NFR-08/09 | Million-event export/verify/report stages <=5 min each | No measurements | NOT RUN | Streaming implementation and evidence fixture required |
| Not executed | B3 / NFR-10/11 | Restart loss=0 within surviving-storage assumptions; disaster RPO <=15 min, RTO <=60 min | No measurements | NOT RUN | Separate failure/restore experiments required |
| Not executed | B4 / NFR-01 | >=24-hour soak; 99.5% long-window objective separately tracked | No measurements | NOT RUN | 30-day/annual uptime cannot be inferred from short test |

Results must include command, actual compiler/database versions, revision plus dirty diff/source digest, seed, dataset size, traffic pattern, actual host, UTC start/end and local date context, redacted raw output, exit code, skips, implementer/reviewer and artefact links. Keep sensitive evidence/customer data out of public reports. Existing [validation register](evidence/VALIDATION.md) remains the factual summary; [reliability gates](RELIABILITY_ACCEPTANCE.md) remain mandatory.

## Small logical-restore observation —2026-12-14

[Phase6.3 final result](evidence/phase6/2026-12-14/backup-restore/restore-attempt3/result.json) records a184150-byte logical archive,8 acknowledged and8 recovered events, identical last-event timestamp2026-12-14T08:06:59.536634Z,0 lost snapshot-cohort events and3.672692seconds from declared incident through verified service/trust/recovered signing and financial/report CLI checks. Fixture: cachedPG18.6,2 CPU/768MiB container on this development host, fresh databases in the same cluster. Writes pause after the current snapshot. This is a bounded observation, **not** a B3/NFR-11 pass: global roles already exist; no post-backup-write RPO, million-event RTO, clean-host/off-host/encrypted/PITR recovery was measured. Original target rows above remain NOT RUN for those workloads.

## Owner-reduced fanless calibration —2026-12-15

[Observed result](evidence/phase6/2026-12-15/performance/summary.json):600seconds,1event/s,single initiallyemptytenant,1KiBdata;600offered/accepted/committed/localpublished and0pending/failures. Scheduledcommit p95=26.107709ms/p99=28.580042ms. CombinedGoAPI/signer/worker/testdriverpeakRSS33.812MiB; sampledPGDockerpeak58.3MiB.117samples/0reportedthermalwarnings, notactualtemperature/isolatedresourceacceptance. Syntheticcustody, actualAppleM5/24GiB/10cores/macOS27.2.1,Go1.26.0/PG18.6. ExactUTCwindow absent; monotonic600.059586s observed. This explicitowner-reducedprofile does NOT revise/pass originalB1/B2/F1/B3/B4targets. Larger/longer workloads and independent review remain required; no morelongload oncurrentMac. PreparedWSLhandoff is notWindowsruntimeproof.
