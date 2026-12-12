package finance

import (
	"bytes"
	"encoding/csv"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func reconcileFixture(t *testing.T, invoiceCSV, paymentCSV string) (Run, Source, Source) {
	t.Helper()
	source := func(kind, id, raw string) Source {
		p := ParseCSV(kind, []byte(raw))
		if !p.Valid {
			t.Fatalf("fixture %s invalid: %+v", kind, p.Errors)
		}
		return Source{Format: SourceFormat, TenantID: "synthetic-finance", ID: id, PrincipalID: "importer", SourceType: kind, ParserVersion: p.ParserVersion, OriginalSHA256: p.OriginalSHA256, Rows: p.Rows}
	}
	i := source("invoice", "019b0000-0000-7000-8000-000000000001", invoiceCSV)
	p := source("payment", "019b0000-0000-7000-8000-000000000002", paymentCSV)
	ib, e := EncodeSource(i)
	if e != nil {
		t.Fatal(e)
	}
	pb, e := EncodeSource(p)
	if e != nil {
		t.Fatal(e)
	}
	r := Run{Format: RunFormat, TenantID: i.TenantID, ID: "019b0000-0000-7000-8000-000000000003", PrincipalID: "runner", InvoiceSourceID: i.ID, PaymentSourceID: p.ID, InvoiceManifestSHA256: Digest(ib), PaymentManifestSHA256: Digest(pb), InvoiceFrom: "2026-01-01", InvoiceTo: "2026-02-01", PaymentsBefore: "2026-02-01", RuleVersion: "invoice-payment-v1"}
	return r, i, p
}

const reconcileInvoiceHeader = "invoice_id,party_id,invoice_date,amount,currency\n"
const reconcilePaymentHeader = "payment_id,invoice_id,party_id,payment_date,amount,currency\n"

func TestReconcileLiteralAcceptanceFixtures(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		b, e := os.ReadFile("../../docs/evidence/finance/" + name)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	r, i, p := reconcileFixture(t, string(read("invoices.csv")), string(read("payments.csv")))
	actual, e := Reconcile(r, i, p)
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, file := range []string{"expected_invoices.csv", "expected_payments.csv"} {
		rows, e := csv.NewReader(bytes.NewReader(read(file))).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		for _, want := range rows[1:] {
			got := actual.Rows[n]
			n++
			ordinal, _ := strconv.Atoi(want[0])
			if got.Ordinal != ordinal || got.Status != want[2] {
				t.Fatalf("%s row%d got%+v", file, ordinal, got)
			}
			value := func(p *string) string {
				if p == nil {
					return ""
				}
				return *p
			}
			if file == "expected_invoices.csv" {
				if got.SourceType != "invoice" || value(got.DuePaise) != want[3] || value(got.AppliedPaise) != want[4] || value(got.VariancePaise) != want[5] || strings.Join(got.Flags, "|") != want[6] {
					t.Fatalf("invoice row%d got%+v want%v", ordinal, got, want)
				}
			} else if got.SourceType != "payment" || value(got.AppliedPaise) != want[3] || strings.Join(got.Flags, "|") != want[4] {
				t.Fatalf("payment row%d got%+v want%v", ordinal, got, want)
			}
		}
	}
	if n != len(actual.Rows) || n != 31 {
		t.Fatal("row coverage", n, len(actual.Rows))
	}
	summary, e := Summarize(actual, i, p)
	if e != nil {
		t.Fatal(e)
	}
	if summary.DuePaise != "100030" || summary.AppliedPaise != "46030" || summary.VariancePaise != "54000" || summary.PositiveVariancePaise != "56000" || summary.OverpaymentPaise != "2000" || summary.InvoiceRows != 14 || summary.PaymentRows != 17 {
		t.Fatalf("literal totals %+v", summary)
	}
	if summary.InvoiceBuckets["ambiguous"].Count != 2 || summary.PaymentBuckets["duplicate"].Count != 4 || summary.PaymentBuckets["excluded_cutoff"].Count != 1 {
		t.Fatalf("bucket counts %+v", summary)
	}
	for n := 0; n < 5; n++ {
		again, e := Reconcile(r, i, p)
		if e != nil || !reflect.DeepEqual(again, actual) {
			t.Fatal("nondeterministic")
		}
	}
}

func TestReconcilePrecedenceAndIdentity(t *testing.T) {
	invoice := reconcileInvoiceHeader + "I,P,2026-01-10,1,INR\nI,P,2025-12-31,2,INR\nI,Q,2026-01-11,0.30,INR\n"
	payment := reconcilePaymentHeader + "D,I,P,2026-01-11,1,INR\nD,I,Q,2026-02-01,1,INR\nA,I,P,2026-01-11,1,INR\nB,I,Q,2026-01-01,0.10,INR\nC,I,Q,2026-01-11,0.20,INR\n"
	r, i, p := reconcileFixture(t, invoice, payment)
	got, e := Reconcile(r, i, p)
	if e != nil {
		t.Fatal(e)
	}
	wants := []string{"ambiguous", "ambiguous", "exact", "duplicate", "duplicate", "ambiguous", "applied", "applied"}
	for n, w := range wants {
		if got.Rows[n].Status != w {
			t.Fatalf("row%d got%s want%s", n, got.Rows[n].Status, w)
		}
	}
	if !reflect.DeepEqual(got.Rows[2].Flags, []string{"pre_invoice_payment"}) || !reflect.DeepEqual(got.Rows[4].Flags, []string{"also_after_cutoff"}) {
		t.Fatalf("flags %+v", got.Rows)
	}
	if *got.Rows[2].AppliedPaise != "30" {
		t.Fatal("party isolation or arithmetic")
	}
}

func TestReconcileValidationAndNoMutation(t *testing.T) {
	r, i, p := reconcileFixture(t, reconcileInvoiceHeader+"I,P,2026-01-01,1,INR\n", reconcilePaymentHeader+"A,I,P,2026-01-02,1,INR\n")
	ib, _ := EncodeSource(i)
	pb, _ := EncodeSource(p)
	tests := []struct {
		name   string
		change func(*Run, *Source, *Source)
	}{
		{"tenant", func(r *Run, i, p *Source) { p.TenantID = "other" }},
		{"kind", func(r *Run, i, p *Source) { p.SourceType = "invoice" }},
		{"id", func(r *Run, i, p *Source) { r.PaymentSourceID = i.ID }},
		{"digest", func(r *Run, i, p *Source) { r.InvoiceManifestSHA256 = strings.Repeat("0", 64) }},
		{"date", func(r *Run, i, p *Source) { r.InvoiceFrom = "2026-02-30" }},
		{"window", func(r *Run, i, p *Source) { r.InvoiceFrom = r.InvoiceTo }},
		{"cutoff", func(r *Run, i, p *Source) { r.PaymentsBefore = "2026-01-31" }},
		{"rules", func(r *Run, i, p *Source) { r.RuleVersion = "guess" }},
		{"caller_rows", func(r *Run, i, p *Source) { r.Rows = []ResultRow{{SourceType: "invoice", Ordinal: 1}} }},
		{"normalized_amount", func(r *Run, i, p *Source) { i.Rows[0].AmountPaise = "99" }},
		{"ordinal", func(r *Run, i, p *Source) { p.Rows[0].Ordinal = 2 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rr, ii, pp := r, i, p
			ii.Rows = append([]SourceRow{}, i.Rows...)
			pp.Rows = append([]SourceRow{}, p.Rows...)
			tc.change(&rr, &ii, &pp)
			if _, e := Reconcile(rr, ii, pp); !errors.Is(e, ErrInvalid) {
				t.Fatalf("invalid accepted: %v", e)
			}
		})
	}
	got, e := Reconcile(r, i, p)
	if e != nil {
		t.Fatal(e)
	}
	ib2, _ := EncodeSource(i)
	pb2, _ := EncodeSource(p)
	if !bytes.Equal(ib, ib2) || !bytes.Equal(pb, pb2) || len(r.Rows) != 0 {
		t.Fatal("input mutated")
	}
	got.Rows[0].Status = "unpaid"
	if _, e := Summarize(got, i, p); !errors.Is(e, ErrInvalid) {
		t.Fatalf("tampered result summarized: %v", e)
	}
}

func TestReconcileEmptyAndMaximumSums(t *testing.T) {
	r, i, p := reconcileFixture(t, reconcileInvoiceHeader, reconcilePaymentHeader)
	got, e := Reconcile(r, i, p)
	if e != nil || got.Rows == nil || len(got.Rows) != 0 {
		t.Fatal("empty", e)
	}
	s, e := Summarize(got, i, p)
	if e != nil || s.DuePaise != "0" || s.AppliedPaise != "0" {
		t.Fatal("empty totals", e)
	}
	var pay strings.Builder
	pay.WriteString(reconcilePaymentHeader)
	for n := 1; n <= 1000; n++ {
		pay.WriteString("P" + strconv.Itoa(n) + ",I,P,2026-01-01,999999999999.99,INR\n")
	}
	r, i, p = reconcileFixture(t, reconcileInvoiceHeader+"I,P,2026-01-01,999999999999.99,INR\n", pay.String())
	got, e = Reconcile(r, i, p)
	if e != nil {
		t.Fatal(e)
	}
	if got.Rows[0].Status != "overpaid" || *got.Rows[0].AppliedPaise != "99999999999999000" || *got.Rows[0].VariancePaise != "-99899999999999001" {
		t.Fatalf("max exact sums %+v", got.Rows[0])
	}
	s, e = Summarize(got, i, p)
	if e != nil || s.OverpaymentPaise != "99899999999999001" {
		t.Fatal("maximum summary", s, e)
	}
}

func TestReconcileMaximumObligationAndBucketCoverage(t *testing.T) {
	var csv strings.Builder
	csv.WriteString(reconcileInvoiceHeader)
	for n := 1; n <= 1000; n++ {
		csv.WriteString("I" + strconv.Itoa(n) + ",P,2026-01-01,999999999999.99,INR\n")
	}
	r, i, p := reconcileFixture(t, csv.String(), reconcilePaymentHeader)
	result, e := Reconcile(r, i, p)
	if e != nil {
		t.Fatal(e)
	}
	summary, e := Summarize(result, i, p)
	if e != nil {
		t.Fatal(e)
	}
	if summary.DuePaise != "99999999999999000" || summary.VariancePaise != summary.DuePaise || summary.PositiveVariancePaise != summary.DuePaise || summary.OverpaymentPaise != "0" || summary.InvoiceBuckets["unpaid"].Count != 1000 || summary.InvoiceBuckets["unpaid"].RawPaise != summary.DuePaise {
		t.Fatalf("max obligations %+v", summary)
	}
	for _, test := range []struct{ a, b int64 }{{MaxTotalPaise, 1}, {-1, 1}, {1, 1<<63 - 1}} {
		if _, e := addPaise(test.a, test.b); !errors.Is(e, ErrInvalid) {
			t.Fatal("unchecked addition", test)
		}
	}
	for _, test := range []struct{ a, b int64 }{{MaxTotalPaise + 1, 1}, {1, MaxTotalPaise + 1}, {-1, 1}} {
		if _, e := subtractPaise(test.a, test.b); !errors.Is(e, ErrInvalid) {
			t.Fatal("unchecked subtraction", test)
		}
	}
}

func FuzzReconcileExactConservation(f *testing.F) {
	f.Add(uint64(30), uint64(10), uint64(20), false)
	f.Add(uint64(1), uint64(99999999999999), uint64(99999999999999), true)
	f.Fuzz(func(t *testing.T, due, a, b uint64, duplicate bool) {
		money := func(n uint64) string {
			n = n%uint64(MaxAmountPaise) + 1
			return strconv.FormatUint(n/100, 10) + "." + string([]byte{'0' + byte((n%100)/10), '0' + byte(n%10)})
		}
		second := "B"
		if duplicate {
			second = "A"
		}
		r, i, p := reconcileFixture(t, reconcileInvoiceHeader+"I,P,2026-01-01,"+money(due)+",INR\n", reconcilePaymentHeader+"A,I,P,2026-01-02,"+money(a)+",INR\n"+second+",I,P,2026-01-02,"+money(b)+",INR\n")
		got, e := Reconcile(r, i, p)
		if e != nil {
			t.Fatal(e)
		}
		again, e := Reconcile(r, i, p)
		if e != nil || !reflect.DeepEqual(got, again) {
			t.Fatal("nondeterministic", e)
		}
		if len(got.Rows) != 3 {
			t.Fatal("lost source rows")
		}
		invoiceApplied, _ := strconv.ParseInt(*got.Rows[0].AppliedPaise, 10, 64)
		first, _ := strconv.ParseInt(*got.Rows[1].AppliedPaise, 10, 64)
		secondApplied, _ := strconv.ParseInt(*got.Rows[2].AppliedPaise, 10, 64)
		if invoiceApplied != first+secondApplied || duplicate && invoiceApplied != 0 {
			t.Fatal("payment conservation/quarantine")
		}
		summary, e := Summarize(got, i, p)
		if e != nil {
			t.Fatal(e)
		}
		var invoiceCount, paymentCount int
		for _, bucket := range summary.InvoiceBuckets {
			invoiceCount += bucket.Count
		}
		for _, bucket := range summary.PaymentBuckets {
			paymentCount += bucket.Count
		}
		if invoiceCount != 1 || paymentCount != 2 {
			t.Fatal("bucket row coverage")
		}
	})
}
