# Phase 3 receipt protocol — first increment

Superseding progress: [3.1/3.2 completion contract](PHASE3_TRUST_SIGNER_CONTRACT.md) and [execution evidence](evidence/phase3/2026-12-02/trust-signer/README.md) now add complete accepted-state/checkpoint coupling and the isolated signer local reference. This page preserves the original first-increment scope; receipt-v1 bytes are unchanged. Independent custody and publisher/API adoption remain later gates.

2026-12-02. Owner authorized starting Phase3. This increment freezes and implements per-head receipt bytes, signature/context validation and an in-memory receipt cursor with literal vectors. Existing checkpoint-v2/event-v1/root-v2 bytes, DB schemas and runtime paths stay unchanged. No service startup, live keys, external account changes, retention selection or publication is authorized/implied here.

## Order and boundary

Phase3.1 begins here with receipt vectors/verification. The complete accepted trust envelope must later combine this receipt cursor with digest-pinned checkpoints, periodic freshness and independent custody. This cursor alone is not that complete envelope. Phase3.2 isolates the signer/key lifecycle;3.3 supplies a real independently administered retention adapter;3.4 supplies durable worker transitions/reconciliation;3.5 tests integrated failure/recovery. None is passed by a local receipt test. External storage backend/customer custody/retention are still unavailable; no local directory substitute passes3.3.

## Receipt v1

Package `internal/receipts`, standard-library cryptography plus existing ledger verification. `Payload` fields in JSON order:

`format,domain,tenant_id,event_sequence,record_count,event_id,head_hash,previous_receipt_sha256,key_id`.

Format `auditproof-head-receipt-v1`. Domain exactly `ledger.Domain(tenant)`. Sequence/count are int64 JSON integers, equal and >=0; event sequence is distinct from old checkpoint signing-cycle sequence. Tenant uses ledger validation; event ID 1–128 safe UTF8 bytes; key ID 1–128 safe UTF8 bytes; reject controls/whitespace-only identifiers. Head is canonical v2 base64url32, not merely a prefix. For sequence0: count0,eventID/head/predecessor all empty. This is explicit signed genesis, not missing evidence. For positive sequence: eventID/head required and predecessor lowercase SHA256 hex64 required, including sequence1 whose predecessor is the signed genesis receipt digest.

`Receipt{Payload Payload json:"payload"; Signature string json:"signature"}`. Canonical wire JSON uses declared Go struct order, no whitespace/newline, no omitted keys and normal Go JSON escaping. Decoder max8192 bytes; rejects noncanonical/unknown/duplicate keys, trailing data and invalid UTF8 by decode/re-encode byte equality. Signature is canonical raw base64url Ed25519 signature64, public key32 pinned externally. Signing payload is uint32 big-endian length-prefixed UTF8 strings in the Payload order, with sequence/count formatted canonical decimal. No custom cryptography or RFC8785 claim.

Full receipt digest is SHA256 of canonical signed envelope bytes, lowercase hex. This commits the signature as well as semantic payload. No fresh signing timestamp is added: event receipt time is already committed in head bytes; stable payload/key gives deterministic Ed25519 retry bytes. Periodic checkpoint freshness remains a separate requirement. Key context comes from explicit trusted policy, never from a key supplied with an artifact. This increment rejects key transitions; approved rotation policy must precede implementation.

## Interface and trust rules

```go
const Format = "auditproof-head-receipt-v1"
const CursorFormat = "auditproof-receipt-cursor-v1"
type Payload struct { Format, Domain, TenantID string; EventSequence, RecordCount int64; EventID, HeadHash, PreviousReceiptSHA256, KeyID string }
type Receipt struct { Payload Payload; Signature string }
type Policy struct { Domain, TenantID, KeyID string }
type Cursor struct { Format, Domain, TenantID, KeyID string; Sequence int64; ReceiptSHA256, HeadHash string }
func SigningBytes(Payload) ([]byte,error)
func Sign(Payload, ed25519.PrivateKey) (Receipt,error)
func Encode(Receipt) ([]byte,error)
func Decode([]byte) (Receipt,error)
func Digest(Receipt) (string,error)
func Verify(Receipt, ed25519.PublicKey, Policy) error
func Bootstrap(Receipt, ed25519.PublicKey, Policy, string /* independently pinned genesis digest */) (Cursor,error)
func Advance(Cursor, Receipt, []ledger.Event, ed25519.PublicKey, Policy) (Cursor,error)
```

Cursor is an explicit caller-supplied independent trust precondition, not a DB row or self-authenticating file. No persistence or discovered-latest behavior is introduced. Bootstrap requires an exact pinned genesis digest from a trusted channel; nonempty-history bootstrap is not offered. Advance requires trusted cursor context/digest shape, valid signature/context, verified full event chain and current cursor head consistency. Receipt binds exact event at sequence-1, ID and head; all earlier event bytes are verified. Subsequent tail is allowed but remains unanchored by this receipt.

- Next receipt must be sequence+1 and predecessor SHA equal to cursor digest; skipped predecessors reject.
- Same sequence and exact envelope digest is an idempotent replay; differing digest is a fork. Lower sequence rejects rollback.
- Negative/malformed cursors, overflows, wrong domain/tenant/key, missing/truncated/rewritten prefixes and any inconsistent count/head/ID fail closed.
- No wall-clock expiry on historical receipts, no latest-state/freshness claim, no proof of event truth/capture completeness. Caller must independently protect cursor and key policy; hostile replacement of all trust inputs defeats verification.

## Acceptance before implementation

Independently constructed literal signing payload/wire/digest vectors (Python framing/SHA, independent OpenSSL Ed25519 where available, public RFC8032 test seed only). Valid bootstrap/extension/replay and empty genesis; authentic signatures over wrong context/ID/head/count/predecessor/forks; missing/truncated/rewritten history; sequence gaps/rollback/overflow; canonical strict decoding/UTF8/base64/key/bounds checks. Independent readonly review before acceptance; focused tests then gofmt/vet/fullrace/build/helpers. Report DB skips because no fixture is started in this increment; DB bytes/runtime are unchanged. Evidence records actual source/commands/results and limitations; Phase3 remains in progress.

Review clarification: the externally trusted key ID→public-key mapping is immutable for this increment. Substituting both that mapping and the supplied trusted cursor is replacement of trust, not a supported key rotation. Direct helper inputs reject oversized encoded signatures/heads before base64 allocation, in addition to the bounded wire decoder.
