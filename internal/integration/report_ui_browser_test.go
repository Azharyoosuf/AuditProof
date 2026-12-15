package integration_test

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
	"github.com/azharyoosuf/auditproof/web"
)

// Expected durable effects: fixture setup adds a historical schedule, two frozen
// captures (missing inputs, then valid empty inputs), two sources and one run.
// Actual browser controls add one future schedule and three report versions.
// Phase5.5 opt-in adds two future series and an empty issue-due tick, then
// revokes/restores the reviewer's export grant through current server policy.
// No accepted row or timestamp is rewritten; publication is a separate handshake.
func TestReportUIBrowser(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_REPORT_UI_BROWSER_DIR")
	if dir == "" {
		t.Skip("requires approved coordinated real PostgreSQL/Chrome report UI fixture")
	}
	extended := os.Getenv("AUDITPROOF_PHASE55_REPORT_CONTROLS") == "1"
	wantSchedules, wantEvents := 2, 10
	if extended {
		wantSchedules, wantEvents = 4, 12
	}
	f := newRecoveryFixture(t)
	scheduleID := seedReportSchedule(t, f)
	h := fin45Server(t, f)
	// Decode acceptance without publishing: this journey must retain pending
	// evidence until the browser explicitly requests the publication handshake.
	accepted := func(w *httptest.ResponseRecorder) ledger.FinanceResult {
		t.Helper()
		h.expect(w, 201)
		var result struct {
			ID     string       `json:"id"`
			Event  ledger.Event `json:"event"`
			Replay bool         `json:"replay"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.ID == "" || result.Replay {
			t.Fatal("fixture accepted response identity/replay", err)
		}
		return ledger.FinanceResult{ID: result.ID, Event: result.Event, Replay: result.Replay}
	}
	capture := func() ledger.ReportCapture {
		t.Helper()
		w := h.json("POST", "/api/finance/schedules/"+scheduleID+"/capture", "checker", map[string]int{"limit": 1})
		h.expect(w, 200)
		var cs []ledger.ReportCapture
		if err := json.Unmarshal(w.Body.Bytes(), &cs); err != nil || len(cs) != 1 {
			t.Fatal("fixture capture", err)
		}
		return cs[0]
	}
	missing := capture()
	if !missing.MissingInput {
		t.Fatal("fixture missing capture has inputs")
	}
	importEmpty := func(kind, header string) string {
		t.Helper()
		body, content := fin45Multipart(t, kind, "report-ui-"+kind, []byte(header+"\n"))
		w := h.request("POST", "/api/finance/imports", "preparer", content, body)
		h.expect(w, 201)
		var stage struct {
			ID             string `json:"id"`
			ManifestSHA256 string `json:"manifest_sha256"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &stage); err != nil {
			t.Fatal(err)
		}
		return accepted(h.json("POST", "/api/finance/imports/"+stage.ID+"/finalize", "preparer", map[string]string{"request_id": "report-ui-" + kind + "-final", "expected_manifest_sha256": stage.ManifestSHA256})).ID
	}
	invoice := importEmpty("invoice", "invoice_id,party_id,invoice_date,amount,currency")
	payment := importEmpty("payment", "payment_id,invoice_id,party_id,payment_date,amount,currency")
	zero := capture()
	if zero.MissingInput {
		t.Fatal("fixture empty capture missing inputs")
	}
	run := accepted(h.json("POST", "/api/finance/runs", "preparer", map[string]string{"request_id": "report-ui-run", "invoice_source_id": invoice, "payment_source_id": payment, "invoice_from": "2001-01-01", "invoice_to": "2002-01-01", "payments_before": "2002-01-01"}))
	configDir := filepath.Join(f.Root, "report-ui-config")
	if err := os.Mkdir(configDir, 0700); err != nil {
		t.Fatal(err)
	}
	policy := filepath.Join(configDir, "auth.json")
	if err := httpapi.UpdatePolicyFile(f.Ctx, policy, func(p *httpapi.AuthFile) error {
		for _, role := range []string{"preparer", "reviewer", "auditor"} {
			p.Credentials = append(p.Credentials, httpapi.Credential{TenantID: f.Tenant, PrincipalID: "report-ui-" + role, Kind: httpapi.KindHuman, Roles: []string{role}, TokenHash: httpapi.TokenHash("synthetic-report-ui-" + role)})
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
	now := time.Now().UTC()
	period, err := finance.PeriodContaining(finance.PeriodSpec{Kind: "week"}, now.AddDate(0, 0, 21).Format(time.DateOnly))
	if err != nil {
		t.Fatal(err)
	}
	mode := "phase54"
	if extended {
		mode = "phase55"
	}
	ready, _ := json.Marshal(map[string]string{"url": server.URL, "schedule": scheduleID, "missing_capture": missing.ID, "zero_capture": zero.ID, "run": run.ID, "future_from": period.From, "year_from": time.Date(now.Year()+1, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), "mode": mode})
	if err = os.WriteFile(filepath.Join(dir, "ready.json"), ready, 0600); err != nil {
		t.Fatal(err)
	}
	published := false
	revoked, restored := false, false
	setReviewerRoles := func(roles []string) {
		t.Helper()
		if err := httpapi.UpdatePolicyFile(f.Ctx, policy, func(p *httpapi.AuthFile) error {
			for i := range p.Credentials {
				if p.Credentials[i].PrincipalID == "report-ui-reviewer" {
					p.Credentials[i].Roles = roles
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(210 * time.Second)
	for {
		if _, err = os.Stat(filepath.Join(dir, "publish")); err == nil && !published {
			for i := 0; i < wantEvents; i++ {
				f.Sign(t, true)
				if _, err = f.Worker(strings.Repeat("b", 64)).RunOnce(f.Ctx); err != nil {
					t.Fatal(err)
				}
			}
			if err = os.WriteFile(filepath.Join(dir, "published"), []byte("published\n"), 0600); err != nil {
				t.Fatal(err)
			}
			published = true
		}
		if _, err = os.Stat(filepath.Join(dir, "revoke-reviewer-export")); extended && err == nil && !revoked {
			setReviewerRoles([]string{"preparer"})
			if err = os.WriteFile(filepath.Join(dir, "reviewer-export-revoked"), []byte("revoked\n"), 0600); err != nil {
				t.Fatal(err)
			}
			revoked = true
		}
		if _, err = os.Stat(filepath.Join(dir, "restore-reviewer-export")); extended && err == nil && revoked && !restored {
			setReviewerRoles([]string{"reviewer"})
			if err = os.WriteFile(filepath.Join(dir, "reviewer-export-restored"), []byte("restored\n"), 0600); err != nil {
				t.Fatal(err)
			}
			restored = true
		}
		if _, err = os.Stat(filepath.Join(dir, "done")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("report browser coordinator timeout")
		}
		time.Sleep(25 * time.Millisecond)
	}
	done, err := os.ReadFile(filepath.Join(dir, "done"))
	if err != nil || string(done) != "PASS\n" {
		t.Fatal("browser journey failed; see coordinator evidence")
	}
	if !published {
		t.Fatal("browser skipped publication handshake")
	}
	if extended && (!revoked || !restored) {
		t.Fatal("browser skipped policy revocation/restoration handshake")
	}
	for table, want := range map[string]int{"report_schedules": wantSchedules, "report_captures": 2, "report_snapshots": 3, "report_commands": 3, "finance_sources": 2, "finance_source_rows": 0, "finance_runs": 1, "finance_results": 0, "publication_tasks": wantEvents} {
		var got int
		if err = f.Admin.QueryRow(f.Ctx, "SELECT count(*) FROM auditproof."+table+" WHERE tenant_id=$1", f.Tenant).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s count=%d want=%d", table, got, want)
		}
	}
	faultCounts(t, f, int64(wantEvents), 0, int64(wantEvents))
	if extended {
		t.Log("Phase5.5 controls: four schedules/twelve events and completed publication tasks; empty issue-due produced no extra report; server policy revocation/restoration handshake completed")
	}
	var ids struct {
		Missing   string `json:"missing"`
		Initial   string `json:"initial"`
		Amendment string `json:"amendment"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "report-ids.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ids); err != nil {
		t.Fatal(err)
	}
	read := func(id string) ledger.ReportResult {
		t.Helper()
		v, e := f.App.ReadReportChecked(f.Ctx, f.Tenant, id, func([]ledger.Event) error { return nil })
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	m, a, b := read(ids.Missing), read(ids.Initial), read(ids.Amendment)
	if m.Report.Summary != nil || !m.Report.Selection.MissingInput {
		t.Fatal("missing input became zero")
	}
	if a.Report.Summary == nil || a.Report.Summary.DuePaise != "0" || a.Report.Summary.AppliedPaise != "0" || a.Report.Summary.VariancePaise != "0" || a.Report.Version != 1 || b.Report.Version != 2 || b.Report.PreviousID != a.Report.ID || b.Report.PreviousSHA256 != a.ManifestSHA256 {
		t.Fatal("zero summary/version/predecessor mismatch")
	}
	for _, v := range []ledger.ReportResult{m, a, b} {
		if v.Report.PrincipalID != "report-ui-reviewer" || (v.Report.Status != "unapproved" && v.Report.Status != "missing_input") || v.Report.ReviewStatus != "not_assessed" {
			t.Fatal("report attribution/approval changed")
		}
	}
	// Compare downloaded Blob bytes to independently requested retained bytes.
	for _, item := range []struct{ name, path string }{{"report.json", "/api/finance/reports/" + ids.Amendment + "/export"}, {"report.csv", "/api/finance/reports/" + ids.Amendment + "/export?format=csv"}, {"run.json", "/api/finance/runs/" + run.ID + "/export"}, {"run.csv", "/api/finance/runs/" + run.ID + "/export?format=csv"}} {
		downloaded, e := os.ReadFile(filepath.Join(dir, item.name))
		if e != nil {
			t.Fatal(e)
		}
		w := h.request("GET", item.path, "auditor", "", nil)
		h.expect(w, 200)
		if !bytes.Equal(downloaded, w.Body.Bytes()) {
			t.Fatal("download altered raw evidence bytes", item.name)
		}
	}
	downloaded, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := reportevidence.Decode(downloaded)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reportevidence.Verify(f.Ctx, bundle, f.Tenant, ids.Amendment, f.Policy.Keyring, 0); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(configDir, "auditproof")
	build := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, "./cmd/auditproof")
	build.Dir = "../.."
	build.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off")
	if output, e := build.CombinedOutput(); e != nil {
		t.Fatalf("build offline CLI: %v %s", e, output)
	}
	ring, err := json.Marshal(f.Policy.Keyring)
	if err != nil {
		t.Fatal(err)
	}
	ringFile := filepath.Join(configDir, "independently-pinned-public-trust.json")
	if err = os.WriteFile(ringFile, ring, 0600); err != nil {
		t.Fatal(err)
	}
	view, err := f.Provider.Load(f.Ctx, f.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	cli := exec.CommandContext(f.Ctx, binary, "verify-report", "--bundle", filepath.Join(dir, "report.json"), "--tenant", f.Tenant, "--report", ids.Amendment, "--keyring", ringFile, "--policy-sha", integrationSHA(ring), "--min-cycle", strconv.FormatInt(view.Accepted.State.Checkpoint.Sequence, 10))
	output, err := cli.CombinedOutput()
	if err != nil {
		t.Fatalf("downloaded raw JSON offline CLI: %v %s", err, output)
	}
	if err = os.WriteFile(filepath.Join(dir, "offline-verifier.txt"), output, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("Actual report controls, synthetic closed capture setup, distinct human roles, exact durable counts, nullable/zero summaries, predecessor/version binding, raw Blob byte equality and source-built offline verification; no OS save or independent deployment custody claim")
}
