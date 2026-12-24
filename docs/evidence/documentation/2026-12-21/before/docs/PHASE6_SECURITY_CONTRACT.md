# Phase6.5 security review, fixes and verification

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
