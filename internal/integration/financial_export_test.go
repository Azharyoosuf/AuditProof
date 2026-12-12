package integration_test

import (
	"bytes"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	proof "github.com/azharyoosuf/auditproof"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/financeevidence"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

func TestFinancialExportHTTPPostgresOfflineCLI(t *testing.T) {
	f := newRecoveryFixture(t)
	policyDir := filepath.Join(f.Root, "financial-export-policy")
	if e := os.Mkdir(policyDir, 0700); e != nil {
		t.Fatal(e)
	}
	policyPath := filepath.Join(policyDir, "policy.json")
	credentials := []httpapi.Credential{
		{TenantID: f.Tenant, PrincipalID: "preparer", Kind: httpapi.KindHuman, Roles: []string{"preparer"}, TokenHash: httpapi.TokenHash("synthetic-export-preparer")},
		{TenantID: f.Tenant, PrincipalID: "maker", Kind: httpapi.KindHuman, Roles: []string{"preparer", "reviewer"}, TokenHash: httpapi.TokenHash("synthetic-export-maker")},
		{TenantID: f.Tenant, PrincipalID: "checker", Kind: httpapi.KindHuman, Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash("synthetic-export-checker")},
		{TenantID: f.Tenant, PrincipalID: "auditor", Kind: httpapi.KindHuman, Roles: []string{"auditor"}, TokenHash: httpapi.TokenHash("synthetic-export-auditor")},
		{TenantID: f.Tenant, PrincipalID: "machine", Kind: httpapi.KindMachine, Scopes: []string{httpapi.ScopeFinanceRun}, TokenHash: httpapi.TokenHash("synthetic-export-machine")},
		{TenantID: f.Tenant, Role: "reader", TokenHash: httpapi.TokenHash("synthetic-export-legacy")},
	}
	if err := httpapi.UpdatePolicyFile(f.Ctx, policyPath, func(p *httpapi.AuthFile) error { p.Credentials = credentials; return nil }); err != nil {
		t.Fatal(err)
	}
	server, err := httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, PolicySource: httpapi.FilePolicy{Path: policyPath}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, principal, contentType string, body []byte, code int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost"+path, bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer synthetic-export-"+principal)
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: status %d want %d: %s", method, path, w.Code, code, w.Body.String())
		}
		return w
	}
	jsonRequest := func(path, principal string, body any, code int) *httptest.ResponseRecorder {
		t.Helper()
		b, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		return request("POST", path, principal, "application/json", b, code)
	}
	signerBinary := filepath.Join(t.TempDir(), "auditproof-signer")
	_, signerSource, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve signer source")
	}
	signerBuild := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", signerBinary, "./cmd/auditproof-signer")
	signerBuild.Dir = filepath.Clean(filepath.Join(filepath.Dir(signerSource), "..", ".."))
	if output, e := signerBuild.CombinedOutput(); e != nil {
		t.Fatalf("build signer: %v %s", e, output)
	}
	signerBytes, e := os.ReadFile(signerBinary)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("source-built auditproof-signer SHA256=%s", integrationSHA(signerBytes))
	signerRing, e := truststate.EncodeKeyring(f.Policy.Keyring)
	if e != nil {
		t.Fatal(e)
	}
	signerRingPath, keyPath := filepath.Join(f.Root, "signer-public-keyring.json"), filepath.Join(f.Root, "isolated-signer-private.key")
	if e = os.WriteFile(signerRingPath, signerRing, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(keyPath, []byte(base64.RawURLEncoding.EncodeToString(f.Private)+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	anchor := func() {
		t.Helper()
		current, e := f.Journal.Current(f.Ctx, f.Tenant)
		if e != nil {
			t.Fatal(e)
		}
		command := exec.CommandContext(f.Ctx, signerBinary, "sign", "--tenant", f.Tenant, "--keyring", signerRingPath, "--policy-sha", integrationSHA(signerRing), "--private-key", keyPath, "--state-dir", f.Source.Dir, "--expected-state-sha", integrationStateSHA(t, current.State), "--issued-at", proof.NormalizeTimestampUTC(time.Now()).Format(time.RFC3339Nano), "--max-age", "1h")
		command.Env = []string{"AUDITPROOF_SIGNER_DATABASE_URL=" + f.ReaderURL}
		output, e := command.Output()
		if e != nil {
			t.Fatal("actual signer failed; child diagnostics withheld to protect credentials")
		}
		var signed struct {
			Status string `json:"status"`
			Live   bool   `json:"live"`
		}
		if json.Unmarshal(output, &signed) != nil || signed.Status != "locally_signed_pending_custody" || !signed.Live {
			t.Fatal("actual signer missing live/pending result")
		}
		if _, e = f.Worker(strings.Repeat("d", 64)).RunOnce(f.Ctx); e != nil {
			t.Fatal(e)
		}
	}
	accepted := func(w *httptest.ResponseRecorder, publish bool) string {
		t.Helper()
		var out struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.ID == "" {
			t.Fatal("missing accepted id")
		}
		if publish {
			anchor()
		}
		return out.ID
	}
	upload := func(kind, raw string) string {
		t.Helper()
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		file, e := m.CreateFormFile("file", kind+".csv")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = file.Write([]byte(raw)); e != nil {
			t.Fatal(e)
		}
		if e = m.WriteField("source_type", kind); e != nil {
			t.Fatal(e)
		}
		if e = m.WriteField("request_id", kind); e != nil {
			t.Fatal(e)
		}
		if e = m.Close(); e != nil {
			t.Fatal(e)
		}
		w := request("POST", "/api/finance/imports", "maker", m.FormDataContentType(), b.Bytes(), 201)
		var stage struct {
			ID  string `json:"id"`
			SHA string `json:"manifest_sha256"`
		}
		if json.Unmarshal(w.Body.Bytes(), &stage) != nil || stage.ID == "" || stage.SHA == "" {
			t.Fatal("invalid staged import")
		}
		return accepted(jsonRequest("/api/finance/imports/"+stage.ID+"/finalize", "maker", map[string]string{"request_id": kind + "-final", "expected_manifest_sha256": stage.SHA}, 201), true)
	}
	const invoiceCSV = "invoice_id,party_id,invoice_date,amount,currency\r\nI,P,2026-01-01,100.00,INR\r\n"
	const paymentCSV = "payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I,P,2026-01-02,40.00,INR\n"
	invoice, payment := upload("invoice", invoiceCSV), upload("payment", paymentCSV)
	runBody := map[string]string{"request_id": "selected-run", "invoice_source_id": invoice, "payment_source_id": payment, "invoice_from": "2026-01-01", "invoice_to": "2026-02-01", "payments_before": "2026-02-01"}
	runID := accepted(jsonRequest("/api/finance/runs", "maker", runBody, 201), false)
	path := "/api/finance/runs/" + runID
	request("GET", path+"/export", "auditor", "", nil, 409)
	anchor()
	read := func() ledger.RunState {
		t.Helper()
		w := request("GET", path, "auditor", "", nil, 200)
		var s ledger.RunState
		if json.Unmarshal(w.Body.Bytes(), &s) != nil {
			t.Fatal("run state")
		}
		return s
	}
	export := func(principal, query string, code int) *httptest.ResponseRecorder {
		t.Helper()
		return request("GET", path+"/export"+query, principal, "", nil, code)
	}
	verify := func(w *httptest.ResponseRecorder, approved bool, events, reviews, approvals int) financeevidence.Bundle {
		t.Helper()
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("X-Auditproof-Verification-Scope") != "selected-run-historical" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") {
			t.Fatal("unsafe or missing download headers", w.Header())
		}
		status := "unapproved"
		if approved {
			status = "approved"
		}
		if w.Header().Get("X-Auditproof-Approval-Status") != status {
			t.Fatal("approval header")
		}
		b, e := financeevidence.Decode(w.Body.Bytes())
		if e != nil {
			t.Fatal(e)
		}
		r, e := financeevidence.Verify(f.Ctx, b, f.Tenant, runID, f.Policy.Keyring, 4)
		if e != nil {
			t.Fatal(e)
		}
		if r.Approved != approved || r.Summary.DuePaise != "10000" || r.Summary.AppliedPaise != "4000" || r.Summary.VariancePaise != "6000" || r.ExceptionCount != 1 || r.UnresolvedCount != 1 || r.Scope != "selected_run_historical" || r.LiveFreshnessVerified || r.IndependentCustodyVerified || len(r.Run.Rows) != 2 {
			t.Fatalf("wrong derived result %+v", r)
		}
		if len(b.Evidence.Events) != events || len(b.Reviews) != reviews || len(b.Approvals) != approvals || len(b.Sources) != 2 || !bytes.Equal(b.Sources[0].Original, []byte(invoiceCSV)) || !bytes.Equal(b.Sources[1].Original, []byte(paymentCSV)) {
			t.Fatal("history/original bytes differ")
		}
		return b
	}
	verify(export("auditor", "", 200), false, 3, 0, 0)
	for _, principal := range []string{"maker", "checker", "auditor"} {
		export(principal, "?format=json", 200)
	}
	export("legacy", "", 403)
	export("preparer", "", 403)
	export("machine", "", 403)
	for _, q := range []string{"?format=xml", "?format=csv&format=json", "?tenant_id=foreign", "?min_cycle=0", "?format="} {
		export("auditor", q, 400)
	}
	proposal := accepted(jsonRequest(path+"/reviews", "maker", map[string]any{"request_id": "proposal", "expected_review_sha256": "", "proposal_id": "", "decision": "", "kind": "proposal", "source_type": "invoice", "ordinal": 1, "reason": "=untrusted spreadsheet formula"}, 201), true)
	state := read()
	// A distinct reviewer dispositions the maker proposal.
	accepted(jsonRequest(path+"/reviews", "checker", map[string]any{"request_id": "disposition", "kind": "disposition", "expected_review_sha256": state.ReviewHeadSHA256, "proposal_id": proposal, "source_type": "invoice", "ordinal": 1, "decision": "needs_information", "reason": "Remaining balance unresolved"}, 201), true)
	state = read()
	accepted(jsonRequest(path+"/approvals", "checker", map[string]string{"request_id": "approval", "expected_review_sha256": state.ReviewHeadSHA256, "reason": "Approved declared scope with unresolved balance"}, 201), false)
	export("auditor", "", 409)
	anchor()
	approvedResponse := export("auditor", "", 200)
	bundle := verify(approvedResponse, true, 6, 2, 1)
	before := bytes.Clone(bundle.Run)
	faultCounts(t, f, 6, 0, 6)
	csvResponse := export("auditor", "?format=csv", 200)
	rows, e := csv.NewReader(bytes.NewReader(csvResponse.Body.Bytes())).ReadAll()
	if e != nil {
		t.Fatal(e)
	}
	column := map[string]int{}
	if len(rows) == 0 {
		t.Fatal("missing CSV header")
	}
	for i, name := range rows[0] {
		column[name] = i
	}
	cell := func(row int, name string) string {
		t.Helper()
		i, ok := column[name]
		if !ok || row >= len(rows) || i >= len(rows[row]) {
			t.Fatalf("missing CSV cell %d %s", row, name)
		}
		return rows[row][i]
	}
	if len(rows) != 6 || cell(1, "scope") != "selected_run_historical" || cell(1, "approved") != "true" || cell(1, "exception_count") != "1" || cell(1, "unresolved_count") != "1" || cell(1, "due_total_paise") != "10000" || cell(1, "applied_total_paise") != "4000" || cell(1, "net_variance_paise") != "6000" || cell(4, "reason") != "'=untrusted spreadsheet formula" {
		t.Fatal("derived CSV arithmetic/cohort/formula protection", rows)
	}
	for name, want := range map[string]string{"invoice_from": "2026-01-01", "invoice_to": "2026-02-01", "payments_before": "2026-02-01", "rule_version": "invoice-payment-v1", "currency": "INR", "basis": "invoice-cohort reconciliation with payments through cutoff"} {
		if cell(1, name) != want {
			t.Fatalf("CSV %s=%q want %q", name, cell(1, name), want)
		}
	}
	// Build the actual offline command from the current source, without a binary override.
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve source")
	}
	binary := filepath.Join(t.TempDir(), "auditproof")
	build := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, "./cmd/auditproof")
	build.Dir = filepath.Clean(filepath.Join(filepath.Dir(source), "..", ".."))
	if output, e := build.CombinedOutput(); e != nil {
		t.Fatalf("build actual CLI: %v %s", e, output)
	}
	binaryBytes, e := os.ReadFile(binary)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("source-built auditproof SHA256=%s", integrationSHA(binaryBytes))
	ringBytes, e := truststate.EncodeKeyring(f.Policy.Keyring)
	if e != nil {
		t.Fatal(e)
	}
	ringPath := filepath.Join(f.Root, "financial-public-keyring.json")
	if e = os.WriteFile(ringPath, ringBytes, 0600); e != nil {
		t.Fatal(e)
	}
	bundlePath := filepath.Join(f.Root, "financial-bundle.json")
	if e = os.WriteFile(bundlePath, approvedResponse.Body.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	cli := func(file, tenant, run, ring, sha, floor string, valid bool) {
		t.Helper()
		command := exec.CommandContext(f.Ctx, binary, "verify-financial", "--bundle", file, "--tenant", tenant, "--run", run, "--keyring", ring, "--policy-sha", sha, "--min-cycle", floor)
		// No database, server, private key or inherited fixture credentials reach the verifier.
		command.Env = []string{"PATH=" + os.Getenv("PATH")}
		output, e := command.CombinedOutput()
		if valid {
			if e != nil || !bytes.Contains(output, []byte("Due=10000 paise; applied=4000 paise; variance=6000 paise")) || !bytes.Contains(output, []byte("Approved=true; exceptions=1; unresolved=1")) || !bytes.Contains(output, []byte("latest state, live freshness, independent custody and source truth are not established")) {
				t.Fatalf("valid offline CLI failed: %v %s", e, output)
			}
		} else if e == nil {
			t.Fatal("invalid offline evidence accepted", string(output))
		}
	}
	sha := integrationSHA(ringBytes)
	cli(bundlePath, f.Tenant, runID, ringPath, sha, "7", true)
	cli(bundlePath, "foreign", runID, ringPath, sha, "7", false)
	cli(bundlePath, f.Tenant, "019b0000-0000-7000-8000-000000000099", ringPath, sha, "7", false)
	cli(bundlePath, f.Tenant, runID, ringPath, strings.Repeat("0", 64), "7", false)
	cli(bundlePath, f.Tenant, runID, ringPath, sha, "8", false)
	wrongRing := f.Policy.Keyring
	wrongRing.Keys = append([]truststate.Key(nil), wrongRing.Keys...)
	wrongRing.Keys[0].PublicKey = strings.Repeat("A", 43)
	wrongBytes, e := truststate.EncodeKeyring(wrongRing)
	if e != nil {
		t.Fatal(e)
	}
	wrongPath := filepath.Join(f.Root, "wrong-public-keyring.json")
	if e = os.WriteFile(wrongPath, wrongBytes, 0600); e != nil {
		t.Fatal(e)
	}
	cli(bundlePath, f.Tenant, runID, wrongPath, integrationSHA(wrongBytes), "7", false)
	tampered := bundle
	tampered.Sources = append([]financeevidence.SourceProof(nil), bundle.Sources...)
	tampered.Sources[0].Original = []byte(strings.Replace(invoiceCSV, "100.00", "101.00", 1))
	tamperedBytes, e := financeevidence.Encode(tampered)
	if e != nil {
		t.Fatal(e)
	}
	tamperPath := filepath.Join(f.Root, "tampered-financial.json")
	if e = os.WriteFile(tamperPath, tamperedBytes, 0600); e != nil {
		t.Fatal(e)
	}
	cli(tamperPath, f.Tenant, runID, ringPath, sha, "7", false)
	// A new selected review cannot be silently omitted while it awaits retention.
	state = read()
	accepted(jsonRequest(path+"/reviews", "maker", map[string]any{"request_id": "pending-note", "proposal_id": "", "source_type": "", "ordinal": 0, "decision": "", "kind": "note", "expected_review_sha256": state.ReviewHeadSHA256, "reason": "New note invalidates historical approval"}, 201), false)
	export("auditor", "", 409)
	anchor()
	after := verify(export("auditor", "", 200), false, 7, 3, 1)
	if !bytes.Equal(before, after.Run) {
		t.Fatal("exports or review changed immutable run")
	}
	// Unrelated run metadata is required too: its run association is authenticated inside the manifest.
	runBody["request_id"] = "unrelated-run"
	other := accepted(jsonRequest("/api/finance/runs", "maker", runBody, 201), true)
	accepted(jsonRequest("/api/finance/runs/"+other+"/reviews", "maker", map[string]any{"request_id": "unrelated-note", "expected_review_sha256": "", "proposal_id": "", "source_type": "", "ordinal": 0, "decision": "", "kind": "note", "reason": "Unrelated selected-run metadata still required"}, 201), true)
	complete := verify(export("auditor", "", 200), false, 9, 4, 1)
	complete.Reviews = complete.Reviews[:3]
	if _, e = financeevidence.Verify(f.Ctx, complete, f.Tenant, runID, f.Policy.Keyring, 10); e == nil {
		t.Fatal("omitted unrelated review manifest accepted")
	}
	if e = httpapi.UpdatePolicyFile(f.Ctx, policyPath, func(p *httpapi.AuthFile) error { p.Credentials[3].Revoked = true; return nil }); e != nil {
		t.Fatal(e)
	}
	denied := export("auditor", "", 401)
	if bytes.Contains(denied.Body.Bytes(), []byte("invoice_id")) || bytes.Contains(denied.Body.Bytes(), []byte(runID)) {
		t.Fatal("revoked export leaked financial data")
	}
	faultCounts(t, f, 9, 0, 9)
	t.Log("Real HTTP imports/run/reviews/approval -> actual signer/local publication -> JSON/CSV -> source-built offline CLI; local test custody, no latest/live/independent-custody/source-truth claim")
}
