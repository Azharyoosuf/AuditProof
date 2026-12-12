# Reports and evidence in the dashboard

Phase5.4 adds a Reports view to the existing embedded console. It consumes the existing [schedule API](SCHEDULE_OPERATIONS.md), [report API](REPORT_OPERATIONS.md) and [financial evidence API](FINANCIAL_EXPORT_OPERATIONS.md); it does not install a background worker or change accepted history. Use a named human credential. Reviewers can register/capture/issue/read/export; preparers can read; auditors can read/export, according to current server policy. Machines require explicit scopes and do not obtain browser access merely by receiving a token.

## Schedules and frozen captures

Load schedule history or enter a known schedule ID, then load its captures. Register another immutable series with kind week (Monday boundaries),30_day (explicit anchor) or year (January–January), timezone and aligned first date. The first close must still be in the future. A new series does not retire an older series; both continue independently. The displayed counts state whether only a bounded slice is shown; known IDs remain usable outside that slice.

Advance capture once processes a bounded number of already closed periods. A preclose tick can legitimately return no rows. Capture fixes the sources and accepted-prefix watermark selected at actual database capture time; nominal close and actual capture time are different. Missing inputs stay missing in that capture, even if data arrives later.

Capture and issue-due ticks are advancement operations, **not request-ID batch replays**. A lost response may have committed work. Inspect durable capture/report history before deliberately ticking again; another tick may advance different work. The UI does not automatically retry a tick or start a recurring schedule worker.

## Issue, inspect and amend reports

Load report history using a known capture ID, or load a known report ID. Issue an initial report with no reason/predecessor; it uses the original frozen capture. To amend, explicitly select amendment, supply the expected predecessor manifest SHA256 and a nonempty reason. The server takes a fresh input/history selection for that same business period and appends a new version. A stale predecessor conflicts; load history again to inspect it. Older versions remain immutable and independently selectable.

Report details show source IDs/hashes, period/timezone/cutoffs, selection watermark, version/predecessor/reason, issuer/times, summary and bounded frozen rows. Monetary amounts remain exact strings. Missing inputs produce unavailable totals, not a zero balance. Valid header-only sources can produce an exact computed zero report. Reports remain unapproved and review not_assessed independently of reconciliation approval or publication. A historical lookup does not prove latest state or the truth of the original bills.

Unchanged registration/issuance retries retain their exact request ID through transport/server ambiguity and malformed success responses. Changing form inputs expresses a new command. Temporary capability-check failures disable actions; after the same identity is confirmed, reload the same selection as needed before retrying unchanged inputs. Logout/different identity clears history, commands and pending-download authority. Accepted work cannot be undone by closing the browser.

## Publication status and downloads

Refresh publication status to inspect the server's current ledger verification result. Failure/staleness replaces earlier success. This is distinct from report approval, source truth or independent customer custody. A report's commit alone does not make its evidence downloadable.

Use report JSON/CSV export for a selected report ID, or financial JSON/CSV export for a known reconciliation run ID. A pending-publication/trust409 creates no file; inspect status and retry only when the required trust/publication is available. JSON preserves the original evidence response bytes. CSV is a derived spreadsheet-safe view, not cryptographic proof. Downloads may contain same-tenant source/history context; transfer only to authorized recipients.

Independently verify report JSON using the source-built CLI and expected public trust:

```sh
auditproof verify-report --bundle report.json --tenant EXPECTED_TENANT --report EXPECTED_REPORT_UUID --keyring public-keyring.json --policy-sha PINNED_SHA256 --min-cycle RETAINED_CHECKPOINT_CYCLE
```

For reconciliation JSON use verify-financial with the expected run ID, as documented in FINANCIAL_EXPORT_OPERATIONS.md. Do not accept the bundle's own key claims as independent trust. Minimum cycle means checkpoint cycle, not event count.

## Verification and remaining boundaries

The opt-in `scripts/verify_report_ui_browser.py --output <new-empty-evidence-directory>` requires an approved disposable AUDITPROOF_TEST_DATABASE_URL and installed cached Go/Node/Chrome. It starts temporary local HTTP/browser processes, uses synthetic data and cleans its owned processes; service-start authorization is required. It does not create a PostgreSQL container itself. `make frontend-test` exercises app/controllers without services.

See [Phase5.4 evidence](evidence/phase5/2026-12-12/report-ui/README.md) for actual results, failed attempts and scope. Broad native keyboard/date/select, assistive technology and cross-browser acceptance remains5.5; deployment, load/soak, independent custody and release gates remain open. The postdevelopment visual redesign and shadow integration are separate deferred work.
