package integration_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/finance"
)

// Verify the actual allowlisted release samples, not a separately generated copy.
// This pure parser/matcher oracle does not run the UI, PostgreSQL or report workflow.
func TestReleaseDemoLiteralOracle(t *testing.T) {
	dir := filepath.Join("..", "..", "handoff", "windows-calibration")
	read := func(name string) []byte {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	var oracle struct {
		From       string `json:"invoice_from"`
		To         string `json:"invoice_to"`
		Before     string `json:"payments_before"`
		Due        string `json:"due_paise"`
		Applied    string `json:"applied_paise"`
		Variance   string `json:"net_variance_paise"`
		Positive   string `json:"positive_outstanding_paise"`
		Over       string `json:"overpayment_paise"`
		Exceptions int    `json:"expected_exceptions"`
	}
	if err := json.Unmarshal(read("sample-financial-oracle.json"), &oracle); err != nil {
		t.Fatal(err)
	}
	source := func(kind, id string) (finance.Source, []byte) {
		t.Helper()
		parsed := finance.ParseCSV(kind, read("sample-"+map[string]string{"invoice": "invoices", "payment": "payments"}[kind]+".csv"))
		if !parsed.Valid {
			t.Fatalf("invalid packaged %s sample: %+v", kind, parsed.Errors)
		}
		value := finance.Source{Format: finance.SourceFormat, TenantID: "synthetic-release-demo", ID: id, PrincipalID: "demo-preparer", SourceType: kind, ParserVersion: parsed.ParserVersion, OriginalSHA256: parsed.OriginalSHA256, Rows: parsed.Rows}
		raw, err := finance.EncodeSource(value)
		if err != nil {
			t.Fatal(err)
		}
		return value, raw
	}
	i, ib := source("invoice", "019b0000-0000-7000-8000-000000000001")
	p, pb := source("payment", "019b0000-0000-7000-8000-000000000002")
	run, err := finance.Reconcile(finance.Run{Format: finance.RunFormat, TenantID: i.TenantID, ID: "019b0000-0000-7000-8000-000000000003", PrincipalID: "demo-preparer", InvoiceSourceID: i.ID, PaymentSourceID: p.ID, InvoiceManifestSHA256: finance.Digest(ib), PaymentManifestSHA256: finance.Digest(pb), InvoiceFrom: oracle.From, InvoiceTo: oracle.To, PaymentsBefore: oracle.Before, RuleVersion: "invoice-payment-v1"}, i, p)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := finance.Summarize(run, i, p)
	if err != nil {
		t.Fatal(err)
	}
	targets, err := finance.ReviewTargets(run, i, p)
	if err != nil {
		t.Fatal(err)
	}
	if summary.DuePaise != oracle.Due || summary.AppliedPaise != oracle.Applied || summary.VariancePaise != oracle.Variance || summary.PositiveVariancePaise != oracle.Positive || summary.OverpaymentPaise != oracle.Over || len(targets) != oracle.Exceptions {
		t.Fatalf("packaged sample oracle mismatch: summary=%+v exceptions=%d", summary, len(targets))
	}
}
