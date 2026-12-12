package integration_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/financeevidence"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

func TestFinancialAcceptanceLiteralWorkflow(t *testing.T) {
	f := newRecoveryFixture(t)
	h := fin45Server(t, f)
	readFixture := func(name string) []byte {
		t.Helper()
		b, e := os.ReadFile("../../docs/evidence/finance/" + name)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	invoice, stage, uploadBody, uploadCT := h.upload("invoice", "literal-invoice", readFixture("invoices.csv"))
	payment, _, _, _ := h.upload("payment", "literal-payment", readFixture("payments.csv"))
	runBody := map[string]string{"request_id": "literal-run", "invoice_source_id": invoice.ID, "payment_source_id": payment.ID, "invoice_from": "2026-01-01", "invoice_to": "2026-02-01", "payments_before": "2026-02-01"}
	result := h.accepted(h.json("POST", "/api/finance/runs", "maker", runBody), 201)
	path := "/api/finance/runs/" + result.ID
	s := h.state(result.ID)
	fin45LiteralRows(t, s.Run, readFixture("expected_invoices.csv"), readFixture("expected_payments.csv"))
	if s.Summary.DuePaise != "100030" || s.Summary.AppliedPaise != "46030" || s.Summary.VariancePaise != "54000" || s.Summary.PositiveVariancePaise != "56000" || s.Summary.OverpaymentPaise != "2000" || s.ExceptionCount != 17 || len(s.ReviewTargets) != 17 {
		t.Fatalf("literal totals/scope %+v", s.Summary)
	}
	initialRun, e := finance.EncodeRun(s.Run)
	if e != nil {
		t.Fatal(e)
	}
	var firstProposalBody, lastDispositionBody map[string]any
	for n, target := range s.ReviewTargets {
		current := h.state(result.ID)
		body := fin45Review(fmt.Sprintf("literal-proposal-%d", n), current.ReviewHeadSHA256, "proposal", "", target.SourceType, target.Ordinal, "")
		p := h.accepted(h.json("POST", path+"/reviews", "maker", body), 201)
		if n == 0 {
			firstProposalBody = body
		}
		current = h.state(result.ID)
		lastDispositionBody = fin45Review(fmt.Sprintf("literal-disposition-%d", n), current.ReviewHeadSHA256, "disposition", p.ID, target.SourceType, target.Ordinal, "needs_information")
		h.accepted(h.json("POST", path+"/reviews", "checker", lastDispositionBody), 201)
	}
	s = h.state(result.ID)
	approvalBody := map[string]string{"request_id": "literal-approval", "expected_review_sha256": s.ReviewHeadSHA256, "reason": "All seventeen exceptions explicitly reviewed, differences remain"}
	h.accepted(h.json("POST", path+"/approvals", "checker", approvalBody), 201)
	s = h.state(result.ID)
	if !s.Approved || s.UnresolvedCount != 17 || s.Approval == nil || len(s.Approval.Entries) != 17 {
		t.Fatal("literal approval hid unresolved or omitted targets")
	}
	nowRun, _ := finance.EncodeRun(s.Run)
	if !bytes.Equal(initialRun, nowRun) {
		t.Fatal("reviews mutated numerical run")
	}
	faultCounts(t, f, 38, 0, 38)
	jsonExport := h.request("GET", path+"/export", "auditor", "", nil)
	h.expect(jsonExport, 200)
	bundle, e := financeevidence.Decode(jsonExport.Body.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	verified, e := financeevidence.Verify(f.Ctx, bundle, f.Tenant, result.ID, f.Policy.Keyring, 39)
	if e != nil || !verified.Approved || verified.UnresolvedCount != 17 || len(verified.Run.Rows) != 31 || verified.Summary.VariancePaise != "54000" {
		t.Fatal("literal exported financial proof", e)
	}
	csvExport := h.request("GET", path+"/export?format=csv", "auditor", "", nil)
	h.expect(csvExport, 200)
	rows, e := csv.NewReader(bytes.NewReader(csvExport.Body.Bytes())).ReadAll()
	if e != nil || len(rows) != 67 {
		t.Fatalf("CSV rows=%d want67 (header+summary+31results+34reviews): %v", len(rows), e)
	}
	fin45VerifyActualCLI(t, f, jsonExport.Body.Bytes(), result.ID)
	fin45RoleMatrix(t, h, path, invoice.ID, stage, uploadBody, uploadCT, runBody, firstProposalBody, lastDispositionBody, approvalBody)
	faultCounts(t, f, 38, 0, 38)
	// Two independently instantiated handlers and different requests contend for
	// one review head. Exactly one command commits; no retry alias masks CAS.
	cfg := httpapiConfigForFin45(h)
	second, e := httpapi.New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	head := h.state(result.ID).ReviewHeadSHA256
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for n, api := range []*httpapi.Server{h.api, second} {
		wg.Add(1)
		go func(n int, api *httpapi.Server) {
			defer wg.Done()
			raw, _ := json.Marshal(fin45Review(fmt.Sprintf("opposing-note-%d", n), head, "note", "", "", 0, ""))
			r := httptest.NewRequest("POST", "http://localhost"+path+"/reviews", bytes.NewReader(raw))
			r.Header.Set("Authorization", "Bearer fin45-maker")
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			codes <- w.Code
		}(n, api)
	}
	wg.Wait()
	close(codes)
	got := map[int]int{}
	for c := range codes {
		got[c]++
	}
	if got[201] != 1 || got[409] != 1 {
		t.Fatalf("opposing CAS statuses %+v", got)
	}
	f.Sign(t, true)
	if _, e = f.Worker(strings.Repeat("f", 64)).RunOnce(f.Ctx); e != nil {
		t.Fatal(e)
	}
	faultCounts(t, f, 39, 0, 39)
	current := h.state(result.ID)
	if current.Approved || current.Approval == nil || current.ReviewHeadSHA256 == head {
		t.Fatal("CAS/new review did not invalidate exact approval scope")
	}
	h.accepted(h.json("POST", path+"/approvals", "checker", approvalBody), 200)
	fin45CurrentPolicyAndCSRF(t, h, path, stage, runBody, firstProposalBody, approvalBody)
	faultCounts(t, f, 39, 0, 39)
	t.Log("FIN45: literal31rows/17exceptions/38approvedevents, realHTTP scopedrole+foreignworkspace matrix, cookieCSRF/currentpolicy and two-handlerCAS; one later note yields39events/39completed; in-process synthetic signatures, actual source-built offline CLI")
}

func fin45LiteralRows(t *testing.T, r finance.Run, invoice, payment []byte) {
	t.Helper()
	if len(r.Rows) != 31 {
		t.Fatalf("result rows %d want31", len(r.Rows))
	}
	index := 0
	for typ, raw := range map[string][]byte{"invoice": invoice, "payment": payment} {
		records, e := csv.NewReader(bytes.NewReader(raw)).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		start := 0
		if typ == "payment" {
			start = 14
		}
		for n, row := range records[1:] {
			got := r.Rows[start+n]
			ordinal, _ := strconv.Atoi(row[0])
			val := func(v *string) string {
				if v == nil {
					return ""
				}
				return *v
			}
			if got.SourceType != typ || got.Ordinal != ordinal || got.Status != row[2] {
				t.Fatalf("literal %s row%d identity/status", typ, ordinal)
			}
			if typ == "invoice" {
				if val(got.DuePaise) != row[3] || val(got.AppliedPaise) != row[4] || val(got.VariancePaise) != row[5] || strings.Join(got.Flags, "|") != row[6] {
					t.Fatalf("literal invoice row%d amounts/flags %+v", ordinal, got)
				}
			} else if val(got.AppliedPaise) != row[3] || strings.Join(got.Flags, "|") != row[4] {
				t.Fatalf("literal payment row%d amounts/flags %+v", ordinal, got)
			}
			index++
		}
	}
	if index != 31 {
		t.Fatal("literal coverage")
	}
}
func fin45VerifyActualCLI(t *testing.T, f *recoveryFixture, bundle []byte, run string) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "auditproof")
	_, source, _, _ := runtime.Caller(0)
	cmd := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", exe, "./cmd/auditproof")
	cmd.Dir = filepath.Clean(filepath.Join(filepath.Dir(source), "../.."))
	if output, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("build offline CLI %v %s", e, output)
	}
	policy, e := truststate.EncodeKeyring(f.Policy.Keyring)
	if e != nil {
		t.Fatal(e)
	}
	artifact := filepath.Join(f.Root, "literal-evidence.json")
	keyring := filepath.Join(f.Root, "literal-keyring.json")
	if e = os.WriteFile(artifact, bundle, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(keyring, policy, 0600); e != nil {
		t.Fatal(e)
	}
	args := []string{"verify-financial", "--bundle", artifact, "--tenant", f.Tenant, "--run", run, "--keyring", keyring, "--policy-sha", integrationSHA(policy), "--min-cycle", "39"}
	cmd = exec.CommandContext(f.Ctx, exe, args...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("offline CLI %v %s", e, out)
	}
	for _, text := range []string{"Due=100030 paise", "applied=46030 paise", "variance=54000 paise", "Approved=true", "exceptions=17", "unresolved=17"} {
		if !strings.Contains(string(out), text) {
			t.Fatalf("missing literal verifier output %q", text)
		}
	}
	args[len(args)-1] = "40"
	cmd = exec.CommandContext(f.Ctx, exe, args...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	if e = cmd.Run(); e == nil {
		t.Fatal("replayed literal checkpoint below externalfloor accepted")
	}
}

func fin45RoleMatrix(t *testing.T, h *fin45HTTP, path, sourceID string, stage fin45Stage, upload []byte, ct string, run map[string]string, proposal, disposition map[string]any, approval map[string]string) {
	t.Helper()
	type actor struct {
		id                                                                                                     string
		stagePOST, stageGET, finalize, dataset, runPOST, runGET, proposal, note, disposition, approval, export int
	}
	actors := []actor{
		{"maker", 200, 200, 200, 200, 200, 200, 200, 409, 409, 409, 200},
		{"preparer", 201, 404, 404, 200, 409, 200, 409, 409, 403, 403, 403},
		{"checker", 403, 403, 403, 200, 403, 200, 409, 409, 200, 200, 200},
		{"auditor", 403, 403, 403, 200, 403, 200, 403, 403, 403, 403, 200},
		{"machine", 201, 404, 404, 403, 409, 403, 403, 403, 403, 403, 403},
		{"legacy", 403, 403, 403, 403, 403, 403, 403, 403, 403, 403, 403},
		{"foreign", 201, 404, 404, 404, 404, 404, 404, 404, 404, 404, 404},
	}
	note := map[string]any{}
	for k, v := range proposal {
		note[k] = v
	}
	note["kind"] = "note"
	for _, a := range actors {
		t.Run("route-role-"+a.id, func(t *testing.T) {
			sub := *h
			sub.t = t
			h := &sub
			h.expect(h.request("POST", "/api/finance/imports", a.id, ct, upload), a.stagePOST)
			h.expect(h.request("GET", "/api/finance/imports/"+stage.ID, a.id, "", nil), a.stageGET)
			h.expect(h.json("POST", "/api/finance/imports/"+stage.ID+"/finalize", a.id, map[string]string{"request_id": "literal-invoice-final", "expected_manifest_sha256": stage.ManifestSHA256}), a.finalize)
			h.expect(h.request("GET", "/api/finance/datasets/"+sourceID, a.id, "", nil), a.dataset)
			h.expect(h.json("POST", "/api/finance/runs", a.id, run), a.runPOST)
			h.expect(h.request("GET", path, a.id, "", nil), a.runGET)
			h.expect(h.json("POST", path+"/reviews", a.id, proposal), a.proposal)
			h.expect(h.json("POST", path+"/reviews", a.id, note), a.note)
			h.expect(h.json("POST", path+"/reviews", a.id, disposition), a.disposition)
			h.expect(h.json("POST", path+"/approvals", a.id, approval), a.approval)
			for _, suffix := range []string{"/export", "/export?format=csv"} {
				w := h.request("GET", path+suffix, a.id, "", nil)
				h.expect(w, a.export)
				if a.export != 200 && (bytes.Contains(w.Body.Bytes(), []byte("I001")) || bytes.Contains(w.Body.Bytes(), []byte("100030"))) {
					t.Fatal("denied export leaked literal finance data")
				}
			}
		})
	}
	// Unknown external authority fields must not become accepted business data.
	for field := range map[string]bool{"tenant_id": true, "principal_id": true, "rows": true, "rule_version": true} {
		bad := map[string]any{}
		for k, v := range run {
			bad[k] = v
		}
		bad[field] = "forged"
		h.expect(h.json("POST", "/api/finance/runs", "maker", bad), 400)
	}
	badApproval := map[string]any{}
	for k, v := range approval {
		badApproval[k] = v
	}
	badApproval["approved"] = true
	h.expect(h.json("POST", path+"/approvals", "checker", badApproval), 400)
	foreign, err := h.f.App.Records(h.f.Ctx, "foreign-fin45")
	if err != nil || len(foreign) != 0 {
		t.Fatal("foreign resource probes accepted tenant history", err)
	}
}
func fin45CurrentPolicyAndCSRF(t *testing.T, h *fin45HTTP, path string, stage fin45Stage, run map[string]string, proposal map[string]any, approval map[string]string) {
	t.Helper()
	login := h.json("POST", "/api/session", "", map[string]string{"token": "fin45-maker"})
	h.expect(login, 200)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatal("private session cookie missing")
	}
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	if json.Unmarshal(login.Body.Bytes(), &session) != nil || session.CSRF == "" {
		t.Fatal("csrf response")
	}
	cookieCall := func(method, target, ct string, body []byte, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost"+target, bytes.NewReader(body))
		r.AddCookie(cookies[0])
		r.Header.Set("Content-Type", ct)
		r.Header.Set("X-CSRF-Token", csrf)
		w := httptest.NewRecorder()
		h.api.ServeHTTP(w, r)
		return w
	}
	marshal := func(v any) []byte {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	stageBody, stageCT := fin45Multipart(t, "invoice", "cookie-stage", []byte("invoice_id,party_id,invoice_date,amount,currency\nI,P,2026-01-01,1,INR\n"))
	for _, command := range []struct {
		target, ct string
		body       []byte
	}{{"/api/finance/imports", stageCT, stageBody}, {"/api/finance/imports/" + stage.ID + "/finalize", "application/json", marshal(map[string]string{"request_id": "literal-invoice-final", "expected_manifest_sha256": stage.ManifestSHA256})}, {"/api/finance/runs", "application/json", marshal(run)}, {path + "/reviews", "application/json", marshal(proposal)}, {path + "/approvals", "application/json", marshal(approval)}} {
		h.expect(cookieCall("POST", command.target, command.ct, command.body, ""), 403)
		h.expect(cookieCall("POST", command.target, command.ct, command.body, "wrong-csrf"), 403)
	}
	h.expect(cookieCall("POST", "/api/finance/runs", "application/json", marshal(run), session.CSRF), 200)
	h.expect(cookieCall("GET", path+"/export", "", nil, ""), 200)
	h.credentials[0].Roles = []string{"auditor"}
	h.save()
	h.expect(h.json("POST", "/api/finance/runs", "maker", run), 403)
	h.expect(h.json("POST", path+"/reviews", "maker", proposal), 403)
	h.expect(cookieCall("POST", "/api/finance/runs", "application/json", marshal(run), session.CSRF), 403)
	h.credentials[0].Roles = []string{"preparer", "reviewer"}
	h.credentials[0].TokenHash = httpapi.TokenHash("fin45-maker-rotated")
	h.save()
	h.expect(h.json("POST", "/api/finance/runs", "maker", run), 401)
	h.expect(cookieCall("GET", path, "", nil, ""), 401)
	h.expect(h.json("POST", "/api/finance/runs", "maker-rotated", run), 200)
	h.credentials[0].Revoked = true
	h.save()
	h.expect(h.json("POST", "/api/finance/runs", "maker-rotated", run), 401)
	h.credentials[2].Revoked = true
	h.save()
	h.expect(h.json("POST", path+"/approvals", "checker", approval), 401)
}
