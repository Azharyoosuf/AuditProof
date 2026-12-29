# Prototype package preparation — December 29, 2026

Prepared locally by Codex, with independent read-only release and architecture reviews. Executables come from clean source `3790a7fbf90b7589e786bdb8e544524a24acb7be`, Go 1.26.12, CGO disabled. The owner reported source CI passed; this task did not poll CI. Newly authored packaging guides/diagrams are separately checksum-covered material.

All twelve binaries built successfully for Apple Silicon macOS, Linux amd64 and Linux arm64. All three archives passed safe-path, member inventory and 95 per-file checksum checks. The Apple Silicon package passed offline replay from a fresh read-only folder with spaces, minimal PATH and no Go/Python/AWS/PostgreSQL configuration: original evidence accepted, altered amounts rejected, higher checkpoint-floor request rejected, no package files changed. Four package-path guard tests passed. Linux runtime was not exercised.

Three original diagrams were visually inspected and independently reviewed. Corrections distinguish authorized identity from real person, controlled API writes from publisher accounting, and local journals from retained object storage. Packaging uses explicit allowlists, public synthetic evidence and public verification keys; no private key, test seed, customer data, private plans or Git history is distributed. Upstream notices accompany binaries.

No containers, services, cloud operations, global installations or publication ran. This validates a synthetic offline financial-evidence demo, not a complete dashboard installation, professional audit opinion, independent custody or production acceptance. Existing release-readiness gaps remain open. Artifacts remain device-local until owner publication.

[Observed replay results](prototype-replay.json). See [prototype guide](../../PROTOTYPE_RELEASE.md), [start guide](../../START_HERE.md) and [diagrams](../../architecture/README.md).
