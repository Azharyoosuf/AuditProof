# Independent internal reviews — December 22

Two separate read-only reviewers received the current requirements/security model and actual working-tree source. They executed no tests/services/cloud/scans and made no edits. These are internal reviews, not external/Astra assessment or certification.

## Application-security reviewer

No confirmed security defect in inspected authentication, sessions, CSRF/origin/Host, strict input, financial maker/checker, export and browser rendering paths. Source review is selective, not exhaustive. Current generic append/export revocation is checked at request entry; finance repeats checks during acceptance/after encoding. Policy files are not atomic with PostgreSQL, named principals do not establish distinct humans, and local socket-peer/process throttling is not distributed abuse defense.

Further profile assessment confirms missing HTTPS cookie prefixes, HSTS includeSubDomains and MFA are unfulfilled ASVS requirements, not reproduced exploits. Prefix migration must cover issuance/read/logout and preserve isolated HTTP-loopback behavior; blanket HSTS subdomain enforcement requires deployment ownership/TLS policy. MFA is documented unimplemented, not automatically inapplicable. No changes approved or executed in this increment.

## Database/deployment reviewer

No actionable defect in selected controlled SQL, fixed search_path/qualified objects, grants including inherited/SET-role capability checks, tenant serialization, predecessor/admission/fencing/idempotency, selected finance precommit callbacks, DSN/TLS/key handling and endpoint restrictions. Did not exhaustively audit every finance SQL payload branch. No deployed permissions/mounts or TLS were executed.

Documented assumptions remain: service SQL credentials can read across tenants; policy changes are not DB-atomic; privileged administrators/trusted-directory rollback and independent custody remain deployment boundaries. BUG-073 Linux fixture was not reassessed here.

## Independent evidence review

Same DB reviewer additionally verified all253 uniqueL1/L2 catalog IDs/levels/status counts and feature-specific exclusions against pinned5.0.0CSV. No blanketMFA/cryptography/privacy/self-hosted exemptions. Four raw binary reports have binary/symbol metadata, successful real scanner exits, no affected finding messages and matching artifact hashes. DBtimestamp2026-12-16T21:59:06Z retained; binary symbol scans do not substitute for full source SSA. Validator conservatively rejects findings/nonzero execution/invalid essential metadata; six synthetic cases are parser protection, not product security tests. No actionable evidence issue found.

Critical reviewed source identities are bound by source-hashes.json; source-only review and runtime acceptance remain distinct.
