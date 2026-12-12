package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

// This test uses real restricted PostgreSQL stores and HTTP handlers. Its retained
// transport is the existing synthetic fixture, not independent production custody.
func TestAccessPolicyRealPostgres(t *testing.T) {
	f := newRecoveryFixture(t)
	dir := filepath.Join(f.Root, "access-policy")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "auth.json")
	type account struct {
		id, kind                      string
		roles, scopes                 []string
		read, export, append, browser bool
	}
	accounts := []account{
		{id: "preparer", kind: "human", roles: []string{"preparer"}, read: true, browser: true},
		{id: "reviewer", kind: "human", roles: []string{"reviewer"}, read: true, export: true, browser: true},
		{id: "auditor", kind: "human", roles: []string{"auditor"}, read: true, export: true, browser: true},
		{id: "combined", kind: "human", roles: []string{"preparer", "reviewer", "auditor"}, read: true, export: true, browser: true},
		{id: "machine-append", kind: "machine", scopes: []string{"events:append"}, append: true},
		{id: "machine-import-run", kind: "machine", scopes: []string{"finance:import", "finance:run"}},
		{id: "legacy", read: true, export: true, append: true, browser: true},
	}
	credentials := make([]httpapi.Credential, 0, len(accounts)+1)
	for _, a := range accounts {
		c := httpapi.Credential{TenantID: f.Tenant, PrincipalID: a.id, Kind: a.kind, Roles: a.roles, Scopes: a.scopes, TokenHash: httpapi.TokenHash("synthetic-access-" + a.id)}
		if a.id == "legacy" {
			c.PrincipalID = ""
			c.Role = "writer"
		}
		credentials = append(credentials, c)
	}
	credentials = append(credentials, httpapi.Credential{TenantID: "foreign-tenant", PrincipalID: "foreign", Kind: "human", Roles: []string{"auditor"}, TokenHash: httpapi.TokenHash("synthetic-access-foreign")})
	if err := httpapi.UpdatePolicyFile(f.Ctx, path, func(p *httpapi.AuthFile) error { p.Credentials = credentials; return nil }); err != nil {
		t.Fatal(err)
	}
	servers := make([]*httpapi.Server, 2)
	for i := range servers {
		var err error
		servers[i], err = httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, PolicySource: httpapi.FilePolicy{Path: path}, Origin: "http://localhost", Static: http.NotFoundHandler()})
		if err != nil {
			t.Fatal(err)
		}
	}
	serial := 0
	request := func(server *httpapi.Server, method, target, body, token string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		serial++
		r := httptest.NewRequest(method, "http://localhost"+target, strings.NewReader(body))
		r.RemoteAddr = fmt.Sprintf("127.0.0.%d:12345", serial%250+1)
		r.Header.Set("Origin", "http://localhost")
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		return w
	}
	expect := func(t *testing.T, w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("status=%d want=%d body=%s", w.Code, status, w.Body.String())
		}
	}
	type browserSession struct {
		cookie *http.Cookie
		csrf   string
	}
	login := func(t *testing.T, server *httpapi.Server, id string) browserSession {
		t.Helper()
		w := request(server, "POST", "/api/session", fmt.Sprintf(`{"token":%q}`, "synthetic-access-"+id), "", nil, "")
		expect(t, w, 200)
		if strings.Contains(w.Body.String(), "token_hash") || strings.Contains(w.Body.String(), "synthetic-access-") {
			t.Fatal("session exposed credential material")
		}
		var identity struct {
			PrincipalID, Kind string
			CSRF              string `json:"csrf_token"`
			Roles, Scopes     []string
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &identity); err != nil {
			t.Fatal(err)
		}
		if id != "legacy" {
			var principal string
			json.Unmarshal(fields["principal_id"], &principal)
			if principal != id || identity.Kind != "human" || len(identity.Roles) == 0 || len(identity.Scopes) == 0 {
				t.Fatal("session omitted named effective identity")
			}
		}
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || identity.CSRF == "" || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
			t.Fatal("session protection missing")
		}
		return browserSession{cookies[0], identity.CSRF}
	}
	sessions := map[string][2]browserSession{}
	for _, a := range accounts {
		token := "synthetic-access-" + a.id
		t.Run("matrix/"+a.id, func(t *testing.T) {
			for _, route := range []string{"/api/events", "/api/status", "/api/verify"} {
				status := 403
				if a.read {
					status = 200
				}
				expect(t, request(servers[0], "GET", route, "", token, nil, ""), status)
			}
			status := 403
			if a.export {
				status = 200
			}
			expect(t, request(servers[0], "GET", "/api/export", "", token, nil, ""), status)
			status = 403
			if a.read {
				status = 200
			}
			expect(t, request(servers[0], "POST", "/api/verify-bundle", `{}`, token, nil, ""), status)
			if a.append {
				expect(t, request(servers[0], "POST", "/api/events", `{"unexpected":true}`, token, nil, ""), 400)
			}
			if !a.append {
				expect(t, request(servers[0], "POST", "/api/events", `{"id":"denied","actor":"a","action":"a","resource":"r","data":{}}`, token, nil, ""), 403)
			}
			if !a.browser {
				expect(t, request(servers[0], "POST", "/api/session", fmt.Sprintf(`{"token":%q}`, token), "", nil, ""), 403)
				expect(t, request(servers[0], "GET", "/api/session", "", token, nil, ""), 403)
				expect(t, request(servers[0], "DELETE", "/api/session", "", token, nil, ""), 403)
			} else {
				pair := [2]browserSession{login(t, servers[0], a.id), login(t, servers[1], a.id)}
				sessions[a.id] = pair
				for i, s := range pair {
					expect(t, request(servers[i], "GET", "/api/session", "", "", s.cookie, ""), 200)
				}
			}
		})
	}
	if count, _, _ := f.Counts(t); count != 0 {
		t.Fatal("denied matrix appended events")
	}
	// Both claimed authority fields must fail strict decoding before any commit.
	for _, field := range []string{"tenant_id", "principal_id", "scopes"} {
		body := fmt.Sprintf(`{"id":"injected","actor":"a","action":"a","resource":"r","data":{},%q:"foreign"}`, field)
		expect(t, request(servers[0], "POST", "/api/events", body, "synthetic-access-machine-append", nil, ""), 400)
	}
	if err := httpapi.UpdatePolicyFile(f.Ctx, path, func(p *httpapi.AuthFile) error { p.Credentials[0].Scopes = []string{"unknown:scope"}; return nil }); err == nil {
		t.Fatal("unknown policy scope accepted")
	}
	// Future finance authorization uses the actual shared boundary, without adding
	// an endpoint or claiming the later finance workflow is implemented.
	for _, test := range []struct {
		id, scope string
		allow     bool
	}{{"legacy", "events:read", false}, {"preparer", "finance:approve", false}, {"reviewer", "finance:approve", true}, {"machine-import-run", "finance:import", true}, {"machine-import-run", "finance:approve", false}, {"reviewer", "unknown:scope", false}} {
		r := httptest.NewRequest("POST", "http://localhost/future-finance", nil)
		r.Header.Set("Authorization", "Bearer synthetic-access-"+test.id)
		w := httptest.NewRecorder()
		who, ok := servers[0].AuthorizeNamed(w, r, test.scope, true)
		if ok != test.allow {
			t.Fatalf("named boundary %s/%s=%v", test.id, test.scope, ok)
		}
		if ok && (who.TenantID != f.Tenant || who.PrincipalID != test.id) {
			t.Fatal("named boundary lost policy binding")
		}
		if !ok && w.Code != 403 {
			t.Fatalf("named denial %d", w.Code)
		}
	}
	body := `{"id":"only-accepted","actor":"source-assertion","action":"access.append","resource":"synthetic","data":{}}`
	expect(t, request(servers[0], "POST", "/api/events", body, "synthetic-access-machine-append", nil, ""), 201)
	if count, _, _ := f.Counts(t); count != 1 {
		t.Fatal("expected one accepted event")
	}
	foreign := request(servers[0], "GET", "/api/events?tenant_id="+f.Tenant, "", "synthetic-access-foreign", nil, "")
	expect(t, foreign, 200)
	if strings.Contains(foreign.Body.String(), "only-accepted") || strings.Contains(foreign.Body.String(), "source-assertion") {
		t.Fatal("foreign principal read another tenant")
	}
	// Roles change current cookie authorization on both independent instances.
	if err := httpapi.UpdatePolicyFile(f.Ctx, path, func(p *httpapi.AuthFile) error {
		for i := range p.Credentials {
			if p.Credentials[i].PrincipalID == "reviewer" {
				p.Credentials[i].Roles = []string{"preparer"}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i, s := range sessions["reviewer"] {
		expect(t, request(servers[i], "GET", "/api/export", "", "synthetic-access-reviewer", nil, ""), 403)
		expect(t, request(servers[i], "GET", "/api/export", "", "", s.cookie, ""), 403)
		w := request(servers[i], "GET", "/api/session", "", "", s.cookie, "")
		expect(t, w, 200)
		if strings.Contains(w.Body.String(), "finance:approve") || !strings.Contains(w.Body.String(), "finance:import") {
			t.Fatal("stale cookie roles")
		}
	}
	// Removing append scope must deny even an otherwise idempotent retry.
	if err := httpapi.UpdatePolicyFile(f.Ctx, path, func(p *httpapi.AuthFile) error {
		for i := range p.Credentials {
			if p.Credentials[i].PrincipalID == "machine-append" {
				p.Credentials[i].Scopes = []string{"finance:import"}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, server := range servers {
		expect(t, request(server, "POST", "/api/events", body, "synthetic-access-machine-append", nil, ""), 403)
	}
	// Revoke before replay: authorization must run before idempotent append reuse.
	if err := httpapi.UpdatePolicyFile(f.Ctx, path, func(p *httpapi.AuthFile) error {
		for i := range p.Credentials {
			if p.Credentials[i].PrincipalID == "machine-append" || p.Credentials[i].PrincipalID == "auditor" {
				p.Credentials[i].Revoked = true
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i, s := range sessions["auditor"] {
		expect(t, request(servers[i], "GET", "/api/events", "", "synthetic-access-auditor", nil, ""), 401)
		expect(t, request(servers[i], "GET", "/api/session", "", "", s.cookie, ""), 401)
		expect(t, request(servers[i], "POST", "/api/events", body, "synthetic-access-machine-append", nil, ""), 401)
	}
	if err := httpapi.UpdatePolicyFile(f.Ctx, path, func(p *httpapi.AuthFile) error {
		for i := range p.Credentials {
			if p.Credentials[i].PrincipalID == "combined" {
				p.Credentials[i].TokenHash = httpapi.TokenHash("synthetic-rotated-combined")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i, s := range sessions["combined"] {
		expect(t, request(servers[i], "GET", "/api/session", "", "", s.cookie, ""), 401)
		expect(t, request(servers[i], "GET", "/api/events", "", "synthetic-access-combined", nil, ""), 401)
		expect(t, request(servers[i], "GET", "/api/events", "", "synthetic-rotated-combined", nil, ""), 200)
	}
	// Missing and malformed policy fail closed for known bearers and live cookies.
	healthy, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, missing := range []bool{false, true} {
		if missing {
			err = os.Remove(path)
		} else {
			err = os.WriteFile(path, []byte(`{"credentials":[]}{}`), 0600)
		}
		if err != nil {
			t.Fatal(err)
		}
		for i, s := range sessions["preparer"] {
			expect(t, request(servers[i], "GET", "/api/events", "", "synthetic-access-preparer", nil, ""), 503)
			expect(t, request(servers[i], "GET", "/api/session", "", "", s.cookie, ""), 503)
		}
		if err = os.WriteFile(path, healthy, 0600); err != nil {
			t.Fatal(err)
		}
		for i, s := range sessions["preparer"] {
			expect(t, request(servers[i], "GET", "/api/events", "", "synthetic-access-preparer", nil, ""), 200)
			expect(t, request(servers[i], "GET", "/api/session", "", "", s.cookie, ""), 200)
		}
	}
	// Cookie mutations require their minted CSRF; logout invalidates replay.
	for i, s := range sessions["preparer"] {
		expect(t, request(servers[i], "DELETE", "/api/session", "", "", s.cookie, ""), 403)
		expect(t, request(servers[i], "POST", "/api/events", body, "", s.cookie, s.csrf), 403)
		expect(t, request(servers[i], "DELETE", "/api/session", "", "", s.cookie, s.csrf), 204)
		expect(t, request(servers[i], "GET", "/api/session", "", "", s.cookie, ""), 401)
	}
	if count, _, _ := f.Counts(t); count != 1 {
		t.Fatal("denial/retry changed accepted event count")
	}
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(current, healthy) {
		t.Fatal("policy restore did not preserve authority")
	}
}
