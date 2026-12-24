# Security continuation — December 23, 2026

**Implemented; runtime acceptance pending.** Owner superseded MFA deferral and requested remaining security work. AWS remains blocked or owner-administered; independent custody is not established. No current service-startup approval exists. Nothing was committed, pushed, deployed or provisioned.

## Delivered scope

- [MFA contract](../../../../PHASE6_MFA_CONTRACT.md), [operator procedure](../../../../MFA_OPERATIONS.md): established cached go-webauthn v0.17.4, required user verification, protected live-policy marker and matching startup flags, separate operator-verified enrollment/recovery, PostgreSQL operational schema009, encrypted public-credential state under a distinct external key, central human bearer denial and durable session binding checks. Reference mode remains explicitly non-MFA; machine scopes and business history bytes are unchanged.
- Frontend passkey enrollment/login transport with no browser persistence of secrets, explicit ceremony CSRF, cancellation/error handling and separate authenticated login after enrollment. `/mfa.mjs` is included in the explicit embedded asset list.
- All134 previously pending ASVS source/applicability assessments recorded by two bounded independent agents and integrated by root. The253 exact IDs/levels remain unchanged. Current registry:128partial_evidence,30gap,81excluded,13blocked_operator,1blocked_runtime,0passed. [Registry](../../2026-12-22/security/asvs-mapping.md). This is neither ASVS compliance nor completion of the30 remaining gaps; applicability and evidence must be reviewed again against the final enabled profile.

## Ownership and independent review

Root used `review-fix-verify`, integrated HTTP/auth/policy/config/dependencies/assets, reviewed scope and recorded evidence. Adapter worker authored the library integration and operator CLI; storage worker authored schema/store; frontend worker authored browser transport. Separate ASVS frontend/backend agents assessed registry subsets and performed bounded source reviews. All agents shared project tools; roles were task boundaries, not enforced sandboxes. No specific model/reasoning setting is inferred.

Independent storage review found3medium issues (cross-schema privilege misgrants, pre-lock expiry clock, failed-begin throttling); author fixed them and reviewer accepted their source resolution. The expiry regression was strengthened to observe actual blocked SQL before setting expiry. Independent HTTP/frontend review found no central human bearer bypass in inspected route families; one low CSRF-header precedence defect was fixed and regression-confirmed against old behavior. CLI review found a medium partial-enable diagnostic gap; author added explicit uncertainty/same-realm retry guidance, with real policy-write cancellation injection and independent source re-review. BUG076–080 record scenarios and remaining runtime limits.

## Observed checks

Use the project-local Go1.26.12 darwin/arm64, `GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off`, `GOMAXPROCS=1`, writable temporary Go cache. No new toolchain or dependency downloads were completed. Dependencies came from the pre-existing module cache; existing pinned versions were preserved.

| Check | Observed outcome |
| --- | --- |
| Focused HTTP auth/MFA/session race checks | PASS: `go test -race -count=1 ./internal/httpapi -run 'TestMFA\|TestSessionHardening\|TestLivePolicySessionBinding'`. Recorder-only transport tests, not real HTTP listeners or WebAuthn-positive proof. |
| Adapter/store/migration pure race packages | PASS; [raw JSON events](pure-core-tests.jsonl). Opt-in PostgreSQL tests skipped, not accepted. Migration assertions are structural, not an actual populated8→9 upgrade. |
| Final operator CLI pure race checks | PASS; [raw JSON events](pure-cli-final-tests.jsonl). Covers marker preservation, scoped flags, private output, identity acknowledgement and injected partial-enable failure/retry. DB initializer is stubbed in fault injection. |
| Frontend tests |57pass/0fail/0skip using the reviewed Makefile selector. The new CSRF regression also fails against the prior unguarded behavior. No real browser or authenticator exercised. |
| `make check` | PASS: package-scoped formatting, `go vet ./...`, `go mod verify` (all modules verified). |
| `go build ./...` | PASS on local Go1.26.12. Compilation is not deployment evidence. |
| Full repository race suite | NOT RUN: fresh service/fixture approval required. Earlier broad package attempts encountered sandbox loopback bind refusal; preserve as blocked attempts, not code failures or runtime passes. No listener was successfully started. |
| Offline `go mod tidy -diff` | BLOCKED by uncached upstream dependency-test modules/cache lock permission; no downloads completed or tidy changes applied. Direct WebAuthn dependency is declared explicitly; build/vet/module verification pass. |

Final static continuation after the CLI diagnostic fix: `make check`, `go build ./...`, `make finish-check` and `git diff --check` PASS. The253 IDs/levels were compared against the before snapshot; all focused new document links resolve. [Source identity](source-sha256.json) binds implementation/check inputs. Earlier December22 scanner/runtime results remain historical and do not establish final MFA-source acceptance.

## Next approved-fixture acceptance

Request one cached PostgreSQL18 container,1CPU/768MiB, its own temporary volume and random127.0.0.1port, plus temporary localhost HTTP/TLS and installed Chrome/browser processes. Only synthetic data and owned fixtures; no image/tool downloads, AWS operations, existing databases, global settings, load/crash tests or production enrollment. Keep the fanless-Mac workload within its current short-run bound; clean up owned resources only and compare inventory.

Acceptance must exercise populated8→9 preservation, admin/runtime privilege fencing (direct/inherited/SET ROLE), invalid-grant throttling, lock-wait expiry, one-use/concurrent finish and recovery/epoch invalidation, correct/wrong realm/key startup, full required-UV enrollment/login and presence-only rejection, real cookies/CSRF/origin handling, central bearer denial, unchanged machine/finance permissions and selected existing integration regressions. Chrome virtual-authenticator evidence is distinct from real physical authenticator or Safari MFA support. Runtime source scans and final-candidate/platform acceptance remain separate mandatory work.

Independent custody, MFA identity-verification operations, key/backup restoration security state and all assessed ASVS gaps remain open. A second owner-controlled account does not establish independent administration.


## Later runtime continuation

[Bounded real PostgreSQL/virtual-Chrome verification](mfa-runtime/README.md) is now complete afterBUG081/082fixes. The implementation-stage statements above retain their original boundary; final runtime source identity and failures are in the continuation. All owned fixtures removed; no blanket ASVS/release acceptance.
