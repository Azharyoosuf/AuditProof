# Financial export and offline verification

Phase4.4,2026-12-09. [Contract](PHASE4_FINANCIAL_EXPORT_CONTRACT.md), [actual evidence/limits](evidence/phase4/2026-12-09/financial-export/README.md). Existing schema6 suffices; no migration/newstore. This is a selected-run evidence download, not a separately issued/scheduled/amended final report. GUI remains laterphase; frontendredesign after currentdevelopment remains deferred.

Use GET /api/finance/runs/{id}/export for JSON; add ?format=csv for derived spreadsheet-safe CSV. Current namedfinance:export is required (reviewer/auditor; legacy/machine/purepreparer denied). No caller tenant/key/floor override; duplicate/unknown query keys rejected. Browser session/bearer authentication uses existing protected policy; cookies remain HttpOnly. Downloads are attachment/no-store/nosniff with fixedserverfilenames and explicit historicalscope/approvalheaders. CSV includes the invoice window, exclusive payment cutoff, INR/rules/basis, business IDs/provenance, exact-paise text, classifications/reviews and unresolved/approval state. Formula-leading cells are apostrophe-prefixed, including negative amounts as text; use JSON/verifier output for exact machine arithmetic. Original CSV bytes are never rewritten.

JSON financial-evidence-v1 contains the complete signed retained tenant eventprefix; selected run/two source manifests/exactoriginalbytes; and every retained-prefix review/approval canonical manifest. Exact bytearrays are base64 JSON fields. Existing events do not include review RunID, so unrelated same-tenant reviewreasons/approvalmetadata are included to prove that selected history was not omitted. Export permission is tenantwide; do not distribute the bundle to someone who should only see one run's notes. No unrelated original CSV/run recomputation claim. A future separately reviewed index/version could narrow this metadata footprint.

The selected run and ALL current selected reviews/approvals must be covered by the pinned retainedprefix. Otherwise409 financial_evidence_pending_publication: allow the signer/publisher to finish and retry. An unrelated pending tail can remain outside the captured prefix. A run without approval may export once retained; its status is unapproved. Later reviews invalidate currentapproval while preserving the historicalapproval record. Database-only approval/publication flags are not proof.

The readonly repeatableread snapshot verifies current history/parents/projections/normalizedrows/originalbytes, recomputes the selected run/reviews/approvals and rechecks current authority/trust before returning. Concurrent writes do not change that capturedsnapshot and are not blocked by a tenant writer lock. Root verifies the assembled proof and checks current authority/trust again before responding. This is not an atomic transaction spanning policy files, PostgreSQL and externalcustody; a later change can occur after the final check. No latest/live guarantee follows from the artifact.

Offline command (use independently supplied values, not paths/keys chosen by an untrusted bundle):

```sh
./bin/auditproof verify-financial \
  --bundle /path/to/auditproof-financial-evidence.json \
  --tenant EXPECTED_TENANT \
  --run EXPECTED_RUN_UUID \
  --keyring /path/to/trusted-public-keyring.json \
  --policy-sha INDEPENDENT_POLICY_SHA256 \
  --min-cycle TRUSTED_MINIMUM_CHECKPOINT_CYCLE
```

The verifier needs no database, network, private signing key or runningAPI. It verifies signed event/policy coupling and the caller's minimum checkpoint cycle, then reparses exact originals, reproduces normalized rows/rules/results/totals and reconstructs exact review/approval ancestry and maker/checker scope. Keyring policySHA/run/tenant are independently expected. min-cycle refers to checkpoint.Sequence/cycle, not record count. Omitted min-cycle defaults0 for historical checks and cannot establish lateststate; retain a trusted floor separately when replay resistance is required. Tampered/omitted/reordered inputs, false signed financial results, wrong policy/key/identity/floor or invalid review/approval make verification fail with nonzeroexit. Output identifies exact derived totals/approval/unresolved and explicitly declines latest/livecustody/source-truth claims.

Limits:10000events/16MiB semantic history,16MiB raw selectedfinancialpayload+allreview/approvalmetadata,8MiB embedded retainedevent encoding,32MiB new outerJSON,1MiB originalCSV/2MiB eachcanonicalmanifest. Decoder is strict canonicalJSON, including duplicate/unknown/trailing rejection and bounded raw-event JSON. A legitimate history can exceed export budgets;503+RetryAfter30 refuses the whole output rather than truncating it. No guarantee that all accepted histories are exportable at current caps. Required missing/stale/inconsistent trust returns409; unknownrun404; auth401/403; malformedquery400; capacity/unavailable503. Errors never include raw customer rows/reasons/DBdetails.

Historical signatures do not prove current ObjectLock retention, independent custody/administration, source capture completeness, genuine bills/payments or two distinct real people behind principal IDs. Same-account/local synthetic custody remains a test boundary. Full financial workflow/UAT/crash/restore/security acceptance, scheduledreport issuance and independent financial report amendments remain later gates. No production throughput/RSS/uptime claim is made by these bounded local tests.
