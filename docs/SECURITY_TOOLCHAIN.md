# Security-patched build toolchain

The project selects Go1.26.12 in its existingGo1.26series. go.mod expresses a minimum, not an allowed-version security policy: affectedGo1.27.4 also satisfies that minimum. CI pins1.26.12 and checks knownvulnerabilities; both Docker builder images pin the verified officialtag and multiarchdigest. A version directive alone does not repair existing binaries.

A fresh clone needs an operator-provided Go 1.26.12 toolchain before building. The compiler is not included in Git: the checksum-verified compiler under ignored `.local/toolchains/go1.26.12` belongs to the owner's existing local setup and will be absent from a fresh clone. See [getting started](GETTING_STARTED.md) for the ordered prerequisites. Obtain and verify the selected compiler through an authorized setup procedure; this document does not authorize a download or global installation.

The examples below apply only when that project-local compiler has been provisioned. They select it per command; global Go, PATH and Go configuration remain unchanged. For another approved location, substitute its `bin` directory. Run from the repository root:

```sh
PATH="$PWD/.local/toolchains/go1.26.12/bin:$PATH" GOTOOLCHAIN=local go version
PATH="$PWD/.local/toolchains/go1.26.12/bin:$PATH" GOTOOLCHAIN=local make check
PATH="$PWD/.local/toolchains/go1.26.12/bin:$PATH" GOTOOLCHAIN=local make build signer-build vault-build publisher-build
```

Tests that start databases/listeners/browser processes still need the separately scoped approval in AGENTS.md. `make test` includes deliberate process-recovery tests; do not use it under a no-crash permission envelope. Select and record the approved tests first. A local compiler install is not production deployment proof.

The existing pinned govulncheckv1.10.0 can be built with this compiler. CI installs it only under RUNNER_TEMP and captures the actual scanner exit. The JSON report gate fails on any reported advisory even when govulncheck JSON exits0, and rejects incomplete/invalid metadata. Pair the exact report with the real exit code; the report itself does not authenticate provenance or prove all-platform coverage. Review scanlevel/platform/buildtags/Go version/DB freshness/SBOM and retain limitations.

Rebuild every candidate executable and inspect `go version -m` metadata. Old test artifacts remain historical, are not fixed by source edits and must not be shipped as patched binaries. Do not automatically select a new major/series or disable checks to silence findings. Future supported security patches require compatibility verification, scans and refreshed build pins. Container digests and CI configuration do not prove a container build or remote workflow ran locally.

[Initial upstream findings](evidence/phase6/2026-12-17/security/supply-chain/README.md) and [patched-toolchain verification](evidence/phase6/2026-12-18/toolchain-fix/README.md) record actual results and open gates. No ASVS certification, external audit, independent custody, source-truth or production-readiness guarantee follows from a clean vulnerability scan.

## December 29 dependency follow-up

The compatible selected graph now uses x/crypto0.59.0 with required x/sys0.50.0, x/text0.44.0 and x/sync0.25.0. The compiler remains1.26.12 and the strict any-finding policy is unchanged. Native/Linux package scans clear the four previous module advisories; local regression/build/notice results and remaining skips are in the [dependency update record](evidence/ci-dependency-update/2026-12-29/README.md). Older binaries/source evidence remain historical; rebuild artifacts before distribution. Hosted verification is a separate observation.
