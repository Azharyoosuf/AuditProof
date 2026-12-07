# Confirmed bugs and regression protection

Current fix evidence: [2026-12-07 five-finding increment](../evidence/reviews/2026-12-07-fixes/README.md). These entries track specific covered behavior, not a zero-bug or release-security certification. Preserve earlier review failures and source fingerprints. Original findings: [pre-4.1 review](../evidence/reviews/2026-12-07-pre41/README.md).

## BUG-001 — Browser audit submission changed JSON numeric data

- Scenario/cause: JSON.parse followed by JSON.stringify rounded large integers, normalized number lexemes and collapsed duplicate keys before strict server validation.
- Fix: validate top-level JSON object, retain raw data text and embed it alongside separately JSON-encoded metadata; duplicate keys reach the server and are rejected.
- Regressions: web/helpers_test.mjs and web/app_test.mjs, actual append handler raw body/safe metadata tests; internal/integration/dashboard_browser_test.go + saved Chrome driver verifies real submission and exact PostgreSQL bytes.
- Status: implemented; final gate outcomes recorded in linked increment report. No migration or accepted-history rewrite.

## BUG-002 — Restricted credentials could switch into privileged database roles

- Scenario/cause: constructor effective-role checks missed non-inherited but SET-capable privileged memberships, including transitive paths.
- Fix: scan PostgreSQL USAGE and SET reachability for administrative flags, owner/table/column-write and publisher capabilities; reader checks reachable accepted-write function privileges too.
- Regression: internal/ledger/role_guard_test.go :: TestPostgresRoleReachabilityGuards (21 subcases); restricted app/reader/publisher positives and existing identity-masking tests preserved. Pre-fix source-overlay failures retained.
- Status: implemented; final realPG outcomes in linked report. Requires operator/admin misgrant; no hostile-DBA prevention or unauthenticated escalation claim.

## BUG-003 — Extreme tree size hung exported inclusion verifier

- Scenario/cause: left-shifting signed int overflowed in largestPowerOf2LessThan at extreme positive sizes, eventually looping on zero.
- Fix: use division-bound loop before shifting; valid ordinary split and v2 bytes unchanged.
- Regression: merkle_limits_test.go :: TestMerkleExtremeTreeSizes, bounded subprocess at largest split, split+1 and math.MaxInt with first/last index; existing position/proof vectors retained. Before-fix child timed out, after-fix returns.
- Status: implemented; no current HTTP caller for this exported function. Final tests in linked report.

## BUG-004 — Dashboard discarded problem-response titles

- Scenario/cause: readableError ignored the API's RFC7807 title field.
- Fix: select safe nonempty string details/titles/messages, retaining fallback.
- Regressions: web/helpers_test.mjs problem-shape tests; actual Chrome conflict displays event conflict; duplicate-key attempt displays invalid event.
- Status: implemented; source/evidence independently reviewed, final checks in linked report.

## BUG-005 — Recent events showed an old page after100 entries

- Scenario/cause: overview reused last5 of oldest-first ledger page1; refresh omitted the newly appended event.
- Fix: separate bounded newest5 query at observed status count, independent ledger pagination; clear failed/stale/logout responses. Related review found older status responses could replace newer verification failure; status request-order guards now cover both success/error paths.
- Regressions: web/app_test.mjs actual refresh/append/pagination, empty/short history, outage/logout/overlap and both status-order tests; actual Chrome101→102events with real API/PostgreSQL confirms refresh/pagination/recent behavior.
- Status: implemented; final verification in linked report. Concurrent appends after the observed count appear on next refresh; no cross-request snapshot or live-stream guarantee.
