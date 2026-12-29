# Synthetic finance demo walkthrough

Prepared December 21, 2026 for operator-approved execution. **Demo execution was NOT RUN by this documentation task.** This describes existing interfaces, not a release acceptance result. See the [Phase 7 release contract](PHASE7_RELEASE_CONTRACT.md), [current state](PROJECT_STATE.md) and [Evidence Pack](BUILD_EVIDENCE.md).

December28 artifact refresh: [Phase7.3 local candidates and literal sample checks](evidence/phase7/2026-12-28/artifacts/README.md) passed; the full retained walkthrough below remains unexecuted. December27 [local browser/finance/report/MFA subsets](evidence/phase7/2026-12-27/local-runtime/README.md) are separate test-custody/reference observations, not execution of this complete production demo.

## Prepare the environment

Use synthetic data only and obtain explicit operator authorization for the selected services and any retained-object writes. This document grants no startup, provisioning, download or cloud-write permission. Use the current Go 1.26.12 candidate and PostgreSQL 18. The [calibration handoff](../handoff/windows-calibration/HANDOFF.md) explains sample provenance but contains historical toolchain guidance and unverified Windows/WSL execution; it is not the application installer.

Follow [getting started](GETTING_STARTED.md) for the ordered build/bootstrap procedure. Before opening the dashboard, the operator must complete:

- [Database migrations](DATABASE_MIGRATIONS.md) through schema009 (version 9) with separate migration credentials and restricted runtime/reader/publisher logins; no runtime table ownership or direct history mutation privileges.
- [Named identity provisioning](ACCESS_OPERATIONS.md) for the same synthetic tenant: a preparer, a genuinely separate reviewer/approver and optionally an auditor. Protect token delivery/configuration; do not record tokens, DSNs or private keys in evidence. No anonymous hosted admin or browser tenant override is available.
- [MFA preparation](MFA_OPERATIONS.md) for an MFA-required demo: independently verified named people, separate enrollment capabilities, protected state key and matching policy/realm/startup configuration. A token-only reference demo must be explicitly recorded as such; `--deployment-mode hardened` does not itself enable MFA.
- [Isolated signer preparation](SIGNER_OPERATIONS.md), public keyring/policy pins and protected journal state; the API must not read the signing private key.
- [Vault setup](VAULT_AWS_SETUP.md) and [retained publication](PUBLICATION_OPERATIONS.md), including retained genesis and fresh, consistent required trust. Supply only verifier access to runtime. Same-account/local synthetic custody does not establish independent administration.
- [Reviewed deployment](DEPLOYMENT_OPERATIONS.md), protected configuration/credentials and TLS/network boundaries. The legacy Compose example does not bootstrap retained finance mode. Missing/stale/inconsistent trust must fail closed; never relax freshness or bypass checks to make the demo work.

Record candidate identity, actual tool/database versions, named actor assignments, independently supplied public trust pins and approved environment. Retain only sanitized observations and synthetic artifacts.

## Import and reconcile

1. Open the approved instance. Enter the operator-issued preparer credential at **Access credential**, then **Connect securely**. In MFA-required mode, first-time enrollment also needs the separately delivered enrollment capability under **Have an enrollment code?** and the browser's authenticator ceremony; enrollment is followed by a separate passkey sign-in verification. Later sign-ins require the credential and passkey verification. Token possession alone grants no human session in this mode. In an explicitly recorded token-only reference demo, the credential alone establishes the session. Sessions use HttpOnly cookies; the console does not save credentials in browser storage. Repeat the applicable sign-in procedure for the genuinely separate reviewer/approver.
2. Open **Imports**, choose invoice source kind and upload [sample-invoices.csv](../handoff/windows-calibration/sample-invoices.csv). Use **Preview CSV**; inspect diagnostics, duplicate counts, expiration and original/manifest hashes. Explicitly confirm the manifest digest before permanent acceptance. Repeat with payment source kind and [sample-payments.csv](../handoff/windows-calibration/sample-payments.csv). Preserve both accepted source IDs. Duplicate assertions are intentional; do not clean or silently merge the samples.
3. Open **Reconciliation** and create a run using those IDs. Set invoice start `2000-01-01` inclusive, invoice end `2001-01-01` exclusive and payment cutoff `2001-01-01` exclusive. The payment exactly on the cutoff is excluded. Record the returned run ID, manifest hash and review head.
4. Compare the result with the committed [literal oracle](../handoff/windows-calibration/sample-financial-oracle.json):

| Oracle field | Exact expected value |
| --- | --- |
| currency / minor_unit | INR / paise |
| due_paise | `64000` |
| applied_paise | `50000` |
| net_variance_paise | `14000` |
| positive_outstanding_paise | `19000` |
| overpayment_paise | `5000` |
| expected_exceptions | `8` |

These are reconciliation results, not raw-file totals or a company outstanding balance. The seven invoice rows and eight payment rows intentionally include duplicate assertions, a party mismatch and period exclusions. Stop and record any mismatch; do not change the oracle to fit output. Use [financial UI operations](FINANCIAL_UI_OPERATIONS.md), [import API operations](IMPORT_OPERATIONS.md) and [reconciliation operations](RECONCILIATION_OPERATIONS.md) for exact input/error rules. The underlying routes are `POST /api/finance/imports`, `POST /api/finance/imports/{id}/finalize` and `POST /api/finance/runs`; browser mutations require the session CSRF token.

## Review without changing history

As preparer, propose a reasoned response for each required exception using **Append review**. Load the known run ID as the genuinely separate reviewer, select each actual proposal and append a disposition. Fetch current run/head after conflicts. The eight targets need eligible proposals/dispositions before **Approve reviewed run** can succeed. The approver must differ from the run creator, both source finalizers and every proposal author; changing role names does not bypass principal checks.

Approval requires an actual authorized human decision. Do not auto-approve or invent completed review for a presentation. Dispositions do not change amounts; `needs_information`/`disputed` can remain unresolved even in an approved review state. Later review invalidates current approval while retaining prior records. The API routes are `POST /api/finance/runs/{id}/reviews` and `POST /api/finance/runs/{id}/approvals`.

A lost response can follow a committed transaction. Retry an unchanged command with its exact request ID/body, or inspect the known stage/run first. Reload/logout clears in-memory workflow data; preserve known IDs securely because there is no complete source/run catalog.

## Reports, publication and independent verification

Use **Reports** with an operator-prepared known capture/report ID for the synthetic period, following [report UI operations](REPORT_UI_OPERATIONS.md), [schedule operations](SCHEDULE_OPERATIONS.md) and [report operations](REPORT_OPERATIONS.md). A newly registered schedule requires a future first close; it cannot retroactively create the year-2000 capture. If no suitable approved capture exists, demonstrate the reconciliation path and record the report step as blocked rather than manufacture history or change the clock.

For an available capture, **Issue immutable report version** creates the initial frozen version; explicit amendment needs the exact predecessor hash and a reason. Missing captured inputs mean unavailable totals, not zero. Report selection can differ from the two-source run, so do not apply the run oracle to a different report selection. Reports remain `unapproved` with review `not_assessed`; reconciliation approval does not approve a report. No separate report approval workflow is claimed.

Refresh publication status and wait for the authorized signer/publisher to cover the selected run and all current reviews/approvals. Commit alone is not independent anchoring. Export financial JSON/CSV for the known run; report JSON/CSV for a selected report. Pending/trust `409` must produce no file. `GET /api/finance/runs/{id}/export` returns financial JSON; `?format=csv` is a derived spreadsheet-safe view. Evidence may include same-tenant review/approval context; share only with authorized recipients.

Verify downloaded JSON offline using independently supplied tenant, run/report ID, public keyring, policy SHA256 and trusted minimum checkpoint cycle. Never accept a bundle's own trust claims as independent pins. With the candidate CLI on PATH:

```sh
auditproof verify-financial --bundle financial.json --tenant EXPECTED_TENANT --run EXPECTED_RUN_UUID --keyring trusted-public-keyring.json --policy-sha INDEPENDENT_POLICY_SHA256 --min-cycle TRUSTED_CHECKPOINT_CYCLE
auditproof verify-report --bundle report.json --tenant EXPECTED_TENANT --report EXPECTED_REPORT_UUID --keyring trusted-public-keyring.json --policy-sha INDEPENDENT_POLICY_SHA256 --min-cycle TRUSTED_CHECKPOINT_CYCLE
```

See [financial export operations](FINANCIAL_EXPORT_OPERATIONS.md) for limits and expected output. Verification requires no running API/database or private signing key. A zero default floor establishes no latest-state guarantee. Successful verification establishes the signed historical content and recomputed assertions within the trust model, not current vault retention, independent custody, source truth or capture completeness.

## Record the result

Record actual observations, IDs/hashes, oracle comparison, review/approval status, publication state, CLI exit/results, skipped steps and cleanup ownership. Preserve failures. Do not include secrets or customer material. Stop only the processes/resources expressly owned and approved for this demo; do not delete shared databases or accepted history. No demo pass closes independent custody, B2 burst recovery, large-history/long-soak, whole-source SSA or clean-release gates. Runtime history remains bounded to 10,000 events/16 MiB per tenant, with additional export budgets; see the release contract for the remaining acceptance decisions.
