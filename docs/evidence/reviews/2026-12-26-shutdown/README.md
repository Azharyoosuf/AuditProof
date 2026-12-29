# Focused shutdown deadline diagnosis — December 26, 2026

Owner authorized up to ten minutes for a focused check, not a whole-repository audit or implementation. Root and an independent read-only reviewer traced shutdown, request contexts and database cleanup. No services, fixtures, downloads, application edits or new runtime tests were performed. The [earlier Linux execution](../../phase6/2026-12-26/linux-shutdown/README.md) remains the runtime evidence; this report does not rerun it.

## Finding: BUG-090, open

The ten-second budget is scoped to HTTP draining, not process-wide cleanup:

1. `cmd/auditproof/main.go:268` creates an HTTP server without a separately controlled request lifecycle context. Go1.26.12's default request base context is background-derived, not the signal context passed to `serve`.
2. On SIGTERM, `main.go:285–287` calls `server.Shutdown` with a ten-second context. Cached standard-library source confirms that it closes listeners/idle connections and waits; expiration returns a context error without interrupting active handlers.
3. `internal/httpapi/server.go:201–208` gives the blocked append request its own twenty-second budget (retained export can have twenty-five). Its lock query uses that context at `internal/ledger/store.go:196`, while retaining the checked-out transaction connection.
4. Returning from `Shutdown` invokes deferred `store.Close` (`main.go:263`, `store.go:134`). The selected cached pgxpool5.13.0/puddle2.2.3 implementation waits for checked-out connections to return. This wait is not bounded by the expired HTTP shutdown context.

This source chain explains why the process can outlive its HTTP grace period and reach the supervisor's fifteen-second kill. The prior held-lock run observed Result=timeout/ExecMainCode=2/ExecMainStatus=9 after15.044seconds. Exact live goroutine stacks were not collected, so their precise sampled locations remain unverified. Ordinary draining passed previously; no data loss was observed and no database-integrity bypass is claimed.

## Narrow remedy to implement separately

- Give requests an independently cancellable lifecycle context; keep it alive while ordinary draining is allowed. Directly using the already-cancelled signal context would prematurely abort normal in-flight work.
- If grace expires, cancel active work and close remaining HTTP connections, preserving a nonzero timeout outcome rather than reporting a clean stop.
- Account for transaction rollback and both ledger/MFA pool cleanup under an explicit overall stop budget. Existing rollback allowance is five seconds, and cached pgx connection destruction can itself allow fifteen; cancellation alone does not prove a strict process-wide deadline.
- Preserve atomic append/publication, acknowledged records and exact idempotent retry after ambiguous commit. Do not extend systemd's stop limit or shorten all request budgets merely to hide the failure.

Affected implementation is principally `serve` shutdown/context ownership and cleanup ordering. Broaden into store/MFA cleanup only if the bounded-cancellation proof requires it; no engine, cryptographic format or frontend redesign is indicated by this finding.

## Verification needed after a fix

Keep the existing real-DB normal-drain/exact-acknowledgement/restart/retry case. Strengthen deadline acceptance to require application-owned nonzero exit within the selected overall budget, no supervisor timeout/SIGKILL, no false2xx and no persisted held-lock write. Include completed/ambiguous-commit retry and active MFA cleanup coverage as applicable. Fast in-memory lifecycle tests can supplement, not replace, the approved Linux/PostgreSQL rerun. Any new fixture requires fresh bounded authorization.

Independent source review agrees with the dependency chain and remedy boundaries; no external assessment or implementation verification is claimed. The application remains unchanged. Source hashes in [sources.json](sources.json) identify the inspected files; the Phase7.1 selected-input snapshot remains unchanged. BUG-090 is not fixed or release-accepted.
