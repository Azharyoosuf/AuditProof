# Slice 2 retained streaming export contract

Status: implemented and verified within the recorded Slice2 scope, 2026-12-16. [Evidence](evidence/streaming-core/2026-12-16/slice-2/README.md). Additive retained-mode `GET /api/export?format=stream-v1` and `verify-retained --format=stream-v1`; default legacy and retained JSON exports remain unchanged. No operational history-cap increase, financial/report streaming, incremental trust, schema migration or dependency change.

## Trust and wire format

`auditproof-retained-stream-v1` is compact canonical NDJSON: one header (`record_type`, `format`, `tenant_id`, `expected_count`, `accepted`), contiguous event lines (`record_type`, `sequence`, `event`), then exactly one trailer (`record_type`, `event_count`, `stream_sha256`). Each line ends with LF. Digest is SHA-256 over exact header/event bytes including LF, excluding trailer. A digest is an integrity check; independently trusted key policy and signed checkpoint supply authenticity.

Authenticate header against independently supplied tenant, keyring and minimum checkpoint cycle before processing events. Verify the complete exported prefix, receipt binding, key-policy continuity, count, head, Merkle root, trailer and EOF before success. Reject duplicate/unknown fields, malformed/noncanonical JSON/UTF-8, wrong versions/types/order, missing/duplicate records, oversized input and trailing bytes. Existing canonical v2 event bytes and reserved finance/report accepted events remain supported. Preserve stored Data field order: report-event structs use declared order rather than lexicographically sorted keys; never rewrite committed bytes.

Maximum line is 512KiB: existing accepted manifest limit is 256KiB plus a small header wrapper; canonical Data is at most64KiB and bounded event strings even with JSON escaping fit well below512KiB. Default stream limits10000events/64MiB encoded output; configurable positive limits up to1million events/1GiB are safety ceilings for this format, not supported operational capacity claims. Operational history remains10000events/16MiB. Bounds do not represent actual Go heap/RSS measurements.

## HTTP execution

Server-derived tenant/scope; retained trust required. Acquire at most two export slots by default, preflight existing full-history/freshness/rollback checks (including unanchored tail), pin accepted checkpoint, then read short keyset pages restricted to `after < sequence <= targetCount`, at most64events/page. Close each database query before writes/flushes; never hold a transaction across download. Per-page3s timeout; default total30s; each write deadline at most5s and no later than total deadline. Embedding configuration may select bounded limits/time/concurrency; reject invalid configuration. Unsupported response-writer deadlines refuse streaming. Existing JSON path unaffected.

Validate all emitted records as they stream; refresh live policy/observation confirmation before trailer. On cancellation, tamper, custody/trust failure, page failure, short write or timeout, abort without a successful trailer; never append a JSON error to a started stream. An HTTP200 alone is not verified success. Limit/error before first body bytes can return a sanitized problem response. Offline success requires trailer+EOF.

Concurrent appends above the pinned count are excluded. Export authenticates a historical prefix; it does not prove latest state, source truth, independent custody or that a privileged administrator did not alter an already-read database row afterward. Any inconsistent bytes actually fetched must fail verification. No claim of an atomic MVCC snapshot across pages.

## Acceptance before completion

Positive empty/nonempty/multipage/encoded-over8MiB streams, independent offline CLI verification, default-v1 compatibility, authenticated malformed/tampered/cross-tenant/wrong-key/floor cases; strict parser/resource/lifecycle/short-write/cancellation negatives; concurrent append/pinned range and corrupted page; no trailer after failures; bounded export-slot/page lifetime and authorization. Exercise real-PG ingestion→commit→sign→publish→stream export→CLI and known negative output. Independent protocol and HTTP/database reviews, final race/vet/build/tooling checks, classified skips, owned-fixture cleanup and exact source evidence. Large-scale memory/performance and deferred browser/recovery/cloud gates remain separate.
