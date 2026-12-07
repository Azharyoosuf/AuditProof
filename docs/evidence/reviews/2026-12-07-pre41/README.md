# Pre-4.1 current-code review — 2026-12-07

**Outcome: not cleared yet. Five findings remain open; no product fixes made.** Existing regression checks pass, but new bounded reproductions expose missing regression coverage. Recommended next increment is scoped fixes and their regressions before Phase4.1, rather than adding feature code or broad cosmetic refactoring. This report is review evidence, not release acceptance.

## Scope, skills and independence

Reviewed the current working tree through Phase3.5, including relevant staged/unstaged/untracked files, against base `6e08b559e4ad9857554a11f53845401287b8b191`; not just the committed base. [117 source fingerprints](source-hashes.json) matched before and after checks. Only review artifacts were added. No product, migration, dependency, instruction, historical evidence or bug-ledger edits; no commit/push. Proposed finding IDs below are review-local, ready to enter the established validation/regression record during authorized fixes.

Applied installed `review-fix-verify`, `auditproof-integrity-review`, `postgres-append-only` and dashboard QA guidance as relevant. No installed `deslop` skill appeared in the available catalog/discovered local skill paths; none was run or installed. Generic generated-code concerns were reviewed directly. No skill/model/token/cache-saving metrics were fabricated.

Three distinct read-only reviewers formed source assessments independently: `pre41_integrity_review` (root cryptography/receipts/trust/signer/publication), `pre41_database_review` (ledger/migrations/financial storage), `pre41_application_review` (HTTP/auth/CLI/dashboard/deployment). Root ran fresh checks/reproductions and reconciled findings. Reviewers made no edits and ran no services/tests/cloud operations. This is internal agent review, not external security certification.

## Findings and proposed regression protection

### REVIEW41-01 — P2: browser submission silently changes audit data

Locations: [helpers.mjs:14](../../../../web/public/helpers.mjs#L14), [app.js:284](../../../../web/public/app.js#L284), submission serialization at line288.

`parseEventData` parses user input into JavaScript numbers, then the append handler serializes it again. Executing the actual helper yields `9007199254740993` → `9007199254740992`, `1.0` → `1`, and duplicate keys → last key only. This happens before the server can preserve numeric lexemes or reject duplicate keys. For audit capture, the committed payload can differ from what the user entered. [Observed helper outputs](ui-reproduction.json). No actual browser or HTTP append was claimed for this reproduction; production submission callsite confirms use of these bytes.

Recommended fix: preserve raw JSON data through submission, validating without lossy conversion or explicitly rejecting unsupported input. Regression must capture real submitted request bytes for large integers/number lexemes/duplicate keys and assert exact preservation or explicit rejection; also verify server acceptance/rejection. Do not silently normalize to different semantic input.

### REVIEW41-02 — P2: app/reader startup misses switchable privileged role membership

Locations: [store.go:95](../../../../internal/ledger/store.go#L95), [reader.go:21](../../../../internal/ledger/reader.go#L21). Publisher already has a privileged-membership scan in its constructor.

In a separately created disposable database, grant each restricted login membership in a separate SUPERUSER role using `INHERIT FALSE, SET TRUE`. `ledger.New` and `NewReader` accept both logins, although the same credentials can `SET ROLE` into superuser, disable fixture-table immutable triggers and truncate fixture history. [Final reproduction](role-reproduction.txt), [harness](role_repro.go.txt). This requires an operator/admin misgrant: it is a fail-closed credential-validation defect, not unauthenticated remote privilege escalation or a claim of preventing a hostile DBA.

Initial probes left all/dependent immutable triggers enabled and truncate was correctly rejected; [first](role-reproduction-first.txt), [second](role-reproduction-second.txt). Final probe explicitly disabled triggers on all tables in its new isolated database after elevation and truncate succeeded. All probe databases/roles were dropped; final fixture removed. No real customer/history data was changed.

Recommended fix: consistently reject direct and reachable switchable/inherited privileged capability roles in app/reader constructors, including relevant role flags and role graph paths. Add direct/transitive SET-only membership negatives while preserving supported restricted logins and publisher separation. Do not weaken immutable guards or change migration bytes for this fix.

### REVIEW41-03 — P2: extreme tree size hangs exported Merkle verifier

Location: [merkle.go:223](../../../../merkle.go#L223), reachable from exported `VerifyInclusionProofAt` at line163.

`k<<1` overflows for sufficiently large positive `int` tree sizes and eventually loops with `k==0`. Calling the exported verifier with index0 and `math.MaxInt` requires no large allocation. A compiled subprocess entered the verifier and timed out after2s, then was killed by the bounded harness. [Observation](core-reproduction.json), [call](core_repro.go.txt). Root source analysis establishes the nonterminating loop, rather than treating elapsed time alone as proof.

Pre-existing in unchanged core source; no current production HTTP caller was found for this exported function. Lower immediate product exposure, but should be corrected in this reusable library. Use an overflow-safe split computation and test `math.MaxInt` plus the boundary above the largest representable positive split. Preserve v2 bytes and ordinary proof behavior.

### REVIEW41-04 — P3: dashboard loses actionable API errors

Location: [helpers.mjs:40](../../../../web/public/helpers.mjs#L40), server `problem` response at [server.go:463](../../../../internal/httpapi/server.go#L463).

The API emits `{type,title,status}` but `readableError` ignores `title`. Conflicts/trust failures/backpressure appear only as generic HTTP status messages. Actual helper returned `Request failed (409).` for a problem object carrying the conflict title; see [output](ui-reproduction.json). Retest with the server's actual problem shape and a safe human-readable title while preserving sanitized errors.

### REVIEW41-05 — P3: “Recent events” displays an old page beyond100 events

Locations: [app.js:177](../../../../web/public/app.js#L177), [app.js:190](../../../../web/public/app.js#L190).

Reset fetches `after=0&limit=100`; API lists ascending events, then overview shows the last5 of that first page. A synthetic101event fixture executing the actual `loadEvents` function displayed sequences100–96 and omitted101. [Observation](recent-reproduction.json), [harness](recent_repro.mjs). This is a function-level pagination reproduction with a synthetic API, not a browser/real API end-to-end run. Source traces confirm the ascending server contract. Use a bounded newest-events query/view or label the widget honestly; regression should append beyond100, refresh, and check recent history and pagination together.

## Current verification and limitations

[Command inventory](checks.json): formatting (empty output), vet, full realPG `go test -p 1 -race -count=1 -v ./...`, build, module verification,7Nodehelpers,10hooktests,7templatechecks and finish-check all pass. [Race log](race-postgres.txt), [skips](skips.json). Four standalone child helpers skip while parents execute their subprocesses. The dedicated database-crash/restart case was **not rerun**; its guard skipped without the separately coordinated destructive harness. Prior December4 results remain historical evidence, not a new restart claim.

Owner separately approved cachedPG18 with isolated temporary data/random localhost port and temporary localhost HTTP/TLS fixtures. Actual server18.6, cachedGo1.26.0, offline dependencies; no new installs/downloads/AWS calls. Only the named labelled fixture was removed; all9priorcontainers preserved; [cleanup](cleanup.json). Reproduction child processes and local test listeners terminated. Credentials/private fixture inventory remain in ignored `.local/pre41-review`, not public artifacts.

No full browser, mobile/a11y screenshots, deployed ingress/TLS/mount validation, actual AWS interoperability, backup restore or performance/security stress test was executed. Application concurrency/CPU abuse resistance remains an unverified hardening concern, not a demonstrated sixth finding. Phase3.3 independent custody, cold-start/pin attribution and full R1–R6 candidate gates remain deferred/open as previously documented. Absent Phase4 identities/import/matcher and Phase5 UI/reporting features were not misclassified as completed-scope bugs.

## Code-quality assessment

No material cleanup-only architectural rewrite is justified by this review. Small package-local validation helpers and explicit error handling should stay unless a concrete defect requires change. Existing compressed SQL validation expressions make review harder; preserve checksummed migrations and apply clearer formatting to future migrations. The five findings are behavior/regression gaps, not evidence that a broad “deslop” rewrite is needed. Fix them narrowly, add meaningful failing-before/passing-after protection, obtain separate verification, then reassess Phase4.1 readiness.
