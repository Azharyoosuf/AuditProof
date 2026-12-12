# Phase 5.1 — Financial periods and durable capture schedules

2026-12-10. Owner-authorized implementation; acceptance precedes affected code. Prerequisite: bounded Phase4 backend gate. No report issuance/amendments or financial GUI in this increment (5.2/5.3).

## Existing behavior and gap

Sources, runs, review/approval histories and independent historical evidence verification already exist. No calendar engine, durable report schedule or frozen period capture exists. PostgreSQL remains the only runtime store; signer/vault boundaries and v2 bytes are unchanged.

## Calendar and lifecycle

Calendar kinds are `week` (Monday inclusive to Monday exclusive), `30_day` (consecutive 30 civil days from an explicit anchor), and `year` (Jan1 to Jan1). Strict Gregorian business dates1900–9999, IANA timezone defaultUTC; invoice window `[from,to)`, payments strictly before `to`. Nominal close is local midnight at exclusive end. DST changes use calendar arithmetic. Invalid, nonexistent or ambiguous midnight boundaries fail visibly; never advance past a failed boundary.

Every schedule is an immutable, separately identified series with fixed timezone/anchor/first start. First nominal close must be strictly after database registration time; a current partial period is allowed, historical backfill is refused. Additional configurations create future series; they do not edit, replace, disable or erase older series. Old series retain all catch-up work; overlaps are explicit. Retirement/supersession is a separate lifecycle feature and is not claimed here.

## Durable capture

Use tenant advisory serialization shared with source/review writes. Schedule creation and capture atomically bind an append-only projection to a full canonical generic audit event plus existing publication work; no client tenant, hash, sequence, clock or source overrides. UUIDv7 IDs and trusted timestamps are server/database assigned. Runtime has SELECT and narrow definer-function capabilities, no direct mutations. Readers/publishers cannot execute schedule writes. Verify projection/event bijection on reads and commands; tamper fails closed within existing external trust assumptions.

At/after nominal close, one bounded tick captures oldest due periods in order. In the capture transaction, use actual database time and latest accepted source by event sequence for each type. Verify canonical originals and select the complete current event count/hash as review/source watermark. Expose nominal close, actual capture timestamp, selected source IDs/digests and explicit missing-input status. Missing input is a durable outcome, not silently replaced after later imports. Once committed, capture identity/selection remains frozen; later source/review changes require future explicit report amendments in5.2. This is not a historical database snapshot reconstructed at nominal close, a financial report, or independent anchoring.

Limits:10 schedules per tenant/100global,10captured periods per tick,1000captures per tenant; fail visibly at capacity, no automatic history purge. Catch-up resumes from persisted captures, not process memory. A bounded authenticated HTTP worker poll provides automatic ticks; cancellation, request deadline, strict origin/TLS/token file protection, bounded responses and sanitized errors apply. No token in command arguments/logs, no redirect credential forwarding. Worker exits on a failed tick; unattended operation requires a customer-owned restart supervisor. A tick advances the series, not an idempotent batch-response command; immutable per-period capture identities remain stable after lost responses.

## Access and interfaces

New named `finance:schedule` permission: human reviewer and explicitly configured machine only; no implicit legacy/preparer/auditor/machine grant. Named `finance:view` permits schedule/capture reads. Every mutation retains current policy, cookie CSRF and required external trust pre/post checks. HTTP endpoints: GET/POST `/api/finance/schedules`, GET `/api/finance/schedules/{id}/captures`, POST `/api/finance/schedules/{id}/capture`. Request objects reject duplicate/unknown keys and client authority fields. Worker is explicit opt-in CLI, not an unrequested service startup or mandatory background component.

## Acceptance checks

- Literal weekly/leap/year/30-day/DST/date bounds and invalid zones/boundaries.
- Fresh/registered schema upgrade, role ACLs/direct write refusal, preserved earlier bytes.
- Request replay/conflict, projection/event mismatch and missing-projection detection; no extra publication work on retries.
- Preclose refusal, delayed capture, latest sequence-selected sources, complete watermark, missing-input freeze, bounded chronological catch-up, two pools concurrent ticks and fresh-pool resume.
- Failed current-authority/trust callbacks rollback whole schedule/capture transaction. Named role/tenant/CSRF/strict request errors and machine scope are exercised.
- Worker URL/token/redirect/body/timeout/cancellation checks; no private configuration leaked.
- Focused tests then final gofmt/vet/full serial-package race/realPG/build/modules/frontend/tooling checks; independent final-source review and evidence/cleanup. Unrun destructive recovery, actual long-duration worker deployment, load, full browser/GUI and external custody remain explicit gaps, not passes.

Root owns interfaces/shared integration/docs/final gates. Calendar and persistence authors have disjoint files; independent reviewer reports without editing. Prior phase evidence is preserved. No commit/push, dependencies, global installs, AWS changes or existing databases are authorized.
