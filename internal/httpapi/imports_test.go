package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

const importTestCSV = "invoice_id,party_id,invoice_date,amount,currency\nI,P,2026-01-01,0.10,INR\n"
const importTestID = "019b0000-0000-7000-8000-000000000001"

// This test double observes the HTTP/store contract; durable semantics are
// exercised separately against restricted PostgreSQL in integration tests.
type importHTTPStore struct {
	*retainedHTTPStore
	calls, checks     int
	tenant, principal string
	beforeCheck       func()
	err               error
	stage             ledger.ImportStage
}

func (s *importHTTPStore) checked(tenant, principal string, check func([]ledger.Event) error) error {
	s.calls++
	s.tenant, s.principal = tenant, principal
	if s.beforeCheck != nil {
		s.beforeCheck()
	}
	if check == nil {
		return errors.New("missing transaction check")
	}
	s.checks++
	if err := check(s.events[tenant]); err != nil {
		return err
	}
	return s.err
}
func (s *importHTTPStore) StageImportChecked(_ context.Context, tenant, principal string, in ledger.StageImportInput, check func([]ledger.Event) error) (ledger.ImportStage, error) {
	if err := s.checked(tenant, principal, check); err != nil {
		return ledger.ImportStage{}, err
	}
	p := finance.ParseCSV(in.SourceType, in.Original)
	s.stage = ledger.ImportStage{ID: importTestID, TenantID: tenant, PrincipalID: principal, RequestID: in.RequestID, SourceType: in.SourceType, Filename: in.Filename, OriginalSHA256: p.OriginalSHA256, ManifestSHA256: strings.Repeat("a", 64), Preview: p, CreatedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour)}
	return s.stage, nil
}
func (s *importHTTPStore) ImportStageChecked(_ context.Context, tenant, principal, id string, check func([]ledger.Event) error) (ledger.ImportStage, error) {
	if err := s.checked(tenant, principal, check); err != nil {
		return ledger.ImportStage{}, err
	}
	return s.stage, nil
}
func (s *importHTTPStore) FinalizeImportChecked(_ context.Context, tenant, principal, id, request, expected string, check func([]ledger.Event) error) (ledger.FinanceResult, error) {
	if err := s.checked(tenant, principal, check); err != nil {
		return ledger.FinanceResult{}, err
	}
	return ledger.FinanceResult{ID: importTestID}, nil
}
func (s *importHTTPStore) FinanceRecordChecked(_ context.Context, tenant, kind, id string, check func([]ledger.Event) error) (ledger.FinanceInput, error) {
	if err := s.checked(tenant, "", check); err != nil {
		return ledger.FinanceInput{}, err
	}
	return ledger.FinanceInput{}, nil
}

func importHTTPFixture(t *testing.T) (*Server, *importHTTPStore, *retainedHTTPFixture) {
	t.Helper()
	f := retainedHTTPFixtureNew(t, 0, 0)
	store := &importHTTPStore{retainedHTTPStore: f.store}
	cfg := f.server.cfg
	cfg.Store = store
	cfg.Credentials = []Credential{
		{TenantID: "synthetic-retained", PrincipalID: "alice", Kind: KindHuman, Roles: []string{"preparer"}, TokenHash: TokenHash("synthetic-import-alice")},
		{TenantID: "synthetic-retained", PrincipalID: "reviewer", Kind: KindHuman, Roles: []string{"reviewer"}, TokenHash: TokenHash("synthetic-import-reviewer")},
		{TenantID: "synthetic-retained", PrincipalID: "machine", Kind: KindMachine, Scopes: []string{ScopeFinanceImport}, TokenHash: TokenHash("synthetic-import-machine")},
		{TenantID: "synthetic-retained", PrincipalID: "machine-run", Kind: KindMachine, Scopes: []string{ScopeFinanceRun}, TokenHash: TokenHash("synthetic-import-machine-run")},
		{TenantID: "synthetic-retained", Role: "writer", TokenHash: TokenHash("synthetic-import-legacy")},
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s, store, f
}

type importHTTPPart struct{ name, filename, value, encoding string }

func importMultipart(t *testing.T, parts []importHTTPPart) ([]byte, string) {
	t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	for _, p := range parts {
		h := textproto.MIMEHeader{}
		d := `form-data; name="` + p.name + `"`
		if p.filename != "" {
			d += `; filename="` + p.filename + `"`
		}
		h.Set("Content-Disposition", d)
		if p.encoding != "" {
			h.Set("Content-Transfer-Encoding", p.encoding)
		}
		w, err := m.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(w, p.value); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes(), m.FormDataContentType()
}
func importValidParts() []importHTTPPart {
	return []importHTTPPart{{name: "file", filename: "input.csv", value: importTestCSV}, {name: "source_type", value: "invoice"}, {name: "request_id", value: "stage-request"}}
}
func importHTTPRequest(s *Server, method, path, token, contentType string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://localhost"+path, bytes.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestImportHTTPMultipartStrictAndBounded(t *testing.T) {
	cases := []struct {
		name   string
		mutate func([]importHTTPPart) []importHTTPPart
		status int
	}{
		{"valid", func(p []importHTTPPart) []importHTTPPart { return p }, 201},
		{"missing", func(p []importHTTPPart) []importHTTPPart { return p[:2] }, 400},
		{"duplicate", func(p []importHTTPPart) []importHTTPPart { return append(p, p[1]) }, 400},
		{"unknown", func(p []importHTTPPart) []importHTTPPart {
			return append(p, importHTTPPart{name: "tenant_id", value: "forged"})
		}, 400},
		{"metadata_limit", func(p []importHTTPPart) []importHTTPPart { p[2].value = strings.Repeat("a", 129); return p }, 413},
		{"unknown_kind", func(p []importHTTPPart) []importHTTPPart { p[1].value = "Invoice"; return p }, 400},
		{"file_limit", func(p []importHTTPPart) []importHTTPPart {
			p[0].value = strings.Repeat("a", finance.MaxOriginalBytes+1)
			return p
		}, 413},
		{"filename_limit", func(p []importHTTPPart) []importHTTPPart { p[0].filename = strings.Repeat("a", 256); return p }, 400},
		{"encoded_file", func(p []importHTTPPart) []importHTTPPart { p[0].encoding = "base64"; return p }, 400},
		{"quoted_printable_file", func(p []importHTTPPart) []importHTTPPart { p[0].encoding = "quoted-printable"; return p }, 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, store, _ := importHTTPFixture(t)
			body, ct := importMultipart(t, tc.mutate(importValidParts()))
			w := importHTTPRequest(s, "POST", "/api/finance/imports?tenant_id=forged", "synthetic-import-alice", ct, body)
			if w.Code != tc.status {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.status, w.Body.String())
			}
			if tc.status == 201 {
				if store.calls != 1 || store.checks != 1 || store.tenant != "synthetic-retained" || store.principal != "alice" {
					t.Fatal("server identity/check binding lost")
				}
				if bytes.Contains(w.Body.Bytes(), []byte(importTestCSV)) || strings.Contains(w.Body.String(), `"original"`) {
					t.Fatal("original bytes echoed")
				}
			} else if store.calls != 0 {
				t.Fatal("invalid multipart reached storage")
			}
		})
	}
}

func TestImportHTTPFinalizeStrictJSON(t *testing.T) {
	good := `{"request_id":"finalize-request","expected_manifest_sha256":"` + strings.Repeat("a", 64) + `"}`
	cases := []string{`{}`, `null`, `[]`, strings.Replace(good, `"request_id":`, `"tenant_id":"forged","request_id":`, 1), strings.Replace(good, `"request_id":`, `"request_id":"other","request_id":`, 1), good + `{}`, strings.Replace(good, `"request_id"`, `"Request_ID"`, 1), strings.Replace(good, strings.Repeat("a", 64), "bad", 1)}
	for _, body := range cases {
		s, store, _ := importHTTPFixture(t)
		w := importHTTPRequest(s, "POST", "/api/finance/imports/"+importTestID+"/finalize", "synthetic-import-alice", "application/json", []byte(body))
		if w.Code != 400 || store.calls != 0 {
			t.Fatalf("strict JSON status=%d calls=%d", w.Code, store.calls)
		}
	}
	s, store, _ := importHTTPFixture(t)
	w := importHTTPRequest(s, "POST", "/api/finance/imports/"+importTestID+"/finalize", "synthetic-import-alice", "application/json", []byte(good))
	if w.Code != 201 || store.checks != 1 {
		t.Fatalf("valid finalize status=%d body=%s", w.Code, w.Body.String())
	}
	var out struct{ Status, PublicationStatus string }
	var fields map[string]json.RawMessage
	if json.Unmarshal(w.Body.Bytes(), &fields) != nil || json.Unmarshal(fields["status"], &out.Status) != nil || json.Unmarshal(fields["publication_status"], &out.PublicationStatus) != nil || out.Status != "committed" || out.PublicationStatus != "not_checked" {
		t.Fatal("incorrect commit/publication claim")
	}
}

func TestImportHTTPNamedScopesAndCookieCSRF(t *testing.T) {
	s, store, _ := importHTTPFixture(t)
	body, ct := importMultipart(t, importValidParts())
	for _, token := range []string{"synthetic-import-reviewer", "synthetic-import-machine-run", "synthetic-import-legacy"} {
		w := importHTTPRequest(s, "POST", "/api/finance/imports", token, ct, body)
		if w.Code != 403 || store.calls != 0 {
			t.Fatalf("scope status=%d calls=%d", w.Code, store.calls)
		}
	}
	w := importHTTPRequest(s, "POST", "/api/finance/imports", "synthetic-import-machine", ct, body)
	if w.Code != 201 || store.principal != "machine" {
		t.Fatal("explicit machine import scope denied")
	}
	w = retainedHTTPRequest(s, "POST", "/api/session", `{"token":"synthetic-import-alice"}`, "")
	if w.Code != 200 {
		t.Fatal("login", w.Code)
	}
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	if json.Unmarshal(w.Body.Bytes(), &session) != nil || len(w.Result().Cookies()) != 1 || session.CSRF == "" {
		t.Fatal("session shape")
	}
	cookie := w.Result().Cookies()[0]
	before := store.calls
	for _, csrf := range []string{"", "wrong", session.CSRF} {
		r := httptest.NewRequest("POST", "http://localhost/api/finance/imports", bytes.NewReader(body))
		r.Header.Set("Content-Type", ct)
		r.Header.Set("X-CSRF-Token", csrf)
		r.AddCookie(cookie)
		w = httptest.NewRecorder()
		s.ServeHTTP(w, r)
		want := 403
		if csrf == session.CSRF {
			want = 201
		}
		if w.Code != want {
			t.Fatalf("CSRF status=%d want=%d", w.Code, want)
		}
	}
	if store.calls != before+1 {
		t.Fatal("denied cookie mutation reached storage")
	}
}

func TestImportHTTPErrorsSanitizedAndTrustRequired(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{{ledger.ErrImportNotFound, 404}, {ledger.ErrImportExpired, 410}, {ledger.ErrImportInvalid, 422}, {ledger.ErrImportQuota, 503}, {ledger.ErrConflict, 409}, {ledger.ErrIntegrity, 409}, {ledger.ErrBackpressure, 503}} {
		s, store, _ := importHTTPFixture(t)
		store.err = errors.Join(errors.New("private database secret"), tc.err)
		w := importHTTPRequest(s, "GET", "/api/finance/imports/"+importTestID, "synthetic-import-alice", "", nil)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "private") || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("error mapping status=%d want=%d body=%s", w.Code, tc.status, w.Body.String())
		}
		if tc.status == 503 && w.Header().Get("Retry-After") == "" {
			t.Fatal("missing Retry-After")
		}
	}
	s, store, f := importHTTPFixture(t)
	f.trust.err = errors.New("private custody outage")
	body, ct := importMultipart(t, importValidParts())
	w := importHTTPRequest(s, "POST", "/api/finance/imports", "synthetic-import-alice", ct, body)
	if w.Code != 409 || strings.Contains(w.Body.String(), "custody outage") {
		t.Fatalf("trust failure status=%d", w.Code)
	}
	if store.stage.ID != "" {
		t.Fatal("untrusted stage accepted")
	}
	// A capable retained store is optional: absence must not become a fake fallback.
	cfg := s.cfg
	cfg.Store = f.store
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	w = importHTTPRequest(s, "POST", "/api/finance/imports", "synthetic-import-alice", ct, body)
	if w.Code != 503 {
		t.Fatalf("missing import capability status=%d", w.Code)
	}
}

func TestImportHTTPPolicyRecheckedInsideTransaction(t *testing.T) {
	s, store, _ := importHTTPFixture(t)
	credentials := s.cfg.Credentials
	path := policyFixture(t, credentials)
	cfg := s.cfg
	cfg.Credentials = nil
	cfg.PolicySource = FilePolicy{Path: path}
	var err error
	s, err = New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	store.beforeCheck = func() {
		changed := append([]Credential(nil), credentials...)
		changed[0].Revoked = true
		writePolicy(t, path, changed)
	}
	body, ct := importMultipart(t, importValidParts())
	w := importHTTPRequest(s, "POST", "/api/finance/imports", "synthetic-import-alice", ct, body)
	if w.Code != 401 || store.checks != 1 || store.stage.ID != "" {
		t.Fatalf("live callback authorization status=%d checks=%d", w.Code, store.checks)
	}
}

func TestImportHTTPMultipartTruncationAndBodyLimit(t *testing.T) {
	body, ct := importMultipart(t, importValidParts())
	for _, tc := range []struct {
		name    string
		body    []byte
		unknown bool
		want    int
	}{
		{"truncated", body[:len(body)-12], false, 400},
		{"oversized_epilogue_known", append(bytes.Clone(body), bytes.Repeat([]byte{'x'}, 2<<20)...), false, 413},
		{"oversized_epilogue_unknown", append(bytes.Clone(body), bytes.Repeat([]byte{'x'}, 2<<20)...), true, 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, store, _ := importHTTPFixture(t)
			r := httptest.NewRequest("POST", "http://localhost/api/finance/imports", bytes.NewReader(tc.body))
			r.Header.Set("Authorization", "Bearer synthetic-import-alice")
			r.Header.Set("Content-Type", ct)
			if tc.unknown {
				r.ContentLength = -1
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != tc.want || store.calls != 0 {
				t.Fatalf("status=%d want=%d storage calls=%d", w.Code, tc.want, store.calls)
			}
		})
	}
}
