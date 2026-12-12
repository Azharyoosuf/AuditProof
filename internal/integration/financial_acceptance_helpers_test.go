package integration_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

type fin45HTTP struct {
	t           *testing.T
	f           *recoveryFixture
	api         *httpapi.Server
	policy      string
	credentials []httpapi.Credential
	providers   publication.Providers
}

func fin45Server(t *testing.T, f *recoveryFixture) *fin45HTTP {
	t.Helper()
	dir := filepath.Join(f.Root, "acceptance-policy")
	if e := os.Mkdir(dir, 0700); e != nil {
		t.Fatal(e)
	}
	h := &fin45HTTP{t: t, f: f, policy: filepath.Join(dir, "policy.json")}
	for _, a := range []struct {
		id, kind      string
		roles, scopes []string
	}{{"maker", httpapi.KindHuman, []string{"preparer", "reviewer"}, nil}, {"preparer", httpapi.KindHuman, []string{"preparer"}, nil}, {"checker", httpapi.KindHuman, []string{"reviewer"}, nil}, {"auditor", httpapi.KindHuman, []string{"auditor"}, nil}, {"machine", httpapi.KindMachine, nil, []string{httpapi.ScopeFinanceImport, httpapi.ScopeFinanceRun}}} {
		h.credentials = append(h.credentials, httpapi.Credential{TenantID: f.Tenant, PrincipalID: a.id, Kind: a.kind, Roles: a.roles, Scopes: a.scopes, TokenHash: httpapi.TokenHash("fin45-" + a.id)})
	}
	h.credentials = append(h.credentials, httpapi.Credential{TenantID: f.Tenant, Role: "writer", TokenHash: httpapi.TokenHash("fin45-legacy")}, httpapi.Credential{TenantID: "foreign-fin45", PrincipalID: "foreign", Kind: httpapi.KindHuman, Roles: []string{"preparer", "reviewer"}, TokenHash: httpapi.TokenHash("fin45-foreign")})
	h.save()
	foreign := fin45ForeignProvider(t, f, "foreign-fin45")
	h.providers = publication.Providers{f.Tenant: f.Provider, "foreign-fin45": foreign}
	var e error
	h.api, e = httpapi.New(httpapiConfigForFin45(h))
	if e != nil {
		t.Fatal(e)
	}
	return h
}
func (h *fin45HTTP) save() {
	h.t.Helper()
	if e := httpapi.UpdatePolicyFile(h.f.Ctx, h.policy, func(p *httpapi.AuthFile) error {
		p.Credentials = append([]httpapi.Credential(nil), h.credentials...)
		return nil
	}); e != nil {
		h.t.Fatal(e)
	}
}
func (h *fin45HTTP) request(method, path, actor, contentType string, body []byte) *httptest.ResponseRecorder {
	h.t.Helper()
	r := httptest.NewRequest(method, "http://localhost"+path, bytes.NewReader(body))
	if actor != "" {
		r.Header.Set("Authorization", "Bearer fin45-"+actor)
	}
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	h.api.ServeHTTP(w, r)
	return w
}
func (h *fin45HTTP) json(method, path, actor string, body any) *httptest.ResponseRecorder {
	h.t.Helper()
	b, e := json.Marshal(body)
	if e != nil {
		h.t.Fatal(e)
	}
	return h.request(method, path, actor, "application/json", b)
}
func (h *fin45HTTP) expect(w *httptest.ResponseRecorder, code int) {
	h.t.Helper()
	if code >= 400 {
		for _, secret := range []string{"I001", "100030", "invoice_id,party_id,invoice_date"} {
			if bytes.Contains(w.Body.Bytes(), []byte(secret)) {
				h.t.Fatal("denied financial response leaked literal customer data")
			}
		}
	}
	if w.Code != code {
		h.t.Fatalf("status %d want %d body %s", w.Code, code, w.Body.String())
	}
}
func (h *fin45HTTP) accepted(w *httptest.ResponseRecorder, code int) ledger.FinanceResult {
	h.t.Helper()
	h.expect(w, code)
	var v struct {
		ID     string       `json:"id"`
		Event  ledger.Event `json:"event"`
		Replay bool         `json:"replay"`
	}
	if json.Unmarshal(w.Body.Bytes(), &v) != nil || v.ID == "" || v.Replay != (code == 200) {
		h.t.Fatal("accepted response identity/replay")
	}
	if code == 201 {
		h.f.Sign(h.t, true)
		p, e := h.f.Worker("ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff").RunOnce(h.f.Ctx)
		if e != nil || p.State.Checkpoint.RecordCount != v.Event.Sequence {
			h.t.Fatal("in-process synthetic signature/worker publication", e)
		}
	}
	return ledger.FinanceResult{ID: v.ID, Event: v.Event, Replay: v.Replay}
}
func fin45Multipart(t *testing.T, kind, request string, raw []byte) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	part, e := m.CreateFormFile("file", kind+".csv")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = part.Write(raw); e != nil {
		t.Fatal(e)
	}
	for k, v := range map[string]string{"source_type": kind, "request_id": request} {
		if e = m.WriteField(k, v); e != nil {
			t.Fatal(e)
		}
	}
	if e = m.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes(), m.FormDataContentType()
}

type fin45Stage struct {
	ID             string `json:"id"`
	ManifestSHA256 string `json:"manifest_sha256"`
}

func (h *fin45HTTP) upload(kind, request string, raw []byte) (ledger.FinanceResult, fin45Stage, []byte, string) {
	h.t.Helper()
	body, ct := fin45Multipart(h.t, kind, request, raw)
	w := h.request("POST", "/api/finance/imports", "maker", ct, body)
	h.expect(w, 201)
	var st fin45Stage
	if json.Unmarshal(w.Body.Bytes(), &st) != nil || st.ID == "" {
		h.t.Fatal("stage")
	}
	final := h.accepted(h.json("POST", "/api/finance/imports/"+st.ID+"/finalize", "maker", map[string]string{"request_id": request + "-final", "expected_manifest_sha256": st.ManifestSHA256}), 201)
	return final, st, body, ct
}
func (h *fin45HTTP) state(id string) ledger.RunState {
	h.t.Helper()
	w := h.request("GET", "/api/finance/runs/"+id, "auditor", "", nil)
	h.expect(w, 200)
	var s ledger.RunState
	if json.Unmarshal(w.Body.Bytes(), &s) != nil {
		h.t.Fatal("run state")
	}
	return s
}
func fin45Review(request, head, kind, proposal, typ string, ordinal int, decision string) map[string]any {
	return map[string]any{"request_id": request, "expected_review_sha256": head, "kind": kind, "proposal_id": proposal, "source_type": typ, "ordinal": ordinal, "decision": decision, "reason": "Acceptance evidence; amounts remain unchanged"}
}
func fin45ForeignProvider(t *testing.T, f *recoveryFixture, tenant string) *publication.Provider {
	t.Helper()
	ring := f.Policy.Keyring
	ring.Domain = ledger.Domain(tenant)
	ring.TenantID = tenant
	now := proof.NormalizeTimestampUTC(time.Now())
	policy := truststate.Policy{Keyring: ring, Now: now, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	receipt, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: ring.Domain, TenantID: tenant, KeyID: ring.Keys[0].ID}, f.Private)
	if e != nil {
		t.Fatal(e)
	}
	receiptSHA, e := receipts.Digest(receipt)
	if e != nil {
		t.Fatal(e)
	}
	cp, e := proof.SignCheckpoint(proof.Checkpoint{Domain: ring.Domain, TenantID: tenant, Sequence: 1, MerkleRoot: proof.CalculateMerkleRoot(nil), IssuedAt: now, KeyID: ring.Keys[0].ID}, f.Private)
	if e != nil {
		t.Fatal(e)
	}
	state, e := truststate.Bootstrap(receipt, cp, nil, policy, receiptSHA)
	if e != nil {
		t.Fatal(e)
	}
	journal := publication.LocalJournal{Dir: filepath.Join(f.Root, "foreign-accepted"), TenantID: tenant, GenesisStateSHA256: integrationStateSHA(t, state)}
	custody := &recoveryCustody{Config: f.Custody.Config, Dir: filepath.Join(f.Root, "foreign-custody")}
	custody.Config.TenantID = tenant
	if _, e = publication.Bootstrap(f.Ctx, journal, custody, state, receipt, policy, journal.GenesisStateSHA256, receiptSHA, f.Until); e != nil {
		t.Fatal(e)
	}
	return &publication.Provider{Journal: journal, Custody: custody, Keyring: ring, MinimumRetention: f.Until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
}

func httpapiConfigForFin45(h *fin45HTTP) httpapi.Config {
	return httpapi.Config{Store: h.f.App, Retained: h.providers, PolicySource: httpapi.FilePolicy{Path: h.policy}, Origin: "http://localhost", Static: http.NotFoundHandler()}
}
