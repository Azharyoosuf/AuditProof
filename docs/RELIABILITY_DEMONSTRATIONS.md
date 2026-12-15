# Reliability demonstrations and repeat procedure

Phase6.2 targets bounded current-code R1–R4 demonstrations. [Contract](PHASE6_RELIABILITY_CONTRACT.md), [actual evidence](evidence/phase6/2026-12-13/reliability/README.md) and [mandatory release gates](RELIABILITY_ACCEPTANCE.md) describe scope and limits. These procedures create synthetic databases and roles and deliberately kill test processes. Run them only with the separately approved disposable environment. A running OrbStack does not itself authorize this work.

## Existing versus added coverage

Existing tests cover application event transactions, crossprocess append/retries, publisher crashes around durable boundaries, signing results, finance import/run/review/approval processdeath and database recovery. Phase6.2 adds schedule registration, capture batches, initial reports, amendments and issue-due command processdeath. Alltable snapshots include reports and operational state, not only event counts.

Precommit tests stop after real post-write trust/history validation, then SIGKILL only the owned child. A new connection must see the exact prior schema state. Postcommit tests stop after Store commit before handler response and verify exact committed identities on recovery. These are actual restricted child processes using production handlers/stores with test-only boundary wrappers. They are not a deployed production API outage or host power-loss demonstration.

Registration and explicit report commands have requestID/replay semantics. Capture and issue-due are advancing ticks. Repeating a capture may legitimately process the next periods. Repeating issue-due must preserve existing report identities and process only any remaining captures. Do not force those endpoints into identical response semantics or call them exactly-once real-world capture.

## Focused checks

With private AUDITPROOF_TEST_DATABASE_URL set to the approved fixture, cached Go dependencies and listener/process permissions:

```sh
go test -p 1 -race -count=1 -v \
  -run '^TestReportCommand(ProcessRecovery|CrossProcessConcurrency)$' ./internal/integration
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_reliability_recovery.py -v
```

The Python unit tests operate mocked fixture metadata, not Docker or services. They also run under make tooling-test. New child helpers skip standalone and are exercised by their parent tests.

## Controlled database restart

The owner-controlled fixture must have a full selected containerID, PostgreSQL18, label auditproof.fixture=phase62, one dedicated writable volume mounted at /var/lib/postgresql with that same label, and one explicit fixed127.0.0.1 port binding chosen randomly before tests. The private base URL targets only that port and the postgres control database. Reject all extra query options, including blank values. The coordinator refuses unlabelled/foreign resources, changed ports, extra mounts and exited children.

Use a fresh output directory for each invocation:

```sh
python3 scripts/verify_reliability_recovery.py \
  --container-id FULL_64_HEX_OWNED_CONTAINER_ID \
  --lane publication --output /private/tmp/auditproof-publication-new
```

Run the financial and report lanes separately using --lane financial or --lane report. Never overlap DB-restart lanes with each other or other DB tests. The coordinator validates ownership again before kill/start, waits for the exact ready/down/outage-checked/restarted handshake, restarts the same volume/port and propagates both test and orchestration errors. It writes validated endpoint metadata before signalling restart for legacy harness compatibility. It cannot run arbitrary commands supplied by markers.

The coordinator does not create or delete resources. On a failed crash sequence it attempts to restart only the selected owned fixture and keeps the run failed. Root/operator must inspect failed results, stop remaining owned processes and clean up only the approved fixture/volume. Never point it at existing business databases. Preserve failed output directories rather than replacing their logs with a passing retry.

## State oracles and limitations

Database fsync, synchronous_commit and full_page_writes must be on. The new report restart case compares exact committed schema8 snapshots, preserved original sources/reports, a pending amendment and its frozen signer result. It verifies rollback of another tentative report, accepted-request replay, fresh-pool recovery and source-built offline verification using public trust and a checkpoint matched to the protected local journal. Full exports stay byte-identical across restart only while the retained checkpoint stays unchanged. Publishing a later report legitimately expands proof envelopes; original manifests remain immutable and the expanded proofs must verify.

This does not demonstrate storage-controller/power failure, independently administered custody, full cluster/global-role/key disaster recovery, backup restoration, liveAWS deployment, production isolation, throughput or uptime. R5backup/restore and R6security remain separate gates. Test custody is the existing synthetic local adapter. Scope does not authorize new production hooks or mutation endpoints.

Run relevant final regression gates and identify source hashes before completion. Record workload/case counts, expected and observed state, failure mechanism, test skips, independent review and cleanup in the Evidence Pack. Production fixes require reproduced defects, deterministic regression protection and final independent acceptance.
