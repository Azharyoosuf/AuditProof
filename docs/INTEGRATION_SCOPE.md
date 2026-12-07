# Integration and delivery scope — proposal

Status: direction finalized 2026-11-30, detailed contracts pending; not permission to resume coding. Updated target is December 28 with December 29 contingency, subject to actual workshop deadline confirmation. Last full build failed; optional adapters must not displace a functioning secure core. See [latest reporting/vault decisions](DECISIONS_AND_OPEN_ITEMS.md).

Owner decision: annual license with yearly renewal; customer operates the service/database and retains all audit data and keys. No vendor access or mandatory runtime telemetry/activation is part of the product. Follow [LAYERED_BUILD_PLAN.md](LAYERED_BUILD_PLAN.md) for the approved build order and remaining license-delivery, entitlement and expiry decisions. Offline signed licensing is a proposal, not an implemented feature. Public-repository source rights and commercial terms must be reconciled before release.

Superseding instruction: commercial licensing implementation and terms are deferred until after evaluation, not required for December. Source-license/provenance review remains necessary for publication. [IMPLEMENTATION_DEFAULTS.md](IMPLEMENTATION_DEFAULTS.md) supplies the latest proposed first integration, access, report, ingestion, vault and frontend/backend choices. No GrantSupport modification, external storage setup or deployment is authorized by the recommendations.

| Surface | User/purpose | Proposed priority |
| --- | --- | --- |
| HTTP API + OpenAPI contract | Existing applications in any language; stable auth/errors/idempotency/versioning | Core release |
| Web dashboard | Human operators; secure sessions, honest integrity status and export | Core release |
| Offline verifier CLI | Independently verify exported evidence with a trusted key/tenant/sequence | Core release |
| Self-hosted deployment | PostgreSQL 18, isolated signer, setup/backup/upgrade instructions | Core release |
| One client SDK | Convenient typed integration, retries/timeouts and complete example | After API stabilizes; language to choose from first real integration |
| Narrow MCP adapter | Let AI clients use authorized read/verify operations | Optional stretch after core/appsec gates |
| ChatGPT/Codex plugin package | Bundle onboarding/workflows and MCP connection for distribution | Later step; publication review/timing unguaranteed |
| More SDKs/framework plugins | Specific customer ecosystems | Demand-led follow-up |

Existing software can call the HTTP API directly. It does not require a framework plugin or MCP. An SDK improves developer ergonomics. MCP supplies AI-client tools. A plugin distributes installation/workflows. They are separate deliverables.

```mermaid
flowchart LR
    App[Existing application] --> API[Authenticated API]
    SDK[Optional SDK] --> API
    Web[Operator dashboard] --> API
    AI[AI client] --> MCP[Optional MCP adapter]
    MCP --> API
    API --> DB[PostgreSQL history]
    DB --> Signer[Independent signer]
    Signer --> Anchors[Protected checkpoints]
    API --> Export[Committed export]
    Export --> CLI[Offline verifier]
    Anchors --> CLI
```

Adapters reuse the same service policy; none writes directly to the database or implements separate integrity logic. Plugin packaging is not another security engine.

A first optional MCP adapter should expose scoped recent-event pagination, checkpoint status and verification. Any append tool needs separate write scope and idempotency. No edit/delete, arbitrary SQL, signer keys, key rotation or unbounded bulk exports. Sensitive data and malicious instructions can occur in event content; enforce minimization and trust boundaries in the server, not model descriptions.

Select protocol/transport for actual target-client compatibility, not newest release. Remote authorization adds work. [MCP architecture](https://modelcontextprotocol.io/docs/learn/architecture), [authorization](https://modelcontextprotocol.io/docs/tutorials/security/authorization).

OpenAI documents plugins as packaging skills and optional MCP dependencies. Marketplace publication/review is separate from writing an adapter. [Plugin packaging](https://developers.openai.com/plugins/build/plugins).

Recommendation: prioritize API, dashboard, PostgreSQL, independent verification, reproducible deployment and truthful challenge evidence. Add one SDK after tests pass. Treat MCP as optional; defer marketplace publishing, multiple SDK/framework plugins, billing and public signup. This is a scope judgment, not a measured estimate or December delivery guarantee.

No SDK, MCP server, protocol dependency or product plugin was installed/implemented for this proposal. Development plugins remain separate from customer-facing product integrations.
