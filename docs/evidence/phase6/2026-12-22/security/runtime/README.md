# Phase6.5 approved runtime verification — December 22, 2026

**Executed bounded local lanes PASS.** Fullsecurity/release acceptance remains open for profile/SSA/custody/deployment gaps. Owner approved one cachedPostgreSQL18container1CPU/768MiB/randomlocalhost/isolatedvolume, temporaryHTTP/TLS/installedbrowsers and cleanup. No image/tool/dependency downloads, AWS, existingdatabases, crash/load/restore/deployment tests, host/globalsettingchanges, commit or publication.

## Actual results

| Lane | Result | Evidence |
| --- | --- | --- |
| Main serial race |16selectedpackages pass;740test/subtest pass events,16skip events;0failures and0excluded-pattern tests executed |[Parsed result](race-result.json), [raw](race.txt) |
| Focused configuration/HTTP-TLS/PG-TLS/readiness |45test/subtest passes,0skips/failures across2packages. Restricted PostgreSQL verify-full connection observed encrypted via pg_stat_ssl; wrongCA and hostname rejected with typed errors |[Result](tls-security-result.json), [raw](tls-security.txt) |
| Chrome acceptance |Browser+Go0/0;196checks,0failures/exceptions,4actual saved run/reportJSON/CSVdownloads plus offline verification |[Checks](browser-acceptance/acceptance-browser.json), [coordinator](browser-acceptance/result.json) |
| Chrome financial |Browser+Go0/0; native uploads, hostilefilename, exactfinancialvalues/retry/distinctreviewapproval/auditor/browserstorage assertions |[Checks](browser-financial/financial-browser.json), [coordinator](browser-financial/result.json) |
| Chrome reports |Browser+Go0/0;phase55controls, live reviewerdowngrade direct403/noUIdownload, schedules/ticks/replay/amendments/export |[Checks](browser-reports/report-browser.json), [coordinator](browser-reports/result.json) |
| Chrome layout |Browser+Go0/0; testedviewport/tablegeometry |[Measurements](browser-layout/layout-browser.json), [coordinator](browser-layout/result.json) |
| Safari |PASS/Safari27.3/macOS27.3; roles/export/session/public-security checks. Option-Tab used; native-select and Safari downloads unverified |[Result and limits](browser-safari/result.json) |

Fivepure race packages and49Node tests from earlier today are separately recorded in [parent evidence](../README.md); unchangedpurepackages were not redundantly rerun here. Name-excluded tests are additional unrun coverage, not included in16skips. Browser opt-ins were exercised through their named coordinators; other opted-out variants are not independently verified. Current selector explicitly excludesShutdown and failure/load suites. No fullR1–R6 run is claimed.

## Transport, identity and cleanup

PG18.6 fixture hasfsync/synchronous_commit/full_page_writes/ssl on. Synthetic IP127-onlyCA/certificate created with installedOpenSSL; SSL enabled by configuration reload, noDBrestart. **Ordinary test/browser traffic uses reference localhostHTTP and PGsslmode=disable.** Only focused TLS checks prove verified encrypted transport. No production ingress/proxy or browser-over-hardenedHTTPS claim.

Go1.26.12/offlinemodules/GOMAXPROCS1; currentdirtyworkingtree/sourcehashes unchanged. All7lanesexit0; elapsed247.399seconds. [Coordinator](coordinator.json) binds source/commands/times/observedprocesscleanup. Separate source/binary reviews/scans are not relabeled currentruntime events. MacOS27.3 observed; no cause connecting it to BUG073is established.

Fixturekey/container/volume removed, exact9container/9volume baseline preserved. Observed ownedprocess survivors empty perlane; no fixture-password match in public logs (no redaction needed). Inspection before removal reported running/notOOMKilled/notRestarting; a lifetime restart-count measurement was not captured. Personal Safari application processes were excluded from termination; the driver owns deletion of its automation session, not personalwindows. No global browser setting changed. Temporaryprofiles/marker directories cleaned by coordinators. [Independent review](independent-review.md), [two screenshot observations](visual-observations.md).

## Tooling correction and remaining gates

Prelaunch review found the new coordinator could strand separately sessioned descendants or skip fixture/key cleanup on interruption. Root added bounded coordinator-finally grace, observedPID/birthtracking, targeted cleanup and independent resource/key cleanup. Two syntheticguard cases exercise actual lane code with mocked processinventory/signals. This is BUG074verificationtooling protection, not a productsecurityfix or real process-kill fault experiment. Runtime completed normally; interruption/timeout cleanup was not deliberately fault-injected.

Local available6.5verification is complete within this envelope. FiveASVSprofilegaps/134assessments, fullsourceSSA, finalfrozencandidate/securityacceptance, independentlyadministeredcustody/key/retention/recovery and broaderexternalreview remainopen. BUG073Linux6.4afixture remainsopen and was excluded. No fullASVSLevel2compliance, externalsecuritycertification or wholePhase6closure.
