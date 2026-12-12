# Phase 5.1 — Financial calendar and durable capture schedules

2026-12-10, Asia/Kolkata. This evidence belongs to the bounded [pre-code contract](../../../../PHASE5_SCHEDULE_CONTRACT.md); [operator behavior and limitations](../../../../SCHEDULE_OPERATIONS.md). Source-built Go/PostgreSQL tests, not report issuance, a GUI, independent custody or release certification.

## Changes and ownership

- Root: requirements/interfaces, shared migration registry/version7 and unsafe-role checks, reserved event namespace, named schedule scope, HTTP routes, protected token reader, explicit HTTP worker/CLI tests, migration6→7/collision tests, integration/final checks and documentation.
- `phase51_calendar`: pure calendar engine/tests, then a disjoint realPG HTTP authority/persistence integration test. No shared implementation files.
- `phase51_persistence`: ledger schedule/capture methods/tests and SQL007. Owner separately approved fixture startup; root started it. Author used that fixture only for coordinated focused tests, no new services.
- `phase51_review`: separate read-only design/source/test-oracle review. [Findings and resolutions](independent-review.txt). Shared runtime and internal review, not an independently enforced filesystem sandbox or external security certification. No reviewer execution or edits. No model/effort/time/token claims inferred.

Monday weeks, anchored30civil-day periods and Jan–Dec years use strict business dates and IANA zones. Unsupported ambiguous/skipped midnight boundaries fail visibly. Immutable schedules/captures bind complete canonical payloads to ordinary events and publication work atomically. Latest accepted source versions and full-prefix watermark are selected at actual DB capture time under the tenant lock. Missing inputs and previously selected versions remain frozen. Additional series do not replace or stop older ones.

## Verification artifacts

- [Final source SHA-256 inventory](source-hashes.json), [preserved primitive/formats/migrations/dependencies](preserved-bytes.json), [environment](environment.json).
- [Focused HTTP/realPG/race](http-focused-initial.txt): permissions, foreign-tenant probes, strict requests, replay/conflict/publication counts, preclose ticks, cookie CSRF/live downgrade/revocation, fresh pool/API read persistence; publication uses existing in-process signing helper and real worker, not a newly demonstrated standalone signer deployment.
- [Focused ledger/migration/race](ledger-migration-focused-final.txt): two-pool capture, frozen missing/late/latest inputs, fresh-pool resume, ACLs and schema6→7 preservation/collision rollback. Subsequent strengthened SQL/date/watermark tests run in [final focused pass](upper-bound-after.txt) and final suite.
- [BUG-014 failing before](upper-bound-before.txt), [passing after](upper-bound-after.txt): direct SQL admitted an exclusive year10000 end while API already refused it; computed-end and capture-end SQL validation corrected. Watermark-negative test now checks exact intended AP004 error using otherwise valid input.
- [Worker/API unit pass](unit-second.txt); [initial sandbox listener denial](unit-initial-sandbox-denial.txt) retained. [Initial ledger connection denial](ledger-focused-initial.txt) and [approved focused PG pass](ledger-focused-pg-attempt.txt) are environment attempts, not hidden application failures.
- [Final command/result manifest](checks.json), raw command `.txt` files in this directory, [full race/PG output](race-postgres.txt), [actual skip inventory](skips.json).
- [Fixture cleanup](fixture-cleanup.json), [final source/docs/secret structural checks](structural-checks.json).

The test-only historical schedule seed sets an old valid registration in an isolated database to exercise downtime catch-up without waiting a year. Production registration always uses actual database time and rejects already-closed initial periods. The SQL upper-bound reproduction intentionally calls the controlled helper directly; it is not an HTTP exploit.

## Claim boundaries

A capture tick advances the cursor. Response-loss retries can return later periods; per-period capture IDs and frozen inputs persist in history. The worker exits on the first failed tick and needs customer-owned supervision for unattended restart. No runtime service was installed. Startup/destructive permissions are scoped, not inferred from tests.

No schedule-specific process kill, PostgreSQL crash/restart, power loss, backup restore, deployed worker/TLS, full browser/GUI, real review-specific watermark fixture, exhaustive projection corruption, maximum quota/load or long-running deployment proof is claimed. Fresh-pool resume is not process-crash proof. Earlier crash/signing evidence remains historical and is not silently relabelled as new schedule-specific coverage. Generic-event full-prefix watermark, selected-source versions and missing-input freeze are exercised. Same-account/deferred independent custody remains open.

No old accepted formats or migrations1–6 were rewritten. No dependency/global-tool installation, downloads, AWS operations, customer-database changes, commits or pushes occurred. Phase5.2 must issue immutable reports/amendments; later UI, retention governance, restore/load/deployed security/full R1–R6/FIN and release gates remain mandatory.
