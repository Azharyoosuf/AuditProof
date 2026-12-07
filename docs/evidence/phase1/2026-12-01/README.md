# Phase 1 observed evidence — 2026-12-01

Base commit 6e08b559e4ad9857554a11f53845401287b8b191 plus the fingerprinted working tree. This is local baseline evidence, not hosted CI, external certification or release readiness. Root executed all checks; two existing agents supplied separate read-only inventories without running tests. Earlier historical failures remain in the validation/activity records.

| Artifact | Meaning |
| --- | --- |
| [Environment](environment.json) | Actual tools/platform, cached PostgreSQL version, authorization, isolated cache/data and cleanup facts. No credentials. |
| [Check results](results.json) | Nine executed build/static/race/helper checks with exit codes, commands, durations and explicit skips/warnings. Elapsed command time is not a performance benchmark. |
| [Go 1.27 build](build.txt), [vet](vet.txt), [race tests](race.txt) | Initial installed-toolchain baseline; integration test explicitly skips without DB URL. |
| [Go 1.26 build](go126-build.txt), [vet](go126-vet.txt), [race tests](go126-race.txt) | Cached target-series toolchain; CLI formatting already corrected; same initial DB skip. |
| [Make check](make-check.txt), [module verification](module-verify.txt) | Formatting/vet/module-hash checks. Stat-cache warning retained where emitted; commands exited zero. |
| [Frontend helpers](frontend.txt) | Six Node helper tests pass, not real browser coverage. |
| [Real database tests](postgres-integration.txt), [result/cleanup](database-result.json), [cached image](database-image.json) | Separately approved isolated PostgreSQL 18.6 fixture; existing five integration subtests pass, fixture removed and previous container IDs preserved. No image pull/install. |
| [Temporary module-cache inventory](module-cache-inventory.json) | Six dependencies copied from existing cache; no dependency download. |
| [Source manifest](source_manifest.json), [tested source patch](tested-source.patch) | SHA-256 current source/config inventory and semantic source difference from base commit; not a signed provenance attestation. |

Home/temp paths in logs are redacted. No secrets, customer events or DB credentials are included. Initial no-DB race passes and subsequent dedicated real-DB pass are separate results; do not erase the earlier skip or claim every test ran against PostgreSQL.

The integration suite's concurrent test uses goroutines and two connection pools in one process despite its name. It does not prove multi-process R3 acceptance. It exercises Append rather than AppendChecked. No durable publication/outbox, per-head protected vault, reports, browser/appsec/restore/soak/NFR results are claimed. Compilation now succeeds, but checked-append transactional guarantees require further DB tests.

Final documentation checks: 109 local Markdown links resolve; 55 current source/config fingerprints match; twelve agent TOMLs parse; final Go formatting passes; retained evidence contains no raw home-directory paths or PEM private-key markers. The path/marker check is a limited hygiene check, not a comprehensive secret/vulnerability scan. Follow-up agent review reported no blocking contradiction in the root-authored Phase 1 contract addendum, with authorship/independence caveats retained there.

Go 1.26.0 is a compatibility observation, not a recommendation to deploy an outdated patch. The final deployment toolchain/image maintenance patch must be selected and tested deliberately. Local Node 26 tests do not establish the CI Node 22 result. No new commit, push or remote workflow run occurred.

See [baseline handoff](../../../PHASE1_BASELINE.md), [contract decisions](../../../PHASE1_CONTRACT_DECISIONS.md), [validation](../../VALIDATION.md) and [measurement plan](../../../MEASUREMENT_PLAN.md).
