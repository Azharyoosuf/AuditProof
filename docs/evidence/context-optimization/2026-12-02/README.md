# Codex context optimization — audit and implementation

2026-12-02 (Asia/Kolkata). Owner requested audit/proposals first, then approved implementation with "ok go" and asked to continue after a reviewer usage-limit failure. Scope is repository guidance/navigation/role prompts only. No product code, tests, migrations, dependencies, pinned skills, MCP connections, concurrency/model/sandbox settings or global configuration changed in this task. No commits/pushes or application services.

## Findings and changes

Root instructions mixed stable safeguards with frequently changing authorizations/results. Eleven roles repeated stale planning-only restrictions and broad mandatory reads. Phase/evidence navigation accumulated contradictory superseding status paragraphs. The skills use on-demand bodies already; their total file size is not automatically injected startup context. No repository/global MCP server entries were found in inspected configurations; platform apps are a separate tool surface.

- Root AGENTS.md now contains permanent authority, architecture, security, verification and Evidence Pack rules. Current progress/consumed approvals moved to PROJECT_STATE.md, with task-specific links instead of mandatory full-history reads.
- Twelve role TOMLs retain names/descriptions and ownership; remove shared historical boilerplate and use concise task/state handoffs. Specialized skills load by actual need. No automatic agent spawning, new model defaults or recursive delegation.
- ROLE_PERMISSIONS/INTEGRATIONS retain the role/tool inventories, privileges and provenance, with historical details available on demand. Vendor skill files/licenses/hashes were not edited.
- PHASE_PLAN/BUILD_EVIDENCE retain governing gates and all evidence-index entries; source/current state and immutable increment results are distinguished. Earlier instruction/navigation text is preserved exactly in [instructions-before.json](instructions-before.json), not deleted or treated as current authority. No nested AGENTS.md files were added.
- Development guidance favors targeted searches/reads, bounded outputs, focused checks during edits and full required regression gates at integration. Independent review and security/financial/R1–R6 coverage remain mandatory.

## Measurements and validation

[metrics.json](metrics.json) records exact before/after bytes/words, not tokenizer counts. Root instructions:8032→4517 bytes; twelve role files combined:16392→8588 bytes. The old explicit root+four-document read bundle was41387 bytes; the new routine root+state entry is7688 bytes, with security/design material still loaded when relevant. These different loading policies are not a guarantee that every task reads only that amount.

[validation.json](validation.json) records actual checks: TOML/metadata identity, local Markdown targets, preserved product/skill/config hashes, preserved earlier evidence, no-push/service/security requirement coverage, whitespace and installed CLI strict startup validation. [protected-before.json](protected-before.json) identifies the112 protected pre-existing files. Old logs/hashes/failed attempts remain unchanged; activity/validation history receives append-only entries for this cleanup.

Installed CLI:0.171.0-alpha.13.2. `codex app-server --strict-config --print-startup-config` validates startup requirements and exits without running the server; it succeeded with the existing nonfatal PATH-alias warning. CLI cannot use strict-config with every subcommand; an earlier `features` attempt rejected that flag. No settings were added to work around this. Validation does not prove fresh-client activation of every role or any hosted/model behavior.

Root authored changes. `context_safeguard_review` used a minimal-context read-only assignment to compare before/after safeguards. Initial reviewer turn hit a usage limit; after owner said continue, one retry completed and reported no blockers/lost safeguards. It performed no edits, services or runtime validation. Exact inherited model/effort telemetry is unavailable. Root independently checked structural results and preservation hashes.

Automatic approval review rejected a proposed temporary deletion of INTEGRATIONS.md as inventory-loss risk. No deletion occurred. Root replaced that proposal with approved in-place edits preserving inventory/safety and the exact pre-change snapshot; nothing remains blocked by that rejection. No approval controls were weakened or bypassed.

## Cache opportunities, trade-offs and limits

Keep permanent instructions/tool configuration stable, append task information in normal conversation/state reads, and avoid needless model/effort churn. Reuse related context; give independent tasks minimal sufficient scope/authority/interfaces/checks. A one-time prefix change is necessary for this cleanup; subsequent state updates need not rewrite root rules.

Native caching is client/service-managed here. Stable prefixes improve eligibility, not a guaranteed cache hit; breakpoints/settings/platform instructions also matter. No unsupported TOML cache keys, API caching parameters, external caches or reduced instruction/context limits were introduced. No cache-hit/latency/token/cost improvement was measured. Actual task content, platform tools and client overrides remain outside repository control.

Fewer repeated reads and contradictions should improve development efficiency; maintaining a short current-state page and following relevant links is the trade-off. API cached-input prices and Codex subscription usage limits are distinct; no proportional quota improvement or token-saving percentage is claimed. No API keys/account/session usage logs were examined for benchmarking. No new product tests were run for this documentation/configuration-only task; earlier product results retain their own source identity.

Official references checked for this audit: [AGENTS discovery](https://learn.chatgpt.com/docs/agent-configuration/agents-md), [configuration keys](https://learn.chatgpt.com/docs/config-file/config-reference), [skill progressive disclosure](https://learn.chatgpt.com/docs/build-skills), [subagents](https://learn.chatgpt.com/docs/agent-configuration/subagents), [API prompt caching](https://developers.openai.com/api/docs/guides/prompt-caching), [Codex plan usage](https://help.openai.com/en/articles/11369540-using-codex-with-your-chatgpt-plan). They establish mechanisms/supported configuration, not measured savings in this project.
