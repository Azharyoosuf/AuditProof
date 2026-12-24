package truststate

import (
	"errors"
	"math"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
)

// VerifyStreamHistorical preserves VerifyHistorical semantics against a sealed,
// context-bound ledger.HistorySummary produced by a single streaming scan.
// The summary must have explicitly requested s.Checkpoint.RecordCount.
func VerifyStreamHistorical(s State, summary ledger.HistorySummary, keyring Keyring) error {
	if e := stateShape(s); e != nil {
		return e
	}
	if e := continuity(s, keyring); e != nil {
		return e
	}
	if !summary.IsSealed() || summary.TenantID() != s.TenantID || summary.Domain() != s.Domain {
		return errors.New("unsealed or mismatched history summary")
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
	if result := auditproof.VerifyCheckpointAgainstSummary(s.Domain, summary.ChainSummary(), s.Checkpoint, pub); !result.Valid {
		return errors.New("accepted checkpoint differs from verified history")
	}
	return nil
}

// VerifyStreamLive preserves VerifyLive semantics against a sealed,
// context-bound ledger.HistorySummary.
func VerifyStreamLive(s State, summary ledger.HistorySummary, p Policy) error {
	if e := policyValid(p); e != nil {
		return e
	}
	if e := VerifyStreamHistorical(s, summary, p.Keyring); e != nil {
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

// AdvanceStream validates a live trust-state transition—including both previous
// and next checkpoints plus up to 1,000 contiguous receipt additions—against a
// single sealed ledger.HistorySummary.
func AdvanceStream(s State, additions []receipts.Receipt, cp auditproof.Checkpoint, summary ledger.HistorySummary, p Policy) (State, error) {
	return advanceStream(s, additions, cp, summary, p, true)
}

// RecoverAdvanceStream revalidates a persisted immutable signing result without
// asserting live checkpoint freshness, using a single sealed HistorySummary.
func RecoverAdvanceStream(s State, additions []receipts.Receipt, cp auditproof.Checkpoint, summary ledger.HistorySummary, p Policy) (State, error) {
	return advanceStream(s, additions, cp, summary, p, false)
}

func advanceStream(s State, additions []receipts.Receipt, cp auditproof.Checkpoint, summary ledger.HistorySummary, p Policy, live bool) (State, error) {
	if e := policyValid(p); e != nil {
		return State{}, e
	}
	if len(additions) > 1000 {
		return State{}, invalid()
	}
	if e := VerifyStreamHistorical(s, summary, p.Keyring); e != nil {
		return State{}, e
	}
	cd, e := CheckpointDigest(cp)
	if e != nil {
		return State{}, e
	}
	if cd == s.CheckpointSHA256 && len(additions) == 0 {
		if live {
			if e = VerifyStreamLive(s, summary, p); e != nil {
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
	if result := auditproof.VerifyCheckpointAgainstSummary(p.Keyring.Domain, summary.ChainSummary(), cp, cpub); !result.Valid {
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
		cursor, e = receipts.AdvanceWithPoliciesSummary(cursor, r, summary, pub, receiptPolicy(p.Keyring, cursor.KeyID), receiptPolicy(p.Keyring, key.ID))
		if e != nil {
			return State{}, e
		}
	}
	if cursor.Sequence != cp.RecordCount || cursor.HeadHash != cp.HeadHash {
		return State{}, errors.New("receipt and checkpoint commitments differ")
	}
	return makeState(cursor, cp, p.Keyring)
}
