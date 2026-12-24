# Local 6.4a Linux shutdown checks — December 22, 2026

**FAILED / BLOCKED.** The guest fixture did not reach API health, so neither Linux/systemd in-flight draining nor shutdown deadline exhaustion was verified. Earlier native reference shutdown PASS is separate evidence and remains historical. No application implementation changed; no release/phase completion claim.

## Authorized scope and ownership

Owner explicitly approved one-at-a-time disposable Ubuntu24.04 guest,1CPU/1GiB/8GiB, guest-only PostgreSQL18 installation/downloads, temporary localhost services, controlled owned-process stop/restart and cleanup; active checks under ten minutes. Coordinator additionally capped the whole guest lifecycle to600seconds. No AWS, host installs, existing databases, commits or publication. Exact unrelated inventory preserved after each sequential attempt; no guest remains.

Root owned coordinator/launcher/execution/evidence; test engineer extended only `internal/integration/shutdown_acceptance_test.go` for prebuilt executable support and a separate deadline-exhaustion oracle. Independent release/reliability reviewer inspected preflight and final source/results. Review-fix-verify applied; not external/Astra participation. Builds use offline Go1.26.12 linux/arm64/CGO0/GOMAXPROCS1, guest systemd255/PG18.7, LXC/shared OrbStack kernel. Runtime limits1GiB and cpu.max100000/100000 observed. PG reports fsync/synchronous_commit/full_page_writes on.

Source hashes and stage binary/launcher identities are in per-attempt JSON. Final recorded source hashes all match current inputs, including migration SQL. HEAD05b3a89 plus dirty working tree; not a frozen Phase7 candidate. First attempt log mislabeled launcher digest as API; later log wording corrected, actual API digest always separately bound by stage manifest. No customer audit data or private keys are included in public evidence; unrelated resource identities replaced by counts/set hashes.

## Actual attempts

1. Isolation precheck rejected effective NoNewPrivileges=no, ProtectSystem=no, PrivateTmp=no despite base unit directives. Guest removed, baseline exact. This is a setup failure, not a shutdown-test failure or product security bypass.
2. Added per-unit zzzz-required.conf. Effective unit capture confirms the guest's `/run/systemd/system/service.d/zzz-lxc-service.conf` resets sandbox settings; per-unit override restored the required effective values. API process PID vanished before health; fixture failed. Guest removed, baseline exact.
3. Made original temporary path optional under PrivateTmp and added bounded startup journal capture. Required effective properties were true, but a subsequent identity/namespace bare assertion failed with an empty message before health in both tests. Journal only recorded unit start. This does not establish the cause or successful isolation. Guest removed, baseline exact; coordinator64.653seconds. No further guest retries after two materially different correction attempts.

[Final test transcript](attempt-3-systemd-acceptance.txt), [unit observations](attempt-3-service-results.jsonl), [coordinator](attempt-3.json). Earlier negative runs are preserved alongside them. Both requested test cases failed before health; zero shutdown acceptance passes/skips in this run. Installed service/DB packages and compiled artifacts are setup/build evidence only.

## Findings and next action

BUG-072: corrected local fixture precedence mistake; deterministic effective-property assertions caught the unsafe setup before acceptance. Final effective settings improved but whole runtime remains unverified.

BUG-073 OPEN: launcher serializes bare AssertionError as an empty string and does not capture named stages, proc UID/NNP fields or namespace command return/stderr. Independent review narrowed final failure to those assertions. Immediate process checks after Type=simple startup could sample pre-exec/pre-sandbox state; **hypothesis only**. Next attempt must add explicit diagnostic stages and bounded actual-process readiness/PID-executable convergence, retaining every isolation assertion. Do not weaken checks to obtain a pass.

Root stopped this fixture fix path under the review workflow retry rule. No production defect was established or repaired. The deadline test was authored/compiled but never reached its oracle. Normal vs forced15s systemd termination therefore remains unclassified; no grace-period success is claimed.

## Final checks and remaining limits

Go formatting empty; `go vet ./internal/integration`, Python syntax, `make finish-check` and `git diff --check` PASS. These do not overcome failed runtime acceptance. No full suite/scanner/browser/load rerun. Independent final review agrees FAILED/BLOCKED and confirms cleanup.

Local Linux in-flight/deadline checks remain open, alongside AWS custody/recovery, hardened retained deployment, representative operational RPO/RTO and physical/kernel/fsync durability. Shared-kernel process tests cannot prove physical failure. New service execution needs appropriate bounded authorization; no fixture is kept running.
