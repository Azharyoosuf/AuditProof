package truststate

import (
	"errors"
	"math"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
)

func policyValid(p Policy) error {
	if p.Now.IsZero() || p.MaxAge <= 0 || p.MaxFutureSkew < 0 {
		return invalid()
	}
	return keyringValid(p.Keyring)
}
func receiptPolicy(k Keyring, id string) receipts.Policy {
	return receipts.Policy{Domain: k.Domain, TenantID: k.TenantID, KeyID: id}
}
func checkpointPolicy(p Policy, id string) auditproof.CheckpointPolicy {
	return auditproof.CheckpointPolicy{Domain: p.Keyring.Domain, TenantID: p.Keyring.TenantID, KeyID: id, MinSequence: 1, Now: p.Now, MaxAge: p.MaxAge, MaxFutureSkew: p.MaxFutureSkew}
}
func records(events []ledger.Event) []auditproof.ChainRecord {
	r := make([]auditproof.ChainRecord, len(events))
	for i, e := range events {
		r[i] = e.Record()
	}
	return r
}

// continuity retains all historical identities, fingerprints and finite ranges.
// Only the final active range may be closed, exactly at the accepted cursor.
func continuity(s State, next Keyring) error {
	if keyringValid(next) != nil || next.Domain != s.Domain || next.TenantID != s.TenantID || len(next.Keys) < len(s.Keyring.Keys) || len(next.Keys) > len(s.Keyring.Keys)+1 {
		return invalid()
	}
	rotation := len(next.Keys) == len(s.Keyring.Keys)+1
	for i, old := range s.Keyring.Keys {
		new := next.Keys[i]
		if old.ID != new.ID || old.PublicKey != new.PublicKey || old.FirstSequence != new.FirstSequence {
			return errors.New("historical key mapping changed")
		}
		if old.Status == "active" {
			if rotation {
				if s.Receipt.Sequence == math.MaxInt64 || (new.Status != "retired" && new.Status != "revoked") || new.LastSequence != s.Receipt.Sequence || next.Keys[i+1].FirstSequence != s.Receipt.Sequence+1 {
					return errors.New("invalid active key rotation")
				}
			} else if new != old {
				return errors.New("active key changed without rotation")
			}
		} else if old.LastSequence != new.LastSequence || (old.Status == "revoked" && new.Status != "revoked") || (old.Status == "retired" && new.Status != "retired" && new.Status != "revoked") {
			return errors.New("historical key status or cutoff changed")
		}
	}
	return nil
}

// VerifyHistorical checks retained state, all supplied history and independently
// supplied key-policy continuity without requiring an old checkpoint to be fresh.
// It does not authorize a new live observation or discover the latest state.
func VerifyHistorical(s State, events []ledger.Event, keyring Keyring) error {
	if e := stateShape(s); e != nil {
		return e
	}
	if e := continuity(s, keyring); e != nil {
		return e
	}
	if e := ledger.VerifyEvents(s.TenantID, events); e != nil {
		return e
	}
	receiptKey, e := ReceiptKey(keyring, s.Receipt.Sequence)
	if e != nil || receiptKey.ID != s.Receipt.KeyID {
		return invalid()
	}
	pub, e := PublicKey(keyring, s.Receipt.KeyID)
	if e != nil || fingerprint(pub) != s.ReceiptKeySHA256 {
		return invalid()
	}
	pub, e = PublicKey(keyring, s.Checkpoint.KeyID)
	if e != nil || fingerprint(pub) != s.CheckpointKeySHA256 {
		return invalid()
	}
	if result := auditproof.VerifyChainWithCheckpoint(s.Domain, records(events), s.Checkpoint, pub, nil); !result.Valid {
		return errors.New("accepted checkpoint differs from verified history")
	}
	return nil
}
func VerifyLive(s State, events []ledger.Event, p Policy) error {
	if e := policyValid(p); e != nil {
		return e
	}
	if e := VerifyHistorical(s, events, p.Keyring); e != nil {
		return e
	}
	pub, e := PublicKey(p.Keyring, s.Checkpoint.KeyID)
	if e != nil {
		return e
	}
	active, e := ActiveKey(p.Keyring)
	if e != nil || active.ID != s.Checkpoint.KeyID {
		return errors.New("live checkpoint issuer is not currently active")
	}
	return auditproof.VerifyCheckpointWithPolicy(s.Checkpoint, pub, checkpointPolicy(p, s.Checkpoint.KeyID))
}
func makeState(cursor receipts.Cursor, cp auditproof.Checkpoint, k Keyring) (State, error) {
	kd, e := KeyringDigest(k)
	if e != nil {
		return State{}, e
	}
	cd, e := CheckpointDigest(cp)
	if e != nil {
		return State{}, e
	}
	rpub, e := PublicKey(k, cursor.KeyID)
	if e != nil {
		return State{}, e
	}
	cpub, e := PublicKey(k, cp.KeyID)
	if e != nil {
		return State{}, e
	}
	// Clone the slice so later caller mutation cannot change the accepted policy.
	k.Keys = append([]Key(nil), k.Keys...)
	s := State{Format: Format, Domain: k.Domain, TenantID: k.TenantID, KeyringSHA256: kd, Keyring: k, Receipt: cursor, ReceiptKeySHA256: fingerprint(rpub), Checkpoint: cp, CheckpointSHA256: cd, CheckpointKeySHA256: fingerprint(cpub)}
	if e = stateShape(s); e != nil {
		return State{}, e
	}
	return s, nil
}
func Bootstrap(r receipts.Receipt, cp auditproof.Checkpoint, events []ledger.Event, p Policy, pinnedGenesisSHA string) (State, error) {
	if e := policyValid(p); e != nil {
		return State{}, e
	}
	if len(events) != 0 || cp.Sequence != 1 || cp.RecordCount != 0 || checkpointShape(cp) != nil {
		return State{}, invalid()
	}
	key, e := ReceiptKey(p.Keyring, 0)
	if e != nil || key.Status != "active" {
		return State{}, invalid()
	}
	active, e := ActiveKey(p.Keyring)
	if e != nil || cp.KeyID != active.ID {
		return State{}, invalid()
	}
	pub, e := PublicKey(p.Keyring, key.ID)
	if e != nil {
		return State{}, e
	}
	cursor, e := receipts.Bootstrap(r, pub, receiptPolicy(p.Keyring, key.ID), pinnedGenesisSHA)
	if e != nil {
		return State{}, e
	}
	cpub, e := PublicKey(p.Keyring, cp.KeyID)
	if e != nil {
		return State{}, e
	}
	if result := auditproof.VerifyChainWithCheckpointPolicy(p.Keyring.Domain, nil, cp, cpub, nil, checkpointPolicy(p, cp.KeyID)); !result.Valid {
		return State{}, errors.New("invalid bootstrap checkpoint")
	}
	return makeState(cursor, cp, p.Keyring)
}
func Advance(s State, additions []receipts.Receipt, cp auditproof.Checkpoint, events []ledger.Event, p Policy) (State, error) {
	return advance(s, additions, cp, events, p, true)
}

// RecoverAdvance exists only for revalidating a previously persisted immutable
// signing result after an outage. It deliberately does not establish freshness;
// callers must use VerifyLive before live work and publish its stale/live status.
func RecoverAdvance(s State, additions []receipts.Receipt, cp auditproof.Checkpoint, events []ledger.Event, p Policy) (State, error) {
	return advance(s, additions, cp, events, p, false)
}
func advance(s State, additions []receipts.Receipt, cp auditproof.Checkpoint, events []ledger.Event, p Policy, live bool) (State, error) {
	if e := policyValid(p); e != nil {
		return State{}, e
	}
	if len(additions) > 1000 {
		return State{}, invalid()
	}
	if e := VerifyHistorical(s, events, p.Keyring); e != nil {
		return State{}, e
	}
	cd, e := CheckpointDigest(cp)
	if e != nil {
		return State{}, e
	}
	if cd == s.CheckpointSHA256 && len(additions) == 0 {
		if live {
			if e = VerifyLive(s, events, p); e != nil {
				return State{}, e
			}
		}
		return s, nil
	}
	if s.Checkpoint.Sequence == math.MaxInt64 || cp.Sequence != s.Checkpoint.Sequence+1 || cp.RecordCount < s.Checkpoint.RecordCount || cp.IssuedAt.Before(s.Checkpoint.IssuedAt) {
		return State{}, errors.New("checkpoint fork, rollback or cycle gap")
	}
	active, e := ActiveKey(p.Keyring)
	if e != nil || cp.KeyID != active.ID || cp.Domain != p.Keyring.Domain || cp.TenantID != p.Keyring.TenantID {
		return State{}, invalid()
	}
	cpub, e := PublicKey(p.Keyring, cp.KeyID)
	if e != nil {
		return State{}, e
	}
	if live {
		if e = auditproof.VerifyCheckpointWithPolicy(cp, cpub, checkpointPolicy(p, cp.KeyID)); e != nil {
			return State{}, e
		}
	}
	if result := auditproof.VerifyChainWithCheckpoint(p.Keyring.Domain, records(events), cp, cpub, nil); !result.Valid {
		return State{}, errors.New("new checkpoint differs from verified history")
	}
	cursor := s.Receipt
	for _, r := range additions {
		if cursor.Sequence == math.MaxInt64 || r.Payload.EventSequence != cursor.Sequence+1 {
			return State{}, errors.New("receipt additions must be contiguous new identities")
		}
		key, e := ReceiptKey(p.Keyring, r.Payload.EventSequence)
		if e != nil || key.Status != "active" {
			return State{}, errors.New("receipt issuer is not active for range")
		}
		pub, e := PublicKey(p.Keyring, key.ID)
		if e != nil {
			return State{}, e
		}
		cursor, e = receipts.AdvanceWithPolicies(cursor, r, events, pub, receiptPolicy(p.Keyring, cursor.KeyID), receiptPolicy(p.Keyring, key.ID))
		if e != nil {
			return State{}, e
		}
	}
	if cursor.Sequence != cp.RecordCount || cursor.HeadHash != cp.HeadHash {
		return State{}, errors.New("receipt and checkpoint commitments differ")
	}
	return makeState(cursor, cp, p.Keyring)
}
