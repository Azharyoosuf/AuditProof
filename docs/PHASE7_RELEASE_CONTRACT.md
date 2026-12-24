# Phase 7 release preparation contract

## Current status — December 23, 2026

[Phase7.1 scope and source identity](PHASE7_CANDIDATE_SCOPE.md) are now recorded:301 selected inputs include the current MFA implementation, while the twelve December21 binaries remain stale. Candidate freeze is blocked by mandatory verification/acceptance gaps; supported-platform runtime, fresh installation/user demo and final release acceptance remain open. No publication or submission occurred. See the [release readiness matrix](RELEASE_READINESS.md) for current gate status and evidence. This documentation consolidation runs no tests and grants no service or account authority.

## Original contract and dated amendments

The requirements and dated observations below are preserved; historical preparation statements are not current acceptance.

December 21, 2026. Owner requested useful Phase 7 work while remainingPhase 6/custody tests are blocked. This authorizes reversible local documentation, build/package preparation and non-service checks; not new services, cloud/account actions, installs/downloads, commits, tags, pushes, public deployment or submission. No mandatory gate is waived.

| Package | Current authorized scope | Acceptance still required |
| --- | --- | --- |
|7.1 Candidate/scope | Record actual HEAD plus uncommitted source digests, intended platform/build/compiler matrix and open limitations. | Freeze only an explicitly accepted candidate; HEAD alone does not identify this worktree. No freeze/tag claimed now. |
|7.2 Clean reproduction | Prepare exact runbooks and prerequisites; reuse historical proof only with its date/source/scope. | Fresh setup by reviewer/operator, restricted roles/signing isolation, actual browser/import/reconcile/review/report/export/offline workflow and relevant final R1–R6/FIN regression. Services need separate approval. |
|7.3 Runnable artifacts/demo | Locally compile API/verifier, signer, publisher and vault binaries for darwin-arm64/linux-arm64/linux-amd64; allowlisted synthetic samples, checksums and dependency build metadata. Pure parser/matcher sample oracle is checked independently of runtime. | Platform build is not clean-install/runtime proof. A reviewer-runnable retained setup and actualdemo still pending; no release URL/archive/public artifact exists. Source/dependency licenses and provenance need owner review. Native Windows unsupported/unverified, WSL is a separate environment. |
|7.4 Operations/evidence | Current entry README, syntheticdemo operator guide, source/artifact manifests, precise submission and blocker checklist, links to existing deployment/backup/recovery/monitoring runbooks. | Revalidate commands against final frozen candidate and actualoperator run; reconcile all open requirement decisions. |
|7.5 Readiness/handoff | Maintain draft owner handoff and evidence status. | Independent final acceptance and owner publication/submission; no release sign-off from static/build checks. |

## Candidate contents and privacy

Build via reviewed `scripts/build_release_candidates.py` with project-localGo 1.26.12/GOTOOLCHAIN=local/GOPROXY=off, one Go execution thread and existing module cache. New output must be below ignored .local and must not already exist. No global tooling is changed. Each target contains four binaries, BUILD_INFO, a candidate warning/setup pointer, SHA256SUMS and exactly the three synthetic handoff samples. No automatic directory/archive copy, .git/.aws/.local data, private plans, runtime records, passwords/private keys/certificates or customer evidence enters the candidate. BUILD_INFO identifies dependency versions but is not a license/vulnerability certification. No license is chosen by the agent.

Checksums bind bytes, not independent identity/authenticity. The local manifest records unfrozen/public_release_ready=false/runtime unverified; runtime/platform findings cannot be inferred from cross-compilation. Build/test failures and partialoutputs stay recorded; only safeallowlistedcontents are candidates. Fullrepository publication requires a separate review of tracked planning documents and history: gitignore cannot remove material already tracked/committed. Owner alone publishes.

## Explicit blockers and deferred work

- B2 burst failed before final drain/durability oracle; short B1/F1 passes do not close original 60-minute/large-history/24-hour/independent AWS/resource budgets.
- Independent administration/custody is unverified; original/newaccounts are differentorganizations and AWSprojectrestrictions need resolution. No new account/policy/storage mutation here.
- Whole-source SSA scan stopped at its memorybound; current candidate clean-install/runtime/remoteCI/image validation and applicable security/reliability gates remain incomplete.
- Physical power loss/fsync fault, active-request draining, full externalassessment and remaining operatingtargets are unverified; explicit owner decisions cannot be silently replaced by a README disclaimer.
- Year2000demo samples cannot produce a retroactive production report schedule. A known suitable capture/report is required; otherwise that demo step is blocked. No clock change/history manufacture/auto businessapproval.
- Post-development responsive redesign, shadow expansion/intake/AIgovernance and commercial licensing are separate deferred work. No future product ideas are included in candidate packages.

## Organizer-source check

OnDecember21 the public [challenge page](https://www.geeksforgeeks.org/build-with-codex-access-code) still lists public repository/history/AGENTS, Codex Evidence Pack and live URL or runnable release; deadline is one month from the participant workshop. The linkedGoogle Form could not be opened in this check; historical form observations are not current verification. Owner targetDecember28/29 remains a planning target, not organizerconfirmation. No eligibility decision, actualmodel/effort metadata or successfulsubmission is invented. [Submission checklist](evidence/SUBMISSION.md).


December23 owner follow-up: prioritize Phase7; willing to run roughly one-hour local testing later. This changes the earlier personal short-run preference, not the separate requirement for an approved workload/resource/service/cleanup envelope. [7.1 scope/identity evidence](evidence/phase7/2026-12-23/scope/README.md) records current inputs and preserves all unresolved gates; no release freeze or new artifact build is inferred.
