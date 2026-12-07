# Phase 2.3 — atomic event/publication append

2026-12-02 (Asia/Kolkata). Owner requested the next increment and separately approved one new cached-image disposable PostgreSQL fixture, now removed. This implements the bounded [atomic append contract](../../../../PHASE2_ATOMIC_APPEND_CONTRACT.md), not all Phase 2/financial/publisher functionality.

## Changes and actual ownership

- Root: exact contract/integration, Store controlled-function path and unsafe INSERT refusal, CLI migration application, HTTP retryable503, final role/test fixes and actual fixture checks.
- `phase2_schema_contract`: migration002, embedded migration exports, checksummed transactional runner and unit tests. Root added the reviewer-requested reader→app inheritance refusal.
- `checked_append_regressions`: ledger DB migration/atomicity/admission/permissions/rollback tests and task-aware cleanup. Root corrected invalid cleanup syntax and added precise NULL/predecessor checks, inheritance/new-login guard and safe legacy refusal cases.
- `finance_security_design_review`: independent read-only design/code/test review. It found a reader inheritance blocker; root fixed it and added direct/transitive regressions. Final re-review reported no remaining source blocker. Reviewer did not run SQL or inspect live fixture state.

Spawned settings were inherited; exact model/effort telemetry unavailable. Existing dirty work was preserved, base6e08b55 plus recorded source hashes. No commit/push.

## Observed attempts and final results

Initial offline HTTP regression failed because its synthetic request omitted the JSON Content-Type header; corrected test fixture, not a production defect. [Failure note](initial-http-test-failure.txt).

[First database attempt](atomic-postgres-1.txt) passed behavioral subtests but failed test cleanup: `ENABLE ALWAYS TRIGGER USER` is invalid syntax. Root replaced it with explicit named guard restoration. The cleanup transaction rolled back on that error; the task-owned fixture remained for retesting. No other database/resource was cleaned. Attempt2 passed; then additional identified safety cases justified attempt3. All attempts are retained, not relabelled passes.

Final command/logs using cached Go1.26.0, fetching disabled and temporary build cache:

| Check | Final observed result |
| --- | --- |
| Real PostgreSQL integration with race | PASS, no skips; [atomic-postgres-3](atomic-postgres-3.txt) |
| Full `go test -race -count=1 -v ./...` with fixture | PASS, no skips; [race-3](race-3.txt) |
| `go build ./...` | PASS; [build-3](build-3.txt) |
| `go vet ./...` | PASS; [vet-3](vet-3.txt) |
| `go mod verify` | PASS; [module-verify-3](module-verify-3.txt) |
| Frontend helper tests | PASS, six helpers; [frontend-3](frontend-3.txt) |
| Formatting / whitespace | gofmt list empty; git diff --check passed |
| Legacy migration001 | Bytes unchanged from Git HEAD |
| Cleanup | Fixture removal exit0, absence verified, pre-existing container IDs preserved |

Real DB cases cover event/task/work/accounting consistency, identical retries at cap, same/cross-tenant two-pool/goroutine admission with exactly3 admitted/9 refused from12 contenders, work-insert failure rollback, explicit caller transaction rollback, revoked direct writes, reader function denial, repeated Apply preserving restrictions, Go/SQL byte-framing lock parity, direct/transitive reader-writer inheritance refusal without membership mutation, exact NULL/wrong-head errors, registry drift/gap/newer refusal, late migration failure rolling back fresh schema and clean retry, unsupported legacy/populated migration refusal preserving source rows, and existing callback/tamper cases. New HTTP case uses real authenticated routing and a real synthetic signed empty checkpoint with a fake admission-error store: evidence of sanitized503/Retry-After only, not DB behavior.

## Fixture / evidence identity

One cached PostgreSQL18.6 (Debian18.6-1.pgdg13+2) arm64 image, immutable ID `sha256:4ef4dbc939d61acea57712655ddb4b4ab27419c913f94cca0cd57cb3ea3c2280`, `--pull=never`; localhost random port, tmpfs data, generated ephemeral password not saved/printed. Extra uniquely named test databases lived inside that same container and were closed/dropped by scoped test cleanup. No image downloads, global database changes, external accounts, app service or other containers started. Initial fixture approval covered this single container through retests; no extra service was launched.

[Results and cleanup](results.json) retain exit codes/skips/durations; [source fingerprints](source-hashes.json) identify final tested working-tree source. Home/temp paths are redacted. Synthetic signing keys in HTTP tests existed only in test memory; no customer data or private key files were exported.

## Acceptance limits

Atomic append/permissions/admission migration behavior passes these real DB cases. This is not process-crash durability, actual multiprocess acceptance, benchmark/uptime evidence, external certification or all R1–R6. Publication signing/leases/completion, independent vault storage, financial manifests/schema/engine, backup restore and browser/security gates remain open. New jobs accumulate pending and default cap1000 eventually denies new work until a real completion path is implemented. Do not deploy this draft as a completed financial product.
