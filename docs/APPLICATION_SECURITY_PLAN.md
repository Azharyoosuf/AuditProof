# Application security plan — proposed for review

Status: documentation only, 2026-11-30. No full appsec validation performed. This adds a distinct workstream alongside cryptographic integrity; it does not authorize code, installations or services.

2026-12-01 requirement: [RELIABILITY_ACCEPTANCE.md](RELIABILITY_ACCEPTANCE.md) defines six mandatory integrated-release gates. Independent security verification includes both offline evidence verification under separately supplied trust and an independent appsec/crypto review; internal agent review must not be represented as external certification. Licensing implementation remains deferred under the owner's later instruction.

The owner-approved [layered build plan](LAYERED_BUILD_PLAN.md) makes security an acceptance requirement at every layer. Its security section explicitly covers encryption in transit, database/storage and backup encryption, potential payload encryption, key separation/rotation/recovery, privacy and offline licensing. Hashing and signatures do not encrypt audit data. These requirements are in scope; they have not all been implemented or validated. Map each applicable requirement to its layer, owner, test and observed result before accepting that layer.

Use stable OWASP ASVS 5.0.0 as the requirements catalog, with applicable Level 2 requirements and documented stronger controls for signer/trust storage. Map exact versioned requirement IDs and exclusions before implementation review. This is a proposed verification target, not certification. [Official ASVS](https://asvs.owasp.org/), checked 2026-11-30.

| Area | Required outcome | Release evidence |
| --- | --- | --- |
| Authentication | Scoped high-entropy credentials, secure browser login, rotation/revocation/session expiry | Invalid/revoked credentials denied; expiry/logout/replay cases; no secret leakage |
| Authorization | Server-derived tenant/role on every operation | Cross-tenant read/write/export/proof tests; reader/writer matrix |
| Actor identity | Distinguish authenticated principal from caller-supplied actor | Spoofed-actor cases and explicit attribution contract |
| Browser security | Secure HttpOnly/SameSite cookies, CSRF including login/logout, origin/host policy, CSP | Actual cross-origin/browser tests and invalid-CSRF failures |
| Input/injection | Bounded strict schemas, safe SQL/DOM and deterministic data | SQL/XSS, duplicate/unknown fields, Unicode, nesting and body-size tests |
| Availability | Bounded verification/export, cancellation, concurrency and scoped rate limits | Measured workload ceilings, timeouts and abuse cases |
| Transport/proxy | TLS and explicit proxy/origin trust | Real proxy setup, secure cookies and forwarding-header cases |
| Secrets/signing | API cannot read private signer key; no secrets in release/logs/browser storage | Runtime mount checks, secret scan and rotation/compromise procedures |
| Database | Separate owner/writer/reader roles, append-only guards, anchored check within append transaction | Permission denials, concurrent writes, rollback and privileged tamper tests |
| Privacy/evidence | Scoped minimized exports and deliberate payload/retention policy | Authorization/redaction cases; synthetic demo data |
| Deployment | Non-root, minimal capabilities, safe configuration/errors and readiness | Actual container/config inspection and failed-start tests |
| Supply chain | Reviewed pinned dependencies and supported versions | Module/vulnerability/static checks and release provenance |
| Recovery | Protected independent anchors/backups and visible failure states | Restore/tail-loss/outage/freshness drills |

The orchestrator owns gates. The crypto reviewer covers commitment correctness. Application authorization, injection, browser sessions, resource exhaustion and deployment need a separately assigned independent appsec review; the QA/security reviewer can own that explicit task. Crypto review does not implicitly cover all appsec. Role edits wait for planning review.

SDKs need idempotent retry/ambiguous-commit handling, cancellation, safe errors and no token logging. Integrators need a reliable source capture/outbox boundary when event loss matters.

MCP must reuse service authorization, minimize payloads, treat event content as untrusted, and expose no raw SQL/signer keys. Remote authorization is separate work; a fixed API token is not a complete OAuth integration. Local stdio and remote HTTP have different credential needs. [MCP authorization guidance](https://modelcontextprotocol.io/docs/tutorials/security/authorization).

Correct hashes and scanner passes do not establish secure application behavior. Public multi-customer hosting adds identity, isolation, privacy and operational obligations beyond the initial self-hosted target.


Phase4.1 scoped implementation2026-12-07: [named access contract](PHASE4_ACCESS_CONTRACT.md), [operator setup/limits](ACCESS_OPERATIONS.md), [role/session/CLI/realPG/browser evidence](evidence/phase4/2026-12-07/access/README.md). This supersedes reader/writer-only target for named finance authorization foundations. Full FIN separation/business routes, external identity providers/MFA, deployedmount/TLS, abuse/load/restore/independentsecurity gates remain later work.

Phase4.2 implemented boundary2026-12-08: bounded exact-byte multipart/CSV ingestion, current named import/view scopes, owner-private previews, strict digest-confirmed JSON finalization, current cookie/CSRF/policy recheck within acceptance transaction and sanitized errors. Independent internal source review and realAPI/PG/browser checks are recorded in [import evidence](evidence/phase4/2026-12-08/imports/README.md). No importGUI, remoteidentity, external pentest or deployed isolation claim; later maker/checker/financialexport and security gates remain open.

Phase4.3 boundary2026-12-08: strict named run/view/proposal/disposition/approval APIs, same-transaction current policy/cookieCSRF/trust rechecks, immutable versioned reviews and separate maker/checker approval. Request-derived accepted eventIDs bind retries even after privileged registry tampering; canonical originalCSV/run/review/approval checks do not rely on mutable projections alone. Postwrite bounded payload checks roll back unreadable states. [Evidence and remaining limits](evidence/phase4/2026-12-08/reconciliation/README.md). Named-ID separation is not proof of distinct people; no GUI/externalpentest/deployedsecurity certification implied.

Phase4.4 implemented boundary2026-12-09: namedtenantwide financialexport permission, readonlyconsistent PG capture with currentauth/trust pre/post and postencoding recheck, strictquery/UUID/no clienttrustoverride, complete review/approval proofmetadata, safe attachments/no-store/nosniff, derived spreadsheet-safe CSV, bounded standalone verifier with independently expected tenant/run/keyringSHA/checkpointcycle. [Actual checks and gaps](evidence/phase4/2026-12-09/financial-export/README.md). Unrelated same-tenant reviewmetadata exposure is explicit; not a per-run redacted export. No financialGUI/deployedsecurity/externalpentest/latest/livecustody certification.

Phase4.5 scopedbackendvalidation2026-12-09: actualfinancialHTTP/PG role/tenant/cookieCSRF/livepolicy/retry/CAS matrix andliteralworkflow, separateclientprocess pre/postcommit kills, controlledfinancialDBrestart andofflineproofnegatives pass withindependentreadonlysource/oraclereview. No applicationcode/permissionsrelaxation; onlytestharnessdynamic-portcleanup corrected. [Exact source/scenarios/skips/limits](evidence/phase4/2026-12-09/financial-acceptance/README.md). Not fullGUI/UAT/externalsecurity/deployment/backuprestore/performance/providerindependence or release certification.


Phase5.1 adds reviewer/explicit-machine finance:schedule scope while keeping existing legacy/preparer/auditor write boundaries. Named reads, cookie CSRF, live policy downgrade/revocation, strict JSON/query handling and trust callbacks are covered by scoped realPG HTTP tests; worker token/path/redirect/response/cancellation unit checks supplement them. [Evidence](evidence/phase5/2026-12-10/schedules/README.md). These are local bounded tests, not deployed TLS/browser/load/security certification.


Phase5.2 uses new reviewer/explicit-machine finance:report scope, existing finance:view reads and finance:export downloads. Public manual auto: IDs are reserved, stable request bindings/CAS checked under tenant serialization and current authority/trust required even on retries. Actual PG/HTTP tests exercise roles/foreign tenant, strict JSON/query, invalid reasons with unchanged durable counts, report cookie CSRF and live downgrade; opt-in worker retains private token/HTTPS-origin/redirect/timeout/response restrictions. Source-built verifier/worker actually execute locally. [Evidence](evidence/phase5/2026-12-10/reports/README.md); no new deployed TLS/browser/GUI/independent security certification is inferred.

2026-12-12 — [Future intake/reporting requirements](FUTURE_INTAKE_SECURITY_REQUIREMENTS.md) define IN-01–IN-10 with acceptance evidence. They extend security planning for future adapters and renderers without changing current release scope. OWASP guidance applies to both financial and proposed AI-governance modules, with prompt-injection controls conditional on AI extraction. Their new-component verification remains pending.
