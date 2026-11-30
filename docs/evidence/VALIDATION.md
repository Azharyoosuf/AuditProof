# Validation register

Historical outputs are summarized from this conversation; not all raw logs were saved. Prior passes do not validate later changes. Agent reports are labeled separately.

| ID | Check | Result and scope |
| --- | --- | --- |
| V001 | Original extracted library, go test -race with coverage | Observed pass, 83.9% statements; Go 1.27.4, temporary GOPATH-mode copy. Original library only. |
| V002 | Original library go vet | Observed pass. |
| V003 | Independent Python v2 hash | Observed match against Go. Not an external cryptographic audit. |
| V004 | Independent roots sizes 0..129 and every leaf inclusion proof | Observed pass in temporary harness. |
| V005 | Original boundary reproductions | Observed signed-metadata/context, old-prefix, ID-only, epoch-month, advisory alias and SQL issues. Historical findings; regression code alone does not prove every integration fix. |
| V006 | End-of-audit original preservation | Eight input files byte-identical to pre-test copies before implementation began. |
| V007 | Frontend helper tests and syntax | Six helper tests/syntax check passed, subagent-reported; raw output not attached. No real browser QA. |
| V008 | Integrated go test -race -count=1 ./... | FAILED. CLI could not build: *ledger.Store lacks AppendChecked required by httpapi.Store. Root/web/ledger packages reported passes in the PostgreSQL 18.7 run; whole product did not pass. |
| V009 | Database subtest detail | Ledger package pass observed; no full saved subtest transcript. Source-level test names are not independent result records. Test DBs subsequently removed. |
| V010 | Role/config parsing | Observed Python tomllib pass for five role files/config and required role fields. Not fresh-client activation testing. |
| V011 | Skill metadata/discovery | Five frontmatters present; all five in current catalog. No certification that skill instructions are safe/executed. |
| V012 | Resource cleanup | Observed task containers/volumes and downloaded image tags removed; existing tags preserved. |
| V013 | Browser E2E/accessibility, full appsec authorization review, vulnerability scanning | NOT RUN / no established passing evidence. |
| V014 | Deployment, restore drill, Go 1.26 compatibility, hosted CI | NOT VERIFIED. A module version declaration does not prove compiler compatibility. |
| V015 | Core hardening tests | Agent-reported earlier GOPATH-mode race pass. No fresh run or durable raw log reviewed in this planning task. |
| V016 | .gitignore behavior | Observed 43 ignore/allow cases passed using real git check-ignore in a disposable temporary repo; all current project files remain eligible. No application test or project Git initialization. |

Current release verdict: not releasable on recorded evidence. Latest full build failed. Read-only inspection still finds HTTP references to AppendChecked without the corresponding Store method. No new tests/services were run for this documentation update.

Future runs should retain revision, command, tool/database versions, redacted output, exit code and skips. Keep small text logs or CI artifact links. Screenshots complement reproducible checks. Never publish credentials, private account details, absolute home paths or real audit payloads.
