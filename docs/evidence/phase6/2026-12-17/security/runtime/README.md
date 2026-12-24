# Phase6.5 — approved web/container verification

December17,2026. **Available local runtime/security checks passed; full security/release acceptance remains open.** Owner approved one cachedPG18 fixture1CPU/768MiB, isolated named volume/randomlocalhost, temporary HTTP/TLS/browser processes and cleanup. No downloads, cloud, existingDB access, deliberate crash/load, global setting changes, commit or push. Go ran with GOMAXPROCS1 and offline dependencies. [Initial review/fix evidence](../README.md), [contract](../../../../../PHASE6_SECURITY_CONTRACT.md), [actual environment](environment.json), [source identities](source-hashes.json).

## Results

| Lane | Observed result | Evidence |
| --- | --- | --- |
| RealPG/HTTP/TLS scoped serial race |21packages,1126test/subtest passes,18skips,0failures; no excluded-pattern test executed |[Result](race-result.json),[selectors](test-selection.json) |
| Focused configuration/TLS/readiness |44test/subtest passes,0skips/failures |[Result](tls-readiness-result.json) |
| Chrome native acceptance |Browser and Go pass;196 recorded assertions; actual file downloads followed by source-built run/report offline verification |[Browser](browser-acceptance/acceptance-browser.json),[Go/coordinator](browser-acceptance/result.json) |
| Chrome financial workflow |Final browser and Go pass; uploads/exactpaise/digest/ambiguousretry/run/proposal/distinctreviewer/approval/auditor/logout;201review responses and2nativeform submissions |[Final](browser-financial-final/financial-browser.json),[probes](browser-financial-final/financial-probes.json) |
| Chrome extended reports |Browser/Go pass; modephase55 confirms week/30day/year registration, ticks/issue-due/replay/amendments/livepolicychange/exportgrants |[Browser](browser-reports/report-browser.json) |
| Embedded layout |Browser/Go pass; viewport/table-scroll geometry |[Browser](browser-layout/layout-browser.json) |
| Safari27.3 console |17recorded checks and Go pass, role/export/session/publicsecurity coverage |[Result and limitations](browser-safari/result.json) |

[Consolidated final browser results](final-browser-results.json) preserve actual versions and individual outcomes. Chrome version differs across recorded lanes; no installation/update was performed by this task and no cause is inferred. [Representative PNG inspection](visual-inspection.md) is separate from measurements/backend assertions. No complete accessibility audit, human screen reader, physical mobile device, all-platform compatibility or OS Save-dialog result is claimed. Safari native select remains explicitly unverified. Report driver uses scripted selectOption/textdates/Blob interception; the acceptance lane supplies native keyboard/date/select and realdownload checks. Layout forces panel visibility and long synthetic labels; it is geometry evidence, not an authenticated user journey.

## Initial financial failure and tooling protection

The [first financial attempt](browser-financial/result.json) failed waiting for proposal readback. Its DOM showed no review and its original driver did not preserve collected responses/input state on failure. Source review suggested missed input/submission but did not establish cause. An [observation-only repeat](browser-financial-diagnostic/result.json) passed without application changes. The first timeout remains unexplained; do not rewrite it as a product failure that was fixed.

Root hardened only scripts/verify_financial_ui_browser.mjs: native mouse hit-testing/inviewport, input focus/select-all/exact-value and native submit assertions, plus collected observations on either outcome even when optional CDP capture fails. No DOM click/submit bypass or credential-value logging. [Guarded run](browser-financial-guarded/result.json) and final run pass. Independent test-engineer review accepted the correction; [review](independent-runtime-review.md). BUG060 records the confirmed lost-diagnostics defect, not an invented root cause for the initial timeout.

[Deterministic diagnostic-capture check](diagnostic-capture-check.mjs) exercises the actual capture block with unavailable CDP; committed driver fails because financial-probes.json is absent ([before](diagnostic-capture-before.txt)), current driver preserves collected arrays and passes ([after](diagnostic-capture-check.txt)). The check is a reproducible evidence artifact, not an added routine CI gate. Existing browser workflow permanently asserts input/native submission and durable readback. All attempts are retained; no production source changed after BUG059 verification.

## Exclusions and limits

The broad selector explicitly excludes Recovery|Process|Restart|Crash|Kill|Deployment|Backup|Restore|PITR. It also excludes harmless pure tests with those words;44focused safe TLS/config/readiness cases were run separately. [Exact selection](test-selection.json) and [18ordinary skips](race-result.json) remain explicit. Five corresponding browser tests were later run by their named coordinators; other standalone browser variants were not independently rerun, although consolidated journeys overlap their behavior. Helpers are not standalone features; optionalfixturegeneration/calibration remains skipped in ordinary race invocation. No fresh recovery/backup/load proof follows.

This is one PostgreSQLcontainer with Go test/API/server processes on the Mac and local synthetic custody. No full API/signer/vault production image stack, systemd deployment, deployed read-only mounts/UID separation, browser-over-productionHTTPS, fresh PostgreSQLverify-fullTLS fixture or independently administered AWS boundary was verified. Local TLS probe/config/readiness tests do not establish those deployment guarantees.

Module integrity verified previously. Initial PATH-only scanner discovery was incomplete: [follow-up](../supply-chain/README.md) found existinggovulncheck, ran bounded scans and reports sixGo1.27.4stdlibadvisories; patchedrebuild/retest remainsOPEN. No ASVSLevel2/fullcatalog compliance or certification. Full6.4b performance, independent custody/recovery, supply-chain vulnerability scanning, deployment and candidate-level R1–R6/release gates remain open. The initial intermittent financial timeout remains a disclosed test-reliability limitation despite subsequent passes.

## Cleanup

[Fixture health](fixture-health.json): no OOM/restarts observed before cleanup. [Cleanup](cleanup.json): ownedcontainer+namedvolume+temporaryDSN removed; exact9container/9volume preexisting inventory restored. [Browser process check](browser-process-cleanup.json):0remaining task-profile process matches; personal browsers were not terminated. Chrome profiles/temporary marker files removed by their coordinators; Safari automation session closed without global preference changes. Normal preexisting Go cache retained; earlier reviewer cache preserved because prior ownership was uncertain. Runtime artifacts were checked against the actual fixture password before DSN deletion; no match found. No customer material or AWS operations involved.
