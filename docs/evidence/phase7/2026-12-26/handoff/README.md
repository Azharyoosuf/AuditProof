# Fresh-checkout handoff corrections — December 26, 2026

Owner requested fixes to the preceding onboarding review. Base commit: `dd66a47dafd350c383e26481c1ec1da133d27cfc`; changes here are uncommitted and bound by the accompanying source manifest. This is documentation and offline preparation-tool verification, **not a clean installation, service launch or release acceptance**.

## Scope and ownership

Observable success: one ordered source-checkout guide identifies prerequisites, current migration009, customer-provided inputs, restricted identities, MFA sequencing, retained bootstrap files and worker supervision; linked runbooks agree. Canonical preparation must use the existing encoders, preserve fixture bytes and reject invalid/noninitial inputs without emitting an artifact. The helper must not sign, access the database/cloud or change trust semantics.

Root used `auditproof-release-check` and `review-fix-verify`, integrated the guide, offline helper/tests, access/signer/publication/README/submission links and evidence. `handoff_doc_updates` owned six existing migration/deployment/toolchain/demo/calibration documents. `handoff_independent_review` independently inspected the helper and complete documentation, ran focused offline helper tests and checked final corrections. These are internal agents, not an external audit or provider-independent assessment. No model/effort/token/cost totals are inferred.

## Corrections and preserved boundaries

- [Getting started](../../../../GETTING_STARTED.md) is the ordered source-checkout entry point; personal ignored compiler/cache/runtime files are not prerequisites shipped in Git. Current Go1.26.12, schema009 and platform/mode distinctions replace misleading current-version directions; dated historical evidence remains unchanged.
- `scripts/prepare-trust-inputs` generates only an initial public keyring or extracts a genesis receipt/initial state from signer JSON envelopes using the existing strict decoders/encoders. Output is canonical with no terminal newline. It is not an installer, key rotation tool, signer, source authenticator or custody verifier. Operators independently review/pin the public inputs; the publisher retains its existing verification and storage readback.
- Storage/configuration preparation precedes freshness-limited cycle1 signing. Uncertain/stale bootstrap state requires protocol reconciliation, not overwritten journals, new keys, rollback or relaxed freshness.
- MFA realm/key/policy preparation precedes API startup; browser enrollment/separate login follows startup. Readiness bearer CLI is unavailable in required mode; the guide specifies the authenticated cookie/session route and keeps liveness separate. A targeted existing test now covers human/legacy bearer rejection on `/api/readiness`.
- Current machine scopes and retained API adoption are described accurately. Windows calibration is explicitly a test handoff rather than the installer. Submission instructions distinguish repository/evidence/runnable-release links and unknown form fields; no new external requirements or publication is claimed.

## Checks actually run

All Go checks used `.local/toolchains/go1.26.12/bin`, `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off`, `GOCACHE=/private/tmp/auditproof-mfa-go-cache`, `GOMAXPROCS=1`.

| Check | Observed result |
| --- | --- |
| `go test -v -race -count=1 ./scripts/prepare-trust-inputs` | PASS: 4 parent tests and 12 subtests, no skips. Existing literal keyring/state/receipt bytes match; publisher's decoder rejects the original outer envelope; malformed, oversized, later-state and wrong-key inputs emit no output. |
| Independent `go test -count=1 ./scripts/prepare-trust-inputs` | PASS, independently executed before final documentation review. |
| `make check` | PASS: project formatting, repository vet and module verification. |
| `go build ./...` | Exit0; nonfatal sandbox warning prevented a module stat-cache metadata write outside the workspace. No toolchain/module download or permission workaround was used. This is a build result, not execution of the four services. |
| Selected document links and shell syntax | PASS: [structural results](structural-checks.json), 13 entry/runbook documents, 120 relative file targets and 24 shell blocks. Shell blocks were parsed with `bash -n`, not executed. URL availability and Markdown section anchors are outside this check. |
| `git diff --check`, `make finish-check` | PASS at the integration check; final report records any later changes. |

The readiness regression result and final identity checks are recorded in [final checks](final-checks.json). [Source hashes](source-sha256.json) bind selected final files. Original test/protocol fixtures are reused; no live keys, credentials or customer data are included.

## Independent review and remaining work

The reviewer found and root corrected draft freshness ordering, MFA readiness authentication, MFA enrollment timing, stale signer wording and incomplete machine scope documentation. Final documentation review reported no remaining in-scope blocker; reviewed guide SHA256: `9d6e4e2d9717921e62213a5012e026583d0250f5f066c4b677b7aeb6bae165a4`.

No services/containers, DB migrations, AWS calls, downloads, global changes, commits or pushes were performed. No full race/browser/recovery/load suite was rerun: the runtime application is unchanged and those suites require separate environments/authorization. Complete fresh-install execution, TLS/authenticator/platform runtime, live retained bootstrap/supervision and all existing mandatory release gates remain open in the [readiness matrix](../../../../RELEASE_READINESS.md). Do not transfer historical passes to a newly frozen candidate.
