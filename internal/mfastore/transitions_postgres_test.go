package mfastore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/mfa"
	"github.com/jackc/pgx/v5"
)

// These are repository state-machine tests. Ciphertext and verifier callbacks are
// deliberate fixtures; they do not exercise WebAuthn or credential encryption.
type transitionFixture struct {
	ctx        context.Context
	store      *Store
	admin      *Admin
	subject    mfa.Subject
	credential mfa.CredentialRecord
	binding    mfa.Binding
}

func fixtureHash(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		t.Fatal(e)
	}
	return hex.EncodeToString(b)
}
func newTransitionFixture(t *testing.T) *transitionFixture {
	t.Helper()
	if os.Getenv("AUDITPROOF_MFA_DISPOSABLE_FIXTURE_APPROVED") != "yes" {
		t.Skip("separately approved disposable MFA fixture required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	s, e := New(ctx, os.Getenv("AUDITPROOF_MFA_TEST_RUNTIME_URL"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	a, e := NewAdmin(ctx, os.Getenv("AUDITPROOF_MFA_TEST_ADMIN_URL"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(a.Close)
	f := &transitionFixture{ctx: ctx, store: s, admin: a, subject: mfa.Subject{TenantID: "mfa-transition-fixture", PrincipalID: fixtureHash(t), TokenHash: fixtureHash(t)}, credential: mfa.CredentialRecord{ID: fixtureHash(t), Ciphertext: []byte("opaque fixture credential"), SignCount: 0}}
	grant := fixtureHash(t)
	u, e := a.Grant(ctx, f.subject, grant, "disposable transition regression", false)
	if e != nil {
		t.Fatal(e)
	}
	c := f.ceremony(t, mfa.Registration, u.Epoch)
	if e = s.Begin(ctx, c, grant); e != nil {
		t.Fatal(e)
	}
	v, e := s.Finish(ctx, c.IDHash, c.CookieHash, c.CSRFHash, func(latest mfa.User, ceremony mfa.Ceremony) (mfa.CredentialRecord, error) {
		if latest.Subject != f.subject || ceremony.IDHash != c.IDHash {
			return mfa.CredentialRecord{}, mfa.ErrDenied
		}
		return f.credential, nil
	})
	if e != nil {
		t.Fatal(e)
	}
	f.binding = v.Binding
	return f
}
func (f *transitionFixture) ceremony(t *testing.T, kind string, epoch int64) mfa.Ceremony {
	t.Helper()
	return mfa.Ceremony{IDHash: fixtureHash(t), Subject: f.subject, Kind: kind, Epoch: epoch, SessionData: json.RawMessage(`{}`), CookieHash: fixtureHash(t), CSRFHash: fixtureHash(t)}
}
func (f *transitionFixture) login(t *testing.T) mfa.Ceremony {
	t.Helper()
	c := f.ceremony(t, mfa.Login, f.binding.Epoch)
	if e := f.store.Begin(f.ctx, c, ""); e != nil {
		t.Fatal(e)
	}
	return c
}
func TestPostgresConcurrentDuplicateFinish(t *testing.T) {
	if os.Getenv("AUDITPROOF_MFA_TEST_MIGRATION_URL") == "" {
		t.Skip("dedicated lock observation connection required")
	}
	f := newTransitionFixture(t)
	observer, e := pgx.Connect(f.ctx, os.Getenv("AUDITPROOF_MFA_TEST_MIGRATION_URL"))
	if e != nil {
		t.Fatal("fixture observer unavailable")
	}
	defer observer.Close(f.ctx)
	second, e := New(f.ctx, os.Getenv("AUDITPROOF_MFA_TEST_RUNTIME_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer second.Close()
	c := f.login(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce atomic.Bool
	unblock := func() {
		if releaseOnce.CompareAndSwap(false, true) {
			close(release)
		}
	}
	defer unblock()
	results := make(chan error, 2)
	var calls atomic.Int32
	verify := func(u mfa.User, actual mfa.Ceremony) (mfa.CredentialRecord, error) {
		if calls.Add(1) == 1 {
			close(entered)
			select {
			case <-release:
			case <-f.ctx.Done():
				return mfa.CredentialRecord{}, mfa.ErrUnavailable
			}
		}
		if u.Subject != f.subject || actual.IDHash != c.IDHash {
			return mfa.CredentialRecord{}, mfa.ErrDenied
		}
		r := f.credential
		r.SignCount = 1
		return r, nil
	}
	go func() { _, e := f.store.Finish(f.ctx, c.IDHash, c.CookieHash, c.CSRFHash, verify); results <- e }()
	select {
	case <-entered:
	case <-f.ctx.Done():
		t.Fatal("first verifier did not enter")
	}
	// The second request must reach SQL while the first verifier holds its
	// transaction. Observe a lock edge to that first transaction, rather than
	// relying on goroutine launch timing.
	var holderPID uint32
	if e := observer.QueryRow(f.ctx, `SELECT l.pid FROM pg_catalog.pg_locks l JOIN pg_catalog.pg_stat_activity a ON a.pid=l.pid WHERE l.locktype='advisory' AND l.granted AND l.objid=470124901 AND a.state='idle in transaction' AND a.query LIKE '%auditproof_auth.runtime%'`).Scan(&holderPID); e != nil {
		t.Fatal("first verifier lock holder not observable")
	}
	go func() { _, e := second.Finish(f.ctx, c.IDHash, c.CookieHash, c.CSRFHash, verify); results <- e }()
	waitCtx, waitCancel := context.WithTimeout(f.ctx, 3*time.Second)
	defer waitCancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var blocked bool
		if e := observer.QueryRow(waitCtx, `SELECT EXISTS(SELECT 1 FROM pg_catalog.pg_stat_activity a JOIN pg_catalog.pg_locks l ON l.pid=a.pid WHERE NOT l.granted AND a.wait_event_type='Lock' AND a.query LIKE '%auditproof_auth.runtime%' AND $1::integer=ANY(pg_catalog.pg_blocking_pids(a.pid)))`, holderPID).Scan(&blocked); e != nil {
			t.Fatal("second finish lock wait not observed")
		}
		if blocked {
			break
		}
		select {
		case e := <-results:
			t.Fatalf("finish completed before observed overlap: %v", e)
		case <-waitCtx.Done():
			t.Fatal("second finish did not block on first")
		case <-ticker.C:
		}
	}
	unblock()
	successes, denials := 0, 0
	for i := 0; i < 2; i++ {
		e := <-results
		if e == nil {
			successes++
		} else if errors.Is(e, mfa.ErrDenied) {
			denials++
		} else {
			t.Fatalf("unexpected concurrent finish error: %v", e)
		}
	}
	if successes != 1 || denials != 1 || calls.Load() != 1 {
		t.Fatalf("success=%d denied=%d verifier calls=%d", successes, denials, calls.Load())
	}
	u, e := f.store.GetUser(f.ctx, f.subject)
	if e != nil || len(u.Credentials) != 1 || u.Credentials[0].SignCount != 1 {
		t.Fatalf("duplicate finish durable state: %+v, %v", u, e)
	}
}
func TestPostgresWrongCookieAndCSRFConsumeChallenge(t *testing.T) {
	for _, binding := range []string{"cookie", "csrf"} {
		t.Run(binding, func(t *testing.T) {
			f := newTransitionFixture(t)
			c := f.login(t)
			cookie, csrf := c.CookieHash, c.CSRFHash
			if binding == "cookie" {
				cookie = fixtureHash(t)
			} else {
				csrf = fixtureHash(t)
			}
			calls := 0
			verify := func(mfa.User, mfa.Ceremony) (mfa.CredentialRecord, error) { calls++; return f.credential, nil }
			if _, e := f.store.Finish(f.ctx, c.IDHash, cookie, csrf, verify); !errors.Is(e, mfa.ErrDenied) {
				t.Fatalf("wrong binding accepted: %v", e)
			}
			if _, e := f.store.Finish(f.ctx, c.IDHash, c.CookieHash, c.CSRFHash, verify); !errors.Is(e, mfa.ErrDenied) {
				t.Fatalf("failed binding replay accepted: %v", e)
			}
			if calls != 0 {
				t.Fatal("verifier invoked for wrong binding or consumed challenge")
			}
		})
	}
}
func TestPostgresPrincipalChallengeQuota(t *testing.T) {
	f := newTransitionFixture(t)
	for i := 0; i < 3; i++ {
		f.login(t)
	}
	c := f.ceremony(t, mfa.Login, f.binding.Epoch)
	if e := f.store.Begin(f.ctx, c, ""); !errors.Is(e, mfa.ErrCapacity) {
		t.Fatalf("fourth active challenge accepted: %v", e)
	}
}
func TestPostgresMonotonicCountersIncludingZero(t *testing.T) {
	f := newTransitionFixture(t)
	persisted := uint32(0)
	for _, step := range []struct {
		counter uint32
		accept  bool
	}{{0, true}, {1, true}, {1, false}, {0, false}, {2, true}} {
		c := f.login(t)
		calls := 0
		_, e := f.store.Finish(f.ctx, c.IDHash, c.CookieHash, c.CSRFHash, func(u mfa.User, _ mfa.Ceremony) (mfa.CredentialRecord, error) {
			calls++
			if len(u.Credentials) != 1 || u.Credentials[0].SignCount != persisted {
				return mfa.CredentialRecord{}, mfa.ErrUnavailable
			}
			r := f.credential
			r.SignCount = step.counter
			return r, nil
		})
		if step.accept {
			if e != nil {
				t.Fatalf("counter %d rejected: %v", step.counter, e)
			}
			persisted = step.counter
		} else if !errors.Is(e, mfa.ErrDenied) {
			t.Fatalf("nonmonotonic counter %d accepted: %v", step.counter, e)
		}
		if calls != 1 {
			t.Fatal("verifier did not receive latest state")
		}
		u, e := f.store.GetUser(f.ctx, f.subject)
		if e != nil || len(u.Credentials) != 1 || u.Credentials[0].SignCount != persisted {
			t.Fatalf("durable counter mismatch: %+v %v", u, e)
		}
		if !step.accept {
			if _, e := f.store.LoadCeremony(f.ctx, c.IDHash); !errors.Is(e, mfa.ErrDenied) {
				t.Fatalf("counter denial left reusable challenge: %v", e)
			}
		}
	}
}
func TestPostgresCanceledFinishRollsBackConsumption(t *testing.T) {
	f := newTransitionFixture(t)
	c := f.login(t)
	ctx, cancel := context.WithCancel(f.ctx)
	defer cancel()
	calls := 0
	_, e := f.store.Finish(ctx, c.IDHash, c.CookieHash, c.CSRFHash, func(mfa.User, mfa.Ceremony) (mfa.CredentialRecord, error) {
		calls++
		cancel()
		r := f.credential
		r.SignCount = 1
		return r, nil
	})
	if !errors.Is(e, mfa.ErrUnavailable) || calls != 1 {
		t.Fatalf("canceled verification result=%v calls=%d", e, calls)
	}
	if _, e := f.store.LoadCeremony(f.ctx, c.IDHash); e != nil {
		t.Fatalf("cancellation consumed challenge: %v", e)
	}
	u, e := f.store.GetUser(f.ctx, f.subject)
	if e != nil || len(u.Credentials) != 1 || u.Credentials[0].SignCount != 0 {
		t.Fatalf("cancellation modified credential: %+v %v", u, e)
	}
	if _, e := f.store.Finish(f.ctx, c.IDHash, c.CookieHash, c.CSRFHash, func(mfa.User, mfa.Ceremony) (mfa.CredentialRecord, error) {
		r := f.credential
		r.SignCount = 1
		return r, nil
	}); e != nil {
		t.Fatalf("retry after cancellation failed: %v", e)
	}
}
func TestPostgresRecoveryInvalidatesPendingCeremony(t *testing.T) {
	f := newTransitionFixture(t)
	c := f.login(t)
	u, e := f.admin.Grant(f.ctx, f.subject, fixtureHash(t), "fixture recovery invalidation", true)
	if e != nil {
		t.Fatal(e)
	}
	if u.Epoch != f.binding.Epoch+1 || len(u.Credentials) != 0 {
		t.Fatal("recovery did not advance epoch and revoke credentials")
	}
	if e := f.store.CheckBinding(f.ctx, f.subject, f.binding); !errors.Is(e, mfa.ErrDenied) {
		t.Fatalf("old session survived recovery: %v", e)
	}
	if _, e := f.store.LoadCeremony(f.ctx, c.IDHash); !errors.Is(e, mfa.ErrDenied) {
		t.Fatalf("pending ceremony survived recovery: %v", e)
	}
	calls := 0
	if _, e := f.store.Finish(f.ctx, c.IDHash, c.CookieHash, c.CSRFHash, func(mfa.User, mfa.Ceremony) (mfa.CredentialRecord, error) { calls++; return f.credential, nil }); !errors.Is(e, mfa.ErrDenied) {
		t.Fatalf("old ceremony finish after recovery: %v", e)
	}
	if calls != 0 {
		t.Fatal("revoked ceremony reached verifier")
	}
}
