package integration_test

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/financeevidence"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

// Independent oracle, in paise: 10000+20000+30000+4000=64000 due;
// 10000+5000+35000=50000 applied. Positive differences 15000+4000=19000,
// overpayment 5000, net 14000. Duplicate assertions and excluded rows do not
// contribute confirmed obligations. These literals never call Reconcile.
const fin55Invoices = "invoice_id,party_id,invoice_date,amount,currency\n" +
	"EXACT,A,2000-01-01,100,INR\nPART,A,2000-01-01,200,INR\nOVER,A,2000-01-01,300,INR\n" +
	"PARTY,A,2000-01-01,40,INR\nDUP,A,2000-01-01,50,INR\nDUP,A,2000-01-01,60,INR\nOUT,A,1999-12-31,70,INR\n"
const fin55Payments = "payment_id,invoice_id,party_id,payment_date,amount,currency\n" +
	"P1,EXACT,A,2000-01-02,100,INR\nP2,PART,A,2000-01-02,50,INR\nP3,OVER,A,2000-01-02,350,INR\n" +
	"P4,PARTY,B,2000-01-02,40,INR\nPD,PARTY,A,2000-01-02,20,INR\nPD,PARTY,A,2000-01-03,20,INR\n" +
	"P7,OUT,A,2000-01-02,70,INR\nP8,PART,A,2001-01-01,5,INR\n"

type fin55Fixture struct {
	HTTP                                   *fin45HTTP
	RunID, ReportID, CaptureID, ScheduleID string
	First                                  ledger.ReportResult
}

// Shared by the browser lane: retained nonempty financial/report artifacts,
// with no listener, browser, or download substitution in this helper.
func fin55SeedNonempty(t *testing.T, f *recoveryFixture) *fin55Fixture {
	t.Helper()
	schedule := seedReportSchedule(t, f) // must precede every other event
	h := fin45Server(t, f)
	fin55Publish(t, f)
	invoice, _, _, _ := h.upload("invoice", "fin55-invoice", []byte(fin55Invoices))
	payment, _, _, _ := h.upload("payment", "fin55-payment", []byte(fin55Payments))
	run := h.accepted(h.json("POST", "/api/finance/runs", "maker", map[string]string{
		"request_id": "fin55-run", "invoice_source_id": invoice.ID, "payment_source_id": payment.ID,
		"invoice_from": "2000-01-01", "invoice_to": "2001-01-01", "payments_before": "2001-01-01",
	}), 201)
	s := h.state(run.ID)
	fin55AssertOracle(t, s.Run, s.Summary)
	if s.ExceptionCount != 8 || s.UnresolvedCount != 8 || s.Approved {
		t.Fatalf("literal exception/approval scope: exceptions=%d unresolved=%d approved=%v", s.ExceptionCount, s.UnresolvedCount, s.Approved)
	}
	w := h.json("POST", "/api/finance/schedules/"+schedule+"/capture", "checker", map[string]int{"limit": 1})
	h.expect(w, 200)
	var captures []ledger.ReportCapture
	if e := json.Unmarshal(w.Body.Bytes(), &captures); e != nil || len(captures) != 1 {
		t.Fatal("nonempty capture", e)
	}
	fin55Publish(t, f)
	first := fin55Report(t, h, h.json("POST", "/api/finance/reports", "checker", map[string]string{"request_id": "fin55-first", "capture_id": captures[0].ID, "expected_previous_sha256": "", "reason": ""}))
	if first.Report.Status != "unapproved" || first.Report.ReviewStatus != "not_assessed" || first.Report.ExceptionCount == nil || *first.Report.ExceptionCount != 8 || first.Report.Run == nil || first.Report.Summary == nil {
		t.Fatal("nonempty report scope")
	}
	fin55AssertOracle(t, *first.Report.Run, *first.Report.Summary)
	fin55Publish(t, f)
	return &fin55Fixture{HTTP: h, RunID: run.ID, ReportID: first.Report.ID, CaptureID: captures[0].ID, ScheduleID: schedule, First: first}
}

func fin55Publish(t *testing.T, f *recoveryFixture) {
	t.Helper()
	f.Sign(t, true)
	if _, e := f.Worker(strings.Repeat("b", 64)).RunOnce(f.Ctx); e != nil {
		t.Fatal("publish fin55 fixture", e)
	}
}

func fin55Report(t *testing.T, h *fin45HTTP, w *httptest.ResponseRecorder) ledger.ReportResult {
	t.Helper()
	h.expect(w, 201)
	var r ledger.ReportResult
	if e := json.Unmarshal(w.Body.Bytes(), &r); e != nil || r.Report.ID == "" {
		t.Fatal("report result", e)
	}
	return r
}

func fin55AssertOracle(t *testing.T, r finance.Run, s finance.Summary) {
	t.Helper()
	if s.InvoiceRows != 7 || s.PaymentRows != 8 || s.DuePaise != "64000" || s.AppliedPaise != "50000" || s.VariancePaise != "14000" || s.PositiveVariancePaise != "19000" || s.OverpaymentPaise != "5000" {
		t.Fatalf("independent literal totals: %+v", s)
	}
	ptr := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	type row struct{ kind, status, due, applied, variance, flags string }
	want := []row{
		{"invoice", "exact", "10000", "10000", "0", ""}, {"invoice", "partial", "20000", "5000", "15000", ""},
		{"invoice", "overpaid", "30000", "35000", "-5000", ""}, {"invoice", "unpaid", "4000", "0", "4000", ""},
		{"invoice", "ambiguous", "", "", "", "duplicate_invoice_key"}, {"invoice", "ambiguous", "", "", "", "duplicate_invoice_key"},
		{"invoice", "out_of_scope", "", "", "", ""},
		{"payment", "applied", "", "10000", "", ""}, {"payment", "applied", "", "5000", "", ""}, {"payment", "applied", "", "35000", "", ""},
		{"payment", "unmatched", "", "0", "", ""}, {"payment", "duplicate", "", "0", "", ""}, {"payment", "duplicate", "", "0", "", ""},
		{"payment", "out_of_scope", "", "0", "", ""}, {"payment", "excluded_cutoff", "", "0", "", ""},
	}
	if len(r.Rows) != len(want) {
		t.Fatalf("rows=%d want15", len(r.Rows))
	}
	for n, w := range want {
		ordinal := n + 1
		if n >= 7 {
			ordinal = n - 6
		}
		got := r.Rows[n]
		if got.SourceType != w.kind || got.Ordinal != ordinal || got.Status != w.status || !reflect.DeepEqual(got.DuePaise, ptr(w.due)) || !reflect.DeepEqual(got.AppliedPaise, ptr(w.applied)) || !reflect.DeepEqual(got.VariancePaise, ptr(w.variance)) || strings.Join(got.Flags, "|") != w.flags {
			t.Fatalf("independent row%d: %+v want %+v", n, got, w)
		}
	}
	for status, want := range map[string]finance.SummaryBucket{"exact": {Count: 1, RawPaise: "10000"}, "partial": {Count: 1, RawPaise: "20000"}, "overpaid": {Count: 1, RawPaise: "30000"}, "unpaid": {Count: 1, RawPaise: "4000"}, "ambiguous": {Count: 2, RawPaise: "11000"}, "out_of_scope": {Count: 1, RawPaise: "7000"}} {
		if s.InvoiceBuckets[status] != want {
			t.Fatalf("invoice bucket %s: %+v", status, s.InvoiceBuckets[status])
		}
	}
	for status, want := range map[string]finance.SummaryBucket{"applied": {Count: 3, RawPaise: "50000"}, "unmatched": {Count: 1, RawPaise: "4000"}, "duplicate": {Count: 2, RawPaise: "4000"}, "out_of_scope": {Count: 1, RawPaise: "7000"}, "excluded_cutoff": {Count: 1, RawPaise: "500"}, "unallocated": {RawPaise: "0"}, "ambiguous": {RawPaise: "0"}} {
		if s.PaymentBuckets[status] != want {
			t.Fatalf("payment bucket %s: %+v", status, s.PaymentBuckets[status])
		}
	}
}

func TestFinancialRecomputationNonemptyReportAmendmentAcceptance(t *testing.T) {
	f := newRecoveryFixture(t)
	x := fin55SeedNonempty(t, f)
	h := x.HTTP
	export := func(path string) []byte {
		t.Helper()
		w := h.request("GET", path, "auditor", "", nil)
		h.expect(w, 200)
		return append([]byte(nil), w.Body.Bytes()...)
	}
	reportPath := "/api/finance/reports/" + x.ReportID + "/export"
	runPath := "/api/finance/runs/" + x.RunID + "/export"
	originalReport := export(reportPath)
	originalRun := export(runPath)
	rb, e := reportevidence.Decode(originalReport)
	if e != nil {
		t.Fatal(e)
	}
	initialReport, e := reportevidence.Verify(f.Ctx, rb, f.Tenant, x.ReportID, f.Policy.Keyring, 0)
	if e != nil {
		t.Fatal(e)
	}
	fin55AssertOracle(t, *initialReport.Report.Run, *initialReport.Report.Summary)
	fb, e := financeevidence.Decode(originalRun)
	if e != nil {
		t.Fatal(e)
	}
	verified, e := financeevidence.Verify(f.Ctx, fb, f.Tenant, x.RunID, f.Policy.Keyring, 0)
	if e != nil {
		t.Fatal(e)
	}
	fin55AssertOracle(t, verified.Run, verified.Summary)
	firstBytes, e := reports.Encode(x.First.Report)
	if e != nil {
		t.Fatal(e)
	}
	// Later originals change the current selected invoice, while the capture and
	// original report/run remain immutable. Only explicit amendment recaptures.
	h.upload("invoice", "fin55-late", []byte(strings.Replace(fin55Invoices, "PART,A,2000-01-01,200,INR", "PART,A,2000-01-01,250,INR", 1)))
	second := fin55Report(t, h, h.json("POST", "/api/finance/reports", "checker", map[string]string{"request_id": "fin55-amend", "capture_id": x.CaptureID, "expected_previous_sha256": x.First.ManifestSHA256, "reason": "Late invoice assertion"}))
	if second.Report.Version != 2 || second.Report.PreviousID != x.ReportID || second.Report.PreviousSHA256 != x.First.ManifestSHA256 || second.Report.Selection.InvoiceSourceID == x.First.Report.Selection.InvoiceSourceID || second.Report.Summary == nil || second.Report.Summary.DuePaise != "69000" || second.Report.Summary.AppliedPaise != "50000" || second.Report.Summary.VariancePaise != "19000" || second.Report.Summary.PositiveVariancePaise != "24000" || second.Report.Summary.OverpaymentPaise != "5000" {
		t.Fatalf("literal amendment: %+v", second.Report)
	}
	fin55Publish(t, f)
	laterReport, e := reportevidence.Decode(export(reportPath))
	if e != nil {
		t.Fatal(e)
	}
	historical, e := reportevidence.Verify(f.Ctx, laterReport, f.Tenant, x.ReportID, f.Policy.Keyring, 0)
	if e != nil {
		t.Fatal(e)
	}
	historicalBytes, e := reports.Encode(historical.Report)
	if e != nil || !bytes.Equal(firstBytes, historicalBytes) {
		t.Fatal("original v1 bytes changed", e)
	}
	fin55AssertOracle(t, *historical.Report.Run, *historical.Report.Summary)
	laterRun, e := financeevidence.Decode(export(runPath))
	if e != nil || !bytes.Equal(laterRun.Run, fb.Run) {
		t.Fatal("original accepted run changed", e)
	}
	fin55VerifyCLI(t, f, "verify-financial", x.RunID, originalRun, "Due=64000 paise", "applied=50000 paise", "variance=14000 paise", "exceptions=8")
	fin55VerifyCLI(t, f, "verify-report", x.ReportID, originalReport, "Due=64000", "applied=50000", "variance=14000")
	amendedRaw := export("/api/finance/reports/" + second.Report.ID + "/export")
	fin55VerifyCLI(t, f, "verify-report", second.Report.ID, amendedRaw, "Due=69000", "variance=19000")
	for _, path := range []string{reportPath + "?format=csv", runPath + "?format=csv"} {
		if !bytes.Contains(export(path), []byte("64000")) {
			t.Fatal("derived CSV omitted nonempty literal total")
		}
	}
	// Change a committed arithmetic assertion, then genuinely re-sign its v2
	// chain/receipt/checkpoint. Generic authenticity must pass before finance
	// semantics reject it; a broken signature is not this negative's oracle.
	falseRun := fb
	falseRun.Evidence.Events = append([]ledger.Event(nil), fb.Evidence.Events...)
	falseRun.Run = bytes.Replace(fb.Run, []byte(`"variance_paise":"15000"`), []byte(`"variance_paise":"14999"`), 1)
	falseRun.Run = bytes.ReplaceAll(falseRun.Run, []byte(`"applied_paise":"5000"`), []byte(`"applied_paise":"5001"`))
	if bytes.Equal(falseRun.Run, fb.Run) {
		t.Fatal("false assertion was not injected")
	}
	if _, e = finance.Decode(falseRun.Run); e != nil {
		t.Fatal("false run must remain structurally valid and internally balanced", e)
	}
	for n := range falseRun.Evidence.Events {
		ev := &falseRun.Evidence.Events[n]
		if ev.Resource == x.RunID && ev.Action == "finance.run.accepted" {
			var fields map[string]string
			if e = json.Unmarshal(ev.Data, &fields); e != nil {
				t.Fatal(e)
			}
			fields["manifest_sha256"] = finance.Digest(falseRun.Run)
			ev.Data, e = json.Marshal(fields)
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	fin55Resign(t, f, &falseRun.Evidence)
	if e = publication.VerifyBundle(falseRun.Evidence, f.Tenant, f.Policy.Keyring, 0); e != nil {
		t.Fatal("authentic false assertion was not cryptographically valid", e)
	}
	if _, e = financeevidence.Verify(f.Ctx, falseRun, f.Tenant, x.RunID, f.Policy.Keyring, 0); e == nil {
		t.Fatal("authentic false financial assertion accepted")
	}
	falseReport := rb
	falseReport.Evidence.Events = append([]ledger.Event(nil), rb.Evidence.Events...)
	falseReport.Reports = append([][]byte(nil), rb.Reports...)
	falseManifest := x.First.Report
	falseSummary := *falseManifest.Summary
	falseSummary.VariancePaise = "13999"
	falseManifest.Summary = &falseSummary
	falseRaw, e := reports.Encode(falseManifest)
	if e != nil {
		t.Fatal("false report must remain structurally valid", e)
	}
	for n, raw := range falseReport.Reports {
		m, e := reports.Decode(raw)
		if e != nil {
			t.Fatal(e)
		}
		if m.ID == x.ReportID {
			falseReport.Reports[n] = falseRaw
		}
	}
	for n := range falseReport.Evidence.Events {
		ev := &falseReport.Evidence.Events[n]
		if ev.Resource == x.ReportID && ev.Action == "report.snapshot.issued" {
			ev.Data = bytes.Replace(ev.Data, []byte(x.First.ManifestSHA256), []byte(finance.Digest(falseRaw)), 1)
		}
	}
	fin55Resign(t, f, &falseReport.Evidence)
	if e = publication.VerifyBundle(falseReport.Evidence, f.Tenant, f.Policy.Keyring, 0); e != nil {
		t.Fatal("false report signature/history invalid", e)
	}
	if _, e = reportevidence.Verify(f.Ctx, falseReport, f.Tenant, x.ReportID, f.Policy.Keyring, 0); e == nil {
		t.Fatal("authentic false report summary accepted")
	}
	t.Log("Literal nonempty rows/buckets, frozen capture/v1 and accepted run, explicit late-input amendment, source-built historical CLI/context negatives, and authentic false financial assertion; synthetic custody, no source-truth/latest-state claim")
}

// fin55VerifyCLI verifies exact supplied bytes, independently pinned public
// policy, identity and the checkpoint cycle contained in those historical bytes.
func fin55VerifyCLI(t *testing.T, f *recoveryFixture, kind, id string, raw []byte, expected ...string) {
	t.Helper()
	dir, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal("canonical offline verifier fixture directory", e)
	}
	binary := filepath.Join(dir, "auditproof")
	build := exec.CommandContext(f.Ctx, filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, "./cmd/auditproof")
	build.Dir = "../.."
	build.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off")
	if out, e := build.CombinedOutput(); e != nil {
		t.Fatalf("build source CLI: %v %s", e, out)
	}
	ring, e := truststate.EncodeKeyring(f.Policy.Keyring)
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(dir, "evidence.json")
	key := filepath.Join(dir, "public-keyring.json")
	for path, data := range map[string][]byte{file: raw, key: ring} {
		if e = os.WriteFile(path, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	var floor int64
	identityFlag := "--run"
	if kind == "verify-report" {
		b, e := reportevidence.Decode(raw)
		if e != nil {
			t.Fatal(e)
		}
		floor = b.Evidence.Accepted.State.Checkpoint.Sequence
		identityFlag = "--report"
	} else {
		b, e := financeevidence.Decode(raw)
		if e != nil {
			t.Fatal(e)
		}
		floor = b.Evidence.Accepted.State.Checkpoint.Sequence
	}
	for _, c := range []struct {
		tenant, identity string
		min              int64
		ok               bool
	}{{f.Tenant, id, floor, true}, {"foreign-fin55", id, 0, false}, {f.Tenant, "019b0000-0000-7000-8000-999999999999", 0, false}, {f.Tenant, id, floor + 1, false}} {
		cmd := exec.CommandContext(f.Ctx, binary, kind, "--bundle", file, "--tenant", c.tenant, identityFlag, c.identity, "--keyring", key, "--policy-sha", integrationSHA(ring), "--min-cycle", strconv.FormatInt(c.min, 10))
		out, e := cmd.CombinedOutput()
		if c.ok {
			if e != nil {
				t.Fatalf("source CLI %s: %v %s", kind, e, out)
			}
			for _, literal := range expected {
				if !bytes.Contains(out, []byte(literal)) {
					t.Fatalf("CLI missing literal %q: %s", literal, out)
				}
			}
		} else if e == nil {
			t.Fatalf("CLI accepted wrong tenant/identity/checkpoint floor: %+v", c)
		}
	}
}

// Re-sign only isolated in-memory evidence using the fixture's synthetic key.
// Never writes forged material to its PostgreSQL history or custody journal.
func fin55Resign(t *testing.T, f *recoveryFixture, b *publication.Bundle) {
	t.Helper()
	now := b.Accepted.State.Checkpoint.IssuedAt.Add(-time.Duration(len(b.Events)+1) * time.Second)
	policy := f.Policy
	policy.Now = now
	receipt, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: ledger.Domain(f.Tenant), TenantID: f.Tenant, KeyID: policy.Keyring.Keys[0].ID}, f.Private)
	if e != nil {
		t.Fatal(e)
	}
	digest, e := receipts.Digest(receipt)
	if e != nil {
		t.Fatal(e)
	}
	cp, e := proof.SignCheckpoint(proof.Checkpoint{Domain: ledger.Domain(f.Tenant), TenantID: f.Tenant, Sequence: 1, MerkleRoot: proof.CalculateMerkleRoot(nil), IssuedAt: now, KeyID: policy.Keyring.Keys[0].ID}, f.Private)
	if e != nil {
		t.Fatal(e)
	}
	state, e := truststate.Bootstrap(receipt, cp, nil, policy, digest)
	if e != nil {
		t.Fatal(e)
	}
	previousHash := proof.GenesisHash
	previousState := ""
	hashes := []string{}
	var result *signer.Result
	for n := range b.Events {
		ev := &b.Events[n]
		ev.HashChain = proof.ComputeHashV2(ledger.Domain(f.Tenant), previousHash, ev.Record().Fields...)
		previousHash = ev.HashChain
		hashes = append(hashes, ev.HashChain)
		previousState, e = truststate.Digest(state)
		if e != nil {
			t.Fatal(e)
		}
		receipt, e = receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: ledger.Domain(f.Tenant), TenantID: f.Tenant, EventSequence: ev.Sequence, RecordCount: ev.Sequence, EventID: ev.ID, HeadHash: ev.HashChain, PreviousReceiptSHA256: state.Receipt.ReceiptSHA256, KeyID: policy.Keyring.Keys[0].ID}, f.Private)
		if e != nil {
			t.Fatal(e)
		}
		cp = state.Checkpoint
		cp.Sequence++
		cp.RecordCount = ev.Sequence
		cp.HeadHash = ev.HashChain
		cp.MerkleRoot = proof.CalculateMerkleRoot(hashes)
		cp.IssuedAt = cp.IssuedAt.Add(time.Second)
		cp, e = proof.SignCheckpoint(cp, f.Private)
		if e != nil {
			t.Fatal(e)
		}
		policy.Now = cp.IssuedAt
		state, e = truststate.RecoverAdvance(state, []receipts.Receipt{receipt}, cp, b.Events[:n+1], policy)
		if e != nil {
			t.Fatal(e)
		}
		result = &signer.Result{Format: signer.ResultFormat, PreviousStateSHA256: previousState, Receipts: []receipts.Receipt{receipt}, State: state}
	}
	a := publication.Accepted{Format: publication.Format, PreviousStateSHA256: previousState, State: state, Receipt: receipt, Result: result, References: []publication.ArtifactRef{}}
	artifacts, e := publication.Artifacts(a)
	if e != nil {
		t.Fatal(e)
	}
	for _, old := range b.Accepted.References {
		raw := artifacts[old.Kind]
		prepared, e := vault.Prepare(old.Kind, f.Tenant, raw, finance.Digest(raw))
		if e != nil {
			t.Fatal(e)
		}
		ref := old.Reference
		ref.Identity = prepared.Identity
		ref.SHA256 = prepared.SHA256
		ref.Key = "commitments/" + prepared.SHA256
		ref.VersionID = "fin55-authentic-negative-" + old.Kind
		a.References = append(a.References, publication.ArtifactRef{Kind: old.Kind, SHA256: prepared.SHA256, Reference: ref})
	}
	b.Accepted = a
}
