# Two-to-three-day planning track

Status: 2026-11-30. Owner approved the annual customer-hosted licensing direction and the ordered method in [LAYERED_BUILD_PLAN.md](LAYERED_BUILD_PLAN.md); detailed contracts remain for review. Application implementation, dependency installation and service startup remain paused. Planning agents may inspect/research and return findings; they may not continue prior implementation. Local commits are permitted, pushes remain owner-only; no local commit is created by this planning document.

Subsequent owner-finalized direction is in [DECISIONS_AND_OPEN_ITEMS.md](DECISIONS_AND_OPEN_ITEMS.md): continuous history, calendar weeks, consecutive 30-day periods, Jan–Dec annual reporting and per-head protected vault commitments. Use its bounded open-item register instead of interpreting every historical proposal below as undecided. Product direction is approved; specific custody/acknowledgement/report/entitlement settings remain unresolved. Current work is still planning.

## Product direction

Auditproof is proposed as a self-hosted audit-integrity service for existing applications: capture authenticated events in PostgreSQL, preserve ordered history, publish independently retained commitments, and let an auditor verify an export without trusting the current database. It is a database-backed cryptographic audit trail, not a public blockchain, consensus network or cryptocurrency system.

Technical value exists, but commercial demand is unvalidated. A focused first integration and portable offline verification provide a clearer proposition than generic logging or the existence of hashes alone. Real alternatives include [WorkOS audit logging](https://workos.com/docs/audit-logs) and [Tessera transparency infrastructure](https://github.com/transparency-dev/tessera); neither their existence nor our code establishes willingness to pay. Start with one application the owner controls, one concrete workflow and one demonstrable threat scenario.

## Precise integrity contract to settle

| Actor/failure | Proposed promise | Limit to retain |
| --- | --- | --- |
| External API client | Authorized append only; no edit/delete history endpoints; server-enforced tenant | An authorized caller can submit false business claims |
| Runtime DB credential | No update/delete/truncate or ownership privileges | Direct INSERT can inject records; origin authenticity needs explicit design |
| Database administrator | Detect changes that contradict a separately trusted checkpoint | Administrator can destroy data and rewrite the unanchored tail |
| Signer compromise | Previously independently retained commitments remain useful | Compromised signer can endorse false future data or conflicting histories |
| Host controlling DB/signer/trust files | No local-only guarantee against that host | Checkpoints/keys/trust configuration need a genuine independent boundary |
| Source event never captured | Reliable capture/outbox can reduce loss | No chain can infer an event that was never recorded |

Define **committed** as a successful PostgreSQL transaction and **anchored** as coverage by an independently retained signed commitment. Do not call a commit irreversibly published. Decide whether clients need immediate committed acknowledgment, optional wait-for-anchor, or both. Corrections append a new record referencing the original, with reason and authenticated principal; they never overwrite it.

Settle deterministic field encoding, tenant/sequence/ID binding, authenticated submitter vs caller-supplied actor, contiguous ordering under concurrency, idempotency/conflicts, checkpoint freshness/continuity, replay/fork detection, bootstrap, key rotation and recovery. A separate process/read-only volume on the same administrator-controlled host is useful isolation but not an independent trust root.

Reliable integrations should document transactional outbox capture, stable event IDs, retry-safe delivery and reconciliation. Do not promise exactly-once real-world capture. [Transactional outbox guidance](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html).

## Role catalog, not a continuously running workforce

Twelve role definitions now exist in .codex/agents, including the independent cross-component QA reviewer in addition to the catalog below. These are planning/development support instructions, not permission to run every role or resume application code. Architecture and acceptance decisions remain proposals for owner review. Use a small active team within the concurrency cap.

| Role | Responsibility | Scope/permission contract |
| --- | --- | --- |
| Orchestrator | Decisions, contracts, ownership, integration, acceptance and evidence | No scope/version/publishing changes outside user authorization |
| Planner/architect | Requirements, dependencies, ADRs and acceptance criteria | Documents/findings only; no implementation |
| Researcher | Primary-source standards, versions, competitors and challenge requirements | Read/search only; no installation or account writes |
| Backend/API engineer | HTTP/service contracts and auth integration | Assigned backend files; cannot redefine security policy alone |
| PostgreSQL engineer | Schema, transactions, grants and database checks | Assigned storage/migrations; approved disposable tests only |
| Frontend engineer | Dashboard, UX/accessibility and browser flows | web files; no backend-policy changes |
| Implementation/fix engineer | Bounded boilerplate and assigned fixes | Named files only; no implicit crypto/auth/schema/dependency authority |
| Test engineer | Regression/property/API/browser tests and reproductions | Assigned tests/isolated fixtures; reports failures, no broad production fixes |
| Application-security reviewer | Authorization, sessions, injection, abuse, privacy and deployment | Findings first; independent of sole implementation author |
| Crypto reviewer | Committed bytes, signatures, proofs and trust policy | Findings first; fixes require explicit narrow assignment |
| Release/reliability reviewer | Clean setup, backups/restore, packaging and operational evidence | Review and approved disposable checks; no public deployment by default |

Documentation/evidence remains orchestrator-owned initially; a separate documentation agent can be assigned later. Boilerplate is not a license to generate unchecked authentication, migrations or crypto. Behavioral roles do not enforce OS directory permissions; inherited sandbox/approval controls still apply.

## Safe parallel test/fix workflow

Write a task contract before each lane: objective, owned files, API contract, test cases and stopping condition. Testers reproduce failures against an identified snapshot. Fixers own disjoint implementation files. Each concurrent DB lane gets its own database, runtime/checkpoint directory, port and test credentials; use separate worktrees once Git is initialized. Never let two agents patch the same file/failure or disable triggers in a shared fixture. Integrate changes sequentially and rerun cross-component checks. A fix author cannot be its sole independent security reviewer.

## Keep, add, defer and remove

- Keep: reusable primitives, PostgreSQL 18 target, API/dashboard/offline verifier, independent checkpoint design, meaningful tests, project instructions/skills and truthful evidence.
- Add to the plan: first use case, appsec ownership, source-capture contract, external checkpoint custody, correction semantics, performance budget and recovery acceptance tests.
- Defer: hosted billing/signup, SSO platform, multiple DBs, Kubernetes, multi-region consensus, many SDKs/framework plugins, extensive analytics and marketplace publication. A narrow MCP adapter stays optional after core checks.
- Remove from future claims/scope: unrelated GrantSupport/Gemini restrictions, presentation deliverables, newly released-major upgrades by default, fabricated performance and “DB administrators cannot change anything.” Stale implementation authorization and conflicting approval-gate wording have now been corrected in AGENTS.md and role instructions.
- Preserve unfinished source for inspection until the owner chooses a recovery strategy. Do not delete or commit all draft code merely to make the tree look clean. Current broken integration is not an accepted baseline.

## Development MCP/plugin needs

GitHub connector is useful for read-only repository/CI inspection when access works. Local Go/Node tools, official docs and an approved existing PostgreSQL environment cover initial development. No new database MCP, filesystem MCP or plugin bundle is necessary merely to have more integrations. Browser automation and security scanners are development tools to inventory/select, not reasons to create more product services. Any future connector gets a concrete purpose, authorized data scope and actual connection check. Product MCP/SDK/plugin scope is in INTEGRATION_SCOPE.md.

## Measurements before claims

| Measure | Why | Target status |
| --- | --- | --- |
| Commit acknowledgment latency by chain size and concurrent writers | Current full-history append validation can become costly | Workload and numerical target to agree |
| Anchor lag in seconds and record count | Defines exposed unanchored window | Policy and measured target to agree |
| Verification/export time and memory by history size | Bounds resource exhaustion and practical use | Benchmark plan pending |
| Outbox backlog, retry conflicts and sequence continuity | Shows delivery reliability and consistency | Fault-injection cases pending |
| Restore time and maximum acceptable data loss | Distinguishes integrity from recovery | RTO/RPO to agree; no numbers invented |
| Auth denials, integrity failures, stale anchors and signer errors | Operational visibility | Alert/log design pending; never log secrets/payloads by default |

Privacy/retention decisions must be explicit: immutable plaintext, deletion requirements and retention periods cannot be resolved by silently rewriting committed records. Determine what data should be captured before building a large log of sensitive material.

## Planning outputs

Day 1: agree user/problem, non-goals, threat model, trust/capture boundaries and existing-tool inventory. Day 2: agree event/API/export contracts, permissions, checkpoint lifecycle, agent ownership and appsec/acceptance matrix. Day 3 if needed: prioritize a dependency-ordered backlog, release/restore process, exact version/tool choices, scope cuts and evidence/commit workflow. These are proposed relative days; no scheduled automation or guaranteed completion date is created.

Gate before coding: owner-reviewed plan, clear acceptance criteria, explicit handling of the unfinished draft and a single approved environment. Strong first demonstration: append concurrent events, checkpoint them, attempt controlled mutation with restricted and administrator credentials, show the correct denial/detection distinction, then verify an export offline. Perform it only in approved synthetic fixtures after implementation/testing is authorized.
