# Phase 7.1 scope and source identity refresh — December 26, 2026

**Preparation complete; candidate freeze blocked.** Owner authorized resuming7.1 after the handoff fixes. This increment refreshes the bounded submission scope, selected input identity and explicit blocker register. No requirement was waived, runtime application changed, binary rebuilt, service started, account modified, commit/tag created or publication performed.

Root used `auditproof-release-check` and the focused independent-review stage of `review-fix-verify`. `handoff_independent_review` inspected scope, selected-input coverage, historical preservation and false acceptance flags read-only. Exact model/effort/token metadata is not inferred; internal-agent review is not external certification.

## Selected identity

[Candidate inputs](candidate-inputs.json) binds base commit `dd66a47dafd350c383e26481c1ec1da133d27cfc` plus **357 selected working-tree files**. It includes current MFA runtime fixes, the new fresh-checkout guide, optional public-artifact helper/tests, public verification scripts, deployment examples and operator/calibration handoff. HEAD alone omits the uncommitted handoff corrections.

The selected-map digest is `83490765b7c91b1f3807939bde5fd8d212a6add5bcce68b777bce38826556e34`: SHA256 of UTF-8 JSON with sorted path keys, comma/colon separators and no terminal newline. The manifest distinguishes **274 existing builder-selected files** from **83 supplementary operator/verification inputs**. This is not a change to the four-command packaging builder: the optional setup helper remains source/operator tooling, not a fifth runtime service or a newly promised binary target.

Selection extends the previous301-file map and current builder source selection with the ordered setup/release contract, public scripts, deployment examples and calibration handoff. Comparison with December23: **56 added selections, 13 changed files, zero removed**. Added selection does not mean newly implemented features. Evolving evidence/readiness/activity records, private caches/credentials/keys/runtime and unselected repository/history content are excluded. Hashes identify selected bytes; they do not establish authenticity, secret-free history or licensing.

The [December23 scope record](../../2026-12-23/scope/README.md), its manifest and validation are unchanged. Earlier December21 binaries remain stale and historical; this refresh creates no replacement executables. The intended matrix remains darwin-arm64/linux-arm64/linux-amd64 with API/offline verifier, signer, publisher and vault. Compiler1.26.12 metadata in the manifest is explicitly a prior observation, not a new platform/runtime check.

## Freeze decision

[Blocker register](freeze-blockers.json) maps seven open groups to their original gates: deployment/recovery, failed B2 burst, long/scale/soak measurements, independent custody, final security profile, clean reproduction/artifacts and provenance/privacy/final handoff. Current scoped passes remain credited with their dates; failures/unverified work remain open. No owner waiver or accepted risk disposition is invented. A disclaimer or approaching deadline does not close a mandatory requirement.

The source includes bounded PostgreSQL/virtual-Chrome MFA evidence and December24 browser regressions. These do not establish final-candidate integrated MFA workflows, physical authenticators/Safari/TLS, independently administered custody or clean installation. See [release readiness](../../../../RELEASE_READINESS.md).

## Checks and reproduction

Run from the matching source root:

```sh
PYTHONDONTWRITEBYTECODE=1 python3 docs/evidence/phase7/2026-12-26/scope/capture-inputs.py --check
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_release_candidates.py -v
```

`--check` recomputes selected current bytes, count/map digest, builder coverage, revision and false freeze/runtime/public-release/artifact flags without replacing the snapshot. `--write` was used once to capture this record and refuses overwriting an existing manifest; future refreshes require a new dated identity. The capture script reads public repository inputs and the historical manifest, not private runtime directories. It does not install/build/launch anything. Avoid Python bytecode writes with the environment shown.

[Validation](validation.json) records manifest/selection integrity, preserved historical hashes, document links and four passing existing packaging safety tests. Packaging tests use temporary synthetic files to check allowlists, symlink/output boundaries and checksums; they do not execute product binaries or prove a release package ran. Final diff/finish checks are structural only. No Go/runtime/browser/security/load suite is presented as newly executed for7.1.

## Next work

Proceed with7.2 clean reproduction preparation and7.3 artifact rebuild planning while keeping freeze blocked. Actual service/DB/browser/cloud work needs its separately authorized environment and resource envelope. Final freeze requires required evidence/dispositions for an identified candidate and explicit acceptance; any later material input change requires a new identity and affected checks. Commit, tag, owner publication and submission are separate actions, none performed here.
