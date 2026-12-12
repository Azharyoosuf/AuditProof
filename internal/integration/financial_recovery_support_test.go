package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

type fin45Fixture struct {
	F          *recoveryFixture
	PolicyPath string
}
type fin45Response struct {
	ID     string       `json:"id"`
	Event  ledger.Event `json:"event"`
	Replay bool         `json:"replay"`
	Status string       `json:"status"`
}

func fin45NewFixture(t *testing.T) *fin45Fixture {
	t.Helper()
	f := newRecoveryFixture(t)
	dir := filepath.Join(f.Root, "financial-policy")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(dir, "policy.json")
	if e := httpapi.UpdatePolicyFile(f.Ctx, path, func(p *httpapi.AuthFile) error {
		p.Credentials = []httpapi.Credential{
			{TenantID: f.Tenant, PrincipalID: "maker", Kind: httpapi.KindHuman, Roles: []string{"preparer"}, TokenHash: httpapi.TokenHash("fin45-maker")},
			{TenantID: f.Tenant, PrincipalID: "checker", Kind: httpapi.KindHuman, Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash("fin45-checker")},
			{TenantID: f.Tenant, PrincipalID: "auditor", Kind: httpapi.KindHuman, Roles: []string{"auditor"}, TokenHash: httpapi.TokenHash("fin45-auditor")},
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	return &fin45Fixture{f, path}
}
func (f *fin45Fixture) Server(t *testing.T) *httpapi.Server {
	t.Helper()
	s, e := httpapi.New(httpapi.Config{Store: f.F.App, PolicySource: httpapi.FilePolicy{Path: f.PolicyPath}, Retained: publication.Providers{f.F.Tenant: f.F.Provider}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func (f *fin45Fixture) JSON(t *testing.T, principal, path string, body any, status int) fin45Response {
	t.Helper()
	raw, e := json.Marshal(body)
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "http://localhost"+path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer fin45-"+principal)
	w := httptest.NewRecorder()
	f.Server(t).ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("financial request %s: status%d want%d", path, w.Code, status)
	}
	var out fin45Response
	if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.ID == "" {
		t.Fatal("financial response shape")
	}
	return out
}
func (f *fin45Fixture) Stage(t *testing.T, kind, request string) ledger.ImportStage {
	t.Helper()
	raw := "invoice_id,party_id,invoice_date,amount,currency\nI,P,2026-01-01,100.00,INR\n"
	if kind == "payment" {
		raw = "payment_id,invoice_id,party_id,payment_date,amount,currency\nP,I,P,2026-01-02,40.00,INR\n"
	}
	st, e := f.F.App.StageImportChecked(f.F.Ctx, f.F.Tenant, "maker", ledger.StageImportInput{RequestID: request, SourceType: kind, Filename: kind + ".csv", Original: []byte(raw)}, func([]ledger.Event) error { return nil })
	if e != nil {
		t.Fatal(e)
	}
	return st
}
func (f *fin45Fixture) Finalize(t *testing.T, st ledger.ImportStage, request string) fin45Response {
	return f.JSON(t, "maker", "/api/finance/imports/"+st.ID+"/finalize", map[string]string{"request_id": request, "expected_manifest_sha256": st.ManifestSHA256}, 201)
}
func (f *fin45Fixture) State(t *testing.T, id string) ledger.RunState {
	t.Helper()
	r := httptest.NewRequest("GET", "http://localhost/api/finance/runs/"+id, nil)
	r.Header.Set("Authorization", "Bearer fin45-auditor")
	w := httptest.NewRecorder()
	f.Server(t).ServeHTTP(w, r)
	var out ledger.RunState
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatal("read financial state")
	}
	return out
}
func fin45ReviewBody(request, head, kind, proposal, decision, reason string) map[string]any {
	return map[string]any{"request_id": request, "expected_review_sha256": head, "kind": kind, "proposal_id": proposal, "source_type": "invoice", "ordinal": 1, "decision": decision, "reason": reason}
}

// This child receives app credentials, named policy and PUBLIC trust context.
// No administration, publisher, reader or signing private key is serialized.
type fin45ChildConfig struct {
	AppURL, Root, Tenant, GenesisStateSHA, PolicyPath, Principal, Path, Boundary, Output, Gate string
	Body                                                                                       []byte
	Keyring                                                                                    truststate.Keyring
	CustodyConfig                                                                              vault.Config
	Until                                                                                      time.Time
}
type fin45CrashStore struct {
	*ledger.Store
	boundary, output string
	checks           int
	beforeEvents     int
}

func (s *fin45CrashStore) check(next func([]ledger.Event) error) func([]ledger.Event) error {
	return func(events []ledger.Event) error {
		if e := next(events); e != nil {
			return e
		}
		s.checks++
		if s.checks == 1 {
			s.beforeEvents = len(events)
		}
		if s.boundary == "precommit" && s.checks == 2 {
			if len(events) != s.beforeEvents+1 {
				return fmt.Errorf("tentative financial event absent at precommit boundary")
			}

			fmt.Println("FIN45-READY")
			select {}
		}
		return nil
	}
}
func (s *fin45CrashStore) finish(out ledger.FinanceResult, e error) (ledger.FinanceResult, error) {
	if e == nil && s.boundary == "postcommit" {
		b, _ := json.Marshal(out)
		if os.WriteFile(s.output+".commit", b, 0600) != nil {
			return ledger.FinanceResult{}, fmt.Errorf("write public committed result")
		}
		fmt.Println("FIN45-READY")
		select {}
	}
	return out, e
}
func (s *fin45CrashStore) FinalizeImportChecked(ctx context.Context, t, p, id, request, sha string, c func([]ledger.Event) error) (ledger.FinanceResult, error) {
	out, e := s.Store.FinalizeImportChecked(ctx, t, p, id, request, sha, s.check(c))
	return s.finish(out, e)
}
func (s *fin45CrashStore) CreateRunChecked(ctx context.Context, t, p string, in ledger.RunCommand, c func([]ledger.Event) error) (ledger.FinanceResult, error) {
	out, e := s.Store.CreateRunChecked(ctx, t, p, in, s.check(c))
	return s.finish(out, e)
}
func (s *fin45CrashStore) ReviewRunChecked(ctx context.Context, t, p, id string, in ledger.ReviewCommand, c func([]ledger.Event) error) (ledger.FinanceResult, error) {
	out, e := s.Store.ReviewRunChecked(ctx, t, p, id, in, s.check(c))
	return s.finish(out, e)
}
func (s *fin45CrashStore) ApproveRunChecked(ctx context.Context, t, p, id string, in ledger.ApprovalCommand, c func([]ledger.Event) error) (ledger.FinanceResult, error) {
	out, e := s.Store.ApproveRunChecked(ctx, t, p, id, in, s.check(c))
	return s.finish(out, e)
}

func TestFinancialCommandChild(t *testing.T) {
	path := os.Getenv("AUDITPROOF_FIN45_CHILD_CONFIG")
	if path == "" {
		t.Skip("parent-controlled financial command subprocess helper")
	}
	info, e := os.Stat(path)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private child configuration required")
	}
	raw, e := os.ReadFile(path)
	if e != nil {
		t.Fatal("read child config")
	}
	var c fin45ChildConfig
	if json.Unmarshal(raw, &c) != nil {
		t.Fatal("decode child config")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	store, e := ledger.New(ctx, c.AppURL)
	if e != nil {
		t.Fatal("construct restricted financial app")
	}
	defer store.Close()
	custody := &recoveryCustody{Config: c.CustodyConfig, Dir: filepath.Join(c.Root, "custody")}
	provider := &publication.Provider{Journal: publication.LocalJournal{Dir: filepath.Join(c.Root, "accepted"), TenantID: c.Tenant, GenesisStateSHA256: c.GenesisStateSHA}, Custody: custody, Keyring: c.Keyring, MinimumRetention: c.Until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	api, e := httpapi.New(httpapi.Config{Store: &fin45CrashStore{Store: store, boundary: c.Boundary, output: c.Output}, PolicySource: httpapi.FilePolicy{Path: c.PolicyPath}, Retained: publication.Providers{c.Tenant: provider}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal("construct financial child API")
	}
	if c.Gate != "" {
		fmt.Println("FIN45-WAITING")
		deadline := time.Now().Add(15 * time.Second)
		for {
			if _, e = os.Stat(c.Gate); e == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("financial race gate timeout")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	r := httptest.NewRequest("POST", "http://localhost"+c.Path, bytes.NewReader(c.Body)).WithContext(ctx)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer fin45-"+c.Principal)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if w.Code != 200 && w.Code != 201 && w.Code != 409 {
		t.Fatalf("financial child HTTPstatus%d", w.Code)
	}
	result := struct {
		Code int
		Body []byte
	}{w.Code, w.Body.Bytes()}
	b, _ := json.Marshal(result)
	if os.WriteFile(c.Output, b, 0600) != nil {
		t.Fatal("write public financial response")
	}
	fmt.Println("FIN45-DONE")
}
