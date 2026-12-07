# Phase 3 first receipt increment — 2026-12-02

Owner authorized starting Phase3. This implements the receipt portion of3.1, not all of3.1 or Phase3. [Contract](../../../../PHASE3_RECEIPT_CONTRACT.md) was written and independently reviewed before implementation. Existing root crypto/checkpoint/event formats, DB migrations and runtime paths remain unchanged;39 previously identified source hashes match the Phase2 closure snapshot exactly.

## Implementation and ownership

Root authored `internal/receipts/receipt.go`, the contract, integration checks and this record. `finance_manifest_models` independently authored tests and literal fixtures. `finance_security_design_review` reviewed design/source/tests read-only, requested bounded base64 allocation and stronger authentic self-consistent rewrite/replay regressions; both changes landed. Final re-review reported no remaining source/test-design blocker within this scope. Reviewer ran no tests/services or vector regeneration. Root separately reproduced all vectors and ran the integration checks. Exact task model/effort/token telemetry is unavailable; names/roles are not model metadata.

The versioned per-event receipt binds domain/tenant, event sequence/count, event ID/head, predecessor envelope digest and trusted key ID. Ed25519 signs explicitly framed bytes; SHA256 commits the complete canonical signed envelope. Strict JSON/base64/size/context validation rejects alternate encodings. Bootstrap needs a signed genesis plus independently pinned digest. Advance checks signatures, full history/current pinned prefix and one-step continuity before extension or exact replay. No receipt wall-clock expiry is imposed: live freshness belongs to separately protected checkpoints/observations.

The cursor is an explicit caller-trusted in-memory precondition. It is not a persistent full accepted-state envelope or latest-state discovery mechanism. Key-ID→public-key mapping must be independently trusted and immutable here. Key rotation, authenticated signer request protocol, process/key isolation, durable cursor/checkpoint coupling, independent custody, vault retention and worker completion are not implemented by this package. Sign merely constructs a signature; it neither authorizes signing nor verifies source history itself.

## Executed checks and skips

[Actual command/results](results.json), [identified sources](source-hashes.json), [independent regeneration](vector-reproduction.json). Cached Go1.26.0, GOTOOLCHAINlocal, GOPROXYoff/GOSUMDBoff, isolated temporary compilation cache. Focused receipt race/coverage tests PASS (94.8% statements in this package only); full-package nonDB race, build, vet, module verification and six Node helpers exit0. No failed root test attempt in this increment. Gofmt/whitespace/source/link checks are recorded separately.

Full suite explicitly skips TestFinancePostgres, TestPostgresSeparateProcesses and TestPostgresIntegration because no disposable URL/service is present, plus standalone TestAppendProcessWorker as its helper-mode design requires. This is not a new realDB pass. Prior Phase2 DB evidence retains its own exact sources/results; no DB/runtime source changed here.

Tests cover independently pinned genesis, extension/replay, authentic wrong context/ID/head/count/predecessor/forks, rollback/gaps, malformed/overflow cursors, missing/truncated history, strict encodings/UTF8/base64/key bounds and direct oversized inputs. A self-consistent rewritten accepted prefix with recalculated hashes and an authentic new receipt still rejects against the cursor. Exact replay with damaged history or wrong trusted key rejects before returning success. These are protocol tests, not source-truth or capture-completeness proof.

Python standard-library framing/JSON/SHA plus existing OpenSSL4.1.0 independently regenerate two literal signed vectors, matching five retained files exactly. Only the public RFC8032 TEST1 synthetic seed is used; temporary DER is removed. No deployment keys or customer data. Literal head1 uses synthetic hash bytes0..31 and checks encoding/signature, while separate actual ledger fixtures check chain binding.

## Tooling questions and boundaries

Owner asked about MCPs/hooks while work continued. Root used the openai-docs skill and inspected actual project configuration/tool inventory. The manual helper failed DNS resolution; official web fallback confirmed lifecycle hooks and documentation MCP support in current docs ([hooks](https://learn.chatgpt.com/docs/config-file/config-advanced#hooks), [MCP](https://learn.chatgpt.com/docs/extend/mcp?surface=cli)). Dedicated docs MCPs and hooks remain unconfigured; no installed-client hook compatibility is claimed. Existing direct local reads and public documentation access cover this increment. No plugin/MCP/config/global/install changes, publication or customer data access occurred. The product has no development-MCP runtime dependency.

## Remaining gates

Next finish3.1 checkpoint-coupled accepted-state/freshness contracts and vectors, then3.2 signer separation/key lifecycle.3.3 needs selected independently administered customer storage with actual retention enforcement; no account/backend/duration/provisioning is invented or approved.3.4 durable leases/retries/completion/reconciliation and3.5 outage/fork/rollback/recovery review remain. The old filesystem checkpoint implementation is not silently upgraded by this package. No service, networked signer, DB fixture, external retention write, live key or commit/push was created. Full R1–R6/FIN, browser/restore/load/external security gates remain open.
