package integration_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/web"
)

func TestAccessBrowser(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_ACCESS_BROWSER_DIR")
	if dir == "" {
		t.Skip("requires separately coordinated named-identity browser harness")
	}
	f := newRecoveryFixture(t)
	f.Append(t, "access-browser-seed")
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
		for _, action := range []string{"downgrade", "revoke"} {
			if _, err := os.Stat(filepath.Join(dir, action)); err != nil {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, action+"-done")); err == nil {
				continue
			}
			if err := httpapi.UpdatePolicyFile(f.Ctx, policy, func(p *httpapi.AuthFile) error {
				for i := range p.Credentials {
					if action == "downgrade" && p.Credentials[i].PrincipalID == "bob" {
						p.Credentials[i].Roles = []string{"preparer"}
					}
					if action == "revoke" && p.Credentials[i].PrincipalID == "carol" {
						p.Credentials[i].Revoked = true
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, action+"-done"), []byte("done\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("named browser coordinator timeout")
		}
		time.Sleep(25 * time.Millisecond)
	}
	faultCounts(t, f, 1, 1, 0)
	t.Log("named browser role changes, denied mutations and revocation left accepted history unchanged")
}
