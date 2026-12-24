---
name: auditproof-release-check
description: Validate an Auditproof runnable release and produce truthful public build-challenge evidence.
---

Read docs/PROJECT_STATE.md and docs/RELEASE_READINESS.md first, then relevant sections of docs/BUILD_EVIDENCE.md, docs/SECURITY_MODEL.md, README.md and .agents/ROLE_PERMISSIONS.md. Load historical logs only as needed. Identify revision plus working-tree/candidate content; HEAD alone does not bind local edits. Preserve acceptance requirements and historical failures.

Distinguish authorized preparation from complete release acceptance. At material release integration gates run reviewed `make check` (package-scoped formatting/vet/module verification), `go test -p 1 -race -count=1 ./...`, `go build ./...`, Node frontend/tooling checks and applicable isolated PostgreSQL 18 checks. Serialize packages sharing cluster-wide role fixtures; retain internal concurrency tests. Follow docs/SECURITY_TOOLCHAIN.md for reviewed patches; no automatic installs/upgrades.

Inspect selectors/opt-ins first. Services, destructive/recovery/load tests and cloud operations need separately authorized scope, budgets, stop conditions and owned-resource cleanup. Record unauthorized/unavailable checks as not run; do not claim full acceptance from exclusions. Test fakes never replace runtime PostgreSQL proof.

Validate fresh setup, app-role rejection, signer private-key isolation, export/independent offline verification, real user/browser workflows, relevant recovery and supported-platform execution. Cross-compilation proves builds, not runtime. Run installed/available vulnerability scanners within approved limits; record exact tool/artifact versions, failures and incomplete analysis. Do not silently install integrations.

Bind mandatory gates to one identified final candidate. Historical passes and unit/static subsets do not replace candidate-specific DB/browser/security/recovery evidence. Record outcomes/skips/limits in the readiness matrix and Evidence Pack. Distinguish observed work, plans and external requirements. Never invent model/effort/time/tokens/eligibility claims.

Inspect release contents and applicable repository history for keys, credentials, environment/runtime data and private plans; preserve provenance/license notices. Do not publish/push through any transport, upload evidence, deploy publicly, select a license or submit the challenge. Publication remains owner-only.
