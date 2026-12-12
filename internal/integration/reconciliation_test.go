package integration_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

func TestReconciliationHTTPPostgresReviewApproval(t *testing.T) {
	f := newRecoveryFixture(t)
	policyDir := filepath.Join(f.Root, "reconcile-policy")
	if e := os.Mkdir(policyDir, 0700); e != nil {
		t.Fatal(e)
	}
	policyPath := filepath.Join(policyDir, "auth.json")
	credentials := []httpapi.Credential{
		{TenantID: f.Tenant, PrincipalID: "maker", Kind: httpapi.KindHuman, Roles: []string{"preparer", "reviewer"}, TokenHash: httpapi.TokenHash("synthetic-reconcile-maker")},
		{TenantID: f.Tenant, PrincipalID: "checker", Kind: httpapi.KindHuman, Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash("synthetic-reconcile-checker")},
		{TenantID: f.Tenant, PrincipalID: "other", Kind: httpapi.KindHuman, Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash("synthetic-reconcile-other")},
		{TenantID: f.Tenant, PrincipalID: "auditor", Kind: httpapi.KindHuman, Roles: []string{"auditor"}, TokenHash: httpapi.TokenHash("synthetic-reconcile-auditor")},
		{TenantID: f.Tenant, PrincipalID: "machine", Kind: httpapi.KindMachine, Scopes: []string{httpapi.ScopeFinanceRun}, TokenHash: httpapi.TokenHash("synthetic-reconcile-machine")},
		{TenantID: f.Tenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-reconcile-legacy")},
	}
	if e := httpapi.UpdatePolicyFile(f.Ctx, policyPath, func(p *httpapi.AuthFile) error { p.Credentials = credentials; return nil }); e != nil {
		t.Fatal(e)
	}
	server, e := httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, PolicySource: httpapi.FilePolicy{Path: policyPath}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}
	request := func(method, path, principal, contentType string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost"+path, bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer synthetic-reconcile-"+principal)
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, code int) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("status%d want%d body%s", w.Code, code, w.Body.String())
		}
	}
	jsonRequest := func(method, path, principal string, body any) *httptest.ResponseRecorder {
		t.Helper()
		b, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		return request(method, path, principal, "application/json", b)
	}
	accepted := func(w *httptest.ResponseRecorder, status int) ledger.FinanceResult {
		t.Helper()
		expect(w, status)
		var out struct {
			ID                string       `json:"id"`
			Event             ledger.Event `json:"event"`
			Replay            bool         `json:"replay"`
			Status            string       `json:"status"`
			PublicationStatus string       `json:"publication_status"`
		}
		if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.ID == "" || out.Status != "committed" || out.PublicationStatus != "not_checked" {
			t.Fatal("accepted response shape")
		}
		if status == 201 {
			if out.Replay {
				t.Fatal("new response claims replay")
			}
			f.Sign(t, true)
			result, e := f.Worker(strings.Repeat("e", 64)).RunOnce(f.Ctx)
			if e != nil || result.State.Checkpoint.RecordCount != out.Event.Sequence {
				t.Fatal("source/run/review/approval publication", e)
			}
		} else if !out.Replay {
			t.Fatal("retry response lacks replay")
		}
		return ledger.FinanceResult{ID: out.ID, Event: out.Event, Replay: out.Replay}
	}
	upload := func(kind, raw, requestID string) ledger.FinanceResult {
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
		if e = m.WriteField("request_id", requestID); e != nil {
			t.Fatal(e)
		}
		if e = m.Close(); e != nil {
			t.Fatal(e)
		}
		w := request("POST", "/api/finance/imports", "maker", m.FormDataContentType(), b.Bytes())
		expect(w, 201)
		var stage struct{ ID, ManifestSHA256 string }
		var fields map[string]json.RawMessage
		if json.Unmarshal(w.Body.Bytes(), &fields) != nil || json.Unmarshal(fields["id"], &stage.ID) != nil || json.Unmarshal(fields["manifest_sha256"], &stage.ManifestSHA256) != nil {
			t.Fatal("stage shape")
		}
		return accepted(jsonRequest("POST", "/api/finance/imports/"+stage.ID+"/finalize", "maker", map[string]string{"request_id": requestID + "-final", "expected_manifest_sha256": stage.ManifestSHA256}), 201)
	}
	invoice := upload("invoice", "invoice_id,party_id,invoice_date,amount,currency\nI,P,2026-01-01,100,INR\n", "invoice")
	payment := upload("payment", "payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I,P,2026-01-02,40,INR\n", "payment")
	runBody := map[string]string{"request_id": "run-one", "invoice_source_id": invoice.ID, "payment_source_id": payment.ID, "invoice_from": "2026-01-01", "invoice_to": "2026-02-01", "payments_before": "2026-02-01"}
	for _, principal := range []string{"checker", "auditor", "legacy"} {
		expect(jsonRequest("POST", "/api/finance/runs", principal, runBody), 403)
	}
	runResult := accepted(jsonRequest("POST", "/api/finance/runs", "maker", runBody), 201)
	runPath := "/api/finance/runs/" + runResult.ID
	retryRun := accepted(jsonRequest("POST", "/api/finance/runs", "maker", runBody), 200)
	if !reflect.DeepEqual(retryRun.Event, runResult.Event) || retryRun.ID != runResult.ID {
		t.Fatal("run retry changed event")
	}
	changedRun := map[string]string{}
	for k, v := range runBody {
		changedRun[k] = v
	}
	changedRun["payments_before"] = "2026-02-02"
	expect(jsonRequest("POST", "/api/finance/runs", "maker", changedRun), 409)
	read := func() ledger.RunState {
		t.Helper()
		w := request("GET", runPath, "auditor", "", nil)
		expect(w, 200)
		var state ledger.RunState
		if json.Unmarshal(w.Body.Bytes(), &state) != nil {
			t.Fatal("run state shape")
		}
		return state
	}
	state := read()
	if len(state.Run.Rows) != 2 || state.Run.Rows[0].Status != "partial" || state.Summary.DuePaise != "10000" || state.Summary.AppliedPaise != "4000" || state.Summary.VariancePaise != "6000" || state.ExceptionCount != 1 || state.UnresolvedCount != 1 || state.Approved || state.Run.PrincipalID != "maker" {
		t.Fatalf("computed run %+v", state)
	}
	originalRun, _ := finance.EncodeRun(state.Run)
	approveBody := func(id, head string) map[string]string {
		return map[string]string{"request_id": id, "expected_review_sha256": head, "reason": "Reviewed the exact declared scope"}
	}
	expect(jsonRequest("POST", runPath+"/approvals", "checker", approveBody("incomplete", "")), 409)
	expect(jsonRequest("POST", runPath+"/approvals", "maker", approveBody("self-denied", "")), 403)
	reviewBody := func(id, head, kind, proposal, decision, reason string) map[string]any {
		return map[string]any{"request_id": id, "expected_review_sha256": head, "kind": kind, "proposal_id": proposal, "source_type": "invoice", "ordinal": 1, "decision": decision, "reason": reason}
	}
	propBody := reviewBody("proposal-one", "", "proposal", "", "", "Missing remaining payment")
	expect(jsonRequest("POST", runPath+"/reviews", "auditor", propBody), 403)
	proposal := accepted(jsonRequest("POST", runPath+"/reviews", "maker", propBody), 201)
	state = read()
	if state.ReviewHeadSHA256 == "" || len(state.Reviews) != 1 {
		t.Fatal("proposal head")
	}
	dispositionBody := reviewBody("disposition-one", state.ReviewHeadSHA256, "disposition", proposal.ID, "needs_information", "Remaining balance is unresolved")
	disposition := accepted(jsonRequest("POST", runPath+"/reviews", "checker", dispositionBody), 201)
	state = read()
	if state.UnresolvedCount != 1 {
		t.Fatal("unresolved disposition hidden")
	}
	approvalBody := approveBody("approval-one", state.ReviewHeadSHA256)
	approval := accepted(jsonRequest("POST", runPath+"/approvals", "checker", approvalBody), 201)
	state = read()
	if !state.Approved || state.Approval == nil || state.Approval.ID != approval.ID || len(state.Approval.Entries) != 1 || state.UnresolvedCount != 1 {
		t.Fatal("approval implies wrong scope/resolution")
	}
	entry := state.Approval.Entries[0]
	if entry.ProposalID != proposal.ID || entry.ProposalPrincipalID != "maker" || entry.DispositionID != disposition.ID || entry.DispositionPrincipalID != "checker" || entry.Decision != "needs_information" {
		t.Fatal("approval attribution mismatch")
	}
	faultCounts(t, f, 6, 0, 6)
	// Later notes invalidate current approval without rewriting its exact historical head.
	noteBody := map[string]any{"request_id": "later-note", "expected_review_sha256": state.ReviewHeadSHA256, "kind": "note", "proposal_id": "", "source_type": "", "ordinal": 0, "decision": "", "reason": "A later note preserves the original arithmetic"}
	accepted(jsonRequest("POST", runPath+"/reviews", "maker", noteBody), 201)
	state = read()
	if state.Approved || state.Approval == nil || state.Approval.ID != approval.ID {
		t.Fatal("new head did not invalidate current approval")
	}
	if accepted(jsonRequest("POST", runPath+"/approvals", "checker", approvalBody), 200).ID != approval.ID {
		t.Fatal("historical approval retry failed")
	}
	if accepted(jsonRequest("POST", runPath+"/reviews", "maker", propBody), 200).ID != proposal.ID {
		t.Fatal("historical proposal retry failed")
	}
	if accepted(jsonRequest("POST", runPath+"/reviews", "checker", dispositionBody), 200).ID != disposition.ID {
		t.Fatal("historical disposition retry failed")
	}
	stale := reviewBody("stale-command", "", "proposal", "", "", "stale")
	expect(jsonRequest("POST", runPath+"/reviews", "maker", stale), 409)
	conflict := map[string]any{}
	for k, v := range propBody {
		conflict[k] = v
	}
	conflict["reason"] = "changed accepted request content"
	expect(jsonRequest("POST", runPath+"/reviews", "maker", conflict), 409)
	replacement := accepted(jsonRequest("POST", runPath+"/reviews", "maker", reviewBody("replacement", state.ReviewHeadSHA256, "proposal", "", "", "New explicit proposal version")), 201)
	state = read()
	expect(jsonRequest("POST", runPath+"/approvals", "checker", approveBody("missing-new-disposition", state.ReviewHeadSHA256)), 409)
	expect(jsonRequest("POST", runPath+"/reviews", "checker", reviewBody("wrong-old-proposal", state.ReviewHeadSHA256, "disposition", proposal.ID, "reviewed", "Cannot disposition a replaced proposal")), 409)
	accepted(jsonRequest("POST", runPath+"/reviews", "checker", reviewBody("new-disposition", state.ReviewHeadSHA256, "disposition", replacement.ID, "explained", "An explanation does not remove variance")), 201)
	state = read()
	accepted(jsonRequest("POST", runPath+"/approvals", "checker", approveBody("approval-two", state.ReviewHeadSHA256)), 201)
	state = read()
	if !state.Approved || state.UnresolvedCount != 0 || state.Summary.VariancePaise != "6000" {
		t.Fatal("explained difference was hidden or approval failed")
	}
	// A proposal author cannot approve it even when they did not import/create the run.
	checkerProposal := accepted(jsonRequest("POST", runPath+"/reviews", "checker", reviewBody("checker-proposal", state.ReviewHeadSHA256, "proposal", "", "", "Reviewer authored replacement")), 201)
	state = read()
	accepted(jsonRequest("POST", runPath+"/reviews", "maker", reviewBody("maker-disposition", state.ReviewHeadSHA256, "disposition", checkerProposal.ID, "reviewed", "Other named principal disposition")), 201)
	state = read()
	expect(jsonRequest("POST", runPath+"/approvals", "checker", approveBody("proposal-self-denied", state.ReviewHeadSHA256)), 403)
	accepted(jsonRequest("POST", runPath+"/approvals", "other", approveBody("approval-three", state.ReviewHeadSHA256)), 201)
	state = read()
	if !state.Approved || state.Approval.PrincipalID != "other" {
		t.Fatal("independent proposal author separation")
	}
	currentRun, _ := finance.EncodeRun(state.Run)
	if !bytes.Equal(originalRun, currentRun) {
		t.Fatal("review changed immutable run arithmetic")
	}
	faultCounts(t, f, 13, 0, 13)
	machineBody := map[string]string{}
	for k, v := range runBody {
		machineBody[k] = v
	}
	machineBody["request_id"] = "machine-run"
	machineRun := accepted(jsonRequest("POST", "/api/finance/runs", "machine", machineBody), 201)
	expect(request("GET", "/api/finance/runs/"+machineRun.ID, "machine", "", nil), 403)
	expect(jsonRequest("POST", runPath+"/approvals", "machine", approveBody("machine-approval", state.ReviewHeadSHA256)), 403)
	w := request("GET", "/api/export", "auditor", "", nil)
	expect(w, 200)
	var bundle publication.Bundle
	if json.Unmarshal(w.Body.Bytes(), &bundle) != nil || len(bundle.Events) != 14 {
		t.Fatal("final retained export count")
	}
	if e = publication.VerifyBundle(bundle, f.Tenant, f.Policy.Keyring, 15); e != nil {
		t.Fatal("offline bundle verify", e)
	}
	if e = httpapi.UpdatePolicyFile(f.Ctx, policyPath, func(p *httpapi.AuthFile) error { p.Credentials[0].Revoked = true; return nil }); e != nil {
		t.Fatal(e)
	}
	expect(jsonRequest("POST", "/api/finance/runs", "maker", runBody), 401)
	f.Provider.MaxAge = 1
	expect(jsonRequest("POST", runPath+"/approvals", "other", approveBody("approval-three", state.ReviewHeadSHA256)), 409)
	faultCounts(t, f, 14, 0, 14)
	t.Log("Real scoped HTTP import->run->immutable proposal/disposition/independent approval->note invalidation/retry/replacement->actual signer/local publisher->retained export/offline verification; unresolved differences visible, synthetic custody only")
}
