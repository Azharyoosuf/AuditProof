# Phase3.4 — durable publication and retained API integration

Started2026-12-03; resumed/completed2026-12-04 (Asia/Kolkata). **Implementation passes the bounded [publication contract](../../../../PHASE3_PUBLICATION_CONTRACT.md); independent custody, broader3.5 recovery and release acceptance remain open.** Base6e08b559e4ad9857554a11f53845401287b8b191 plus the recorded working tree; no assistant commit/push/hostedCI/deployment.

## Implemented behavior

- Schema4 adds a dedicated publisher role, tenant-wide database-clock leases/fences, bounded Release, immutable completion metadata, exact next-task/hash/context checks and atomic/idempotent pending accounting. API/reader startup rejects direct publisher-function EXECUTE as well as bad role membership/original/session masking. Fresh and populated registered schema3→4 upgrades pass without rewriting001–003/history.
- Worker consumes the separate public signer journal's frozen previous-state/policy result; it has no signing-key option. It verifies history/signatures/transition, retains and separately reads back canonical artifacts, promotes protected accepted-state CAS, then completes SQL under the current fence. No cloud I/O occurs inside completion transactions. Historical frozen results never acquire a new timestamp; API live freshness remains mandatory.
- Protected filesystem journal stores public accepted manifests outside PostgreSQL using no-clobber/fsync/CAS. It is not an alternative queue, WORM or host-admin-resistant authority. The protected current pointer remains trusted; genesis-file presence is not ancestry/latest proof. Process observation floors commit only after the caller verifies policy/history and do not survive unprotected restart rollback.
- Crash between CAS and SQL acknowledgment reconciles original frozen bytes/version refs. Explicit IdleRecovery handles idle-CAS→SQLrollback→newappend: acknowledge only the idle state/cycle, preserve pending admission and process the event next. Failed/pending passes release only their own generation; true crashes rely on expiry.
- API `serve --retained-config` adopts this path for append/status/export and never falls back to legacy on trust failure. Tenant/auth/CSRF boundaries remain. Status/dashboard distinguish retained-version verification from independently administered custody (false). Legacy mode remains explicitly labelled; old Compose is a reference, not a schema4/retained installer.
- New publisher CLI supports bootstrap/run-once/run with explicit retained-write confirmation and owner-configured absolute retention. New offline verify-retained requires separately trusted keyring SHA/tenant/minimum. Shared8MiB encoded export/verification bound avoids generating files our verifiers cannot accept; intake cannot commit a new head beyond the10000event/16MiB signing snapshot bound. No silent truncation or accepted-history purge.

## Actual authorship and review

| Contributor | Actual scope |
| --- | --- |
| Root orchestrator | Design/acceptance contract; manifest/journal/provider/custody/config; worker integration/release/idle fix; HTTP/API/CLI integration; encoded/admission bounds; unit tests, dashboard wording, operations/evidence, full checks and fixture management |
| finance_persistence | Migration004/registry, queue API/role guards and realPG tests; Release, IdleRecovery and direct-EXEC startup-hardening revisions |
| finance_manifest_models | Initial worker/tests, independent retained HTTP tests, realPG cross-component integration test |
| finance_security_design_review | Read-only iterative design/code review; identified recovery/capability/floor/export issues; no reviewer runtime/cloud execution |
| phase34_final_review | Resumed final read-only source review; no confirmed blocker in reviewed paths; no test/DB/cloud execution |

Agent names are session identifiers, not enforced OS sandboxes. Internal independent code review is not external security certification. No model/effort/token/time savings were inferred. No new skill/plugin/MCP/global installation or dependency version upgrade. Root applied integrity-review/PostgreSQL skills; current user instructions govern authority.

## Observed verification

[Final exact commands/results](checks.json), [environment](environment.json). All10final commands exit0:

| Check | Evidence / scope |
| --- | --- |
| go vet ./... | [Output](vet.txt) |
| go test -p1 -race -count=1 -v ./... | [Output](race-postgres.txt), real isolatedPG18.6 and authorized temporary loopback TLS fixtures. Only3standalone child helpers [skip](skips.json); their parent process tests run. No DB parent skip |
| go build ./... / go mod verify | [Build](build.txt), [modules](modules.txt) |
| Node dashboard helpers | [7tests](frontend.txt), including retained status and honest custody wording |
| Stop-hook / infrastructure safeguards | [10hook tests](hook.txt), [7offline template tests](template.txt), [finish](finish.txt) |
| Runnable local binaries | [Make targets](binaries.txt), [publisher help](publisher-help.txt); built API/signer/vault/publisher binaries, not uploaded/images deployed |
| Actual offline verifier executable | [Historical literal genesis accepted, higher independent minimum rejected](offline-cli.json); no network/retention/latest claim from this smoke |

RealPG coverage includes role/function/direct-write/masking negatives, schema3 upgrade, two workers/processes competing for one lineage, expiry/takeover/renew/release, canceled lock waits, callback failure, exact completion replay/accounting and idle/event ordering. The cross-component test uses real app/reader/publisher roles, PostgreSQL, signer public journal, protected accepted journal, worker and HTTP handlers: first append→pending→retained export; pointer ahead after injected SQL rollback→same-byte/no-upload reconciliation; idle rollback→new HTTP event→idle-only reconciliation→event publication. Final events3/completion records5 in that test, not a throughput benchmark.

**Integration custody transport is a test-only fake.** The actual AWS SDK has its separate existing TLS protocol suite, and earlier3.3 same-account AWS tests remain their own evidence. No new AWS resources/objects/retention changes, successful publisher-executable/AWS composition or deployed API/key-mount/browser proof is claimed here. The publisher binary was built/CLI rejection/help tested; positive composition was tested through the actual worker with synthetic custody. FullR1–R6/financial/load/restore/appsec/release gates are not closed by these passes.

## Failures, provenance and resource cleanup

[Earlier failures/corrections](earlier-failures.txt) retain reported SQL ambiguity, scoped test/UTC/path issues, sandbox network denial, review-found idle race/misgrant/export/floor problems and Dec4 fixture/cache replacement. Where original stdout was not saved it is explicitly a summary, not a fabricated raw log. [First full passing gate](attempt1/checks.json) remains separate; final run followed the dashboard status change.

[Source hashes](source-hashes.json), [binary hashes](binary-hashes.json), [43preserved original sources](preserved-sources.json). Root cryptography, receipt/trust/signer formats, migrations001–003 and go.mod/go.sum match the3.3 snapshot. New004 checksum/working-tree source is identified; historical snapshots are not rewritten. Only synthetic test signing material was used; no owner/customer signing keys or audit records. Public logs exclude actual passwords, account/profile credentials and customer data.

The owner separately approved one disposable cached PostgreSQL18 fixture and temporary localhost HTTP/TLS tests. On Dec4 resume the previous temporary container/cache were absent; the user explicitly requested starting a container. One fresh fixture used tmpfs/random localhost port/768MiB/2CPU limits; all9preexisting stopped containers were left intact. [Final cleanup](fixture-cleanup.json) removed only the labelled fixture and verified absence/preservation. No PostgreSQL service remains running from this increment. Temporary TLS servers close with tests. Ignored project-local build caches remain for reuse, with no global installation. Older approved AWS fixture/resources remain governed by their own inventory/expiry; this task did not change them.

## Remaining gates

[Operating instructions](../../../../PUBLICATION_OPERATIONS.md) specify pins, credentials, bounded replay, supervision, filesystem ownership and deployment limits. Same-account multi-role development remains the owner-approved method; [independent custody and unproven key-pin/retention-attribution/cold-start cases](../../../../DEFERRED_SECURITY_VALIDATION.md) stay pending until separately arranged/validated. No current-pointer host-admin rollback defense, source truth/capture completeness, restored database, online S3 retention from offline signatures or production availability is inferred. Phase3.5 integrated fault/recovery demonstrations and later customer deployment/security/performance/release gates remain next work.
