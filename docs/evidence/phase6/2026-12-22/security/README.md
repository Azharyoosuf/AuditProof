# Phase6.5 security verification continuation — December 22, 2026

Latest source/candidate result: [verified cookie/idle/HSTS hardening and completed native source analysis](hardening/README.md). The earlier observations below retain their original pre-hardening identities and analysis limits.

**Available local source/build/scanner/runtime verification passed; full security acceptance remains OPEN.** No application implementation changed or newly confirmed exploitable product defect was found in the scoped source reviews. Owner subsequently approved a fresh isolated runtime fixture; [HTTP/PG/TLS/Chrome/Safari checks passed](runtime/README.md), with all resources removed. This is not ASVSLevel2 compliance, external assessment or production certification.

## Actual verification

| Check | Observed outcome |
| --- | --- |
| Independent appsec and DB/deployment source reviews | No confirmed actionable defect in examined scope; selective review and documented assumptions remain. [Reports](independent-reviews.md). |
| Pure serial race packages | Root,finance,reports,receipts,truststate PASS with Go1.26.12/GOMAXPROCS1. [Quiet output](pure-race.txt) does not enumerate individual skips; opt-in fixtures/generators are not newly verified. |
| Reviewed make checks and frontend | Package-scoped formatting, full vet, module verification PASS;49Node tests pass,0fail/skip. [Output](check-frontend.txt). No browser launched. |
| Fresh native executable builds | API,signer,publisher,vault rebuilt locally with Go1.26.12/trimpath; compiler/platform/binary SHA256 recorded. [Identities](binary-identities.json). Not frozen Phase7 artifacts or runtime proof. |
| Package vulnerability scans | darwin/arm64 and linux/amd64 source package scans exit0 with existing fail-closed gate,0affected findings. |
| Binary symbol vulnerability scans | All4rebuilt darwin/arm64 executables scanned; actual scanner exit0,0affected finding messages, hash/SBOM/compiler metadata validated. Six synthetic validator rejection cases pass. |
| Limited secret surface inspection |2403current nonignored text files checked against three lexical patterns;0matches. No history scan, entropy analysis, credential-validity check or full privacy clearance. [Scope](secret-surface.json). |
| ASVS applicability registry |253unique L1/L2 IDs registered against pinned5.0.0catalog;41partial,134needsassessment,73provisionalexclusions,5gaps,0passes. Enumeration is complete; verification is not. [Mapping](asvs-mapping.md). |

Scans read the official Go vulnerability database using the installed checker; no source/customer data uploads, tools/dependency installs, cloud changes or services. DBrevision reported by every scan is **2026-12-16T21:59:06Z**; do not represent this as a newer advisory snapshot or independent freshness guarantee. Raw scanner OSV records may describe irrelevant advisories; zero affected `finding` messages is the scoped result. [Execution and resource bounds](scans/execution.json), [binary validation](scans/binary-validation.json). Observed process-tree RSS peaked below63MiB, no bound abort; one Go thread/384MiBsoft heap/512MiBstop/180s per scan. Installed checker reports scanner_versionv0.0.0; its actual SHA256 identifies the earlier pinned-source locally built tool. No scanner release-version metadata is invented.

**Binary symbol analysis is not full source SSA.** Whole-source call-graph analysis previously exceeded its memory bound and was not blindly repeated against unchanged application source. Package/all-four-binary coverage adds evidence without relabeling that missing source analysis. All dependency files remained unchanged during these checks; existing go.mod patch selection predates this task.

## Scope and remaining work

Root owns integration/checks/scans/evidence; appsec and QA reviewers own independent source judgments; researcher owns exact ASVS registry; evidence independently checked. HEAD05b3a89 plus existing dirty worktree; source-hashes.json records current nonignored text inputs before later evidence edits. Critical Go/SQL/frontend inputs remain unchanged. No commit/push/publication/license selection or changes to BUG-073. The subsequently approved runtime fixture was removed.

Profile gaps include two HTTPS cookie-prefix requirements, HSTS subdomain scope, MFA and idle-session expiry. They need acceptance/implementation/mitigation decisions, not automatic N/A or a clean-compliance claim. Full applicability review and actual behavior/deployment checks remain open. No cryptographic hardness research was conducted.

The approved runtime lane used [the prepared selection](proposed-runtime-selection.json): fresh cachedPG18 1CPU/768MiB/randomlocalhost/isolatedvolume, temporaryHTTP/TLS/installedbrowser processes, serialized race/security/API/role/TLS checks, no deliberatecrash/load/restore/deployment/cloud, owned-resourcecleanup. The selector explicitly excludes the new Shutdown tests and other failure suites. The selection remains a preserved planning artifact; actual commands/results are in runtime/coordinator.json. All7runtime lanes passed, including740race/45focusedtest passes and5browserlanes. Approval is consumed aftercleanup; no standing services. Existing historical results retain dates/candidates.

Independent custody/key/retention attribution and recovery remain owner/environment blocked. Whole-sourceSSA, final-candidate scans/runtime, ASVS applicability/profile decisions and broader external assessment remain separate open gates. Passing these available checks does not close mandatory missing gates.
