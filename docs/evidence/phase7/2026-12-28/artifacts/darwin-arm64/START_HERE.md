# AuditProof local build candidate

This directory is a local, unfrozen candidate, not a published or production-approved release.
It contains the API/offline-verifier, isolated signer, publisher and vault operator binaries,
plus synthetic CSV examples and a literal financial oracle. No credentials, private keys,
customer records, runtime databases or future business-planning documents are included.

PostgreSQL18 and operator-owned identities, signing/trust material and storage are required
for the full retained service. These are not bundled. Start with the matching source
checkout's docs/GETTING_STARTED.md for ordered migration, identity, MFA, signer and
retained-storage preparation. Its optional prepare-trust-inputs helper is source tooling,
not a fifth runtime service or a bundled executable. Supporting runbooks are
DEPLOYMENT_OPERATIONS.md, ACCESS_OPERATIONS.md, MFA_OPERATIONS.md,
SIGNER_OPERATIONS.md and PUBLICATION_OPERATIONS.md under docs/;
docs/DEMO_WALKTHROUGH.md explains the synthetic demo. An MFA-required installation
needs explicit MFA configuration and operator enrollment; hardened mode alone does
not enable MFA. Do not treat the illustrative legacy Compose setup as proof of
independent custody. The full retained demo needs approved usable storage; these
files do not replace that prerequisite or establish an executed clean installation.

Check SHA256SUMS before use. BUILD_INFO.txt records compiler/dependency metadata;
it is not a vulnerability scan or license certification. Platform build success does not
prove clean-install/runtime compatibility. Windows native binaries are not included;
the separate WSL handoff is not evidence of native Windows support.

Open gates: burst recovery, original long-load/large-history/soak workloads, independent
custody/administration, final clean-install/release regression, source/dependency license
and publication privacy review. No license decision, upload, tag, commit or push is made.
