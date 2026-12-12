package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

type reconciliationHTTPStore struct {
	*importHTTPStore
	operation string
	run       ledger.RunCommand
	review    ledger.ReviewCommand
	approval  ledger.ApprovalCommand
}

func (s *reconciliationHTTPStore) CreateRunChecked(_ context.Context, tenant, principal string, in ledger.RunCommand, check func([]ledger.Event) error) (ledger.FinanceResult, error) {
	s.operation = "run"
	s.run = in
	err := s.checked(tenant, principal, check)
	return ledger.FinanceResult{ID: importTestID}, err
}
func (s *reconciliationHTTPStore) ReadRunChecked(_ context.Context, tenant, id string, check func([]ledger.Event) error) (ledger.RunState, error) {
	s.operation = "read"
	err := s.checked(tenant, "", check)
	return ledger.RunState{}, err
}
func (s *reconciliationHTTPStore) ReviewRunChecked(_ context.Context, tenant, principal, id string, in ledger.ReviewCommand, check func([]ledger.Event) error) (ledger.FinanceResult, error) {
	s.operation = "review"
	s.review = in
	err := s.checked(tenant, principal, check)
	return ledger.FinanceResult{ID: importTestID}, err
}
func (s *reconciliationHTTPStore) ApproveRunChecked(_ context.Context, tenant, principal, id string, in ledger.ApprovalCommand, check func([]ledger.Event) error) (ledger.FinanceResult, error) {
	s.operation = "approve"
	s.approval = in
	err := s.checked(tenant, principal, check)
	return ledger.FinanceResult{ID: importTestID}, err
}
func reconciliationHTTPFixture(t *testing.T) (*Server, *reconciliationHTTPStore) {
	t.Helper()
	server, base, _ := importHTTPFixture(t)
	store := &reconciliationHTTPStore{importHTTPStore: base}
	cfg := server.cfg
	cfg.Store = store
	cfg.Credentials = append(cfg.Credentials, Credential{TenantID: "synthetic-retained", PrincipalID: "auditor", Kind: KindHuman, Roles: []string{"auditor"}, TokenHash: TokenHash("synthetic-reconcile-auditor")}, Credential{TenantID: "synthetic-retained", PrincipalID: "combined", Kind: KindHuman, Roles: []string{"preparer", "reviewer"}, TokenHash: TokenHash("synthetic-reconcile-combined")})
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s, store
}
func reconciliationRunJSON() string {
	return `{"request_id":"run-one","invoice_source_id":"` + importTestID + `","payment_source_id":"019b0000-0000-7000-8000-000000000002","invoice_from":"2026-01-01","invoice_to":"2026-02-01","payments_before":"2026-02-01"}`
}
func reconciliationReviewJSON(kind string) string {
	return `{"request_id":"review-one","expected_review_sha256":"","kind":"` + kind + `","proposal_id":"","source_type":"invoice","ordinal":1,"decision":"","reason":"Investigate difference"}`
}
func reconciliationApprovalJSON() string {
	return `{"request_id":"approve-one","expected_review_sha256":"","reason":"Reviewed the declared scope"}`
}

func TestReconciliationHTTPRoleScopes(t *testing.T) {
	routes := []struct{ method, path, body string }{
		{"POST", "/api/finance/runs", reconciliationRunJSON()},
		{"GET", "/api/finance/runs/" + importTestID, ""},
		{"POST", "/api/finance/runs/" + importTestID + "/reviews", reconciliationReviewJSON("proposal")},
		{"POST", "/api/finance/runs/" + importTestID + "/reviews", reconciliationReviewJSON("disposition")},
		{"POST", "/api/finance/runs/" + importTestID + "/approvals", reconciliationApprovalJSON()},
	}
	cases := []struct {
		token string
		codes []int
	}{
		{"synthetic-import-alice", []int{201, 200, 201, 403, 403}},
		{"synthetic-import-reviewer", []int{403, 200, 201, 201, 201}},
		{"synthetic-reconcile-combined", []int{201, 200, 201, 201, 201}},
		{"synthetic-reconcile-auditor", []int{403, 200, 403, 403, 403}},
		{"synthetic-import-machine-run", []int{201, 403, 403, 403, 403}},
		{"synthetic-import-machine", []int{403, 403, 403, 403, 403}},
		{"synthetic-import-legacy", []int{403, 403, 403, 403, 403}},
	}
	for _, tc := range cases {
		for n, route := range routes {
			t.Run(tc.token+"/"+route.method+route.path+"/"+string(rune('0'+n)), func(t *testing.T) {
				s, store := reconciliationHTTPFixture(t)
				w := importHTTPRequest(s, route.method, route.path, tc.token, "application/json", []byte(route.body))
				if w.Code != tc.codes[n] {
					t.Fatalf("status%d want%d body%s", w.Code, tc.codes[n], w.Body.String())
				}
				if w.Code < 300 {
					if store.calls != 1 || store.checks != 1 || store.tenant != "synthetic-retained" {
						t.Fatal("missing current transaction check")
					}
					if route.method == "POST" && store.principal == "" {
						t.Fatal("missing server principal")
					}
				} else if store.calls != 0 {
					t.Fatal("denied request reached store")
				}
			})
		}
	}
}
func TestReconciliationHTTPStrictRequests(t *testing.T) {
	run := reconciliationRunJSON()
	review := reconciliationReviewJSON("proposal")
	approval := reconciliationApprovalJSON()
	cases := []struct {
		path, body string
		want       int
	}{
		{"/api/finance/runs", strings.Replace(run, `"request_id":`, `"request_id":"duplicate","request_id":`, 1), 400},
		{"/api/finance/runs", strings.Replace(run, `"request_id":`, `"tenant_id":"forged","request_id":`, 1), 400},
		{"/api/finance/runs", strings.Replace(run, `"request_id":`, `"rows":[],"request_id":`, 1), 400},
		{"/api/finance/runs", strings.Replace(run, `"request_id":"run-one"`, `"request_id":null`, 1), 400},
		{"/api/finance/runs", run + `{}`, 400},
		{"/api/finance/runs", strings.Repeat(" ", 16<<10) + run, 413},
		{"/api/finance/runs/" + importTestID + "/reviews", strings.Replace(review, `"ordinal":1`, `"ordinal":null`, 1), 400},
		{"/api/finance/runs/" + importTestID + "/reviews", strings.Replace(review, `"ordinal":1`, `"ordinal":1.0`, 1), 400},
		{"/api/finance/runs/" + importTestID + "/reviews", strings.Replace(review, `"reason":`, `"principal_id":"forged","reason":`, 1), 400},
		{"/api/finance/runs/" + importTestID + "/reviews", strings.Replace(review, `"kind":"proposal"`, `"kind":"approve"`, 1), 400},
		{"/api/finance/runs/" + importTestID + "/approvals", strings.Replace(approval, `"reason":`, `"approved":true,"reason":`, 1), 400},
		{"/api/finance/runs/" + importTestID + "/approvals", strings.Replace(approval, `"reason":`, `"reason":"old","reason":`, 1), 400},
	}
	for _, tc := range cases {
		t.Run(tc.path+tc.body[:min(len(tc.body), 25)], func(t *testing.T) {
			s, store := reconciliationHTTPFixture(t)
			w := importHTTPRequest(s, "POST", tc.path, "synthetic-reconcile-combined", "application/json", []byte(tc.body))
			if w.Code != tc.want || store.calls != 0 {
				t.Fatalf("status%d want%d calls%d body%s", w.Code, tc.want, store.calls, w.Body.String())
			}
		})
	}
}
func TestReconciliationHTTPCurrentPolicyAndCookieCSRF(t *testing.T) {
	s, store := reconciliationHTTPFixture(t)
	// Cookie login must not carry an empty bearer header.
	r := httptest.NewRequest("POST", "http://localhost/api/session", strings.NewReader(`{"token":"synthetic-reconcile-combined"}`))
	r.Header.Set("Content-Type", "application/json")
	login := httptest.NewRecorder()
	s.ServeHTTP(login, r)
	if login.Code != 200 {
		t.Fatal("login", login.Code)
	}
	var who Identity
	if json.Unmarshal(login.Body.Bytes(), &who) != nil {
		t.Fatal("identity response")
	}
	cookie := login.Result().Cookies()[0]
	request := func(csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://localhost/api/finance/runs", strings.NewReader(reconciliationRunJSON()))
		r.AddCookie(cookie)
		r.Header.Set("X-CSRF-Token", csrf)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if request("").Code != 403 || store.calls != 0 {
		t.Fatal("CSRF bypass")
	}
	if request(who.CSRF).Code != 201 || store.checks != 1 {
		t.Fatal("cookie run failed")
	}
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
		changed[len(changed)-1].Revoked = true
		writePolicy(t, path, changed)
	}
	w := importHTTPRequest(s, "POST", "/api/finance/runs", "synthetic-reconcile-combined", "application/json", []byte(reconciliationRunJSON()))
	if w.Code != 401 {
		t.Fatal("callback revocation", w.Code, w.Body.String())
	}
}
func TestReconciliationHTTPErrorCategories(t *testing.T) {
	cases := []struct {
		err    error
		status int
	}{{ledger.ErrSeparation, 403}, {ledger.ErrReviewIncomplete, 409}, {ledger.ErrConflict, 409}, {ledger.ErrImportNotFound, 404}, {ledger.ErrIntegrity, 409}, {ledger.ErrSnapshotLimit, 503}, {errors.New("private database detail"), 503}}
	for _, tc := range cases {
		s, store := reconciliationHTTPFixture(t)
		store.err = tc.err
		w := importHTTPRequest(s, "POST", "/api/finance/runs/"+importTestID+"/approvals", "synthetic-reconcile-combined", "application/json", []byte(reconciliationApprovalJSON()))
		if w.Code != tc.status || bytes.Contains(w.Body.Bytes(), []byte("private database detail")) {
			t.Fatalf("error handling%d want%d", w.Code, tc.status)
		}
	}
}
