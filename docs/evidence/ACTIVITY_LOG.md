# Activity and decision history

All entries below occurred in this conversation on 2026-11-30, Asia/Kolkata. Exact task times, missing commit hashes and token costs are not reconstructed. This is a conversation/tool summary, not a raw session export.

| ID | Contributor / event | Result and attribution |
| --- | --- | --- |
| E001 | Owner supplied existing extracted library; requested read-only analysis | Ownership/provenance owner-reported. Eight original files inspected. No claim the starting library was created during the challenge. |
| E002 | Codex orchestrator audited code | Original race/vet/coverage and independent checks passed; boundary limitations reproduced. Original files unchanged during read-only phase. |
| E003 | Owner requested standalone product, frontend, PostgreSQL, subagents and skills | GrantSupport AGENTS.md was reference material, not platform authority. |
| E004 | Codex began implementation prematurely | Delegated crypto_hardening, postgres_engine and frontend. Wrote code/config/docs before an agreed plan: process error, not approved milestone. |
| E005 | Codex added dependencies/resources | Downloaded pgx v5.13.0/transitive modules, project-local find-skills, temporary PostgreSQL images; started existing OrbStack. No global PostgreSQL install or public publishing. |
| E006 | Owner clarified public-repo challenge scope | Slide/presentation deliverable removed. Target date supplied; workshop deadline unconfirmed. |
| E007 | Owner corrected versions/workflow | PostgreSQL 18; established supported versions. Plan, document and review before coding. Go 1.26 remains proposed baseline, not compatibility evidence or explicit version approval. |
| E008 | Codex ran partial product checks | Core/web/ledger package passes observed; application build failed on missing AppendChecked. No completed product established. |
| E009 | Owner stopped work; Codex cleaned resources | Three subagents interrupted. Removed auditproof-review-pg and auditproof-review-pg18, anonymous volumes and new postgres:19.0/18.7 tags. Preserved existing postgres:18 and postgres:16-alpine tags. |
| E010 | Codex inventoried remaining changes | Five original implementation files modified; original README/tests/vectors unchanged. Draft app files remain. No Git repository or commits created. |
| E011 | Codex audited governance read-only | Five role TOMLs parse; five skills discovered. Stale implementation-authorization text found in AGENTS.md/orchestrator role. GitHub plugin installed/enabled; no new connection installed. |
| E012 | Owner requested maintained evidence and broader appsec/integration assessment | Documentation-only update: exact organizer stages verified, evidence pack expanded, appsec/integration proposals documented. Source/configuration still frozen. |
| E013 | Owner clarified provenance and supplied remote | Starting code was an unpublished unfinished side project started recently, never uploaded to GitHub, according to owner. Remote now supplied: git@github.com:Azharyoosuf/AuditProof.git. Agent may commit locally; owner pushes. GitHub connector lookup returned 404; remote state unverified. |
| E014 | Two specialists performed planning-only reviews | Crypto trust-boundary and expanded-agent/parallel-QA recommendations returned; no code/tests/services/installations. Core agent also reported earlier core-only race pass; retained as agent-reported, not a new run. |
| E015 | Owner asked whether hosting is required and requested ignore/publication policy | Documented runnable-release alternative and planning track; updated .gitignore; verified 43 ignore/allow cases in a disposable Git fixture. No project Git initialization, commit, push or application changes. |

## Current decisions and open proposals

Owner requirements: planning/documentation/review first; PostgreSQL 18 and established versions; attribute future owner contributions; application security alongside cryptography.

Proposal only: API + dashboard + offline verification + runnable deployment first, one SDK next, optional narrow MCP adapter, plugin distribution later. No scope expansion approved by this record.

Open: workshop date and precise project-start timeline, organizer eligibility interpretation, first integration language/workload, approved architecture and license. Repository address is owner-supplied; metadata/access remain unverified. Runnable release is recommended instead of requiring live hosting.

Append future entries with stable IDs and actual artifact links. Keep earlier mistakes and failed checks visible.
