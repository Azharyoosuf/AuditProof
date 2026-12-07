package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/web"
)

// An external browser drives the real embedded console and API. The explicit
// marker directory prevents ordinary tests from launching a browser service.
func TestDashboardBrowser(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_BROWSER_HARNESS_DIR")
	if dir == "" {
		t.Skip("requires separately coordinated local browser harness")
	}
	f := newRecoveryFixture(t)
	for i := 1; i <= 101; i++ {
		response := integrationRequest(f.Server, "POST", "/api/events", fmt.Sprintf(`{"id":"browser-seed-%d","actor":"fixture","action":"fixture.event-%d","resource":"fixture","data":{}}`, i, i))
		if response.Code != 201 {
			t.Fatalf("seed event %d status %d", i, response.Code)
		}
	}
	server := httptest.NewUnstartedServer(nil)
	api, e := httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, Credentials: []httpapi.Credential{{TenantID: f.Tenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-integration-writer")}}, Origin: "http://" + server.Listener.Addr().String(), Static: web.Handler()})
	if e != nil {
		t.Fatal(e)
	}
	server.Config.Handler = api
	server.Start()
	defer server.Close()
	ready, e := json.Marshal(map[string]string{"url": server.URL})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "ready.json"), ready, 0600); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(120 * time.Second)
	for {
		if _, e = os.Stat(filepath.Join(dir, "done")); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("browser coordinator did not finish")
		}
		time.Sleep(50 * time.Millisecond)
	}
	events, e := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10000, 16<<20)
	if e != nil || len(events) != 102 {
		t.Fatalf("browser workflows must commit exactly one new event: count %d error %v", len(events), e)
	}
	last := events[len(events)-1]
	if last.ID != "browser-exact" || !bytes.Equal(last.Data, []byte(`{"decimal":1.0,"integer":9007199254740993}`)) {
		t.Fatalf("browser changed submitted audit data: %s", last.Data)
	}
	faultCounts(t, f, 102, 102, 0)
	t.Log("real browser/API/PostgreSQL: exact numeric lexemes committed; duplicate/conflict attempts made no extra event")
}
