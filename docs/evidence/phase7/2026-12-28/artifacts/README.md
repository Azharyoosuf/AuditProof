# Phase 7.3 runnable artifact preparation

December 28, 2026. **Current-source local artifact preparation passed.** Twelve binaries and synthetic demo materials are ready locally. They are unfrozen and unpublished; full retained-demo, supported-platform runtime and release acceptance remain open. No service, container, browser, AWS operation, download, installation, commit, tag or publication was performed in this increment. Prior candidates remain unchanged.

## Deliverables and identity

The new candidate directories are retained under ignored `.local/phase73-20261228/candidates/`. Each of `darwin-arm64`, `linux-arm64` and `linux-amd64` contains four product executables: API/offline verifier `auditproof`, isolated signer, publisher and vault. Each also contains four build logs, three explicitly allowlisted synthetic samples, BUILD_INFO, START_HERE, CANDIDATE and SHA256SUMS:15files per target,45total. The root BUILD_MANIFEST is additional. No customer configuration, keys, credentials, databases or private ideas are selected. Source/dependency licensing and full repository/history privacy review remain separate7.4 work.

[Build manifest](build-manifest.json) identifies baseHEADdd66a47 plus276current source/tooling/sample hashes. Source hashes matched before and after building and during independent artifact review. The [difference from December21](source-change-summary.json) explains why earlier binaries remain historical. This is a selected build-input identity, not a frozen full-repository identity or a clean Git checkout. Current operator guides/helper inputs have a separate supplemental manifest; docs are not embedded in binaries or silently added to the package allowlist.

Used the existing reviewed Go1.26.12 compiler, readonly module selection, existing offline dependency cache, CGO0, trimpath and one Go execution thread. Per-binary metadata records compiler, dependencies, target and modified-working-tree VCS status. Native Darwin candidates build; Linux targets cross-compile. No native Windows binaries are promised.

## Observed verification

- Existing4packaging guards passed: private fresh output restriction, exact sample allowlist, leaf/intermediate symlink refusal and checksum behavior.
- `make check` passed formatting, vet and module verification;57frontend tests passed,0skips.
- The exact `TestReleaseDemoLiteralOracle` passed with race instrumentation in `internal/integration`: seven invoice/eight payment rows,64000due/50000applied/14000net variance/19000positive outstanding/5000overpaymentpaise and8exceptions. These are synthetic reconciliation amounts, not raw invoice totals, company balances or an audit opinion. Source samples byte-match all three candidate copies.
- All12builds passed. [Artifact checks](artifact-check.json) independently recomputed all42checksums covering all non-checksum per-target files, checked exact15-file allowlists/no symlinks, all12compiler/platform/CGO0/trimpath metadata blocks, executable modes and source/sample identity.
- Four native Darwin CLI smoke checks loaded the actual candidates: publisher/vault help returned0; API/signer missing-command rejection returned expected1. These commands start no services and establish only executable/CLI startup behavior. Foreign binaries were not executed.
- An independent read-only release reviewer repeated source/content/checksum/metadata/header/mode checks, confirmed allfalse freeze/runtime/public flags and accurate startup/MFA pointers, and found no actionable packaging issue. A narrow personal-path check found no owner home path in binaries/build metadata; this is not comprehensive secret scanning.

Target metadata/checksum/startup notes are copied into the matching subdirectories here. [Build execution](build-execution.json) completed in205.52seconds, with maximum sampled combined owned Go RSS441.12MiB under the512MiB stop. Post-build checks have their own [execution record](postcheck-execution.json), with maximum sampled Go RSS501.61MiB under the same512MiB stop. Sampling concerns build/test processes, not product memory/capacity. Owned command descendants were reaped; intended candidate artifacts remain. Existing shared compiler/dependency/build caches were preserved.

Final independent documentation/evidence review also accepted the public/raw artifact and operator-source bindings, matched oracle events, preserved attempts and scoped claims without an actionable finding. Final source/operator/JSON/link checks and finish/diff safeguards passed.

## Corrections and preserved limitations

The [initial sandbox attempt](sandbox-attempt.json) could not use process inspection and failed before compilation. The authorized escalation enabled monitoring/local builds; the failed attempt is retained.

The first oracle command used `internal/finance` and exited0 with **no matching tests**. Its [empty-selection log](oracle-empty-selection.jsonl) is preserved and receives no oracle-test credit. The corrected command targets `internal/integration`; [matched test events](oracle-matched.jsonl) show the exact named test pass. Postcheck acceptance explicitly requires that event, so process exit0 alone cannot accept an empty selector. No product defect or product-code fix is claimed.

Only the startup-note template changed in the packaging tool: it now points to GETTING_STARTED/MFA guidance, states that hardened mode alone does not enable MFA, and explains approved retained-storage prerequisites and the optional source preparation helper. That helper is not a fifth runtime service or a bundled executable. Existing safety checks and artifact inspection passed after this change. Matching source is still needed for complete operator runbooks; this is not a turnkey installer.

Full repository race, PostgreSQL/browser/recovery/security/platform acceptance were not rerun for this documentation/template/package-only increment. December27 local7.2 observations remain separately dated/source-scoped; none are relabeled as execution of these exact candidate binaries. Complete MFA-enabled retained installation/demo, real AWS retention/independent custody, report capture for the year2000 sample, final-candidate freeze and other mandatory Phase6/7 gates remain open. Checksums bind local bytes; they do not independently authenticate a release or prove source truth. Publication remains owner-controlled.
