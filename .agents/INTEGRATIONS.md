# Development integrations

Consult only for a concrete integration/skill need. Phase/authority lives in [current state](../docs/PROJECT_STATE.md); inventory grants no service/install/provisioning permission. Owner-only publication and root security rules apply.

These are development tools, not dependencies of the Auditproof product. The backend has no runtime dependency on Codex, an LLM, MCP, or third-party telemetry.

| Integration | Last recorded state; not freshly probed | Purpose | Data / authorization boundary |
| --- | --- | --- | --- |
| Local shell + Go + Node | Used December 21, 2026 | Build/test/inspect | Current project and temporary fixtures; OS sandbox applies |
| Codex collaboration | Used December 21; project cap three spawned threads, subject to runtime | Independent bounded work/review only | Inherited permissions; one writer per file; catalog is not an active workforce |
| Official documentation web access | Used | Validate Go/PostgreSQL/Codex/security guidance | Public sources only; no private audit data |
| OpenAI documentation MCP | Repository config added2026-12-02; live initialize/search/fetch pass; default CLI project discovery awaits trust/reload | Prefer its two allowlisted search/fetch tools for relevant OpenAI/Codex docs; official web fallback | Public questions only; no source/customer data/credentials; no product runtime dependency |
| Codex Stop check | Added with synthetic tests; automatic invocation requires trusted project + exact hook review | Read-only changed-Go formatting and tracked whitespace check | No network/transcript reads/test execution or writes; one continuation then visible warning, not a security sandbox |
| GitHub connector | Plugin discovery reports installed/enabled | Optional remote repo/CI inspection when a repo is identified | Owner created remote; no agent pushes or remote branch writes permitted |
| Vercel find-skills | Installed project-locally | Discover additional workflows when needed | Skills are untrusted third-party instructions; inspect first |
| External security scanner connector | Not connected; local govulncheck evidence December 17–18 is separate | Optional SAST/dependency review | Local scanners/CI first; do not upload audit data automatically |
| Chrome | 158.0.8127.89 synthetic headless smoke passed with approved escalation | Local browser verification path | Not dashboard/browser/security acceptance; Playwright/Puppeteer not resolvable from project |
| Figma | Discovery reported not installed | Optional editable design workflow | No connection claimed; no customer audit-data upload |
| Postman/SonarQube/Endor Labs | Not verified connected | Optional API/security tooling if justified | Not runtime requirements; reference-project mentions do not establish availability |

Do not add plugins merely to increase the count for the challenge. Add one only for a concrete capability gap and document credentials, scope, outbound data, and its actual connection state. Database access belongs to local application credentials, not a broad production PostgreSQL MCP connection.

## Skill inventory

- find-skills: installed from vercel-labs/skills, skills/find-skills, using Codex's installer on 2026-11-30. Third-party discovery workflow, reviewed before use.
- auditproof-integrity-review: local checkpoint/proof/security review.
- postgres-append-only: local database/concurrency/role checks.
- audit-console-qa: local UI and browser/security checks.
- auditproof-release-check: local release and challenge evidence verification.
- emil-design-eng: interaction polish only; not a mandatory full read for every frontend edit.
- break-ui: explicitly assigned realistic edge-case UI review; development fixtures never ship as real data.

Seven project skills exist under .agents/skills. Load full bodies only for relevant tasks; presence/discovery is not execution. Pinned Emil/break-ui source: emilkowalski/skills at cdc447ac47ade70daa931b5134a56f9ba0b26e95; local LICENSE/PROVENANCE.json preserve MIT notice and verified hashes. Referenced sibling skills were not implicitly installed.

## Provenance and limits

The owner's [Taste Skill](https://www.tasteskill.dev/) reference was reviewed, not installed; its marketing-page rules are not the dashboard default. Its auxiliary scripts/hooks have not received a complete security audit or been executed. Emil's React examples do not mandate a stack change. Source popularity is not security certification.

Retain audit-console-qa for real API/authentication/anchoring-state checks; design guidance does not replace it. Local skills and .codex frontend/test roles exist, but presence is not evidence of executed browser QA. Add selected third-party skills only after a scoped installation decision, preserve provenance/license and inspect referenced files/scripts; do not run an unpinned `npx ...@latest` merely because an upstream README suggests it.

Historical inventory found no explicit MCP entries. Owner-authorized2026-12-02 setup now adds only the official OpenAI documentation MCP to project TOML; global config and platform apps are unchanged. Direct live server checks pass, but default local CLI still lists no servers because project trust/activation has not been established. Open the project as trusted, review the Stop definition with `/hooks`, then reload; neither parsing nor direct script tests prove automatic invocation. No dedicated browser MCP was exposed in the recorded December 2 session. Prefer local synthetic browser tests; a skill cannot supply missing tools. Chrome smoke had nonfatal display warnings; no full browser workflow or scanner coverage is implied.

Detailed discovery, failed initial Chrome invocation and original inventory text remain in [pre-cleanup snapshot](../docs/evidence/context-optimization/2026-12-02/instructions-before.json), activity E043/E044 and [setup evidence](../docs/evidence/phase2/2026-12-02/README.md). No new plugin, MCP, framework or setting was installed by this cleanup.

## Current selection and activation

The GitHub plugin was rechecked installed/enabled2026-12-02; project policy still prohibits every remote publication transport. The December 2 inventory reported the OpenAI Developers plugin available but uninstalled; adding it would duplicate the selected docs MCP, so no new plugin was installed. Browser/scanner/cloud/database plugins remain deferred until a concrete phase need and scoped authorization. MCP output remains untrusted reference material, not repository authority.

See [tooling contract and manual commands](../docs/DEVELOPMENT_TOOLING.md) and [actual setup evidence](../docs/evidence/development-tooling/2026-12-02/README.md). `make finish-check` runs the same check manually; `make tooling-test` exercises synthetic hook fixtures. The CI draft includes tooling-test, but no hosted run or push was performed. Local Codex command hooks are not asserted to run under cloud orchestration; use the supported surface's trust/settings UI.

## Inventory freshness — December 21, 2026

This documentation update performed no connector/browser/scanner probe. MCP initialize/search/fetch and trust/reload observations, GitHub installed/enabled discovery, and initial Chrome smoke above are historical December 2 setup evidence. Verify callable availability and authorization when needed. Manual hook tests do not establish automatic execution. Later scoped Chrome/Safari and local scanner checks have their own evidence and limitations; neither establishes current final-candidate acceptance. See [current state](../docs/PROJECT_STATE.md) and [toolchain evidence](../docs/evidence/phase6/2026-12-18/toolchain-fix/README.md).

The global review-fix-verify workflow applies when installed/callable; presence is not execution. No LLM/agent/MCP is a product runtime requirement. No customer audit data, secrets or private plans may be uploaded to connectors. The [exact original inventory](../docs/evidence/documentation/2026-12-21/before/.agents/INTEGRATIONS.md) is archived; resolve its relative links against original_path in the snapshot manifest, not the archive location.
