package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/azharyoosuf/auditproof/internal/mfa"
)

type identity struct {
	TenantID       string   `json:"tenant_id"`
	PrincipalID    string   `json:"principal_id,omitempty"`
	Kind           string   `json:"kind,omitempty"`
	Roles          []string `json:"roles,omitempty"`
	Scopes         []string `json:"scopes"`
	Role           string   `json:"role,omitempty"`
	CSRF           string   `json:"csrf_token,omitempty"`
	MFAVerified    bool     `json:"mfa_verified,omitempty"`
	credentialHash string
	mfaBinding     mfa.Binding
}
type Identity = identity

func (i identity) HasScope(scope string) bool {
	for _, s := range i.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}
func (i identity) RequireNamedScope(scope string) error {
	if i.PrincipalID == "" || (i.Kind != KindHuman && i.Kind != KindMachine) || !i.HasScope(scope) {
		return errors.New("permission denied")
	}
	return nil
}
func credentialIdentity(c Credential) identity {
	i := identity{TenantID: c.TenantID, PrincipalID: c.PrincipalID, Kind: c.Kind, Role: c.Role, Roles: append([]string(nil), c.Roles...), Scopes: []string{}, credentialHash: c.TokenHash}
	add := func(scopes ...string) {
		for _, s := range scopes {
			if !i.HasScope(s) {
				i.Scopes = append(i.Scopes, s)
			}
		}
	}
	if c.PrincipalID == "" {
		add(ScopeEventsRead, ScopeEvidenceExport)
		if c.Role == "writer" {
			add(ScopeEventsAppend)
		}
	} else if c.Kind == KindMachine {
		add(c.Scopes...)
	} else {
		add(ScopeEventsRead, ScopeFinanceView)
		for _, r := range c.Roles {
			switch r {
			case "preparer":
				add(ScopeFinanceImport, ScopeFinanceRun, ScopeFinancePropose)
			case "reviewer":
				add(ScopeFinancePropose, ScopeFinanceReview, ScopeFinanceApprove, ScopeFinanceExport, ScopeEvidenceExport, ScopeFinanceSchedule, ScopeFinanceReport)
			case "auditor":
				add(ScopeFinanceExport, ScopeEvidenceExport)
			}
		}
	}
	return i
}

type session struct {
	Who          identity
	Expires      time.Time
	LastActivity time.Time
}

func (s session) expired(now time.Time) bool {
	return !now.Before(s.Expires) || !now.Before(s.LastActivity.Add(15*time.Minute))
}

type auth struct {
	credentials []Credential
	source      PolicySource
	now         func() time.Time
	mu          sync.Mutex
	sessions    map[[32]byte]session
	attempts    map[string]attempt
}
type attempt struct {
	Count int
	Until time.Time
}

func RandomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func TokenHash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func (a *auth) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}
func (a *auth) policy(ctx context.Context) ([]Credential, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cs := a.credentials
	if a.source != nil {
		var err error
		cs, err = a.source.Credentials(ctx)
		if err != nil {
			return nil, err
		}
	}
	if err := ValidateCredentials(cs); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return cs, nil
}
func (a *auth) authenticate(ctx context.Context, token string) (identity, bool, error) {
	cs, err := a.policy(ctx)
	if err != nil {
		return identity{}, false, err
	}
	if len(token) == 0 || len(token) > 4096 {
		return identity{}, false, nil
	}
	h := TokenHash(token)
	for _, c := range cs {
		if subtle.ConstantTimeCompare([]byte(h), []byte(c.TokenHash)) == 1 && !c.Revoked {
			return credentialIdentity(c), true, nil
		}
	}
	return identity{}, false, nil
}
func (a *auth) current(ctx context.Context, who identity) (identity, bool, error) {
	cs, err := a.policy(ctx)
	if err != nil {
		return identity{}, false, err
	}
	for _, c := range cs {
		if c.TokenHash == who.credentialHash && !c.Revoked && c.TenantID == who.TenantID && c.PrincipalID == who.PrincipalID && c.Kind == who.Kind {
			return credentialIdentity(c), true, nil
		}
	}
	return identity{}, false, nil
}

func (a *auth) newSession(who identity) (string, error) {
	return a.newBoundSession(who, mfa.Binding{})
}

func (a *auth) newBoundSession(who identity, binding mfa.Binding) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	current, ok, err := a.current(ctx, who)
	if err != nil {
		return "", err
	}
	if !ok || current.Kind == KindMachine {
		return "", errors.New("session identity unavailable")
	}
	who = current
	if binding.CredentialID != "" {
		if current.Kind != KindHuman || binding.Epoch <= 0 {
			return "", errors.New("invalid MFA session")
		}
		who.mfaBinding, who.MFAVerified = binding, true
	}
	token, err := RandomToken()
	if err != nil {
		return "", err
	}
	who.CSRF, err = RandomToken()
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	for k, s := range a.sessions {
		if s.expired(now) {
			delete(a.sessions, k)
		}
	}
	if len(a.sessions) >= 1000 {
		return "", errors.New("session capacity reached")
	}
	if a.sessions == nil {
		a.sessions = map[[32]byte]session{}
	}
	a.sessions[sha256.Sum256([]byte(token))] = session{Who: who, Expires: now.Add(8 * time.Hour), LastActivity: now}
	return token, nil
}

func (a *auth) getSession(ctx context.Context, token string) (identity, bool, error) {
	if len(token) == 0 || len(token) > 4096 {
		return identity{}, false, nil
	}
	k := sha256.Sum256([]byte(token))
	a.mu.Lock()
	s, ok := a.sessions[k]
	if !ok || s.expired(a.clock()) {
		delete(a.sessions, k)
		a.mu.Unlock()
		return identity{}, false, nil
	}
	a.mu.Unlock()
	who, ok, err := a.current(ctx, s.Who)
	if err != nil {
		return identity{}, false, err
	}
	if !ok {
		a.mu.Lock()
		delete(a.sessions, k)
		a.mu.Unlock()
		return identity{}, false, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return identity{}, false, err
	}
	latest, exists := a.sessions[k]
	if !exists || latest.expired(a.clock()) {
		delete(a.sessions, k)
		return identity{}, false, nil
	}
	who.CSRF = latest.Who.CSRF
	who.mfaBinding, who.MFAVerified = latest.Who.mfaBinding, latest.Who.MFAVerified
	return who, true, nil
}

func (a *auth) deleteSession(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, sha256.Sum256([]byte(token)))
}

// Activity is recorded only after request authentication, including CSRF checks.
func (a *auth) touchSession(ctx context.Context, token string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	k := sha256.Sum256([]byte(token))
	s, ok := a.sessions[k]
	now := a.clock()
	if !ok || s.expired(now) {
		delete(a.sessions, k)
		return false, nil
	}
	s.LastActivity = now
	a.sessions[k] = s
	return true, nil
}

func (a *auth) allowLogin(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	for k, v := range a.attempts {
		if !now.Before(v.Until) {
			delete(a.attempts, k)
		}
	}
	v := a.attempts[ip]
	if v.Count >= 10 {
		return false
	}
	if len(a.attempts) >= 4096 && v.Count == 0 {
		return false
	}
	if v.Count == 0 {
		v.Until = now.Add(time.Minute)
	}
	v.Count++
	if a.attempts == nil {
		a.attempts = map[string]attempt{}
	}
	a.attempts[ip] = v
	return true
}
