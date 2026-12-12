# Cross-component compatibility and interaction verification

2026-12-07. **The defined compatibility suite passes through implemented Phase4.1. No product integration defect was found in the tested flows.** This checkpoint precedes later financial functional/UAT work; it is not proof of every possible feature combination, deployment or future capability. [Scope/acceptance written before tests](PLAN.md).

## Tested combinations

| Interaction | Observed outcome / evidence |
| --- | --- |
| Named FilePolicy → machine HTTP ingestion → restrictedPG/events/work | Exact JSON numeric lexemes and server tenant/context retained; same-ID retry stable, policyrotation/revocation deny old access before replay; forged tenant input refused. One logical event/work item. |
| PG snapshot → actual signer CLI → immutable public result journal | Current-source-built signer reads restricted reader credentials. Frozen result/checkpoint/head/count/receipt matches exact accepted event snapshot; retries reuse canonical publicjournal bytes. |
| Frozen result → worker → synthetic durable custody/protectedCAS/SQLack | Injected pre-upload outage preserves old pointer/accounting/objects; recovery publishes same frozen result and verifies all retained bytes/digests/versionrefs. Count transitions1/1/0 →1/0/1; no duplicate decrement or conflicting evidence. |
| Named reviewer → retained status/export → actual offline CLI | Bundle events/accepted state equal stored prefix and retained references. Independently supplied fixture keyring+literal checkpoint2 floor accepted; same validbundle with higherfloor and actor-tamperedbundle rejected. |
| Idle signer renewal → worker → export/offline verification | No event/receipt change; checkpoint cycle advances to3, pending stays0, second completion and only2additional objects. Renewed export exactly matches accepted state; actual offline verifier accepts literalfloor3 and rejects old unchangedbundle at3. |
| Named authorization helper → internal financial DTO/store → generic integrity/publication | Two canonical sources, one literalrun, oneproposal bind server-resolvedprincipal/tenant to manifests/events/projections/dependencies/task hashes. Replays/source alias add no event. Four frozen synthetic signing/publication steps account exactly4events/0pending/4completions; export agrees, literalexpectedcycle5 accepted/floor6 rejected. This is test-orchestrated trusted internal service/storage, not a financial HTTP/matcher/approval workflow. |
| Existing browser writer → exact append/error/pagination/status | Fresh desktop Chrome uses embedded currentassets/API/realPG.101→102records, exact integer/decimalbytes stored, duplicate400/conflict409 shown, recent102 survivespagination/refresh, logout. [Browser+DB observations](dashboard-browser/browser.json), [Go oracle](dashboard-browser/browser-go.txt). |
| Named human/machine sessions → current UI/API scopes/live policy | Fresh Chrome preparer/reviewer/auditor/machine flow: machine login denied, role-specific buttons/server403, active role downgrade, revokedcookie401/login, no browserstorage; unchanged seedhistory. [Browser observations](access-browser/browser.json), [Go oracle](access-browser/browser-go.txt). |
| Existing foundation/adapters/regressions | Serialized fullrealPG/race runs cover migrations1–4/roles, mixedwriters, atomicity/retry/admission, manifests, trust/receipts/key lifecycle, leases/recovery, strictHTTP/auth and SDK localTLS behavior. These support component coverage; they are not additional end-to-end/provider/deployment proof. |

New tests: internal/integration/pipeline_interaction_test.go and finance_interaction_test.go. They contain explicit multi-component oracles, not wrappers around a passing status code. Actual CLI helpers build from current source into private temporary directories using the current Go toolchain by default; optional explicit binary overrides are disclosed by hash/log and were **not used** in the recorded pass. No stale repo/bin dependency or clean-CI prerequisite introduced.

## Repeatable entry point

After separately authorizing/starting a disposable PostgreSQL fixture and setting its private URL locally:

```sh
make compatibility-test
```

It refuses an unset AUDITPROOF_TEST_DATABASE_URL ([observed nonzero guard](missing-fixture-guard.json)), runs four named integration parents under race/p1, the vaultSDK localtests and frontend tests. Do not point it at customer/existing databases. Ordinary Go tests still skip realDB cases when no explicit fixture is provided; the Make guard prevents interpreting those skips as a compatibility pass. New tests are discovered by the existing fulltest CI target; no CI execution is claimed here.

Browser coordinators remain separate opt-in harnesses because they start local services/Chrome and need explicit authorization: [legacy driver/coordinator](dashboard-browser/coordinator.py), [named coordinator](access-browser/coordinator.py). They use private fixture inventory under ignored `.local/interaction`, capture browser observations and independently check PostgreSQL sideeffects. Go and browser exitcodes must both pass. Root captured and inspected [writer screenshot](../../../../PUBLIC_HISTORY_REDACTIONS.md#screenshots) and [revoked-session screenshot](../../../../PUBLIC_HISTORY_REDACTIONS.md#screenshots); screenshots are supporting viewed-state evidence, not a visual/accessibility certification.

## Final results, ownership and failed attempts

[Final commands/results](checks.json): `make compatibility-test`, gofmt, vet, full `go test -p 1 -race -count=1 -v ./...` with realPG, build/moduleverify,16Node/10hook/7template checks, finish/fourbinarybuilds/help all pass. [Compatibility log](compatibility.txt), [fullrace](race-postgres.txt), [skips](skips.json). Five standalone child helpers run through parenttests; both browserguards were explicitly exercised separately. Destructive DBrestart was not rerun. Runtime versions/source/base/localchanges/binaries are [fingerprinted](source-hashes.json), [environment](environment.json), [binary hashes](binary-hashes.json).

Root wrote plan/Make target/coordinators/lifecycle/finalgates/evidence; `interaction_pipeline` authored only pipeline test, `interaction_finance` only finance test. Fresh `interaction_review` reviewed source/oracles and savedresults read-only, ran no tests/services/edits and did not inspect screenshots. It found a floor-oracle/evidence precision issue; finance author replaced export-derived minimum with independently expected literal5 and assertion; root requested post-idle APIexport/CLI roundtrip and finalreview accepted both deltas. No unresolved scoped blocker; [review](independent-review.txt). Model/effort/token/cost savings not claimed; review-fix-verify and existing project verification guidance used, no plugins/global skills installed.

[Attempts](attempts.txt): pipeline firstsandboxconnection failed beforeDBsetup; second fixture policy directory permission guard correctly refused; author used explicit0700childdirectory and focusedpass. Finance focusedpass precedes literal-floor refinement; pipeline focusedpass precedes post-idle extension; **final root compatibility and fullsuite results apply to the revised sources**, not those earlier hashes. Raw focusedlogs and failures retained alongside this report. No production edits/fixes or new productbug were fabricated; existing regression record remains valid.

## Custody and remaining coverage

Owner approved one cachedPG18fixture with isolated temporary data/randomlocalhostport, temporary localHTTP/TLS/browser processes/retests and removal. No downloads/global installs/AWSoperations/existingDB changes/commit/push. Only owned labelled container/tmpfs removed, all9priorcontainers preserved; [cleanup](fixture-cleanup.json). Browser profiles/listeners/subprocesses and testDBroles cleaned up. Private fixture credentials were loaded into environment without printing or copying them to public evidence.

**Storage retention here is a durable local synthetic adapter**, with deterministic digest versionlabels, not realS3ObjectLock/WORM/independent custody. Existing SDKloopbacktests exercise request/protocol handling separately; no worker→liveS3 positive interoperability or publisher-executable deployment claim. Signer/CLI child processes run under the same testowner; no new OS-level private-key mount isolation proof. Local handler calls are distinguished from actual browser/socket flows; no productionTLS/proxy/image/mount compatibility or universalOS/browser/version claim.

Finance originals/literalresultrows test storage/commitment contracts, not parsing/reconciliation arithmetic/source truth. Named authorization helper is called by a trusted testservice closure; AcceptFinanceChecked itself does not authenticate HTTP callers.4.2+financial routes/UI, maker/checker approvals, scheduledfinancial reports and complete financial UAT remain unimplemented/unverified. In-flight FilePolicy edits are not atomic with database acceptance. Highload/soak, clean backuprestore, independentcustody/deferred3.3, fullR1–R6/FIN and production release acceptance remain open. Some paths are intentionally component-only; this finite matrix must not be promoted to “all features work under every combination.” Phase4.2 was not started.
