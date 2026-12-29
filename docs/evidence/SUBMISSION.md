# Submission checklist

Updated December 29, 2026 after a bounded submission preflight. The [organizer page](https://www.geeksforgeeks.org/build-with-codex-access-code) was rechecked: an accessible public GitHub repository with history/AGENTS.md, a Codex Evidence Pack and a live URL or runnable release are required. The deadline is relative to the participant’s workshop; the owner’s workshop date is not verified here. The linked Google Form remains inaccessible through the review tool, so current form fields need manual confirmation. No form was filled or submitted.

This is a submission-preparation checklist, not organizer approval or production release acceptance. The [readiness matrix](../RELEASE_READINESS.md) and [release handoff](../RELEASE_HANDOFF.md) retain the open engineering gates. The owner controls visibility changes, release publication and form submission.

## Links and deliverables

| Item | Checked status / next action |
| --- | --- |
| Repository and real history | [AuditProof](https://github.com/Azharyoosuf/AuditProof) contains the sanitized development history and authorized updates. GitHub metadata still reports **private**. Public access required by the challenge is not yet enabled. |
| Contributor instructions | [AGENTS.md](../../AGENTS.md) is present with project workflow and safety boundaries. |
| Codex Evidence Pack | [BUILD_EVIDENCE.md](../BUILD_EVIDENCE.md) links actual lifecycle work, implementation ownership, decisions, results, failures, regressions and reviews. Unknown model/reasoning/token metadata stays unknown; no automatic full-prompt transcript or organizer-certified template is claimed. |
| Runnable result | No GitHub release was listed in the read-only check, and no live deployment URL is supplied. Provide a matching runnable release/setup link or live URL before submission. The older twelve local binaries predate the dependency patch and must not be represented as updated artifacts. |
| Setup and demo | [Fresh-checkout setup](../GETTING_STARTED.md), [synthetic walkthrough](../DEMO_WALKTHROUGH.md) and [operator handoff](../OPERATOR_HANDOFF.md) are present. Separate observed local workflows do not establish a complete retained-MFA clean installation. |
| CI | Read the final submission revision’s [Actions status](https://github.com/Azharyoosuf/AuditProof/actions). The dependency fix passed hosted security, all24Go packages and frontend checks; the earlier hook-test environment failure and its deterministic correction are preserved in [BUG-095 evidence](ci-hook-isolation/2026-12-29/README.md). Local tests do not substitute for the subsequent hosted run. |
| Privacy and screenshots | [Sanitized-history disclosure](../../PUBLIC_HISTORY_REDACTIONS.md) explains removed known private proposals, normalized paths, changed historical identities and withheld images. Only four owner-reviewed screenshot images were retained. Original private material remains device-only. Bounded checks are not a universal confidentiality guarantee. |
| License and notices | Owner-selected [MIT](../../LICENSE), copyright 2026 Azhar Yoosuf Sadiq. [Current notices](../../THIRD_PARTY_NOTICES/README.md) include the updated dependencies and preserve the old artifact inventory. No legal compatibility certification. |
| Scope and limitations | AWS retention/independent custody, broader recovery, long performance/soak, final security/platform and integrated retained installation acceptance remain open. Submit the actual development scope; do not claim production certification or passed skipped tests. |
| Participant details and deadline | The owner supplies personal/contact/workshop information privately in the actual form and confirms the workshop-based deadline. A personal target date is not a verified organizer deadline. |

Use the final source revision and its evidence link. Confirm public accessibility and the runnable deliverable, review the actual [submission form](https://docs.google.com/forms/d/e/1FAIpQLScmhNGybHj5MBDIqfYy_u_bZWBR7xec9_VbiInaSVbRYESVjg/viewform), then submit under the owner’s authority. Do not upload keys, DSNs, enrollment tickets, customer records, private plans or full private chat history. Green CI does not waive unverified product acceptance gates.

## Historical December 1 checklist (preserved)

# Submission checklist

Sources rechecked 2026-12-01: [challenge](https://www.geeksforgeeks.org/build-with-codex-access-code), [linked submission form](https://docs.google.com/forms/d/e/1FAIpQLScmhNGybHj5MBDIqfYy_u_bZWBR7xec9_VbiInaSVbRYESVjg/viewform). See [guidance crosswalk](GUIDANCE_CROSSWALK.md). No form was filled/submitted. No universal OpenAI pack template was found in the checked guidance; this is our evidence organization.

| Item | Current state |
| --- | --- |
| Public repo, real history, AGENTS.md, tests | Owner supplied newly created Azharyoosuf/AuditProof remote; lookup inaccessible (404), local initial commit 6e08b55 and origin now verified; owner-only pushes |
| Evidence-pack link | Local docs ready as a working record; eventual repo link can target docs/BUILD_EVIDENCE.md |
| Live URL or runnable release/setup | Neither validated nor published |
| Lifecycle/capability/model evidence | Partial; real Phase 1 logs/reviews attached, exact model/reasoning metadata missing and unfinished stages explicit |
| Workshop date and deadline | Updated owner target Dec 28, 2026 with Dec 29 contingency; workshop-based official deadline unconfirmed |
| Participant/contact information | Owner supplies privately in submission |
| New-project eligibility | Owner clarified unpublished, recently started unfinished side project; record actual dates and provenance, no organizer ruling claimed |
| Confidentiality/license review | Commercial licensing deferred until after evaluation; source rights/provenance and no-secrets/customer-data review remain required before publication |

The form requires a new individual project and no confidential material. The owner clarified that the starting code had never been uploaded to GitHub. That clarification is recorded without inventing a workshop/start date or claiming organizer approval. Optional review/automation features count as performed only when actually used.

The live URL/runnable release field is an alternative, not a requirement to operate a public service. See [repository/release policy](../REPOSITORY_POLICY.md) for the proposed owner-published runnable release.

Before submission: verify a real release revision and clean setup; attach redacted logs/CI and actual model evidence where available; reconcile claims with results; confirm public access to links; keep identity/secrets private. Owner instruction is required to push, publish, publicly deploy or submit.

### Prototype material preparation update

Fresh packages now exist locally from source `3790a7f`, including a passing Apple Silicon offline replay and three original reviewed diagrams. They replace neither the recorded source CI result nor open production gates. No release/download URL was published by this task; earlier no-runnable-release statements remain historical until owner publication. See [preparation evidence](prototype-release-20261229/README.md).
