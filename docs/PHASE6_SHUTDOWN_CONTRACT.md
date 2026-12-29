# Bounded API shutdown correction — BUG-090

December 27, 2026. Owner authorized the focused fix after the source-only diagnosis. This contract concerns API shutdown and owned resource cleanup; it does not change event bytes, SQL privileges, authentication, finance rules or independent custody.

## Behavior and acceptance

- Keep the existing ten-second HTTP drain window. Stop accepting new connections, but do not cancel ordinary in-flight work on the first stop signal. Preserve committed acknowledgements and exact idempotent retries.
- Use an independently cancellable request base context. After HTTP shutdown returns, cancel remaining work and close remaining HTTP connections.
- Allow one additional shared three-second cleanup budget for cancellation/HTTP close plus both owned ledger/MFA pool closers. Close the pools concurrently after cancellation; HTTP close and pool close share the budget rather than adding sequential waits.
- Preserve the original shutdown error and return a nonzero result on grace exhaustion, HTTP-close error or cleanup timeout. A timeout means cleanup/rollback completion is not proved. At most three process-owned cleanup goroutines may remain until the command exits; do not relabel that path as graceful completion.
- The intended application stop envelope is ten seconds of draining plus three seconds of cleanup, with a margin below the existing fifteen-second supervisor limit. Go timers are not a hard real-time guarantee. The controlled Linux test must verify actual application-owned exit before fourteen seconds and reject a supervisor timeout/SIGKILL.
- Register teardown before acquiring the MFA/ledger resources and capture the eventual closer list. Startup failures after an acquired pool must not skip its cleanup. No datastore fallback or global request-timeout reduction.

## Verification

Pure race tests cover cancellation-before-cleanup, both pool closers, absent HTTP/partial-startup resources, close error propagation and one bounded timeout including a blocked HTTP close. Blocked fake closers are released after tests. Code review checks that the request base context is not the signal context, cleanup preserves the original return error and normal draining precedes cancellation.

Keep the actual PostgreSQL normal-drain/acknowledgement/restart/retry case. Strengthen the deliberately held-lock case to require an application-owned nonzero exit within the selected budget, no false successful response and no persisted blocked write. Linux/systemd evidence must additionally classify Result/ExecMainCode/ExecMainStatus: `timeout`/SIGKILL is a failure of this corrected acceptance, not a pass. Relevant final integration checks require fresh approved fixtures; the previous guest was removed. Existing broader release gates remain unchanged.
