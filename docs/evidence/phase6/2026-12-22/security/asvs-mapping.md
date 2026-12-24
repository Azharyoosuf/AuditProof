# ASVS 5.0.0 applicability registry — December 22, 2026

This is a complete **Level 1/2 identifier registry**, not completed verification, Level 2 compliance, certification or an external assessment. [Machine-readable controls](asvs-controls.csv) contain all 253 requirements assigned Level 1 or Level 2 in the pinned catalog: 70 Level 1 and 183 Level 2. The 92 Level 3 requirements are outside this registry's target. Individual exclusions remain reviewable scope decisions, not passes. No control is marked passed.

The baseline is the [OWASP ASVS v5.0.0 catalog](https://raw.githubusercontent.com/OWASP/ASVS/v5.0.0/5.0/docs_en/OWASP_Application_Security_Verification_Standard_5.0.0_en.csv), supplied locally at `.local/phase65-20261222/asvs-5.0.0.csv`; SHA-256 `98c8fe911b9edb403af8ee05d3ce8201ecac2659e313b053890a62847cdcf680`. The [pinned upstream license](https://github.com/OWASP/ASVS/blob/v5.0.0/LICENSE.md) is Creative Commons Attribution-ShareAlike 4.0 International, checked December 22. Attribution: OWASP ASVS contributors. This mapping uses identifiers and original assessment notes rather than reproducing requirement descriptions; the source link supplies the normative wording. Requirement IDs use the `v5.0.0-<chapter>.<section>.<requirement>` format. The assessments and compact area labels are Auditproof-specific additions.

## Status and evidence boundaries

| Status | Rows | Meaning |
| --- | ---: | --- |
| `partial_evidence` | 128 | Source or scoped historical/pure evidence; not a complete control pass. |
| `gap` | 30 | Missing behavior or policy/lifecycle evidence requiring remediation. |
| `excluded` | 81 | Narrow absent-feature decisions, independently reviewable. |
| `blocked_operator` | 13 | Required customer/operator evidence unavailable. |
| `blocked_runtime` | 1 | Required runtime/deployment observation unavailable. |

December23: all134 previously pending source/applicability assessments are recorded (75 frontend/access,59 backend/operations). Root integrated only existing registry fields and validated the253 exact IDs/levels; no upstream normative descriptions were copied into the public mapping. The MFA row now records explicit required-mode implementation with runtime acceptance pending. These assessments do not validate the new MFA installation end to end or establish final-candidate compliance. The original before-update mapping is retained privately for comparison.

CSV evidence paths are repository-root-relative, with optional line numbers. `needs_assessment` applicability deliberately leaves uncertain scope unresolved. Source paths identify assessment targets, not proof that their controls satisfy the catalog. Historical evidence refers to its recorded candidate and date. [December 17 security review](../../2026-12-17/security/README.md) and [local runtime continuation](../../2026-12-17/security/runtime/README.md) are historical. No fresh HTTP, PostgreSQL, TLS or browser tests were performed by this mapping task. The root agent reports fresh pure tests for root/finance/reports/receipts/truststate today; those tests do not establish HTTP, deployment or control-wide passes. This document itself runs only structural registry checks.

## Focused exact-ID mapping

All IDs below carry the `v5.0.0-` prefix; the CSV gives each control separately.

| Boundary | IDs | Mechanism and remaining evidence |
| --- | --- | --- |
| Authentication | 6.1.1, 6.1.3, 6.3.1, 6.3.4 | [Token/session source](../../../../../internal/httpapi/auth.go), [policy](../../../../../internal/httpapi/policy.go), [access operations](../../../../ACCESS_OPERATIONS.md): scoped named credentials, live policy and local throttling. Final-candidate path/ingress coverage pending. |
| Session lifecycle | 7.2.1–7.2.3, 7.3.2, 7.4.1–7.4.2 | Backend random reference sessions and eight-hour expiry. Idle lifetime, concurrent session policy and user session-management controls require further assessment. |
| Tenant and role authorization | 8.1.1–8.1.2, 8.2.1–8.2.3, 8.3.1, 8.4.1 | [Access contract](../../../../PHASE4_ACCESS_CONTRACT.md), credential-derived tenant/scopes and named finance routes. Historical authorization cases are scoped; SQL service credentials can read across tenants. |
| CSRF, safe browser responses | 3.3.2, 3.3.4, 3.4.3–3.4.6, 3.5.1 | [HTTP implementation](../../../../../internal/httpapi/server.go): strict same-site/HttpOnly cookies, origin checks, mutation CSRF, CSP, nosniff and referrer policy. Browser final-candidate verification pending. |
| Input and SQL | 1.2.4, 2.2.1–2.2.2, 15.3.3, 15.3.7 | Parameterized store queries, strict schemas and historical BUG059 regressions; not a complete interpreter/route inventory or injection assessment. |
| Database atomicity and privilege | 2.3.3, 13.2.2 | [Append migration](../../../../../migrations/002_publication_append.sql), [history roles](../../../../../migrations/001_audit_log.sql): controlled transactions/functions and restricted runtime grants. Fresh real-PG and deployed-role evidence pending. |
| Transport | 12.1.1, 12.2.1, 12.3.2 | Historical local TLS/origin checks; customer ingress, internal/database channels and certificate trust remain deployment work. |
| Signer and secret separation | 13.3.2, 13.2.2 | [Signer operations](../../../../SIGNER_OPERATIONS.md), separate signer build and API key exclusion. Actual customer mounts/access and independently administered custody unverified. No cryptographic hardness or algorithm analysis performed here. |
| Audit/security logging | 16.2.1–16.2.2, 16.4.2; assess 16.3.1–16.3.3, 16.4.3 | Committed audit event metadata and append-only history are scoped mechanisms. Complete authentication/denial/error logging, clock synchronization, protected analysis and alerting are not established by an event ledger. |
| Error and dependency failure | 16.5.1–16.5.3 | Sanitized client failures and fail-closed trust/policy are scoped evidence; all failure paths and log redaction remain to assess. |

## Open gaps and exclusions

Owner-authorized bounded hardening adds HTTPS host-prefix cookies and fifteen-minute authenticated-request idle expiry; HSTS includeSubDomains is operator opt-in. Pure/fake-clock/race tests and prechange negatives pass; new runtime verification is pending. Four rows now have partial evidence, not full control passes. [Hardening record](hardening/README.md).

6.3.3 now has partial evidence for the explicitly enabled required-UV WebAuthn mode. Reference mode remains single-token; no blanket compliance claim or documented relaxation is inferred. Full database/authenticator/browser acceptance remains pending. See the [December23 continuation](../../2026-12-23/security/README.md).

Password creation/reset/storage and derivation exclusions are limited to controls requiring a user-selected password facility absent from this product. Token entry masking, paste support, exact credential handling, lifecycle and factor recovery are not blanket-excluded. Protocol exclusions cover absent OAuth/OIDC/SAML, JWT authentication, GraphQL, WebSocket/WebRTC and specifically absent interpreter integrations; checkpoints are not authentication tokens. Future integrations must reopen their rows. Encryption, privacy, authentication strength, security logging, deployment secrets and external custody are not excluded merely because the product is customer-hosted.

Next work is to remediate assessed gaps, validate narrow exclusions against the final scope, and capture final-candidate behavioral/operator evidence under runtime authorization. Assessment completion is separate from verification and compliance.

Subsequent root-approved [local runtime verification](runtime/README.md) passed later on December22. It adds scoped behavior evidence; this original registry does not automatically mark requirements passed or close applicability/profile decisions.
