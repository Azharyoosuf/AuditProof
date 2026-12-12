package integration_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/web"
)

func TestFinancialExportBrowser(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_FINANCIAL_EXPORT_BROWSER_DIR")
	if dir == "" {
		t.Skip("requires separately coordinated import API browser harness")
	}
	f := newRecoveryFixture(t)
	f.Append(t, "access-browser-seed")
	f.Sign(t, true)
	if _, err := f.Worker(strings.Repeat("c", 64)).RunOnce(f.Ctx); err != nil {
		t.Fatal(err)
	}
	publishedCount := 1
	configDir := filepath.Join(f.Root, "config")
	if err := os.Mkdir(configDir, 0700); err != nil {
		t.Fatal(err)
	}
	policy := filepath.Join(configDir, "auth.json")
	err := httpapi.UpdatePolicyFile(f.Ctx, policy, func(p *httpapi.AuthFile) error {
		p.Credentials = []httpapi.Credential{
			{TenantID: f.Tenant, PrincipalID: "alice", Kind: httpapi.KindHuman, Roles: []string{"preparer"}, TokenHash: httpapi.TokenHash("phase41-preparer")},
			{TenantID: f.Tenant, PrincipalID: "bob", Kind: httpapi.KindHuman, Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash("phase41-reviewer")},
			{TenantID: f.Tenant, PrincipalID: "carol", Kind: httpapi.KindHuman, Roles: []string{"auditor"}, TokenHash: httpapi.TokenHash("phase41-auditor")},
			{TenantID: f.Tenant, PrincipalID: "ingester", Kind: httpapi.KindMachine, Scopes: []string{httpapi.ScopeFinanceImport, httpapi.ScopeFinanceRun}, TokenHash: httpapi.TokenHash("phase41-machine")},
		}
		return nil
	})
	if err != nil {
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
	ready, err := json.Marshal(map[string]string{"url": server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "ready.json"), ready, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(120 * time.Second)
	for {
		if _, err = os.Stat(filepath.Join(dir, "done")); err == nil {
			break
		}

		events, err := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10000, 16<<20)
		if err != nil {
			t.Fatal(err)
		}
		if len(events) > publishedCount {
			if len(events) != publishedCount+1 {
				t.Fatal("browser must await publication after each accepted command")
			}
			f.Sign(t, true)
			accepted, err := f.Worker(strings.Repeat("c", 64)).RunOnce(f.Ctx)
			if err != nil || accepted.State.Checkpoint.RecordCount != int64(len(events)) {
				t.Fatal("browser financial publication", err)
			}
			publishedCount = len(events)
		}

		if time.Now().After(deadline) {
			t.Fatal("import browser coordinator timeout")
		}
		time.Sleep(25 * time.Millisecond)
	}
	faultCounts(t, f, 8, 0, 8)
	var sources int
	if err := f.Admin.QueryRow(f.Ctx, "SELECT count(*) FROM auditproof.finance_sources WHERE tenant_id=$1", f.Tenant).Scan(&sources); err != nil {
		t.Fatal(err)
	}
	if sources != 2 {
		t.Fatalf("accepted sources %d, want2", sources)
	}
	t.Log("actual browser financial JSON/CSV attachment fetches preserve eight accepted events/two sources and eight completed publication tasks")
}
