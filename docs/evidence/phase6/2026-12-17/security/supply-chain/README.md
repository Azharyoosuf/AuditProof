# Phase6.5 — vulnerability scanning and open toolchain patch gate

**December18 update:** the six reported findings are resolved for the rebuilt Go1.26.12 candidates; [final verification](../../../2026-12-18/toolchain-fix/README.md). The material below preserves the original December17 findings and pending plan.

December17,2026. **Known toolchain advisories found; remediation/rebuild/retest pending. No clean security/release claim.** Owner requested remaining6.5security work. The previously PATH-only availability check did not establish that govulncheck was absent: an existing binary was found at [USER_HOME]/go/bin/govulncheck, builtwithGo1.27.4, modulegolang.org/x/vulnv1.10.0. [Discovery/provenance](scanner-discovery.json). No software installed/downloaded, toolchain/configuration changed, service started, cloud/customer data accessed, commit or push. Official vulnerability/release metadata fetched read-only; source analysis stayed local.

## Observed scans

[Summary](scan-summary.json), [first execution/stop](execution.json), [targeted execution](targeted-execution.json), [platform/test execution](platform-execution.json). Scanner official DB https://vuln.go.dev reports lastmodified2026-12-16T21:59:06Z. ActualselectedGo1.27.4; GOMAXPROCS1/GOPROXYoff/GOSUMDBoff/GOTOOLCHAINlocal/GoMEMLIMIT384MiB. Existing Go telemetry mode local, no configuration change; no customer source uploaded.

| Scan | Outcome | Interpretation |
| --- | --- | --- |
| Initialmodule command with ./... |Exit2, unsupportedpatterns |Preserved interface mistake; no scan result |
| Corrected module-only scan |Exit0, root+stdlibSBOM only |Sixstdlibadvisories; not full thirdparty coverage |
| Whole-project native symbol scan |Stoppedafter512MiBRSS threshold crossed; observed574.3MiB |Incomplete, not clean; reactive sampling is not a hard memory cap |
| Darwinarm64 productionpackage ./... |Completed,exit0,peak21.7MiB |26SBOMentries=root+stdlib+24selectedthirdpartymodules; sixunique stdlibadvisories |
| Linuxamd64 package ./... /CGOoff |Completed,exit0,peak21.8MiB |Same sixstdlibadvisories; targetplatform static scan, not Linux runtime execution |
| Darwin package ./... includingtests |Completed,exit0,peak22.5MiB |Same sixstdlibadvisories within selected test/package coverage |
| Targeted core/finance/reports symbol scan |Completed,exit0,peak381.0MiB |Static callpaths to affected JSONfunctions; not whole-application symbol coverage |

**JSONexit0 is successful scanner execution, not absence of findings.** No thirdparty advisory finding was reported for the24selectedmodules in completed package scans; this is not a claim of every possible dependency/platform/tag or future vulnerability coverage. FullSSA reachability remains unverified outside the completed subset. Official [Go vulnerability management guidance](https://go.dev/doc/security/vuln/) describes the role of call-path analysis; package exposure and symbol reachability are recorded separately.

## Advisory findings

| ID | Upstream area | Current conclusion |
| --- | --- | --- |
| GO-2026-7037 |Media-type parsing allocation in HTTP/multipart helpers |Reported package exposure |
| GO-2026-7038 |JSON decoding error memory consumption |Reported static function callpaths into internal/finance.Decode and related code |
| GO-2026-7039 |Multipart Content-Disposition retention |Reported package exposure |
| GO-2026-7049 |HTTPS-proxy HTTP2 pooling |Reported package exposure |
| GO-2026-7051 |HTTP IDNA processing CPU |Reported package exposure |
| GO-2026-7052 |Reverse-proxy trailer CPU |Reported package exposure |

Actualraw OSV/findings are retained in JSONstreams. These are upstream version/exposure findings, not six reproduced application exploits; no numeric severity invented. Request-size/time/origin controls do not replace the upstream patch. Root did not attempt resource-exhaustion exploits on the fanless Mac. [Primary JSON7037](GO-2026-7037.json), [primary JSON7038](GO-2026-7038.json) were also retrieved directly from official https://vuln.go.dev/ID/ endpoints.

## Concrete remediation awaiting approval

[Official fixed-release metadata](official-fixed-release-metadata.json) from https://go.dev/dl/?mode=json&include=all confirms stableGo1.26.12 andGo1.27.5 with archivechecksums. Advisoryranges list1.26.12 as fixed for applicable1.26issues, and1.27.5 for1.27issues; GO7038 starts in1.27. Proposed1.26.12 aligns with declared project1.26baseline; compatibility must still be tested. This is a securitymaintenancepatch proposal, not an automatic major upgrade. Alternative currentbranchpatch1.27.5 remains an owner choice.

[Exact remediation plan](remediation-plan.json): download official Darwinarm64 archive64828905bytes (~61.8MiB), verify SHA2568b4ad658d0e26c675a8ea1577dd19720e0abaa71d1b74745fb780e271889674d before safe extraction into ignored .local/toolchains/go1.26.12, preserveglobalGo1.27.4/PATH/config and remove owned archive/staging. Staged private installer requires --approved and has not been executed with it. Independent reviewer found no intended global mutation; actual installation/rebuild verification pending.

After approval: rebuild candidate with exactpatchedtoolchain, recordbinarymetadata, repeat bounded package/platform/test scans and integrity/compatibility/build checks; inspectCI/Docker/release recipes to avoid returning to affected builds. ExistingGo1.27.4 binaries are not fixed by source or documentation edits. Test currentfunctional/hash/vector compatibility rather than assuming crosscompiler output compatibility. FreshPG18/localHTTP-TLS/browser fixture requires separate bounded startup approval; previous fixture removed. No project Go module/dependency/build pin changed yet.

## Deterministic report gate

[scripts/check_govulncheck_report.py](../../../../../../scripts/check_govulncheck_report.py) requires actualscanner exit, sourcepackage/symbol config, officialDBidentity and nonempty matchingSBOM; rejects malformed/truncated/duplicateJSON/metadata and nonzero scannerexit. Any reportedadvisory failsgate3 evenif scannerJSONexit0. A trustedcaller must pair realstatus/report: JSON alone cannot authenticate DB, prove complete platformcoverage or attest successful producer execution. No claim of signed reports/freshness certification.

Seven unittestmethods cover exit0withfindings, syntheticclean, failedscannervalidprefix, invalidtruncated/missingmetadata, malformedfindings, deduplication and requiredexitargument. Make tooling-test includes them. ActualDarwinpackage report is correctly blocked by gate3 with six uniqueadvisories. Independent reviewer inspected code/Makefile/installer and separately ran allseven tests successfully. [Assessment](independent-assessment.md). These guards are new release-tooling protection; upstream advisories remain OPEN untilpatchedrebuild/retest.

## Deployment and remaining security gates

Read-only OrbStack machine inventory returned[]; no Linux guest started ormodified. Previous LinuxLXC/systemd evidence remains historical, including unexecuted strengthened signer-existence/clean-exit assertions. Required deployment proof still includes actualUID/NNP/capability/mount enforcement, signer masking/auth-trust write denial, restrictedDBidentity, healthyretainedHTTPS/readiness+verifiedDBtransport and trust/custodyfailclosed cases. Fresh Linux/service fixtures and any in-guest software setup need separate authorization. Sameoperator/sameaccount proof does not establish independentAWS administration. Full6.4b/recovery/release gates remain open. The earlier financial-browser timeout is still unexplained despite guarded passes.
