# Phase 7.2 isolated reproduction preparation

Observed December 27, 2026. **Partial: complete installation and runtime acceptance remain open.** Root executed these checks; a separate release reviewer verified the source and artifact bindings. No commit or publication.

## Source and environment

The separate temporary source export contained all 360 current Phase7.1 selected inputs plus public setup/test dependencies: 395 files, 3,045,485 bytes. The [manifest](source-export.json) binds exact bytes to dd66a47 plus working-tree changes. This was a source export, not a Git clone; no push was required. Existing application source was unchanged.

Used the existing reviewed Go1.26.12 compiler on macOS/arm64 and initially empty owned build/module caches. Dependencies came from existing local public module archives, not the internet. This does not verify empty-machine network/bootstrap installation. Build concurrency was one, with a configured Go memory limit of128MiB; no measured peak-memory claim.

## Observed outcomes

[Results](results.json) preserve command exit statuses, durations and five binary hashes. Local-archive module download/verification, all four production executable builds, the public preparation-helper build and binary metadata checks passed. Pure finance/helper tests passed after correcting the export. Source-built CLI commands created separate synthetic preparer/reviewer identities, an isolated signing key, canonical initial keyring, signed genesis and canonical receipt. An independent digest calculation matched the signer-declared receipt digest. Exported source inputs remained unchanged.

The first finance test run failed because the export omitted public synthetic fixtures under docs/evidence/finance. This was an export-selection error, not a demonstrated application defect. The [initial failure](initial-attempt.json) is preserved; nine committed synthetic fixture files were added before retesting. Successful production binaries were reused; a second cold build is not claimed. Detailed initial logs remain local.

The independent reviewer checked all395exported source hashes against original bytes and all5binary hashes before cleanup, and confirmed no .git/.local/.aws/.codex copies. The completed build/setup subset is accepted; complete runtime remains open.

## Cleanup and unverified scope

The exact owned temporary workspace was removed, including exported source, binaries, fresh caches, synthetic tokens and private signing key. Go module-cache directories needed owner-write permissions for deletion; this was confined to that workspace. Sanitized manifests/results remain here. No services, containers, databases, AWS operations or browser processes started; original project and unrelated resources were preserved.

Fresh PostgreSQL/migrations/restricted roles, TLS/MFA browser workflows, financial import/reconciliation/review/approval, retained publication, downloads/offline verification and report capture were **not run in this attempt**. Separately approved temporary services and an approved usable real retention backend are needed. Fakes cannot close this gate. External dependency bootstrap, independent custody and final-candidate/platform acceptance remain unverified. Phase7.2 is not complete.
