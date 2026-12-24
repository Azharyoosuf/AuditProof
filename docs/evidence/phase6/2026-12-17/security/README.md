# Phase6.5 — security review and BUG059

December17,2026. **Offline and approved local runtime verification passed; Phase6.5 is not fully closed.** Owner subsequently approved PostgreSQL/HTTP/TLS/browser continuation; [runtime results, initial failure and limits](runtime/README.md). [Contract](../../../../PHASE6_SECURITY_CONTRACT.md), [initial independent reviews](initial-reviews.md), [BUG059 final review](fix-review.md), [offline commands/results/skips](offline-checks.json), [final changed-source identity](final-source-hashes.json), [capability gaps](capabilities.json). HEAD remains the prior checkpoint plus existing uncommitted streaming/calibration work; manifests identify actual reviewed files. No commit or push.

## Findings and fix

One low-severity confirmed parser weakness: shared generic HTTP decode used encoding/json DisallowUnknownFields, which permits duplicate names, field case aliases and invalidUTF8 replacement. Existing-decoder requests returned201 for ambiguous events,200/cookies for duplicate login, and200 for nested duplicate bundle input. No authorization bypass demonstrated.

BUG059 adds bounded token/UTF8/depth/exact-field validation before normal typed decoding. Field names derive from existing Go tags; dynamic Data keys retain their case. Original RawMessage bytes are preserved at decode; existing ledger canonicalization still applies downstream, so hashes and valid event semantics are unchanged. Existing legacy/retained exports remain decodable. Invalid ambiguous requests now fail400 before stores/session creation. No finance schema/rule, cryptographic format, migration, dependency or frontend production change.

[Before-fix failures](json-fix/before.log), [additional original-decoder overlay reproduction](json-fix/extra-before-overlay.log), [final focused race](json-fix/frozen-security-race.log). An initial new handler test incorrectly expected submitted Data whitespace after existing canonicalization; [failure](json-fix/after-focused-race.log) preserved and assertion corrected to ValidateInput behavior. Shared source was never reverted for overlay reproduction. Independent appsec reviewer accepted final files and ran focused race checks; crypto and DB/deployment reviewers found no confirmed additional issue within their inspected scope.

## Executed evidence

Root final listener-free race across10selected packages:722test/subtest passes,2skips,0failures. Skips are standalone Merkle child helper and optional synthetic fixture generator. Two explicit real HTTP-listener tests were excluded, not counted as skips or passes. Database environment was unset; no realPG integration/deployment/recovery test run is implied.49frontend unit tests pass,0skips. Formatting,go vet ./...,go build ./...,module verification,tooling,finish and diff checks pass. Actual preinstalledGo1.27.4; go.mod minimum1.26.0 unchanged; offline module/toolchain settings enforced. Initial root vet was sandbox-blocked on existing Go cache access, retained as sandbox-blocked-vet.txt/sandbox-blocked-checks.json; escalation allowed normal cache access without services/downloads.

## Coverage ledger

| Boundary | Observed status | Limit/next evidence |
| --- | --- | --- |
| HTTP identity/tenant/roles/session/CSRF | Static independent review and existing listener-free handler tests pass | Fresh scoped realPG suite and consolidated browser workflows pass; see runtime results |
| Input/DOM/injection | BUG059 reproduced/fixed/regressed; safe rendering source review; frontend unit49pass | Actual Chrome/Safari and localHTTP/TLS checks now pass within runtime scope; not a deployed penetration test |
| Cryptographic trust/export | Independent review and current focused/full selected offline negatives pass | RealHTTP/PG plus source-built browser-download offlineCLI lane pass; independent custody not established |
| SQL grants/controlled functions/role/transaction | Independent static review no confirmed defect | Fresh scoped PostgreSQL checks pass; deployed host isolation unverified |
| TLS/secrets/mounts/signer-vault | Independent selected source review no confirmed defect | Local TLS/config/privatefile/readiness checks pass; production mounts/UID/AWS boundaries unverified |
| Supply chain | Pinned modules verified locally | Initial PATH-only discovery missed existinggovulncheck; [follow-up](supply-chain/README.md) reports sixstdlibadvisories and an OPEN toolchain patch gate |
| OWASP catalog | Existing selected security requirements guide review | Full ASVS5.0.0Level2 applicability/requirement mapping and compliance remain unverified; no certification |
| R6 independence | Three separate internal specialists plus independent fix review | Not external/Astra assessment, independent custody or integrated candidate-level R1–R6 acceptance |

OWASP identifies ASVS5.0.0 and recommends version-qualified requirement identifiers; [official reference](https://owasp.org/www-project-application-security-verification-standard/) consulted December17. This increment does not invent unverified requirement IDs or claim complete catalog conformance. In-flight export revocation remains the documented request-time authorization limit, not a newly proven immediate-revocation guarantee. Arbitrary blocking io.Reader cancellation is an embedding constraint; context checks alone cannot interrupt a blocking read.

## Permissions, cleanup and remaining gates

Before runtime approval, no PostgreSQL/container/listener/browser operation was started. The owner-approved continuation now passes the scoped [runtime verification](runtime/README.md); no AWS/download/global-install/deliberatecrash/load operation occurred. Root used the normal existing Go cache after sandbox escalation. Reviewer used /private/tmp/auditproof-phase65-appsec-go-cache but had not established its absence beforehand; it is preserved because exclusive invocation ownership is uncertain. Do not claim all temporary caches were deleted or delete it automatically.

The owner-approved cachedPG18 isolated1CPU/768MiB fixture and localHTTP/TLS/browser run completed; exact baseline inventory restored and startup approval consumed. Runtime selectors excluded default process-kill/restart/restore cases. Supply-chain follow-up now reports OPEN Go1.27.4toolchain advisories; patchedrebuild/retest, deployed boundaries, independent custody and full release validation remain gates. Actual browser results and methodology limits are linked above; offline results alone did not establish them.

Full6.4b load/burst/finance/largehistory/soak, deferred3.3custody/recovery, external security and Phase7 release gates remain open. Future intake/AI governance/licensing/redesign are not implemented by this work.
