package publication

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

const MaxManifestBytes = 256 << 10

func digest(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func validSHA(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && hex.EncodeToString(b) == s
}

// Artifacts returns exact canonical commitment bytes. References are transport
// evidence, not a source of authority for their own digest or signing policy.
func Artifacts(a Accepted) (map[string][]byte, error) {
	state, e := truststate.Encode(a.State)
	if e != nil {
		return nil, ErrInvalid
	}
	ring, e := truststate.EncodeKeyring(a.State.Keyring)
	if e != nil {
		return nil, ErrInvalid
	}
	receipt, e := receipts.Encode(a.Receipt)
	if e != nil {
		return nil, ErrInvalid
	}
	out := map[string][]byte{"state": state, "keyring": ring, "receipt": receipt}
	if a.Result != nil {
		b, e := signer.EncodeResult(*a.Result)
		if e != nil {
			return nil, ErrInvalid
		}
		out["result"] = b
	}
	return out, nil
}
func ValidateAccepted(a Accepted) error {
	if a.Format != Format {
		return ErrInvalid
	}
	bodies, e := Artifacts(a)
	if e != nil {
		return e
	}
	s := a.State
	p := a.Receipt.Payload
	rd, e := receipts.Digest(a.Receipt)
	if e != nil || rd != s.Receipt.ReceiptSHA256 || p.Domain != s.Domain || p.TenantID != s.TenantID || p.EventSequence != s.Receipt.Sequence || p.RecordCount != s.Checkpoint.RecordCount || p.HeadHash != s.Receipt.HeadHash || p.KeyID != s.Receipt.KeyID {
		return ErrTrust
	}
	pub, e := truststate.PublicKey(s.Keyring, p.KeyID)
	if e != nil || receipts.Verify(a.Receipt, pub, receipts.Policy{Domain: s.Domain, TenantID: s.TenantID, KeyID: p.KeyID}) != nil {
		return ErrTrust
	}
	pub, e = truststate.PublicKey(s.Keyring, s.Checkpoint.KeyID)
	if e != nil || proof.VerifyCheckpoint(s.Checkpoint, pub) != nil {
		return ErrTrust
	}
	if a.Result == nil {
		if a.PreviousStateSHA256 != "" || s.Receipt.Sequence != 0 || s.Checkpoint.Sequence != 1 {
			return ErrTrust
		}
	} else {
		if !validSHA(a.PreviousStateSHA256) || a.Result.PreviousStateSHA256 != a.PreviousStateSHA256 || len(a.Result.Receipts) > 1 {
			return ErrTrust
		}
		resultState, e := truststate.Encode(a.Result.State)
		if e != nil || !bytes.Equal(resultState, bodies["state"]) {
			return ErrTrust
		}
	}
	if len(a.References) != len(bodies) {
		return ErrTrust
	}
	seen := map[string]bool{}
	var scope *vault.Reference
	for _, r := range a.References {
		body, ok := bodies[r.Kind]
		if !ok || seen[r.Kind] || r.SHA256 != digest(body) || r.Reference.SHA256 != r.SHA256 || r.Reference.Kind != r.Kind || r.Reference.TenantID != s.TenantID {
			return ErrTrust
		}
		seen[r.Kind] = true
		if _, e := vault.EncodeReference(r.Reference); e != nil {
			return ErrTrust
		}
		prepared, e := vault.Prepare(r.Kind, s.TenantID, body, r.SHA256)
		if e != nil || r.Reference.Identity != prepared.Identity {
			return ErrTrust
		}
		if scope != nil && (scope.OwnerAccount != r.Reference.OwnerAccount || scope.Region != r.Reference.Region || scope.Bucket != r.Reference.Bucket || scope.KMSKeyARN != r.Reference.KMSKeyARN) {
			return ErrTrust
		}
		copy := r.Reference
		scope = &copy
	}
	return nil
}
func EncodeAccepted(a Accepted) ([]byte, error) {
	if e := ValidateAccepted(a); e != nil {
		return nil, e
	}
	b, e := json.Marshal(a)
	if e != nil || len(b) > MaxManifestBytes {
		return nil, ErrInvalid
	}
	return b, nil
}
func DecodeAccepted(b []byte) (Accepted, error) {
	var a Accepted
	if len(b) < 1 || len(b) > MaxManifestBytes || json.Unmarshal(b, &a) != nil {
		return a, ErrInvalid
	}
	canonical, e := EncodeAccepted(a)
	if e != nil || !bytes.Equal(b, canonical) {
		return Accepted{}, ErrTrust
	}
	return a, nil
}
func VerifyAccepted(ctx context.Context, a Accepted, v CustodyVerifier, minimum time.Time) error {
	if v == nil || minimum.IsZero() {
		return ErrInvalid
	}
	if e := ValidateAccepted(a); e != nil {
		return e
	}
	bodies, _ := Artifacts(a)
	for _, r := range a.References {
		if e := ctx.Err(); e != nil {
			return e
		}
		b, e := v.Verify(ctx, r.Reference, r.SHA256, minimum)
		if e != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return ErrTrust
		}
		if !bytes.Equal(b, bodies[r.Kind]) {
			return ErrTrust
		}
	}
	return nil
}
func ValidateHistory(a Accepted, events []ledger.Event, p truststate.Policy, live bool) error {
	if e := ValidateAccepted(a); e != nil {
		return e
	}
	if p.Keyring.TenantID != a.State.TenantID || int64(len(events)) < a.State.Receipt.Sequence {
		return ErrTrust
	}
	if a.State.Receipt.Sequence > 0 {
		event := events[a.State.Receipt.Sequence-1]
		if event.ID != a.Receipt.Payload.EventID || event.HashChain != a.Receipt.Payload.HeadHash {
			return ErrTrust
		}
	}
	if live {
		if truststate.VerifyLive(a.State, events, p) != nil {
			return ErrTrust
		}
	} else if truststate.VerifyHistorical(a.State, events, p.Keyring) != nil {
		return ErrTrust
	}
	return nil
}

// ValidateHistorySummary preserves ValidateHistory semantics against a sealed,
// context-bound ledger.HistorySummary. The summary must have requested
// a.State.Checkpoint.RecordCount and captured a.State.Receipt.Sequence (when > 0).
func ValidateHistorySummary(a Accepted, summary ledger.HistorySummary, p truststate.Policy, live bool) error {
	if e := ValidateAccepted(a); e != nil {
		return e
	}
	if !summary.IsSealed() || p.Keyring.TenantID != a.State.TenantID || summary.TenantID() != a.State.TenantID || summary.Domain() != a.State.Domain || summary.VerifiedCount() < a.State.Receipt.Sequence {
		return ErrTrust
	}
	if a.State.Receipt.Sequence > 0 {
		ref, ok := summary.EventRef(a.State.Receipt.Sequence)
		if !ok || ref.TenantID != a.State.TenantID || ref.Sequence != a.State.Receipt.Sequence || ref.ID != a.Receipt.Payload.EventID || ref.HashChain != a.Receipt.Payload.HeadHash {
			return ErrTrust
		}
	}
	if live {
		if truststate.VerifyStreamLive(a.State, summary, p) != nil {
			return ErrTrust
		}
	} else if truststate.VerifyStreamHistorical(a.State, summary, p.Keyring) != nil {
		return ErrTrust
	}
	return nil
}

// VerifyBundle is historical/offline. The keyring and optional checkpoint floor
// are caller-trusted inputs; a bundle never authenticates its own policy/latest.
func VerifyBundle(b Bundle, tenant string, keyring truststate.Keyring, minCycle int64) error {
	if b.Format != BundleFormat || tenant != b.TenantID || b.Accepted.State.TenantID != tenant || b.Accepted.State.Checkpoint.Sequence < minCycle || int64(len(b.Events)) != b.Accepted.State.Checkpoint.RecordCount {
		return ErrTrust
	}
	return ValidateHistory(b.Accepted, b.Events, truststate.Policy{Keyring: keyring}, false)
}
