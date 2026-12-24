# Phase7 local preparation —December21,2026

**Prepared local artifacts and documentation; no release acceptance.** Owner requested useful Phase7 work while6.4b/custody remain open. [Contract](../../../../PHASE7_RELEASE_CONTRACT.md), [demo](../../../../DEMO_WALKTHROUGH.md), [submission checklist](../../../SUBMISSION.md), [independent review](review.md).

## Completed portions

- Updated rootREADME to describe the actual self-hosted application and reusable library, correct runtime/toolchain, workflow and limits; removed obsolete other-project extraction instructions.
- Prepared a syntheticdemo operator guide with prerequisites, exact sample oracle and review/export/report boundaries. Pure `TestReleaseDemoLiteralOracle` passes with race instrumentation against the **actual copied sample inputs**:64000due/50000applied/14000netvariance/19000positive/5000overpaymentpaise and8reviewtargets. This is parser/matcher proof, not an executed UI/clean-install/reportdemo.
- Built API/offlineverifier, signer, publisher and vault commands for **darwin-arm64, linux-arm64, linux-amd64**:12binaries. Source/tooling/sample hashes255 unchanged during build, Go1.26.12, CGO0, trimpath, readonlymodules, networkdownloads disabled, GOMAXPROCS1. [Build log](build.txt), [manifest](build-manifest.json), [artifact checks](artifact-check.json). Checksums match all45per-targetfiles; samples byte-match sources; compiler/GOOS/GOARCH metadata verified. Exact candidates remain under ignored `.local/phase7-20261221/candidates/`, not published or archived/uploaded.
- Allowlisted candidate contents contain only fourbinaries, fourbuildlogs, threepublicsynthetic samples, buildmetadata, startup/status notes and checksums pertarget. No directory copy or private/runtime/customer data is selected. Source/dependency licensing and fullrepository/history privacy review remain owner gates; this allowlist is not a whole-repository secrets certification.
- Rechecked organizerpublicpage requirements; linkedGoogleForm inaccessible. No actual model/effort, workshopdeadline, eligibility ruling, publiclink reachability or successfulsubmission invented. Current EvidencePack navigation corrects stale latest-status links while preserving historical logs.

[Packaging4guards](packaging-unit.txt), [demo pure race](demo-oracle.txt), [frontend49tests](frontend.txt), [modules](modules.txt), [fixed format/vet/modules/tooling](checks-fixed.txt) pass. No new fullnative/realPG/browser/clean-install/securityscan run in this increment; the earlier same-day21package native-race result belongs to [6.4b](../../../phase6/2026-12-21/performance/README.md), and is not relabelled as new candidate runtime acceptance.

## Findings and preserved failures

BUG070: root's new packaging helper initially checked leaf symlinks but not an intermediate directory redirected into ignoredprivate files. A negative in-memory overlay reproduces copying **synthetic sentinels only** when the parent guard is removed; current guard refuses before copy.4unitguards pass, independently repeated. Initial strictguard rejected macOS /var alias in a tempfixture; canonicalizing the supplied root fixes that fixture case while continuing to reject project-internal redirects. No realsecret/productiondata was used or packaged. [Negative observation](parent-guard-negative.txt).

BUG071: first `make check` sent package directories to recursive gofmt, which descended into `.local/toolchains/go1.26.12/test` and rejected intentionally invalid Go compiler fixtures. [Actual failure](checks-before.txt) preserved. New `check_go_format.py` uses direct*.go files of registeredpackages, includes platform-suffixed/tests in those directories, preserves path arguments and rejects escapes/symlinks.2regressions and actual `make check tooling-test` pass. This is not evidence of a production compile defect. Artifact bytes/sourceGo did not change.

## Gates still open

7.1candidatefreeze,7.2clean-install/runtime verification, full7.3runnabledemo/packageacceptance, final7.4operator-command validation and7.5handoff/readiness remain pending. B2rejections/drain, original60min/largehistory/soak, independently administeredcustody, whole-sourceSSA and other recordedPhase6 gates remain open. Current manifests explicitly mark public_release_ready/runtime_verified false. No Phase7 completion, license choice, service/container/cloud/account change, global installation, commit/tag/push/publication or challenge submission occurred.
