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

// Real restricted PostgreSQL plus HTTP handlers and the existing synthetic
// signer/local retained-custody fixture. This does not prove independent custody.
func TestImportHTTPPostgresAcceptancePublication(t *testing.T) {
	f := newRecoveryFixture(t)
	credentials := []httpapi.Credential{
		{TenantID: f.Tenant, PrincipalID: "alice", Kind: "human", Roles: []string{"preparer"}, TokenHash: httpapi.TokenHash("synthetic-import-alice")},
		{TenantID: f.Tenant, PrincipalID: "bob", Kind: "human", Roles: []string{"preparer"}, TokenHash: httpapi.TokenHash("synthetic-import-bob")},
		{TenantID: f.Tenant, PrincipalID: "reviewer", Kind: "human", Roles: []string{"reviewer"}, TokenHash: httpapi.TokenHash("synthetic-import-reviewer")},
		{TenantID: f.Tenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-import-legacy")},
	}
	policyDir := filepath.Join(f.Root, "import-policy")
	if err := os.Mkdir(policyDir, 0700); err != nil {
		t.Fatal(err)
	}
	policyPath := filepath.Join(policyDir, "auth.json")
	if err := httpapi.UpdatePolicyFile(f.Ctx, policyPath, func(p *httpapi.AuthFile) error { p.Credentials = credentials; return nil }); err != nil {
		t.Fatal(err)
	}
	server, err := httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, PolicySource: httpapi.FilePolicy{Path: policyPath}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, target, token, ct string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost"+target, bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer synthetic-import-"+token)
		r.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("HTTP status=%d want=%d body=%s", w.Code, status, w.Body.String())
		}
	}
	type stageResponse struct {
		ID             string                `json:"id"`
		ManifestSHA256 string                `json:"manifest_sha256"`
		OriginalSHA256 string                `json:"original_sha256"`
		Preview        finance.ImportPreview `json:"preview"`
		Replay         bool                  `json:"replay"`
	}
	upload := func(id, kind, raw, principal string, status int) stageResponse {
		t.Helper()
		var b bytes.Buffer
		m := multipart.NewWriter(&b)
		file, e := m.CreateFormFile("file", "untrusted.csv")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = file.Write([]byte(raw)); e != nil {
			t.Fatal(e)
		}
		if e = m.WriteField("source_type", kind); e != nil {
			t.Fatal(e)
		}
		if e = m.WriteField("request_id", id); e != nil {
			t.Fatal(e)
		}
		if e = m.Close(); e != nil {
			t.Fatal(e)
		}
		w := request("POST", "/api/finance/imports?tenant_id=forged-tenant", principal, m.FormDataContentType(), b.Bytes())
		expect(w, status)
		var out stageResponse
		if status == 201 || status == 200 {
			if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.ID == "" {
				t.Fatal("stage response shape")
			}
			if strings.Contains(w.Body.String(), `"original"`) {
				t.Fatal("stage disclosed original bytes")
			}
		}
		return out
	}
	finalize := func(st stageResponse, requestID, principal string) *httptest.ResponseRecorder {
		b, e := json.Marshal(map[string]string{"request_id": requestID, "expected_manifest_sha256": st.ManifestSHA256})
		if e != nil {
			t.Fatal(e)
		}
		return request("POST", "/api/finance/imports/"+st.ID+"/finalize", principal, "application/json", b)
	}
	raw := "\xef\xbb\xbfinvoice_id,party_id,invoice_date,amount,currency\r\n\"I\",P,2026-01-01,0.10,INR\r\nI2,P,2026-01-01,0.20,INR\r\n"
	upload("denied", "invoice", raw, "reviewer", 403)
	upload("legacy-denied", "invoice", raw, "legacy", 403)
	st := upload("stage-one", "invoice", raw, "alice", 201)
	if !st.Preview.Valid || st.Preview.TotalPaise != "30" || st.OriginalSHA256 != finance.Digest([]byte(raw)) {
		t.Fatal("exact preview differs")
	}
	faultCounts(t, f, 0, 0, 0)
	retry := upload("stage-one", "invoice", raw, "alice", 200)
	if retry.ID != st.ID || !retry.Replay || retry.ManifestSHA256 != st.ManifestSHA256 {
		t.Fatal("upload replay changed draft")
	}
	upload("stage-one", "invoice", raw+"\n", "alice", 409)
	expect(request("GET", "/api/finance/imports/"+st.ID, "bob", "", nil), 404)
	expect(finalize(st, "finalize-bob", "bob"), 404)
	expect(request("GET", "/api/finance/imports/"+st.ID, "reviewer", "", nil), 403)
	expect(request("GET", "/api/finance/imports/"+st.ID, "alice", "", nil), 200)
	wrong := st
	wrong.ManifestSHA256 = strings.Repeat("0", 64)
	expect(finalize(wrong, "wrong-digest", "alice"), 409)
	faultCounts(t, f, 0, 0, 0)
	invalid := upload("invalid", "invoice", "invoice_id,party_id,invoice_date,amount,currency\nI,P,2026-01-01,0,INR\n", "alice", 201)
	if invalid.Preview.Valid || invalid.Preview.ErrorCount == 0 {
		t.Fatal("invalid upload parsed valid")
	}
	invalid.ManifestSHA256 = strings.Repeat("a", 64)
	expect(finalize(invalid, "invalid-finalize", "alice"), 422)
	faultCounts(t, f, 0, 0, 0)
	w := finalize(st, "finalize-one", "alice")
	expect(w, 201)
	var accepted struct {
		ID                string       `json:"id"`
		Event             ledger.Event `json:"event"`
		Replay            bool         `json:"replay"`
		Status            string       `json:"status"`
		PublicationStatus string       `json:"publication_status"`
	}
	if json.Unmarshal(w.Body.Bytes(), &accepted) != nil || accepted.ID != st.ID || accepted.Replay || accepted.Status != "committed" || accepted.PublicationStatus != "not_checked" || accepted.Event.TenantID != f.Tenant || accepted.Event.Actor != "alice" || accepted.Event.Resource != st.ID || accepted.Event.Sequence != 1 {
		t.Fatal("accepted identity/status/event binding differs")
	}
	faultCounts(t, f, 1, 1, 0)
	for _, id := range []string{"finalize-one", "finalize-alias"} {
		w = finalize(st, id, "alice")
		expect(w, 200)
		var replay struct {
			ID     string       `json:"id"`
			Event  ledger.Event `json:"event"`
			Replay bool         `json:"replay"`
		}
		if json.Unmarshal(w.Body.Bytes(), &replay) != nil || !replay.Replay || replay.ID != accepted.ID || !reflect.DeepEqual(replay.Event, accepted.Event) {
			t.Fatal("finalize replay changed receipt")
		}
	}
	alias := upload("same-bytes-new-stage", "invoice", raw, "bob", 201)
	w = finalize(alias, "source-alias", "bob")
	expect(w, 200)
	var aliasResult struct {
		ID     string `json:"id"`
		Replay bool   `json:"replay"`
	}
	if json.Unmarshal(w.Body.Bytes(), &aliasResult) != nil || !aliasResult.Replay || aliasResult.ID != accepted.ID {
		t.Fatal("same source bytes created new accepted history")
	}
	faultCounts(t, f, 1, 1, 0)
	w = request("GET", "/api/finance/datasets/"+st.ID, "reviewer", "", nil)
	expect(w, 200)
	var dataset struct {
		Manifest       json.RawMessage `json:"manifest"`
		ManifestSHA256 string          `json:"manifest_sha256"`
	}
	if json.Unmarshal(w.Body.Bytes(), &dataset) != nil || dataset.ManifestSHA256 != st.ManifestSHA256 || strings.Contains(w.Body.String(), `"original"`) {
		t.Fatal("canonical dataset response differs or disclosed original")
	}
	doc, e := finance.Decode(dataset.Manifest)
	if e != nil || doc.Source == nil || doc.Source.PrincipalID != "alice" || doc.Source.TenantID != f.Tenant || doc.Source.OriginalSHA256 != finance.Digest([]byte(raw)) || len(doc.Source.Rows) != 2 {
		t.Fatal("canonical source/provenance differs", e)
	}
	stored, e := f.Reader.FinanceRecord(f.Ctx, f.Tenant, "source", st.ID)
	if e != nil || !bytes.Equal(stored.Original, []byte(raw)) || !bytes.Equal(stored.Manifest, dataset.Manifest) {
		t.Fatal("stored original bytes differ", e)
	}
	// The actual existing signer and publisher consume the accepted source event.
	f.Sign(t, true)
	published, e := f.Worker(strings.Repeat("d", 64)).RunOnce(f.Ctx)
	if e != nil || published.State.Checkpoint.RecordCount != 1 {
		t.Fatal("import event publication", e)
	}
	faultCounts(t, f, 1, 0, 1)
	w = request("GET", "/api/export", "reviewer", "", nil)
	expect(w, 200)
	var bundle publication.Bundle
	if json.Unmarshal(w.Body.Bytes(), &bundle) != nil || len(bundle.Events) != 1 || !reflect.DeepEqual(bundle.Events[0], accepted.Event) {
		t.Fatal("retained export event differs")
	}
	if e = publication.VerifyBundle(bundle, f.Tenant, f.Policy.Keyring, 2); e != nil {
		t.Fatal("offline import commitment verification", e)
	}
	if err = httpapi.UpdatePolicyFile(f.Ctx, policyPath, func(p *httpapi.AuthFile) error { p.Credentials[0].Revoked = true; return nil }); err != nil {
		t.Fatal(err)
	}
	expect(finalize(st, "finalize-one", "alice"), 401)
	// A known-source retry still requires current retained trust.
	f.Provider.MaxAge = 1
	expect(finalize(alias, "source-alias", "bob"), 409)
	faultCounts(t, f, 1, 0, 1)
	t.Log("Real HTTP handler multipart -> restricted PostgreSQL stage/preview/finalize -> canonical source -> actual synthetic signer/local publisher -> retained export/offline verifier; independent custody and browser import UI unclaimed")
}
