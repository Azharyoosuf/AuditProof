# Phase 7.1 — submission scope and candidate identity

December 23, 2026. Owner requested7.1 after prioritizing Phase7 and postponing longer local testing. This records the existing bounded submission scope and a current source identity. It does not waive Phase6 acceptance, freeze/tag a release, authorize services or approve publication.

**Scope/identity preparation is complete; candidate freeze remains blocked.** [Source manifest and checks](evidence/phase7/2026-12-23/scope/README.md). The working tree includes substantial uncommitted changes beyond HEAD; use its recorded file hashes, not the revision alone. No new artifact set is produced by this7.1 increment. Prior December21 binaries are stale after session hardening and MFA.

## Included in the submission baseline

| Area | Selected behavior | Claim boundary |
| --- | --- | --- |
| Trust foundation | Existing v2-compatible event commitments, signed checkpoints, retained publication, tenant-derived authorization, bounded streaming exports and independent offline verification | Database commit is not independent retention. External pins/custody and source completeness remain assumptions; no unlimited-capacity claim. |
| Financial workflow | Documented invoice/payment CSV schemas, exact INR/paise reconciliation, source provenance, exception review and separate authorized approval | Explicit references and documented rules; no professional audit opinion or guarantee of source truth. Existing import/history/export limits remain. |
| Reporting and evidence | Existing schedules/captures, immutable report versions and amendments, JSON evidence and derived CSV, offline financial/report verification | Report status differs from reconciliation approval. The year2000 synthetic report step requires a suitable existing capture; no retroactive history manufacture. |
| Human/machine access | Existing named roles/scopes, session hardening and explicit built-in MFA-required installation mode, operator enrollment/recovery | MFA code is included; real PostgreSQL/authenticator/browser acceptance remains a freeze blocker. Reference mode is non-MFA. Machine scopes are not expanded. |
| Delivery | Customer-hosted Go/PostgreSQL18, embedded same-origin console, isolated signer/publisher/vault, documented operator setup and synthetic samples | No turnkey retained installer or hosted service is promised. No real customer records, private runtime material or private planning belongs in candidate packages. |

Keep new engine expansion, additional financial/AI product capabilities and broader interface redesign outside this baseline. Do not publish private planning to explain exclusions. No new product feature or architectural rework is authorized by this scope document.

## Intended artifact matrix

| Target | Compiler/build settings | Executables | Runtime status |
| --- | --- | --- | --- |
| darwin-arm64 | Project-local Go1.26.12, CGO0, trimpath, readonly modules, offline cache, one Go execution thread | auditproof, auditproof-signer, auditproof-publisher, auditproof-vault | Final-source runtime acceptance pending |
| linux-arm64 | Same pinned settings | Same four commands | Final-source runtime acceptance pending |
| linux-amd64 | Same pinned settings | Same four commands | Final-source runtime acceptance pending |

This is the existing intended build matrix, not a newly verified support promise. Native Windows is not included; WSL is a separate environment. Cross-compilation proves build compatibility only. Phase7.3 rebuilds artifacts from the selected final source and records compiler/dependency metadata, content allowlists and checksums. No new builds, archives, release version, Git tag or license selection are made here.

## Before freeze

1. Verify included MFA against real isolated PostgreSQL and a complete required-UV browser ceremony, with privilege/recovery/negative cases and affected existing workflows. Obtain the separately scoped service approval; refresh final-source security checks. Thirty assessed ASVS gaps and operator evidence remain open and must be dispositioned without a compliance claim.
2. Resolve or explicitly disposition mandatory6.4a/6.4b acceptance under the original requirements: BUG073 Linux shutdown harness, retained in-flight drain/deadline behavior, B2 rejection/drain/durability diagnosis, long workloads and representative recovery objectives. Historical scoped results do not close these gates.
3. Establish independently administered custody/recovery or retain its release blocker. Two accounts administered by the same person do not establish independence; AWS access remains blocked/unresolved. No account mutation follows from this document.
4. Identify one final candidate and complete the selected clean-install/user/offline workflow and applicable R1–R6/FIN/security/platform evidence. Prepare7.2 and7.3 while blocked, but do not label an unverified snapshot frozen.
5. Complete source/dependency license/provenance and full repository/history privacy review before owner-controlled publication. A source/content allowlist and hashes alone do not establish legal permission, secret-free history or authenticity.

The owner is now willing to run roughly one-hour local tests later, superseding the earlier personal ten-minute preference. This does not start a workload or authorize resource/thermal limits, fixtures, crash tests or a24-hour run. Select workload, resource budget, stop conditions and owned cleanup before execution. Larger thermal/resource requirements may still require another machine.

## Freeze protocol

Record the exact revision plus selected working-tree inputs and rebuilt artifact hashes. Preserve failed/skipped/blocked results and their dates. Confirm all mandatory blocker dispositions and candidate-specific evidence, then obtain explicit acceptance of that identified candidate. Only then may the status change to frozen. Any material source/config/dependency change after identification requires new hashes, affected checks and rebuilt artifacts; never transfer historical passes silently. Publication and every remote push remain owner-only. Local commits require separate task authorization.


December23 later MFA verification: local PostgreSQL/virtual-Chrome checks passed after two production fixes ([evidence](evidence/phase6/2026-12-23/security/mfa-runtime/README.md)). The original301input snapshot is historical after these changes; refresh selected inputs and rebuild final artifacts before freeze. This bounded pass does not close production-MFA/platform, security, custody or other mandatory gates.
