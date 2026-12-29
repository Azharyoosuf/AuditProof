# Dependency advisory remediation and CI verification

December 29, 2026. The owner authorized the focused dependency update, regression checks and commit/push; one disposable cached PostgreSQL18 fixture and temporary localhost/recovery tests were separately approved. Codex applied the update and ran the checks; an independent application-security agent reviewed compatibility, minimal transitive versions and notice bytes. No global compiler change, image download, AWS operation or customer data was involved.

## Cause and correction

The first hosted workflow stopped after its package scan returned module-level advisories against selected `golang.org/x/crypto v0.52.0`. The Go scanner completed successfully; our intentionally strict report gate returned3 for GO-2026-5932, GO-2026-6303, GO-2026-6354 and GO-2026-6355. Subsequent hosted test/build steps were skipped. No imported affected SSH/OpenPGP package or exploitable application path was established by these module-only findings.

Updated x/crypto to stable v0.59.0, which declares Go1.26.0 and is compatible with the pinned compiler1.26.12. Its required companion versions select x/sys0.50.0 and x/text0.44.0; x/text requires x/sync0.25.0. No other selected module, Go directive, application/SQL/frontend code, CI YAML, gate policy or gate test changed. Old go.sum entries are retained checksum history, not selected versions. The [upstream module](https://github.com/golang/crypto/blob/v0.59.0/go.mod) and [OpenPGP advisory](https://pkg.go.dev/vuln/GO-2026-5932) explain the version boundary; SSH advisories also precede this version.

The existing fail-closed advisory gate is the deterministic regression protection: the same selected source/configuration and database metadata produced scanner0/gate3 before and scanner0/gate0 after. No advisory allowlist, suppression, ignored exit, disabled check or fabricated clean report was introduced. The seven committed gate test methods passed through the tooling suite.

## Observed local results

- Both native darwin/arm64 and Linux/amd64 package scans: scanner0, strict gate0, zero findings. Actual reports identify Go1.26.12 and official vulnerability DB last-modified2026-12-16T21:59:06Z. These results are database/target-bound, not proof about unknown vulnerabilities or every build configuration.
- Local scanner caveat: the existing checker was built from cached upstreamv1.10.0 source; its module metadata says devel and emitted scanner_versionv0.0.0. This is not represented as a newly installed officialv1.10.0 binary. The hosted workflow installs its own pinned scanner; hosted results are recorded by GitHub separately.
- `make check`: formatting, vet and module verification pass.
- `go test -json -p 1 -race -count=1 ./...` with real disposable PostgreSQL18.6:24packages pass,1,345test/subtest passes,0failures,46skips. A separate migrated/restricted-role MFA lane then passes34test/subtest cases and covers11of those skipped cases. Its4other migration skips had already been exercised by the main suite. [Exact skip reconciliation](skips.json) retains35remaining opt-in/helper skips; these are not all executed acceptance tests.
- `make frontend-test tooling-test vault-template-test build signer-build vault-build publisher-build` and `go build ./...`:pass. Four current native binaries attest Go1.26.12 and the updated selected dependencies. Binary identities are local verification outputs, not published runnable releases.
- Linux/amd64 and Linux/arm64 full cross-builds pass. Cross-compilation is not platform-runtime verification; hosted CI uses PostgreSQL18.7, while this cached local fixture was18.6.
- The owned2CPU/768MiB fixture had no OOM/restart; container, named volume, temporary DSN and generated MFA test keys/config/credentials were removed. Unrelated container/volume inventory exactly matched baseline afterward.
- Thirty-six selected command-module graphs agree across darwin/arm64 and both Linux targets. Eight new LICENSE/PATENTS copies match upstream bytes; current notices describe the updated graph. The old manifest and versioned notices remain available for historical artifacts. Older twelve-candidate binaries have not silently acquired this update and must not be distributed as patched artifacts.

## Source and acceptance boundary

[Compiled source inputs](source-inputs.json), [dependency versions](dependencies.json), [observed steps](verification.json), [separate MFA results](mfa-verification.json), [native binary metadata](native-binaries.json) and before/after scan records bind this work to actual source and results. Local tests used the sanitized publication working copy based on0b1c8e8 plus the recorded dependency changes; its final commit identity comes from Git and the subsequent hosted workflow. Original private history and unrelated working changes are preserved.

At documentation capture, hosted verification is pending the authorized fix push. Check the [Actions runs](https://github.com/Azharyoosuf/AuditProof/actions) for the final commit rather than interpreting a local pass as a hosted pass. No browser/Safari/hardware-MFA, AWS/custody, load/soak, physical/PITR or final production acceptance is established. Remaining release gates stay open.
