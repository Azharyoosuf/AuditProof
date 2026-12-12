# Financial report snapshots (Phase 5.2)

Reports are immutable invoice-cohort computations over selected source versions. Complete inputs produce an **unapproved** report with review status **not assessed**. A retained signature does not approve financial results, prove original bills, establish current freshness or demonstrate independent custody. Missing-input reports have unavailable totals; they do not claim a zero balance. Valid header-only sources can produce a computed zero result.

Apply schema8 through the existing migration CLI with separate administrator credentials. Migration008 preserves older accepted bytes and refuses previously occupied report snapshot namespaces. Review collisions separately; never delete history to proceed. This document does not authorize migration of an existing customer database or starting a service.

## Issue and amend

A named reviewer or explicitly configured machine with `finance:report` may POST `/api/finance/reports`:

```json
{"request_id":"weekly-report-001","capture_id":"CAPTURE_UUID","expected_previous_sha256":"","reason":""}
```

The first report uses the original scheduled capture, even if source imports have changed since capture. Server assigns report UUIDv7, tenant, principal, timestamps, rows and totals. Initial reason is empty. Creation returns201; an identical accepted request returns200 with the original report and replay=true. Request IDs beginning `auto:` are reserved for automatic issuance and cannot be supplied manually.

Amend the same base capture by supplying a new request ID, the latest report's manifest SHA256 as `expected_previous_sha256`, and a nonempty reason. The amendment takes a fresh source/history selection at actual DB issue time, computes the same business period, increments the version and commits the predecessor ID/digest. Existing report/capture rows and the schedule cursor stay unchanged. A zero-change amendment is permitted with a reason. Distinct concurrent amendments against one predecessor yield one successor and a conflict; successful historical request retries remain stable after newer versions, subject to current authority/trust.

POST `/api/finance/reports/issue-due` with `{"limit":10}` issues oldest captures without an initial report, in bounded batches. It does not amend reports automatically when new data arrives. Its compact response contains IDs/digests/replay flags. The internal `auto:` request namespace prevents ambiguous retry bindings. All report/request/event/publication changes are transactional; failures roll back without accepted partial state.

## Read and download

Named `finance:view` permits GET `/api/finance/reports/{id}` and GET `/api/finance/captures/{id}/reports`. Named `finance:export` permits GET `/api/finance/reports/{id}/export?format=json` or `format=csv`. Preparers can read but cannot issue/export by default; auditors read/export but cannot issue; reviewers issue/read/export. Machines require explicit issuance scope and do not inherit read/export or browser access. Existing credentials do not gain new machine scopes implicitly. Cookie mutations require CSRF; revocation and role changes apply to accepted retries too.

The JSON evidence download contains the signed retained prefix, all report manifests and canonical source metadata needed to prove complete selection, plus originals for the selected report and its ancestors. Other same-tenant source metadata can therefore appear. It is not a minimal private row subset. Explicit transfer budgets can refuse large proofs rather than dropping context. CSV is a spreadsheet-safe derived view with period/cutoff/source/version/capture/watermark/status metadata on each row; use JSON for verification. Original versions remain available as historical reports after amendments. A pending report event returns409 for evidence export until its required commitments are retained.

Offline verification requires public trust supplied independently:

```sh
auditproof verify-report --bundle report.json --tenant EXPECTED_TENANT --report EXPECTED_REPORT_UUID --keyring public-keyring.json --policy-sha PINNED_SHA256 --min-cycle RETAINED_MINIMUM_CYCLE
```

The minimum is checkpoint cycle, not event count. The verifier authenticates the complete prefix, report ancestry/period/source selection, parses exact originals and recomputes rows, paise totals and exception count. It reports historical selected-report evidence. It does not establish latest state, live retention availability, business approval, source truth or independent administration. Protect the expected tenant/report/keyring/floor outside the export's authority.

## Optional worker and bounds

Add explicit `finance:report` alongside `finance:schedule` to the dedicated worker's machine identity. The opt-in flag captures periods and then issues old unreported captures, so a previously lost capture response does not strand report work:

```sh
auditproof schedule-worker --origin https://audit.example --schedule SCHEDULE_UUID --token-file /private/path/worker.token --once --limit 10 --issue-reports
```

Omit `--once` to poll under customer-owned supervision. Capture-only remains the default. A failed request exits; supervise restart/backoff and monitor refused capacity/trust/authentication. The token file stays owner-controlled0600, reread each tick; remote origins requireHTTPS, redirects are forbidden, request deadlines and response bounds apply. No service is installed by adding this feature.

Limits:16MiB aggregate stored report manifests checked before loading,20report versions per capture,2MiB per manifest,1000reports per tenant/10000global,10initial issuances per tick, existing history/publication limits and explicit manifest/proof byte budgets. Capacity refusal never purges accepted history. No replacement/retirement of schedules or automatic source/report deletion is implied. Financial screens, report dashboard/history UI and broader browser review follow in5.3–5.5. Schedule/report-specific crash injection, backup restore, deployed TLS/worker, quota/load measurements, independent custody and full release acceptance remain separate checks.

See the [contract](PHASE5_REPORT_CONTRACT.md) and [actual evidence](evidence/phase5/2026-12-10/reports/README.md).
