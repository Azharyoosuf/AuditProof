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
