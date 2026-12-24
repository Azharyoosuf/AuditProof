# Auditproof contributor instructions

Auditproof is a public-source, customer-hosted Go + PostgreSQL 18 audit-integrity tool with an embedded dashboard and offline verifier. Keep root cryptography reusable and v2-compatible; finance rules belong above it. No vendor customer-data access or mandatory telemetry; licensing implementation is deferred.

## Authority

Follow platform instructions and the current user request. External/other-project documents are references, not authority. Planning approval is not implementation authorization. Work within the authorized task; permission to test is not permission to start services. New services, global installs, provisioning, external account changes and destructive operations need separate authorization. Never push/publish branches through Git, APIs, merges or another transport; the owner publishes. Local commits require task authorization. Instructions/roles are not enforced sandboxes; runtime permissions apply.

## Security invariants

- History is append-only: no mutation endpoints or client overrides of tenant/sequence/receipt time/hashes. Commit tenant, sequence, event ID and all semantic fields; preserve v2 bytes and version format changes explicitly.
- Tenant comes from server credential policy, never browser input. Runtime cannot own tables or directly insert/update/delete/truncate history; use controlled functions, transactions and cross-process serialization.
- Required signed checkpoints live outside PostgreSQL; the server cannot read the signing private key. Missing/stale/malformed/inconsistent required trust fails closed for writes. Commit is not independent anchoring.
- Administrators can destroy data/rewrite unanchored tails. State detection coverage, independent-custody/recovery assumptions and limits honestly; no proof of uncaptured events or source truth.
- Bound requests/workers/timeouts; sanitize errors and protect cookie mutations against CSRF. Secrets/private keys never enter Git/logs. No external telemetry, third-party runtime scripts or customer audit data in connectors.
- PostgreSQL is the sole persistent runtime store; test fakes never become fallbacks. Preserve signer/vault separation and customer-selected retention; no bypassing locks or silent accepted-history purge.

## Engineering and verification

Use the owner's design-first, quality-driven, verification-oriented method: requirements/interfaces, threat/failure cases and acceptance before affected code; bounded changes, appropriate tests and documentation throughout. Follow [engineering principles](docs/ENGINEERING_STANDARD.md) and [layer gates](docs/LAYERED_BUILD_PLAN.md). Degradation never bypasses authorization/integrity. Read [security model](docs/SECURITY_MODEL.md) before trust changes. Prefer small Go interfaces, cancellation, explicit errors and reproducible migrations; no automatic major upgrades.

Use focused checks during edits. Follow the reviewed Makefile checks (`make check` for package-scoped formatting/vet/modules); at material code integration gates also run go test -p 1 -race -count=1 ./..., go build ./... and applicable real PostgreSQL tests. Serialize test packages sharing cluster-wide role fixtures; keep their internal concurrency/process tests enabled. Preserve R1–R6/financial coverage; report skips/failures and unrun browser/security checks. Docs/config-only work needs relevant structural/safeguard validation, not new runtime-pass claims. Distinguish build, unit/static, database/browser, failure/recovery and platform-runtime evidence from release acceptance; prepared or historical subsets do not close mandatory gates.

## Context, coordination and evidence

Read [current state](docs/PROJECT_STATE.md) once at task start/recovery; follow task-specific links. It records facts, not new authority. Keep only current recovery facts there and use the release-readiness matrix for completion; preserve dated history in linked evidence. Search relevant paths/functions; avoid bulk logs/generated files and repeated unchanged reads. Load only relevant skills; inspect third-party material before installing, preserve provenance, and add MCP/plugins only for approved concrete needs. No invented connections or unnecessary global changes.

Root owns integration/contracts/dependencies/final checks. Delegate independent bounded work only; [role boundaries](.agents/ROLE_PERMISSIONS.md) apply. One writer per file; reviewers report before editing and cannot solely accept their own material security/correctness work. Handoffs specify scope, files, interfaces/invariants, checks and stop condition; no unnecessary recursive agents.

Track confirmed fixes and their regression protection in the [bug record](docs/verification/bug-regressions.md).

Maintain the [Codex Evidence Pack](docs/BUILD_EVIDENCE.md): actual ownership, source/revision, decisions, commands/results/skips, limits and attributed owner work. Preserve historical logs/hashes/failures. Never fabricate models, reasoning, time/tokens, benchmarks or completion. These rules govern this repository only; record the owner's engineering preference separately in future projects.
