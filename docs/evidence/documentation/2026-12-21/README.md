# Documentation consolidation — December 21, 2026

Owner requested updates to AGENTS.md and necessary project Markdown. Root consolidated recovery state, readiness status, instructions/roles/integration freshness and release checks. A separate application-security reviewer rewrote only SECURITY_MODEL.md; a release/reliability reviewer independently reviews the final documents. This is documentation work, not a new application/security audit or runtime acceptance.

## Preservation and scope

[Before manifest](before-manifest.json) binds eleven exact original documents; resolve historical relative links against original_path in the manifest, not the archive location. Original chronology, failures and requirements remain available. [After manifest](after-manifest.json) identifies the consolidated selected documents. No prior evidence logs/hashes were replaced.

PROJECT_STATE.md decreased from 54,361 to 7,011 bytes. This measures file size, not observed model token usage or cost savings. SECURITY_MODEL.md retains normative boundaries despite exceeding its suggested compression target. The readiness matrix is the current completion index; contracts retain requirements and dated observations.

Build, static/unit, database/browser, recovery/failure and platform-runtime evidence remain separate from final acceptance. B2 failure, incomplete whole-source analysis, independent custody, in-flight/physical failure and final release gaps remain explicit. Historical startup/fixture approvals grant no new permission. No application code, services, cloud operations, scanner/runtime tests, installs, license selection, commit or publication were performed by this task. Protected .agents Markdown edits used a bounded filesystem escalation after ordinary writes were denied; executable configuration/hooks/global settings were untouched.

## Structural validation

- Eleven before snapshots: byte lengths and SHA-256 verified.
- Selected current Markdown links: all local targets resolve; archived relative links must be resolved against their original paths.
- `make finish-check`: PASS (`{}`).
- `git diff --check`: PASS.
- Independent review outcome is recorded below after review; these checks do not certify runtime behavior.

## Independent review

Release/reliability reviewer accepted the scoped documentation changes: no material regression, eleven exact snapshots match, original phase bodies intact, links resolve and mandatory security/authority/release gates preserved. Corrected the minor archive-link wording; exact snapshot bytes unchanged. Review was read-only with no runtime checks.
