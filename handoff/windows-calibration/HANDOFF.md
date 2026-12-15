# AuditProof synthetic calibration handoff

Prepared for a privately shared helper machine. This bundle intentionally excludes Git history, business/planning/evidence documents, .local, AWS credentials, customer data and private notes. Source/testing instructions do not constitute deployment readiness. No license or publication setting is changed.

## Environment and approval

Use Docker Desktop's supported Windows/WSL2 setup, Linux containers, a WSL Linux distribution and Go1.26 (tested project toolchain1.26.0), Python3. Record actual patches and architecture. Keep source under the Linux filesystem, e.g. ~/auditproof-calibration, rather than /mnt/c. Check free disk/RAM and power/cooling before load. A Windows laptop with a fan can still throttle or run out of memory.

Official setup references, checked2026-12-15: https://docs.docker.com/desktop/features/wsl/ and https://docs.docker.com/desktop/setup/install/windows-install/ . Follow current supported requirements; this project does not install WSL/Docker automatically. WSL/nativeWindows execution has not been verified on the owner's Mac.

The helper/agent must obtain operator approval before installing tools, downloading Go dependencies/image, starting containers or running sustained load. With approved installed Go/Python/Docker, inside WSL at extracted source root:

```sh
export GOTOOLCHAIN=local
export GOMAXPROCS=1
export GOFLAGS=-p=1
# Only with approval to download pinned dependencies:
go mod download
# Only with approval to fetch the explicit PostgreSQL major:
docker pull postgres:18
# Pure checks, no service startup:
python3 -m unittest discover -s scripts -p test_performance_calibration.py -v
go test -p 1 -race -count=1 -run '^TestCalibrationQuantiles$' ./internal/integration
# With explicit approval for the new fixture and600second load:
python3 scripts/run_calibration_fixture.py --approved-fixture --seconds 600 --output results/pilot
```

The command is also provided in RUN_COMMANDS.txt in copy-ready form. Wrapper uses a fresh labelled PG18 container/volume,1CPU768MiB, random fixed localhost port, temporary credentials, one Go execution thread and offline compilation from the preloaded modules. It does not touch existing databases/volumes or the owner's unrelated anonymous volume. Image must already be cached unless --allow-image-pull is separately approved. Stop and inspect any failure; never run docker prune.

After successful pilot review and separately approved longer run:

```sh
python3 scripts/run_calibration_fixture.py --approved-fixture --seconds 3600 --output results/one-hour
```

## What this measures

One tenant, initially empty,1KiB event data and fixed1event/s schedule.600seconds offers600 events;3600seconds offers3600. Each successful append traverses real HTTP/PostgreSQL checking, cryptographic signing, publication worker and protected local journal with synthetic custody transport. Late unsent arrivals and timeouts count as failures. Verify exact acknowledged history, valid chain/trust, empty pending queue and unchanged replay/conflicting-ID rejection.

Timing is uninstrumented by Go race; run correctness checks separately. API/signer/worker/driver are in one process, so RSS/CPU is combined and cannot establish isolated service budgets. PostgreSQL Dockerstats is sampled separately. pmset thermal observation is Mac-only; WSL needs operator/vendor thermal monitoring, and missing telemetry is not proof of cool operation. Stop if responsiveness, memory, disk or cooling become problematic. Coordinator stops combinedGoRSS>512MiB and bounded timeout; no hardware-temperature guarantee.

This does NOT satisfy original10event/s60min B1,10tenants, F11000+1000 financial profile, independentAWS anchoring, million-event export/report, productionhardware resource envelope or24h soak. Supported history caps remain10000events per tenant. Preserve those unexecuted targets.

## Return and cleanup

Review fixture-result.json for owned cleanup. Return only that file, measurement/{result.json,coordinator.json,go.txt,compile.txt}, software versions, actual hardware/resource allocation and notes on interruptions/thermal throttling. Review logs before sharing. No private fixture URLs/passwords, keys, env files or customer material. Runner attempts only its own uniquely named/labelled container+volume cleanup. A host crash can interrupt cleanup; inspect exact recorded creation context before deleting anything, never all containers/volumes.

The Go/Python coordinator were exercised on macOS+OrbStack; the WSL convenience wrapper is prepared and statically checked but not yet executed on Windows. Record any compatibility failure rather than patching security checks away. Input generation is built into TestPerformanceCalibration; sample-event.json is illustrative and contains only generated filler.

Financial samples sample-invoices.csv/sample-payments.csv and sample-financial-oracle.json reproduce the existing synthetic literal fixture, including intentional exceptions. They are separate from the append calibration; no bank-statement or three-way/cutoff extension is claimed.
