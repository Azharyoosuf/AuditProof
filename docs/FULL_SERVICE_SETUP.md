# Full financial dashboard — setup boundary

The offline demo is immediately runnable on a matching supported machine. A complete financial dashboard requires customer-owned services and protected operator configuration; the executable alone cannot supply those capabilities.

## Required components

- PostgreSQL18, checksummed migrations through009 and separate migration, API, signer-reader, publisher and MFA-administrator capabilities.
- The four supplied executables. The web console is embedded in `auditproof`; no separate Node/npm frontend server is required.
- Named preparer/reviewer identities, explicit operator bootstrap and independently verified enrollment/recovery where MFA is required.
- Signer-only private key and protected signing journal, public keyring, accepted-state journal, independent trust pins and protected restart floors. The API must not receive the signing private key.
- Configured customer-retained storage and separate publisher/verifier authority. Required financial operations fail closed when the required retained trust is missing or inconsistent.
- Appropriate HTTPS, process supervision and separately scoped deployment/recovery validation.

No database login, signing key, cloud credential, enrollment ticket, accepted customer history or working runtime configuration is distributed. `config-templates` contains reference examples only; it is not an automatic installer. The legacy repository Compose example is not a complete current financial/MFA deployment recipe. The offline demo does not provision S3, KMS, containers or database roles.

## Pinned source instructions

The executable source revision is `3790a7fbf90b7589e786bdb8e544524a24acb7be`. Follow its ordered runbooks:

- [Fresh-checkout setup](https://github.com/Azharyoosuf/AuditProof/blob/3790a7fbf90b7589e786bdb8e544524a24acb7be/docs/GETTING_STARTED.md)
- [Operator handoff](https://github.com/Azharyoosuf/AuditProof/blob/3790a7fbf90b7589e786bdb8e544524a24acb7be/docs/OPERATOR_HANDOFF.md)
- [Financial walkthrough](https://github.com/Azharyoosuf/AuditProof/blob/3790a7fbf90b7589e786bdb8e544524a24acb7be/docs/DEMO_WALKTHROUGH.md)
- [Publication and retained trust](https://github.com/Azharyoosuf/AuditProof/blob/3790a7fbf90b7589e786bdb8e544524a24acb7be/docs/PUBLICATION_OPERATIONS.md)
- [Security model](https://github.com/Azharyoosuf/AuditProof/blob/3790a7fbf90b7589e786bdb8e544524a24acb7be/docs/SECURITY_MODEL.md)

The optional `prepare-trust-inputs` utility in the setup guide can be built from that source if needed; it is not a fifth runtime service or bundled executable. A native full-service source build requires the reviewed Go1.26.12 toolchain; the prebuilt offline demo does not.

A separate person controlling custody, a complete retained-MFA installation, broad recovery objectives, long-load/soak and final production acceptance remain unverified. Setup documentation and local test lanes are evidence with explicit scope, not a claim that a judge's full retained backend is already provisioned. Never bypass trust gates, invent report captures or change fixture timestamps to make a demonstration pass.
