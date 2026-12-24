# Phase 6.4a — deployment and recovery extension

Owner authorized starting6.4a and separately approved two concurrent cachedPG18 containers, dedicated temporary volumes/local processes and deliberate owned-fixture crash/restart/removal tests. Owner later requested restart and completion. No downloads, existing database access, cloud/global configuration, commits or pushes. Preserve private planning and all earlier evidence.

## Requirements and acceptance

- Fresh logical cluster: target has no application roles/data. Recover globals (explicit postgres bootstrap exception), database data/ACLs, original restricted credentials, independent public floor/policy/journals and protected private keys. Exact schema8 snapshot, replay, authorization and signing/report CLI must work with no source-store fallback.
- Authenticated encryption: bounded test-only AES256-GCM envelopes, random nonce, authenticated metadata, separately held synthetic key; validate before publishing plaintext. Wrong key/header/ciphertext/truncation reject. This is local encrypted recovery, not independently administered off-host custody or production key backup design.
- Physical recovery: pg_basebackup with -X none; archive confirmed WAL including acknowledged post-basebackup writes. Restore only from authenticated copies in distinct target storage while source is unavailable. Exact selected target history and later sentinel exclusion; newer retained floor must reject old PITR history. Missing/corrupt required WAL must fail the selected target, not merely give an arbitrary process error.
- Faults: controlled abrupt source stop and target rewrites only. Capped4MiB tmpfs ENOSPC/EACCES with recovery is an OS simulation, not database fsync, host power-loss or physical disk failure proof. Do not fill shared/host disks.
- Deployment: actual Linux systemd/UID/mount service execution and complete hardened retained deployment remain mandatory unverified work if no suitable VM/runtime is available. Container recovery cannot waive this gate. Independent AWS administration/custody remains the separately deferred3.3 work.

## Safety and verification

Before mutation validate full identities, phase64a container/volume labels, exact localhost bindings, cachedPG18 image, source/target distinct ports and disjoint volumes. Refuse unsafe reset modes/names before removal. Only owned recovery storage may be replaced; no sourcePGDATA mount/fallback. Bound commands, datasets and private archives. Authentication failure publishes no accepted plaintext. Preserve failures and confirm log capture and private cleanup; cleanup errors fail the run. Track per-attempt exact source, reviewed changes, skips and limits.

Design and independent review preceded live physical execution; reviewed safety defects were fixed and regressed. Final-version focused acceptance and pure checks supplement the broader regression milestone; do not retroactively attribute later changes to an earlier full-suite pass. No application/schema/primitive/finance/frontend production change intended.

## Phase split and limits

6.4a closes available deployment/recovery test gaps, with unavailable mandatory environments explicitly blocking full acceptance.6.4b retains originally planned load/memory/CPU/backlog/large export/verification/report/soak and representative RPO/RTO measurements.6.5 security and Phase7 integrated acceptance remain separate. Small local fixture recovery is not a million-event or operational availability claim. [Results](evidence/phase6/2026-12-15/recovery/README.md).

2026-12-15 continuation: owner separately authorized disposable OrbStack Linux setup and required downloads. Actual per-unit protections and hardened API TLS/outage readiness/processcrash recovery demonstrated; details/limits in linux-guest evidence. This supersedes initial no-download authority only for that disposable setup. No production-ready healthy AWS, graceful clean-exit status or physical-power-loss claim. One anonymous volume of unconfirmed ownership retained.

2026-12-19 continuation: approved bounded Linux rerun closes actual current-candidate systemd/isolation, strengthened signer-existence and normal-exit assertions, with abnormal-exit rejection and exact restarted-process metadata. [Evidence](evidence/phase6/2026-12-19/linux-deployment/README.md). Full acceptance still requires healthy retained AWS and independently administered recovery/custody; local Unix DB access is not network-TLS proof. Physical/kernel/fsync failure and in-flight draining remain unverified. Existing requirements are not waived.
