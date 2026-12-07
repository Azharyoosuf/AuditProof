# Phase 2 start — 2026-12-02

Subsequent increment: [checked-append snapshot isolation](checked-append/README.md) now records separately approved real PostgreSQL checks, old-behaviour failure reproduction and passing fixed tests. The initial skipped/no-fixture results below remain historical; they are not overwritten.

Owner instructed "lets start" following completed financial planning and frontend-tool review. This increment installed the two selected project-local skills, verified a basic existing-browser path, specified persistence design and added offline event compatibility tests. It does not complete Phase 2 or introduce a financial engine/DB migration.

## Ownership and reviewed changes

- Root: pinned skill installation/license/provenance, local headless smoke, authorization/evidence updates, integration and independent hash/check runs.
- `phase2_schema_contract`: docs/PHASE2_PERSISTENCE_CONTRACT.md only, specifying proposed schema/roles/atomicity and needed migration transition. No SQL execution.
- `phase2_event_vectors`: internal/ledger/event_vectors_test.go and testdata/event_vectors.json only; four literal compatibility chain cases, independent Python framing oracle and offline Go tests. No production code changed by this lane.
- `finance_security_design_review`: independent read-only review of both lanes, no blocking flaw reported at this increment's scope. Root incorporated its FK-order/predecessor-sequence clarification. No runtime certification claimed.

All spawned agents inherited settings; exact model/reasoning telemetry is unavailable. Existing dirty source/docs were preserved. Git base is 6e08b559e4ad9857554a11f53845401287b8b191 plus working-tree changes, including the earlier partial checked-append code. No commit/push.

## Observed results

Root used cached Go 1.26.0, an isolated temporary GOCACHE and `GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off`. AUDITPROOF_TEST_DATABASE_URL was explicitly unset; no production/customer URL or service used.

| Check | Result / limits |
| --- | --- |
| `go build ./...` | PASS; [build log](build.txt) |
| `go vet ./...` | PASS; [vet log](vet.txt) |
| `go test -race -count=1 -v ./...` | PASS for executed tests; real PostgreSQL integration explicitly SKIP; [race log](race.txt) |
| `node --test web/helpers_test.mjs` | PASS, helper logic only; [frontend log](frontend.txt) |
| Root Python fixed-hash recomputation | PASS for every literal event hash using independent hashlib/uint32-BE UTF-8 framing, including predecessor chain |
| Installed skill integrity | All three upstream skill/catalog Git blob IDs matched; MIT license and per-folder PROVENANCE.json saved, revision cdc447ac47ade70daa931b5134a56f9ba0b26e95 |
| Browser smoke | Initial sandbox invocation failed exit -6. Approved escalated existing Chrome 158.0.8127.89 exited 0 and rendered synthetic local JavaScript; nonfatal display/allocator warnings. [Recorded scope](browser-smoke.json). No real app/browser-API/accessibility verification. |
| Role TOML / whitespace | Agent TOML parsed; `git diff --check` passed |

[Check exit codes/skips](results.json) and [source hashes](source-hashes.json) identify this increment's observed evidence. Logs have home/temp paths redacted. Helpers are not browser tests. Literal event vectors are not financial manifest vectors or SQL timestamp roundtrip evidence.

## Still required

Checked-append callback isolation; exact controlled-write/event-task/admission migrations and functions; manifest format vectors; financial schema implementation; cross-process PostgreSQL transaction/permission/idempotency/crash acceptance. New services require separate authorization. No app server, PostgreSQL fixture, cloud vault, new browser dependency or MCP was started/installed here.

Frontend skills are now installed for selection on the next user turn. Referenced sibling skills are not automatically installed. Chrome smoke establishes a possible local headless path only; Playwright is not installed or claimed available. Actual dashboard/security/backup/recovery/performance/release gates remain unverified.
