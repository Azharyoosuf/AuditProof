package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/azharyoosuf/auditproof/internal/mfa"
)

type mfaPolicy interface {
	HumanMFARequired(context.Context) (bool, error)
}

func validateMFAConfig(cfg Config) error {
	p, ok := cfg.PolicySource.(mfaPolicy)
	if !ok {
		if cfg.MFA != nil {
			return errors.New("MFA requires a live marked credential policy")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	required, err := p.HumanMFARequired(ctx)
	if err != nil || required != (cfg.MFA != nil) {
		return errors.New("MFA configuration and credential policy mismatch")
	}
	if cfg.MFA != nil && cfg.MFA.Realm().Origin != cfg.Origin {
		return errors.New("MFA origin mismatch")
	}
	return nil
}

func (s *Server) requiredMFA(ctx context.Context) (bool, error) {
	required := s.cfg.MFA != nil
	if p, ok := s.cfg.PolicySource.(mfaPolicy); ok {
		marked, err := p.HumanMFARequired(ctx)
		if err != nil {
			return true, err
		}
		if marked != required {
			return true, mfa.ErrUnavailable
		}
	}
	return required, ctx.Err()
}

func mfaSubject(who identity) mfa.Subject {
	return mfa.Subject{TenantID: who.TenantID, PrincipalID: who.PrincipalID, TokenHash: who.credentialHash}
}

func (s *Server) recheckMFASubject(ctx context.Context, subject mfa.Subject) error {
	required, err := s.requiredMFA(ctx)
	if err != nil {
		return err
	}
	if !required {
		return mfa.ErrDenied
	}
	who := identity{TenantID: subject.TenantID, PrincipalID: subject.PrincipalID, Kind: KindHuman, credentialHash: subject.TokenHash}
	_, ok, err := s.auth.current(ctx, who)
	if err != nil {
		return err
	}
	if !ok {
		return mfa.ErrDenied
	}
	return nil
}

func (s *Server) mfaCookieName() string {
	if s.secure {
		return "__Host-auditproof_mfa"
	}
	return "auditproof_mfa"
}

func (s *Server) setMFACookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: s.mfaCookieName(), Value: value, Path: "/", HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func mfaProblem(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, mfa.ErrDenied):
		problem(w, 401, "mfa_denied")
	case errors.Is(err, mfa.ErrCapacity):
		problem(w, 429, "mfa_capacity")
	default:
		problem(w, 503, "mfa_unavailable")
	}
}

func (s *Server) beginMFA(w http.ResponseWriter, r *http.Request, who identity, kind, ticket string) {
	if r.Header.Get("Origin") != s.cfg.Origin {
		problem(w, 403, "cross_origin_request")
		return
	}
	if err := s.recheckMFASubject(r.Context(), mfaSubject(who)); err != nil {
		mfaProblem(w, err)
		return
	}
	out, err := s.cfg.MFA.Begin(r.Context(), mfaSubject(who), kind, ticket)
	if err != nil {
		mfaProblem(w, err)
		return
	}
	if err := s.recheckMFASubject(r.Context(), mfaSubject(who)); err != nil {
		mfaProblem(w, err)
		return
	}
	s.setMFACookie(w, out.CookieToken, 300)
	writeJSON(w, http.StatusAccepted, struct {
		MFARequired bool `json:"mfa_required"`
		mfa.BeginResult
	}{true, out})
}

func (s *Server) beginMFAEnrollment(w http.ResponseWriter, r *http.Request) {
	if s.cfg.MFA == nil {
		problem(w, 404, "route_not_found")
		return
	}
	if r.Header.Get("Origin") != s.cfg.Origin {
		problem(w, 403, "cross_origin_request")
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !s.auth.allowLogin(ip) {
		problem(w, 429, "rate_limit")
		return
	}
	var in struct {
		Token  string `json:"token"`
		Ticket string `json:"enrollment_ticket"`
	}
	if decode(w, r, &in, 8192) != nil {
		problem(w, 400, "invalid_request")
		return
	}
	who, ok, err := s.auth.authenticate(r.Context(), in.Token)
	if err != nil {
		problem(w, 503, "credential_policy_unavailable")
		return
	}
	if !ok || who.Kind != KindHuman || who.PrincipalID == "" {
		problem(w, 401, "invalid_credentials")
		return
	}
	s.beginMFA(w, r, who, mfa.Registration, in.Ticket)
}

func (s *Server) finishMFALogin(w http.ResponseWriter, r *http.Request) { s.finishMFA(w, r, mfa.Login) }
func (s *Server) finishMFAEnrollment(w http.ResponseWriter, r *http.Request) {
	s.finishMFA(w, r, mfa.Registration)
}

func (s *Server) finishMFA(w http.ResponseWriter, r *http.Request, kind string) {
	if s.cfg.MFA == nil {
		problem(w, 404, "route_not_found")
		return
	}
	if r.Header.Get("Origin") != s.cfg.Origin {
		problem(w, 403, "cross_origin_request")
		return
	}
	var in struct {
		ID         string          `json:"ceremony_id"`
		CSRF       string          `json:"csrf_token"`
		Credential json.RawMessage `json:"credential"`
	}
	if decode(w, r, &in, mfa.MaxPayloadBytes) != nil {
		problem(w, 400, "invalid_request")
		return
	}
	cookie, err := r.Cookie(s.mfaCookieName())
	if err != nil || in.CSRF == "" || subtle.ConstantTimeCompare([]byte(in.CSRF), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
		problem(w, 403, "csrf_invalid")
		return
	}
	verified, err := s.cfg.MFA.Finish(r.Context(), kind, in.ID, cookie.Value, in.CSRF, in.Credential, s.recheckMFASubject)
	s.setMFACookie(w, "", -1)
	if err != nil {
		mfaProblem(w, err)
		return
	}
	if kind == mfa.Registration {
		writeJSON(w, http.StatusCreated, map[string]bool{"enrolled": true})
		return
	}
	who := identity{TenantID: verified.Subject.TenantID, PrincipalID: verified.Subject.PrincipalID, Kind: KindHuman, credentialHash: verified.Subject.TokenHash}
	if err = s.recheckMFASubject(r.Context(), verified.Subject); err != nil {
		mfaProblem(w, err)
		return
	}
	if err = s.cfg.MFA.CheckBinding(r.Context(), verified.Subject, verified.Binding); err != nil {
		mfaProblem(w, err)
		return
	}
	token, err := s.auth.newBoundSession(who, verified.Binding)
	if err != nil {
		problem(w, 503, "session_unavailable")
		return
	}
	who, ok, err := s.auth.getSession(r.Context(), token)
	if err != nil || !ok {
		s.auth.deleteSession(token)
		problem(w, 401, "invalid_credentials")
		return
	}
	// Recheck after policy/session work; an operator reset must not mint authority.
	if err = s.cfg.MFA.CheckBinding(r.Context(), verified.Subject, verified.Binding); err != nil {
		s.auth.deleteSession(token)
		mfaProblem(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: s.sessionCookieName(), Value: token, Path: "/", HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode, MaxAge: 8 * 3600})
	writeJSON(w, http.StatusOK, who)
}
