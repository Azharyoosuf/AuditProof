# Development integrations

These are development tools, not dependencies of the Auditproof product. The backend has no runtime dependency on Codex, an LLM, MCP, or third-party telemetry.

| Integration | Verified state in current session | Purpose | Data / authorization boundary |
| --- | --- | --- | --- |
| Local shell + Go + Node | Available | Build/test/inspect | Current project and temporary fixtures; OS sandbox applies |
| Codex collaboration | Available, three specialist tasks launched | Parallel bounded implementation and independent review | Parent permissions inherited; one writer per file |
| Official documentation web access | Used | Validate Go/PostgreSQL/Codex/security guidance | Public sources only; no private audit data |
| GitHub connector | Plugin discovery reports installed/enabled | Optional remote repo/CI inspection when a repo is identified | No repo created, pushed or published in this task |
| Vercel find-skills | Installed project-locally | Discover additional workflows when needed | Skills are untrusted third-party instructions; inspect first |
| Security scanner integration | Not connected or claimed | Optional SAST/dependency review | Local scanners/CI first; do not upload audit data automatically |
| Figma/Postman/SonarQube/Endor Labs | Not verified connected | Optional design/API/security services if later justified | Not required to run product; reference-project mentions do not establish availability |

Do not add plugins merely to increase the count for the challenge. Add one only for a concrete capability gap and document credentials, scope, outbound data, and its actual connection state. Database access belongs to local application credentials, not a broad production PostgreSQL MCP connection.

## Skill inventory

- find-skills: installed from vercel-labs/skills, skills/find-skills, using Codex's installer on 2026-11-30. Third-party discovery workflow, reviewed before use.
- auditproof-integrity-review: local checkpoint/proof/security review.
- postgres-append-only: local database/concurrency/role checks.
- audit-console-qa: local UI and browser/security checks.
- auditproof-release-check: local release and challenge evidence verification.

These are repository skills in the documented .agents/skills layout. They become discoverable on a subsequent turn/session; installation is not evidence that a workflow was executed.
