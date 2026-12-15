package integration_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/web"
)

// Safari may read the independently calculated fixture only. This is opt-in:
// permission to compile it does not authorize starting a fixture or browser.
func TestSafariConsoleBrowser(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_SAFARI_CONSOLE_DIR")
	if dir == "" {
		t.Skip("requires approved isolated PostgreSQL and Safari WebDriver coordinator")
	}
	canonical, err := filepath.EvalSymlinks(dir)
	if err != nil || canonical != filepath.Clean(dir) {
		t.Fatal("canonical owned marker directory required", err)
	}
	f := newRecoveryFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	defer cancel()
	f.Ctx = ctx
	seeded := fin55SeedNonempty(t, f)
	server := httptest.NewUnstartedServer(nil)
	config := httpapiConfigForFin45(seeded.HTTP)
	config.Origin = "http://" + server.Listener.Addr().String()
	config.Static = web.Handler()
	api, err := httpapi.New(config)
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = api
	server.Start()
	defer server.Close()
	ready, err := json.Marshal(map[string]string{"url": server.URL, "report": seeded.ReportID, "run": seeded.RunID})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "ready.json"), ready, 0600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(300 * time.Second)
	for {
		if _, err = os.Stat(filepath.Join(dir, "done")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Safari coordinator timeout")
		}
		time.Sleep(25 * time.Millisecond)
	}
	done, err := os.ReadFile(filepath.Join(dir, "done"))
	if err != nil || string(done) != "PASS\n" {
		t.Fatal("Safari acceptance not passed; see coordinator evidence", err)
	}
	for table, want := range map[string]int{"events": 6, "finance_sources": 2, "finance_source_rows": 15, "finance_runs": 1, "finance_results": 15, "finance_reviews": 0, "finance_approvals": 0, "report_schedules": 1, "report_captures": 1, "report_snapshots": 1} {
		var got int
		if err = f.Admin.QueryRow(f.Ctx, "SELECT count(*) FROM auditproof."+table+" WHERE tenant_id=$1", f.Tenant).Scan(&got); err != nil || got != want {
			t.Errorf("Safari read-only %s count=%d want=%d: %v", table, got, want, err)
		}
	}
	state := seeded.HTTP.state(seeded.RunID)
	if state.Approved || len(state.Reviews) != 0 || state.Summary.DuePaise != "64000" || state.Summary.AppliedPaise != "50000" || state.Summary.VariancePaise != "14000" {
		t.Fatal("Safari altered accepted run")
	}
	retained, err := f.App.ReadReportChecked(f.Ctx, f.Tenant, seeded.ReportID, func([]ledger.Event) error { return nil })
	if err != nil || retained.ManifestSHA256 != seeded.First.ManifestSHA256 {
		t.Fatal("Safari altered retained report", err)
	}
	t.Log("Actual Safari WebDriver reads, named role scopes, keyboard controls and public security; no download/native Save dialog/human screen-reader claim")
}
