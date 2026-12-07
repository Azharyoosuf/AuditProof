// Package httpapi exposes tenant-scoped append and verification operations.
package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/evidence"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

type Store interface {
	Append(context.Context, string, ledger.Input) (ledger.Event, error)
	AppendChecked(context.Context, string, ledger.Input, func([]ledger.Event) error) (ledger.Event, error)
	List(context.Context, string, int64, int) ([]ledger.Event, error)
	Records(context.Context, string) ([]ledger.Event, error)
	Ping(context.Context) error
}
type Config struct {
	Retained         RetainedTrust
	Store            Store
	Credentials      []Credential
	PublicKey        ed25519.PublicKey
	Checkpoints      evidence.Directory
	Origin           string
	MaxCheckpointAge time.Duration
	Static           http.Handler
}
type Server struct {
	cfg    Config
	auth   auth
	mux    *http.ServeMux
	secure bool
}
type status struct {
	IndependentCustodyVerified bool              `json:"independent_custody_verified"`
	TrustMode                  string            `json:"trust_mode"`
	CustodyStatus              string            `json:"custody_status"`
	TenantID                   string            `json:"tenant_id"`
	RecordCount                int               `json:"record_count"`
	HeadHash                   string            `json:"head_hash"`
	Checkpoint                 *proof.Checkpoint `json:"checkpoint"`
	Verification               verification      `json:"verification"`
	CheckpointStatus           string            `json:"checkpoint_status"`
	UnanchoredCount            int64             `json:"unanchored_count"`
	Mode                       string            `json:"mode"`
}
type verification struct {
	Valid         bool   `json:"valid"`
	ErrorMessage  string `json:"error_message"`
	VerifiedCount int    `json:"verified_count"`
}

func New(cfg Config) (*Server, error) {
	u, err := url.Parse(cfg.Origin)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errors.New("origin must be an exact http(s) origin")
	}
	if u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return nil, errors.New("non-loopback origins require HTTPS")
	}
	if cfg.Store == nil || len(cfg.Credentials) == 0 || cfg.Static == nil || (cfg.Retained == nil && (len(cfg.PublicKey) != ed25519.PublicKeySize || cfg.Checkpoints.Path == "")) {
		return nil, errors.New("missing required server configuration")
	}
	if cfg.Retained != nil {
		if _, ok := cfg.Store.(boundedRecords); !ok {
			return nil, errors.New("retained mode requires bounded complete history snapshots")
		}
	}
	if cfg.Retained == nil && cfg.MaxCheckpointAge <= 0 {
		return nil, errors.New("positive checkpoint age required")
	}
	s := &Server{cfg: cfg, secure: u.Scheme == "https", mux: http.NewServeMux(), auth: auth{credentials: cfg.Credentials, sessions: map[[32]byte]session{}, attempts: map[string]attempt{}}}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := cfg.Store.Ping(ctx); err != nil {
			problem(w, 503, "database_unavailable")
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("POST /api/session", s.login)
	s.mux.HandleFunc("GET /api/session", s.sessionInfo)
	s.mux.HandleFunc("DELETE /api/session", s.logout)
	s.mux.HandleFunc("GET /api/events", s.events)
	s.mux.HandleFunc("POST /api/events", s.append)
	s.mux.HandleFunc("GET /api/status", s.inspect)
	s.mux.HandleFunc("GET /api/verify", s.inspect)
	s.mux.HandleFunc("GET /api/export", s.export)
	s.mux.HandleFunc("POST /api/verify-bundle", s.verifyBundle)
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { problem(w, 404, "route_not_found") })
	s.mux.Handle("/", cfg.Static)
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	w.Header().Set("Cache-Control", "no-store")
	if s.secure {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
	}
	expected, _ := url.Parse(s.cfg.Origin)
	if r.Host != expected.Host {
		problem(w, 400, "invalid_host")
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		if origin := r.Header.Get("Origin"); origin != "" && origin != s.cfg.Origin {
			problem(w, 403, "cross_origin_request")
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			problem(w, 403, "cross_site_request")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	s.mux.ServeHTTP(w, r.WithContext(ctx))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !s.auth.allowLogin(ip) {
		problem(w, 429, "rate_limit")
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if err := decode(w, r, &in, 4096); err != nil {
		problem(w, 400, "invalid_request")
		return
	}
	who, ok := s.auth.authenticate(in.Token)
	if !ok {
		problem(w, 401, "invalid_credentials")
		return
	}
	token, err := s.auth.newSession(who)
	if err != nil {
		problem(w, 503, "session_unavailable")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "auditproof_session", Value: token, Path: "/", HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode, MaxAge: 8 * 3600})
	who, _ = s.auth.getSession(token)
	writeJSON(w, 200, who)
}

func (s *Server) who(w http.ResponseWriter, r *http.Request, mutate bool) (identity, bool) {
	if h := r.Header.Get("Authorization"); h != "" {
		if !strings.HasPrefix(h, "Bearer ") {
			problem(w, 401, "unauthorized")
			return identity{}, false
		}
		who, ok := s.auth.authenticate(strings.TrimPrefix(h, "Bearer "))
		if !ok {
			problem(w, 401, "unauthorized")
		}
		return who, ok
	}
	c, err := r.Cookie("auditproof_session")
	if err != nil {
		problem(w, 401, "unauthorized")
		return identity{}, false
	}
	who, ok := s.auth.getSession(c.Value)
	if !ok {
		problem(w, 401, "session_expired")
		return who, false
	}
	if mutate && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(who.CSRF)) != 1 {
		problem(w, 403, "csrf_invalid")
		return who, false
	}
	return who, true
}
func (s *Server) sessionInfo(w http.ResponseWriter, r *http.Request) {
	who, ok := s.who(w, r, false)
	if ok {
		writeJSON(w, 200, who)
	}
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.who(w, r, true); !ok {
		return
	}
	if c, e := r.Cookie("auditproof_session"); e == nil {
		s.auth.mu.Lock()
		delete(s.auth.sessions, sha256.Sum256([]byte(c.Value)))
		s.auth.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "auditproof_session", Value: "", Path: "/", HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	w.WriteHeader(204)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	who, ok := s.who(w, r, false)
	if !ok {
		return
	}
	after := int64(0)
	limit := 100
	var err error
	if v := r.URL.Query().Get("after"); v != "" {
		after, err = strconv.ParseInt(v, 10, 64)
		if err != nil || after < 0 {
			problem(w, 400, "invalid_pagination")
			return
		}
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil || limit < 1 || limit > 200 {
			problem(w, 400, "invalid_pagination")
			return
		}
	}
	events, err := s.cfg.Store.List(r.Context(), who.TenantID, after, limit)
	if err != nil {
		s.internal(w, err)
		return
	}
	if events == nil {
		events = []ledger.Event{}
	}
	next := after
	if len(events) > 0 {
		next = events[len(events)-1].Sequence
	}
	writeJSON(w, 200, map[string]any{"events": events, "next_after": next})
}

func (s *Server) snapshot(ctx context.Context, tenant string) (status, []ledger.Event, error) {
	if s.cfg.Retained != nil {
		return s.retainedSnapshot(ctx, tenant)
	}
	st := status{TenantID: tenant, Mode: "postgresql", CheckpointStatus: "missing", TrustMode: "legacy_checkpoint", CustodyStatus: "local_reference_not_independent"}
	// Read the independently published anchor first. Reading records afterwards prevents
	// a newly published checkpoint from outrunning the database snapshot we verify.
	cp, cpErr := s.cfg.Checkpoints.Latest(tenant)
	events, err := s.cfg.Store.Records(ctx, tenant)
	if err != nil {
		return st, nil, err
	}
	st.RecordCount = len(events)
	if len(events) > 0 {
		st.HeadHash = events[len(events)-1].HashChain
	}
	if cpErr != nil {
		st.Verification.ErrorMessage = "No trusted checkpoint is available"
		if !errors.Is(cpErr, evidence.ErrMissing) {
			st.CheckpointStatus = "invalid"
			st.Verification.ErrorMessage = "Checkpoint storage is invalid or unavailable"
		}
		return st, events, nil
	}
	st.Checkpoint = &cp
	st.UnanchoredCount = int64(len(events)) - cp.RecordCount
	if err = evidence.Verify(tenant, events, cp, s.cfg.PublicKey, s.cfg.MaxCheckpointAge, time.Now().UTC()); err != nil {
		st.CheckpointStatus = "invalid"
		if time.Since(cp.IssuedAt) > s.cfg.MaxCheckpointAge {
			st.CheckpointStatus = "stale"
		}
		st.Verification.ErrorMessage = err.Error()
		return st, events, nil
	}
	st.CheckpointStatus = "verified"
	st.Verification = verification{Valid: true, VerifiedCount: len(events)}
	return st, events, nil
}
func (s *Server) inspect(w http.ResponseWriter, r *http.Request) {
	who, ok := s.who(w, r, false)
	if !ok {
		return
	}
	st, _, err := s.snapshot(r.Context(), who.TenantID)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, 200, st)
}
func (s *Server) append(w http.ResponseWriter, r *http.Request) {
	who, ok := s.who(w, r, true)
	if !ok {
		return
	}
	if who.Role != "writer" {
		problem(w, 403, "read_only_credential")
		return
	}
	var in ledger.Input
	if err := decode(w, r, &in, 65536); err != nil {
		problem(w, 400, "invalid_event")
		return
	}
	if in.ID == "" {
		var err error
		in.ID, err = RandomToken()
		if err != nil {
			s.internal(w, err)
			return
		}
	}
	var validationErr error
	in, validationErr = ledger.ValidateInput(who.TenantID, in)
	if validationErr != nil {
		problem(w, 400, "invalid_event")
		return
	}
	var check func([]ledger.Event) error
	var err error
	if s.cfg.Retained != nil {
		check, err = s.retainedCheck(r.Context(), who.TenantID, in)
	} else {
		var cp proof.Checkpoint
		cp, err = s.cfg.Checkpoints.Latest(who.TenantID)
		check = func(events []ledger.Event) error {
			if evidence.Verify(who.TenantID, events, cp, s.cfg.PublicKey, s.cfg.MaxCheckpointAge, time.Now().UTC()) != nil {
				return fmt.Errorf("%w: trusted checkpoint mismatch", ledger.ErrIntegrity)
			}
			return nil
		}
	}
	if err != nil {
		problem(w, 409, "trusted_history_required")
		return
	}
	event, err := s.cfg.Store.AppendChecked(r.Context(), who.TenantID, in, check)
	if err != nil {
		if errors.Is(err, ledger.ErrSnapshotLimit) {
			problem(w, http.StatusServiceUnavailable, "history_snapshot_limit")
		} else if errors.Is(err, ledger.ErrBackpressure) {
			w.Header().Set("Retry-After", "5")
			problem(w, http.StatusServiceUnavailable, "publication_backlog_full")
		} else if errors.Is(err, ledger.ErrConflict) {
			problem(w, 409, "event_conflict")
		} else if errors.Is(err, ledger.ErrInvalidInput) {
			problem(w, 400, "invalid_event")
		} else if errors.Is(err, ledger.ErrIntegrity) {
			problem(w, 409, "history_integrity_failed")
		} else {
			s.internal(w, err)
		}
		return
	}
	writeJSON(w, 201, event)
}
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	who, ok := s.who(w, r, false)
	if !ok {
		return
	}
	st, events, err := s.snapshot(r.Context(), who.TenantID)
	if err != nil {
		s.internal(w, err)
		return
	}
	if !st.Verification.Valid || st.Checkpoint == nil {
		problem(w, 409, "trusted_history_required")
		return
	}
	if s.cfg.Retained != nil {
		bundle, e := s.retainedBundle(r.Context(), who.TenantID, events)
		if e != nil {
			problem(w, 409, "trusted_history_required")
			return
		}
		encoded, e := publication.EncodeBundle(bundle)
		if e != nil {
			problem(w, 503, "export_snapshot_limit")
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="auditproof-retained-evidence.json"`)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write(encoded)
		return
	}
	// Export only the committed prefix; recently appended entries remain visible in the UI.
	events = events[:int(st.Checkpoint.RecordCount)]
	if events == nil {
		events = []ledger.Event{}
	}
	w.Header().Set("Content-Disposition", `attachment; filename="auditproof-evidence.json"`)
	writeJSON(w, 200, evidence.Bundle{Format: evidence.Format, TenantID: who.TenantID, Events: events, Checkpoint: *st.Checkpoint})
}
func (s *Server) verifyBundle(w http.ResponseWriter, r *http.Request) {
	who, ok := s.who(w, r, true)
	if !ok {
		return
	}
	if s.cfg.Retained != nil {
		var b publication.Bundle
		if decode(w, r, &b, publication.MaxBundleBytes) != nil {
			problem(w, 400, "invalid_bundle")
			return
		}
		ring, e := s.cfg.Retained.Keyring(who.TenantID)
		if e != nil {
			problem(w, 503, "trusted_policy_unavailable")
			return
		}
		if publication.VerifyBundle(b, who.TenantID, ring, 0) != nil {
			writeJSON(w, 200, verification{ErrorMessage: "Historical retained evidence is invalid"})
			return
		}
		writeJSON(w, 200, verification{Valid: true, VerifiedCount: len(b.Events)})
		return
	}
	var b evidence.Bundle
	if err := decode(w, r, &b, 8<<20); err != nil {
		problem(w, 400, "invalid_bundle")
		return
	}
	if err := evidence.VerifyBundle(b, who.TenantID, s.cfg.PublicKey, 0); err != nil {
		writeJSON(w, 200, verification{ErrorMessage: err.Error()})
		return
	}
	writeJSON(w, 200, verification{Valid: true, VerifiedCount: len(b.Events)})
}
func (s *Server) internal(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	problem(w, 503, "service_unavailable")
}
func decode(w http.ResponseWriter, r *http.Request, v any, n int64) error {
	if ct := r.Header.Get("Content-Type"); ct != "application/json" && !strings.HasPrefix(ct, "application/json;") {
		return errors.New("JSON content type required")
	}
	r.Body = http.MaxBytesReader(w, r.Body, n)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}
func problem(w http.ResponseWriter, code int, name string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "urn:auditproof:error:" + name, "title": strings.ReplaceAll(name, "_", " "), "status": code})
}
func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Debug("response write failed", "error", err)
	}
}
