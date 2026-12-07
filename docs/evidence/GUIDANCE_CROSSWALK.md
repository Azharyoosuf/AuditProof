# Organizer requirements and OpenAI guidance crosswalk

Verified 2026-12-01 (Asia/Kolkata). This is a project-maintained comparison, not an OpenAI-approved template, certification or submission. No prescribed evidence-pack file layout was found in the checked organizer page/form or general Codex guides. That bounded finding is not proof that no additional workshop instructions exist.

## Sources and authority

1. [GeeksforGeeks challenge page](https://www.geeksforgeeks.org/build-with-codex-access-code): event deliverables, scoring categories and workshop-relative deadline.
2. [Submission form linked by that page](https://docs.google.com/forms/d/e/1FAIpQLScmhNGybHj5MBDIqfYy_u_bZWBR7xec9_VbiInaSVbRYESVjg/viewform): submission inputs, lifecycle scope, individual/new-project/public/confidentiality conditions. Read only; no form response submitted. Direct opening initially failed; following the page's submission link succeeded.
3. [OpenAI Codex best practices](https://learn.chatgpt.com/guides/best-practices): general workflow advice, not event-specific pack rules.
4. [OpenAI AGENTS.md guidance](https://learn.chatgpt.com/docs/agent-configuration/agents-md): repository instruction behaviour, not organizer scoring requirements.

Official-domain searches did not identify a general OpenAI Codex Evidence Pack specification. Community posts and unrelated third-party tools are not authority for event requirements and were not used to define this pack.

## Deliverable crosswalk

The organizer requests accessible source/history/instructions/tests, a pack showing stage/capability/model use, and a working URL or installable release. Its eight lifecycle categories are tracked below; optional platform features are not mandatory just because they are mentioned in the form. Newness/individual-entry eligibility and deadline depend on actual project/workshop facts, not an agent's declaration. These summaries are from sources 1–2 above.

| Topic | Project record / observed evidence | Current gap |
| --- | --- | --- |
| Repository and development history | Owner base commit 6e08b55; AGENTS.md, source/tests and current working tree; owner-only remote publication | Planning/evidence and current source edits are uncommitted. Public remote access/history and final revision not verified in this audit. Do not invent commits or timestamps. |
| Lifecycle trace | [LIFECYCLE.md](LIFECYCLE.md), [ACTIVITY_LOG.md](ACTIVITY_LOG.md), phase/architecture/contracts | Understand/Plan evidence substantial; build/test/review partial; shipping and hosted automation not established. Seven project phases and seven engineering steps are not replacements for the organizer's eight lifecycle categories. |
| Capability use and appropriateness | [CODEX_USAGE.md](CODEX_USAGE.md), skills/role inventory, actual reviewer assignments and shell outputs | Capability records must link to performed work. No assumption that every available plugin/MCP/role was used; no need to add tools just to increase count. |
| Models and reasoning selections | [CODEX_USAGE.md](CODEX_USAGE.md) records inherited settings and missing telemetry honestly | Exact per-task model/reasoning selections and rationale need actual session metadata or attributed owner records. Never reconstruct missing settings from agent names or claim comparisons/cost savings without evidence. |
| Technical results | [VALIDATION.md](VALIDATION.md), [Phase 1 logs/fingerprints](phase1/2026-12-01/README.md) | Baseline passes are real; full reliability/security/browser/recovery/scale results and final artifact remain incomplete. |
| Runnable deliverable | CLI/container/Compose draft and phase plan | No final clean-install release or public runtime link verified. A local baseline pass is not a published runnable release. |
| Privacy/provenance/eligibility | [CONTRIBUTIONS.md](CONTRIBUTIONS.md), initial-code provenance, sanitized evidence and repository policy | Confirm public-release contents/source rights and organizer interpretation of the pre-existing unpublished code; personal submission details remain private. Commercial licensing is deferred, not a technical release requirement. |
| Submission accessibility | [SUBMISSION.md](SUBMISSION.md) and BUILD_EVIDENCE.md index | Owner must publish permitted links and verify access; agent does not push, submit or publish by API workaround. |

## Scoring coverage, not predicted score

The event page allocates 30 to lifecycle depth, 25 to capability fit, 20 to model/reasoning discipline, 15 to engineering/working result and 10 to problem/originality. Map these respectively to lifecycle/decision evidence, real tool/task records, truthful model metadata, tests/release evidence and the research/problem documents. No score or eligibility outcome is predicted. Exact organizer criteria may change; recheck before submission.

## General OpenAI workflow alignment

OpenAI recommends task context and clear outcomes, practical persistent repository instructions, appropriate tests and diff review, bounded delegation, and adding integrations/skills/automation for real needs. Its instruction guide explains how AGENTS.md is discovered and layered. Our engineering standard, role boundaries, validation register and scoped checks follow these principles in intent. They do not prove every session followed them perfectly: premature coding, failed checks and corrected instructions remain recorded. Sources 3–4 above support these workflow principles, not a particular pack format or certification.

## Evidence still to collect

- For future bounded work: actual task/model/effort when observable, reason for the selected approach, files/revision, checks and review outcome. Unknown past data stays unknown. Owner screenshots/session exports are possible supporting evidence, not an invented universal form requirement.
- Independent review closure, final R1–R6 outcomes, clean setup/restore and measured versus proposed NFRs, tied to an identified release revision.
- Actual repeatable automation/CI evidence when executed; optional scheduled tasks or remote Codex reviews only if actually used and owner-authorized. Draft YAML, authored skills and local manual commands must not be relabelled hosted runs.
- Owner-published accessible repository/evidence/release links, workshop date and private identity fields. Recheck requirements at release time. No need to publish secrets or full unredacted session history.

Result: structure aligned with the verified organizer categories; completed evidence is partial. This pack is suitable for ongoing truthful collection, not yet a completed submission.
