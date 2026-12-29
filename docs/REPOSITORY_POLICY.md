# Public repository and release policy

Owner-supplied repository: `git@github.com:Azharyoosuf/AuditProof.git`.

Current authority: local commits require an explicit task authorization; there is no standing commit permission. The owner performs every push. Agent pushes and remote branch writes, including API/connector workarounds, are prohibited. No push, remote commit API, PR publication, release publication or public deployment is authorized by permission to commit locally. The owner has initialized local Git and created initial commit 6e08b55. The connected GitHub lookup returned 404, so repository metadata/visibility remain unverified; this does not prove the owner-supplied repository is absent. No remote settings were changed.

## Files intended for version control

| Include after review | Reason |
| --- | --- |
| Go/JavaScript/HTML/CSS source, tests and synthetic testdata | Reproducible implementation and verification |
| go.mod, go.sum and any later reviewed package lockfiles | Dependency/version reproducibility |
| Migrations and placeholder-only setup examples | Reproducible database and configuration setup |
| Dockerfile, compose.yaml, Makefile and scripts | Runnable release and repeatable checks |
| .github/workflows | Public CI configuration; reference secrets by name, never value |
| README, design/security/API docs, redacted evidence pack | Setup, claims, limits and challenge evidence |
| AGENTS.md | Public contributor instructions and challenge requirement |
| .agents/ROLE_PERMISSIONS.md, INTEGRATIONS.md and reviewed skills | Team workflow; these must contain no private user/system data |
| .codex/config.toml and .codex/agents/*.toml | Portable project configuration and role instructions only |
| .gitignore and .dockerignore | Version-control and build-context boundaries |

No blanket exclusion of AGENTS.md or all .agents content is appropriate for this project. GrantSupport's separate policy was reference material and is not copied here. Third-party skill provenance/license and the project's own license choice require review before publishing.

## Files excluded by .gitignore

Local runtime state, source databases/backups, customer exports/checkpoints, private keys/certificates, credential files, actual .env files, generated binaries, dependency caches, raw logs, browser test output, local agent sessions/worktrees and personal editor state. Placeholder-only .env.example/.env.template files remain eligible for tracking. Synthetic test vectors under testdata remain eligible; real customer records must never be placed there.

The Codex directory permits reviewed project config and role TOMLs; other local Codex files are excluded. This is not a secret scanner: a token pasted into README or source remains eligible for tracking. Redacted evidence Markdown/JSON is tracked, while raw .log files are excluded by default. Deliberately published logs should be reviewed/redacted and placed in a documented format/path; never force-add an ignored secret.

Gitignore only affects untracked files; it does not erase a previously committed secret. Review staged contents and scan for secrets before every public-bound commit. No application/DB services need to be started for this review. [Git documentation](https://git-scm.com/docs/gitignore).

## Release option for the challenge

The linked organizer form offers a live URL **or** runnable release with clear setup instructions. A publicly reachable running service is not demanded by that alternative wording. Proposed delivery: an owner-published GitHub release at a real tag, reviewed binaries and checksums where appropriate, and source-matched PostgreSQL18/retained-mode setup instructions. The legacy Compose example is not the financial/MFA retained-mode installer. A source-only repo that has not been shown to run is not the completed runnable release we intend to provide.

The reviewer should be able to download, initialize local test credentials, start the stack, append a synthetic event, publish a checkpoint, export/verify it and stop the stack. Setup must not depend on the owner's private credentials or existing local data. The final link can be a real GitHub release URL once the owner publishes it; no release currently exists or is claimed.

Public hosting is optional scope for later review. If chosen, use an explicitly designed synthetic-data demo with scoped access and reset/abuse policies, not anonymous administrator access to a real audit system. Marketplace/MCP publication is separate and not required by the form.

Sources checked 2026-11-30: [organizer form](https://docs.google.com/forms/d/e/1FAIpQLScmhNGybHj5MBDIqfYy_u_bZWBR7xec9_VbiInaSVbRYESVjg/viewform), [GitHub releases](https://docs.github.com/en/repositories/releasing-projects-on-github/about-releases). Recheck organizer requirements before submission.


## December28 local publication review

Use the [operator handoff](OPERATOR_HANDOFF.md), [third-party notice inventory](../THIRD_PARTY_NOTICES/README.md) and [Phase7.4 evidence](evidence/phase7/2026-12-28/operations/README.md). Current private planning was preserved outside the public tree and replaced by neutral pointers; historical copies and personal home paths remain an owner-disposition gate. Pattern scans and Git-eligible snapshots do not certify an entire repository free of confidential information. No history rewrite or publication occurred. The owner subsequently selected [MIT](../LICENSE), copyright 2026 Azhar Yoosuf Sadiq, for AuditProof code. Third-party notice/distribution review and privacy/publication gates remain open.

## December 29 sanitized-copy update

This publication copy supersedes the earlier local privacy-disposition status only for the transformations in [public history redactions](../PUBLIC_HISTORY_REDACTIONS.md). The owner selected MIT; third-party attribution remains intact. A read-only connected GitHub check now reported the repository private, size zero and no branches; the older 404 observation remains historical. No remote write or visibility change occurred. Original private history remains on the device, outside this publication copy. Publication and broader release acceptance remain separate owner gates.
