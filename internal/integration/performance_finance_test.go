package integration_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/financeevidence"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

// Every invoice is INR100.00, paid exactly once: literal total10000000paise.
func perf64FinanceCSV() ([]byte, []byte) {
	var i, p bytes.Buffer
	i.WriteString("invoice_id,party_id,invoice_date,amount,currency\n")
	p.WriteString("payment_id,invoice_id,party_id,payment_date,amount,currency\n")
	for n := 1; n <= 1000; n++ {
		fmt.Fprintf(&i, "I%04d,P%04d,2000-01-01,100.00,INR\n", n, n)
		fmt.Fprintf(&p, "P%04d,I%04d,P%04d,2000-01-02,100.00,INR\n", n, n, n)
	}
	return i.Bytes(), p.Bytes()
}
func perf64FinanceOracle(t *testing.T, r finance.Run, s finance.Summary) {
	t.Helper()
	if len(r.Rows) != 2000 || s.InvoiceRows != 1000 || s.PaymentRows != 1000 || s.DuePaise != "10000000" || s.AppliedPaise != "10000000" || s.VariancePaise != "0" || s.PositiveVariancePaise != "0" || s.OverpaymentPaise != "0" {
		t.Fatalf("literal F1 totals/counts mismatch: %+v rows=%d", s, len(r.Rows))
	}
	for n, row := range r.Rows {
		kind, status, ordinal := "invoice", "exact", n+1
		if n >= 1000 {
			kind, status, ordinal = "payment", "applied", n-999
		}
		if row.SourceType != kind || row.Status != status || row.Ordinal != ordinal || len(row.Flags) != 0 || row.AppliedPaise == nil || *row.AppliedPaise != "10000" {
			t.Fatalf("literal row%d mismatch: %+v", n, row)
		}
		if n < 1000 && (row.DuePaise == nil || *row.DuePaise != "10000" || row.VariancePaise == nil || *row.VariancePaise != "0") {
			t.Fatalf("invoice row%d amounts", n)
		}
	}
	if s.InvoiceBuckets["exact"] != (finance.SummaryBucket{Count: 1000, RawPaise: "10000000"}) || s.PaymentBuckets["applied"] != (finance.SummaryBucket{Count: 1000, RawPaise: "10000000"}) {
		t.Fatal("literal classifications mismatch")
	}
}
func TestPerformanceFinanceFixtureOracle(t *testing.T) {
	i, p := perf64FinanceCSV()
	for _, b := range [][]byte{i, p} {
		rows, e := csv.NewReader(bytes.NewReader(b)).ReadAll()
		if e != nil || len(rows) != 1001 {
			t.Fatalf("fixture rows=%d err=%v", len(rows), e)
		}
		seen := map[string]bool{}
		for _, r := range rows[1:] {
			if seen[r[0]] {
				t.Fatal("duplicate fixture identity")
			}
			seen[r[0]] = true
			if r[len(r)-2] != "100.00" || r[len(r)-1] != "INR" {
				t.Fatal("literal amount/currency")
			}
		}
	}

	source := func(kind, id string, raw []byte) finance.Source {
		parsed := finance.ParseCSV(kind, raw)
		if !parsed.Valid {
			t.Fatalf("fixture parser: %+v", parsed.Errors)
		}
		return finance.Source{Format: finance.SourceFormat, TenantID: "synthetic-finance", ID: id, PrincipalID: "importer", SourceType: kind, ParserVersion: parsed.ParserVersion, OriginalSHA256: parsed.OriginalSHA256, Rows: parsed.Rows}
	}
	invoices := source("invoice", "019b0000-0000-7000-8000-000000000001", i)
	payments := source("payment", "019b0000-0000-7000-8000-000000000002", p)
	ib, e := finance.EncodeSource(invoices)
	if e != nil {
		t.Fatal(e)
	}
	pb, e := finance.EncodeSource(payments)
	if e != nil {
		t.Fatal(e)
	}
	run, e := finance.Reconcile(finance.Run{Format: finance.RunFormat, TenantID: invoices.TenantID, ID: "019b0000-0000-7000-8000-000000000003", PrincipalID: "runner", InvoiceSourceID: invoices.ID, PaymentSourceID: payments.ID, InvoiceManifestSHA256: finance.Digest(ib), PaymentManifestSHA256: finance.Digest(pb), InvoiceFrom: "2000-01-01", InvoiceTo: "2001-01-01", PaymentsBefore: "2001-01-01", RuleVersion: "invoice-payment-v1"}, invoices, payments)
	if e != nil {
		t.Fatal(e)
	}
	summary, e := finance.Summarize(run, invoices, payments)
	if e != nil {
		t.Fatal(e)
	}
	perf64FinanceOracle(t, run, summary)

}

// This lane invokes real API handlers and PostgreSQL, without a network listener.
// Publication helpers use local synthetic custody; this is not deployment proof.
func TestPerformanceFinanceWorkflow(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_PERF64_EXT_DIR")
	if os.Getenv("AUDITPROOF_PERF64_APPROVED") != "1" || !filepath.IsAbs(dir) {
		t.Skip("requires approved isolated F1 fixture and absolute AUDITPROOF_PERF64_EXT_DIR")
	}
	start := time.Now()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	result := map[string]any{"status": "FAIL", "started_utc": start.UTC(), "transport": "in-process HTTP handlers; no network listener", "currency": "INR", "expected_invoice_rows": 1000, "expected_payment_rows": 1000, "expected_due_paise": "10000000", "expected_applied_paise": "10000000", "expected_variance_paise": "0", "report_approved": false, "limitations": []string{"combined Go process; no separate worker RSS budget proof", "local synthetic custody, no independent anchoring", "historical schedule seeded by existing fixture", "runtime MemStats are boundary samples, not RSS/peak measurements"}}
	stages := map[string]float64{}
	result["stage_seconds"] = stages
	defer func() {
		runtime.ReadMemStats(&after)
		result["finished_utc"] = time.Now().UTC()
		result["elapsed_seconds"] = time.Since(start).Seconds()
		result["memstats_before"] = before
		result["memstats_after"] = after
		result["test_failed"] = t.Failed()
		if t.Failed() {
			result["status"] = "FAIL"
		}
		raw, e := json.MarshalIndent(result, "", "  ")
		if e != nil {
			t.Error(e)
			return
		}
		tmp, e := os.CreateTemp(dir, ".finance-result-*")
		if e != nil {
			t.Error(e)
			return
		}
		name := tmp.Name()
		defer os.Remove(name)
		if _, e = tmp.Write(raw); e == nil {
			e = tmp.Sync()
		}
		ce := tmp.Close()
		if e == nil {
			e = ce
		}
		if e == nil {
			e = os.Rename(name, filepath.Join(dir, "result.json"))
		}
		if e != nil {
			t.Error(e)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	f := newRecoveryFixture(t)
	f.Ctx = ctx
	schedule := seedReportSchedule(t, f)
	h := fin45Server(t, f)
	fin55Publish(t, f)
	stages["setup"] = time.Since(start).Seconds()
	request := func(method, path, actor, ct string, b []byte) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost"+path, bytes.NewReader(b)).WithContext(ctx)
		r.Header.Set("Authorization", "Bearer fin45-"+actor)
		r.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		h.api.ServeHTTP(w, r)
		return w
	}
	jsonRequest := func(path, actor string, v any) *httptest.ResponseRecorder {
		t.Helper()
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return request("POST", path, actor, "application/json", b)
	}
	importCSV := func(kind string, b []byte) string {
		t.Helper()
		beg := time.Now()
		body, ct := fin45Multipart(t, kind, "perf64-"+kind, b)
		w := request("POST", "/api/finance/imports", "maker", ct, body)
		h.expect(w, 201)
		var st fin45Stage
		if e := json.Unmarshal(w.Body.Bytes(), &st); e != nil {
			t.Fatal(e)
		}
		v := h.accepted(jsonRequest("/api/finance/imports/"+st.ID+"/finalize", "maker", map[string]string{"request_id": "perf64-" + kind + "-final", "expected_manifest_sha256": st.ManifestSHA256}), 201)
		stages[kind+"_import_finalize_publish"] = time.Since(beg).Seconds()
		return v.ID
	}
	i, p := perf64FinanceCSV()
	invoice, payment := importCSV("invoice", i), importCSV("payment", p)
	beg := time.Now()
	w := jsonRequest("/api/finance/runs", "maker", map[string]string{"request_id": "perf64-run", "invoice_source_id": invoice, "payment_source_id": payment, "invoice_from": "2000-01-01", "invoice_to": "2001-01-01", "payments_before": "2001-01-01"})
	stages["reconciliation_compute_persist"] = time.Since(beg).Seconds()
	h.expect(w, 201)
	run := h.accepted(w, 201)
	s := h.state(run.ID)
	perf64FinanceOracle(t, s.Run, s.Summary)
	if s.Approved || s.ExceptionCount != 0 || s.UnresolvedCount != 0 {
		t.Fatal("unexpected run approval/exceptions")
	}
	result["actual_summary"] = s.Summary
	result["rule_version"] = s.Run.RuleVersion
	result["actual_result_rows"] = len(s.Run.Rows)
	for _, source := range []struct{ kind, id string }{{"invoice", invoice}, {"payment", payment}} {
		var rows int
		if e := f.Admin.QueryRow(ctx, `SELECT jsonb_array_length(convert_from(manifest,'UTF8')::jsonb->'rows') FROM auditproof.finance_sources WHERE tenant_id=$1 AND id::text=$2 AND source_type=$3`, f.Tenant, source.id, source.kind).Scan(&rows); e != nil {
			t.Fatal("read persisted source rows", e)
		}
		result["actual_stored_"+source.kind+"_rows"] = rows
		if rows != 1000 {
			t.Fatalf("stored %s rows=%d want1000", source.kind, rows)
		}
	}

	beg = time.Now()
	w = jsonRequest("/api/finance/schedules/"+schedule+"/capture", "checker", map[string]int{"limit": 1})
	h.expect(w, 200)
	var captures []ledger.ReportCapture
	if e := json.Unmarshal(w.Body.Bytes(), &captures); e != nil || len(captures) != 1 {
		t.Fatal("capture", e)
	}
	fin55Publish(t, f)
	report := fin55Report(t, h, jsonRequest("/api/finance/reports", "checker", map[string]string{"request_id": "perf64-report", "capture_id": captures[0].ID, "expected_previous_sha256": "", "reason": ""}))
	fin55Publish(t, f)
	stages["report_capture_issue_publish"] = time.Since(beg).Seconds()
	if report.Report.Status != "unapproved" || report.Report.ReviewStatus != "not_assessed" || report.Report.Run == nil || report.Report.Summary == nil {
		t.Fatal("report status/input")
	}
	perf64FinanceOracle(t, *report.Report.Run, *report.Report.Summary)
	for _, item := range []struct{ kind, id string }{{"runs", run.ID}, {"reports", report.Report.ID}} {
		beg = time.Now()
		w = request("GET", "/api/finance/"+item.kind+"/"+item.id+"/export", "auditor", "", nil)
		h.expect(w, 200)
		stages[item.kind+"_export"] = time.Since(beg).Seconds()
		raw := w.Body.Bytes()
		beg = time.Now()
		if item.kind == "runs" {
			b, e := financeevidence.Decode(raw)
			if e != nil {
				t.Fatal(e)
			}
			v, e := financeevidence.Verify(ctx, b, f.Tenant, item.id, f.Policy.Keyring, 0)
			if e != nil {
				t.Fatal(e)
			}
			perf64FinanceOracle(t, v.Run, v.Summary)
		} else {
			b, e := reportevidence.Decode(raw)
			if e != nil {
				t.Fatal(e)
			}
			v, e := reportevidence.Verify(ctx, b, f.Tenant, item.id, f.Policy.Keyring, 0)
			if e != nil {
				t.Fatal(e)
			}
			if v.Report.Status != "unapproved" || v.Report.Run == nil || v.Report.Summary == nil {
				t.Fatal("offline report")
			}
			perf64FinanceOracle(t, *v.Report.Run, *v.Report.Summary)
		}
		stages[item.kind+"_offline_library_verify"] = time.Since(beg).Seconds()
		if cli := os.Getenv("AUDITPROOF_PERF64_CLI"); cli != "" {
			if !filepath.IsAbs(cli) {
				t.Fatal("CLI must be absolute")
			}
			ring, e := truststate.EncodeKeyring(f.Policy.Keyring)
			if e != nil {
				t.Fatal(e)
			}
			bp, kp := filepath.Join(f.Root, item.kind+".json"), filepath.Join(f.Root, "perf64-keyring.json")
			if e = os.WriteFile(bp, raw, 0600); e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(kp, ring, 0600); e != nil {
				t.Fatal(e)
			}
			command, flag := "verify-financial", "--run"
			if item.kind == "reports" {
				command, flag = "verify-report", "--report"
			}
			beg = time.Now()
			cmd := exec.CommandContext(ctx, cli, command, "--bundle", bp, "--tenant", f.Tenant, flag, item.id, "--keyring", kp, "--policy-sha", integrationSHA(ring), "--min-cycle", "0")
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GOMAXPROCS=1"}
			out, e := cmd.CombinedOutput()
			stages[item.kind+"_offline_cli_verify"] = time.Since(beg).Seconds()
			if e != nil {
				t.Fatalf("CLI: %v %s", e, out)
			}
			result["cli_used"] = true
		}
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	result["reconciliation_target_seconds"] = 10
	result["reconciliation_target_met"] = stages["reconciliation_compute_persist"] <= 10
	if stages["reconciliation_compute_persist"] > 10 {
		t.Error("reconciliation compute/persist exceeded10s target")
	} else {
		result["status"] = "PASS"
	}
}
