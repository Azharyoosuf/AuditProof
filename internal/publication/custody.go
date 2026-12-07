package publication

import (
	"context"
	"time"

	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

// S3Custody keeps publishing and independently scoped readback credentials
// separate. Same process/account still does not prove independent custody.
type S3Custody struct {
	Publisher *vault.Publisher
	Verifier  *vault.Verifier
}

func (s S3Custody) Publish(ctx context.Context, a vault.Artifact, t time.Time) (vault.Reference, error) {
	if s.Publisher == nil {
		return vault.Reference{}, ErrTrust
	}
	return s.Publisher.Publish(ctx, a, t)
}
func (s S3Custody) Verify(ctx context.Context, r vault.Reference, sha string, t time.Time) ([]byte, error) {
	if s.Verifier == nil {
		return nil, ErrTrust
	}
	return s.Verifier.Verify(ctx, r, sha, t)
}

// Bootstrap requires independent explicit pins. It never signs or invents a key,
// genesis receipt, checkpoint timestamp or owner retention interval.
func Bootstrap(ctx context.Context, j LocalJournal, c Custody, state truststate.State, r receipts.Receipt, p truststate.Policy, pinnedStateSHA, pinnedReceiptSHA string, until time.Time) (Accepted, error) {
	if c == nil || !validSHA(pinnedStateSHA) || !validSHA(pinnedReceiptSHA) || j.GenesisStateSHA256 != pinnedStateSHA || j.TenantID != state.TenantID {
		return Accepted{}, ErrInvalid
	}
	d, e := truststate.Digest(state)
	if e != nil || d != pinnedStateSHA {
		return Accepted{}, ErrTrust
	}
	reconstructed, e := truststate.Bootstrap(r, state.Checkpoint, nil, p, pinnedReceiptSHA)
	if e != nil {
		return Accepted{}, ErrTrust
	}
	d, e = truststate.Digest(reconstructed)
	if e != nil || d != pinnedStateSHA {
		return Accepted{}, ErrTrust
	}
	a := Accepted{Format: Format, State: state, Receipt: r, References: []ArtifactRef{}}
	bodies, e := Artifacts(a)
	if e != nil {
		return Accepted{}, e
	}
	for _, kind := range []string{"keyring", "receipt", "state"} {
		body := bodies[kind]
		sha := digest(body)
		artifact, e := vault.Prepare(kind, state.TenantID, body, sha)
		if e != nil {
			return Accepted{}, ErrTrust
		}
		ref, e := c.Publish(ctx, artifact, until)
		if e != nil {
			return Accepted{}, e
		}
		a.References = append(a.References, ArtifactRef{Kind: kind, SHA256: sha, Reference: ref})
	}
	if e = VerifyAccepted(ctx, a, c, until); e != nil {
		return Accepted{}, e
	}
	if e = j.Initialize(ctx, a); e != nil {
		return Accepted{}, e
	}
	return a, nil
}
