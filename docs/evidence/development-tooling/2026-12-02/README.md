# Development tooling setup — 2026-12-02

Owner explicitly requested necessary hooks/MCP/plugins. Root prepared [requirements/acceptance](../../../DEVELOPMENT_TOOLING.md) before scripts/config, consulted official docs and installed CLI support, then implemented the smallest useful project-only setup. This is development tooling, not an Auditproof runtime feature or additional Phase3 security acceptance.

## What changed

- `.codex/config.toml` preserves the existing agents settings and adds the official public OpenAI documentation HTTP MCP. Only search_openai_docs/fetch_openai_doc are allowlisted; no bearer token, local repo/database tools or product telemetry.
- One inline Stop hook invokes scripts/codex_finish_check.py from Git root. It checks changed/untracked nonignored Go formatting and tracked whitespace without modifying files. Bound input1MiB, discovery output64KiB/command,256files/2MiB changedGo and3s/command;20s hook timeout. It requests one repair continuation, then emits a visible unresolved-check warning rather than looping. It is not a sandbox, full test run or evidence of release readiness.
- `make tooling-test` runs synthetic hook regressions; `make finish-check` runs the same read-only check manually and exits nonzero on findings. The CI draft includes tooling-test; no hosted run was performed.
- Integration inventory and current-state/evidence links distinguish configured, directly tested and automatically active states.

GitHub plugin discovery returned installed/enabled and was retained under project publication prohibitions. OpenAI Developers plugin discovery returned available/uninstalled; no duplicate plugin added. No Context7/browser/database/cloud-vault/scanner plugin was installed without a current capability need. Existing skill inventory is preserved. No global installation, config/trust/permission/model/concurrency change, new service, credential or customer-data transfer. Temporary synthetic Git repositories use throwaway commits; no project commit/push.

## Actual verification

[Live MCP probe](mcp-live-check.json), [commands/results](validation-results.json), [structural checks](structural-checks.json), [identified tooling sources](source-hashes.json), [hook test log](hook-tests.txt), [manual workspace check](working-tree-check.txt).

Installed CLI0.171.0-alpha.13.2 accepts exact candidate hook/MCP fields using strict-config overrides with app-server --print-startup-config; no server starts. Explicit MCP configuration override enumerates openaiDeveloperDocs. The public endpoint actually initialized (protocol2025-03-26/server1.0.0), listed tools and executed harmless public search/fetch calls. Probe retained only metadata/result sizes, no session headers or source/customer content. This proves endpoint operation, not automatic tool exposure in this conversation.

Ten final synthetic tests pass, covering clean/untracked/staged/unstaged/ignored files, syntax/whitespace, spaces/subdirectories, tracked type-change/untracked symlinks, input/output/file/byte limits, missing formatter/timeouts, configured filter refusal and an unexecuted filter marker, lazy-fetch env, valid JSON/manual nonzero status and repeat-Stop behavior. Git2.54.0 AppleGit157 supports no-lazy-fetch; the hook sets GIT_NO_LAZY_FETCH=1, disables fsmonitor/optional writes/externaldiff/textconv, ignores submodules and refuses executable clean/process filters before diffing. Returned summaries do not contain source lines or transcript/payload contents.

Independent finance_security_design_review reviewed requirements/source/tests read-only. Initial findings: missing T type changes, unbounded captured discovery and executable Git filters/partial-clone lazy fetching. Root corrected and added regressions; final rereview found no remaining blocker for this scope. Root additionally applied review's suggested submodule ignore and filtered renamed non-Go destinations. Reviewer ran no tests/probes/services. Original seven tests had passed before review exposed those gaps; final ten tests pass. No claim that initial coverage was sufficient or that reviewed code is a complete security enforcement boundary.

All48 prior identified application/crypto/finance/receipt/migration/module/web source hashes match the Phase3 receipt snapshot. No full Go/DB/browser test rerun or new product pass claim for this docs/config/Python-workflow task. Old evidence is preserved. Exact model/effort/token/cache savings unmeasured.

## Activation is still owner-controlled

Current default `codex mcp list --json` returns no servers; user config has no explicit trust record for this repository. Root did not forge trust or use --dangerously-bypass-hook-trust. Config parsing, direct script execution and raw MCP probes do not establish automatic invocation.

For local Codex: reopen the repository, review/accept project trust, inspect/trust this exact Stop definition with `/hooks`, then reload the client and confirm the docs MCP appears. New/changed hook hashes require fresh review. Local command-hook behavior is not claimed for cloud orchestration; use the supported client's settings. Manual Make targets are available immediately. Documentation queries leave the machine; never include customer records, private source dumps or secrets.

## Official sources and tooling provenance

- [OpenAI docs MCP](https://developers.openai.com/learn/docs-mcp): public documentation-only endpoint and configuration.
- [Codex hooks](https://learn.chatgpt.com/docs/hooks): Stop JSON, cwd, hash trust and continuation behavior.
- [Project config](https://learn.chatgpt.com/docs/config-file/config-advanced#hooks): trusted repo layers/inline hooks.
- [Git environment controls](https://git-scm.com/docs/git), [attribute filters](https://git-scm.com/docs/gitattributes): lazy fetch and executable conversion boundaries.

Root used installed openai-docs and plugin-management skills; independent reviewer had no write mandate. No third-party hook code, package downloads, broad MCP connection or product runtime dependency was introduced.
