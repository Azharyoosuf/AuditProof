# Sanitized publication preparation

Observed December 29, 2026; Codex prepared an isolated local publication copy. The original repository and working files were preserved. This is publication preparation, not final product acceptance.

## Observed checks

- A pinned, task-local git-filter-repo v2.47.0 installation was reviewed and first exercised on a disposable two-commit synthetic repository. No global installation or settings changed.
- Five real development commits and one current-work checkpoint were filtered. Exact tree comparison checked 9,489 retained entries across these six commits; 1,577 non-document entries stayed byte-identical. Original historical messages, authorship and dates were preserved. The final documentation commit is separate.
- All 2,474 reachable blobs (44,433,726 bytes before this final documentation addition) passed the targeted privacy checks. The three known private proposal blobs were absent, including direct object lookup. All retained PNG bytes matched the four owner-approved image hashes; the current tree retained ten exact duplicate paths. Other captures were withheld.
- All 875 current JSON files parsed. Git object consistency passed, with one main branch, no remote, no replacement/backup refs and no alternate object store.
- The 3,383 original Git-eligible working files, original HEAD/refs/index/config were unchanged after filtering. Private originals and backups remain excluded from the publication tree.
- Gitleaks 8.30.1 default rules ran with redaction and inline allowances disabled. History returned 1,962 candidates and the current tree 1,677, both exit 1. Review classified all as file digests, module checksums, public Go commit/advisory URLs, two synthetic SigV4 test values and one prose match; no unclassified candidate remained. This is a reviewed scan result, not a scanner exit-zero or an absence-of-secrets guarantee.
- Independent read-only reviews covered filtering safety and resulting privacy checks. Internal agent review is not external certification. No application/database/browser/recovery/load tests ran for this docs-only sanitation.

The linked [public source manifest](source-manifest.json) identifies the non-document files after preparation. It is a new identity record, not a rewrite of historical evidence hashes. Read [redaction consequences](../../../../PUBLIC_HISTORY_REDACTIONS.md) before interpreting historical hashes, source IDs or omitted capture references.

The final documentation also passed the repository finish-check, Git whitespace check, six transformation safety tests and 61 selected documentation/image links. These structural checks do not exercise application behavior.

## Remaining boundaries

The four images were owner-approved following local visual review. Unreviewed image pixels were excluded. Exact/pattern matching cannot guarantee semantic confidentiality. Open product acceptance gates in [release readiness](../../../RELEASE_READINESS.md) remain open. The agent performed no push, remote write, visibility change, service startup or cloud operation.
