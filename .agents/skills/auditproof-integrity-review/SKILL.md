---
name: auditproof-integrity-review
description: Review Auditproof changes to record commitments, checkpoints, Merkle proofs, exports or signer trust boundaries.
---

Read docs/SECURITY_MODEL.md and trace the actual bytes committed by ledger.Event.Record. Preserve the existing v2 length-prefixed hash format. Check expected tenant/domain/key, signed count/root/head consistency, trusted minimum sequence and explicit freshness. Distinguish membership from position, and consistency from externally anchored history. For each changed verification condition, reproduce a negative case with an authentic signed but semantically inconsistent checkpoint or changed record. Test stale anchors and failures, not only valid examples. Never call a self-consistent chain complete history without independent evidence. Report unanchored-tail and signing-key compromise limits. Findings must identify concrete code and observed tests. No key generation, rotation or publication is authorized by invoking this skill alone.
