# Linux/systemd shutdown rerun — December 26, 2026

**The old pre-health startup block did not recur. Two shutdown tests passed their stated oracles, with an important deadline limitation.** Ordinary in-flight draining passed; the held-request deadline case needed systemd SIGKILL after 15 seconds and did **not** establish API exit within its 10-second grace period. No production implementation was changed or full 6.4a closure claimed.

## Authority and fixture

Owner explicitly approved one disposable Ubuntu 24.04 arm64 guest, 1 CPU / 1 GiB / 8 GiB, guest-only PostgreSQL 18 installation if needed, at most 10 minutes including owned cleanup. No AWS, existing database, global host installation, unrelated resource mutation or publication. Root built current-source API and integration-test executables offline with Go 1.26.12 / CGO=0 / GOMAXPROCS=1; these are test artifacts, not frozen release binaries or a race-instrumented Linux run.

Actual environment: OrbStack LXC/shared Linux 7.2.12 kernel, systemd 255, PostgreSQL 18.7. Guest cgroup observations were 1 GiB memory and `cpu.max=100000 100000`. PostgreSQL reported fsync/synchronous_commit/full_page_writes on. These settings do not prove physical-power-loss durability.

Root prepared the fresh private coordinator and launcher, preserved all previous isolation checks and ran only `TestDeploymentInFlightShutdownPostgres` and `TestDeploymentShutdownDeadlinePostgres`. `handoff_independent_review` reviewed preflight constraints and final raw evidence read-only. Project review-fix-verify/release-check procedures were reused; no external security assessment/model independence or unseen effort/token metrics are claimed.

## Previous failure and harness corrections

[December 22 attempts](../../2026-12-22/linux-shutdown/README.md) remain unchanged. They failed before health with missing assertion diagnostics; no original triggering cause was proven. The fresh launcher adds named stages, bounded actual-process executable/all-four-UID/NoNewPrivs convergence and namespace return/stderr capture. It retains effective systemd isolation, config readability and original-path exclusion checks. Namespace absence requires exactly exit1 with empty stderr, not any command failure.

The coordinator reserves cleanup time, always attempts deletion of its exact generated guest, prevents automatic reruns and requires credential cleanup plus<=600-second guest lifecycle before reporting pass. Synthetic DB credentials pass through private files/stdin and were removed. These are scoped test-harness changes only; private copies and exact public reproduction text are distinct from product code. The earlier Type=simple pre-exec timing explanation remains a hypothesis rather than an established root cause.

## Observed results

| Check | Actual observation | Interpretation |
| --- | --- | --- |
| In-flight append/SIGTERM | PASS, 0.54s Go test; exact acknowledged append survives API restart/idempotent retry | Current-source reference-mode Linux normal draining observed |
| Normal stop and verification restart | Two units: Result=success, ExecMainCode=1, ExecMainStatus=0; stop observations 0.04245s/0.03911s | Actual normal exit of each exact process, not inferred from MainPID0 alone |
| Deliberately held SQL request/deadline | PASS of failure-classification oracle, 15.35s Go test; Go elapsed 15.140621239s/nonzero | Expected unsuccessful stop/no false clean-exit acceptance; **not** 10s graceful completion |
| Supervisor outcome for deadline | Result=timeout, ExecMainCode=2, ExecMainStatus=9; stop 15.044319118s | systemd forced SIGKILL at its15s limit; API total-exit bound remains unresolved |
| Effective/actual isolation | All 3 units show required policy, actual installed API executable, UID 999 in all 4 UID fields, NoNewPrivs 1, CapEff 0, readable relocated config and absent original private path | Reviewed fixture checks accepted actual process state; no isolation assertion bypass |
| Cleanup/budget | Guest lifecycle 71.744491s, active tests 15.928374s; total coordinator 134.366295s includes preceding builds | Within approved guest budget; no long/load test |
| Resource preservation | Owned guest and private fixture credentials removed; exact original 0-machine / 9-container / 9-volume baseline restored | No unrelated resource cleanup or credential retention |

[Go transcript](systemd-acceptance.txt), [systemd unit records](service-results.jsonl), [summary](results.json), [coordinator observations](coordinator.json), [guest identity](identity.txt), [installation/durability observations](install.txt). Build logs are retained separately. Unrelated resource names/IDs are replaced by counts and inventory hashes; synthetic owned process paths are retained. No passwords/DSNs/private keys/customer data are published.

[Coordinator reproduction](coordinator.py.txt), [launcher reproduction](launcher.py.txt). Reproduction requires new bounded authorization and fresh private fixture credentials; these historical text copies are not a command to start services. The recorded source map of 257 files and stage API/test/launcher hashes match the run's unchanged application inputs. The installed API hash matches its staged binary. The earlier uncommitted MFA-test extension predates this run; no production Go/SQL/module change occurred here.

## Review and remaining work

Independent review confirmed both Go passes/zero skips, all 3 actual-process/namespace observations, source/stage hashes and exact cleanup. It also confirmed the forced deadline classification. [Checksums](SHA256SUMS.json) bind this evidence's file bytes, not independent authenticity.

BUG-073 diagnostics are corrected in this reviewed rerun. The original failure mechanism remains unknown. The existing deadline test records the observed grace overrun; no fix to shutdown/cancellation/pool-close behavior was authorized or attempted. Hardened retained-mode/systemd in-flight/deadline acceptance, representative RPO/RTO, independent custody/recovery and physical/kernel/storage durability remain open. This reference-mode, non-MFA, same-guest PostgreSQL test is not those broader gates. No full suite, browser, security scan or load test ran.
