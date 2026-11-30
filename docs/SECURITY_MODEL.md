# Security model and boundaries

> Draft implementation/design document. The last recorded whole-product build failed and application-security validation is incomplete. Statements below describe intended controls or code under development, not a validated release. See [application security plan](APPLICATION_SECURITY_PLAN.md) and [validation register](evidence/VALIDATION.md). Implementation is paused for planning review.

Auditproof is a self-hosted PostgreSQL 18 audit-integrity tool. Its security claims are conditional on the deployment's trust boundaries; no independent external security certification has been obtained.

## Threats and protection

| Threat | Implemented control | Remaining boundary |
| --- | --- | --- |
| API client edits/deletes past events | No mutation endpoints; API derives tenant from credentials | Authorized clients may append false claims |
| Runtime DB credentials mutate history | SELECT/INSERT only; owner/superuser/mutation connections refused; immutable UPDATE/DELETE/TRUNCATE triggers | Direct INSERT credentials can inject data; detection is not origin authentication |
| Concurrent writers fork a tenant chain | Cross-process transaction advisory lock and unique tenant/sequence | All trusted writers must use the store contract |
| Stored fields or ordering changed | Versioned hash schema commits every semantic field, ID and sequence | Internally consistent rewrites need an external anchor to expose them |
| DB administrator rewrites committed history | Independent Ed25519 checkpoint head/root/count checked before append/sign/export | Administrator can destroy data; backups and external commitments are still needed |
| Database rolled back | Latest independently stored checkpoint requires its committed prefix | Deletion/rewrite of records after the last checkpoint cannot be established from that checkpoint |
| Older signed checkpoint replay | Service reads highest sequence in trusted checkpoint directory and enforces freshness; CLI accepts trusted minimum sequence | Rolling back the checkpoint directory itself defeats this unless protected externally |
| Stolen signing key or compromised signer | Signing key separate from API process; signer first validates prior commitment | Attacker controlling signer + checkpoint authority can forge future accepted commitments |
| Browser CSRF/XSS | HttpOnly SameSite=Strict cookie, CSRF token, exact origin/host checks, CSP, safe DOM rendering | No protection against compromised host/browser or stolen API credential |

## Committed bytes

The root primitive remains v2: SHA-256 of uint32 big-endian length-prefixed domain, previous hash and ordered strings. The standalone event schema domain is `auditproof-events-v1:<tenant>`; fields are tenant, decimal sequence, ID, actor, action, resource, UTC microsecond timestamp and deterministic JSON data bytes. IDs and all semantic fields enter the hash. JSON objects reject duplicate keys and excessive nesting, sort object keys, and preserve number lexical representation (`1` differs from `1.0`). This is a documented Go event encoding, not an RFC 8785 claim. Original canonical text is stored in PostgreSQL text; jsonb must not rewrite committed bytes.

## Append and signing flow

1. Authenticate tenant and writer role. Ignore no unknown fields: reject them.
2. Read the current external checkpoint, then enter the database transaction and tenant lock.
3. Read and validate the entire tenant chain and that checkpoint against the same transaction snapshot used by append.
4. Insert one contiguous event and commit. Retried identical event IDs return the original event; conflicting content fails.
5. A separate reader-only signer process validates the prior checkpoint and full current history, then publishes an immutable, atomically visible checkpoint file. New files never replace an existing sequence.

API appends acknowledge a database commit, not independent publication. The dashboard reports the number of unanchored records. Checkpoint-backed export includes only the committed prefix. Historical offline verification does not assert that an export is the latest state; the verifier must retain a trusted minimum checkpoint sequence separately when recency matters.

## Authentication and deployment

This first release is an operator-managed self-hosted tool. Operators provision high-entropy reader/writer tokens. Only SHA-256 token hashes are used by the API auth policy. Initialization also saves original tokens in a private operator credentials file; distribute securely, then remove or protect that file outside the API mount. There is no public signup, password database, SSO, billing or customer administration. Reader/writer are service roles, not independently audited human identities: the actor field is caller-supplied.

Browser sessions expire after eight hours and are held in bounded process memory. Restart invalidates sessions; API credentials remain valid until the operator changes policy/restarts. Login throttling is process-local and uses the socket peer, not untrusted forwarded headers. Deploy behind TLS and an independently configured ingress rate limiter for internet access. Exact HTTPS public origin is mandatory outside loopback; proxy headers never decide trust. No CORS wildcard is offered.

PostgreSQL credentials are trusted service secrets and can read all tenants. HTTP credentials scope tenant authorization; this release does not claim database RLS isolation against a compromised API process. The signer is also a trusted service. Use separate host/account/object storage for checkpoint replication and backups in production; Docker read-only volumes alone are not protection from host administrators. This filesystem publisher is a local deployment adapter, not certified WORM storage or an independently witnessed transparency log.

## Limitations and release gates

- No exactly-once capture guarantee: instrument the source transaction or use a transactional outbox in the integrating application.
- No proof of event truth, capture completeness, legal compliance or trusted wall-clock time.
- Full verification and append scan history; large-volume production use needs measured limits and an incremental authenticated index.
- Key rotation/revocation workflow, external witness/object-lock adapter, distributed session/rate limiting and automated restore drills remain production-hardening work.
- Availability failures and invalid/missing/stale anchors deny appends/signing/exports; read views expose the failure instead of claiming integrity.
- Base cryptography uses standard-library primitives. Protocol integration still requires independent review before security-critical production reliance.
