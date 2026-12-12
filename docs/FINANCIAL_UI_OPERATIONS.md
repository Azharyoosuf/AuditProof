# Financial dashboard workflows

Phase 5.3 adds Imports and Reconciliation to the existing embedded console. Start the application using the existing retained-publication deployment instructions and a named credential with the required financial scopes. Legacy reader/writer credentials do not grant financial access. No separate frontend service, package installation or external runtime script is required.

## Import and accept

1. Connect as a preparer and open Imports. Select invoice or payment CSV; the exact supported headers appear beside the file control. The server supports INR, positive exact decimal amounts, at most 1 MiB and 1000 rows per file.
2. Preview CSV stages the original bytes without accepting a financial source. Inspect validation errors, duplicate counts, exact totals, expiration, original hash and manifest hash. Invalid or expired drafts cannot be accepted. The displayed preview is bounded to 100 rows and labels its shown/total counts.
3. Explicitly confirm the displayed manifest digest, then accept permanently. Accepted sources cannot be edited or removed through the application. A replay returns the same accepted source. Commitment and independent publication are separate checks; the screen does not claim anchoring from a successful write.
4. Keep the accepted invoice/payment IDs. They populate the current session's reconciliation inputs. You may reopen your known stage ID while authorized; the backend enforces draft ownership. Existing APIs have no complete source/run catalog. Browser reload/logout clears local workflow data; reopening requires known IDs. No customer files, session credentials or workflow results are saved to browser storage.

## Reconcile and review

Create a run from two accepted source IDs, an inclusive invoice start, exclusive invoice end and exclusive payment cutoff. Dates and amounts are validated by the server; the UI formats string paise without floating-point conversion. Load a known run ID to inspect its summary, result classifications, review targets, review head and approval state. Tables explicitly label bounded display; the underlying immutable run is unchanged.

A preparer proposes a response to a required exception or appends a reasoned note. A reviewer selects the actual proposal and records a disposition; its target comes from that proposal. A separately authorized human explicitly approves the loaded run and review head. The backend enforces principal independence and eligible dispositions. `needs_information` can remain unresolved even when that review state is approved; approval is not a declaration of a zero balance or source truth.

Later review can advance the head and invalidate current approval without altering historical approval records. Refresh/load the run to see current status. Changes to source financial records require a new source/run, not an edit through this console.

## Failures, retries and access

During a pending command its inputs are frozen. After a transport/server ambiguity, retry unchanged inputs to reuse the exact request ID/payload. Changing inputs expresses a new command. Conflicts invalidate the loaded actionable state and require a new load. A failed run read also clears that state. A temporary session-check outage disables actions, displays the error and retains the frozen command in memory until the same identity is confirmed again; logout or a different identity clears it.

Do not infer rejection merely from a lost response: a database transaction may already have committed. Reopen the stage/run and inspect server state when the outcome is uncertain. Current server authorization, tenant isolation, CSRF and retained-trust checks apply to every request even if the browser displays an earlier capability.

## Verification and remaining screens

The opt-in real PostgreSQL/Chrome harness is `scripts/verify_financial_ui_browser.py --output <new-empty-evidence-directory>`, with the approved disposable `AUDITPROOF_TEST_DATABASE_URL` and installed cached toolchain supplied through the environment. Starting its HTTP/browser services requires separate authorization. It never provisions a database container itself. `make frontend-test` covers helpers/controllers without starting services. See [Phase 5.3 evidence](evidence/phase5/2026-12-11/financial-ui/README.md) for actual results and automation limitations.

Report/history/status screens remain Phase 5.4; broader browser/accessibility review remains 5.5. Native apps, postdevelopment visual redesign and shadow/background integration are separate future work. Mobile/tablet/desktop responsiveness does not establish support for every browser or assistive technology.
