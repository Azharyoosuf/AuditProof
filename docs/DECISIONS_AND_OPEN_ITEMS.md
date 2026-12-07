# Decisions, reporting and vault contract

Updated 2026-11-30 (Asia/Kolkata). The owner stated that the discussed decisions are finalized and requested a documentation audit. Product direction and the layered method are settled below. Concrete configuration/contract choices remain explicitly identified; agreement on direction is not implementation evidence or permission to resume coding during this planning session.

Latest steering: commercial licensing is deferred until after evaluation; remove license issuance/enforcement, pricing and expiry decisions from the December build gates. Owner now prioritizes finishing by December 29 and reports evaluation December 29/30; organizer schedule is not independently verified. [IMPLEMENTATION_DEFAULTS.md](IMPLEMENTATION_DEFAULTS.md) proposes concrete access/integration, reporting, ingestion, vault and lightweight-stack choices; recommendations await agreement where indicated.

This document supplies the latest product decisions to LAYERED_BUILD_PLAN.md, PLANNING_TRACK.md and SECURITY_MODEL.md. Earlier proposals remain historical where this document explicitly supersedes them. No implementation acceptance gate has passed merely through this approval.

## Settled direction

Current reconciliation-only detail: [FINANCIAL_IMPLEMENTATION_CONTRACT.md](FINANCIAL_IMPLEMENTATION_CONTRACT.md) supersedes earlier possible-finance, generic-source and tax-aware proposals. User requested closure of the remaining planning defaults on Dec 1; the addendum supplies schemas, exact money, allocation/cutoff, review/storage and literal expected fixtures. Concrete independent vault access/retention enforcement, version pinning and phase-specific vectors remain later acceptance gates, not invented completed provisioning. No accounting writeback or tax engine.

Latest scope decision: finance is the primary product, superseding the earlier general-purpose multi-domain direction. [FINANCIAL_RELEASE_PLAN.md](FINANCIAL_RELEASE_PLAN.md) proposes bounded invoice/payment reconciliation, new modules/acceptance cases and revised dates. It is a targeted scope replan before dependent implementation, not evidence the finance functionality already exists or fits the old estimate unchanged.

Owner clarified the broader purpose after Phase 1: [PRODUCT_SCOPE.md](PRODUCT_SCOPE.md). Financial reconciliation is a possible domain audit module over the generic evidence/integrity core; the existing plan does not implement reconciliation just by storing bills/events. Detailed financial/document requirements and December scope changes need explicit review before dependent implementation. Prior audit-log community research is not validation of a reconciliation business.

| Decision | Contract |
| --- | --- |
| Delivery/business | Annual customer-hosted license with yearly renewal; customer controls database, events, keys and infrastructure. No vendor audit-data access or mandatory runtime telemetry/activation. |
| Scope | Go service, PostgreSQL 18, bundled dashboard, stable application API, independent checkpoint/vault custody, evidence export, offline verifier and one reliable source integration. Commercial licensing implementation deferred. Preserve the reusable cryptographic library. |
| Workflow | Layer 0 contract first; then integrity, database, custody, API, integration, evidence, dashboard and release. Security and independent review apply at every applicable layer. No random implementation or gate bypass for the deadline. |
| Reporting | Calendar-week reports, consecutive 30-day reports, and calendar-year reports January 1–December 31. A calendar month is not a 30-day period. Calendar-year reporting is not a claim about every jurisdiction's tax year. |
| History lifecycle | Continuous tenant history across report boundaries, calendar years and license renewals. Reports do not reset/delete history. Retention is a separate customer-controlled policy. |
| Retention authority — owner decision, 2026-12-01 | The customer business owner or their explicitly authorized administrator selects retention duration. No vendor-imposed one-year expiry or linkage to license renewal. Configuration must state coverage for source imports, history/reports, independent commitments and backups; audit policy changes. Existing storage-enforced locks cannot be shortened through an application setting. Expiry makes data eligible for a separately designed archive/purge process, not automatic rewriting/deletion of chain records. Explain verification limits after evidence expiry; implementation and acceptance tests remain pending. |
| Vault | Compact signed commitments for each head advance, protected independent custody, restricted identities, encryption where needed, storage-enforced retention and independent verification. Hidden paths or binary encoding are not security guarantees. |
| Recovery | Compact commitments detect disagreement; recoverable full event archives/backups are separately required. Hashes cannot reconstruct events. |
| Release target | Owner needs completion by December 28 or 29, 2026. Working target December 28, contingency December 29; supersedes the earlier December 30 owner target. Feasibility remains conditional; unresolved critical security defects cannot be waived by a date. Organizer workshop-based deadline remains unverified. |
| Deferred | Public multi-customer SaaS, hosted billing/signup, multiple DB engines, many SDKs, marketplace plugins, product MCP, Kubernetes and multi-region infrastructure. Separate distributed caching is not required for the initial release. |
| Publication | Agents may only make authorized local commits; agents never push or publish branches through APIs. Owner handles remote publication. |

## Reporting behavior

One append-only history supports all reporting windows. Proposed exact defaults needing confirmation: Monday-to-Monday calendar weeks in a customer-selected timezone; consecutive 30-local-calendar-day periods beginning at an explicit start date; annual windows beginning January 1. Internally store canonical UTC timestamps and use explicit inclusive-start/exclusive-end boundaries. Timezone/calendar calculations must handle leap years and clock changes; 30 calendar days are not universally 720 elapsed hours.

Capture source-reported action time separately from server receipt time if business-time reporting is required; caller-supplied action time must never override server-controlled chain ordering/receipt context. Choose which time drives each report before implementation. A source timestamp is a claim, not trusted wall-clock evidence.

Reports bind tenant, immutable report/version ID, type, timezone, exact boundaries, selection/schema version, source watermark, covered sequences/checkpoints, generation time, totals and verification status. Include backlog, unanchored records, known capture gaps and late arrivals. Empty periods and missing report jobs must be distinguishable. Never label a report complete merely because its included records verify.

Issue reports as immutable artifacts. Later corrections create a new version referencing the old report; late events do not silently rewrite already issued reports. Machine-readable signed manifests/evidence are authoritative inputs to verification; readable downloads render those inputs. PDF presentation is optional and must not displace working machine verification.

Per-event inclusion proofs show membership, not completeness of a filtered report. Initially an offline verifier can verify the committed history needed for the period and independently recalculate filtering/totals. Compact range/completeness proofs require a separately reviewed design. Full-year fixtures can test date boundaries and scaling but are not evidence of a year in production.

Scheduler jobs must be durable, retry-safe and catch up after downtime. Bind a report to a fixed source/checkpoint snapshot so reruns cannot silently select different inputs under the same ID. Decide finalization delay, late-arrival handling, timezone changes, first partial periods and report delivery below. No emails or external delivery have been configured or authorized.

## Vault behavior and limits

For each chain head advance retain a signed receipt binding schema/version, tenant/chain ID, monotonically ordered sequence/count, head hash, predecessor receipt commitment and signing-key ID. Periodic Merkle checkpoints can support efficient proofs over the same history. Separate vendor license keys, customer signing keys and encryption keys; do not invent cryptographic algorithms or mix purposes.

The API does not hold the signing private key or vault-delete/admin permissions. Separate signer, publisher, verifier and customer recovery identities by least privilege. Protected copies and a trusted latest-accepted checkpoint/receipt state must survive compromise or rollback of the database host. A directory or read-only mount on that same administrator-controlled host is not an independent boundary.

Use version-specific, storage-enforced write-once retention with a stated administrative threat model. A customer-owned storage backend is still to be selected. Object-lock examples illustrate capability, not a mandate to buy a cloud service. Do not claim all similarly named implementations/modes have equivalent administrator resistance. Test retention and rollback behavior on the selected backend.

Database commit and external publication are separate durable steps. Track stored, pending anchoring, anchored, failed and verification-unavailable states. Only report anchored after verifying the required signed receipt is durably retained under the configured protection. Use a durable publication queue/outbox plus stable IDs, idempotent retries and reconciliation; failure injection must cover every crash boundary. Exact successful-response and outage policies remain to be chosen. A PostgreSQL outbox does not protect records from an administrator who removes them before any independent receipt exists.

Receipt-per-head is the agreed direction; batching may package multiple individually identifiable receipts but must not silently introduce a weaker acknowledgement guarantee. Specify latency/backlog limits and benchmark operation counts and storage overhead before promising scale. Separately retained latest-state references are needed because signatures/retention alone do not stop an attacker presenting an older valid snapshot or hiding newer versions.

Store full event archives separately from compact commitments when recovery is needed. Compress bounded event batches before encryption; verify signatures/commitments and enforce decompression limits. Hashes/signatures are not expected to compress well. Do not use secret formats, compression or encryption as a substitute for immutable retention. Define the signed bytes, encrypted envelope, manifest and ciphertext/plaintext commitment relationship before implementation.

Customer-controlled recovery procedures must be documented and tested. Key loss, signer compromise, storage outage/retention expiry and host destruction need explicit handling. Neither the vendor nor the software can guarantee detection if an attacker controls all records, signing authority and every independent trust reference. Evidence establishes committed content, not truth/completeness of uncaptured business activity.

## Choices still required

Subsequent owner request produced proposed numeric/environment/interface defaults in [REQUIREMENTS.md](REQUIREMENTS.md), [IMPLEMENTATION_CONTRACT.md](IMPLEMENTATION_CONTRACT.md) and [MEASUREMENT_PLAN.md](MEASUREMENT_PLAN.md). Use these instead of asking the owner to invent engineering targets; approve/revise them against actual measurements. They do not fabricate actual hardware, select irreversible retention, supply missing customer storage access or claim a proven SLO.

These are bounded implementation/business choices, not a reopening of product direction. Do not infer unspecified values from the owner's general approval.

| Choice | Recommended next action / boundary |
| --- | --- |
| Customer vault environment | Select one backend and demonstrate its actual retention mode, independent administration, credentials and recovery. Do not claim a local-only substitute has the same guarantee. |
| Acknowledgements and failure policy | Agree whether successful ingest waits for per-head anchoring or returns an explicit stored/pending result; set timeout, stale-anchor, backlog and vault-outage policies. No false anchored success. |
| Reporting configuration | Confirm timezone, week start, first 30-day boundary, report time basis/finalization delay, late-event amendments and dashboard/download delivery. Annual Jan–Dec is settled. |
| Access model | Set individual operator identities versus shared service credentials, permission matrix, export privileges, session expiry and revocation behavior. No custom identity platform by default. |
| First source/capture contract | GrantSupport is a separate reference project, not an integration requirement. Recommend a standalone synthetic sample app to validate the generic contract; real source choice remains independent. Specify authenticated submitter attribution, durable source outbox and reconciliation. |
| Licensing terms — deferred | Price, entitlement unit, support/updates, renewal and expiry behavior are post-evaluation work, not December blockers. Existing source-license/provenance suitability still needs publication review; no automated license enforcement is required now. |
| Data protection and retention | Identify fields allowed, sensitive-data exclusions, archive/receipt retention, TLS/key custody, encryption layers and key recovery. Annual reporting does not mean delete after one year. |
| Capacity and recovery | Agree expected event rate/yearly volume, payload size, latency and anchor-lag ceilings, acceptable data loss and restore time; measure before choosing cache/partitioning/incremental indexing. |
| Build environment/format contracts | Confirm supported Go/tool/dependency versions and disposable test environment; freeze event/receipt/export formats and migration compatibility after reviewing the existing draft. PostgreSQL major 18 is settled. |

## Evidence and implementation status

Owner requirement 2026-12-01: all six [reliability and independent-verification gates](RELIABILITY_ACCEPTANCE.md) are mandatory for release. This settles the requirement, not its implementation or results. Recovery/workload/acknowledgement parameters above still need concrete values before judging quantitative acceptance.

December 1 Phase 1 status: the partial ledger.Store.AppendChecked now compiles under installed Go 1.27.4 and cached 1.26.0 after isolating the build cache. Vet/race checks pass for executed tests; initial DB skips are preserved. Separately approved disposable cached PostgreSQL 18.6 tests pass the existing Append cases; checked-append SQL semantics, durable publication and full security/recovery/performance gates remain unverified. See PHASE1_BASELINE.md, PHASE1_CONTRACT_DECISIONS.md and evidence/VALIDATION.md. GrantSupport source review is unrelated to this product's runtime readiness.

Keep the first release narrow. Resolve the custody and acknowledgement contracts before building reporting polish. Demonstrate denial of ordinary mutations, detection of privileged anchored changes, rollback rejection, durable publication retries, report recomputation and offline verification. Start further implementation only after explicit owner instruction and a reviewed Layer 0 contract.

## Previously checked primary references

- [OWASP ASVS](https://asvs.owasp.org/): application-security verification requirements, not certification of this project.
- [PostgreSQL privileges](https://www.postgresql.org/docs/18/ddl-priv.html) and [role attributes](https://www.postgresql.org/docs/18/role-attributes.html): runtime restrictions and administrator limits.
- [Transactional outbox](https://docs.aws.amazon.com/prescriptive-guidance/latest/cloud-design-patterns/transactional-outbox.html): reliable delivery across separate durable systems.
- [Object Lock](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html) and [administrative considerations](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock-managing.html): example protected retention and mode-specific limits.
- [OWASP cryptographic storage](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html): standard cryptography and key separation.
- [RFC 9162](https://www.rfc-editor.org/rfc/rfc9162.html): transparency-log concepts; Auditproof does not claim protocol compliance or that this experimental RFC certifies its design.
