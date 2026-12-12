package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
	"github.com/jackc/pgx/v5"
)

// The separately authorized coordinator owns Docker and archives. This test
// asserts logical recovery of synthetic data, not power-loss durability or WORM.
func TestSystemReportRecovery(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_SYSTEM_RECOVERY_DIR")
	if dir == "" {
		t.Skip("requires separately authorized owned PostgreSQL restart/restore coordinator")
	}
	f := newRecoveryFixture(t)
	ctx, cancel := context.WithTimeout(f.Ctx, 180*time.Second)
	defer cancel()
	f.Ctx = ctx
	mark := func(name string, value any) {
		t.Helper()
		raw, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name), raw, 0600); e != nil {
			t.Fatal(e)
		}
	}
	wait := func(name string) {
		t.Helper()
		deadline := time.Now().Add(45 * time.Second)
		for {
			if _, e := os.Stat(filepath.Join(dir, name)); e == nil {
				return
			}
			if time.Now().After(deadline) || ctx.Err() != nil {
				t.Fatalf("coordinator timeout: %s", name)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	for _, setting := range []string{"fsync", "synchronous_commit", "full_page_writes"} {
		var value string
		if e := f.Admin.QueryRow(ctx, "SHOW "+setting).Scan(&value); e != nil || value != "on" {
			t.Fatalf("durability setting %s", setting)
		}
	}
	schedule := seedReportSchedule(t, f)
	h := fin45Server(t, f)
	publish := func() {
		t.Helper()
		f.Sign(t, true)
		if _, e := f.Worker(strings.Repeat("b", 64)).RunOnce(ctx); e != nil {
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
		if e := json.Unmarshal(w.Body.Bytes(), &stage); e != nil {
			t.Fatal(e)
		}
		h.accepted(h.json("POST", "/api/finance/imports/"+stage.ID+"/finalize", "preparer", map[string]string{"request_id": request + "-final", "expected_manifest_sha256": stage.ManifestSHA256}), 201)
	}
	importCSV("invoice", "recovery-invoice", "invoice_id,party_id,invoice_date,amount,currency\nI1,P,2000-01-01,100.00,INR\n")
	importCSV("payment", "recovery-payment", "payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I1,P,2000-01-02,40.00,INR\n")
	w := h.json("POST", "/api/finance/schedules/"+schedule+"/capture", "checker", map[string]int{"limit": 1})
	h.expect(w, 200)
	var captures []ledger.ReportCapture
	if e := json.Unmarshal(w.Body.Bytes(), &captures); e != nil || len(captures) != 1 {
		t.Fatal("capture fixture", e)
	}
	publish()
	command := map[string]string{"request_id": "recovery-original", "capture_id": captures[0].ID, "expected_previous_sha256": "", "reason": ""}
	report := func(body any, code int) ledger.ReportResult {
		t.Helper()
		w := h.json("POST", "/api/finance/reports", "checker", body)
		h.expect(w, code)
		var r ledger.ReportResult
		if e := json.Unmarshal(w.Body.Bytes(), &r); e != nil || r.Report.ID == "" || r.Replay != (code == 200) {
			t.Fatal("report response", e)
		}
		return r
	}
	first := report(command, 201)
	publish()
	export := func(id string) []byte {
		t.Helper()
		w := h.request("GET", "/api/finance/reports/"+id+"/export", "auditor", "", nil)
		h.expect(w, 200)
		return append([]byte(nil), w.Body.Bytes()...)
	}
	earlyBundle := export(first.Report.ID)
	originalURL, _ := url.Parse(f.AdminURL)
	originalDB := strings.TrimPrefix(originalURL.Path, "/")
	restoreDB := originalDB + "_restore"
	oldDB := originalDB + "_old"
	corruptDB := originalDB + "_corrupt"
	// Registered after fixture cleanup so restored role dependencies disappear first.
	t.Cleanup(func() {
		cctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		u, _ := url.Parse(f.AdminURL)
		u.Path = "/postgres"
		conn, e := pgx.Connect(cctx, u.String())
		if e != nil {
			t.Error("restore cleanup connection")
			return
		}
		defer conn.Close(cctx)
		for _, db := range []string{restoreDB, oldDB, corruptDB} {
			if _, e = conn.Exec(cctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{db}.Sanitize()+" WITH (FORCE)"); e != nil {
				t.Error("restore database cleanup", e)
			}
		}
	})
	mark("early.json", map[string]string{"source_db": originalDB, "restore_db": oldDB})
	wait("early-dumped")
	importCSV("invoice", "recovery-later-invoice", "invoice_id,party_id,invoice_date,amount,currency\nI1,P,2000-01-01,200.00,INR\n")
	second := report(map[string]string{"request_id": "recovery-amendment", "capture_id": captures[0].ID, "expected_previous_sha256": first.ManifestSHA256, "reason": "Late source replacement"}, 201)
	if first.Report.Summary == nil || second.Report.Summary == nil || first.Report.Version != 1 || second.Report.Version != 2 || first.Report.Summary.DuePaise != "10000" || second.Report.Summary.DuePaise != "20000" || second.Report.PreviousID != first.Report.ID {
		t.Fatal("literal report history oracle")
	}
	frozen := f.Sign(t, true)
	before := systemRecoverySnapshot(t, f)
	snapshotBytes, e := json.Marshal(before)
	if e != nil {
		t.Fatal(e)
	}
	pointer, e := publication.EncodeAccepted(faultCurrent(t, f))
	if e != nil {
		t.Fatal(e)
	}
	mark("ready.json", map[string]string{"source_db": originalDB, "restore_db": restoreDB, "corrupt_db": corruptDB, "snapshot_sha256": integrationSHA(snapshotBytes)})
	wait("down")
	downCtx, downCancel := context.WithTimeout(ctx, time.Second)
	req := httptest.NewRequest("GET", "http://localhost/api/finance/reports/"+first.Report.ID, nil).WithContext(downCtx)
	req.Header.Set("Authorization", "Bearer fin45-auditor")
	down := httptest.NewRecorder()
	h.api.ServeHTTP(down, req)
	downCancel()
	if down.Code != 503 {
		t.Fatalf("database outage status %d", down.Code)
	}
	mark("down-checked", true)
	wait("restarted")
	var endpoint struct {
		Port string `json:"port"`
	}
	raw, e := os.ReadFile(filepath.Join(dir, "restarted.json"))
	if e != nil || json.Unmarshal(raw, &endpoint) != nil {
		t.Fatal("restart endpoint")
	}
	port, e := strconv.Atoi(endpoint.Port)
	if e != nil || port < 1 || port > 65535 {
		t.Fatal("invalid restart port")
	}
	reconnect := func(db string) {
		t.Helper()
		for _, target := range []*string{&f.AdminURL, &f.AppURL, &f.ReaderURL, &f.PublisherURL} {
			u, e := url.Parse(*target)
			if e != nil {
				t.Fatal(e)
			}
			u.Host = net.JoinHostPort("127.0.0.1", endpoint.Port)
			u.Path = "/" + db
			*target = u.String()
		}
		f.Reconnect(t)
		h.providers[f.Tenant] = f.Provider
		h.api, e = httpapi.New(httpapiConfigForFin45(h))
		if e != nil {
			t.Fatal(e)
		}
	}
	assertExact := func(label string) {
		t.Helper()
		if !reflect.DeepEqual(before, systemRecoverySnapshot(t, f)) {
			t.Fatal(label + ": whole-table durable snapshot changed")
		}
		r := report(command, 200)
		if r.Report.ID != first.Report.ID || r.ManifestSHA256 != first.ManifestSHA256 || !reflect.DeepEqual(r.Report, first.Report) {
			t.Fatal(label + ": original replay changed after amendment")
		}
		if !reflect.DeepEqual(before, systemRecoverySnapshot(t, f)) {
			t.Fatal(label + ": replay inserted durable state")
		}
	}
	reconnect(originalDB)
	assertExact("same-volume restart")
	wait("restored")
	// A failed pg_restore is not an acceptable backup even if some tables exist.
	corruptURL, _ := url.Parse(f.AdminURL)
	corruptURL.Path = "/" + corruptDB
	corruptConn, err := pgx.Connect(ctx, corruptURL.String())
	if err != nil {
		t.Fatal("connect rejected partial restore oracle", err)
	}
	savedAdmin := f.Admin
	f.Admin = corruptConn
	partial := systemRecoverySnapshot(t, f)
	f.Admin = savedAdmin
	corruptConn.Close(ctx)
	if reflect.DeepEqual(before, partial) {
		t.Fatal("truncated archive produced accepted complete snapshot")
	}
	reconnect(restoreDB)
	assertExact("clean database pg_restore")
	gotPointer, e := publication.EncodeAccepted(faultCurrent(t, f))
	if e != nil || !bytes.Equal(pointer, gotPointer) {
		t.Fatal("external accepted trust changed during restore", e)
	}
	result, e := f.Worker(strings.Repeat("b", 64)).RunOnce(ctx)
	if e != nil || result.Result == nil || !reflect.DeepEqual(*result.Result, frozen) {
		t.Fatal("pending frozen publication failed to resume exactly", e)
	}
	view, e := f.Provider.Load(ctx, f.Tenant)
	if e != nil {
		t.Fatal(e)
	}
	floor := view.Accepted.State.Checkpoint.Sequence
	for _, id := range []string{first.Report.ID, second.Report.ID} {
		bundle, e := reportevidence.Decode(export(id))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = reportevidence.Verify(ctx, bundle, f.Tenant, id, f.Policy.Keyring, floor); e != nil {
			t.Fatal("restored report offline verification with retained keyring/floor", e)
		}
	}
	oldBundle, e := reportevidence.Decode(earlyBundle)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = reportevidence.Verify(ctx, oldBundle, f.Tenant, first.Report.ID, f.Policy.Keyring, floor); e == nil {
		t.Fatal("older exported evidence accepted below retained floor")
	}
	reconnect(oldDB)
	oldEvents, readErr := f.Reader.Records(ctx, f.Tenant)
	if readErr != nil {
		t.Fatal("read restored old backup events", readErr)
	}
	if e = ledger.VerifyEvents(f.Tenant, oldEvents); e != nil {
		t.Fatal("old backup must have a valid earlier chain", e)
	}
	if int64(len(oldEvents)) >= view.Accepted.State.Receipt.Sequence {
		t.Fatal("old backup fixture did not roll back below retained count")
	}
	if e = publication.ValidateHistory(view.Accepted, oldEvents, view.Policy, false); !errors.Is(e, publication.ErrTrust) {
		t.Fatalf("old backup rollback must fail retained history trust: %v", e)
	}
	denied := h.request("GET", "/api/finance/reports/"+first.Report.ID, "auditor", "", nil)
	if denied.Code != 409 && denied.Code != 503 {
		t.Fatalf("older backup below external trust accepted: %d", denied.Code)
	}
	reconnect(restoreDB)
	// A fresh source-built worker process resumes through a fresh local HTTP API.
	workerToken := strings.Repeat("s", 48)
	h.credentials = append(h.credentials, httpapi.Credential{TenantID: f.Tenant, PrincipalID: "recovery-worker", Kind: httpapi.KindMachine, Scopes: []string{httpapi.ScopeFinanceSchedule, httpapi.ScopeFinanceReport}, TokenHash: httpapi.TokenHash(workerToken)})
	h.save()
	server := httptest.NewUnstartedServer(nil)
	cfg := httpapiConfigForFin45(h)
	cfg.Origin = "http://" + server.Listener.Addr().String()
	api, err := httpapi.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = api
	server.Start()
	defer server.Close()
	binary := filepath.Join(f.Root, "auditproof-recovery-worker")
	build := exec.CommandContext(ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, "./cmd/auditproof")
	build.Dir = "../.."
	build.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("source worker build: %v %s", err, output)
	}
	workerDir := filepath.Join(f.Root, "private-recovery-worker")
	if e = os.Mkdir(workerDir, 0700); e != nil {
		t.Fatal(e)
	}
	tokenFile := filepath.Join(workerDir, "recovery-worker.token")
	if e = os.WriteFile(tokenFile, []byte(workerToken), 0600); e != nil {
		t.Fatal(e)
	}
	worker := exec.CommandContext(ctx, binary, "schedule-worker", "--origin", server.URL, "--schedule", schedule, "--token-file", tokenFile, "--once", "--limit", "1", "--issue-reports")
	if output, err := worker.CombinedOutput(); err != nil || !bytes.Contains(output, []byte("captured_periods=1\nissued_reports=1")) {
		t.Fatalf("fresh bounded worker recovery: %v %s", err, output)
	}
	publish()
	t.Log("SYSTEM-RECOVERY: SIGKILL/same-volume exact snapshot; clean pg_dump/restore exact all-table snapshot and original replay; external retained trust unchanged; frozen pending publication and bounded capture/issue resumed; restored reports verify; older archive/export rejected below retained floor. Synthetic local custody; no power-loss or independent-custody claim.")
}

func systemRecoverySnapshot(t *testing.T, f *recoveryFixture) map[string]string {
	t.Helper()
	rows, e := f.Admin.Query(f.Ctx, `SELECT tablename FROM pg_tables WHERE schemaname='auditproof' ORDER BY tablename`)
	if e != nil {
		t.Fatal(e)
	}
	var tables []string
	for rows.Next() {
		var name string
		if e = rows.Scan(&name); e != nil {
			t.Fatal(e)
		}
		tables = append(tables, name)
	}
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	rows.Close()
	out := map[string]string{}
	for _, name := range tables {
		var value string
		q := `SELECT coalesce(jsonb_agg(v ORDER BY v::text COLLATE "C"),'[]'::jsonb)::text FROM (SELECT to_jsonb(x) v FROM ` + pgx.Identifier{"auditproof", name}.Sanitize() + ` x) rows`
		if e = f.Admin.QueryRow(f.Ctx, q).Scan(&value); e != nil {
			t.Fatal("snapshot "+name, e)
		}
		out[name] = value
	}
	return out
}
