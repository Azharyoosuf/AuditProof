# Auditproof — Codex Evidence Pack

Start with [current project state](PROJECT_STATE.md), then open only evidence relevant to the task. This index is maintained by the project; it is not an organizer-issued/OpenAI-certified template. Planning/code/test presence is not passing release evidence. No validated release or completed R1–R6 is claimed.

## Records

| Record | Purpose |
| --- | --- |
| [Lifecycle](evidence/LIFECYCLE.md) | Exact challenge stages, actual work and missing evidence |
| [Activity history](evidence/ACTIVITY_LOG.md) | Decisions, contributions, corrections and cleanup |
| [Validation register](evidence/VALIDATION.md) | Observed passes/failures, agent reports and checks not run |
| [Codex usage](evidence/CODEX_USAGE.md) | Actual capabilities, agents, skills and model/effort uncertainty |
| [Contribution protocol](evidence/CONTRIBUTIONS.md) | Owner-written work and future session handoffs |
| [Submission checklist](evidence/SUBMISSION.md) | Outstanding release/submission requirements |
| [Guidance crosswalk](evidence/GUIDANCE_CROSSWALK.md) | Verified organizer requirements versus OpenAI workflow guidance, actual pack coverage and missing evidence |
| [Source snapshot](evidence/SOURCE_SNAPSHOT.json) | Digests identifying inspected source, not a release attestation |
| [Application security plan](APPLICATION_SECURITY_PLAN.md) | Security requirements beyond cryptography |
| [Engineering standard](ENGINEERING_STANDARD.md) | Owner-defined seven-step workflow and ten design principles; traceability and security-preserving degradation |
| [Delivery phases](PHASE_PLAN.md) | Seven proposed delivery phases, dates, layer mapping, exit gates and stop/cut rules |
| [Architecture](ARCHITECTURE.md) | Module responsibilities, data flows, trust/process boundaries, current-versus-planned state and outstanding contracts |
| [Product scope clarification](PRODUCT_SCOPE.md) | Historical scope discussion; current reconciliation contract is linked separately |
| [Financial-first release revision](FINANCIAL_RELEASE_PLAN.md) | Latest owner domain choice, proposed CSV reconciliation beta, new modules/FIN requirements and revised conditional schedule |
| [Financial implementation contract](FINANCIAL_IMPLEMENTATION_CONTRACT.md) | Concrete CSV/money/matching/review/storage/retention defaults, reviewed failure boundaries and phase-specific gates |
| [Financial design fixtures](evidence/finance/README.md) | Synthetic source CSVs, literal expected row results and arithmetic; not executed financial-engine tests |
| [Financial market assessment](FINANCIAL_MARKET_RESEARCH.md) | Customer-side adoption, forum pain, incumbent alternatives, unvalidated buyer/value hypotheses and bounded validation plan |
| [Functional and non-functional requirements](REQUIREMENTS.md) | Traceable behaviours, proposed numeric targets, SLIs/SLOs and honest availability claim language |
| [Implementation contract](IMPLEMENTATION_CONTRACT.md) | Proposed environment, event/idempotency/transaction/publication/access/report/evidence behaviour |
| [Measurement plan](MEASUREMENT_PLAN.md) | Named workloads, reference hardware, requirement-to-test mapping and target-versus-actual register; no runtime measurements yet |
| [Phase 1 baseline](PHASE1_BASELINE.md) | Five-part execution status, real tool/database checks, source gaps and cleanup |
| [Phase 1 contract decisions](PHASE1_CONTRACT_DECISIONS.md) | Review corrections: receipt/checkpoint identities, trust state, transactional admission and test backlog |
| [Phase 1 raw evidence](evidence/phase1/2026-12-01/README.md) | Sanitized check logs, environment/result metadata and tested-source fingerprints |
| [Mandatory reliability gates](RELIABILITY_ACCEPTANCE.md) | Crash recovery, transactions, concurrency, idempotency, restored-backup integrity and independent security verification; all integrated gates unverified |
| [Integration scope](INTEGRATION_SCOPE.md) | API, frontend, deployment, SDK, MCP and plugin priorities |
| [Planning track](PLANNING_TRACK.md) | Two-to-three-day design work, expanded agent roster and measurable security contract |
| [Governing layered build plan](LAYERED_BUILD_PLAN.md) | Governing layer order/security gates; licensing implementation deferred; current progress in PROJECT_STATE |
| [Decisions and remaining choices](DECISIONS_AND_OPEN_ITEMS.md) | Latest settled scope, calendar reporting, protected per-head vault design, release target and explicit unresolved settings |
| [Recommended implementation defaults](IMPLEMENTATION_DEFAULTS.md) | Four concrete policy recommendations, Go/static frontend and resource priorities; commercial licensing deferred |
| [Transferable design points](TRANSFERABLE_DESIGN_POINTS.md) | GrantSupport reference foundations, Auditproof proposals and separate-project handoff; no required integration |
| [Market and feasibility](MARKET_AND_FEASIBILITY.md) | Primary-source category evidence, differentiation hypothesis and conditional 30-day beta scope |
| [Community relevance](COMMUNITY_RELEVANCE.md) | Forum problem requests, skeptical feedback, close alternatives and competition-versus-business conclusions |
| [Repository/release policy](REPOSITORY_POLICY.md) | What to version, what to ignore, and runnable-release delivery |


## Increment evidence

Owner's deferred security-validation decision and resumption criteria: [tracking register](DEFERRED_SECURITY_VALIDATION.md). Same-account multi-role tests remain development evidence; independent-custody acceptance is not waived.

| Increment | Actual results and limits |
| --- | --- |
| [Phase 1](evidence/phase1/2026-12-01/README.md) | Baseline checks and approved cached PG18 fixture; original skips/failures preserved |
| [Financial design](evidence/finance/README.md) | Literal synthetic cases and arithmetic, not engine execution |
| [Phase 2 start](evidence/phase2/2026-12-02/README.md) | Literal event vectors, pinned UI skills, synthetic Chrome smoke; initial DB skip |
| [Callback isolation](evidence/phase2/2026-12-02/checked-append/README.md) | Old bug reproduced; fixed realDB/race checks; fixture removed |
| [Atomic append](evidence/phase2/2026-12-02/atomic-append/README.md) | Restricted event/task/work/accounting, capacity/migration tests; initial failures and retests preserved; publisher unfinished |
| [Phase2 completion](evidence/phase2/2026-12-02/completion/README.md) | Finance canonical storage/binding, atomicity and true subprocess/death rollback; final DB/race checks and review, failures preserved; release gates remain open |
| [Phase2 follow-up closure](evidence/phase2/2026-12-02/closure/README.md) | Old-review/regenerated-ID retries, observed finance lock cancellation and mixed writers pass; older proposal reconciled; production source unchanged |
| [Phase3 receipt start](evidence/phase3/2026-12-02/receipts/README.md) | New receipt/cursor protocol, independent Python/OpenSSL vectors and scoped nonDB tests/review; full accepted state/signer/vault/workers remain open |
| [Phase3.1/3.2 trust and signer](evidence/phase3/2026-12-02/trust-signer/README.md) | Full trust coupling/freshness, secure standalone signer/local CAS, actual PG/binary/UID checks and review; independent vault/publisher/API adoption remain open |
| [Phase3.3 local AWS adapter](evidence/phase3/2026-12-03/vault/README.md) | Actual SDK local TLS/race checks, canonical version references, operator CLI and unexecuted S3/KMS/IAM blueprint; real independent custody pending |
| [AWS read-only prerequisites](evidence/phase3/2026-12-03/aws-prerequisites/README.md) | Live CLI/pinnedSDK authentication, AWS template syntax and current-role inspection; no resources/upload or real retention acceptance |
| [AWS setup preflight](evidence/phase3/2026-12-03/aws-setup-preflight/README.md) | Sydney-context permission simulation, parameter safeguards and independent plan review; automatic approval rejected IAM creation before execution, explicit approval needed |
| [AWS live same-account tests](evidence/phase3/2026-12-03/aws-live/README.md) | Dedicated fixture deployed; real SDK/CLI/version/retention/retry/conflict/denial tests and final inventory; failed expectations preserved, independent custody pending |
| [Phase3.4 publication/API](evidence/phase3/2026-12-04/publication/README.md) | Schema4 queue/fences/idle recovery, protected manifest, retained API/export/CLIs; realPG/fullrace and scoped source review pass, synthetic integration custody and deployment limits explicit |
| [Phase3.5 recovery](evidence/phase3/2026-12-04/recovery/README.md) | Five actual worker SIGKILL boundaries, realPG crash/restart, outage/tamper/fork/rollback, full gates and internal review; synthetic custody/fresh-floor/independent security limits explicit |
| [Development tooling](evidence/development-tooling/2026-12-02/README.md) | Project docs MCP live probes, Stop-hook tests/schema validation; project/hook trust and reload still required for automatic activation |
| [Pre-4.1 review](evidence/reviews/2026-12-07-pre41/README.md) | Five findings despite passing regressions; original reproductions and limits preserved |
| [Five-finding fixes](evidence/reviews/2026-12-07-fixes/README.md) | Scoped corrections, failing-before regressions, real PostgreSQL and Chrome verification; final outcomes and limitations recorded |
| [Context optimization](evidence/context-optimization/2026-12-02/README.md) | Instruction/config audit, before snapshots, structural checks and measured byte counts; no new product/runtime acceptance |

## Evidence rules and provenance

Every substantive update records contributor, request/decision, files or real commit, observable model/effort, validation and limitations. Separate observed output, agent reports, owner reports and proposals; unknowns remain unknown. Preserve earlier failures/logs/hashes and identify the tested source. Owner-written work follows [contribution protocol](evidence/CONTRIBUTIONS.md). No automatic transcript export, background monitoring or synchronization is configured. Redact secrets/account details/customer data before publication; owner alone pushes.

The project began with extracted library code, not an empty repository. Owner initial commit6e08b55 and supplied origin git@github.com:Azharyoosuf/AuditProof.git were observed; no agent commit/push/release/deployment/submission is claimed. Earlier GitHub404 was only a historical lookup failure, not current visibility proof. Historical PostgreSQL19/18.7 task-resource cleanup and subsequent preserved PG18cache use remain in activity evidence. Existing evidence describes its own source/version, not a future release.

Organizer requirements versus general OpenAI guidance are mapped in [guidance crosswalk](evidence/GUIDANCE_CROSSWALK.md) and [submission checklist](evidence/SUBMISSION.md). Historical project/competition decisions and previous index text are retained in [pre-cleanup snapshot](evidence/context-optimization/2026-12-02/instructions-before.json). Changing navigation does not waive eligibility, Evidence Pack or runnable-release requirements.
