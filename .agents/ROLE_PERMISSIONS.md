# Agent roles, ownership, and actual permissions

Consult this catalog when delegating/checking ownership, not for every routine edit. Current phase/consumed approvals are in [PROJECT_STATE.md](../docs/PROJECT_STATE.md); the live user request supplies authority. Root AGENTS.md contains shared safeguards.

## Runtime enforcement

Codex reads AGENTS.md for durable guidance. Project custom agents are .codex/agents/*.toml; repository workflows are .agents/skills/*/SKILL.md. .codex/config.toml caps spawned concurrency at three; the running client may impose a smaller limit. Role files are behavioral contracts, not OS access-control lists. Per-role sandbox_mode or approval_policy fields are deliberately absent: the November 30 documentation check recorded that subagents inherit the parent sandbox, approvals, provider and MCP servers. Read-only reviewers therefore have a read-only mandate, not a separately guaranteed read-only filesystem sandbox. Enforce stronger separation through separate sessions/worktrees and runtime policy when required.

## Task authorization and repository rule

Assign only owner-authorized work within phase gates. Planning tasks produce findings/named documents, not application changes. Tests/commits require task authorization; services/installations/provisioning are separately scoped. Writable scope is a boundary, not standing permission.

**No agent may ever push to any remote branch.** GitHub APIs, remote commit tools, merges and other transports must not bypass this rule. The owner performs every push. This is a behavioral prohibition; no automatic Git hook or isolated OS enforcement is claimed.

## Roles

| Role | Default activity | Writable scope when explicitly assigned | Prohibited without separate authorization |
| --- | --- | --- | --- |
| Orchestrator | Scope, contracts, integration, verification | Authorized integration/governance | Remote branch writes always forbidden; account/destructive/global changes need authorization |
| Crypto reviewer | Findings and negative-case review | Assigned primitive files and regression tests | Change protocol/schema silently; private-key access; dependencies |
| PostgreSQL engineer | Persistence and DB tests | internal/ledger, migrations | Production DB access; unassigned migrations; major-version changes |
| Frontend engineer | Dashboard and browser tests | web | Change auth/API/DB policy; external scripts; deployment |
| QA/security reviewer | Independent cross-component findings | Temporary test artifacts only when authorized | Implementation edits; private data uploads; publication |
| Planner | Requirements, options, acceptance and dependencies | Assigned planning docs only | Implementation/config changes, installs, services |
| Researcher | Primary-source research and compatibility | Assigned research docs only | Installs, private-data uploads, external writes |
| Backend/API engineer | Service and HTTP contracts | Assigned backend/service/CLI files after approval | Unassigned crypto/schema/dependency/policy changes |
| Implementation/fix engineer | Bounded scaffolding and fixes | Named files after approval | Broad architectural changes; own sole review |
| Test engineer | Reproductions and meaningful test coverage | Assigned tests/isolated fixtures after approval | Production fixes without reassignment; destructive shared tests |
| Application-security reviewer | Independent auth/session/injection/abuse/privacy review | Findings; explicitly approved disposable tests | Implementation edits, private-data uploads, production attacks |
| Release/reliability reviewer | Setup/artifact/backup/recovery evidence | Findings; approved disposable checks | Publishing, public deployment, production credentials |

All roles can inspect relevant source within the inherited sandbox. Network, shell escalation, connector actions, and secrets are governed by the running environment and user authorization. No role may approve its own escalation. Never copy the GrantSupport/Gemini hook schema and call it active Codex protection.

## Task contract

Every delegation states objective, file ownership, interfaces, security invariants, validation commands and a stopping condition. Agents must report blockers or cross-scope changes to the orchestrator. Shared files have one writer. Reviewers do not review their own changes as independent evidence.

## Version policy

PostgreSQL 18 is owner-required; Go 1.26 is the tested target series. Pin supported maintenance patches after compatibility checks; avoid latest tags/automatic major upgrades. Record actual tools separately; cached 1.26.0 is not a production patch recommendation.

## Sources checked 2026-11-30

- https://learn.chatgpt.com/docs/agent-configuration/subagents
- https://learn.chatgpt.com/docs/agent-configuration/agents-md
- https://learn.chatgpt.com/docs/build-skills

Twelve roles exist; only assigned roles run. Spawned threads are capped at three, subject to runtime limits. TOML validation does not prove fresh-client activation or isolated permissions. Prefer minimal-context handoffs for independent work where supported, explicitly including authority/safety context; reuse related context when that avoids rediscovery. No permanent workforce or unnecessary recursive agents. Earlier wording is preserved in [optimization evidence](../docs/evidence/context-optimization/2026-12-02/instructions-before.json), not current authority.

## Acceptance ownership and scoped approvals

The existing twelve roles cover the work; this catalog creates no additional agents. Root owns contracts, the readiness matrix, candidate/source identity and integration evidence. Test engineers own assigned compatibility/performance oracles and raw outcomes. Independent reviewers assess non-sole-authored correctness/security work; release reviewers assess installation, artifacts, privacy and recovery evidence. The owner controls operating/account authority and every publication action.

Record approved resources/actions/tests and retests, duration/resource limits, stop conditions and cleanup. Reuse approval within its actual scope; obtain separate authorization outside it. Documentation cannot grant, renew or expand approval. Current runtime policy determines availability, concurrency and enforced permissions. Build/static, database/browser, failure/recovery and platform-runtime proof remain distinct from final release acceptance.
