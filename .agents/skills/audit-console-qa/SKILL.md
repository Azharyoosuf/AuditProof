---
name: audit-console-qa
description: Verify the Auditproof dashboard's real API flows, accessibility, secret handling and honest integrity status.
---

Inspect web/public and the HTTP API contract. Exercise writer and reader login, append, idempotent retries, pagination, verify, committed-prefix export, logout and expired sessions. Ensure missing/stale/invalid checkpoints and network failures never leave a stale green verification state. Test narrow/mobile layouts, keyboard focus, semantic labels and contrast. Render event content with textContent; never interpolate untrusted HTML. Tokens must not enter localStorage, sessionStorage, URLs, console logs or telemetry. Mutations require CSRF headers with cookie sessions. Use local assets compatible with CSP. Record actual browser checks separately from Node helper tests and static inspections. Never invent screenshot or accessibility results.
