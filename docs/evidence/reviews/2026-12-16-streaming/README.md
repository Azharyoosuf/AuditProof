# Slice 1A/1B independent verification — 2026-12-16

Actor: Codex execution/integration, plus three separately spawned read-only reviewers (root cryptography; receipts/trust-state/signer/publication; PostgreSQL/HTTP). Reviewers made no edits and did not execute tests. This is verification of the uncommitted Slice 1A/1B changes over base `05b3a898bcbeab552ff304cfef48803f725c96b9`, not acceptance of Slice 2 or the full release. [Source fingerprints](source-manifest.json) identify the reviewed files before these evidence additions. No production code or existing tests changed during this review.

## Outcome: open correctness blocker

**BUG-054: copying an active exported ChainVerifier shares its mutable prefix map.** Ordinary Go assignment `b := *a` creates separate chain/hash counters but a shared `prefixes` map (`verify_stream.go:143`). Feeding valid different one-record chains into the two copies replaces the first verifier's captured commitment (`verify_stream.go:317`). Its Finish seals that other chain's prefix despite retaining its own head (`verify_stream.go:359`). An authentic signed checkpoint for B therefore passes VerifyCheckpointAgainstSummary against the summary of A; the pre-existing slice verifier correctly rejects it.

The reproduction uses no unsafe access, concurrency, forged signatures or service. The [deterministic expected-behavior regression](copy_verifier_repro_test.go.txt), executed through a temporary Go overlay without altering repository source, **fails under -race**. [Observed output](repro.log): sealed=true, chainValid=true, summaryHeadIsA=true, prefixHeadIsB=true, streamingAcceptsB=true, originalAcceptsB=false. A race detector pass does not prevent this sequential aliasing defect.

This is a public primitive correctness/security contract failure, not a demonstrated unauthenticated HTTP exploit. Current ledger code constructs its own pointer verifier; this review did not identify an HTTP route copying it. Fix before accepting the streaming primitive: remove shared mutable state between copies or detect/refuse copies at runtime. A lint-only noCopy marker or checking only the final head is insufficient for all earlier prefix boundaries. Preserve this negative case in permanent regression coverage when fixes are authorized. No fix was attempted in this test-only task.

The other two reviewers reported no additional material findings within their assigned paths. That is source review evidence, not proof of absence of all defects.

## Fresh checks and scope

Environment: pre-installed Go 1.27.4 darwin/arm64, existing go.mod target 1.26.0 unchanged, GOTOOLCHAIN=local and GOPROXY=off. No downloads or toolchain upgrades. This run does not establish Go 1.26 execution compatibility.

| Check | Actual result |
| --- | --- |
| `go test -p 1 -race -count=1 -json ./...` with the isolated PostgreSQL URL | Exit 0; 21 packages pass, 1,144 test/subtest pass events, zero existing-suite failures, 29 skips. |
| `go vet ./...` | Exit 0. |
| `go build ./...` | Exit 0. |
| `make tooling-test` | Exit 0. |
| `make finish-check` | Exit 0. |
| Focused gofmt listing and `git diff --check` | Clean. |
| Additional copied-verifier negative test via temporary overlay, `go test -race -count=1 -overlay <mapping> -run '^TestCopiedVerifierCannotAuthenticateOtherChain$' -v .` | FAIL, confirming BUG-054; existing root production/test files untouched. |

[Machine-readable results](results.json), [package/skip inventory](test-summary.json), and raw command output retained locally in `.local/verification-20261216-streaming/`. Pass-event counts include parent/subtests and are not independent-feature counts.

Skips: seven standalone child helpers exercised by their passing parent tests; one optional synthetic fixture generator; 21 genuinely unverified integration suites. The latter cover browser/Safari/UI, coordinated database restart, backup/restore/PITR, database TLS, Linux deployment and performance calibration. No AWS/independent-custody, heap/RSS, sustained-load or production-readiness claim. Existing default subprocess checks ran; coordinated opt-in database disruption tests were not enabled.

Route check: `/api/readiness` exists both at base 05b3a89 and in current source. Earlier conversational suggestion that it should be `/api/readyz` was incorrect; no route change is required.

## Fixture authorization and cleanup

Owner explicitly approved one cached PostgreSQL 18 fixture, temporary isolated data, random localhost port, 2 CPUs/768 MiB and temporary local HTTP/TLS servers for these checks/retests. [Fixture identity](fixture.json): cached image sha256:4ef4dbc939d61acea57712655ddb4b4ab27419c913f94cca0cd57cb3ea3c2280; actual PostgreSQL 18.6. Named task-owned container/volume, no image pull. Synthetic database only. Test credentials were held in the orchestration process environment, never written into evidence.

Container and volume removed in orchestration finally block; exact pre/post container-ID and volume-name inventories match ([before](inventory-before.json), [after](inventory-after.json)). All pre-existing resources preserved. No cloud operations, provisioning, global changes, commit or push. No fixture remains authorized/running after cleanup.

## Reproduce BUG-054 without editing source

Copy `copy_verifier_repro_test.go.txt` to a temporary path ending `_test.go`. Create a Go overlay JSON mapping an otherwise absent repository-root file `zz_codex_copy_verifier_repro_test.go` to that temporary file. Run the overlay command above from the repository root with GOTOOLCHAIN=local and GOPROXY=off. Expected result on this revision: test failure because the streaming checker accepts B while slice verification rejects B against A. This stored test is a reproduction artifact; it is not yet installed into the normal regression suite.
