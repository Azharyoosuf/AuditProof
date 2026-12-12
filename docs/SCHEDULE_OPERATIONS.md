# Financial capture schedules (Phase 5.1)

Schedules capture report inputs. They do not issue reports or prove source truth. Report snapshots/amendments follow in Phase5.2; the financial GUI is a later increment. Existing invoice-cohort reconciliation remains the financial model, not a tax or accounting system.

Apply schema7 with separate migration-admin credentials through the existing migration command. Migration007 refuses earlier generic events occupying the new `report:` ID or schedule/capture action namespaces. Review collisions separately; never delete accepted history to make an upgrade succeed. The migration does not rewrite schemas1–6 or v2 hashes.

## Register a series

A named reviewer can POST `/api/finance/schedules` with all five string fields:

```json
{"request_id":"weekly-2026","kind":"week","timezone":"Asia/Kolkata","anchor":"","first_from":"2026-12-14"}
```

Kinds: `week` (Monday to Monday), `30_day` (requires an explicit `anchor` date), `year` (Jan1 to Jan1). `first_from` must align; the first exclusive close must be in the future when registered. Empty timezone meansUTC. Dates are inclusive/exclusive business dates; the payment cutoff is the exclusive end. Calendar years are not a claim about statutory tax years.

Registration returns201, or200 with the same schedule for the same authenticated principal/request/settings. Conflicting reuse returns409. Server assigns tenant, principal, UUIDv7 and timestamp. Client clock/source/hash fields are rejected. Cookie mutations require existing CSRF protection; scripts use a protected bearer token.

Series are immutable and independent. New timezone/anchor choices create another future series. They do not retire/replace older schedules; those keep catching up with their original configuration. Overlapping series can therefore produce different captures for overlapping windows. Retirement/supersession requires a future explicit lifecycle design, not a hidden edit. No deletion endpoint exists.

## Capture and catch up

POST `/api/finance/schedules/{id}/capture` with `{"limit":10}`. Each tick commits at most10oldest closed periods. A preclose tick returns an empty array. Concurrent workers serialize across PostgreSQL connections and cannot duplicate the same series/period. Tenants are derived from current credentials.

Capture uses actual DB time after acquiring the tenant lock, latest finalized invoice/payment sources by accepted event sequence, and the complete accepted-prefix sequence/hash. Late imports committed before delayed capture are included. Nominal close and actual capture time remain distinct. Missing inputs are a frozen explicit outcome; later imports do not rewrite that capture. Unsupported local-midnight transitions or capacity/trust failures stop visibly without skipping the failed period.

GET `/api/finance/schedules` and GET `/api/finance/schedules/{id}/captures` require named `finance:view`. They return verified stored projections. These are committed selections; independent publication/anchoring must be checked through existing trust/status tooling. A commit alone is not external custody.

A tick is an advancement operation, not request-idempotent batch replay. If a response is lost after commit, another tick can return subsequent periods. Previously captured period IDs/inputs remain immutable and available through capture history. This distinction matters when integrating a worker or handling ambiguous network outcomes.

## Opt-in worker

Provision a separate machine identity using the existing local identity CLI and the explicit `finance:schedule` scope. Legacy writers and existing machines do not inherit it. Human reviewers receive it; preparers/auditors do not. The worker requires the immutable series ID and a private owner-controlled0600token file; no token argument or log output is needed.

```sh
auditproof schedule-worker --origin https://audit.example --schedule SCHEDULE_UUID --token-file /private/path/scheduler.token --interval 1m --limit 10
```

Use `--once` for one bounded tick. Default interval1minute; allowed5seconds–1hour. Each request has a30second deadline; JSON response size is bounded to1MiB. Non-loopback origins requireHTTPS. Redirects, URL credentials, query strings, fragments and non-origin paths are refused. The token is reread on every tick to support rotation and permission checks.

The worker exits on the first failed tick, including authorization/trust/network/capacity failures. For unattended use configure a customer-owned service supervisor with bounded restart/backoff and monitoring. Installing/starting that service is a separate deployment action. The worker does not silently continue past an error; persisted captures preserve its restart position. SIGTERM/cancellation stops polling. No automatic email/PDF, mandatory background worker, telemetry, external account access or new runtime store is introduced.

Limits are10series per tenant/100global,1000captured periods per tenant, and existing publication/history/source budgets. Reaching capacity refuses further acceptance; no automatic accepted-history purge occurs. Long-running deployment, resource benchmarks, destructive schedule-worker recovery, independent custody and backup/restore acceptance remain separate release checks.

See [contract](PHASE5_SCHEDULE_CONTRACT.md) and [actual verification evidence](evidence/phase5/2026-12-10/schedules/README.md).
