# AuditProof

**Trace financial records, record human review, and independently verify the resulting evidence.**

AuditProof is a customer-hosted audit-integrity application with invoice/payment reconciliation, an embedded dashboard, immutable report versions and an offline verifier. It connects recorded results to their source snapshots and review history. PostgreSQL 18 stores application data; signed commitments and customer-controlled retained storage support verification beyond the database.

[Public history and evidence redactions](PUBLIC_HISTORY_REDACTIONS.md)

[Runnable prototype](docs/PROTOTYPE_RELEASE.md) · [Architecture](docs/architecture/README.md) · [Get started](docs/GETTING_STARTED.md) · [Synthetic demo](docs/DEMO_WALKTHROUGH.md) · [Operator handoff](docs/OPERATOR_HANDOFF.md) · [Evidence Pack](docs/BUILD_EVIDENCE.md) · [MIT license](LICENSE)

> **Development candidate.** Local builds and scoped workflows have verification evidence. Complete retained-MFA installation, independent custody, final security/reliability/performance acceptance and publication remain open. See [release readiness](docs/RELEASE_READINESS.md).

![AuditProof overview showing an authenticated synthetic user, checkpoint status and PostgreSQL-backed history](docs/evidence/phase7/2026-12-27/local-runtime/mfa-authenticated.png)

*Actual dashboard capture from December 27, 2026: an empty local reference ledger after virtual-authenticator MFA login. Screenshots below use separate synthetic financial/report fixtures with test custody. They illustrate recorded UI states, not a live AWS deployment or final release acceptance. [Capture provenance and test boundaries](docs/evidence/phase7/2026-12-27/local-runtime/README.md).*

## What you can do

| Capability | What the operator receives |
| --- | --- |
| Preview and accept invoice/payment CSVs | Diagnostics, source digests and explicit acceptance of captured source snapshots. |
| Reconcile exact INR amounts | Deterministic paise calculations, exceptions, outstanding amounts and overpayments within the documented rules. |
| Record separate human review | Attributed proposals, reviewer dispositions and eligible approvals, with earlier history preserved. |
| Capture and issue reports | Scheduled captures, immutable report versions and explicit amendments. Report status remains separate from reconciliation approval. |
| Export and verify | JSON evidence and derived spreadsheet-safe CSV; offline financial/report verification using independently supplied public trust pins. |
| Restrict access | Named human/machine credentials, scoped roles, live policy checks and an explicit required-mode WebAuthn MFA option. |

The current financial input contract is structured invoice/payment CSV in INR. Follow the exact schemas and limits in [import operations](docs/IMPORT_OPERATIONS.md). A successfully recorded or approved result does not establish the truth or completeness of the underlying business records.

## The workflow

1. **Import:** a preparer uploads a CSV, checks the preview and confirms its digest before accepting the source. Preserve the returned source ID.
2. **Reconcile:** select accepted invoice/payment sources and an explicit period/payment cutoff. Inspect the computed amounts and exception targets.
3. **Review:** record proposals, then have a distinct authorized reviewer append dispositions and approve an eligible review state. Reviews do not rewrite source amounts; approval can retain unresolved differences.
4. **Publish:** the isolated signer and publisher establish the accepted checkpoint coverage. A database commit alone is not independently retained publication.
5. **Verify:** export evidence once its required history is covered, then verify the JSON offline against independently supplied tenant/run/report identity, public keyring, policy digest and minimum checkpoint cycle.

Reports add a separate capture/version workflow. A new schedule cannot manufacture a historical capture, and reconciliation approval does not approve a report. The [synthetic walkthrough](docs/DEMO_WALKTHROUGH.md) includes exact expected amounts and these boundaries.

## Dashboard views

### CSV imports

Preview diagnostics, explicitly accept the manifest digest and preserve the accepted source IDs for reconciliation.

![Invoice and payment import screen with CSV selection, preview and accepted synthetic source IDs](docs/evidence/phase7/2026-12-27/local-runtime/imports-desktop.png)

<details>
<summary>Mobile reconciliation and report permission states</summary>

<p>
  <img src="docs/evidence/phase7/2026-12-27/local-runtime/reconciliation-mobile.png" width="320" alt="Narrow reconciliation layout with accepted invoice and payment source ID inputs">
  <img src="docs/evidence/phase7/2026-12-27/local-runtime/reports-mobile.png" width="320" alt="Narrow report layout warning that session permissions changed and publication status must be refreshed">
</p>

The report capture deliberately shows a permission-change state: unavailable actions are disabled until the selected history/status is refreshed. These are captured responsive states, not a certification of every device or accessibility requirement.

</details>

## How the components fit together

```mermaid
flowchart LR
    UI[Embedded browser console] --> API[Go API]
    API --> DB[(PostgreSQL 18)]
    DB -->|Restricted reader| S[Isolated signer]
    S -->|Public signed results| P[Publisher]
    P --> V[(Customer retained storage)]
    V -->|Verified public trust| API
    API -->|JSON evidence| CLI[Offline verifier]
    Pins[Independent public trust pins] --> CLI
```

Deploy the API without access to the signing private key. Runtime business data stays in PostgreSQL; keys, public trust pins, signer journals and retained artifacts have their documented separate custody requirements. Customer-selected storage and protected current-state expectations are prerequisites for retained operation. See [architecture](docs/ARCHITECTURE.md) and the [security model](docs/SECURITY_MODEL.md).

The root Go package is reusable and standard-library-only, with v2-compatible [hash chains](chain.go), [Merkle proofs](merkle.go), [epoch commitments](epoch.go), [signed checkpoints](checkpoint.go) and [SQL guard generation](sql_guards.go). The application adds PostgreSQL and AWS adapters; financial rules sit above the reusable trust primitives. The module path is `github.com/azharyoosuf/auditproof`.

## Get started

Choose the job before provisioning anything:

| Job | Prerequisites |
| --- | --- |
| Verify an existing export | Matching `auditproof` executable, JSON evidence and independently supplied public trust/context inputs. No running server, PostgreSQL, AWS or private signing key required. |
| Run the complete financial console | PostgreSQL 18, four product executables, restricted logins, named people, protected keys/configuration, signer/publisher supervision, configured S3 Object Lock/SSE-KMS storage and the documented TLS/MFA setup. |
| Build or develop | Go **1.26.12**, Git and make; Python 3 for tooling checks and Node for frontend tests. The dashboard itself needs no Node service or npm build. |

The current build matrix is **macOS arm64, Linux arm64 and Linux amd64**. Linux cross-builds are not platform runtime certification. Native Windows is outside that matrix; the [Windows/WSL calibration handoff](handoff/windows-calibration/HANDOFF.md) is a separate testing workflow.

From the repository root, with the reviewed Go compiler installed on your PATH:

```sh
go version
GOTOOLCHAIN=local go mod download
GOTOOLCHAIN=local go mod verify
GOTOOLCHAIN=local make build signer-build publisher-build vault-build
```

Dependency download needs network access when the cache is empty. The build produces the API/offline verifier, signer, publisher and vault operator binaries under `bin/`. It does not provision a database, identities, keys or storage. The optional public-input preparation helper is built separately in the setup guide.

**Continue with [the ordered setup guide](docs/GETTING_STARTED.md)** for schema 009, separate database roles, identity/MFA enrollment, canonical bootstrap files and retained publication. There is no one-command retained-mode installer. The legacy Compose example is a reference, not a complete financial/MFA deployment.

### Verify financial evidence offline

Replace every uppercase value with an independently supplied expectation:

```sh
./bin/auditproof verify-financial \
  --bundle financial.json \
  --tenant EXPECTED_TENANT \
  --run EXPECTED_RUN_UUID \
  --keyring trusted-public-keyring.json \
  --policy-sha INDEPENDENT_POLICY_SHA256 \
  --min-cycle TRUSTED_CHECKPOINT_CYCLE
```

Use `verify-report` with `--report` for report evidence. Do not derive trusted expectations solely from the bundle being checked. See [financial export/verification](docs/FINANCIAL_EXPORT_OPERATIONS.md) and [report operations](docs/REPORT_OPERATIONS.md).

## Verification and current limits

Recorded evidence is scoped and dated:

| Area | Observed result | Evidence |
| --- | --- | --- |
| Local database/API/browser workflows | December 27: 61 selected Go cases, zero skips; finance/report Chrome flows, reference TLS and 33 recorded MFA checks/recovery. Separate fixtures; no combined retained-MFA production installation claim. | [Local runtime verification](docs/evidence/phase7/2026-12-27/local-runtime/README.md) |
| Build artifacts | December 28: 12 binaries across three targets, 42 checksums, metadata/content checks and native CLI smoke checks. Unfrozen and unpublished. | [Artifact verification](docs/evidence/phase7/2026-12-28/artifacts/README.md) |
| Release acceptance | Real retained setup/custody, final security/recovery/platform checks, B2 diagnosis and original longer workloads remain open. | [Readiness matrix](docs/RELEASE_READINESS.md), [final handoff](docs/RELEASE_HANDOFF.md) |

Runtime history remains bounded at **10,000 events / 16 MiB per tenant**; imports, reports and export paths have additional documented limits. Streaming primitives do not remove those whole-product bounds. B2 burst verification stopped before its final drain/durability checks; shorter F1/B1 observations are not a substitute for the original operating targets.

Commitment, independent retention, human review approval and source truth are separate properties. Administrators can destroy data or rewrite unanchored tails. Verification depends on protected external checkpoints/pins and recovery procedures; no proof establishes uncaptured events or authentic bills. Independent custody is not demonstrated by two accounts controlled by the same administrator. There is no mandatory vendor telemetry or vendor access to customer audit data.

For development checks, use the reviewed toolchain and required Python/Node tools:

```sh
make check
make frontend-test
make tooling-test
```

Database/browser/recovery suites require separately approved disposable fixtures and their documented opt-ins. Report actual skips and failures; historical passes do not certify a new candidate. [Contributor instructions](AGENTS.md) and [engineering standard](docs/ENGINEERING_STANDARD.md).

## Documentation

| Purpose | Guide |
| --- | --- |
| Install and operate | [Getting started](docs/GETTING_STARTED.md), [operator handoff](docs/OPERATOR_HANDOFF.md), [deployment](docs/DEPLOYMENT_OPERATIONS.md) |
| Import, reconcile and review | [Imports](docs/IMPORT_OPERATIONS.md), [reconciliation](docs/RECONCILIATION_OPERATIONS.md), [financial UI](docs/FINANCIAL_UI_OPERATIONS.md) |
| Reports and exports | [Schedules](docs/SCHEDULE_OPERATIONS.md), [reports](docs/REPORT_OPERATIONS.md), [financial evidence](docs/FINANCIAL_EXPORT_OPERATIONS.md) |
| Identity and trust custody | [Access](docs/ACCESS_OPERATIONS.md), [MFA](docs/MFA_OPERATIONS.md), [signer](docs/SIGNER_OPERATIONS.md), [publication](docs/PUBLICATION_OPERATIONS.md) |
| Recovery and assurance boundaries | [Backup/restore](docs/BACKUP_RESTORE_OPERATIONS.md), [security model](docs/SECURITY_MODEL.md) |
| Development evidence | [Codex Evidence Pack](docs/BUILD_EVIDENCE.md), [current project state](docs/PROJECT_STATE.md), [release handoff](docs/RELEASE_HANDOFF.md) |

## License

AuditProof's own code is licensed under [MIT](LICENSE), copyright 2026 **Azhar Yoosuf Sadiq**. Preserve applicable [third-party notices](THIRD_PARTY_NOTICES/README.md). A source license does not establish release readiness; publication and history/privacy cleanup remain owner-controlled.
