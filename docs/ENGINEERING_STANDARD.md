# Engineering workflow and design principles

Owner-defined standard, recorded 2026-12-01 (Asia/Kolkata). Guiding approach: **design-first, quality-driven, verification-oriented development**. Apply throughout Auditproof's layered build plan. The owner also intends this approach for subsequent engineering projects; those projects must record it in their own instructions. This repository does not change global agent settings or authorize work elsewhere.

## Workflow

1. **Understand requirements** — Define the problem, expected behaviour and constraints.
2. **Analyze and design** — Identify dependencies, architecture, interfaces and alternative approaches.
3. **Anticipate failures** — Consider edge cases, security risks, bottlenecks and failure scenarios.
4. **Design test cases** — Establish expected results and acceptance criteria before implementation.
5. **Implement** — Write independently, collaborate with AI or delegate appropriate components to agents.
6. **Verify and validate** — Test correctness, performance, security and reliability.
7. **Document** — Record decisions, implementation details, actual test results and limitations.

Documentation starts with requirements and is maintained at every step; step 7 reconciles the final record rather than postponing documentation until the end. Relevant evidence from verification may require revisiting requirements/design and repeating affected checks. Scale detail to the risk and size of the change; do not create ceremony or redundant tests for trivial edits.

## Explicit phase checkpoints from3.5 onward

Owner reaffirmed2026-12-04: visibly follow **plan → execute → test** for each authorized subphase, preserving the more detailed workflow above.

1. **Plan:** identify what already works with source/test evidence, what remains incomplete or deferred, and what this increment will change. Establish interfaces, failure/security cases, dependencies and acceptance tests before affected implementation. Share a concise plan; do not treat an old test pass as verification of new code.
2. **Execute:** implement the bounded increment, delegate independent work when useful, and integrate under one owner. Update decisions as work proceeds; revise the plan explicitly when findings change scope.
3. **Test:** run focused checks and applicable real-system tests, fix findings and retest, then run the required material integration gates. Record actual commands/results, skips, failures, deferred guarantees and readiness in the Evidence Pack before reporting completion.

This is the existing design-first method made explicit at each subphase, not a replacement for threat analysis, independent review or ongoing documentation. It grants no extra service/provisioning/publication permissions and does not waive deferred acceptance checks.

## Principles

| Principle | Agreed meaning |
| --- | --- |
| Separation of concerns | Each module has clearly defined responsibilities. |
| Loose coupling | Minimize unnecessary dependencies. |
| Fault isolation | Prevent failures from spreading unnecessarily. |
| Graceful degradation | Unaffected functionality continues operating. |
| Security by design | Consider security before implementation. |
| Testability | Design components that can be independently tested. |
| Observability | Make internal behaviour and failures measurable. |
| Documentation | Maintain documentation throughout development. |
| Performance | Measure before optimizing. |
| Traceability | Connect requirements, implementation and verification. |

## Application to Auditproof

- Graceful degradation must preserve security invariants. A report-service outage may leave existing verified history readable; an unavailable vault cannot produce anchored success. Missing/invalid/stale required trust inputs must deny affected operations under the agreed policy. Never bypass authorization or integrity verification to maintain availability. Explicit stored/pending/unavailable states are part of the contract.
- Fault isolation and loose coupling do not require microservices or extra infrastructure. Use clear Go interfaces, bounded workers and least-privilege processes where trust boundaries require them. Database/vault handoff remains explicitly non-atomic across those systems.
- Observability must not expose credentials, keys or sensitive event payloads. Report bounded metrics, backlog/anchor age, error states and diagnostic identifiers with appropriate access controls.
- Trace each material requirement to a stable ID, responsible layer/module, expected test outcomes, identified source revision, observed verification artifacts and any unresolved limitations. Link failures to fixes and retests without erasing previous results.
- AI assistance and agent delegation do not transfer accountability. Assign bounded responsibilities, one writer per file and independent review for material security/correctness boundaries. Do not describe internal agent review as external certification.
- The six gates in [RELIABILITY_ACCEPTANCE.md](RELIABILITY_ACCEPTANCE.md) remain mandatory: crash recovery, transactional correctness, concurrency safety, idempotency, backup integrity and independent security verification.
- Follow [LAYERED_BUILD_PLAN.md](LAYERED_BUILD_PLAN.md) for dependency order and [BUILD_EVIDENCE.md](BUILD_EVIDENCE.md) for actual results. An approved method or planned test is not passing evidence and does not itself authorize implementation. Current user phase authorization governs execution; remote publication remains owner-only.
