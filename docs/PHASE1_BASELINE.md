# Phase 1 baseline and handoff

2026-12-01 (Asia/Kolkata). Owner authorized Phase 1, not the whole product implementation. This report records inspected source and actual baseline checks; no benchmark, production deployment or mandatory release gate is inferred from package passes.

## Five-part status

| Part | Result | Remaining boundary |
| --- | --- | --- |
| 1. Draft inventory | Completed | Existing code is a draft; matrix below identifies missing components. |
| 2. Contract/acceptance review | Baseline reviewed; internal corrections recorded in PHASE1_CONTRACT_DECISIONS.md | Receipt/trust envelope canonical vectors are a phase 3 prerequisite before signing implementation. External storage/retention particulars cannot be fabricated. |
| 3. Test environment | Completed for baseline: isolated caches, cached Go toolchains and owner-approved disposable PostgreSQL fixture | Existing OrbStack started with approval; cached PostgreSQL 18.6 used by immutable image ID, no pull/install. Fixture removed; existing container IDs preserved. Independent vault environment remains a phase 3 prerequisite. |
| 4. Targets/measurement design | Requirements/workloads/case mappings prepared | Numeric values are objectives, not measured performance, recovery or uptime. |
| 5. Baseline verification | Build, vet, available race tests, module hashes, frontend helpers and separately run real DB integration passed; formatting corrected | Initial no-DB runs retain their explicit skip. Existing DB suite exercises Append, not checked-append/publication contracts; HTTP/evidence/browser/vulnerability/recovery/soak evidence still missing. |

The five-part Phase 1 baseline is complete within its stated scope. Real DB baseline became available after separate owner approval; initial skips are preserved rather than relabelled. Contract review findings and later-phase specifications remain in PHASE1_CONTRACT_DECISIONS.md. This is not a verified product or automatic Phase 2 authorization; checked-append SQL/publication/recovery contracts still require their own tests.

## Actual environment and source

- Local macOS arm64; installed Go 1.27.4 and Node v26.13.1. Cached Go 1.26.0 toolchain discovered and executed directly, without download/install. Target compatibility check does not endorse the old 1.26.0 patch for production; select a supported maintenance patch deliberately before release.
- Git base HEAD: 6e08b559e4ad9857554a11f53845401287b8b191 plus uncommitted planning/governance documents and the earlier partial checked-append change. No new commit or remote write.
- Source change in this Phase 1 execution: gofmt only in cmd/auditproof/main.go. The partial AppendChecked change already existed before this run; it was compiled, not newly implemented here.
- Build cache and raw checks used an isolated temporary directory. GOTOOLCHAIN=local, GOPROXY=off and GOSUMDB=off prevented implicit dependency/toolchain fetching; all dependencies came from existing cache. `go mod verify` separately passed.
- Both build commands exited 0 but emitted a nonfatal denied write to the original module stat-cache path. Preserve that warning in evidence; writable build cache fixed the earlier compilation blocker but did not make global module-cache paths writable. This does not constitute a new dependency installation.
- Initially no AUDITPROOF_TEST_DATABASE_URL was configured (presence checked without printing secrets); Docker daemon/socket was absent and psql/pg_config were not on PATH. Owner then explicitly approved the isolated fixture. The existing OrbStack app was started, and cached PostgreSQL 18.6 ran on a random localhost-only port with ephemeral data and generated test-only password. Docker operations required approved sandbox escalation for its socket; no application server or external vault was started.
- The fixture integration process used a writable temporary module cache copied from six existing dependencies, with proxy/toolchain fetching disabled. No global dependency/toolchain install, image pull, account change or cloud resource was performed. Only the task fixture was removed; OrbStack remains running as started with approval, and pre-existing containers/images were preserved.
- Existing CI workflow targets Go 1.26.x, Node 22 and PostgreSQL 18.7. Workflow presence is not a hosted CI result; local Node 26 helper pass does not establish Node 22 compatibility. Application uses no Node runtime in deployment.

## Observed checks

| Check | Actual result | Scope |
| --- | --- | --- |
| Go 1.27.4 `go build ./...` | PASS, exit 0 with module stat-cache warning | All packages compile including CLI/store interface. |
| Go 1.27.4 `go vet ./...` | PASS | Static vet checks, not a full security review. |
| Go 1.27.4 `go test -race -count=1 -v ./...` | PASS for executed checks; PostgreSQL integration SKIP | 62 PASS result lines including subtests; not 62 independently designed top-level cases. |
| Cached Go 1.26.0 build/vet/race | PASS for executed checks; same PostgreSQL integration SKIP and build warning | Direct target-series compatibility; no release-readiness claim. |
| `go mod verify` | PASS | Cached dependency files match recorded module hashes; not a vulnerability scan. |
| `node --test web/helpers_test.mjs` | PASS, 6 tests | Helper logic only; no browser execution. |
| Formatting | Initial cmd/auditproof/main.go discrepancy; gofmt applied | Final formatting gate is recorded separately in evidence. |
| Real PostgreSQL integration, Go 1.26.0 + cached PostgreSQL 18.6 | PASS, parent plus 5 subtests, no skips in that separate run | Two-pool append, retry/conflict, tenant/pagination, runtime mutation denial and privileged-tamper rejection. Not multi-process or checked-append/outbox validation. |
| Final `make check` under cached Go 1.26.0 | PASS, exit 0 with module stat-cache warning | Formatting, vet and module verification; raw log retained. |

Historical full-build failure is superseded as a compilation result, not erased. Checked-append SQL behaviour, callback isolation, loss-response/crash recovery and atomic publication work are still unverified or not implemented. Test output explicitly reports no test files for cmd/auditproof, internal/httpapi, internal/evidence and migrations.

## Inventory and ordered backlog

| Section | Present in draft | Gaps / assigned phase |
| --- | --- | --- |
| Root integrity | Hash chain, Merkle/epoch/checkpoint policy functions and regression/fuzz seed tests | Literal complete-event compatibility vectors, receipt protocol and independent acceptance: phases 2–3. |
| Ledger/migrations | Tenant advisory lock, event ordering, validation/idempotency, append-only roles/guards, partial checked append | DB validation, callback isolation, atomic publication jobs/admission and controlled append: phase 2. |
| Signer/evidence | CLI latest-history checkpoint signing and local no-clobber files; historical export verifier | No independently protected adapter, receipt-per-head catch-up, retention confirmation, stable accepted-state custody/rotation/reconciliation: phase 3. |
| HTTP/access | Tenant reader/writer tokens, sessions/CSRF/origin checks and events/status/export routes | Named human/machine permissions, live revocation, strict outer duplicate/UTF-8 decoding, required client IDs, 202/status/error contracts: phase 4. |
| Integration | Generic service routes, no complete standalone capture example | Durable source outbox/retries/reconciliation example: phase 4. GrantSupport remains unrelated. |
| Reports | Monthly epoch primitive only | No scheduler/jobs/calendar settings/report versions/manifests/downloads: phase 5. |
| UI | Embedded local assets, safe text rendering, paginated requests, six helper tests | Browser keeps growing loaded-event array; search only loaded data; incorrect missing/stale label precedence; optional/oversized ID input and nonexistent admin UI role. Server search, bounded pages, real API fixtures/accessibility/report views: phase 5. |
| Operations | Dockerfile/Compose/CI/CLI/bootstrap scripts | Independent custody demonstration, clean setup/recovery, security scans, measured NFRs and release packaging: phases 6–7; existing resources not evidence of success. |

## Approved database-environment action — executed and cleaned

Project instructions distinguish permission to test from permission to start services. Owner explicitly selected approval for the bounded fixture after the plan was prepared. Execution followed these bounds:

1. Start the already installed OrbStack Docker runtime only if approved; no new runtime/database installation.
2. Inspect a locally cached PostgreSQL 18 image, record its immutable image ID and actual server version. No pull; stop if no matching cached image exists.
3. Start one uniquely named disposable container, e.g. auditproof-phase1-pg18-20261201, with a random localhost-only port, isolated ephemeral data, a generated test-only password and fresh test database. Do not reuse existing containers/volumes or customer URLs.
4. Pass its URL only to the integration-test subprocess; retain redacted output, including every skip/failure. Run the existing integration suite, not benchmark/restore workloads or production migrations.
5. Remove only this task's container/data on completion. Preserve all pre-existing resources. No global daemon shutdown or unrelated image/volume cleanup.

Current tests intentionally disable guards for owned-fixture cleanup and privileged tampering; they ran only in this disposable environment. Real DB passes establish existing cases only; new checked-append/publication cases remain phase 2 work. Vault backend and retention creation need their own concrete deployment approval and cannot be replaced by this local database setup. Exact image/version/cleanup result is in the baseline evidence metadata; the earlier daemon startup/cache warnings remain recorded.

See [contract decisions](PHASE1_CONTRACT_DECISIONS.md), [requirements](REQUIREMENTS.md), [measurement plan](MEASUREMENT_PLAN.md), [validation register](evidence/VALIDATION.md) and [baseline evidence](evidence/phase1/2026-12-01/README.md).

## Reproduce the baseline

Select an already installed/cached compiler deliberately and record `go version` and `node --version`. With existing dependencies available, the non-service checks can run using a writable temporary build cache and fetching disabled:

```sh
export GOCACHE="$(mktemp -d /tmp/auditproof-go-cache.XXXXXX)"
export GOTOOLCHAIN=local
export GOPROXY=off
export GOSUMDB=off
go build ./...
make check
go test -race -count=1 -v ./...
node --test web/helpers_test.mjs
```

These settings affect the current shell only, not global Go configuration. Existing shared module-cache metadata may still emit the recorded warning; to isolate that too, copy the exact cached go.mod dependency sources and download metadata into a writable temporary GOMODCACHE, as the approved DB fixture did. Do not fetch or install silently if dependencies/toolchain are absent.

The initial all-package command skips the DB test when no URL exists. After explicitly approving a fresh isolated database as above, pass its admin URL through the process environment without printing/storing credentials and run `make integration`. Never reuse a production/admin URL or a shared development DB for this test: its migration and privileged-tamper cleanup are intentionally invasive. Record image ID, actual server version, every result/skip and fixture cleanup. Container startup, image downloads and external vault changes are not authorized just by these reproduction instructions.
