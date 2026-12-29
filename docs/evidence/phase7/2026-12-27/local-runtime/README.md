# Phase 7.2 local runtime verification

December 27, 2026. **Local subsets pass; complete Phase7.2 remains open.** Owner approved one cached PostgreSQL18 fixture (1CPU/768MiB), private temporary volume/random localhost port, and temporary HTTP/TLS/browser processes. No downloads, AWS operations, deliberate crash tests, existing database access, global setting changes, commits or publication. OrbStack was initially stopped; the installed runtime was started for the authorized fixture. Its ordinary sandbox startup was blocked by log permissions; the authorized escalation succeeded. OrbStack itself was left running; owned test resources were removed.

## Source and execution

The [previous isolated source-export build/pre-database checks](../clean-reproduction/README.md) remain a separate subset. This attempt used current working-tree source with an existing warm build cache and fresh disposable databases. It is **not** a fresh-copy, MFA-enabled retained production installation. The [303-file runtime source map](runtime-source.json) and [retry result](retry.json) bind reviewed Go1.26.12 source, selected test binary hash, adapter hashes and source-built API hash; source remained unchanged. The scope map includes Go/SQL/module/web/script inputs, not every release input or private adapter. Adapter hashes are recorded separately.

The independently reviewed retry compiled a race-enabled integration binary once, then executed each selected workflow in a separate process. A private PATH adapter accepted only the exact two existing financial/report browser Go invocations and delegated those to that same binary, preserving marker behavior, test cases and assertions. Internal production-CLI builds still used the reviewed compiler. No application code or test assertions changed.

## Results

- Source-built API fresh migration/init, restricted runtime/MFA-administrator roles, synthetic human/machine identities and explicit operator MFA grant passed. PostgreSQL18.6 durability settings fsync, synchronous_commit and full_page_writes were on.
- MFA storage and migrations:48test/subtest passes across2packages,0failures/0skips.
- Literal finance acceptance (8cases), financial export/offline verifier, nonempty report recomputation/amendment, reference API TLS, financial browser and report browser each passed:13additional Go test/subtest passes,0failures/0skips. Total61selected Go cases passed; this is not the whole repository suite.
- Actual source-built reference API TLS1.2/1.3 acceptance, wrong CA/hostname and obsolete TLS rejection and normal process termination passed. This is separate from active-MFA/retained-production TLS verification.
- Installed Chrome159 financial workflow: native CSV upload/preview/acceptance, invalid input, exact paise, ambiguous retry, create reconciliation, proposal, distinct reviewer disposition/approval, read-only auditor and cleared sessions/storage passed. Report controls, period registration, issue-due/capture, amendment/history, pending export rejection, permission changes and synthetic published JSON/CSV downloads passed. Synthetic custody providers are test-only; no AWS retention is inferred. Browser result summaries: [finance](financial-browser.json), [reports](report-browser.json).
- Source-built local reference API plus virtual CTAP2 Chrome:33recorded MFA checks passed, including enrollment/login, human bearer denial, missing user-verification rejection, canceled login and empty browser storage. Separate operator recovery changed epoch2→3 and active credentials1→0; the existing session changed200→401, and old-credential login was401. [MFA result](mfa-browser.json).

The retry completed in71.13seconds; maximum sampled combined owned Go RSS was460.59MiB under the unchanged512MiB stop. This samples test/build Go processes, not whole-product/Chrome/PostgreSQL memory or a production capacity benchmark. API/Chrome persist between MFA steps; the stated lane sample does not measure their combined steady-state use.

Root inspected the desktop import/MFA and mobile reconciliation/report screenshots below. They support those captured states only; behavioral results come from browser/API/database assertions, not screenshots. This is not a complete accessibility or supported-browser certification.

[Desktop imports](imports-desktop.png), [mobile reconciliation](reconciliation-mobile.png), [mobile reports](reports-mobile.png), [authenticated MFA](mfa-authenticated.png).

## Preserved first attempt and cleanup

[Attempt1](attempt1.json) remains FAILED_OR_BLOCKED: combined Go RSS reached521.75MiB and the coordinator returned124. Its three financial test cases/package emitted pass results, but the resource stop prevents a successful-run claim. Fresh setup and48MFA/migration cases passed before that stop. The first fixture was removed before retry. This is a test orchestration resource limit, not evidence of a financial-calculation defect or production memory requirement.

For both attempts, label-checked owned container/volume removal, zero remaining owned/profile processes, removed Chrome profile and exact before/after inventory agreement passed. Nine pre-existing containers and nine volumes were preserved. Inventories are summarized with counts/digests to avoid publishing unrelated local project names. Generated API/test binaries, temporary fixture directories, private signing/encryption keys, tokens and enrollment/recovery session material were removed; sanitized results and local diagnostic evidence remain. Shared pre-existing compiler/module/build caches were preserved. No application source changed.

Preflight independent review caught cleanup-verdict/exception handling weaknesses in the temporary coordinator. Those were corrected before execution: explicit process/profile/container/volume checks, atomic state writes, bounded fallback and failure-preserving outcomes. The first resource stop motivated compilation/execution separation; no resource threshold or product assertion was relaxed.

Final independent read-only review found no material issue: public/raw attempt outcomes, adapter/source hashes,61case totals,33MFA records, preserved first failure and cleanup records agree. A fresh root Docker/process check also confirmed exact9/9baseline and zero owned API/test/profile processes. Structural finish/diff checks, JSON/totals/source hashes and current evidence links passed. This accepts only the stated local subset.

## Remaining acceptance

AWS S3 Object Lock/KMS access is still blocked/not established per owner. This run does not prove real retained publication, independently administered custody, or a single integrated MFA-enabled retained finance/report installation. The MFA reference API deliberately returned503 for an unavailable financial-import trust provider; successful finance/report fixtures used separate test custody. Physical authenticators/Safari, hardened production ingress, final frozen-candidate clean installation, internet bootstrap and broader security/recovery/load/platform gates remain open. Test-specific skips were zero; these unselected gates were **not run**, not passed.
