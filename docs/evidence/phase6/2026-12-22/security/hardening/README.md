# Bounded session hardening — December 22, 2026

**Implemented and verified within the approved local scope.** Owner explicitly keeps MFA deferred and HSTS subdomains opt-in. [Contract](../../../../../PHASE6_SESSION_HARDENING.md) preceded code. The existing actual-TLS process test now passes with prefixed-cookie and opt-inHSTS assertions. No new dependency/schema/ledger/signature/finance-policy change, cloud operation or publication.

HTTPS issues/reads/deletes only `__Host-auditproof_session`: Secure/HttpOnly/SameSiteStrict/Path=/, no Domain. HTTP-loopback uses its existing separate cookie; no cross-mode or HTTPS legacy fallback. Existing HTTPS sessions must log in again. Forwarded headers cannot change cookie mode.

Idle expiry is fifteen minutes after successful cookie authentication/required CSRF validation; fixed absolute expiry remains eight hours. Authenticated automated requests count as activity, not human presence. Bearer authentication remains unchanged. Idle capacity cleanup and post-policy locked checks prevent expiry/logout/cancellation from being undone; older lookups preserve newer activity. HSTSIncludeSubDomains/serve --hsts-include-subdomains are defaultfalse/HTTPS-only; operator owns descendant-host TLS suitability.

Backend engineer owned only auth.go/server.go/cmdmain.go and two pure-test files. Root owns integration/docs/evidence; independent appsec reviewer accepted final source/tests. [Before hashes](before-source.json), exact source .txt snapshots and [current hashes](source-after.json) bind changes on the dirty tree. Historical predecessor runtime is not proof of these changes.

## Verification

- Focused TestSessionHardening races pass both packages: recorder cookie/HSTS/logout/cross-mode, fake-clock expiry/capacity/CSRF, channel-controlled overlapping lookup/touch/logout/cancel. Existing pure auth/policy race tests also pass.
- Compatible old-API overlay fails intended cookie-prefix/legacy-cookie/idle-boundary assertions on exact before source, then passes with current production source under race. Meaningful contract regressions, not demonstrated external exploits. Overlay JSON uses workstation paths; portable reproduction remaps archived .txt files to checkout paths.
- Initial author setup lacked JSON Content-Type and placed flag declaration in wrong function; corrected before acceptance. Cache sandbox failures are preserved; authorized cache-access reruns passed. No listener/DB/browser started by pure tests.
- make check (format/vet/modules) and go build ./... pass. [Independent review](independent-review.md).

## Earlier 512MiB analysis attempt — historical failure

New lower-heap attempt: Go1.26.12/installedchecker, GOGC10/192MiBsoftheap/oneGo thread/180s deadline/512MiB observed process-tree stop. Stopped at4.601s/565936128bytes(539.7MiB), scannerexit-15/gate2. [Execution](scans/execution.json): **incomplete, not clean**. Official vulnerability DB reads only, no installs/services/customer uploads. This attempt was incomplete; the subsequent owner-approved1GiB run below completed successfully.

## Remaining acceptance

Fresh approved TLS/PG/browser and broader race checks now passed against these hashes; all owned fixtures were removed, so no standing startup approval remains. Registry now45partial/134needsassessment/73excluded/1deferredMFAgap/0passes; original mapping snapshots preserved here. Operator-conditional HSTS and pure cookie/idle evidence are not full ASVS fulfillment. Independent custody and final-candidate/security acceptance stay open; native source analysis is complete for the recorded invocation. No commit/push/certification.

The independent reviewer accepted that additional TLS test delta, preserving existing CA/hostname/protocol/Host/CSRF/logout checks. It tests wire headers via Go TLS client, not browser prefix/HSTS enforcement. Its approved runtime run passed; the fixture is removed.

## Final verification continuation

Owner approved freshPG/runtime and separate1GiB/one-thread/180s sourceanalysis. [New runtime](runtime/README.md) passed761race/46focusedtests plus5browserlanes,cleanupverified. [NativefullsourceSSA](ssa-1g/execution.json) completed6.674s/888.8MiB,scanner0/gate0/0affectedfindings,DBrevision2026-12-16T21:59:06Z. This supersedes the prior512MiB blocker for the recorded nativeinvocation only; earlierfailure preserved. Source/binaryidentities unchanged through tests; all4newnativeexecutables also passedsymbolvulnerabilitychecks [here](binary-scans/execution.json). These are security-verification artifacts, not rebuilt/frozenmultiplatformPhase7candidates. MFA remains owner-deferred, registryassessments/independentcustody/finalrelease remainopen. No commit/push.
