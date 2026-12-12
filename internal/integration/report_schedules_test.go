package integration_test

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

func TestReportScheduleHTTPPersistenceAndAuthority(t *testing.T) {
	f := newRecoveryFixture(t)
	h := fin45Server(t, f)
	h.credentials = append(h.credentials, httpapi.Credential{TenantID: f.Tenant, PrincipalID: "scheduler", Kind: httpapi.KindMachine, Scopes: []string{httpapi.ScopeFinanceSchedule}, TokenHash: httpapi.TokenHash("fin45-scheduler")})
	h.save()
	var now time.Time
	if err := f.Admin.QueryRow(f.Ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		t.Fatal(err)
	}
	// A future complete week keeps this fixture independent of test duration or
	// whether execution straddles the current week's close.
	period, err := finance.PeriodContaining(finance.PeriodSpec{Kind: "week"}, now.UTC().AddDate(0, 0, 14).Format(time.DateOnly))
	if err != nil {
		t.Fatal(err)
	}
	const collection = "/api/finance/schedules"
	body := map[string]string{"request_id": "schedule-http-week", "kind": "week", "timezone": "UTC", "anchor": "", "first_from": period.From}
	for _, actor := range []string{"preparer", "auditor", "machine", "legacy"} {
		h.expect(h.json("POST", collection, actor, body), 403)
	}
	h.expect(h.json("POST", collection, "", body), 401)
	faultCounts(t, f, 0, 0, 0)

	decodeResult := func(w *httptest.ResponseRecorder, code int) ledger.ScheduleResult {
		t.Helper()
		h.expect(w, code)
		var out ledger.ScheduleResult
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Schedule.ID == "" || out.Replay != (code == 200) {
			t.Fatalf("schedule response identity/replay: %+v %v", out, err)
		}
		return out
	}
	created := decodeResult(h.json("POST", collection, "checker", body), 201)
	if created.Schedule.PrincipalID != "checker" || created.Schedule.TenantID != f.Tenant || created.Schedule.FirstFrom != period.From || created.Schedule.CreatedAt.IsZero() {
		t.Fatalf("server-assigned schedule metadata %+v", created.Schedule)
	}
	faultCounts(t, f, 1, 1, 0)
	replay := decodeResult(h.json("POST", collection, "checker", body), 200)
	if replay.Schedule != created.Schedule {
		t.Fatal("replay changed immutable schedule")
	}
	h.expect(h.json("POST", collection, "maker", body), 409)
	changed := make(map[string]string)
	for k, v := range body {
		changed[k] = v
	}
	changed["first_from"] = period.To
	h.expect(h.json("POST", collection, "checker", changed), 409)
	faultCounts(t, f, 1, 1, 0)
	path := collection + "/" + created.Schedule.ID
	for _, actor := range []string{"maker", "checker", "preparer", "auditor"} {
		w := h.request("GET", collection, actor, "", nil)
		h.expect(w, 200)
		var schedules []ledger.ReportSchedule
		if err := json.Unmarshal(w.Body.Bytes(), &schedules); err != nil || len(schedules) != 1 || schedules[0].ID != created.Schedule.ID {
			t.Fatalf("schedule list for %s: %+v %v", actor, schedules, err)
		}
		h.expect(h.request("GET", path+"/captures", actor, "", nil), 200)
	}
	for _, actor := range []string{"machine", "scheduler", "legacy"} {
		h.expect(h.request("GET", collection, actor, "", nil), 403)
		h.expect(h.request("GET", path+"/captures", actor, "", nil), 403)
	}
	for _, actor := range []string{"preparer", "auditor", "machine", "legacy"} {
		h.expect(h.json("POST", path+"/capture", actor, map[string]int{"limit": 1}), 403)
	}
	for _, actor := range []string{"checker", "scheduler"} {
		w := h.json("POST", path+"/capture", actor, map[string]int{"limit": 10})
		h.expect(w, 200)
		if strings.TrimSpace(w.Body.String()) != "[]" {
			t.Fatalf("preclose tick captured a future period: %s", w.Body.String())
		}
	}
	h.expect(h.request("GET", path+"/captures", "foreign", "", nil), 404)
	h.expect(h.json("POST", path+"/capture", "foreign", map[string]int{"limit": 1}), 404)
	foreignList := h.request("GET", collection, "foreign", "", nil)
	h.expect(foreignList, 200)
	var foreign []ledger.ReportSchedule
	if err := json.Unmarshal(foreignList.Body.Bytes(), &foreign); err != nil || len(foreign) != 0 {
		t.Fatal("foreign tenant saw schedule", err)
	}

	for _, field := range []string{"tenant_id", "principal_id", "id", "created_at", "sequence", "hash", "source_id"} {
		bad := map[string]string{}
		for k, v := range body {
			bad[k] = v
		}
		bad[field] = "forged"
		h.expect(h.json("POST", collection, "checker", bad), 400)
	}
	for _, raw := range []string{
		`{"request_id":"x","kind":"week","kind":"year","timezone":"UTC","anchor":"","first_from":"` + period.From + `"}`,
		`{"request_id":"x","kind":"week","timezone":"UTC","anchor":""}`,
		`{"request_id":1,"kind":"week","timezone":"UTC","anchor":"","first_from":"` + period.From + `"}`,
		`{"request_id":"x","kind":"week","timezone":"UTC","anchor":"","first_from":"` + period.From + `"} {}`,
	} {
		h.expect(h.request("POST", collection, "checker", "application/json", []byte(raw)), 400)
	}
	for _, raw := range []string{`{}`, `{"limit":0}`, `{"limit":11}`, `{"limit":1.5}`, `{"limit":"1"}`, `{"limit":null}`, `{"limit":1,"limit":2}`, `{"limit":1,"tenant_id":"forged"}`} {
		h.expect(h.request("POST", path+"/capture", "checker", "application/json", []byte(raw)), 400)
	}
	for _, target := range []string{collection, path + "/captures"} {
		h.expect(h.request("GET", target+"?tenant_id=forged", "checker", "", nil), 400)
	}
	h.expect(h.json("POST", collection+"?clock=forged", "checker", body), 400)
	h.expect(h.json("POST", path+"/capture?source_id=forged", "checker", map[string]int{"limit": 1}), 400)
	h.expect(h.request("GET", collection+"/bad/captures", "checker", "", nil), 400)
	h.expect(h.json("POST", collection+"/bad/capture", "checker", map[string]int{"limit": 1}), 400)
	backfill := map[string]string{"request_id": "past-close", "kind": "year", "timezone": "UTC", "anchor": "", "first_from": "2000-01-01"}
	h.expect(h.json("POST", collection, "checker", backfill), 400)
	faultCounts(t, f, 1, 1, 0)

	login := h.json("POST", "/api/session", "", map[string]string{"token": "fin45-checker"})
	h.expect(login, 200)
	cookies := login.Result().Cookies()
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &session); err != nil || session.CSRF == "" || len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatal("cookie login/CSRF response", err)
	}
	cookieRequest := func(target string, value any, csrf string) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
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
		h.expect(cookieRequest(collection, body, csrf), 403)
		h.expect(cookieRequest(path+"/capture", map[string]int{"limit": 1}, csrf), 403)
	}
	decodeResult(cookieRequest(collection, body, session.CSRF), 200)
	h.expect(cookieRequest(path+"/capture", map[string]int{"limit": 1}, session.CSRF), 200)

	// Publication work is durable and not duplicated by rejected commands or retries.
	faultCounts(t, f, 1, 1, 0)
	f.Sign(t, true)
	if _, err := f.Worker(strings.Repeat("e", 64)).RunOnce(f.Ctx); err != nil {
		t.Fatal(err)
	}
	faultCounts(t, f, 1, 0, 1)
	machineBody := map[string]string{"request_id": "schedule-machine", "kind": "year", "timezone": "UTC", "anchor": "", "first_from": time.Date(now.Year()+1, time.January, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)}
	machine := decodeResult(h.json("POST", collection, "scheduler", machineBody), 201)
	if machine.Schedule.PrincipalID != "scheduler" {
		t.Fatal("machine actor binding")
	}
	faultCounts(t, f, 2, 1, 1)
	f.Sign(t, true)
	if _, err := f.Worker(strings.Repeat("e", 64)).RunOnce(f.Ctx); err != nil {
		t.Fatal(err)
	}
	faultCounts(t, f, 2, 0, 2)

	// Reload policy without rebuilding the handler; existing cookies lose grants.
	for n := range h.credentials {
		if h.credentials[n].PrincipalID == "checker" {
			h.credentials[n].Roles = []string{"auditor"}
		}
		if h.credentials[n].PrincipalID == "scheduler" {
			h.credentials[n].Revoked = true
		}
	}
	h.save()
	h.expect(h.json("POST", collection, "checker", body), 403)
	h.expect(h.json("POST", path+"/capture", "checker", map[string]int{"limit": 1}), 403)
	h.expect(cookieRequest(collection, body, session.CSRF), 403)
	h.expect(cookieRequest(path+"/capture", map[string]int{"limit": 1}, session.CSRF), 403)
	h.expect(h.json("POST", collection, "scheduler", machineBody), 401)
	h.expect(h.json("POST", path+"/capture", "scheduler", map[string]int{"limit": 1}), 401)
	h.expect(h.request("GET", collection, "checker", "", nil), 200)

	fresh, err := ledger.New(f.Ctx, f.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	cfg := httpapiConfigForFin45(h)
	cfg.Store = fresh
	h.api, err = httpapi.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	w := h.request("GET", collection, "auditor", "", nil)
	h.expect(w, 200)
	var persisted []ledger.ReportSchedule
	if err := json.Unmarshal(w.Body.Bytes(), &persisted); err != nil || len(persisted) != 2 {
		t.Fatalf("fresh-pool schedule persistence: %+v %v", persisted, err)
	}
	ids := map[string]bool{}
	for _, s := range persisted {
		ids[s.ID] = true
	}
	if !ids[created.Schedule.ID] || !ids[machine.Schedule.ID] {
		t.Fatal("fresh pool lost schedule identities")
	}
	w = h.request("GET", path+"/captures", "auditor", "", nil)
	h.expect(w, 200)
	var captures []ledger.ReportCapture
	if err := json.Unmarshal(w.Body.Bytes(), &captures); err != nil || len(captures) != 0 {
		t.Fatal("preclose capture history changed across pools", err)
	}
	foreignEvents, err := fresh.Records(f.Ctx, "foreign-fin45")
	if err != nil || len(foreignEvents) != 0 {
		t.Fatal("cross-tenant probes wrote history", err)
	}
	faultCounts(t, f, 2, 0, 2)
}
