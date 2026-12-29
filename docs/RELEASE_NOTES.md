# AuditProof v0.1.0-prototype

## Demonstrated in this package

- Prebuilt financial-evidence verifier with a self-contained public synthetic fixture.
- Original-evidence success, altered-amount rejection and a caller-supplied checkpoint-floor rejection case.
- Source-matched product executables, platform/dependency build information, per-file SHA256 checksums, source references and license notices.
- Component, financial-workflow and trust-boundary diagrams.

The fixture contains one invoice of INR10.00 and one INR4.00 payment. Verified due/applied/variance are1000/400/600paise; approved review still has one unresolved `needs_information` item. The adjacent public test policy is a demonstration convenience. No professional audit opinion or independent-custody claim follows.

## Source and packaging identity

Executables are built from a clean isolated checkout of `3790a7fbf90b7589e786bdb8e544524a24acb7be`, with Go1.26.12 and CGO disabled. The owner reported that source's CI passed; CI was not polled while preparing this package. Build metadata records the exact revision and modified status. Newly authored guides, diagrams and the demo wrapper are packaging materials; SHA256SUMS covers their bytes separately from the executable-source revision.

The selected graph contains x/crypto0.59.0 and its required companions x/sys0.50.0, x/text0.44.0 and x/sync0.25.0. Older privately retained binaries predate this patch and are not used here. Read VERIFICATION.json for observed executions; a Linux cross-build is not a Linux runtime test.

## Current product scope

The shared integrity engine supports the implemented finance/report evidence workflows and their domain-specific rules. The complete dashboard requires PostgreSQL18, restricted identities, separate signing/publication and usable customer-retained storage. Its deployment is not reproduced by this offline demo. Runtime history remains bounded to10000events/16MiB per tenant, with additional finance/report/export budgets.

Initial streaming work has begun. Further scalability work and a domain adapter for AI execution/policy evidence mapped to selected OWASP risks remain future directions. AI governance/security scanning and OWASP certification are not implemented claims of this release. Detailed future designs are not distributed.

## Acceptance and platform limits

This is a prototype demonstration, not a production-accepted release. Mandatory operating/security/recovery/custody/performance and integrated-installation gates remain open in the source readiness matrix. Historical verification is not a guarantee of source truth, completeness, latest state, current retention or independent administration. Report workflow and report offline verification exist in the code, but this bundled demonstration covers financial evidence only.

No customer data, private signing key, credentials, databases, private plans or agent transcripts are included. No Windows-native binary, cloud backend, global installer, developer account or mandatory telemetry is required by the offline demo. No new account, container or network listener is started by verify-demo.sh.

Folder trees are retained for inspection. The optional .tar.gz files are transport copies for a possible GitHub release, not published artifacts until the owner authorizes publication.
