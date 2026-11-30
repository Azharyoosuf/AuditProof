# Lifecycle evidence

The following are the organizer's exact eight stages. A source file existing does not establish successful delivery. Activity/validation IDs refer to the adjacent registers.

| Stage | Actual work | Status and outstanding evidence |
| --- | --- | --- |
| Understand | Read original sources; traced integrity behavior; independent calculations; researched real alternatives | Initial analysis performed. Customer demand, representative workload and first integration remain unvalidated. |
| Plan | Discussed architecture, database, frontend and trust separation | Draft, not approved. Owner required planning before code; version/tool inventory and security gates still need agreement. |
| Build | Orchestrator and three specialists added primitives, storage, API/CLI, UI and packaging | Partial, started prematurely; paused. Last whole-product build failed. |
| Test | Original-library race/vet/coverage, differential checks and later partial package/database checks | Mixed results; see VALIDATION.md. Browser, full appsec and fresh integrated checks remain. |
| Review | Initial source review and governance audit; independent runtime review assigned | Partial. Runtime review interrupted; no completed external security review. |
| Document | Agent/skill/integration drafts, threat model, roadmap and evidence pack | Files exist. Designs/proposals must not be presented as proven implementation. |
| Ship | CLI/container/Compose drafts | Not shipped. Need working release or approved live URL, reproducible setup, public repo and license decision. |
| Automate | CI draft and reusable skills | Hosted CI not executed; no scheduled task configured. Need demonstrated repeatable automation on real commits. |

Stage overlap is recorded honestly. Premature coding is not relabeled as an approved plan. Draft CI is not executed automation.

Intended demonstrable outcome: run Auditproof, append an authorized event, inspect it in the dashboard, publish an independent checkpoint, export committed evidence and verify offline. Show denied unauthorized writes and detection of changed committed history, with limits and appsec evidence.
