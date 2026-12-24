---
name: auditproof-release-check
description: Validate an Auditproof runnable release and produce truthful public build-challenge evidence.
---

Read docs/BUILD_EVIDENCE.md, docs/SECURITY_MODEL.md, README.md and .agents/ROLE_PERMISSIONS.md. Run gofmt check, go vet ./..., go test -race -count=1 ./..., go build ./..., go mod verify, Node frontend tests, and isolated PostgreSQL 18 integration checks. Run vulnerability scanning if installed/available and record exact version and result. Validate fresh setup, app-role rejection, signer private-key isolation, export and offline verification. Record failures/skips explicitly; passing unit tests do not substitute for browser/DB checks. Evidence must distinguish observed work, planned work and external requirements. Keep real model/effort details only when observable; never invent them for challenge scoring. Scan release contents for generated keys, credentials, environment files and runtime data. Do not publish a repo, upload evidence, choose a license or submit the challenge without the user's instruction.
