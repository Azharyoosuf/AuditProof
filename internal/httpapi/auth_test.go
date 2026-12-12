package httpapi

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLivePolicySessionBinding(t *testing.T) {
	ctx := context.Background()
	c := namedCredential()
	p := policyFixture(t, []Credential{c})
	a := auth{source: FilePolicy{Path: p}}
	who, ok, err := a.authenticate(ctx, "synthetic-alice")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	token, err := a.newSession(who)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := a.getSession(ctx, token)
	if err != nil || !ok || got.CSRF == "" || !got.HasScope(ScopeFinanceImport) {
		t.Fatal(got, ok, err)
	}
	b, _ := json.Marshal(got)
	if strings.Contains(string(b), c.TokenHash) || strings.Contains(string(b), token) || strings.Contains(string(b), "synthetic-alice") {
		t.Fatal("session leaks credential")
	}
	c.Roles = []string{"auditor"}
	writePolicy(t, p, []Credential{c})
	got, ok, err = a.getSession(ctx, token)
	if err != nil || !ok || got.HasScope(ScopeFinanceImport) || !got.HasScope(ScopeEvidenceExport) {
		t.Fatal("stale role", ok, err)
	}
	for _, field := range []string{"tenant", "principal", "kind", "rotation", "revocation"} {
		t.Run(field, func(t *testing.T) {
			changed := c
			switch field {
			case "tenant":
				changed.TenantID = "other"
			case "principal":
				changed.PrincipalID = "bob"
			case "kind":
				changed.Kind = KindMachine
				changed.Roles = nil
				changed.Scopes = []string{ScopeFinanceRun}
			case "rotation":
				changed.TokenHash = TokenHash("synthetic-new")
			case "revocation":
				changed.Revoked = true
			}
			writePolicy(t, p, []Credential{c})
			who, ok, err := a.authenticate(ctx, "synthetic-alice")
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
			cookie, err := a.newSession(who)
			if err != nil {
				t.Fatal(err)
			}
			writePolicy(t, p, []Credential{changed})
			if _, ok, err := a.getSession(ctx, cookie); err != nil || ok {
				t.Fatal("binding accepted", ok, err)
			}
			if _, err := a.newSession(who); err == nil {
				t.Fatal("mint accepted stale identity")
			}
			if field == "rotation" || field == "revocation" {
				if _, ok, err := a.authenticate(ctx, "synthetic-alice"); err != nil || ok {
					t.Fatal("old bearer accepted", ok, err)
				}
			}
		})
	}
	writePolicy(t, p, []Credential{c})
	who, _, _ = a.authenticate(ctx, "synthetic-alice")
	token, err = a.newSession(who)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if _, _, err = a.authenticate(ctx, "synthetic-alice"); err == nil {
		t.Fatal("missing policy stale fallback")
	}
	if _, _, err = a.getSession(ctx, token); err == nil {
		t.Fatal("missing session policy stale fallback")
	}
	if err = os.WriteFile(p, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = a.getSession(ctx, token); err == nil {
		t.Fatal("malformed session policy fallback")
	}
}
func TestSessionBoundsAndExpiry(t *testing.T) {
	ctx := context.Background()
	c := namedCredential()
	now := time.Now()
	a := auth{credentials: []Credential{c}, now: func() time.Time { return now }}
	who, _, err := a.authenticate(ctx, "synthetic-alice")
	if err != nil {
		t.Fatal(err)
	}
	first, err := a.newSession(who)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := a.sessions[[32]byte{}]; ok {
		t.Fatal("unhashed session")
	}
	for n := 1; n < 1000; n++ {
		if _, err := a.newSession(who); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.newSession(who); err == nil {
		t.Fatal("capacity bypass")
	}
	now = now.Add(8 * time.Hour)
	if _, ok, err := a.getSession(ctx, first); err != nil || ok {
		t.Fatal("expired session accepted")
	}
	if _, err := a.newSession(who); err != nil || len(a.sessions) != 1 {
		t.Fatal("expired entries not evicted", err)
	}
	if _, ok, err := a.getSession(ctx, "unknown"); err != nil || ok {
		t.Fatal("unknown cookie accepted")
	}
	machine := c
	machine.Kind = KindMachine
	machine.Roles = nil
	machine.Scopes = []string{ScopeFinanceRun}
	a.credentials = []Credential{machine}
	who, _, err = a.authenticate(ctx, "synthetic-alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.newSession(who); err == nil {
		t.Fatal("machine browser session")
	}
}
func TestLoginBounds(t *testing.T) {
	now := time.Now()
	a := auth{now: func() time.Time { return now }}
	for n := 0; n < 10; n++ {
		if !a.allowLogin("peer") {
			t.Fatal("early refusal")
		}
	}
	if a.allowLogin("peer") {
		t.Fatal("attempt bound bypass")
	}
	now = now.Add(time.Minute)
	if !a.allowLogin("peer") {
		t.Fatal("window not expired")
	}
	for n := 0; n < 4096; n++ {
		a.attempts[time.Unix(int64(n), 0).String()] = attempt{Count: 1, Until: now.Add(time.Minute)}
	}
	if a.allowLogin("new peer") {
		t.Fatal("peer capacity bypass")
	}
}
func TestConcurrentSessions(t *testing.T) {
	c := namedCredential()
	a := auth{credentials: []Credential{c}}
	ctx := context.Background()
	who, _, err := a.authenticate(ctx, "synthetic-alice")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for n := 0; n < 20; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			token, err := a.newSession(who)
			if err != nil {
				t.Error(err)
				return
			}
			if _, ok, err := a.getSession(ctx, token); err != nil || !ok {
				t.Error("missing concurrent session", err)
			}
		}()
	}
	wg.Wait()
}

type deadlinePolicy struct {
	credential Credential
	seen       bool
	t          *testing.T
}

func (p *deadlinePolicy) Credentials(ctx context.Context) ([]Credential, error) {
	p.t.Helper()
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > 3*time.Second || time.Until(deadline) <= 0 {
		p.t.Error("session mint lacks bounded policy deadline")
	}
	p.seen = true
	return []Credential{p.credential}, nil
}
func TestSessionMintPolicyDeadline(t *testing.T) {
	c := namedCredential()
	p := &deadlinePolicy{credential: c, t: t}
	a := auth{source: p}
	if _, err := a.newSession(credentialIdentity(c)); err != nil {
		t.Fatal(err)
	}
	if !p.seen {
		t.Fatal("mint omitted live policy lookup")
	}
}
