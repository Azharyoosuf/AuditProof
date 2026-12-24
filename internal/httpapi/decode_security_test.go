package httpapi

import (
	"encoding/json"
	"reflect"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/evidence"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

func TestDecodeSecurityEvents(t *testing.T) {
	for name, body := range map[string]string{
		"duplicate actor":    strings.Replace(retainedHTTPEvent, `"actor":`, `"actor":"first","actor":`, 1),
		"duplicate action":   strings.Replace(retainedHTTPEvent, `"action":`, `"action":"first","action":`, 1),
		"duplicate data":     strings.Replace(retainedHTTPEvent, `"data":`, `"data":{"first":true},"data":`, 1),
		"invalid UTF8 actor": strings.Replace(retainedHTTPEvent, `"operator-assertion"`, `"`+string([]byte{255})+`"`, 1),
		"duplicate id":       strings.Replace(retainedHTTPEvent, `"actor":`, `"id":"first","actor":`, 1),
		"alias":              strings.Replace(retainedHTTPEvent, `"id":`, `"ID":`, 1),
		"data duplicate":     strings.Replace(retainedHTTPEvent, `"x":1`, `"x":0,"\u0078":1`, 1),
		"invalid UTF8":       strings.Replace(retainedHTTPEvent, `"x":1`, `"x":"`+string([]byte{255})+`"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			f := retainedHTTPFixtureNew(t, 0, 0)
			got := retainedHTTPRequest(f.server, "POST", "/api/events", body, "synthetic-retained-writer")
			if got.Code != 400 {
				t.Fatalf("status %d; want 400", got.Code)
			}
			if f.store.checked != 0 || f.store.unchecked != 0 {
				t.Fatal("rejected input reached store")
			}
			for _, events := range f.store.events {
				if len(events) != 0 {
					t.Fatal("rejected input appended")
				}
			}
		})
	}
}

func TestDecodeSecuritySession(t *testing.T) {
	for _, body := range []string{`{"token":"invalid","token":"synthetic-retained-writer"}`, `{"TOKEN":"synthetic-retained-writer"}`} {
		f := retainedHTTPFixtureNew(t, 0, 0)
		got := retainedHTTPRequest(f.server, "POST", "/api/session", body, "")
		if got.Code != 400 || len(got.Result().Cookies()) != 0 || len(f.server.auth.sessions) != 0 {
			t.Fatalf("ambiguous login status %d cookies %d", got.Code, len(got.Result().Cookies()))
		}
	}
}

func TestDecodeSecurityBundle(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 2, 1)
	exported := retainedHTTPRequest(f.server, "GET", "/api/export", "", "synthetic-retained-reader")
	if exported.Code != 200 {
		t.Fatal(exported.Code)
	}
	body := strings.Replace(exported.Body.String(), `"actor":`, `"actor":"first","actor":`, 1)
	got := retainedHTTPRequest(f.server, "POST", "/api/verify-bundle", body, "synthetic-retained-reader")
	if got.Code != 400 {
		t.Fatalf("nested duplicate status %d", got.Code)
	}
	var bundle publication.Bundle
	body = strings.Replace(exported.Body.String(), `"head_hash":`, `"HEAD_HASH":`, 1)
	if err := decodeSecurityBody(body, &bundle, 8<<20); err == nil {
		t.Fatal("nested alias accepted")
	}
}

func decodeSecurityBody(body string, dst any, limit int64) error {
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return decode(httptest.NewRecorder(), r, dst, limit)
}

func TestDecodeSecurityParser(t *testing.T) {
	for _, body := range []string{`{} {}`, `{} garbage`, strings.Repeat(`[`, 129) + `0` + strings.Repeat(`]`, 129), `{"data":{"a":[{"x":1,"x":2}]}}`} {
		var dst ledger.Input
		if err := decodeSecurityBody(body, &dst, 65536); err == nil {
			t.Fatalf("accepted invalid input %.50s", body)
		}
	}
	var dst ledger.Input
	if err := decodeSecurityBody(`{}`+strings.Repeat(" ", 100), &dst, 100); err == nil {
		t.Fatal("accepted oversized whitespace")
	}
	raw := `{ "Mixed": 1e+02, "mixed": [ 1.00, { "Z": true } ] }`
	body := ` { "data": ` + raw + `, "resource":"r", "action":"a", "actor":"a", "id":"i" } `
	if err := decodeSecurityBody(body, &dst, 65536); err != nil {
		t.Fatal(err)
	}
	if string(dst.Data) != raw {
		t.Fatalf("raw bytes changed: %s", dst.Data)
	}
	var generic json.RawMessage
	if err := decodeSecurityBody(strings.Repeat(`[`, 129)+`0`+strings.Repeat(`]`, 129), &generic, 65536); err == nil {
		t.Fatal("excess depth accepted")
	}
}

func TestDecodeSecurityValidEventBytes(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 0, 0)
	raw := `{ "Mixed": 1e+02, "mixed": [ 1.00, { "Z": true } ] }`
	body := strings.Replace(retainedHTTPEvent, `{"x":1}`, raw, 1)
	got := retainedHTTPRequest(f.server, "POST", "/api/events", body, "synthetic-retained-writer")
	if got.Code != 201 {
		t.Fatalf("valid event status %d: %s", got.Code, got.Body.String())
	}
	expected, err := ledger.ValidateInput("retained-tenant", ledger.Input{ID: "new-synthetic-event", Actor: "operator-assertion", Action: "synthetic.append", Resource: "synthetic-resource", Data: json.RawMessage(raw)})
	if err != nil {
		t.Fatal(err)
	}
	for _, events := range f.store.events {
		if len(events) != 1 || string(events[0].Data) != string(expected.Data) {
			t.Fatal("stored Data bytes changed")
		}
	}
}

func TestDecodeSecurityLegacyBundleCompatibility(t *testing.T) {
	original := evidence.Bundle{Format: evidence.Format, TenantID: "legacy", Events: []ledger.Event{{TenantID: "legacy", Sequence: 1, ID: "id", Actor: "actor", Action: "action", Resource: "resource", OccurredAt: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC), Data: json.RawMessage(`{"Mixed":1e+02}`), HashChain: "hash"}}, Checkpoint: proof.Checkpoint{Domain: "domain", TenantID: "legacy", Sequence: 1, HeadHash: "hash", MerkleRoot: "root", RecordCount: 1, IssuedAt: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC), KeyID: "key", Signature: "signature"}}
	body, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var got evidence.Bundle
	if err := decodeSecurityBody(string(body), &got, 8<<20); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, got) {
		t.Fatal("legacy bundle changed during decoding")
	}
}
