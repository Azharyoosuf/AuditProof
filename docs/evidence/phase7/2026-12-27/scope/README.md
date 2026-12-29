# Phase 7.1 preparation completion — December 27, 2026

**Scope, selected source identity and blocker preparation are complete. Final candidate freeze remains blocked.** Owner requested finishing7.1 after verified BUG-090/091 correction. This identity task did not modify application code, start services, rerun runtime suites, build release binaries, commit/tag or publish. Original acceptance requirements and failures remain preserved.

## Current selected identity

[Candidate inputs](candidate-inputs.json) identifies commit `dd66a47dafd350c383e26481c1ec1da133d27cfc` plus **360 selected current working-tree files**. Their canonical source-map SHA256 is `718c27c645a558edf5ca106ab827f3ece0c89c934e345b9de296a1076a9a8d66`: UTF-8 JSON, sorted path keys, comma/colon separators, no terminal newline. HEAD alone does not identify the uncommitted worktree.

Selection contains **276 existing builder-selected inputs and 84 supplementary operator/verification files**. Relative to the previous357-input identity, three selections were added (`shutdown.go`, its tests and the shutdown contract), five changed and zero were removed. The root/operator build matrix remains the same four product commands and three intended platforms; the optional public-input helper is not a new runtime service or extra promised release binary.

The [current scope document](../../../../PHASE7_CANDIDATE_SCOPE.md) and [release contract](../../../../PHASE7_RELEASE_CONTRACT.md) retain the existing financial/evidence product boundary. Private runtime/cache/key/planning directories and evolving evidence/readiness/activity records remain excluded. This is selected-input identity, not a complete repository/history privacy, licensing or authenticity audit. No new future-product ideas are copied into this record.

## Runtime evidence credited without overclaiming

The manifest additionally binds the exact [final reference-SQL shutdown coordinator](../../../../evidence/reviews/2026-12-27-shutdown-fix/runtime-retest/coordinator.json) and checks that its recorded source files still match the selected current worktree. The existing before/after evidence credits normal acknowledgement/drain/restart/exact retry, application-owned deadline exit1 at about10.05s without supervisor kill, all three actual-process/isolation/readiness proofs and exact fixture cleanup. Those tests are historical to this identity task, not rerun here.

`scoped_reference_shutdown_verified=true` records that bounded evidence. `runtime_verified=false`, `candidate_frozen=false` and `public_release_ready=false` concern the complete final candidate/support matrix, which is still unaccepted. They deliberately distinguish a targeted runtime result from release acceptance. New release-artifact builds remain zero; December21 release binaries are stale, and shutdown test artifacts are not a rebuilt release set.

## Blocker disposition and next gate

[Freeze blockers](freeze-blockers.json) retain seven broader groups and no inferred owner waiver. Deployment/recovery now credits scoped BUG-073/090/091 closure while retaining hardened-retained/TLS/active-MFA shutdown, separate lost-response ambiguity, representative objectives and physical durability. B2/long-scale-soak, independent custody, final security, clean reproduction/artifacts and provenance/privacy/handoff remain open. Original failures and source/date boundaries are not replaced by the scoped pass.

Next is7.2 clean-install/user workflow verification, followed by7.3 final-source release builds and remaining operations/handoff acceptance. Preparation can proceed while freeze remains blocked; actual services or cloud operations require their own approved bounds. A request to finish preparation is not a waiver of mandatory gates or authorization to publish. Final freeze requires the identified candidate's required combined evidence/dispositions and explicit acceptance.

## Checks and reproduction

Root used the existing `auditproof-release-check` and focused `review-fix-verify` review workflow. A separate read-only reviewer recomputed identity/coverage and checked historical preservation, runtime-profile binding and acceptance flags. No external assessment, unobserved model/effort/token metrics or remote CI run is claimed.

Run from the matching source root:

```sh
PYTHONDONTWRITEBYTECODE=1 python3 docs/evidence/phase7/2026-12-27/scope/capture-inputs.py --check
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts -p test_release_candidates.py -v
```

The read-only check verifies current selected bytes/count/digest, builder coverage, base commit, scoped runtime source binding and false final-acceptance flags. `--write` was used once and refuses replacing the existing manifest. Four existing packaging safety tests passed on temporary synthetic files; no compiler/service is launched by those tests. The observed [host compiler version](host-go-version.txt) was queried without a build or installation. [Validation](validation.json) records checks and limits.

The [December23 record](../../2026-12-23/scope/README.md) and [December26 record](../../2026-12-26/scope/README.md) are preserved byte-for-byte, as verified against [historical hashes](historical-sha256.json). Any subsequent material selected-input change requires a new dated identity and affected checks; it must not silently overwrite this record or inherit its results.


Final review correction: the selected release contract's current-status heading still had the prior date. That metadata was corrected before final acceptance. The earlier capture is preserved byte-for-byte under [pre-review/](pre-review/PROVENANCE.json); it is not the final identity. The root manifest/digest above were regenerated for the corrected current source. No runtime code or test result changed.
