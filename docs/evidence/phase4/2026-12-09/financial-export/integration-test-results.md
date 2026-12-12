# Financial export test lane

2026-12-09. Assigned test author: phase44_integration. Owned only new
`internal/httpapi/financial_export_test.go` and
`internal/integration/financial_export_test.go`; no production changes.
Base revision: `93cfbb051fe1e1c54edcd88589c73876dff5b75f`, with the existing dirty
Phase4.1–4.3 tree and concurrently authored Phase4.4 implementation preserved.

Expected and observed: two accepted original CSVs, one run, proposal,
disposition and approval produce exactly six immutable events, 10000 paise due,
4000 applied, 6000 variance, one exception and one unresolved item. Export
preserves exact CRLF/LF originals and immutable run bytes; JSON is independently
verified and derived CSV has literal counts/totals and formula-safe reason text.
The source-built actual offline CLI accepts the approved artifact with explicit
trusted checkpoint cycle 7, rejects floor 8 and wrong tenant/run/key/policy or
tampered original, and runs with no inherited database credentials. Executable
final SHA256: `9bfbeff17f90bf72a73a1e80ee56bb4a5f6fca43b598d21f3f8e67dbce65fe26`.
Source-built signer SHA256: `ca8a59017451a20fa227dc2a1e107ad53a4e6657592c049f0df8b31b66abe4cb`.
Each final-run anchor invokes the real signer CLI with only its restricted reader
database URL in the child environment, then the real publication worker.

Selected pending run/review/approval return409; after signer/worker publication its new head
exports unapproved with the historical approval preserved. A second run's review
metadata is included and omission fails verification. Current auditor revocation
returns401 without financial data. Final immutable counts are nine events, zero
pending, nine publication tasks. Named reviewer/auditor and combined
preparer+reviewer export; pure preparer, machine finance:run and legacy reader
are denied. HTTP fake coverage separately checks malformed/unknown/duplicate
query, UUIDs, server tenant/retained count, unknown/pending/integrity/limit/private
errors, sanitized bodies, absent capability, and cookie GET without CSRF.

Executed commands (cached Go1.26.0, no downloads):

- `python3 .local/phase44/go_check.py test ./internal/httpapi -run TestFinancialExportHTTPBoundary -count=1`: PASS.
- `python3 .local/phase44/run_storage.py http-financial-race-final.log test -race ./internal/httpapi -run '^TestFinancialExportHTTPBoundary$' -count=1 -v`: PASS. This fake-only test does not connect to the provided DB environment variable.
- `python3 .local/phase44/run_storage.py integration-financial-third-local.log test ./internal/integration -run '^TestFinancialExportHTTPPostgresOfflineCLI$' -count=1 -v`: PASS on approved isolated real PostgreSQL via scoped localhost escalation. No tests skipped. Test-created database/roles cleaned by existing fixture helper; shared DB slot released to root.
- `python3 .local/phase44/run_storage.py integration-financial-actual-signer.log test ./internal/integration -run '^TestFinancialExportHTTPPostgresOfflineCLI$' -count=1 -v`: final PASS with actual signer CLI plus source-built offline CLI, strict parser fixes and CSV cohort-column fixes integrated. Explicit pending run/review/approval cases pass; CSV33-column scope/window/rule/currency/basis values asserted by header name.
- Project Go fmt applied to the assigned test files; no other file was reported changed by fmt.

Retained failed attempts: `integration-financial-first.log` is sandbox loopback
connection refusal. `integration-financial-first-local.log` reached fixture but
failed test setup because policy needs a dedicated secure directory;
`integration-financial-second-local.log` failed because test review requests
omitted required explicit empty fields. Both test defects corrected before
passing third attempt. The third attempt used fixture in-process signing; a subsequent amendment invokes the source-built actual signer CLI and passes in `integration-financial-actual-signer.log`. Earlier executable SHA `41b11152fd34ab1e5c23efc96784e485782e831943640801ae87090ba2dfbb48` remains historical. Initial unsaved compile attempt used nonexistent test
symbols ScopeFinanceRead/ErrNotFound; corrected to existing
ScopeFinanceRun/ErrImportNotFound before HTTP PASS. Machine finance:export is
intentionally not an accepted credential scope; existing policy was preserved.

Limits: local fixture custody is synthetic, with no AWS, independent custody,
live freshness, latest state or source truth proof. This lane did not separately
generate unrelated approval omission, browser
workflows or full regression gates; these remain root/storage/verifier coverage.
This lane's successful real-PG run was not race-enabled; root owns final full
real-PG race suite, vet/build/modules/compatibility/tooling and independent review.
