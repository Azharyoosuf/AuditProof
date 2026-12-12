package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

// This fake tests HTTP routing, authorization and error mapping only. Valid
// exports and persistence are exercised by the real PostgreSQL integration test.
type financialExportHTTPStore struct {
	*retainedHTTPStore
	err         error
	calls       int
	tenant, run string
	retained    int64
}

func (s *financialExportHTTPStore) FinanceExportChecked(ctx context.Context, tenant, run string, count int64, check func([]ledger.Event) error) (ledger.FinanceExportSnapshot, error) {
	s.calls++
	s.tenant, s.run, s.retained = tenant, run, count
	if e := check(s.events[tenant]); e != nil {
		return ledger.FinanceExportSnapshot{}, e
	}
	return ledger.FinanceExportSnapshot{}, s.err
}

func TestFinancialExportHTTPBoundary(t *testing.T) {
	const id = "019b0000-0000-7000-8000-000000000001"
	const path = "/api/finance/runs/" + id + "/export"
	f := retainedHTTPFixtureNew(t, 0, 0)
	store := &financialExportHTTPStore{retainedHTTPStore: f.store, err: ledger.ErrExportPending}
	cfg := f.server.cfg
	cfg.Store = store
	cfg.Credentials = []Credential{
		{TenantID: "synthetic-retained", PrincipalID: "auditor", Kind: KindHuman, Roles: []string{"auditor"}, TokenHash: TokenHash("export-auditor")},
		{TenantID: "synthetic-retained", PrincipalID: "machine", Kind: KindMachine, Scopes: []string{ScopeFinanceRun}, TokenHash: TokenHash("export-machine")},
		{TenantID: "synthetic-retained", PrincipalID: "no-export", Kind: KindMachine, Scopes: []string{ScopeFinanceRun}, TokenHash: TokenHash("export-no-scope")},
		{TenantID: "synthetic-retained", Role: "reader", TokenHash: TokenHash("export-legacy")},
	}
	server, e := New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	call := func(path, token string, code int) *httptest.ResponseRecorder {
		t.Helper()
		w := retainedHTTPRequest(server, "GET", path, "", token)
		if w.Code != code {
			t.Fatalf("%s status %d want %d: %s", path, w.Code, code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "secret-marker") {
			t.Fatal("private error exposed")
		}
		return w
	}
	for _, token := range []string{"", "invalid"} {
		call(path, token, 401)
	}
	for _, token := range []string{"export-no-scope", "export-legacy", "export-machine"} {
		call(path, token, 403)
	}
	if store.calls != 0 {
		t.Fatal("unauthorized request reached export store")
	}
	for _, q := range []string{"?format=xml", "?format=", "?format=json&format=csv", "?tenant_id=other", "?keyring=client", "?format=json&unknown=1", "?format=%zz"} {
		call(path+q, "export-auditor", 400)
	}
	call("/api/finance/runs/not-a-uuid/export", "export-auditor", 400)
	if store.calls != 0 {
		t.Fatal("invalid request reached export store")
	}
	for _, query := range []string{"", "?format=csv"} {
		call(path+query, "export-auditor", 409)
	}
	if store.calls != 2 || store.tenant != "synthetic-retained" || store.run != id || store.retained != 0 {
		t.Fatal("server identity/run/retained boundary", store.calls, store.tenant, store.run, store.retained)
	}
	for _, tc := range []struct {
		name  string
		err   error
		code  int
		retry bool
	}{
		{"pending", ledger.ErrExportPending, 409, false}, {"unknown", ledger.ErrImportNotFound, 404, false}, {"integrity", ledger.ErrIntegrity, 409, false}, {"limit", ledger.ErrSnapshotLimit, 503, true}, {"private", errors.New("private secret-marker"), 503, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store.err = tc.err
			w := call(path+"?format=csv", "export-auditor", tc.code)
			if tc.retry && w.Header().Get("Retry-After") == "" {
				t.Fatal("bounded refusal missing retry")
			}
			if w.Header().Get("Content-Disposition") != "" {
				t.Fatal("failed export offered download")
			}
		})
	}
	// A cookie-authenticated GET must reach the store without a CSRF token.
	login := retainedHTTPRequest(server, "POST", "/api/session", `{"token":"export-auditor"}`, "")
	if login.Code != 200 {
		t.Fatal("login", login.Code)
	}
	cookies := login.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing cookie")
	}
	store.err = ledger.ErrExportPending
	request := httptest.NewRequest("GET", "http://localhost"+path, nil)
	request.AddCookie(cookies[0])
	response := httptest.NewRecorder()
	before := store.calls
	server.ServeHTTP(response, request)
	if response.Code != 409 || store.calls != before+1 {
		t.Fatal("read-only cookie export incorrectly requires CSRF", response.Code)
	}
	// Named scope alone cannot enable export in a legacy/capability-missing store.
	cfg.Store = f.store
	server, e = New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	w := call(path, "export-auditor", 503)
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("missing capability retry hint")
	}
	if f.store.unchecked != 0 || f.store.checked != 0 || f.store.legacyReads != 0 {
		t.Fatal("export invoked write or legacy read")
	}
}
