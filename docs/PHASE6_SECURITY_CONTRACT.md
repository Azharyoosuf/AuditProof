# Phase6.5 security review, fixes and verification

## Current status — December 22, 2026

Available local verification passed: independent scoped source reviews, pure/frontend checks, refreshed package/four-binary scans, realPG/API/verifiedTLS and Chrome/Safari workflows. [Latest hardening runtime evidence](evidence/phase6/2026-12-22/security/hardening/runtime/README.md). Nativefull-sourceSSA is now complete for the recorded target; ASVSprofile/applicability, final-candidate/deployment and independentcustody remain open; no fullASVS/compliance/securitycertification. See [readiness](RELEASE_READINESS.md). All owned fixtures are removed; no standing startup authorization.

## Original contract and dated amendments

The requirements and dated observations below are preserved; historical preparation statements are not current acceptance.

Authorized December17,2026 by owner request to start6.5. Assess the current working-tree candidate, including verified streaming1A/1B/2; HEAD alone does not identify it. Preserve all existing work, v2 encoding, SQL/tenant/credential boundaries and private planning. No engine expansion or deferred product features. No commit/push.

## Acceptance and boundaries

Use existing APPLICATION_SECURITY_PLAN.md, SECURITY_MODEL.md and R6 in RELIABILITY_ACCEPTANCE.md. Independently assess appsec, crypto and database/deployment boundaries. Confirmed defects need concrete reproduction where feasible, narrow fixes, deterministic regressions and final independent review. Internal agents are internal independent reviewers, not Astra execution, an external penetration test or certification. Selected OWASP ASVS5.0.0 controls guide requirements; do not claim full Level2 compliance without complete applicability mapping and evidence. Official baseline: https://owasp.org/www-project-application-security-verification-standard/ checked December17; versioned IDs must be verified against pinned catalog before use.

| Boundary | Required evidence | Current verification route |
| --- | --- | --- |
| Identity/tenant/roles/session/CSRF | Invalid/revoked/expired access and cross-tenant mutations fail without side effects | Existing handler, named policy and realPG acceptance tests; browser when separately authorized |
| Hostile input/SQL/DOM | Bounded exact schemas, duplicate/unknown fields rejected; safe SQL and rendered text | Handler negatives, pure parser tests, read-only source review; realPG/browser later |
| Cryptographic trust/export | Authentic wrong context/count/head/root/tail/legacy/trailer fails; independent trust supplied | Root/receipts/truststate/publication/evidence negative tests and separate reviewer |
| DB/deployment | Runtime restricted grants, controlled functions/transactions, TLS/private key separation/resource bounds | Static review now; isolated PG/TLS checks only after fresh service approval |
| Supply chain/secrets | Pin actual dependencies/tools, check available scanners, avoid live credentials in evidence | Module verification and tracked/source-only inspection; unavailable vulnerability tooling is a gap, not a clean scan |

Initial appsec finding: generic JSON decoding accepts duplicate and case-alias fields. Expected fix rejects ambiguous fields, invalid UTF8, trailing content and excessive nesting before side effects; preserves valid whitespace/order, number spellings and original committed RawMessage bytes. Test event/login/bundle boundaries, including nested duplicate bundle keys, exact case names and unchanged store counts. No authorization bypass demonstrated.

Independent reviewers cover nonoverlapping appsec, crypto and SQL/deployment scopes. In-flight credential revocation remains the documented request-time policy boundary, not a new guarantee. Future AI governance/intake controls remain deferred.

## Execution limits

Previous6.4b fixture was removed; no standing service approval exists. Until separately approved: no container, localhost listeners/browser sessions, AWS, downloads or global changes. Pure tests/read-only checks can run. A fresh fixture request must specify cachedPG18, isolated named volume/random localhost port,1CPU/768MiB, GOMAXPROCS1, local HTTP/TLS/browser processes if needed, cleanup and no deliberate crashes/load/cloud. Explicitly exclude default process-kill/recovery/restart/restore/deployment suites in non-crash runs; listing tests and inspecting selectors comes before execution. Do not repeat the6.4b authorization mistake.

Maintain a coverage ledger, actual command results/skips/source fingerprints/review reports, bug record and evidence index. Full6.4b performance, independentAWS custody/recovery, deployed isolation, supply-chain vulnerability scan if unavailable, and release-candidate R1–R6 remain explicit open gates. No phase/release certification follows from static review or a passing subset alone.


## Approved runtime continuation —December17

Owner approved the requested cachedPG18 fixture, localHTTP/TLS and installed browser processes. Scoped realPG/transport tests and five browser lanes passed; [evidence](evidence/phase6/2026-12-17/security/runtime/README.md) preserves the initial financial timeout, diagnostic/tooling correction and unproven original cause. Exact fixture baseline restored. No standing startup permission remains. Vulnerability scanning/deployment/custody/fullperformance/release gaps remain open.

## December22 continuation

Current source reviews, fivepure racepackages, makecheck/49frontendtests, refreshed darwin+linuxpackagescans and allfour rebuilt native binarysymbolscans pass within scope. PinnedASVSregistry enumerates253L1/L2IDs but134remainneedsassessment and5profilegaps; no fullcompliance. DBrevisionDec16explicit; fullsourceSSA unresolved. No new serviceapproval: currentPG/HTTP/TLS/browser runtime notrun. [Evidence](evidence/phase6/2026-12-22/security/README.md). Full6.5remainsOPEN; AWScustody and BUG073unchanged.

## Approved December22 runtime completion

Owner approved fresh cachedPG18/localHTTP-TLS/installedbrowsers.16selectedracepackages/740testpasses/16skips,45focusedTLS-securitytests/0skips,4Chrome+Safari27.3lanesPASS. ActualPGverify-full/pg_stat_ssl/wrongCA/hostname checks included; ordinaryfixturetraffic remainsreferenceHTTP/PGplaintext. Independentread-onlyevidence review accepts boundedlanes.247.399s, allownedprocesses/keys/container/volume cleaned and9/9baselineexact. [Evidence](evidence/phase6/2026-12-22/security/runtime/README.md). Localavailable6.5verification complete; ASVSprofile/SSA/custody/finalcandidate gaps remainopen, nofullcompliance/phase6certification. No newstandingstartupapproval.

## Revised hardening verification completed — December22

Owner-approved revisedsource runtimePASS(761race/46focusedtestpasses/5browserlanes),actualHTTPS hostcookie/HSTS headers verified;fullnativeSSA completedunder1GiB(888.8MiB/6.674s/scanner0/gate0),4refreshednativebinaryscans0affectedfindings. ReportedDBDec16,targetlimits explicit. Alltestfixturesremoved/exactbaseline; no standingstartupapproval. [Evidence](evidence/phase6/2026-12-22/security/hardening/README.md). MFA remains owner-deferred;ASVS134assessments/custody/finalcandidate/platformacceptance not waived. PriorPhase7binariesstalefornewsource.


## December23 continuation

Owner now includes built-in MFA implementation; prior deferral remains historical. [MFA contract](PHASE6_MFA_CONTRACT.md) and [results](evidence/phase6/2026-12-23/security/README.md). All134 previously unassessed registry entries received source/applicability assessments; assessment completion does not close their gaps. New MFA code invalidates prior final-source scan/runtime claims for the current candidate. Independent custody remains blocked/owner-administered; no cloud mutation authorized. Fresh service/PG/browser approval is required before runtime verification.


December23 MFA runtime follow-up: [results](evidence/phase6/2026-12-23/security/mfa-runtime/README.md) records34targetedDBpasses4skips,1204scopedregressionpasses26skips and33Chromechecks afterBUG081/082fixes. Populated8→9preserves20business tables; live operator reset invalidates an existing session. No new vulnerability scan, production MFA TLS/physical/Safari/outage or independent-custody acceptance. All owned fixtures removed/exact9/9baseline.
