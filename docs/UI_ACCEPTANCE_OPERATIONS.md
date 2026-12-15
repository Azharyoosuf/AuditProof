# UI acceptance and repeat checks

Phase5.5 checks the existing customer-hosted dashboard; it does not authorize redesign, shadow-mode expansion or deployment. See the [acceptance contract](PHASE5_UI_ACCEPTANCE_CONTRACT.md) and [recorded results and limitations](evidence/phase5/2026-12-12/ui-acceptance/README.md).

Use an explicitly authorized isolated PostgreSQL18 fixture, cached dependencies and temporary localhost servers/browser profiles. Never point these integration helpers at a customer or existing development database: they create synthetic tenants and cluster-wide role fixtures. Serialize packages with `-p 1`; retain internal concurrency tests. `AUDITPROOF_TEST_DATABASE_URL` must remain private and absent from evidence/logs. Service startup and recovery tests need the project-required separate authorization.

With the approved environment exported, run:

```sh
go test -p 1 -race -count=1 -v -run '^TestFinancialRecomputationNonemptyReportAmendmentAcceptance$' ./internal/integration
python3 scripts/verify_ui_acceptance_browser.py --output /private/tmp/auditproof-acceptance-new
AUDITPROOF_PHASE55_REPORT_CONTROLS=1 python3 scripts/verify_report_ui_browser.py --output /private/tmp/auditproof-report-controls-new
python3 scripts/verify_safari_console.py --output /private/tmp/auditproof-safari-new
```

Use fresh output directories. Safari requires the owner to enable Remote Automation; the project never changes that global preference. The Safari lane uses documented Option-Tab traversal on macOS. A missing/blocked browser is unverified, not passed. Native dropdown typeahead remains unverified in Safari even when its core-console lane succeeds.

The Chrome lane drives native keys, samples accessible names/contrast after finite animations settle, checks seven views at320/390/768/1440 pixels and reduced-motion/focus states. Its actual download manager writes into an owned temporary directory; Go compares saved report/run JSON/CSV bytes with authenticated exports and runs both source-built verifiers against independently pinned synthetic trust. The extended older report lane separately checks week/30-day/year registration, bounded issue-due and live permission revocation; its Blob interception and select/date setters are not native-download/control proof.

Financial totals have a literal oracle, not values copied from the implementation: initial due64000/applied50000/variance14000/positive19000/overpayment5000 paise; explicit amendment due69000/variance19000/positive24000 with applied/overpayment unchanged. Original report/run bytes remain stable. Authentic re-signed false financial assertions must fail domain verification even when generic trust is valid.

For final integration run the repository-required format/vet/full serial-package race/build checks plus frontend, compatibility, tooling, vault-template, finish and local binary checks. Record commands, actual exit codes, optional skips, source hashes, screenshots inspected and resource cleanup. Do not infer formal WCAG conformance, screen-reader/human usability, native OS save-dialog behavior, full browser/platform support, source truth or independent custody from these sampled checks. Candidate-level deployment, load, restore and security gates remain Phase6–7 and the existing deferred security register.
