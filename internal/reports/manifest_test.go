package reports

import (
	"bytes"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"strings"
	"testing"
	"time"
)

func modelFixture(t *testing.T) (Manifest, *finance.Source, *finance.Source) {
	t.Helper()
	p, e := finance.PeriodAt(finance.PeriodSpec{Kind: "year", Timezone: "UTC"}, "2026-01-01")
	if e != nil {
		t.Fatal(e)
	}
	id := func(s string) string { return "019b0000-0000-7000-8000-00000000000" + s }
	makeSource := func(kind, n, raw string) *finance.Source {
		parsed := finance.ParseCSV(kind, []byte(raw))
		if !parsed.Valid {
			t.Fatal(parsed)
		}
		return &finance.Source{Format: finance.SourceFormat, TenantID: "tenant", ID: id(n), PrincipalID: "maker", SourceType: kind, ParserVersion: parsed.ParserVersion, OriginalSHA256: parsed.OriginalSHA256, Rows: parsed.Rows}
	}
	inv := makeSource("invoice", "1", "invoice_id,party_id,invoice_date,amount,currency\nI,P,2026-01-01,10.00,INR\n")
	pay := makeSource("payment", "2", "payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I,P,2026-01-02,4.00,INR\n")
	ib, _ := finance.EncodeSource(*inv)
	pb, _ := finance.EncodeSource(*pay)
	m := Manifest{Format: Format, TenantID: "tenant", ID: id("3"), PrincipalID: "issuer", CaptureID: id("4"), RequestID: "report-request", Version: 1, IssuedAt: p.CloseAt.Add(time.Hour), Period: p, Selection: Selection{CapturedAt: p.CloseAt, InvoiceSourceID: inv.ID, PaymentSourceID: pay.ID, InvoiceManifestSHA256: finance.Digest(ib), PaymentManifestSHA256: finance.Digest(pb)}}
	return m, inv, pay
}
func TestComputeLiteralAndStrictCanonical(t *testing.T) {
	m, i, p := modelFixture(t)
	got, e := Compute(m, i, p)
	if e != nil {
		t.Fatal(e)
	}
	if got.Summary.DuePaise != "1000" || got.Summary.AppliedPaise != "400" || got.Summary.VariancePaise != "600" || *got.ExceptionCount != 1 || got.Status != "unapproved" || got.ReviewStatus != "not_assessed" {
		t.Fatal(got)
	}
	raw, e := Encode(got)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Decode(raw); e != nil {
		t.Fatal(e)
	}
	for _, bad := range [][]byte{append(raw, '\n'), bytes.Replace(raw, []byte(`"version":1`), []byte(`"version":1,"version":1`), 1), bytes.Replace(raw, []byte(`"version":1`), []byte(`"unknown":1,"version":1`), 1)} {
		if _, e = Decode(bad); e == nil {
			t.Fatal("accepted noncanonical")
		}
	}
	got.Summary.VariancePaise = "999"
	corrected, e := Compute(got, i, p)
	if e != nil || corrected.Summary.VariancePaise != "600" {
		t.Fatal("did not recompute", e)
	}
}
func TestMissingAvailableAndEmpty(t *testing.T) {
	m, i, _ := modelFixture(t)
	m.Selection.PaymentSourceID = ""
	m.Selection.PaymentManifestSHA256 = ""
	m.Selection.MissingInput = true
	got, e := Compute(m, i, nil)
	if e != nil || got.Run != nil || got.Summary != nil || got.ExceptionCount != nil || got.Status != "missing_input" {
		t.Fatal(got, e)
	}
	if _, e = Compute(m, nil, nil); e == nil {
		t.Fatal("available source omitted")
	}
	m, i, p := modelFixture(t)
	i.Rows = []finance.SourceRow{}
	p.Rows = []finance.SourceRow{}
	ib, _ := finance.EncodeSource(*i)
	pb, _ := finance.EncodeSource(*p)
	m.Selection.InvoiceManifestSHA256 = finance.Digest(ib)
	m.Selection.PaymentManifestSHA256 = finance.Digest(pb)
	got, e = Compute(m, i, p)
	if e != nil || got.Summary.DuePaise != "0" || got.ExceptionCount == nil || *got.ExceptionCount != 0 {
		t.Fatal(got, e)
	}
}
func TestMetadataAndSourceBindings(t *testing.T) {
	base, i, p := modelFixture(t)
	for name, change := range map[string]func(*Manifest){"parent": func(m *Manifest) { m.Version = 2 }, "timezone": func(m *Manifest) { m.IssuedAt = m.IssuedAt.In(time.FixedZone("offset", 3600)) }, "watermark": func(m *Manifest) { m.Selection.WatermarkSequence = 1 }, "period": func(m *Manifest) { m.Period.To = "2027-01-02" }, "digest": func(m *Manifest) { m.Selection.InvoiceManifestSHA256 = finance.Digest(nil) }, "missing": func(m *Manifest) { m.Selection.MissingInput = true }, "request": func(m *Manifest) { m.RequestID = "" }} {
		t.Run(name, func(t *testing.T) {
			m := base
			change(&m)
			if _, e := Compute(m, i, p); e == nil {
				t.Fatal("accepted corrupt metadata")
			}
		})
	}
}
func TestFinalSupportedPeriodAndCivilTimezone(t *testing.T) {
	for _, from := range []string{"9999-12-20", "2026-01-05"} {
		m, i, p := modelFixture(t)
		period, e := finance.PeriodAt(finance.PeriodSpec{Kind: "week", Timezone: "Asia/Kolkata"}, from)
		if e != nil {
			t.Fatal(e)
		}
		m.Period = period
		m.Selection.CapturedAt = period.CloseAt.UTC()
		m.IssuedAt = period.CloseAt.UTC()
		got, e := Compute(m, i, p)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := Encode(got)
		if _, e := Decode(raw); e != nil {
			t.Fatal(e)
		}
	}
}

func TestValidateCommand(t *testing.T) {
	for _, tc := range []struct {
		name, request, reason string
		amend, valid          bool
	}{
		{"initial", "request", "", false, true}, {"amend", "request", "Reason", true, true},
		{"request_limit", strings.Repeat("r", 128), "", false, true}, {"reason_limit", "request", strings.Repeat("r", 2000), true, true},
		{"initial_reason", "request", "Reason", false, false}, {"empty_request", "", "", false, false},
		{"empty_amend_reason", "request", "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidateCommand(tc.request, tc.reason, tc.amend); (got == nil) != tc.valid {
				t.Fatalf("got %v; valid=%v", got, tc.valid)
			}
		})
	}
	for name, bad := range map[string]string{"whitespace": " ", "leading": " value", "trailing": "value ", "control": "a\nb", "C1": "a\u0085b", "invalid_utf8": string([]byte{0xff})} {
		t.Run(name, func(t *testing.T) {
			if ValidateCommand(bad, "", false) == nil {
				t.Fatal("accepted invalid request")
			}
			if ValidateCommand("request", bad, true) == nil {
				t.Fatal("accepted invalid reason")
			}
		})
	}
	if ValidateCommand(strings.Repeat("r", 129), "", false) == nil {
		t.Fatal("oversize request accepted")
	}
	if ValidateCommand("request", strings.Repeat("r", 2001), true) == nil {
		t.Fatal("oversize reason accepted")
	}
}
