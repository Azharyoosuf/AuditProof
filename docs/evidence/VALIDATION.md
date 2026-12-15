# Validation register

Historical outputs are summarized from this conversation; not all raw logs were saved. Prior passes do not validate later changes. Agent reports are labeled separately.

| ID | Check | Result and scope |
| --- | --- | --- |
| V001 | Original extracted library, go test -race with coverage | Observed pass, 83.9% statements; Go 1.27.4, temporary GOPATH-mode copy. Original library only. |
| V002 | Original library go vet | Observed pass. |
| V003 | Independent Python v2 hash | Observed match against Go. Not an external cryptographic audit. |
| V004 | Independent roots sizes 0..129 and every leaf inclusion proof | Observed pass in temporary harness. |
| V005 | Original boundary reproductions | Observed signed-metadata/context, old-prefix, ID-only, epoch-month, advisory alias and SQL issues. Historical findings; regression code alone does not prove every integration fix. |
| V006 | End-of-audit original preservation | Eight input files byte-identical to pre-test copies before implementation began. |
| V007 | Frontend helper tests and syntax | Six helper tests/syntax check passed, subagent-reported; raw output not attached. No real browser QA. |
| V008 | Integrated go test -race -count=1 ./... | FAILED. CLI could not build: *ledger.Store lacks AppendChecked required by httpapi.Store. Root/web/ledger packages reported passes in the PostgreSQL 18.7 run; whole product did not pass. |
| V009 | Database subtest detail | Ledger package pass observed; no full saved subtest transcript. Source-level test names are not independent result records. Test DBs subsequently removed. |
| V010 | Role/config parsing | Observed Python tomllib pass for five role files/config and required role fields. Not fresh-client activation testing. |
| V011 | Skill metadata/discovery | Five frontmatters present; all five in current catalog. No certification that skill instructions are safe/executed. |
| V012 | Resource cleanup | Observed task containers/volumes and downloaded image tags removed; existing tags preserved. |
| V013 | Browser E2E/accessibility, full appsec authorization review, vulnerability scanning | NOT RUN / no established passing evidence. |
| V014 | Deployment, restore drill, Go 1.26 compatibility, hosted CI | NOT VERIFIED. A module version declaration does not prove compiler compatibility. |
| V015 | Core hardening tests | Agent-reported earlier GOPATH-mode race pass. No fresh run or durable raw log reviewed in this planning task. |
| V016 | .gitignore behavior | Observed 43 ignore/allow cases passed using real git check-ignore in a disposable temporary repo; all current project files remain eligible. No application test or project Git initialization. |

| V017 | Planning/governance configuration | Twelve role TOMLs parse with required fields and explicit planning/no-push instructions; documentation links and git diff --check pass. Application source unchanged from initial local commit. Fresh-client role activation and application tests not run. |

Historical verdict before Phase 1: not releasable; the then-latest build failed and source inspection found no AppendChecked method. This is retained as history; current results below supersede the compilation status, not the outstanding release gates.

2026-12-01 update superseding the missing-method source observation above: a partial Store.AppendChecked implementation now exists in the working tree, but is unvalidated. Attempted GOTOOLCHAIN=local GOPROXY=off go build ./... failed on sandbox denial of the user build-cache path before compilation. Do not claim the original build blocker is resolved until compilation and relevant checks actually pass. Work paused again at the owner's phases/architecture request; application/DB tests were not run in this attempt.

## Owner-mandated integrated gates — 2026-12-01

Requirements and measurement update: ../REQUIREMENTS.md, ../IMPLEMENTATION_CONTRACT.md and ../MEASUREMENT_PLAN.md define proposed numeric objectives and test cases. Every performance/availability/recovery result remains NOT RUN or unverified as listed below. Reference hardware is not an actual provisioned environment. No claim of 30-day uptime, external certification or SLA is established.

Acceptance cases and evidence rules: [RELIABILITY_ACCEPTANCE.md](../RELIABILITY_ACCEPTANCE.md). Entries below are requirements recorded during planning, not execution results.

| ID | Gate | Result and scope |
| --- | --- | --- |
| V018 | R1 crash recovery | NOT RUN for the integrated release; failpoint/restart/publication recovery evidence required. |
| V019 | R2 transactional correctness | NOT VERIFIED for the integrated release; current baseline checks do not establish checked-append transaction behaviour or an atomic publication outbox. |
| V020 | R3 concurrency safety | NOT VERIFIED for the integrated release; real PostgreSQL multi-process and worker/publication cases required in addition to race checks. |
| V021 | R4 idempotency | NOT VERIFIED for the integrated release; concurrent/restart/ambiguous-response/conflict cases required. |
| V022 | R5 backup integrity | NOT RUN; clean restore and independent checkpoint comparison, corruption/rollback tests and measured recovery required. |
| V023 | R6 independent security verification | NOT COMPLETE; prior primitive comparisons/reviews do not establish integrated offline trust, appsec and deployment verification. No external audit/certification claimed. |

Future runs should retain revision, command, tool/database versions, redacted output, exit code and skips. Keep small text logs or CI artifact links. Screenshots complement reproducible checks. Never publish credentials, private account details, absolute home paths or real audit payloads.

## Phase 1 observed baseline — 2026-12-01

Raw sanitized outputs and source fingerprints: [phase1/2026-12-01/README.md](phase1/2026-12-01/README.md). Base 6e08b55 plus recorded working-tree changes; no new commit.

| ID | Check | Result and limits |
| --- | --- | --- |
| V024 | Installed Go 1.27.4 build/vet/race | PASS for executed checks; DB integration explicitly SKIP in initial all-package run. Partial AppendChecked now compiles; no SQL callback semantics established. Build emitted nonfatal global module stat-cache write denial; cache workaround recorded. |
| V025 | Cached Go 1.26.0 build/vet/race | PASS for executed checks; same initial DB SKIP. No toolchain download. Core target-series compatibility, not production patch endorsement or full appsec evidence. |
| V026 | Frontend helpers | Observed 6/6 Node v26.13.1 tests PASS. Not browser E2E, accessibility or CI Node 22 verification. |
| V027 | Formatting/static/module checks | Initial CLI gofmt discrepancy corrected; cached-Go-1.26 make check PASS (gofmt/vet/mod verify). Existing stat-cache warning retained; no dependency fetch. |
| V028 | Approved real PostgreSQL baseline | Cached PostgreSQL 18.6, image digest and tool versions recorded. Existing five integration subtests PASS: two-pool append, retry/conflict, tenant/paging, runtime mutation denial and privileged-tamper rejection. Not multi-process or checked-append/outbox validation. |
| V029 | Approved fixture cleanup | Fixture removal observed; pre-existing container IDs preserved; no image pull. Existing OrbStack remains running as approved, no global PostgreSQL install or external storage resources. |
| V030 | Read-only reviewer inventories | Frontend/API gap matrix and receipt/trust/admission/callback review returned by actual existing agents. No edits/tests by reviewers. Crypto reviewer previously authored core changes, so not independent acceptance of that code. Findings in PHASE1_BASELINE.md/PHASE1_CONTRACT_DECISIONS.md. |

Current verdict: Phase 1 baseline established within documented limits; compilation blocker resolved at interface/build level. Product is not release-ready. R1–R6 integrated gates, checked-append database semantics, publication/reporting, independent custody, browser/appsec/vulnerability/restore/soak and performance objectives remain unverified or unimplemented. No numeric NFR target is marked passed by these functional checks.

## Financial planning addendum — 2026-12-01

| ID | Check | Result and limits |
| --- | --- | --- |
| V031 | Synthetic financial fixture CSV/Decimal consistency | PASS: 14 invoice rows and 17 payment rows covered once by their expected-result files; 20 isolated case rows; amount/variance arithmetic consistent; eligible obligations 100030 paise, applied 46030, net variance 54000. File hashes and scope in finance/fixture-check.json. This validates design-oracle consistency, not an implemented reconciliation engine. |
| V032 | Two read-only financial design reviews | financial_contract_review and finance_security_design_review inspected draft, reported findings, then reviewed fixes and reported no remaining blocking design contradiction. Internal independent design review only; no code/runtime/release or external certification claim. |

New financial implementation, canonical manifest vectors, real financial DB behavior, independent retention, browser, vulnerability, restore/soak and measured performance acceptance remain NOT RUN/unimplemented. No service startup or Phase 2 execution occurred.

## Phase 2 start — 2026-12-02

| ID | Check | Result and limits |
| --- | --- | --- |
| V033 | Pinned frontend skills | Installed project-locally at cdc447ac47ade70daa931b5134a56f9ba0b26e95; three upstream blob IDs verified; LICENSE/provenance saved. Not a security audit or evidence fresh skill loading already occurred. |
| V034 | Chrome headless smoke | Initial sandbox exit -6; approved escalated existing Chrome exit 0 with expected synthetic local DOM update and nonfatal warnings. No app/browser workflow check; Playwright absent from project resolution. |
| V035 | Complete-event compatibility vectors | Offline race tests pass four literal chain cases; root independently recomputed all expected hashes. No SQL/financial manifests/custody validation. |
| V036 | Root increment verification | Cached Go1.26 build/vet/all-package race PASS for executed tests; PostgreSQL integration SKIP; six Node helper tests PASS. Sanitized logs/source fingerprints in phase2/2026-12-02. |
| V037 | Independent persistence/vector review | Separate read-only reviewer found no blocking flaw within proposal/test scope; root applied FK insertion-order and predecessor constraint clarifications. No runtime acceptance. |

## Phase 2.2 checked-callback isolation — 2026-12-02

| ID | Check | Result and limits |
| --- | --- | --- |
| V038 | Old-behaviour regression reproduction | Expected FAIL on real PostgreSQL in temporary source copy: idempotent retry field/Data aliasing and wrong next sequence. Actual workspace stayed fixed; raw failure retained. |
| V039 | Fixed real-DB and all-package verification | PASS: checked rejection/new/retry/conflict, field/Data isolation, lock-wait cancellation, predecessor and normalized time/data roundtrip; existing DB cases also pass. Full race with DB enabled no skips, build/vet/modverify and six Node helpers pass. Cached Go1.26.0 + actual PostgreSQL18.6; no NFR/security/recovery release claim. |
| V040 | Approved fixture cleanup | Removal exit0, fixture absence verified, pre-existing container IDs preserved. No image pull or global DB installation. |
| V041 | Independent code/test review | Separate read-only reviewer reported no blocking issue; no SQL execution by reviewer. Synchronous callbacks remain trusted and must return. Publication/admission/financial transaction scope not tested by this fix. |

Sanitized logs, results/version/cleanup and source fingerprints: [checked-append evidence](phase2/2026-12-02/checked-append/README.md).

## Phase 2.3 atomic event/publication append — 2026-12-02

| ID | Check | Result and limits |
| --- | --- | --- |
| V042 | Review-caught privilege issue | Reader direct/transitive membership in app could inherit EXECUTE; preflight now refuses without changing role memberships. Independent re-review found no remaining blocker; realDB direct/transitive regressions pass. |
| V043 | Initial failures preserved | Offline HTTP fixture omitted required Content-Type; fixed test request. First DB run passed behavioral cases but cleanup failed on invalid ENABLE ALWAYS TRIGGER USER; root corrected named guards. Logs retained, no initial pass claimed. |
| V044 | Final atomicity/admission/permission/migration cases | PASS on realPG18.6: event/task/work/count atomicity, retries atcap,12writers/3slots same/crosstenant, injectedworkfailure and txrollback, direct-write/readerdenial, Go/SQL locks, registry drift/replay and late-DDL rollback, safe legacy refusal preserving rows. Not real multiprocess/crash acceptance. |
| V045 | Final all-package and API verification | CachedGo1.26 fullrace with DB enabled no skips, build/vet/modverify, sixfrontendhelpers PASS. Actualroute+syntheticsignedcp verifies503/Retry-After/sanitization with fakeadmissionerrorstore; not browser/DB acceptance by that API case. |
| V046 | Fixture cleanup and migration preservation | One approvedcontainer through retests, removed exit0/absenceverified, preexistingIDs preserved; no imagepull. Extra uniquelyownedfixtureDBs dropped. Original001 bytes unchanged fromHEAD. |

[Atomic append evidence](phase2/2026-12-02/atomic-append/README.md) identifies final tested sources and all attempts. Publishercompletion/signing, independentcustody, finance schemas/manifests, restore/browser/security/load gates remain unverified.

## Codex context optimization — 2026-12-02

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V047 | Instruction/config structure | Twelve roleTOMLs parse; names/descriptions and fieldsets preserved; no stale planning-only role directives. Existing project config byte-identical. Installed CLI0.171.0-alpha.13.2 strict startup dryrun exits0, no server started; fresh-role activation not established. |
| V048 | Source/skill/evidence preservation | Before-hash inventory covers112 prior files; all exact matches before evidence append. Afterwards110 exact matches plus2 activity/validation files with exact original prefix preserved. New audit artifacts are separate. No product tests rerun; no new runtime acceptance claim. |
| V049 | Safeguard review | Minimal-context independent read-only reviewer initially hit usage limit, then completed one retry after owner continue; no blockers/lost safeguards reported. No edits/services/runtime tests by reviewer. |
| V050 | Size/context measurements | UTF8 bytes: root8032→4517;12roles16392→8588; old explicitly required root+fourdocs41387 versus newroot+state7688, additional relevant references still required. Not tokenizer/cache/usage measurements; no saving percentages claimed. |

[Optimization report, snapshots, metrics and checks](context-optimization/2026-12-02/README.md). Earlier code/DB evidence retains its own source identity and all initial failures.

## Phase 2 completion — 2026-12-02

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V051 | Finance manifest and byte commitments | Literal Go tests plus independent Python checks for three document/request hashes and original-source binding pass. Exact paise/shape/bounds; no CSV normalization or reconciliation engine claimed. |
| V052 | Real PostgreSQL finance transaction/permissions | Finalattempt5 PASS: schema2→3 preserves real event/job, reserved legacy namespace refusal, retries/aliases/operation scope, complete source/result relationships, review races, cross-tenant denial, table/column privilege startup refusal, direct malformed SQL unchanged counts, injected detail rollback/backpressure. |
| V053 | Tamper binding and independent review | Source/digest/projection rewrite, command redirect, removed/relocated review and changed event payload reject in observed DB tests. Independent readonly design/code/re-review found no remaining scoped blocker; not external certification or absolute active-DBA prevention. |
| V054 | True process/crash transaction checks | Four separate restricted OS writers produce21 contiguous unique/shared events and jobs. Kill child after uncommitted event/job; following append is seq22 and killed data/work absent. Client death rollback, not PGserver/power-loss/backup acceptance. |
| V055 | Integrated final checks | CachedGo1.26.0 focusedDB/fullrace/build/vet/modverify and sixNodehelpers exit0. Only TestAppendProcessWorker standalone intentionally skips; parent invokes real children. Gofmt/diffchecks pass, protectedcrypto/001/002/module hashes unchanged. |
| V056 | Failures/fixture custody | Attempts1–3 retained (nil original SQLNULL; ALWAYS trigger correctly rejects test tamper; changed003 checksum refused). Isolated defaultDB reset inside same approved fixture before successful retests4/5; no migration checksum bypass. Fixture removed exit0/absenceverified/preexistingIDs preserved. No downloads/global installs. |

[Completion evidence, source hashes, commands and every attempt](phase2/2026-12-02/completion/README.md). Phase2 completion does not pass full R1–R6/FIN acceptance or imply completed finance UI/engine, independent vault, restore, browser, security or performance validation.

## Phase 2 follow-up closure — 2026-12-02

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V057 | Additional replay coverage | PASS realPG18.6: original review replays after later head changes; regenerated source/run/review UUIDs with same semantic command return exact original resource/Event; every accepted table/work/accounting count unchanged. |
| V058 | Cancellation and mixed writers | PASS: observe actual finance advisory wait, cancel before callback, no accepted count changes, then same command succeeds/replays. Two restricted pools concurrently append four generic and four finance commands to one contiguous verified chain with complete finance projections and equal event/task/work/pending totals. Mixed pools are not mixed OS processes. |
| V059 | Review/documentation closure | Independent readonly test/disposition review reports no blocker; historical stale status labelled superseded. Proposed prerequisites/physical schema differences explicitly mapped to implemented storage or later phases. No runtime defect/fix established. |
| V060 | Final execution/source/custody | First closure attempt DB/fullrace/build/vet/modverify/sixhelpers PASS; standalone subprocess helper intentionalSKIP only. Production/migration/module bytes match prior identified sources; only one test file changed. Approved fixture removed exit0/absenceverified/preexistingIDs preserved; no pulls/globalinstall/commit/push. |

[Closure logs, commands, hashes and limits](phase2/2026-12-02/closure/README.md) supplement earlier Phase2 evidence; full release/security/performance/backup/independent-custody gates remain open.

## Phase 3 first receipt increment — 2026-12-02

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V061 | Independent literal bytes/signatures | Python framing/SHA + existingOpenSSL4.1.0 regenerate genesis/head1 signing bytes, signed envelopes and metadata exactly (5files). Public RFC8032 synthetic key only; no production keys/Go helper generation. Literal head1 synthetic hash; actual ledger-chain tests separate. |
| V062 | Receipt and cursor failure checks | PASS pinned bootstrap, extension/replay, authentic inconsistent context/count/ID/head/predecessor/fork, rollback/gap, invalid cursor/overflow, truncation and canonical encoding/bounds. Selfconsistent rehashed prefix plus authentic matching new receipt rejects against acceptedcursor; replay stillrejects damagedhistory/wrongtrustedkey. No latest/freshness/custody claims. |
| V063 | Scoped independent review | Design-before-code and final readonly code/test review report no remaining scoped blocker after allocation guard and stronger rewrite/replay tests. Reviewer executed no tests/services. Immutable external key mapping remains a trusted caller precondition. |
| V064 | Root integration/source limits | CachedGo1.26 focusedrace/cover94.8% packageonly; fullnonDBrace/build/vet/modverify/sixhelpers pass. DBparents/standaloneworker SKIP explicitly; noDBfixture.39prioridentifiedsources unchanged; addedreceiptpackage only. Protocol work does not pass full3.1/Phase3/R1–R6/FIN. |

[Receipt increment logs/hashes/commands and limitations](phase3/2026-12-02/receipts/README.md). Checkpoint-coupled persistent trust/freshness, signer separation/key lifecycle, actual independent retention and durable publication/recovery remain gates. Documentation/hook support was checked using official web fallback after manual-helper DNS failure; hooks/MCP configuration unchanged and installed-client hook compatibility untested.

## Development hooks and documentation MCP — 2026-12-02

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V065 | Official MCP live checks | Public endpoint initialize/tool discovery/search/fetch PASS; only two read-only docs tools allowlisted in project config. No repository content/customer records/secrets/session headers retained. Transport/protocol check, not automatic current-session activation. |
| V066 | Stop hook tests |10synthetic tests PASS: clean/untracked/staged/unstaged/ignored files, filenames/subdirectory paths, syntax/whitespace errors, symlink/type changes, file/byte/input/output limits, absent formatter/timeouts, refused executablefilter marker, lazyfetch env, valid JSON/manual failure status and loop prevention. Direct workspacecheck PASS. No test suite/autofix/service runs inside hook. |
| V067 | Independent review and corrections | Readonly reviewer found T-discovery/stdout/filter-lazyfetch issues; rootfixedandtested, finalreview no scopedblocker. Reviewer ran no tests/services. Hook is convenience guidance, not a sandbox or test/release attestation. |
| V068 | Config support and activation limits | InstalledCLI strict schema override validation exits0; explicitMCP setting enumeratesdocsserver. DefaultcurrentCLI listempty/noexplicitprojecttrust; globaltrust unchanged, exacthookreview/reload required. Parsing/probes/directtests do not establish autoactivation. No product runtime tests rerun or new DB/browser/release pass claimed. |

[Tooling evidence and owner activation instructions](development-tooling/2026-12-02/README.md). Existing global settings, agent count/model/permissions and application/cryptographic/migration bytes remain unchanged. CI change is local draft only; no remote writes or publication.

## Phase 3.1/3.2 trust and signer completion — 2026-12-02

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V069 | Independent full-trust formats | Root independently regenerated8keyring/checkpoint/state/frame files viaPython/OpenSSL publicRFC8032 fixture; exactmatches. Coupling/fingerprint/history/strictbounds, authentic forks/rollback/root/count/head and stale/future negatives pass. Existingroot/event/checkpoint/receipt bytes preserved. |
| V070 | Key lifecycle and journal correctness | Rotation/retirement/revocation, repeatedidleemptyranges, immutablepolicyhistory, no-clobber/permissions/seedpub checks, crossprocesslocking/CAS/cancel and stale interruptedresultrecovery pass. Policycontextquarantine preservesoldpendingentry; advancedstate neverrewinds. Localreference, notWORM/independentrecovery. |
| V071 | Actual CLI/read-only PG boundary | Actualbuiltbinary tests withPG18.6 pass bootstrap/onehead/retry/catchup/idle/rotation/emergencyconflicts; history/jobs/count unchanged. Writer/SECURITYDEFINERgrants and SETROLE/SESSIONAUTHmaskedadmin credentials refused; boundedRR snapshots rejectoversize, nottruncate. |
| V072 | Process/key access and packaging scope | Actual LinuxsignerUID10001 signsliteralgenesis;65532 cannotuse privatefixture, error sanitized. SeparateDockerblueprint modes0700 andnarrowCOPY corrected; narrowbuildinputscompile. No imagebuild/pull/deployedAPI-keymount test/hostadmin guarantee. |
| V073 | Final checks/review | FinalcachedGo1.26 focusedDB/fullrace-p1/build/vet/modverify/sixNodehelpers/tenhooktests+manualcheck PASS. Two standalonechildhelpers intentionallySKIP; DBparentsran. Independentreadonlyfinalreview reportsnosourceblocker; reviewerexecutednochecks. |
| V074 | Failures/fixture custody | Rolebootstraprace/earlierchildfailure/rawintermediatepasses retained; exactsecondinterleavingnotcaptured. Sharedglobalrolefixture packages nowserialized, actualconcurrency tests retained. Oneapprovedfixture removedexit0/absenceverified/preexistingIDs preserved, temporaryfixtureadminsremoved, nopull/globalinstall/livekeys/projectcommit/push. |

[Authoritative final commands/results, prior failures, source/binary hashes and limits](phase3/2026-12-02/trust-signer/README.md).3.1/3.2 complete within their local-reference scope. Independentvault3.3, worker/APIadoption3.4, integratedrecovery3.5 and full R1–R6/FIN/security/load/browser/restore release gates remain open. A local live observation never means independently retained.

## Phase3.3 local AWS adapter — 2026-12-03

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V075 | Canonical artifacts/operator command | Four compact kinds, expected SHA/tenant/stable identities, strict pinned reference and local CLI/file input negatives pass; no source uploads or signature/history authentication implied. |
| V076 | Actual pinned SDK local TLS | Publish/read/replay/lost response, conditional/role/owner/header/version/checksum/KMS/retention/weak preflight/cancellation/bounds/endpoint cases pass. Temporary synthetic loopback only; no AWS enforcement proof. |
| V077 | AWS infrastructure draft | Seven offline template/policy subset tests pass. Blueprint/runbook unexecuted, not AWS schema validation/IAM simulation. Initial lock permission allows bounded extensions; native COMPLIANCE shortening protection and context-constrained verifier KMS capabilities stated. |
| V078 | Final checks and review | Vet/fullrace-p1/build/modverify/sixNodehelpers/tenhooktests/template/finish/CLIbuildhelp pass after reviewer allocation fix; independent readonly review no remaining local blocker. Four DB parents/two standalone child helpers skip; browser/cloud/restore/load/hosted CI unrun. |
| V079 | Provenance and pending custody |74of78 previous identified sources unchanged, only Makefile/CI/module files changed. Prior cache/tidy/sandbox failures and first full pass preserved; no cloud/profile/credential/resources/upload, no fixture/globalinstall/commit/push. Real AWS/IAM/admin separation pending,3.3 not complete. |

[Exact commands, logs, hashes, review and remaining acceptance](phase3/2026-12-03/vault/README.md). Earlier snapshots/results remain historical and unchanged; customer-selected retention and separate provisioning/write authorization are required before actual AWS checks.

## AWS read-only prerequisites — 2026-12-03

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V080 | Real account credential compatibility | CLI and pinnedSDK GetCallerIdentity PASS with owner-configured Sydney profile; sanitized evidence. Sandbox network failure retained; escalation succeeded. No resource rights/independence inferred. |
| V081 | AWS template/current role/offline safeguards | AWS ValidateTemplate PASS, CAPABILITY_NAMED_IAM/13parameters; current-role GetRole PASS after correcting globalIAMsigningregion, firstSignatureDoesNotMatch retained. Sevenoffline safeguards PASS. No deployment/lockedversion/IAMenforcement/independentcustody acceptance. |

[Read-only observations, exact test source, sanitized outputs and limits](phase3/2026-12-03/aws-prerequisites/README.md). No product code changes; full runtime/DB/browser/restore/load suites not rerun. Provisioning and irreversible retained uploads await separate authorization and customer-selected inputs.

## AWS live fixture setup preflight — 2026-12-03

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V082 | Context-sensitive authorization simulation | Six required IAM/S3/KMS/CFN/STS actions allowed with explicit Sydney context; first simulation without context returned regional organization denies and is retained. Simulation is not service enforcement. |
| V083 | Prepared fixture and authorization boundary | Private owner parameters+seven safeguards and controller syntax PASS; independent readonly plan review no blocker. Automatic approval rejected persistentIAM creation before process startup, requiring explicit account/billing/resource authorization. No provisioning, retained upload or real retention/negative tests occurred. |

[Prepared scope, actual simulation outputs, reviewer limits and rejection](phase3/2026-12-03/aws-setup-preflight/README.md). No bypass, runtime acceptance or3.3 completion claim. Separate custody remains unresolved regardless of eventual same-account tests.

## Phase3.3 actual same-account AWS tests — 2026-12-03

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V084 | Dedicated approved fixture | Four new scoped roles, one bucket/key/stack; reviewed seven CREATE-only entries; CREATE_COMPLETE. First canonical principal path error fixed/reviewed. No existing-role edits or unrelated resources. |
| V085 | Actual application and separate client | Pub/verifier preflight, two-day publication/pinned readback, same-version retry, changedbytes conflict and role isolation PASS; CLI exact bytes/SHA/checksum/KMS/version/COMPLIANCE expiry PASS; verifier works without publisher profiles. Same account/operator, not independent custody. |
| V086 | Security rejection cohort |17expected rejections observed, original verifies. NonexistentKMS returns NotFound, not IAM proof. Extra same-keyUUIDcase returned412rather than asserted403; failed expectation retained, raw-header pin behavior unproven. Admin exact-version delete/shorten denied; IAMsimulationallowed but nativecause unisolated. |
| V087 | Final inventory and code provenance | Exactly one original version/no delete markers after all cases and aborted assertions.56prior product/test/schema/module/template/helper hashes + CLI binary unchanged. Independent readonly saved-evidence review no same-account increment blocker, no reviewer AWS/test execution. |
| V088 | Retained resources / remaining gates | Four roles/bucket/key/stack remain; one synthetic version locked until2026-12-05T07:50:38Z. No automatic cleanup or key disable/deletion. Independent admin/custody/recovery/full3.3,3.4/3.5 and release/DB/browser/load/restore/security gates remain open. |

[Actual observations, source/binary fingerprints, failures, reviewer limits and private cleanup inventory location](phase3/2026-12-03/aws-live/README.md). Original account/resource/session IDs and credentials are excluded from public evidence; no new full runtime/DB regression pass claimed for unchanged production code.

## Concurrent same-account read checks — 2026-12-03

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V089 | Concurrent publisher/verifier reads | First overlapping cold-start run hit credentialissuer429, publisherPASS/verifierFAILclosed; failure preserved. Sequential900srole-session preparation then overlapping actualSDKpublisherpreflight/verifierpinnedreadPASS, tempcredentialfilesremoved. No resource/upload/retention change, no production auth fix/concurrentpublication stress/independent custody acceptance. |

[Actual attempts, failure, exact sources, cleanup and limits](phase3/2026-12-03/aws-live/parallel/README.md). Root executed; no reviewer rerun or full runtime/database release-pass claim.

## Phase3.4 publication/API integration — 2026-12-04

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V090 | Schema4 and capability separation | Fresh/schema3upgrade/history preservation, restricted publisher/direct-DML/each individual EXECUTE/masked identity negatives pass realPG18.6. No001–003/root/signed-format/module byte changes. |
| V091 | Durable lease and accounting | Real process competition, tenant fences/expiry/renew/Release, canceled waits, callback failure, exact replay/accounting-once and explicit IdleRecovery pass. No cloud I/O inside completion transaction; CAS can survive SQL rollback and is reconciled. |
| V092 | Worker/trust integration | Frozen signing-result/policy/history/refs negatives, lostresponse/retry/pointerahead pass. RealPG+signer publicjournal+protectedjournal+worker+HTTP pipeline passes idle-CASrollback/new-event recovery while admission remains unchanged until event completion. Custody transport synthetic. |
| V093 | Retained HTTP and honest status | Required trust/no legacyfallback, append/status/export/offline bundle, tenant/auth/CSRF, current-clock callback, confirmed observation floors,10000/16MiB admission and8MiB encoded-export boundaries pass;7Nodehelpers pass. No browser/deployed mount/APIserver proof. |
| V094 | Final gates and actual CLI | Fullrace-p1/vet/build/modules/hook/template/finish/binaries pass;3standalonechildhelpersskip,parentDB/processchecksrun. Offline verifier executable accepts literal historical genesis and rejects higher minimum. Publisher positive AWS executable/deployment not run. |
| V095 | Review/failures/resource custody | Internal independent readonly source review no final blocker, reviewer executed no tests. Initial SQL/test/sandbox failures are attributed summaries; firstpass preserved. Labelledfixture removed/absenceverified/all9preexistingcontainerspreserved. No newAWSwrites/globalinstall/commit/push; remaining3.3/3.5/release gates explicit. |

[Actual commands, sources, binaries, ownership, failures, cleanup and limits](phase3/2026-12-04/publication/README.md).3.4accepted only within bounded contract; independent custody and full product/reliability/security/performance release acceptance remain pending.

## Phase3.5 integrated failure/recovery — 2026-12-04

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V096 | Actual worker death/replacement | P1–P5 realSIGKILL pass, freshchildren compare exact frozen bytes/refs/pointer/accounting. P4 actual30sDBclockexpiry; other relevantcases fixtureSQLexpiry explicitly labelled. |
| V097 | Database crash/restart | ApprovedPG18.6fixture SIGKILL/samevolume restart, all3durabilitysettings on; unavailable append503, freshpools/exacteventretry/pending/frozenpublication/status/offlineexport pass. Not powerloss/backuprestore/RPO-RTO measurement. |
| V098 | Outage/adversarial integration | F1–F4 custody/signeroutage, staleidle recovery, semantic/selfconsistent damage/truncation/DBrollback, key/policy/tenant/ref/fork/pointer refusal/restoration pass. Restarted verifier without protected latestfloor accepts authentic stillvalid olderpointer: explicit demonstrated limit. |
| V099 | Final gates/review/cleanup | FullrealPG-race-p1/vet/build/modules/7Node/10hook/7template/finish/4binaries pass;4childhelpers+restartguard skip, parents and separateD1 exercise them. Internal readonly review no blocker/noexecution. Test-oracle/harness failures preserved. Fixture+volumeremoved/all9priorcontainers+7volumespreserved. Production/schema/dependencies unchanged; independent3.3/R5/R6/phase6/release gates open. |

[Commands, raw results, source/binary fingerprints, attribution, failures, cleanup and limits](phase3/2026-12-04/recovery/README.md). Phase3.5 bounded contract passes; Phase3 overall and integrated release are not certified complete.

## Pre-4.1 five-finding fixes — 2026-12-07

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V100 | Browser submission/error/recent |15Node helper/actual-handler tests pass. ActualChrome writer101→102event flow preserves numeric bytes in PG, rejectsduplicates400, showsconflict409, independentrecent5 survivespagination/refresh/logout. ExactGo count/data oracle pass; screenshotcaptured/inspected. Not mobile/a11y/reader/expiry/deployed proof. |
| V101 | Credential reachability |21realPGsubcases refuse direct/transitive switchable privilegedroles/flags/table-column/function authority; valid app/reader/publisher and prior masking tests pass. Originalconstructoroverlay fails regressions. Startupguard only, no hostileDBA/continuousgrantprotection. |
| V102 | Merkle extreme sizes |Boundedchild regression failsbeforetimeout, passesafterdivisionguard with mathMaxInt/splitboundaries/endpoints; ordinaryproof/vectorfullsuitepasses, no wireformatchange. No currentHTTPcaller. |
| V103 | Review/final gates/cleanup |Freshreadonlyindependent source/evidence review no unresolvedblocker, relatedstatusrace fixed/retested. FinalfullrealPG-race-p1/vet/build/modules/15Node/10hook/7template/finish/binaries pass. Fivechildhelpers+browser/restartguards skip standalone; parents/browserseparate run, database-restart notrerun. Firstartifact-packagefailure/driverattempts preserved, UIbeforelogs attributedsummariesonly. Approvedfixture removed/all9priorcontainers preserved. Independentcustody/R1–R6/release remainopen. |

[Final source identity, raw checks, findings, failures, review, cleanup and limitations](reviews/2026-12-07-fixes/README.md); [durable bug/regression record](../verification/bug-regressions.md). Five findings fixed; Phase4.1 not started.

## Phase4.1 named access — 2026-12-07

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V104 | Policy and sessions | Strict roles/scope/ID/hash/JSON/privatepath/mode/bounds, cookiebinding/livechanges/rotation/revoke, unitexpiry/capacity/rate/concurrency/cancellation/mintdeadline pass. Staticembedding snapshot explicitlydifferent; no distributedlimits/MFA/SSO claim. |
| V105 | Local administration/security finding | CLI private randomtoken/newfile/nohashstdout/tombstone/immutablebindings/concurrentatomicupdate cases pass; actualcompiledCLI7lifecyclecases pass. Independent HIGHpathfinding reproducedbefore, commonstrongguard/normalization/lockownerfix passedafter and independentlyclosed BUG-006. |
| V106 | RealPG route×tenant authority |7role×routes, scopedmachines,2independenthandlerssharingpolicy, immediateexistingcookie/bearerchanges, revoke/rotate, unavailablepolicy503, forgery/legacyfinancialdenial/CSRF/logout pass. Exactlyone permitted generic event; transportcustodysynthetic. |
| V107 | Actual browser and final gates |DesktopChrome158 namedroles, machinebrowserdenial, actionvisibility/server403, activepermissiondowngrade/revocation401/login/no-storage andGo unchangedhistoryoracle pass; screenshotcaptured/inspected. FullrealPG-race-p1/vet/build/modules/16Node/10hook/7template/finish/binaries pass. Fivehelper+threeopt-inbrowser/restartguards skip; namedbrowser separatepass, oldbrowser/DBrestart notrerun. Approvedfixture removed/all9priorcontainers preserved. No productionTLS/mount/FIN/R1–R6/release acceptance. |

[Commands/source/ownership/rawresults/attempts/review/cleanup and remaining limits](phase4/2026-12-07/access/README.md). Phase4.1 foundation complete; next4.2 not started; independentcustody/deferredsecurity remains open.

## Cross-component interactions through4.1 — 2026-12-07

| ID | Check | Observed result / limit |
| --- | --- | --- |
| V108 | Current-source executable pipeline | Policy/HTTP/PG/frozenactualsigner/worker/testcustody/retainedAPI/actualofflineCLI pass; exact data/hash/refs/count/accounting, retries/rotation/revocation, pre-uploadoutage/recovery and idle postexport/oldfloor refusal. Literal key/floor expectations supplied outside exports; syntheticretention/sameownerprocesses only. |
| V109 | Financial storage/service interactions | Named helperprincipal→canonicalsource/run/proposal→exactevents/projections/dependencies/work→4frozenpublicationcycles/export pass; replayalias no duplicate, explicitcycle5/floor5positive6negative. Internaltrustedtestorchestration, no parser/matcher/financeHTTP/approval/UAT claim. |
| V110 | Both actualbrowser modes |CurrentembeddedUI/API/PG legacyexactappend102/duplicate/conflict/pagination/logout and namedrole/export403/downgrade/revoke401/no-storage pass; independentGo sideeffectoracles pass. Screenshotscaptured/inspectedbyroot, notindependentreviewer; nodesktopvisual/a11y/mobilecertification. |
| V111 | Final interaction checkpoint |Guardedmakecompatibility plusfullrealPG-race-p1/vet/build/modules/16Node/10hook/7template/finish/binaries pass. Missingfixtureguardnonzero;5standalonehelpers+3opt-inbrowser/restartguards skipinfullsuite, parenthelpers/bothbrowserharnessesranseparately;DBrestartnotrerun. Freshreadonlytestreview no unresolvedscopedblocker. Productionunchanged; fixture removed/all9priorcontainerspreserved. Deferredproduction/provider/restore/R1–R6/FIN gates remainopen. |

[Actual commands, source/binaries, matrix, rawresults/failures, review and cleanup](integration/2026-12-07/README.md). Finite compatibility evidence is not a guarantee of every combination/version; next4.2 not started.

## Phase4.2 CSV import — 2026-12-08

| ID | Gate | Actual evidence and boundary |
| --- | --- | --- |
| V112 | Strict parser and stage persistence | Pureparser unit/race/vet/5sfuzz pass; restrictedPG18.6 ledger/migrations fullrace pass; exactbytes/paise, nativeUUIDv7, fresh/schema4upgrade, ACL/column guards, exactquotas/expiry/reclamation/finalizedpostTTL/replay/alias/owner/concurrency/tamper and atomicpublicationrollback asserted. Late TTLchecks ran in rootfullsuite. |
| V113 | Service composition | Strict multipart/JSON/limits/namedscopes/cookieCSRF/currentpolicy/trust and sanitizederrors unitrace pass; realAPI→PG→syntheticsigner/localpublisher→retainedexport/offlineverification pass; sourceoriginalbytes/BOM/CRLF and originalfinalizer retained. No source-truth or independentcustody claim. |
| V114 | Review fixes and browser | Separate readonlysource/oraclereview no unresolvedscopeblocker. BUG007QP andBUG008epilogue failbefore/passafter; actualheadlessChrome158 cookie/FormData/preview/finalize/retry/canonicalread/CSRF+scope+tenantoverride/no-storage/no-runtime-exception checks pass withGoexact1acceptedsource/eventoracle. Existingdashboard/API only, no importscreen/UAT. |
| V115 | Final material gate | All11commandchecks pass: compatibility/vet/fullrealPG-race-p1/build/modules/16Node/10hook/7template/finish/4binarybuilds/help; gofmtclean. Standaloneprocesshelpers exercisedbyparents; importbrowserseparate, previousaccess/dashboardbrowser+coordinatedDBrestartnotrerun. Sourcehashesstable/SQL1–4+modulesunchanged/fixturesecretabsentfromdocs. Ownedfixture removed/all9priorcontainers preserved. FullFIN/deferredcustody/deployment/load/restore/R1–R6/release open. |

[Commands/results/source/ownership/failures/skips/review/cleanup](phase4/2026-12-08/imports/README.md). Phase4.2 complete within contract; next4.3. No cloudoperations/commit/push.

## Phase4.3 reconciliation/review — 2026-12-08

| ID | Gate | Observed result and limit |
| --- | --- | --- |
| V116 | Deterministic FIN03 | Literal31row fixtures/classifications/flags and100030due/46030applied/54000net/56000positive/2000overpaymentpaise pass; duplicate/cohort/cutoff/party/maxinputs/empty/conservation/tamper and90,820fuzz executions. Standaloneapproval-v1 literalSHA/roundtrip and sharedscope earlyexact/crossperiodduplicate tests pass. No performance/RSS/source-truth claim. |
| V117 | Atomic review/approval | Focused and finalrealPG/race pass: fresh/schema4+5→6/collisionrefusal, restrictedtable+columnguards, originalreparse/runrecompute, latestproposal/disposition/coverage/separation/currenthead/historicalretry,3distinctmakers+emptytargets,2pools exact+1accounting, postcallbackall3commandrollback,cancel/backpressure/missingapproval/requestregistrytamper. Shared16MiB/countunitboundaries+postwritecomposition, notgiantDBfixture. BUG009/010 retainedbeforefailures and passingclosure. |
| V118 | Service/browser |7actorunit matrix/strictJSON/currentpolicy/CSRF/errorchecks andrealAPI14event/14completion/signing/localpublication/exportfloor15 pass;6,000paise variance unchanged throughreviews. FinalactualChromeFormData/API maker→checker unresolvedapproval→noteinvalidation/oldretry/denials/no-storage pass; Go8event/2sourceoracle. Existingdashboard/API, no financialGUI/UAT. Syntheticcustody; financialofflineexport/recompute remains4.4. |
| V119 | Final4.3 gate | Independentreadonlysource/oraclereview no materialscopeblocker; all11compatibility/fullrealPG-race-p1/vet/build/modules/16Node/10hook/7template/finish/4binary/helpchecks0; gofmtclean. Sourcehashesstable/oldSQL1–5+formats/rootcrypto/modules preserved; skipsattributed, ownedfixture removed/all9priorcontainerspreserved. Deferredcustody/fullFIN/GUI/deployment/load/restore/R1–R6/release remainopen. |

[Exact commands/source/ownership/attempts/review/skips/cleanup](phase4/2026-12-08/reconciliation/README.md). Scoped4.3 complete; next4.4. No cloud/download/globalinstall/commit/push.

## Phase4.4 financial evidence — 2026-12-09

| ID | Gate | Actual result and limit |
| --- | --- | --- |
| V120 | Independent selected-run proof | Strictcanonical/byte/order/metadata-bijection/identity/key/policy/cycle checks, originalreparse/matcher/totals/reviewapproval ancestry and signed-but-false financialassertions pass. Draft/unapproved/noteinvalidation/unrelatedreviewomission/raw16MiBstructuralboundary/CSVformula/cohort labels; BUG011/012beforefail/afterpass. Finalrace/vet/fuzz10063execs; earlier30cohortpreserved. No latest/livecustody/source-truth claim. |
| V121 | Snapshot and real process composition | RestrictedPGreadonlyRR pre/postauth/cancel/currentpendingrun-review-approval/unknown/tamper/allprefixmetadata/concurrentappend snapshot12/current13 pass. Actualsource-built restrictedreader signer→worker→financialJSON/CSV→source-built offlineCLI validates exact10000due/4000applied/6000variance, cycle7/reject8/wrongtrustidentity/tamper; final9events/9completions, exportsreadonly and revocation401. GiantDBbudgetfixture/some row+unrelatedapprovalcombinations notgenerated. |
| V122 | Actual browser and regressions | InstalledChrome158.0.8127.109 actualembeddedHTTP/PG/FormData/API/JSON+CSVattachmentBlob/header/scope/query/makerchecker/unresolved/invalidation/retry/nobrowserstorage/no-runtimeexceptions pass, Go8events/2sources/8completions unchangedbydownloads. Browserusesinprocesssigningtesthelper+realworker; actualCLI signer verifiedseparately. Screenshotcaptured/inspected existingdashboard, nofinancialGUI/UAT/OSsave-dialogclaim. |
| V123 | Final4.4 gate | All11compatibility/fullrealPG-race-p1/vet/build/modules/16Node/10hook/7template/finish/4binary/helpchecks0, gofmtclean; readonlyindependentreview nomaterialscopeblocker. Sourcehashstable/oldcrypto+formats+SQL1–6+modulespreserved; actualskipsattributed; ownedfixture removed/all9priorcontainerspreserved/publicsecretcheckpass. Full4.5FIN/GUI/reports/deferredcustody/deployment/load/restore/R1–R6/release open. |

[Exact commands/source/ownership/failed attempts/review/skips/cleanup and limits](phase4/2026-12-09/financial-export/README.md). Phase4.4 complete within contract; next4.5. No cloud/download/globalinstall/commit/push.

## Phase4.5 financial backend integration — 2026-12-09

| ID | Gate | Actual result and boundary |
| --- | --- | --- |
| V124 | Financialprocess recovery/retry |8actualHTTP-handler/testprocessSIGKILL pre/postcommitcases +2crossprocessfinalize/runraces pass focused/finalrealPGrace. Realcurrentcallback+tentativeeventpostcheck/committedsnapshotbeforekill; exactfinance/stage/original/tombstone/event/task/work/admission/requestbinding rollback/persistence; freshchild201or200sameacceptedidentity/event;changedcontent409nonewstate. LateboundedCtx/+1eventoracles runfinalfullsuite. Notproductionservebinary/networkpacketloss/hostpowerloss. |
| V125 | Wholeliteralservice/auth/proof |31literalrows/5paise totals/17targets/38events+floor39/67CSVrows actualHTTP+source-builtofflineCLI pass;7actor12definedroutecases/foreignBvalidgenesisAresourceisolation/5cookieCSRF/currentrevoke-rotate-downgrade acceptedretrydenial/opposingCASexact+1final39events pass. Newauthenticrowdrop/reorder andunrelatedapprovalomission proofnegatives pass. NamedIDs notdistinctpeople orimmutablehistoricalpolicy. |
| V126 | FinancialPGrestart |Controlledsameownedcontainer/labelledvolumeSIGKILL/start withdurabilitysettingson passes:6committedfinancialcommands/draft/frozenpendingapproval exactstate, uncommittedrunrollback/outage503, refreshedhostendpoint/freshpools/API/sixexactreplays, frozenpublication+financialcycle7, rolledbacknewrunretry201once. Initialstaleephemeralportharnessfailurepreserved/fixedBUG013; notapplicationdefect, powerloss orbackuprestoreproof. |
| V127 | FinalPhase4backendgate |All11compatibility/fullrealPG-race-p1/vet/build/modules/16Node/10hook/7template/finish/4binary/helpchecks0, gofmtclean; actualChromeexistingfinancialBlob/API/8event2source8completion rerunpass, screenshotinspected. Independentreadonlyreviewnomaterialscopeblocker; sourcehashstable/productioncryptoformatsSQL1–6modulespreserved. Ownedfixture+volume removed/all9priorcontainers+9priorvolumespreserved. Scopedbackendphase4 complete; GUI/reports/deferredcustody/restore/load/deployment/fullFIN06/R1–R6/release remainopen. |

[Commands/failures/source/ownership/reviewer/skips/cleanup/limits](phase4/2026-12-09/financial-acceptance/README.md). FinancialDBrestart/financialbrowser ranseparately; sixchildhelpers parent-exercised, optionalpublicfixturegenerator/legacygenericrestart/prior4browserguards skipped. Next5.1; no cloud/download/globalinstall/commit/push.


## Phase5.1 calendar and durable financial capture — 2026-12-10

| ID | Gate | Actual result and boundary |
| --- | --- | --- |
| V128 | Calendar and HTTP worker | Literal week/30day/year, leap/DST/date bounds, skipped/repeated midnight rejection pass. Worker URL/TLS-policy/redirect/secret/oversize/trailing-response/cancellation/private file/once unit checks pass. Live deployed TLS/long-running worker/browser not exercised. |
| V129 | Actual capture and access | Focused/final realPG two-pool chronological capture, late/latest2invoice+payment/full-prefix watermark, frozen missing, fresh-pool resume, callback rollback/ACL/current policy/tenant/CSRF/strict requests and publication pass. Historical fixture seed is test-only; no production clock override. No schedule-specific kill/restart or report issuance claim. |
| V130 | Migration and defect | Registered6→7 preserves ordinary bytes and repeated apply; reserved action/ID collisions atomically refuse. BUG-014 direct controlled SQL year10000 end fails intended before/passes after guard; API already refused. Watermark-negative checks exactAP004 with otherwise valid next period. |
| V131 | Final gate | All11compatibility/vet/full serial-package realPG race/build/modules/frontend/hook/template/finish/binaries/help exit0; changedGo formatted and sourcehashes stable. Independent read-only source/oracle review no scoped blocker. Owned container+volume removed/all9prior containers+9volumes preserved. Actual skips and pending custody/restore/load/deployed security/fullFIN/R1–R6/release recorded. |

[Exact commands/source/review/attempts/skips/cleanup](phase5/2026-12-10/schedules/README.md). Bounded5.1 complete; next5.2. No commit/push.


## Phase5.2 immutable report snapshots — 2026-12-10

| ID | Gate | Actual result and boundary |
| --- | --- | --- |
| V132 | Model and independent proof | Canonical model/empty/missing/paise/period/command validation, authentic signed false totals/omissions/reorders/parent/watermark/duplicate requests, strict wire/depth/size and safe CSV pass. Selected report+ancestors recomputed; other canonical metadata establishes context, not unrelated source truth. |
| V133 | PostgreSQL transaction and migration | RealPG/race frozen old selection/late inputs/fresh amendment/two-pool parent CAS, stable old retry, zero-change reason, callback rollback/publication, roles/DML42501/command tamper/fresh-pool/nonUTC and preflight-before-invalidJSON pass. Registered7→8/ordinary-byte preservation/repeated apply/action+ID collision rollback pass. |
| V134 | Actual HTTP/CLI/worker | Report10000due/4000applied/6000variance→amend20000/16000 with old unchanged; named roles/foreign tenant/body/query/pending export, rejected-reason unchanged counts, cookieCSRF/live downgrade, JSON/CSV formula protection pass. Actual source-built verify-report rejects wrong tenant/future floor and passes pinned policy; actual source-built worker localHTTP captures+issues1. Inprocess signaturehelper/realworker/testcustody, not newly deployed independent signer/TLS/browser. |
| V135 | Confirmed regressions | BUG015 manual auto: cross-capture alias reproduced before/fixed with no mutation/internal progress. BUG016 real export409 and pure producer-order before failure, exact typed byte expectation/golden fix and actual pipeline after pass. Initial static review missed BUG016; follow-up reviewed actual proof/producer/fix. Unused import/private directory/Host fixture failures retained, not hidden app fixes. |
| V136 | Final verification and cleanup | All11compat/vet/full serial-package realPG race/build/modules/frontend/hook/template/finish/binaries/help0, changedGo formatted/source hashes stable and22selected oldfiles preserved. Independent read-only final source/oracle follow-up, actual skips recorded. Owned container+volume removed/all9prior containers+9volumes preserved; task diagnostics/duplicate local cache removed/shared cache preserved. No report-specific crash/restore/load/deployed security/GUI/independent custody/fullFIN/R1–R6/release claim. |

[Commands/source/review/before-after/attempts/skips/cleanup](phase5/2026-12-10/reports/README.md). Bounded5.2 complete; next5.3. No commit/push.


## System-wide review through5.2 — 2026-12-11

| ID | Gate | Actual result and limit |
| --- | --- | --- |
| V137 | Current system regression | Baseline11pass; final12compat(includes5schedule/report)/vet/fullserial-package realPGrace/build/modules/frontend/hook/template/finish/binaries/help/Linuxsignerclosure exit0. Actual198source/config/test metadata/40previousfiles unchanged; skips/separatecases explicit. |
| V138 | Person/web | Exploratory real mouse/key/text use exposed mobile defect. Finalstrict105steps0errors0runtime/PG103numeric+hostileactor+task oracle pass; four actualChrome API journeys pass;12layout cases require visible real assets, bounded viewport/longtenant and reachable scrollable table. Screenshot inspection retained. Not human study/full keyboard/screenreader/OS-saved-file or future financial GUI acceptance. |
| V139 | Recovery/restore | Actualsame-owned-volumePGSIGKILL/freshpools andcleanPGdumprestore exactall-table data/report/request/queue, immutablev1replayafterv2 andpendingpub/workerresume pass. OldvalidDB explicitlyErrTrust vsretainedexternalstate; truncatedpgrestorefails+incompletesnapshot. No powerloss/wrongtenant/fullcluster/globalrole/key recovery claim. |
| V140 | Findings/independence | BUG017signerCOPYdependency beforefail/afterLinuxbuild, BUG018public+signedin mobile before/after/actualscroll, BUG019coordinator exit0/7 propagation protected. Separate internal read-only appsec/integrity/oracle reviews; no external assurance. Current dependency advisory/deployed/load gates remain open. |
| V141 | Cleanup/handoff | Ownedfixture+volume removed/all9priorcontainers+9volumes preserved; archives/privatebrowserprofiles closed.32group matrix/repeat guide/evidence updated; no commit/push.5.3 remains onhold. |

[Source/commands/attempts/review/oracles/skips/cleanup](reviews/2026-12-11-system/README.md). Scope completion does not waive remaining release gates.


## Phase5.3 financial UI — 2026-12-11

| ID | Area | Observed result and limit |
| --- | --- | --- |
| V142 | Final gates | All11commands exit0: gofmt/vet/fullserial-package realPGrace/build/modules/frontend32/compatibility/tooling/vault-template/finish/fourbinaries. Exact commands/logs in [manifest](phase5/2026-12-11/financial-ui/final/checks.json).18skips separately classified, not silently accepted. |
| V143 | Actual UI/API/PG | RealChrome controls/automatedfile-select/DOMselectOption/date-text entry pass invalidCSV, digest confirmation, committed-finalize lostresponse exactretry, acceptedIDs/run/proposal/separatereviewerdisposition+approval/auditor/logout. Independent DB oracle sixevents/tasks/182rows/exact9099999999999909due/variance1/unresolved1approved. |
| V144 | UI safeguards | Actual-controller Node tests cover ambiguity, stale requests/401, failedreads, precommandrefresh503/noPOST, sameidentityoutagecommandretention, changedfile/kind confirmation, followupapprovedreview. Sixrealviewport/table-scroll cases390/768/1440pass after measured390→404 CSVguidancefix. Not nativekeyboardselect/date, OS-picker or full accessibility proof. |
| V145 | Findings/review | BUG020–026 mapped to protection; actualbeforelogs and preserved failedbrowserattempts. Separate final appsec/correctness reviews no scopedblocker; staleP3 truncation concern withdrawn after concretefinalsourcecheck. Internal reviews not external security assurance. |
| V146 | Identity/cleanup | 220source/config/test/instruction hashes,154baselinefiles unchanged; existingbackend/schema/core preserved. Ownedtmpfscontainer removed/all9priorcontainers+9volumes preserved, no extraresources. No cloud/download/globalchanges/commit/push; next5.4. [Evidence/remaining gates](phase5/2026-12-11/financial-ui/README.md). |


## Phase5.4 report UI — 2026-12-12

| ID | Area | Observed result and limit |
| --- | --- | --- |
| V147 | Final gates |13commands exit0: gofmt/vet/priorfinancialUIbrowser/existinglayoutbrowser/fullserialrealPGrace/build/modules/frontend44/compat/tooling/template/finish/fourbinaries. [Actual commands](phase5/2026-12-12/report-ui/final/checks.json);19fullsuite skips classified. |
| V148 | Report UI/PG | ActualChrome futureweeklyregistration/preclosetick/histories/missingzero/knownreport/lostcommittedissuanceexactretry/amendment/pending409/statusfailure/roles/logout pass. PGoracle10events/tasks/completions/2schedules/2captures/2sources/1run/3snapshots/commands, actor/predecessor/digest/nullzero exact; syntheticclosedcaptures explicitlysetup. |
| V149 | Download/independent recomputation | Fourconstructed report/runJSONCSV Blob bytes equal separately authenticated exports; actualsourcebuilt verify-report on downloadedJSON with separatelypinnedpublictrust/policySHA/mincycle verifiesv2zero report and statesunapproved/historylimits. The three report viewports and separate prior financial/layout checks are not OS-save or independent-custody proof. |
| V150 | Findings/review | BUG027malformed2xx requestretirement independentlyreproduced/fixed, BUG028scoperevocation Working message fixed;11report deterministiccontrollerchecks and44frontendpass. Separatefinalcorrectness/appsec reviews no scopedfinding. Originalbeforeartifact notsaved; reviewerbeforeoutputattributed. |
| V151 | Source/cleanup |225sourcehashes,212baselinefilespreserved includingbackend/schema/core/5.3finance; onlysevenexistingintegration/web paths changed plusnewscopedfiles. Ownedcontainer/tmpfs gone/all9priorcontainers+9volumes preserved/noextraresources. No cloud/download/globalchange/commit/push. [Evidence/limits](phase5/2026-12-12/report-ui/README.md); next5.5. |


## Phase5.5 UI/recomputation acceptance — 2026-12-12

| ID | Area | Observed result and limit |
| --- | --- | --- |
| V152 | Final gates |13commands exit0 including full serial-package realPG race, vet/build/modules/frontend49 and current priorfinancial/layout browsers;21skips explicitly classified. [Commands](phase5/2026-12-12/ui-acceptance/final/checks.json). |
| V153 | Native Chrome |196checks,28reflow cases, actual nativekeyboard/select/date, reducedmotion/focus, currentnetworkfailure, namedscopes; four real-manager files bytechecked and bothofflineCLIs. Settled contrast coverage recorded after reviewer found animation exclusions. [Finalresult](phase5/2026-12-12/ui-acceptance/browser-final-settled/result.json). No nativeOSsave/screenreader/fullWCAG claim. |
| V154 | Financial oracles | Literal nonempty64000due/50000applied/14000variance/19000positive/5000overpayment; amendment69000/19000/24000; originalbytesstable. Authenticfalse assertions pass generictrust but domainrecomputation rejects; tenant/ID/floor negatives. [Log](phase5/2026-12-12/ui-acceptance/financial-after.txt). |
| V155 | Portability/report controls | Safari27.2 seventeen coreconsole checks pass via nativeOptionTab; selecttypeahead explicitlyunverified. Extended reportcontrols durable week/30day/year, issue-due and livepolicy403 pass; older lane Blob/date/select setters distinguished. [Coverage/limits](phase5/2026-12-12/ui-acceptance/README.md). |
| V156 | Findings/source/cleanup | Eightproduction BUG029–036 fixed/tested, contrast/cleanup harness BUG037–038 recorded; independent readonlyreview.262sourcehashes/250baselinepreserved; backend/schema/core/finance/report production unchanged. [Cleanup](phase5/2026-12-12/ui-acceptance/fixture-cleanup.json) preserves unrelated resources/sharedcache. NoAWS/download/globalchange/commit/push; Phase6–7 anddeferredcustody remain. |

## Phase6.1 secure deployment —2026-12-13

| ID | Area | Observed result and limit |
| --- | --- | --- |
| V157 | Final regression |14gates all0, fullserialrealPGrace/frontend49/currentfinancial-report-layout browsers;21skips classified. Two lateaddedsecuritytestgroups separatelyracepass onfinalsource. [Commands](phase6/2026-12-13/deployment/final/checks.json). |
| V158 | Transport and readiness | Actualsourcebuiltserve/probeTLS1.2/1.3/certificateCA-name/oldTLS/Host-forwarded-cookie-CSRF/gracefulshutdown; actualrestrictedPGverify-full/pg_stat_ssl andtypedbadCA-name negatives; retainedreadinessfresh-pending-published-stale-outage-tamper/tenant/scope. [Focused](phase6/2026-12-13/deployment/focused-attempt3.txt). Syntheticcustody andreferenceCLI aredistinctproof, nofullhardenedAWSdeployment. |
| V159 | Security review/regressions | BUG039fileowner/BUG040CApath hardened; controlledpriorCApolicyfails2cases/currentracepasses. Independentreadonlyreview/pureexecution. NoforeignownerOSexploit orcompleteinjection/securitycertificationclaim. [Evidence](phase6/2026-12-13/deployment/README.md). |
| V160 | Identity and operations |273sourcehashes/261baselinepreserved; only2existingproductionpaths+10newsource/test/templatefiles; core/schema/finance/frontend unchanged. OperatorLinuxexample structurallychecked, notexecuted. Ownedfixturecleanup/priorresources/sharedcache documented; noAWS/download/globalinstall/commit/push. Next6.2 andremainingrelease/custody gatesopen. |

## Phase6.2 reliability demonstrations —2026-12-13

| ID | Area | Observed result and limit |
| --- | --- | --- |
| V161 | Process/transaction/retry |10actualSIGKILL pre/postcommit cases across5schedule/report commands; exactschema snapshots andadvancingtick vsreplay semantics. Strengthenedpublication_tenants equality infinalfullsuite. [Coverage](phase6/2026-12-13/reliability/coverage.json). |
| V162 | Concurrency |4actualcrossprocess cases initialreplay/conflict, amendmentCAS, captureticks, issue-dueuniqueness. Exactreport/request/event/work identities, contiguoushistory andpriorrows preserved. Fullrace complements ratherthanreplaces theseoracles. |
| V163 | Databasecrash |3labelledPGSIGKILL/samevolume restartlanesPASS. Reportfixture exactschema8/pendingamend/rollback/frozensignerbytes andactualofflineCLI original64000/amended69000due. fsync/synchronous_commit/full_page_writes on; notpowerloss/backup/independentcustody. [Results](phase6/2026-12-13/reliability/README.md). |
| V164 | Finalregression/review |14finalgates0/fullserialPGrace/frontend49/current3browserlanes;24skipsclassified.14coordinatorsafetytests andindependentreview pass. BUG041–043 fixed, failuresretained. Pointerexporttimeoutcauseunproven; finalreportbrowser nativeTabEnter/fourrawexports/CLI passes. |
| V165 | Source/cleanup |278sourcehashes/271baselinepreserved; onlyMakefile+existingreportdriver changed plus5test/coordinatorfiles. Applicationproduction/schema/crypto/finance/frontend unchanged. Ownedfixture+volumecleanup andpriorresources/sharedcachepreservation recorded. [Evidence/limits](phase6/2026-12-13/reliability/README.md). NoAWS/download/globalinstall/commit/push. Next6.3. |

## Phase6.3 backup and restore —2026-12-14

| ID | Area | Observed result and limit |
| --- | --- | --- |
| V166 | Fresh logical restore | Real cachedPG18.6 pg_dump/pg_restore, exact schema8 state into fresh DB, new restricted logins and original retry;8 acknowledged/recovered events, same timestamp,0 snapshot-cohort loss.3.672692s incident-to-verified; paused small fixture, no operational RPO/RTO proof. [Final result](phase6/2026-12-14/backup-restore/restore-attempt3/result.json). |
| V167 | Trust, key and financial evidence | Protected external artifacts restored to fresh private directories, pinned key recovery with missing/wrong/mode/symlink negatives and actual new signing; frozen result publishes once; original64000/amended69000 financial/report offline CLI verifies. Valid older/foreign histories rejected, five archive checks and incomplete restore rejection pass. Same-cluster globals and unencrypted protected test key; no off-host/PITR/custody acceptance. |
| V168 | Final gates and review |14 final gates0, fullserial realPG race,49 frontend tests,16 pure backup coordinator tests, three current browser workflows;25 skips classified. Independent source/oracle/result review found no remaining blocker. BUG-044 test-only identity history fix; compile/runtime failures and source-level oracle corrections retained. [Commands](phase6/2026-12-14/backup-restore/final/checks.json). |
| V169 | Source and cleanup |282 source hashes/277 preserved baseline paths; existing Makefile plus4 new test/tooling files only. Production/schema/core/finance/frontend unchanged. Owned container+volume removed;9 prior containers/9 volumes/cache preserved. Initial ID representation comparison corrected with failed evidence retained. [Evidence and limits](phase6/2026-12-14/backup-restore/README.md). No commit/push/cloud/download/global install. |

## Phase6.4a recovery extension —2026-12-15

| ID | Area | Actual result and limitation |
| --- | --- | --- |
| V170 | Fresh cluster | Fresh attempt2 globals, original restricted credentials, encrypted archives/artifacts/key,8/8 exact snapshot/replay/financial CLI and stale/foreign/corrupt negatives PASS. Same host, no independent custody. |
| V171 | Physical PITR | Attempt3 base6→target8 via WAL, sentinel9excluded, sourceoff, full snapshot/roles/replay/frozenpublication/newsigning/financial CLI PASS; missing/corruptrequiredWAL reject.3.582717s small fixture only, no latest continuous RPO/RTO. |
| V172 | Faults/review/gates | OS tmpfs ENOSPC/EACCES recover; not database fsync/powerloss. Fresh9/physical15/storage9/crypto-race pass. Final7gates and earlier10-gate fullPG milestone timing explicit; final focused source validated separately. BUG045–048 corrected. |
| V173 | Identity and limits |291hashes/279 preserved baseline; production unchanged. Cleanup2containers3volumes,9 prior containers/9volumes preserved; network1IDdiff unattributed. Full6.4a remains OPEN onLinuxsystemd/fullhardeneddeployment; custody/scale/release stillopen. [Evidence](phase6/2026-12-15/recovery/README.md). |


## Linux deployment continuation —2026-12-15

| ID | Check | Observed result and limitation |
| --- | --- | --- |
| V174 | Runtime override | Managed LXC reset credentials/security. Per-unit override restored actual netns/NoNewPriv1/RO/root EROFS, uid/caps, credentials and signer masking. Configuration-only proof avoided. |
| V175 | Real service | Hardened sourcebuilt API/directTLS200/guestPG18.7 Unix restricted connection, custody-outage503, API SIGKILL restartTLS200. No healthyAWS/kernelcrash/physicalpowerloss; stop clean exit status unverified. |
| V176 | Tooling/review | Five empty-root safety subcases racepass; format/vet/build/shell. Independent findings incorporated; final guard assertions not rerun in guest and final reviewer signoff unavailable after usage limit. |
| V177 | Cleanup | Guest/ownedhostfixtures removed;9 original containers/9volumes preserved. One anonymous extra volume provenance unresolved, untouched. [Exact evidence/limits](phase6/2026-12-15/recovery/linux-guest/README.md). |

## Phase6.4b fanless calibration —2026-12-15

| ID | Check | Observed result and limitation |
| --- | --- | --- |
| V178 | Short load |600seconds/1Hz/1tenant/1KiB,600offeredacceptedcommittedpublished,0pending/failures. p95=26.107709ms/p99=28.580042ms through scheduled commit response. Not10Hz60minB1. |
| V179 | Resources/correctness |CombinedGoRSSpeak33.812MiB/PGDocker58.3MiB,117samples/0reportedthermalwarnings. No actualtemperature/isolatedCPUbudgetproof. Exactackhistory/trust and stable retry/conflict checks pass; custody synthetic. |
| V180 | Tool/handoff |Goquantiles race/compile,5coordinatorguards/4wrapperguards/2privacytests,format/vet/build/tooling andextractedhandoffcompileMac pass. Windowsexecution/fullregression/independentreview notrun. |
| V181 | Cleanup/limits |308hashes/293preservedbaseline,productionunchanged; ownedcontainer/volume removed/all9priorcontainers/9volumes preserved. PrivateZIPsource/prompt/samples prepared withoutupload. Originallarge/long/financial/AWS targetsremainopen. [Evidence](phase6/2026-12-15/performance/README.md). |
