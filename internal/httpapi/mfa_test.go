package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/mfa"
)

type mfaTransportRepo struct {
	realm      mfa.Realm
	ceremony   mfa.Ceremony
	checkError error
	checks     int
	grant      string
}

func (p *mfaTransportRepo) Realm(context.Context) (mfa.Realm, error) { return p.realm, nil }
func (p *mfaTransportRepo) GetUser(_ context.Context, s mfa.Subject) (mfa.User, error) {
	return mfa.User{Subject: s, Handle: bytes.Repeat([]byte{1}, 32), Epoch: 1}, nil
}
func (p *mfaTransportRepo) Begin(_ context.Context, c mfa.Ceremony, grant string) error {
	p.ceremony, p.grant = c, grant
	return nil
}
func (p *mfaTransportRepo) LoadCeremony(context.Context, string) (mfa.Ceremony, error) {
	return p.ceremony, nil
}
func (p *mfaTransportRepo) Finish(context.Context, string, string, string, mfa.VerifyFunc) (mfa.Verified, error) {
	return mfa.Verified{}, mfa.ErrDenied
}
func (p *mfaTransportRepo) CheckBinding(_ context.Context, _ mfa.Subject, b mfa.Binding) error {
	p.checks++
	if b.CredentialID != "synthetic-id" || b.Epoch != 1 {
		return mfa.ErrDenied
	}
	return p.checkError
}

func writeMarkedPolicy(t *testing.T, path string, cs []Credential, required bool) {
	t.Helper()
	b, err := json.Marshal(AuthFile{Credentials: cs, HumanMFARequired: required})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}

func mfaTransportServer(t *testing.T) (*Server, *mfaTransportRepo, string) {
	t.Helper()
	s := hardeningServer(t, "http://localhost", false)
	cs := []Credential{namedCredential(), {TenantID: "synthetic", PrincipalID: "worker", Kind: KindMachine, Scopes: []string{ScopeFinanceRun}, TokenHash: TokenHash("synthetic-machine")}, {TenantID: "synthetic", Role: "reader", TokenHash: TokenHash("synthetic-legacy")}}
	path := policyFixture(t, cs)
	writeMarkedPolicy(t, path, cs, true)
	s.cfg.PolicySource = FilePolicy{Path: path}
	s.auth.source = s.cfg.PolicySource
	key := bytes.Repeat([]byte{2}, 32)
	h := sha256.Sum256(key)
	p := &mfaTransportRepo{realm: mfa.Realm{RPID: "localhost", Origin: "http://localhost", KeyHash: hex.EncodeToString(h[:])}}
	m, err := mfa.New(context.Background(), p, mfa.Config{RPID: "localhost", Origin: "http://localhost", StateKey: key})
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.MFA = m
	return s, p, path
}

func TestMFARequiredCentralBearerAndOldCookieFence(t *testing.T) {
	s, _, _ := mfaTransportServer(t)
	for _, path := range []string{"/api/session", "/api/events", "/api/status", "/api/readiness", "/api/finance/runs/any", "/api/export"} {
		for _, token := range []string{"synthetic-alice", "synthetic-legacy"} {
			r := httptest.NewRequest("GET", "http://localhost"+path, nil)
			r.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != 403 || !strings.Contains(w.Body.String(), "mfa_required") {
				t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
			}
		}
	}
	r := httptest.NewRequest("GET", "http://localhost/api/session", nil)
	r.Header.Set("Authorization", "Bearer synthetic-machine")
	if who, err := s.resolveIdentity(r, false); err != nil || who.Kind != KindMachine || who.HasScope(ScopeFinanceApprove) {
		t.Fatal(who, err)
	}
	who := credentialIdentity(namedCredential())
	token, err := s.auth.newSession(who)
	if err != nil {
		t.Fatal(err)
	}
	r = httptest.NewRequest("GET", "http://localhost/api/session", nil)
	r.AddCookie(&http.Cookie{Name: s.sessionCookieName(), Value: token})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestMFASessionBindingEveryRequestAndOutage(t *testing.T) {
	for _, failure := range []error{mfa.ErrDenied, errors.New("synthetic-db-outage")} {
		s, p, _ := mfaTransportServer(t)
		token, err := s.auth.newBoundSession(credentialIdentity(namedCredential()), mfa.Binding{CredentialID: "synthetic-id", Epoch: 1})
		if err != nil {
			t.Fatal(err)
		}
		req := func() *http.Request {
			r := httptest.NewRequest("GET", "http://localhost/api/session", nil)
			r.AddCookie(&http.Cookie{Name: s.sessionCookieName(), Value: token})
			return r
		}
		for n := 0; n < 2; n++ {
			w := httptest.NewRecorder()
			s.ServeHTTP(w, req())
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"mfa_verified":true`) || strings.Contains(w.Body.String(), "synthetic-id") {
				t.Fatal(w.Code, w.Body.String())
			}
		}
		if p.checks != 2 {
			t.Fatal("binding not checked per request")
		}
		p.checkError = failure
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req())
		want := 503
		if errors.Is(failure, mfa.ErrDenied) {
			want = 401
		}
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		p.checkError = nil
		w = httptest.NewRecorder()
		s.ServeHTTP(w, req())
		if w.Code != 401 {
			t.Fatal("invalidated session resurrected", w.Code)
		}
	}
}

func TestMFAEnrollmentPreauthOnlyAndCSRF(t *testing.T) {
	s, p, _ := mfaTransportServer(t)
	ticket := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32))
	body := `{"token":"synthetic-alice","enrollment_ticket":"` + ticket + `"}`
	r := httptest.NewRequest("POST", "http://localhost/api/session/mfa/enroll", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 || len(w.Result().Cookies()) != 0 {
		t.Fatal(w.Code)
	}
	r = httptest.NewRequest("POST", "http://localhost/api/session/mfa/enroll", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost")
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	cs := w.Result().Cookies()
	if len(cs) != 1 || cs[0].Name != s.mfaCookieName() || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteStrictMode || cs[0].Path != "/" || cs[0].MaxAge != 300 || cs[0].Domain != "" {
		t.Fatal(cs)
	}
	if len(s.auth.sessions) != 0 || p.grant == "" || strings.Contains(w.Body.String(), ticket) || strings.Contains(w.Body.String(), cs[0].Value) {
		t.Fatal("preauth created session or leaked capability")
	}
	var start mfa.BeginResult
	if err := json.Unmarshal(w.Body.Bytes(), &start); err != nil {
		t.Fatal(err)
	}
	finish := `{"ceremony_id":"` + start.CeremonyID + `","csrf_token":"` + start.CSRFToken + `","credential":{}}`
	r = httptest.NewRequest("POST", "http://localhost/api/session/mfa/enroll/finish", strings.NewReader(finish))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost")
	r.AddCookie(cs[0])
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("missing CSRF header accepted", w.Code)
	}
	r = httptest.NewRequest("POST", "http://localhost/api/session/mfa/enroll/finish", strings.NewReader(finish))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost")
	r.Header.Set("X-CSRF-Token", start.CSRFToken)
	r.AddCookie(cs[0])
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 401 || len(s.auth.sessions) != 0 {
		t.Fatal("denied ceremony minted session", w.Code)
	}
}

func TestMFAMarkerConfigurationFailsClosed(t *testing.T) {
	s, _, path := mfaTransportServer(t)
	if err := validateMFAConfig(s.cfg); err != nil {
		t.Fatal(err)
	}
	cfg := s.cfg
	cfg.MFA = nil
	if err := validateMFAConfig(cfg); err == nil {
		t.Fatal("marked policy accepted without manager")
	}
	cs, err := s.auth.policy(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	writeMarkedPolicy(t, path, cs, false)
	if err := validateMFAConfig(s.cfg); err == nil {
		t.Fatal("unmarked policy accepted manager")
	}
	r := httptest.NewRequest("GET", "http://localhost/api/session", nil)
	r.Header.Set("Authorization", "Bearer synthetic-machine")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatal("live marker removal fell back", w.Code)
	}
}
