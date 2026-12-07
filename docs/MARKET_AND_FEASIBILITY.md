# Market and 30-day feasibility assessment

Community research update, 2026-12-01: [COMMUNITY_RELEVANCE.md](COMMUNITY_RELEVANCE.md) adds primary Reddit/Hacker News problem requests, counterarguments and verified adjacent repositories (including Settled and TamperTrail). Evidence supports competition relevance but does not establish buying intent. Self-hosting, hash chaining and offline verification already overlap existing offerings; proposed differentiation needs direct comparison and observed results, not uniqueness claims.

Research date: 2026-11-30. Planning/research only. No application code, services, installations, commits or remote writes in this task. External sources establish category evidence, not Auditproof product-market fit. Delivery judgments are conditional estimates, not measurements.

Subsequent owner decisions: annual customer-hosted license, weekly/30-day/calendar-year reports and protected per-head vault commitments; working target December 28 with December 29 contingency. See [current decision register](DECISIONS_AND_OPEN_ITEMS.md). The conditional scope estimates below predate the full vault/report additions and must be reassessed against actual Layer 0 contracts and developer availability; they are not a guarantee for the expanded scope.

Latest financial-first direction: [FINANCIAL_MARKET_RESEARCH.md](FINANCIAL_MARKET_RESEARCH.md) is the relevant domain-specific assessment. The general audit-log category findings below do not validate financial buyer demand. Delivery scope follows [FINANCIAL_RELEASE_PLAN.md](FINANCIAL_RELEASE_PLAN.md).

## Assessment

An established audit-log / verifiable-history product category exists. Auditproof is worth exploring as a focused self-hosted tool and a build-challenge project. Its current code is not release-ready, and neither demand for this exact product nor willingness to pay is validated. A tightly scoped self-hosted beta within 30 calendar days is plausible under sustained developer availability and stable scope; a mature enterprise service with broad integrations is not a responsible promise.

## Primary-source evidence

| Source checked | Observed fact | What it does and does not support |
| --- | --- | --- |
| [WorkOS product](https://workos.com/audit-logs), [pricing](https://workos.com/pricing) | Hosted application audit logging, viewing/export and streaming; lists $99/month per million events stored and $125/month per SIEM connection | Commercially offered category and concrete pricing units. Not verified customer count, realized revenue or our potential price. |
| [Retraced source](https://github.com/retracedhq/retraced) | Self-hosted audit-log service, searchable/exportable events, UI and Go/JavaScript clients; README includes Docker Compose setup | Self-hosting, an embedded UI and SDKs already exist. Do not claim our self-hosted deployment alone is unique; managed-service availability/pricing not verified. |
| [immudb documentation](https://immudb.io/docs/immudb/), [publisher examples](https://hub.docker.com/r/codenotary/immudb) | Database with cryptographic verification; publisher lists audit and companion-data use cases | Cryptographic history is an existing approach and can sit beside an existing application. Do not assume a competitor always requires replacing the primary database. Performance marketing not used as independently verified evidence. |
| [Tessera source](https://github.com/transparency-dev/tessera) | Go infrastructure for transparency logs, published checkpoints and witness support | Real engineering alternative for builders. Does not establish buyer revenue or demand for our packaging. |
| [Webflow audit-log documentation](https://help.webflow.com/hc/en-us/articles/46651794799891-Workspace-audit-log-API) | Enterprise audit API for security/admin events and integration with security tools | Evidence that audit functionality is an enterprise feature. No claim Webflow uses WorkOS or buys Auditproof-like cryptographic integrity. |
| [Codenotary bank case](https://codenotary.com/trustcenter-success-story-european-bank) | Vendor describes a regional-bank DevOps/audit deployment based on immudb | A vendor-reported adoption signal in an adjacent use case. Customer unnamed; not independently verified or a current revenue estimate. |

No reliable market size, adoption count for our exact niche, customer acquisition cost, conversion rate or Auditproof revenue forecast was established. Broad SIEM/compliance spending must not be treated as the addressable market for this product. Pangea's documented design is not used here as confirmed standalone commercial availability because its earlier product URL redirected during prior research.

## Best first customer hypothesis

An engineering/platform team with a PostgreSQL-backed application and recurring sensitive administrative actions, approvals or support-access changes, which wants to retain data control and produce an independently checkable audit export. Start with one real application/workflow the owner controls. Treat finance/healthcare/government enterprise procurement as possible future segments, not instant first customers or claims of compliance.

Candidate proposition: “Keep audit data in your infrastructure and produce portable evidence that committed history has not changed.” Explicitly state checkpoint trust and capture assumptions. No promise that administrators cannot destroy data, that every event is truthful, or that every relevant event was captured.

Distinctiveness must be proven through a combination of familiar PostgreSQL operations, a small deployment, reliable source capture, clear committed-versus-anchored state, and useful independent verification. Hashes, self-hosting, an API or AI/MCP support alone are not defensible differentiation. Validate whether users actually need tamper evidence or simply searchable/exportable logs; the latter may already be adequately served.

## Early market validation — proposed learning targets

During planning and the first implementation week, aim for five focused conversations with relevant engineering/security practitioners and two willing pilot testers. These are chosen learning goals, not statistically proven thresholds or observed demand. Do not contact anyone automatically; the owner chooses participants and authorizes outreach.

Ask about a recent audit/evidence problem, current workflow, ownership, frequency, consequence, existing tools and deployment constraints. Show an actual changed-history/offline-verification example when ready, rather than only describing cryptography. Seek permission to test one real integration using synthetic data and a concrete next step. Compliments and GitHub stars alone are not willingness-to-pay evidence.

If users only need a log viewer, simplify/pivot. If they need verifiable evidence but cannot operate a signer/trust boundary, investigate whether managed custody is a future service opportunity. Do not build hosted infrastructure before testing that need. Free public code plus paid support/managed operations is a possible model, not an approved price or established business.

## Current implementation evidence

Existing primitives and draft UI/storage provide a starting point, not a known percentage complete. Latest observed full build failed because HTTP code requires AppendChecked while the store lacks that method. Browser E2E, full application-security review, vulnerability scanning, clean release setup, restore drills and target Go 1.26 compatibility have not been established. The signer/checkpoint trust boundary also needs a design decision before strong security claims. Full-history append validation has scaling implications that need measurement.

## Conditional 30-day scope

Assumptions: one developer can work consistently on most days with Codex assistance, scope is agreed during the first two/three days, token/tool availability is sufficient, and an approved test environment is accessible. Available developer-hours are unknown; no probability or guaranteed delivery date is asserted. Additional agents help bounded work, but do not remove integration/review effort.

Ship only one self-hosted path: PostgreSQL 18, scoped reader/writer authentication, append API with idempotency and documented schema, dashboard, validated checkpoint custody/publication, committed-prefix export, offline CLI verification, one source-integration example, real tests and reproducible release instructions. Keep application security in core scope. Independently retain commitments under a stated trust boundary; do not silently defer that while claiming administrator-resistant integrity.

| Days | Proposed milestone | Acceptance / cut rule |
| --- | --- | --- |
| 1–3 | Use case, threat model, trust/capture design, contracts, environment and scope | Owner-approved plan; market conversations started; no implementation until gate |
| 4–10 | Working end-to-end append → checkpoint → export → offline verification | Builds and passes core/DB checks; one small real integration example. If incomplete, cut SDK/MCP extras immediately. |
| 11–17 | UI flows, source retry/reconciliation, authorization and adversarial cases | Reader/tenant boundaries, CSRF/session behavior, concurrent appends and tamper detection reproduced |
| 18–23 | Clean setup, failure/restore paths, bounded workload measurements and pilot feedback | Another person can run it; trust boundary and data-loss limits documented; fix critical findings |
| 24–27 | Scope freeze, independent review and release candidate | No new features; resolve release-blocking integrity/appsec issues |
| 28–30 | Reproduce release setup, finalize evidence and handoff | Real owner-published runnable release when ready; no fabricated completion for deadline |

After owner approval, use reviewer/implementer/tester lanes with separate work areas/fixtures and serial integration. Do not try to run all twelve roles continuously. If available work is occasional evenings/weekends rather than sustained days, shrink to a verifier/library plus minimal dashboard, or revise the date; this cannot be a reliable 30-day estimate without the time budget.

## Explicitly deferred

Public multi-customer SaaS, signup/billing, identity platform/SSO, many SDKs/framework plugins, marketplace distribution, broad MCP write tools, Kubernetes/multi-region deployment, SIEM replacement, compliance certification and enterprise SLAs. One SDK is optional after the core gates pass. A narrow MCP demonstration is lower priority than clean setup, security and evidence.

## Definition of a successful beta

An independent tester can install it without owner secrets, capture a sample event reliably, observe committed/anchored state, receive correct permission denials, demonstrate changed committed history is detected, export only committed evidence and verify it offline with independently trusted inputs. The release identifies limits, supported workload and recovery procedure, and has no unresolved known critical integrity/authentication issue. No claim of external security certification or universal production readiness.

Recommendation: proceed with the focused beta and lightweight customer validation. Do not commit to the full integration/platform vision or claim a proven business yet. This research does not authorize implementation or publication; all agent pushes remain forbidden.
