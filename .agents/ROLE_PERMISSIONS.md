# Agent roles, ownership, and actual permissions

## Runtime enforcement

Codex reads AGENTS.md for durable guidance. Project custom agents are .codex/agents/*.toml; repository workflows are .agents/skills/*/SKILL.md. .codex/config.toml caps spawned concurrency at three; the running client may impose a smaller limit. Role files are behavioral contracts, not OS access-control lists. Per-role sandbox_mode or approval_policy fields are deliberately absent: current official documentation says subagents inherit the parent sandbox, approvals, provider and MCP servers. Read-only reviewers therefore have a read-only mandate, not a separately guaranteed read-only filesystem sandbox. Enforce stronger separation through separate sessions/worktrees and runtime policy when required.

## Roles

| Role | Default activity | Writable scope when explicitly assigned | Prohibited without separate authorization |
| --- | --- | --- | --- |
| Orchestrator | Scope, contracts, integration, verification | Root config, docs, CLI/API, packaging, dependencies | Publish/push, change account permissions, destructive actions, global config |
| Crypto reviewer | Findings and negative-case review | Assigned primitive files and regression tests | Change protocol/schema silently; private-key access; dependencies |
| PostgreSQL engineer | Persistence and DB tests | internal/ledger, migrations | Production DB access; unassigned migrations; major-version changes |
| Frontend engineer | Dashboard and browser tests | web | Change auth/API/DB policy; external scripts; deployment |
| QA/security reviewer | Independent findings | Temporary test artifacts only | Implementation edits; private data uploads; publication |

All roles can inspect relevant source within the inherited sandbox. Network, shell escalation, connector actions, and secrets are governed by the running environment and user authorization. No role may approve its own escalation. Never copy the GrantSupport/Gemini hook schema and call it active Codex protection.

## Task contract

Every delegation states objective, file ownership, interfaces, security invariants, validation commands and a stopping condition. Agents must report blockers or cross-scope changes to the orchestrator. Shared files have one writer. Reviewers do not review their own changes as independent evidence.

## Version policy

Use PostgreSQL 18 and Go 1.26 as project major/minor baselines. Apply supported security patches deliberately; avoid `latest` image tags and automatic major upgrades. A supported stable baseline is a project decision, not a claim that one version is a universal industry standard. Compiler versions used locally must be recorded separately from target versions.

## Sources checked 2026-11-30

- https://learn.chatgpt.com/docs/agent-configuration/subagents
- https://learn.chatgpt.com/docs/agent-configuration/agents-md
- https://learn.chatgpt.com/docs/build-skills

The current session's three actual specialists were launched through the available collaboration tool. The reusable files above govern subsequent project sessions; creating them does not retroactively change running-agent permissions or guarantee a particular client loads them without a new turn/session.
