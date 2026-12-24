package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/evidence"
)

func hardeningServer(t *testing.T, origin string, subdomains bool) *Server {
	t.Helper()
	s, err := New(Config{Store: &capacityTestStore{}, Credentials: []Credential{namedCredential()}, PublicKey: make(ed25519.PublicKey, ed25519.PublicKeySize), Checkpoints: evidence.Directory{Path: "unused"}, Origin: origin, HSTSIncludeSubDomains: subdomains, MaxCheckpointAge: time.Hour, Static: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSessionHardeningCookiesAndHSTS(t *testing.T) {
	for _, tc := range []struct {
		origin, name, hsts string
		secure, sub        bool
	}{
		{"http://localhost", "auditproof_session", "", false, false},
		{"https://example.test", "__Host-auditproof_session", "max-age=31536000", true, false},
		{"https://example.test", "__Host-auditproof_session", "max-age=31536000; includeSubDomains", true, true},
	} {
		t.Run(tc.origin+tc.hsts, func(t *testing.T) {
			s := hardeningServer(t, tc.origin, tc.sub)
			r := httptest.NewRequest("POST", tc.origin+"/api/session", strings.NewReader(`{"token":"synthetic-alice"}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("Forwarded", "proto=http")
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			cookies := w.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatal(cookies)
			}
			c := cookies[0]
			if c.Name != tc.name || c.Secure != tc.secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" || c.SameSite != http.SameSiteStrictMode || c.MaxAge != 28800 {
				t.Fatal(c)
			}
			if w.Header().Get("Strict-Transport-Security") != tc.hsts {
				t.Fatal(w.Header())
			}
			who, ok, err := s.auth.getSession(context.Background(), c.Value)
			if err != nil || !ok {
				t.Fatal(ok, err)
			}
			wrong := *c
			if tc.secure {
				wrong.Name = "auditproof_session"
			} else {
				wrong.Name = "__Host-auditproof_session"
			}
			req := httptest.NewRequest("GET", tc.origin+"/api/session", nil)
			req.AddCookie(&wrong)
			denied := httptest.NewRecorder()
			s.ServeHTTP(denied, req)
			if denied.Code != 401 {
				t.Fatal("cross mode accepted", denied.Code)
			}
			req = httptest.NewRequest("DELETE", tc.origin+"/api/session", nil)
			req.AddCookie(c)
			req.Header.Set("X-CSRF-Token", who.CSRF)
			out := httptest.NewRecorder()
			s.ServeHTTP(out, req)
			if out.Code != 204 {
				t.Fatal(out.Code, out.Body.String())
			}
			deleted := out.Result().Cookies()
			if len(deleted) != 1 || deleted[0].Name != tc.name || deleted[0].MaxAge != -1 || deleted[0].Secure != tc.secure {
				t.Fatal(deleted)
			}
			if _, ok, err := s.auth.getSession(context.Background(), c.Value); err != nil || ok {
				t.Fatal("logout retained session", ok, err)
			}
		})
	}
	if _, err := New(Config{Origin: "http://localhost", HSTSIncludeSubDomains: true}); err == nil || !strings.Contains(err.Error(), "requires HTTPS") {
		t.Fatal(err)
	}
}

func hardeningSession(t *testing.T) (*Server, *time.Time, string, identity) {
	t.Helper()
	s := hardeningServer(t, "https://example.test", false)
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	s.auth.now = func() time.Time { return now }
	token, err := s.auth.newSession(credentialIdentity(namedCredential()))
	if err != nil {
		t.Fatal(err)
	}
	who, ok, err := s.auth.getSession(context.Background(), token)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return s, &now, token, who
}
func hardeningResolve(s *Server, token, csrf string, mutate bool) *authenticationFailure {
	r := httptest.NewRequest("GET", "https://example.test/api/session", nil)
	r.AddCookie(&http.Cookie{Name: "__Host-auditproof_session", Value: token})
	r.Header.Set("X-CSRF-Token", csrf)
	_, err := s.resolveIdentity(r, mutate)
	return err
}
func TestSessionHardeningActivity(t *testing.T) {
	t.Run("idle boundary", func(t *testing.T) {
		s, now, token, _ := hardeningSession(t)
		*now = now.Add(15 * time.Minute)
		if err := hardeningResolve(s, token, "", false); err == nil {
			t.Fatal("idle session accepted")
		}
	})
	t.Run("invalid CSRF", func(t *testing.T) {
		s, now, token, _ := hardeningSession(t)
		*now = now.Add(14 * time.Minute)
		if err := hardeningResolve(s, token, "wrong", true); err == nil || err.code != 403 {
			t.Fatal(err)
		}
		*now = now.Add(time.Minute)
		if err := hardeningResolve(s, token, "", false); err == nil {
			t.Fatal("CSRF extended idle")
		}
	})
	t.Run("activity and absolute boundary", func(t *testing.T) {
		s, now, token, who := hardeningSession(t)
		start := *now
		for i := 1; i <= 47; i++ {
			*now = start.Add(time.Duration(i) * 10 * time.Minute)
			if err := hardeningResolve(s, token, who.CSRF, true); err != nil {
				t.Fatal(i, err)
			}
		}
		*now = start.Add(8 * time.Hour)
		if err := hardeningResolve(s, token, "", false); err == nil {
			t.Fatal("absolute expiry extended")
		}
	})
	t.Run("idle cleanup capacity", func(t *testing.T) {
		s, now, _, who := hardeningSession(t)
		for len(s.auth.sessions) < 1000 {
			if _, err := s.auth.newSession(who); err != nil {
				t.Fatal(err)
			}
		}
		*now = now.Add(15 * time.Minute)
		if _, err := s.auth.newSession(who); err != nil {
			t.Fatal(err)
		}
		if len(s.auth.sessions) != 1 {
			t.Fatal(len(s.auth.sessions))
		}
	})
	t.Run("bearer unaffected", func(t *testing.T) {
		s, now, _, _ := hardeningSession(t)
		*now = now.Add(9 * time.Hour)
		r := httptest.NewRequest("POST", "https://example.test/api/events", nil)
		r.Header.Set("Authorization", "Bearer synthetic-alice")
		if _, err := s.resolveIdentity(r, true); err != nil {
			t.Fatal(err)
		}
	})
}

type hardeningPolicy struct {
	credentials []Credential
	lookup      func()
}

func (p hardeningPolicy) Credentials(context.Context) ([]Credential, error) {
	p.lookup()
	return p.credentials, nil
}
func TestSessionHardeningDelayedPolicy(t *testing.T) {
	for _, action := range []string{"idle", "absolute", "logout", "cancel"} {
		t.Run(action, func(t *testing.T) {
			s, now, token, _ := hardeningSession(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s.auth.source = hardeningPolicy{[]Credential{namedCredential()}, func() {
				switch action {
				case "idle":
					*now = now.Add(15 * time.Minute)
				case "absolute":
					*now = now.Add(8 * time.Hour)
				case "logout":
					s.auth.mu.Lock()
					delete(s.auth.sessions, sha256.Sum256([]byte(token)))
					s.auth.mu.Unlock()
				case "cancel":
					cancel()
				}
			}}
			if _, ok, _ := s.auth.getSession(ctx, token); ok {
				t.Fatal("delayed policy restored authority")
			}
			if action != "cancel" {
				if ok, _ := s.auth.touchSession(ctx, token); ok {
					t.Fatal("touch restored expired/deleted session")
				}
			}
		})
	}
	t.Run("cancelled touch", func(t *testing.T) {
		s, now, token, _ := hardeningSession(t)
		*now = now.Add(14 * time.Minute)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if ok, err := s.auth.touchSession(ctx, token); ok || err == nil {
			t.Fatal(ok, err)
		}
		*now = now.Add(time.Minute)
		if _, ok, _ := s.auth.getSession(context.Background(), token); ok {
			t.Fatal("cancel renewed session")
		}
	})
}

func TestSessionHardeningOverlappingPolicy(t *testing.T) {
	for _, action := range []string{"newer activity", "logout", "cancel"} {
		t.Run(action, func(t *testing.T) {
			s, initial, token, who := hardeningSession(t)
			start := *initial
			var elapsed atomic.Int64
			s.auth.now = func() time.Time { return start.Add(time.Duration(elapsed.Load())) }
			entered, release := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			var releaseOnce sync.Once
			unblock := func() { releaseOnce.Do(func() { close(release) }) }
			defer unblock()
			s.auth.source = hardeningPolicy{[]Credential{namedCredential()}, func() {
				if calls.Add(1) == 1 {
					close(entered)
					<-release
				}
			}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			type result struct {
				ok  bool
				err error
			}
			completed := make(chan result, 1)
			go func() { _, ok, err := s.auth.getSession(ctx, token); completed <- result{ok, err} }()
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("lookup did not reach policy barrier")
			}
			elapsed.Store(int64(14 * time.Minute))
			switch action {
			case "newer activity":
				if ok, err := s.auth.touchSession(context.Background(), token); !ok || err != nil {
					t.Fatal(ok, err)
				}
				elapsed.Store(int64(20 * time.Minute))
			case "logout":
				r := httptest.NewRequest("DELETE", "https://example.test/api/session", nil)
				r.AddCookie(&http.Cookie{Name: "__Host-auditproof_session", Value: token})
				r.Header.Set("X-CSRF-Token", who.CSRF)
				w := httptest.NewRecorder()
				s.ServeHTTP(w, r)
				if w.Code != http.StatusNoContent {
					t.Fatal(w.Code, w.Body.String())
				}
			case "cancel":
				cancel()
			}
			unblock()
			var got result
			select {
			case got = <-completed:
			case <-time.After(3 * time.Second):
				t.Fatal("lookup did not finish")
			}
			if action == "newer activity" {
				if !got.ok || got.err != nil {
					t.Fatal("delayed lookup lost newer activity", got)
				}
				s.auth.mu.Lock()
				last := s.auth.sessions[sha256.Sum256([]byte(token))].LastActivity
				s.auth.mu.Unlock()
				if !last.Equal(start.Add(14 * time.Minute)) {
					t.Fatal("lookup overwrote newer activity", last)
				}
				elapsed.Store(int64(29 * time.Minute))
				if _, ok, err := s.auth.getSession(context.Background(), token); ok || err != nil {
					t.Fatal("exact idle boundary accepted", ok, err)
				}
			} else {
				if got.ok {
					t.Fatal("delayed lookup restored authority", action)
				}
				if action == "cancel" && got.err == nil {
					t.Fatal("cancelled lookup lost cancellation")
				}
				if action == "logout" {
					if ok, err := s.auth.touchSession(context.Background(), token); ok || err != nil {
						t.Fatal("logout session resurrected", ok, err)
					}
				}
			}
		})
	}
}
