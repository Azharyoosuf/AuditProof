package receipts

import (
	"crypto/ed25519"
	"errors"
	"math"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

// AdvanceWithSummary validates a single receipt transition against a sealed,
// context-bound ledger.HistorySummary without re-verifying an in-memory event
// slice. Both current.Sequence (when > 0) and r.Payload.EventSequence (when > 0)
// must be present in the summary's bounded captured receipt-reference window.
func AdvanceWithSummary(current Cursor, r Receipt, summary ledger.HistorySummary, key ed25519.PublicKey, policy Policy) (Cursor, error) {
	if !policyValid(policy) || current.Format != CursorFormat || current.Domain != policy.Domain || current.TenantID != policy.TenantID || current.KeyID != policy.KeyID || current.Sequence < 0 || !sha(current.ReceiptSHA256) || (current.Sequence == 0 && current.HeadHash != "") || (current.Sequence > 0 && !head(current.HeadHash)) {
		return Cursor{}, errors.New("invalid trusted receipt cursor")
	}
	if e := Verify(r, key, policy); e != nil {
		return Cursor{}, e
	}
	if !summary.IsSealed() || summary.TenantID() != policy.TenantID || summary.Domain() != policy.Domain {
		return Cursor{}, errors.New("receipt history: unsealed or mismatched summary")
	}
	if current.Sequence > summary.VerifiedCount() || r.Payload.EventSequence > summary.VerifiedCount() {
		return Cursor{}, errors.New("receipt history is truncated")
	}
	if current.Sequence > 0 {
		ref, ok := summary.EventRef(current.Sequence)
		if !ok {
			return Cursor{}, errors.New("receipt history missing captured cursor reference")
		}
		if ref.TenantID != policy.TenantID || ref.Sequence != current.Sequence || ref.HashChain != current.HeadHash {
			return Cursor{}, errors.New("history differs from trusted receipt head")
		}
	}
	p := r.Payload
	if p.EventSequence > 0 {
		ref, ok := summary.EventRef(p.EventSequence)
		if !ok {
			return Cursor{}, errors.New("receipt history missing captured event reference")
		}
		if ref.TenantID != policy.TenantID || ref.Sequence != p.EventSequence || ref.ID != p.EventID || ref.HashChain != p.HeadHash {
			return Cursor{}, errors.New("receipt does not match committed event")
		}
	}
	next, e := cursor(r)
	if e != nil {
		return Cursor{}, e
	}
	if next.Sequence < current.Sequence {
		return Cursor{}, errors.New("receipt rollback")
	}
	if next.Sequence == current.Sequence {
		if next != current {
			return Cursor{}, errors.New("receipt fork at accepted identity")
		}
		return current, nil
	}
	if current.Sequence == math.MaxInt64 || next.Sequence != current.Sequence+1 || p.PreviousReceiptSHA256 != current.ReceiptSHA256 {
		return Cursor{}, errors.New("receipt predecessor or sequence gap")
	}
	return next, nil
}

// AdvanceWithPoliciesSummary preserves AdvanceWithPolicies semantics—including
// cross-key replay refusal—using a sealed, context-bound ledger.HistorySummary.
func AdvanceWithPoliciesSummary(current Cursor, r Receipt, summary ledger.HistorySummary, key ed25519.PublicKey, oldPolicy, newPolicy Policy) (Cursor, error) {
	if !policyValid(oldPolicy) || !policyValid(newPolicy) || oldPolicy.Domain != newPolicy.Domain || oldPolicy.TenantID != newPolicy.TenantID || current.Format != CursorFormat || current.Domain != oldPolicy.Domain || current.TenantID != oldPolicy.TenantID || current.KeyID != oldPolicy.KeyID || current.Sequence < 0 || !sha(current.ReceiptSHA256) || (current.Sequence == 0 && current.HeadHash != "") || (current.Sequence > 0 && !head(current.HeadHash)) {
		return Cursor{}, errors.New("invalid receipt transition context")
	}
	if !summary.IsSealed() || summary.TenantID() != oldPolicy.TenantID || summary.Domain() != oldPolicy.Domain {
		return Cursor{}, errors.New("receipt history: unsealed or mismatched summary")
	}
	if current.Sequence > summary.VerifiedCount() {
		return Cursor{}, errors.New("transition history differs from trusted cursor")
	}
	if current.Sequence > 0 {
		ref, ok := summary.EventRef(current.Sequence)
		if !ok || ref.TenantID != oldPolicy.TenantID || ref.Sequence != current.Sequence || ref.HashChain != current.HeadHash {
			return Cursor{}, errors.New("transition history differs from trusted cursor")
		}
	}
	if current.KeyID == newPolicy.KeyID {
		return AdvanceWithSummary(current, r, summary, key, newPolicy)
	}
	if r.Payload.EventSequence <= current.Sequence {
		return Cursor{}, errors.New("cross-key replay cannot rebind accepted cursor")
	}
	adapted := current
	adapted.KeyID = newPolicy.KeyID
	return AdvanceWithSummary(adapted, r, summary, key, newPolicy)
}
