package receipts

import (
	"crypto/ed25519"
	"errors"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

// AdvanceWithPolicies authorizes no rotation itself: callers must independently
// pin both key contexts and validate key ranges/fingerprints. It checks the
// original cursor and history before changing only its key context for Advance.
// Same-sequence replay can never change the cursor's original key identity.
func AdvanceWithPolicies(current Cursor, r Receipt, events []ledger.Event, key ed25519.PublicKey, oldPolicy, newPolicy Policy) (Cursor, error) {
	if !policyValid(oldPolicy) || !policyValid(newPolicy) || oldPolicy.Domain != newPolicy.Domain || oldPolicy.TenantID != newPolicy.TenantID || current.Format != CursorFormat || current.Domain != oldPolicy.Domain || current.TenantID != oldPolicy.TenantID || current.KeyID != oldPolicy.KeyID || current.Sequence < 0 || !sha(current.ReceiptSHA256) || (current.Sequence == 0 && current.HeadHash != "") || (current.Sequence > 0 && !head(current.HeadHash)) {
		return Cursor{}, errors.New("invalid receipt transition context")
	}
	if err := ledger.VerifyEvents(oldPolicy.TenantID, events); err != nil {
		return Cursor{}, err
	}
	if current.Sequence > int64(len(events)) || (current.Sequence > 0 && events[current.Sequence-1].HashChain != current.HeadHash) {
		return Cursor{}, errors.New("transition history differs from trusted cursor")
	}
	if current.KeyID == newPolicy.KeyID {
		return Advance(current, r, events, key, newPolicy)
	}
	if r.Payload.EventSequence <= current.Sequence {
		return Cursor{}, errors.New("cross-key replay cannot rebind accepted cursor")
	}
	adapted := current
	adapted.KeyID = newPolicy.KeyID
	return Advance(adapted, r, events, key, newPolicy)
}
