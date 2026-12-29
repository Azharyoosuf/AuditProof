# AuditProof operator and reviewer handoff

Updated December28,2026. This is a navigation and responsibility checklist for people and agents, not a new installer, operating authorization or release sign-off. Use [current readiness](RELEASE_READINESS.md), [ordered setup](GETTING_STARTED.md) and [actual evidence](BUILD_EVIDENCE.md). No agent, Codex account or MCP is needed to operate AuditProof.

## Choose the workflow

| Workflow | Required inputs | Start here |
| --- | --- | --- |
| Verify an existing export offline | Matching `auditproof` executable, JSON evidence, independently supplied tenant/run/report identity, public keyring, policy digest and minimum cycle | [Financial verification](FINANCIAL_EXPORT_OPERATIONS.md), [report verification](REPORT_OPERATIONS.md). No database, AWS, private key, Go compiler or frontend service is required for this job. |
| Run the financial console | Matching source/runbooks and four target executables, PostgreSQL18, restricted logins, named people, TLS, isolated signing and approved retained storage | [Getting started](GETTING_STARTED.md), then [demo](DEMO_WALKTHROUGH.md). The source guide includes build steps; prebuilt binaries do not supply operator identities/configuration or the optional preparation helper. |
| Reproduce development checks | Go1.26.12, existing/download-authorized modules, Python3/make; Node and installed browser for their checks; separately approved fixtures | [Engineering standard](ENGINEERING_STANDARD.md), [toolchain](SECURITY_TOOLCHAIN.md). Follow AGENTS.md if acting as an agent. |

The Phase7.3 matrix is macOS arm64 and Linux arm64/amd64. Cross-builds are not platform runtime acceptance. Native Windows is not in that matrix; the Windows/WSL calibration handoff is a separate test workflow. Source checkout supplies migrations, embedded assets and runbooks; it does not supply the developer's ignored compiler/cache, cloud accounts, customer data, keys or configuration. No Node frontend server is needed. Legacy Compose is a reference, not retained finance/MFA bootstrap.

## Separate capabilities and private assets

| Operator or process | Capability/asset | Boundary and procedure |
| --- | --- | --- |
| Migration administrator | Private migration DSN | Apply schema009 using `auditproof migrate` under separately approved maintenance. Provision LOGINs separately; do not give runtime table ownership or direct history writes. [Migrations](DATABASE_MIGRATIONS.md). |
| API | Restricted application DSN, protected live policy, public trust configuration, TLS and (in required mode) MFA state key | Tenant comes from credentials. No signing private key, migration DSN, MFA-administrator DSN or publisher credentials. [Deployment](DEPLOYMENT_OPERATIONS.md). |
| Identity/MFA operator | Verified named people, restricted MFA-admin DSN, enrollment/recovery capabilities | Distinct person/principal assignments and independent identity verification are operator responsibilities. Required mode needs explicit configuration; hardened mode alone does not enable MFA. Capabilities are expiring secrets delivered separately from tokens. [Access](ACCESS_OPERATIONS.md), [MFA](MFA_OPERATIONS.md). |
| Signer | Restricted reader DSN, signer-only private key, protected journal and independently pinned public policy/history floors | Source-built signer validates history and produces signed public results. Schedule its bounded `sign` operation through an operator-approved supervisor; no automatic signer service is implied by starting the API. [Signer](SIGNER_OPERATIONS.md). |
| Publisher | Restricted publisher DSN and separate approved storage-publisher profile | Consumes public signer results, never signs. Retained writes require explicit confirmation/configured retention; storage setup is a prerequisite. [Publication](PUBLICATION_OPERATIONS.md), [vault](VAULT_AWS_SETUP.md). |
| Verifier/auditor | Read/verify capability and independently supplied public pins | No private signing key or write access is needed for offline verification. Bundle self-assertions are not independent pins. Export only to authorized recipients. |

No real DSN/token/key belongs in command history, repository files, screenshots, logs or the evidence pack. Use protected files/environment delivery as documented; command-line profile names are not access keys. Keep source configuration read-only for the API and signing custody outside its visibility. Separate accounts administered by one person do not prove independent custody.

## Execute and observe

Follow the setup order without skipping a failed prerequisite: tools/source identity → PostgreSQL migration/restricted roles → named identities/private paths/MFA → canonical public bootstrap inputs → approved storage/genesis publication → supervised API/signer/publisher → authenticated readiness → synthetic workflow. The optional `prepare-trust-inputs` source helper serializes public inputs; it is neither a signer nor a fifth runtime service. It is not bundled in the four-executable candidates.

Public health/process success does not establish retained readiness. For MFA-required human routes, token-only bearer access is denied; establish the documented MFA session rather than weakening auth to make a CLI probe pass. Confirm trustworthy current status, not just HTTP liveness. Writes and financial export must remain unavailable for missing/stale/inconsistent trust.

Use the [literal synthetic demo](DEMO_WALKTHROUGH.md), preserve accepted source/run IDs, and compare the exact oracle. A distinct reviewer must investigate/dispose/approve as permitted; review can leave unresolved amounts. Commit, retained publication, review approval and source truth are separate. Do not auto-approve or claim a professional audit opinion. A year2000 report needs a suitable existing capture; do not change clocks or manufacture retrospective captures.

## Stop and recover

Use the reviewed supervisor and [shutdown procedure](DEPLOYMENT_OPERATIONS.md#shutdown-and-exit-classification); inspect actual process exit and pending work, not only whether a stop command returned. Stop only owned/authorized services; retain customer history and protected journal/floors. Normal restart removes process-local browser sessions, not durable approvals, MFA revocations or accepted events.

Use [backup/restore](BACKUP_RESTORE_OPERATIONS.md) and [MFA recovery](MFA_OPERATIONS.md#recovery-and-partial-failures). Preserve the database/schema/global roles, signer key/journal, retained public pins/floors, vault/KMS access, protected policy/TLS and **separate MFA state key plus matching RP/origin/required-mode marker**. After restore, reconcile authentication epochs, counters, revocations and capabilities before opening intake. Use documented operator-verified recovery/re-enrollment when needed; do not hand-edit authentication state or enable token-only fallback. Arbitrary DB/key/policy rollback is not independently detectable by this application.

Test-fixture cleanup removes only its labelled container/volume/processes/private files; verify baseline inventories and preserve sanitized evidence. Customer recovery is never permission to delete accepted history, bypass retention, reuse a known-bad backup or reset trusted floors.

## Delivery and owner decisions

Current local build evidence is [Phase7.3](evidence/phase7/2026-12-28/artifacts/README.md). Those binaries remain unchanged, private and unfrozen. [Third-party notices](../THIRD_PARTY_NOTICES/README.md) are a separate prepared companion; the exact candidate directories do not yet contain them. The owner selected [MIT](../LICENSE) for AuditProof code, copyright 2026 Azhar Yoosuf Sadiq. Review/include applicable third-party notices and confirm distribution contents before publication. Prior license-pending records remain dated history.

The [submission checklist](evidence/SUBMISSION.md) identifies the repository, Evidence Pack and owner-published runnable release/setup links to supply. The pack is not an automatic transcript of every prompt; record only observable model/capability evidence. Recheck the actual organizer form at submission; no live URL, accessible release or successful submission is invented here.

Before public distribution, resolve the bounded [Phase7.4 privacy/provenance review](evidence/phase7/2026-12-28/operations/README.md), review history as well as current files, and decide the remaining acceptance gates. Historical planning copies/personal paths require owner disposition; ignore rules cannot remove committed copies. Root's local work does not grant publication or history-rewrite permission. The owner alone pushes, publishes and submits. The [Phase7.5 readiness handoff](RELEASE_HANDOFF.md) now records local deliverables and the withheld release/publication decision; it does not waive these gates.
