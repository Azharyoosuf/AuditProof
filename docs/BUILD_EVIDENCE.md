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
| [Measurement plan](MEASUREMENT_PLAN.md) | Named workloads, reference hardware, requirement-to-test mapping and target-versus-actual register; small recovery measurements do not establish production targets |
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
| [6.4b short calibration](evidence/phase6/2026-12-15/performance/README.md) |600seconds1Hz/600events andhistory/publication/replay pass; originalhigh-load/financial/large/soak targets andindependentreview remainopen. PrivateWSLhandoff prepared, notWindowsruntimeproof. |
| [6.4a Linux continuation](evidence/phase6/2026-12-15/recovery/linux-guest/README.md) | Actual hardened service isolation/TLS/outage503/process restart passed; clean-exit status and healthy AWS acceptance remain open; unknown-volume ownership unresolved. |
| [6.4a recovery](evidence/phase6/2026-12-15/recovery/README.md) | Fresh-cluster encrypted recovery/PITR/storage simulations pass; full phase OPEN for actual Linux systemd/hardened deployment. |
| [Phase6.3 backup/restore](evidence/phase6/2026-12-14/backup-restore/README.md) | Fresh logical schema8 restore, restricted replay/authorization, key recovery/new signing, financial/report CLIs and stale/foreign/corrupt negatives;14 final gates and independent review pass. Small8-event snapshot only; full disaster recovery/R5/R6 remain open. |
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
| [Phase4.1 named access](evidence/phase4/2026-12-07/access/README.md) | Named roles/machine scopes, live cookie/bearer policy updates, protected local CLI; realPG/Chrome/fullrace and separate internal review, business/production limits explicit |
| [Cross-component interactions through4.1](evidence/integration/2026-12-07/README.md) | Current-source signer/offlineCLI, policy/PG/publication/export, internalfinance storage, bothrealbrowsermodes and fullgates; finite coverage and deferred deployment/UAT boundaries explicit |
| [Development tooling](evidence/development-tooling/2026-12-02/README.md) | Project docs MCP live probes, Stop-hook tests/schema validation; project/hook trust and reload still required for automatic activation |
| [Pre-4.1 review](evidence/reviews/2026-12-07-pre41/README.md) | Five findings despite passing regressions; original reproductions and limits preserved |
| [Five-finding fixes](evidence/reviews/2026-12-07-fixes/README.md) | Scoped corrections, failing-before regressions, real PostgreSQL and Chrome verification; final outcomes and limitations recorded |
| [Context optimization](evidence/context-optimization/2026-12-02/README.md) | Instruction/config audit, before snapshots, structural checks and measured byte counts; no new product/runtime acceptance |

## Evidence rules and provenance

Every substantive update records contributor, request/decision, files or real commit, observable model/effort, validation and limitations. Separate observed output, agent reports, owner reports and proposals; unknowns remain unknown. Preserve earlier failures/logs/hashes and identify the tested source. Owner-written work follows [contribution protocol](evidence/CONTRIBUTIONS.md). No automatic transcript export, background monitoring or synchronization is configured. Redact secrets/account details/customer data before publication; owner alone pushes.

The project began with extracted library code, not an empty repository. Owner initial commit6e08b55 and supplied origin git@github.com:Azharyoosuf/AuditProof.git were observed; no agent commit/push/release/deployment/submission is claimed. Earlier GitHub404 was only a historical lookup failure, not current visibility proof. Historical PostgreSQL19/18.7 task-resource cleanup and subsequent preserved PG18cache use remain in activity evidence. Existing evidence describes its own source/version, not a future release.

Organizer requirements versus general OpenAI guidance are mapped in [guidance crosswalk](evidence/GUIDANCE_CROSSWALK.md) and [submission checklist](evidence/SUBMISSION.md). Historical project/competition decisions and previous index text are retained in [pre-cleanup snapshot](evidence/context-optimization/2026-12-02/instructions-before.json). Changing navigation does not waive eligibility, Evidence Pack or runnable-release requirements.


[Phase4.2 CSV import evidence](evidence/phase4/2026-12-08/imports/README.md): pre-code contract, parser/storage/API/auth/trust/transaction acceptance, actualChromeFormData/realPG/signing/export, failing-before/passing-after multipart fixes, separate internal readonly review, final commands/source identities/skips/attempts and scopedcleanup. Next4.3; no fullFIN/importGUI/independentcustody/release claim.


[Phase4.3 reconciliation/review evidence](evidence/phase4/2026-12-08/reconciliation/README.md): pre-codecontract, deterministicliteralfixtures, standaloneapprovalvector, restrictedPG/migration6 and currentauthority/makerchecker/CAS/retry/atomicity/tamper cases, actualChrome/API/signing/export, failing-before/passing-after guards, independentreadonlyreview, finalcommands/source/skips/cleanup. Scoped4.3 accepted; fullfinancialexport/recompute/GUI/FINrelease remain latergates.


[Phase4.4 financialexport/recomputation evidence](evidence/phase4/2026-12-09/financial-export/README.md): pre-code proofscope/limits; readonlyPGsnapshot; canonical/semanticnegativeproofs; actualsource-built signer+offlineCLI; browserJSON/CSVattachments; before/afterCSVcohort/rawJSONfixes; separateinternalreview; finalcommands/source/skips/cleanup. Historicalselected-run only, notlatest/livecustody or separatelyissuedfinancialreport. Next4.5.


[Phase4.5 financialbackend acceptance](evidence/phase4/2026-12-09/financial-acceptance/README.md): pre-codefailurematrix; eightrealHTTP-handlerprocesskills/twoprocessraces;31literalrows/17reviewtargets/role-tenant-policy-CAS; PostgreSQLfinancialcrash/restart+frozenpublication; authenticrowloss/reorder/unrelatedapprovalproofgaps; actualofflineCLI/browser; separateinternalreview; finalsource/commands/skips/ownedvolume cleanup. BackendPhase4gate acceptedwithinscope, next5.1; noGUI/fullrestore/providerindependence/R1–R6/release claim.


[Phase5.1 schedule evidence](evidence/phase5/2026-12-10/schedules/README.md): pre-code contract; civil calendar, immutable series/capture/event/publication, actual DB-time latest-source selection, named HTTP/worker access, migration7, focused PG/race and final command manifest. BUG-014 failing-before/passing-after and independent review retained. No report issuance, GUI, independent custody or release claim.


[Phase5.2 immutable-report evidence](evidence/phase5/2026-12-10/reports/README.md): pre-code contract, model/proof/CSV, schema8 atomic issuance/amendments, role/tenant/CSRF and actual retained HTTP→source-built offline CLI/worker integration, BUG-015/016 reproduced/fixed, independent source/oracle follow-up, final11checks/source/skips and fixture/diagnostic/cache cleanup. Reports remain unapproved; no GUI/independent custody/release claim.


[Pre5.3 system-wide review](evidence/reviews/2026-12-11-system/README.md),2026-12-11:32-group coverage map, actual user/browser/API/CLI journeys, PG crash/clean database restore/old-trust/truncated archive cases, independent reviews, BUG017–019 before/after/oracles, final12gates/source/skips/cleanup and owner repeat guide. Scoped implemented-functionality review, not release/independent-custody/security certification.5.3 remains on hold.


[Phase5.3 financial workflow screens](evidence/phase5/2026-12-11/financial-ui/README.md),2026-12-11: pre-code contract; actual embedded import/reconciliation/exception/review/approval UI; seven BUG020–026 fixes with regression mapping; separate final correctness/appsec review; realChrome/PG lost-response retry/exactmoney/makerchecker/auditor workflow and sixviewport checks; final11gates/source/18skip dispositions/cleanup. Owner resumed5.3, superseding earlier hold. Next5.4; native control keyboard, full accessibility/cross-browser, independent custody/deployment/load/fullrelease remain open. No commit/push.


[Phase5.4 reports/history/status/evidence UI](evidence/phase5/2026-12-12/report-ui/README.md),2026-12-12: ownerstart+separatefixtureapproval, pre-codecontract, bounded embedded report UI, malformed-success retry and permission-refresh fixes, independent appsec/correctness review, actualChrome-PG-fourrawexport-bytechecks-sourcebuiltCLI acceptance,13finalgates/44frontend/sourcehashes/19skipdispositions/cleanup. Prior financial and layout browser regressions rerun; native controls/OS save/accessibility/crossbrowser remain5.5. Independentcustody/deployment/load/fullrelease remain open. No commit/push.


[Phase5.5 UI and recomputation acceptance](evidence/phase5/2026-12-12/ui-acceptance/README.md),2026-12-12: pre-codecontract, eightproduction fixes BUG029–036 and twoharness regressions BUG037–038; actualChrome nativekeyboard/28reflow/settledcontrast/four real-manager savedexports/independentCLI, Safari17corechecks with native-dropdown limitation, literal nonempty/amendment and authentic-false recomputation, final13gates/frontend49/fullrealPGrace, source/skips/reviews/cleanup. Phases6–7/deferredcustody/formalaccessibility/fullplatform and ownerpostdevelopment deferrals remain open. No commit/push.

[Phase6.1 secure deployment and monitoring](evidence/phase6/2026-12-13/deployment/README.md),2026-12-13. DirectTLS/privateDSN/hardenedretainedstartupguards, authenticatedreadiness, boundedlocalprobe andsystemdoperator example. Actualsourcebuiltserve/probeHTTPS andrealPGverify-full/typednegativeproof,14finalgates/fullrealPGrace/frontend49/current3browserlanes, BUG039–040andindependentreview/source/skips/cleanup. Linuxruntime/hardenedretainedCLI-liveAWS/independentcustody andlaterreleasegatesremainexplicit. No commit/push.

[Phase6.2 reliability demonstrations](evidence/phase6/2026-12-13/reliability/README.md),2026-12-13.10actualreport/scheduleSIGKILLcases,4crossprocesscases and3currentPGsamevolumecrash/restartlanes with exactschema8/frozenpublication/originalreport/amendment/CLIoracles. Strictlabel/volume/URLcoordinator with14repeatablesafetytests, BUG041–043/failures, strengthenedpublicationtenantoracle,14finalgates/frontend49/source/24skips/reviews/cleanup. Reportbrowserrerun verifieskeyboardexportsubmission; originalpointertimeoutcauseunproven. Applicationproductioncodeunchanged, laterR5/R6/custody/load/deployment remainopen. No commit/push.
