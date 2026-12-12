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

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
	"github.com/jackc/pgx/v5"
)

// A historical, otherwise valid schedule avoids waiting for a real annual close.
// This is fixture setup; production registration still refuses historical closes.
func seedReportSchedule(t *testing.T, f *recoveryFixture) string {
	t.Helper()
	conn, e := pgx.Connect(f.Ctx, f.AppURL)
	if e != nil {
		t.Fatal("open fixture app connection")
	}
	defer conn.Close(f.Ctx)
	tx, e := conn.Begin(f.Ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(f.Ctx)
	if _, e = tx.Exec(f.Ctx, `SELECT pg_advisory_xact_lock($1)`, proof.AdvisoryLockKey("auditproof.events", f.Tenant)); e != nil {
		t.Fatal(e)
	}
	var id string
	if e = tx.QueryRow(f.Ctx, `SELECT uuidv7()::text`).Scan(&id); e != nil {
		t.Fatal(e)
	}
	stamp := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	schedule := ledger.ReportSchedule{ID: id, TenantID: f.Tenant, PrincipalID: "checker", RequestID: "historical-report-fixture", Kind: "year", Timezone: "UTC", FirstFrom: "2000-01-01", CreatedAt: stamp}
	payload, e := json.Marshal(struct {
		Format string `json:"report_format"`
		ledger.ReportSchedule
	}{"auditproof-report-schedule-v1", schedule})
	if e != nil {
		t.Fatal(e)
	}
	event := ledger.Event{TenantID: f.Tenant, Sequence: 1, ID: "report:" + id, Actor: "checker", Action: "report.schedule.created", Resource: id, OccurredAt: stamp, Data: payload}
	event.HashChain = proof.ComputeHashV2(ledger.Domain(f.Tenant), proof.GenesisHash, event.Record().Fields...)
	if _, e = tx.Exec(f.Ctx, `SELECT auditproof.accept_report_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, f.Tenant, event.Sequence, event.ID, event.Actor, event.Action, event.Resource, stamp, string(payload), event.HashChain, proof.GenesisHash, payload); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(f.Ctx); e != nil {
		t.Fatal(e)
	}
	return id
}

func TestReportSnapshotsHTTPAndOfflineCLI(t *testing.T) {
	f := newRecoveryFixture(t)
	scheduleID := seedReportSchedule(t, f)
	h := fin45Server(t, f)
	h.credentials = append(h.credentials, httpapi.Credential{TenantID: f.Tenant, PrincipalID: "reporter", Kind: httpapi.KindMachine, Scopes: []string{httpapi.ScopeFinanceSchedule, httpapi.ScopeFinanceReport}, TokenHash: httpapi.TokenHash("fin45-reporter")})
	h.save()
	publish := func() {
		t.Helper()
		f.Sign(t, true)
		if _, e := f.Worker(strings.Repeat("a", 64)).RunOnce(f.Ctx); e != nil {
			t.Fatal(e)
		}
	}
	publish()
	importCSV := func(kind, request, raw string) {
		t.Helper()
		body, content := fin45Multipart(t, kind, request, []byte(raw))
		w := h.request("POST", "/api/finance/imports", "preparer", content, body)
		h.expect(w, 201)
		var stage struct {
			ID             string `json:"id"`
			ManifestSHA256 string `json:"manifest_sha256"`
		}
		if json.Unmarshal(w.Body.Bytes(), &stage) != nil {
			t.Fatal("stage decode")
		}
		h.accepted(h.json("POST", "/api/finance/imports/"+stage.ID+"/finalize", "preparer", map[string]string{"request_id": request + "-final", "expected_manifest_sha256": stage.ManifestSHA256}), 201)
	}
	importCSV("invoice", "report-invoice", "invoice_id,party_id,invoice_date,amount,currency\nI1,P,2000-01-01,100.00,INR\n")
	importCSV("payment", "report-payment", "payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I1,P,2000-01-02,40.00,INR\n")
	captured := h.json("POST", "/api/finance/schedules/"+scheduleID+"/capture", "checker", map[string]int{"limit": 1})
	h.expect(captured, 200)
	var captures []ledger.ReportCapture
	if json.Unmarshal(captured.Body.Bytes(), &captures) != nil || len(captures) != 1 {
		t.Fatal("capture decode")
	}
	captureID := captures[0].ID
	publish()
	command := map[string]string{"request_id": "report-original", "capture_id": captureID, "expected_previous_sha256": "", "reason": ""}
	collection := "/api/finance/reports"
	for _, actor := range []string{"preparer", "auditor", "machine", "legacy"} {
		h.expect(h.json("POST", collection, actor, command), 403)
		h.expect(h.json("POST", collection+"/issue-due", actor, map[string]int{"limit": 1}), 403)
	}
	h.expect(h.json("POST", collection, "", command), 401)
	decode := func(w *httptest.ResponseRecorder, code int) ledger.ReportResult {
		t.Helper()
		h.expect(w, code)
		var v ledger.ReportResult
		if json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Report.ID == "" || v.Replay != (code == 200) {
			t.Fatal("report result decode")
		}
		return v
	}
	counts := func() string {
		t.Helper()
		var value string
		if e := f.Admin.QueryRow(f.Ctx, `SELECT jsonb_build_array((SELECT count(*) FROM auditproof.events),(SELECT count(*) FROM auditproof.report_snapshots),(SELECT count(*) FROM auditproof.report_commands),(SELECT count(*) FROM auditproof.publication_tasks),(SELECT count(*) FROM auditproof.publication_work),(SELECT coalesce(sum(pending_count),0) FROM auditproof.publication_admission))::text`).Scan(&value); e != nil {
			t.Fatal(e)
		}
		return value
	}
	beforeInvalid := counts()
	badInitial := map[string]string{}
	for k, v := range command {
		badInitial[k] = v
	}
	badInitial["request_id"] = "bad-initial-reason"
	badInitial["reason"] = "not empty"
	h.expect(h.json("POST", collection, "checker", badInitial), 400)
	if counts() != beforeInvalid {
		t.Fatal("invalid initial reason changed durable state")
	}
	first := decode(h.json("POST", collection, "checker", command), 201)
	if first.Report.Status != "unapproved" || first.Report.ReviewStatus != "not_assessed" || first.Report.Version != 1 || first.Report.Summary == nil || first.Report.Summary.DuePaise != "10000" || first.Report.Summary.AppliedPaise != "4000" || first.Report.Summary.VariancePaise != "6000" {
		t.Fatalf("literal first report: %+v", first.Report)
	}
	path := collection + "/" + first.Report.ID
	h.expect(h.request("GET", path+"/export", "auditor", "", nil), 409)
	again := decode(h.json("POST", collection, "checker", command), 200)
	if again.Report.ID != first.Report.ID || again.ManifestSHA256 != first.ManifestSHA256 {
		t.Fatal("report replay changed result")
	}
	for _, actor := range []string{"preparer", "checker", "auditor"} {
		h.expect(h.request("GET", path, actor, "", nil), 200)
		h.expect(h.request("GET", "/api/finance/captures/"+captureID+"/reports", actor, "", nil), 200)
	}
	for _, actor := range []string{"machine", "reporter", "legacy"} {
		h.expect(h.request("GET", path, actor, "", nil), 403)
		h.expect(h.request("GET", path+"/export", actor, "", nil), 403)
	}
	h.expect(h.request("GET", path, "foreign", "", nil), 404)
	h.expect(h.json("POST", collection, "foreign", command), 404)
	for _, field := range []string{"tenant_id", "principal_id", "issued_at", "source_id", "version", "hash"} {
		bad := map[string]string{}
		for k, v := range command {
			bad[k] = v
		}
		bad[field] = "forged"
		h.expect(h.json("POST", collection, "checker", bad), 400)
	}
	for _, raw := range []string{`{}`, `{"limit":0}`, `{"limit":11}`, `{"limit":1,"limit":2}`, `{"limit":null}`, `{"limit":1,"tenant_id":"foreign"}`} {
		h.expect(h.request("POST", collection+"/issue-due", "checker", "application/json", []byte(raw)), 400)
	}
	badAuto := map[string]string{}
	for k, v := range command {
		badAuto[k] = v
	}
	badAuto["request_id"] = "auto:" + captureID
	h.expect(h.json("POST", collection, "checker", badAuto), 400)
	h.expect(h.request("GET", path+"?tenant_id=foreign", "checker", "", nil), 400)
	h.expect(h.request("GET", path+"/export?format=json&format=csv", "checker", "", nil), 400)
	login := h.json("POST", "/api/session", "", map[string]string{"token": "fin45-checker"})
	h.expect(login, 200)
	cookies := login.Result().Cookies()
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	if json.Unmarshal(login.Body.Bytes(), &session) != nil || len(cookies) != 1 || session.CSRF == "" {
		t.Fatal("session fixture")
	}
	cookiePost := func(target string, value any, csrf string) *httptest.ResponseRecorder {
		t.Helper()
		raw, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("POST", "http://localhost"+target, bytes.NewReader(raw))
		r.AddCookie(cookies[0])
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		w := httptest.NewRecorder()
		h.api.ServeHTTP(w, r)
		return w
	}
	for _, csrf := range []string{"", "wrong"} {
		h.expect(cookiePost(collection, command, csrf), 403)
		h.expect(cookiePost(collection+"/issue-due", map[string]int{"limit": 1}, csrf), 403)
	}
	decode(cookiePost(collection, command, session.CSRF), 200)
	publish()
	original := h.request("GET", path+"/export", "auditor", "", nil)
	h.expect(original, 200)
	if original.Header().Get("X-Auditproof-Approval-Status") != "unapproved" || !strings.Contains(original.Header().Get("Content-Disposition"), "attachment") || original.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("report download/status headers")
	}
	bundle, e := reportevidence.Decode(original.Body.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = reportevidence.Verify(f.Ctx, bundle, f.Tenant, first.Report.ID, f.Policy.Keyring, 0); e != nil {
		t.Fatal("offline report recomputation", e)
	}
	importCSV("invoice", "report-invoice-later", "invoice_id,party_id,invoice_date,amount,currency\nI1,P,2000-01-01,200.00,INR\n")
	again = decode(h.json("POST", collection, "checker", command), 200)
	if again.ManifestSHA256 != first.ManifestSHA256 {
		t.Fatal("later import changed original")
	}
	amendment := map[string]string{"request_id": "report-amendment", "capture_id": captureID, "expected_previous_sha256": first.ManifestSHA256, "reason": "=late invoice update"}
	beforeInvalid = counts()
	for i, reason := range []string{"", " ", " leading", "trailing ", "bad\nreason", "bad\u0085reason", strings.Repeat("x", 2001)} {
		bad := map[string]string{}
		for k, v := range amendment {
			bad[k] = v
		}
		bad["request_id"] = "bad-amend-reason-" + strconv.Itoa(i)
		bad["reason"] = reason
		h.expect(h.json("POST", collection, "checker", bad), 400)
	}
	if counts() != beforeInvalid {
		t.Fatal("invalid amendment reasons changed durable state")
	}
	second := decode(h.json("POST", collection, "checker", amendment), 201)
	if second.Report.Version != 2 || second.Report.PreviousID != first.Report.ID || second.Report.Summary == nil || second.Report.Summary.DuePaise != "20000" || second.Report.Summary.VariancePaise != "16000" || second.Report.Selection.InvoiceSourceID == first.Report.Selection.InvoiceSourceID {
		t.Fatal("amendment did not recapture latest inputs")
	}
	publish()
	again = decode(h.json("POST", collection, "checker", amendment), 200)
	if again.Report.ID != second.Report.ID {
		t.Fatal("amendment retry changed identity")
	}
	stale := map[string]string{}
	for k, v := range amendment {
		stale[k] = v
	}
	stale["request_id"] = "stale-new-request"
	h.expect(h.json("POST", collection, "checker", stale), 409)
	finalJSON := h.request("GET", collection+"/"+second.Report.ID+"/export", "auditor", "", nil)
	h.expect(finalJSON, 200)
	csv := h.request("GET", collection+"/"+second.Report.ID+"/export?format=csv", "auditor", "", nil)
	h.expect(csv, 200)
	if !strings.Contains(csv.Body.String(), "'=late invoice update") || !strings.Contains(csv.Body.String(), "20000") {
		t.Fatal("derived CSV totals/formula safety")
	}
	oldJSON := h.request("GET", path+"/export", "auditor", "", nil)
	h.expect(oldJSON, 200)
	oldBundle, e := reportevidence.Decode(oldJSON.Body.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	oldResult, e := reportevidence.Verify(f.Ctx, oldBundle, f.Tenant, first.Report.ID, f.Policy.Keyring, 0)
	if e != nil || oldResult.Report.Summary.DuePaise != "10000" {
		t.Fatal("historical original changed", e)
	}
	binary := filepath.Join(t.TempDir(), "auditproof")
	build := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, "./cmd/auditproof")
	build.Dir = "../.."
	build.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off")
	if output, e := build.CombinedOutput(); e != nil {
		t.Fatalf("build actual report CLI: %v %s", e, output)
	}
	ring, e := json.Marshal(f.Policy.Keyring)
	if e != nil {
		t.Fatal(e)
	}
	ringFile := filepath.Join(f.Root, "report-public-keyring.json")
	bundleFile := filepath.Join(f.Root, "report-evidence.json")
	if e = os.WriteFile(ringFile, ring, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(bundleFile, finalJSON.Body.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	view, e := f.Provider.Load(f.Ctx, f.Tenant)
	if e != nil {
		t.Fatal(e)
	}
	cli := func(tenant, floor string, ok bool) {
		t.Helper()
		c := exec.CommandContext(f.Ctx, binary, "verify-report", "--bundle", bundleFile, "--tenant", tenant, "--report", second.Report.ID, "--keyring", ringFile, "--policy-sha", integrationSHA(ring), "--min-cycle", floor)
		output, e := c.CombinedOutput()
		if ok {
			if e != nil || !bytes.Contains(output, []byte("variance=16000")) {
				t.Fatalf("offline report CLI: %v %s", e, output)
			}
		} else if e == nil {
			t.Fatal("invalid independently expected report policy accepted")
		}
	}
	cli(f.Tenant, strconv.FormatInt(view.Accepted.State.Checkpoint.Sequence, 10), true)
	cli("foreign", "0", false)
	cli(f.Tenant, strconv.FormatInt(view.Accepted.State.Checkpoint.Sequence+1, 10), false)
	// The real source-built worker issues previously captured work over local HTTP.
	server := httptest.NewUnstartedServer(nil)
	workerConfig := httpapiConfigForFin45(h)
	workerConfig.Origin = "http://" + server.Listener.Addr().String()
	workerAPI, e := httpapi.New(workerConfig)
	if e != nil {
		t.Fatal(e)
	}
	server.Config.Handler = workerAPI
	server.Start()
	defer server.Close()
	workerDir := filepath.Join(f.Root, "private-worker")
	if e = os.Mkdir(workerDir, 0700); e != nil {
		t.Fatal(e)
	}
	tokenFile := filepath.Join(workerDir, "report-worker.token")
	if e = os.WriteFile(tokenFile, []byte("fin45-reporter"), 0600); e != nil {
		t.Fatal(e)
	}
	// Existing synthetic bearer strings are deliberately short. Replace this one
	// with a production-length token before exercising the actual file reader.
	workerToken := strings.Repeat("r", 48)
	for i := range h.credentials {
		if h.credentials[i].PrincipalID == "reporter" {
			h.credentials[i].TokenHash = httpapi.TokenHash(workerToken)
		}
	}
	h.save()
	if e = os.WriteFile(tokenFile, []byte(workerToken), 0600); e != nil {
		t.Fatal(e)
	}
	worker := exec.CommandContext(f.Ctx, binary, "schedule-worker", "--origin", server.URL, "--schedule", scheduleID, "--token-file", tokenFile, "--once", "--limit", "1", "--issue-reports")
	if output, e := worker.CombinedOutput(); e != nil || !bytes.Contains(output, []byte("captured_periods=1\nissued_reports=1")) {
		t.Fatalf("real opt-in report worker: %v %s", e, output)
	}
	// Current authority gates accepted retries as well as new writes.
	for i := range h.credentials {
		if h.credentials[i].PrincipalID == "checker" {
			h.credentials[i].Roles = []string{"auditor"}
		}
	}
	h.save()
	h.expect(h.json("POST", collection, "checker", command), 403)
	h.expect(cookiePost(collection, command, session.CSRF), 403)
	h.expect(cookiePost(collection+"/issue-due", map[string]int{"limit": 1}, session.CSRF), 403)
	t.Log("Real PG/HTTP report issuance, frozen original, fresh-input amendment, retained JSON/CSV, source-built verify-report and local-HTTP opt-in worker; in-process signing helper/test custody, not independent deployment or approval")
}
