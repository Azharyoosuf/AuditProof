package integration_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/web"
)

// The coordinator drives real controls. This fixture independently checks durable
// effects, so screenshots or a browser-side success message cannot accept a run.
func TestFinancialUIBrowser(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_FINANCIAL_UI_BROWSER_DIR")
	if dir == "" {
		t.Skip("requires approved coordinated real PostgreSQL/Chrome financial UI fixture")
	}
	f := newRecoveryFixture(t)
	configDir := filepath.Join(f.Root, "financial-ui-config")
	if err := os.Mkdir(configDir, 0700); err != nil {
		t.Fatal(err)
	}
	policy := filepath.Join(configDir, "financial-ui-auth.json")
	if err := httpapi.UpdatePolicyFile(f.Ctx, policy, func(p *httpapi.AuthFile) error {
		p.Credentials = []httpapi.Credential{
			{TenantID: f.Tenant, PrincipalID: "ui-preparer", Kind: httpapi.KindHuman, Roles: []string{"preparer"}, TokenHash: httpapi.TokenHash("synthetic-financial-ui-preparer")},
			{TenantID: f.Tenant, PrincipalID: "ui-reviewer", Kind: httpapi.KindHuman, Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash("synthetic-financial-ui-reviewer")},
			{TenantID: f.Tenant, PrincipalID: "ui-auditor", Kind: httpapi.KindHuman, Roles: []string{"auditor"}, TokenHash: httpapi.TokenHash("synthetic-financial-ui-auditor")},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(nil)
	api, err := httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, PolicySource: httpapi.FilePolicy{Path: policy}, Origin: "http://" + server.Listener.Addr().String(), Static: web.Handler()})
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = api
	server.Start()
	defer server.Close()
	ready, _ := json.Marshal(map[string]string{"url": server.URL})
	if err = os.WriteFile(filepath.Join(dir, "ready.json"), ready, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(210 * time.Second)
	for {
		if _, err = os.Stat(filepath.Join(dir, "done")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("financial UI browser coordinator timeout")
		}
		time.Sleep(25 * time.Millisecond)
	}
	done, err := os.ReadFile(filepath.Join(dir, "done"))
	if err != nil || string(done) != "PASS\n" {
		t.Fatalf("browser journey failed; see coordinator evidence: %v", err)
	}
	// Staging/replays/denied controls must not add accepted history or tasks.
	for table, want := range map[string]int{"finance_sources": 2, "finance_source_rows": 182, "finance_runs": 1, "finance_results": 182, "finance_reviews": 2, "finance_approvals": 1, "finance_commands": 5, "finance_approval_commands": 1, "import_stages": 3, "publication_tasks": 6} {
		var got int
		if err = f.Admin.QueryRow(f.Ctx, "SELECT count(*) FROM auditproof."+table+" WHERE tenant_id=$1", f.Tenant).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s count=%d want=%d", table, got, want)
		}
	}
	faultCounts(t, f, 6, 6, 0)
	var runID string
	if err = f.Admin.QueryRow(f.Ctx, "SELECT id::text FROM auditproof.finance_runs WHERE tenant_id=$1", f.Tenant).Scan(&runID); err != nil {
		t.Fatal(err)
	}
	state, err := f.App.ReadRunChecked(f.Ctx, f.Tenant, runID, func([]ledger.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if state.Summary.DuePaise != "9099999999999909" || state.Summary.AppliedPaise != "9099999999999908" || state.Summary.VariancePaise != "1" || state.ExceptionCount != 1 || state.UnresolvedCount != 1 || !state.Approved || state.Run.PrincipalID != "ui-preparer" {
		t.Fatalf("unexpected persisted financial state: %+v", state)
	}
	if len(state.Reviews) != 2 || state.Reviews[0].Kind != "proposal" || state.Reviews[0].PrincipalID != "ui-preparer" || state.Reviews[1].Kind != "disposition" || state.Reviews[1].PrincipalID != "ui-reviewer" || state.Reviews[1].ProposalID != state.Reviews[0].ID || state.Approval == nil || state.Approval.PrincipalID != "ui-reviewer" || state.Approval.ReviewHeadSHA256 != state.ReviewHeadSHA256 {
		t.Fatal("persisted maker/checker/head attribution mismatch")
	}
	t.Log("Real browser financial controls persisted exactly two 91-row sources, one run, proposal, independent disposition and approval, six events/tasks; exact >2^53 paise retained, unresolved variance remains visible; no publication claim")
}
