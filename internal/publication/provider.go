package publication

import (
	"context"
	"sync"
	"time"

	"github.com/azharyoosuf/auditproof/internal/truststate"
)

const CustodyStatus = "retained_version_verified_independence_unverified"

// Provider uses protected operator-selected references and a read-only custody
// client. Its process-local floor rejects observed rollback/forks; independently
// protected restart floors/pointers remain an operator/deferred-custody duty.
type Provider struct {
	Journal               Journal
	Custody               CustodyVerifier
	Keyring               truststate.Keyring
	MinimumRetention      time.Time
	MaxAge, MaxFutureSkew time.Duration
	Now                   func() time.Time
	mu                    sync.Mutex
	floorCycle            int64
	floorSHA              string
}

func (p *Provider) Load(ctx context.Context, tenant string) (View, error) {
	if p == nil || p.Journal == nil || p.Custody == nil || p.Keyring.TenantID != tenant || p.MinimumRetention.IsZero() || p.MaxAge <= 0 || p.MaxFutureSkew < 0 {
		return View{}, ErrTrust
	}
	now := time.Now().UTC()
	if p.Now != nil {
		now = p.Now()
	}
	a, e := p.Journal.Current(ctx, tenant)
	if e != nil {
		return View{}, ErrTrust
	}
	if e = VerifyAccepted(ctx, a, p.Custody, p.MinimumRetention); e != nil {
		return View{}, e
	}
	sha, e := truststate.Digest(a.State)
	if e != nil {
		return View{}, ErrTrust
	}
	// Monotonic process observations; never infer latest from a storage listing.
	check := func() error {
		if a.State.Checkpoint.Sequence < p.floorCycle || (a.State.Checkpoint.Sequence == p.floorCycle && p.floorSHA != "" && p.floorSHA != sha) {
			return ErrTrust
		}
		return nil
	}
	p.mu.Lock()
	e = check()
	p.mu.Unlock()
	if e != nil {
		return View{}, e
	}
	ringBytes, e := truststate.EncodeKeyring(p.Keyring)
	if e != nil {
		return View{}, ErrTrust
	}
	ring, e := truststate.DecodeKeyring(ringBytes)
	if e != nil {
		return View{}, ErrTrust
	}
	confirm := func() error {
		p.mu.Lock()
		defer p.mu.Unlock()
		if e := check(); e != nil {
			return e
		}
		p.floorCycle = a.State.Checkpoint.Sequence
		p.floorSHA = sha
		return nil
	}
	return View{Accepted: a, Policy: truststate.Policy{Keyring: ring, Now: now, MaxAge: p.MaxAge, MaxFutureSkew: p.MaxFutureSkew}, CustodyStatus: CustodyStatus, Confirm: confirm}, nil
}

type Providers map[string]*Provider

func (p Providers) Load(ctx context.Context, tenant string) (View, error) {
	provider, ok := p[tenant]
	if !ok {
		return View{}, ErrTrust
	}
	return provider.Load(ctx, tenant)
}
func (p Providers) Keyring(tenant string) (truststate.Keyring, error) {
	provider, ok := p[tenant]
	if !ok {
		return truststate.Keyring{}, ErrTrust
	}
	b, e := truststate.EncodeKeyring(provider.Keyring)
	if e != nil {
		return truststate.Keyring{}, ErrTrust
	}
	return truststate.DecodeKeyring(b)
}
