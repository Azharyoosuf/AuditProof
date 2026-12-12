package finance

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

const invoiceHeader = "invoice_id,party_id,invoice_date,amount,currency"
const paymentHeader = "payment_id,invoice_id,party_id,payment_date,amount,currency"
const invoiceRecord = "Inv-1,Sup/1,2026-01-05,1.0,INR"

func hasImportCode(p ImportPreview, code string) bool {
	for _, e := range p.Errors {
		if e.Code == code {
			return true
		}
	}
	return false
}

func TestParseCSVOriginalAndExactAmounts(t *testing.T) {
	for _, newline := range []string{"\n", "\r\n"} {
		for _, bom := range []string{"", "\xef\xbb\xbf"} {
			for _, terminal := range []string{"", newline} {
				original := []byte(bom + invoiceHeader + newline + "\"Inv-1\",Sup/1,2026-01-05,0.10,INR" + newline + "Inv-2,Sup/1,2026-01-05,0.20,INR" + terminal)
				before := bytes.Clone(original)
				p := ParseCSV("invoice", original)
				if !p.Valid || p.TotalPaise != "30" || p.RowCount != 2 || p.ErrorCount != 0 || p.ParserVersion != "csv-v1" || p.OriginalSHA256 != Digest(before) || !bytes.Equal(original, before) {
					t.Fatalf("unexpected preview: %+v", p)
				}
				want := SourceRow{Ordinal: 1, InvoiceID: "Inv-1", PartyID: "Sup/1", Date: "2026-01-05", OriginalAmount: "0.10", AmountPaise: "10"}
				if !reflect.DeepEqual(p.Rows[0], want) || p.Rows[1].AmountPaise != "20" {
					t.Fatalf("unexpected normalized rows: %+v", p.Rows)
				}
			}
		}
	}
}

func TestParseCSVHeaderAndStructure(t *testing.T) {
	cases := []struct{ name, kind, input, code string }{
		{"unknown_kind", "Invoice", invoiceHeader, "invalid_source_type"},
		{"empty", "invoice", "", "blank_record"},
		{"wrong_kind_header", "payment", invoiceHeader, "invalid_header"},
		{"header_order", "invoice", "party_id,invoice_id,invoice_date,amount,currency", "invalid_header"},
		{"duplicate_header", "invoice", "invoice_id,invoice_id,invoice_date,amount,currency", "invalid_header"},
		{"extra_header", "invoice", invoiceHeader + ",extra", "invalid_header"},
		{"header_space", "invoice", " " + invoiceHeader, "invalid_header"},
		{"comment", "invoice", "#comment\n" + invoiceHeader, "invalid_header"},
		{"blank_after_header", "invoice", invoiceHeader + "\n\n", "blank_record"},
		{"blank_between", "invoice", invoiceHeader + "\n\n" + invoiceRecord, "blank_record"},
		{"blank_tail", "invoice", invoiceHeader + "\n" + invoiceRecord + "\n\n", "blank_record"},
		{"blank_crlf_tail", "invoice", invoiceHeader + "\r\n" + invoiceRecord + "\r\n\r\n", "blank_record"},
		{"too_few", "invoice", invoiceHeader + "\nI,P,2026-01-01,1", "field_count"},
		{"too_many", "invoice", invoiceHeader + "\n" + invoiceRecord + ",INR", "field_count"},
		{"bare_quote", "invoice", invoiceHeader + "\nI\"x,P,2026-01-01,1,INR", "invalid_csv"},
		{"open_quote", "invoice", invoiceHeader + "\n\"I,P,2026-01-01,1,INR", "invalid_csv"},
		{"quoted_newline", "invoice", invoiceHeader + "\n\"I\nx\",P,2026-01-01,1,INR", "invalid_csv"},
		{"quoted_crlf", "invoice", invoiceHeader + "\n\"I\r\nx\",P,2026-01-01,1,INR", "invalid_csv"},
		{"bare_cr", "invoice", invoiceHeader + "\n" + invoiceRecord + "\r", "invalid_line_break"},
		{"embedded_cr", "invoice", invoiceHeader + "\nI\rx,P,2026-01-01,1,INR", "invalid_line_break"},
		{"invalid_utf8", "invoice", invoiceHeader + "\nI\xff,P,2026-01-01,1,INR", "invalid_utf8"},
		{"tab", "invoice", invoiceHeader + "\nI\tx,P,2026-01-01,1,INR", "control_character"},
		{"nul", "invoice", invoiceHeader + "\nI\x00x,P,2026-01-01,1,INR", "control_character"},
		{"unicode_control", "invoice", invoiceHeader + "\nI\u0085x,P,2026-01-01,1,INR", "control_character"},
		{"late_bom", "invoice", invoiceHeader + "\n\ufeffI,P,2026-01-01,1,INR", "invalid_id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := ParseCSV(tc.kind, []byte(tc.input))
			if p.Valid || p.Rows == nil || p.Errors == nil || !hasImportCode(p, tc.code) || p.OriginalSHA256 != Digest([]byte(tc.input)) {
				t.Fatalf("unexpected preview: %+v", p)
			}
		})
	}
	for _, kind := range []string{"invoice", "payment"} {
		header := invoiceHeader
		if kind == "payment" {
			header = paymentHeader
		}
		for _, suffix := range []string{"", "\n", "\r\n"} {
			p := ParseCSV(kind, []byte(header+suffix))
			if !p.Valid || p.Rows == nil || len(p.Rows) != 0 || p.RowCount != 0 || p.TotalPaise != "0" {
				t.Fatalf("invalid empty dataset: %+v", p)
			}
		}
	}
}

func TestParseCSVFieldRules(t *testing.T) {
	cases := []struct {
		name  string
		index int
		value string
		valid bool
	}{
		{"id_min", 0, "A", true}, {"id_max", 0, strings.Repeat("A", 64), true},
		{"id_long", 0, strings.Repeat("A", 65), false}, {"id_empty", 0, "", false},
		{"id_space", 0, " A", false}, {"id_unicode", 0, "日本", false},
		{"id_punctuation_first", 0, "-A", false}, {"id_grammar", 0, "A_./-09", true},
		{"party_required", 1, "", false},
		{"min_date", 2, "1900-01-01", true}, {"max_date", 2, "9999-12-31", true},
		{"early_date", 2, "1899-12-31", false}, {"big_year", 2, "10000-01-01", false},
		{"leap", 2, "2000-02-29", true}, {"century_not_leap", 2, "1900-02-29", false},
		{"bad_day", 2, "2026-02-29", false}, {"short_month", 2, "2026-1-01", false},
		{"date_time", 2, "2026-01-01T00:00:00Z", false},
		{"amount_integer", 3, "1", true}, {"amount_one_decimal", 3, "1.0", true},
		{"amount_two_decimal", 3, "1.00", true}, {"amount_min", 3, "0.01", true},
		{"amount_max", 3, "999999999999.99", true}, {"amount_above_max", 3, "1000000000000", false},
		{"zero", 3, "0", false}, {"zero_decimal", 3, "0.00", false},
		{"negative", 3, "-1", false}, {"positive_sign", 3, "+1", false},
		{"leading_zero", 3, "01", false}, {"fraction", 3, ".1", false},
		{"trailing_decimal", 3, "1.", false}, {"precision", 3, "0.001", false},
		{"exponent", 3, "1e2", false}, {"amount_space", 3, "1 ", false},
		{"currency_case", 4, "inr", false}, {"currency_other", 4, "USD", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fields := strings.Split(invoiceRecord, ",")
			fields[tc.index] = tc.value
			p := ParseCSV("invoice", []byte(invoiceHeader+"\n"+strings.Join(fields, ",")))
			if p.Valid != tc.valid || (tc.valid && len(p.Rows) != 1) || (!tc.valid && len(p.Rows) != 0) {
				t.Fatalf("unexpected preview: %+v", p)
			}
		})
	}
	for _, value := range []string{"\"1,000\"", "\"1\"\"0\""} {
		p := ParseCSV("invoice", []byte(invoiceHeader+"\nI,P,2026-01-01,"+value+",INR"))
		if p.Valid || !hasImportCode(p, "invalid_amount") {
			t.Fatalf("quoted invalid money: %+v", p)
		}
	}
}

func TestParseCSVLimitsAndErrorBound(t *testing.T) {
	for _, n := range []int{128, 129} {
		p := ParseCSV("invoice", []byte(invoiceHeader+"\n"+strings.Repeat("A", n)+",P,2026-01-01,1,INR"))
		if p.Valid || hasImportCode(p, "field_too_long") != (n > 128) {
			t.Fatalf("decoded field boundary %d: %+v", n, p)
		}
	}
	// Decoded bytes, rather than rune count or encoded CSV quote bytes.
	for _, value := range []string{strings.Repeat("é", 65), strings.Repeat(`""`, 129)} {
		p := ParseCSV("invoice", []byte(invoiceHeader+"\n\""+value+"\",P,2026-01-01,1,INR"))
		if !hasImportCode(p, "field_too_long") {
			t.Fatalf("decoded field bytes: %+v", p)
		}
	}
	for _, n := range []int{MaxOriginalBytes, MaxOriginalBytes + 1} {
		p := ParseCSV("invoice", bytes.Repeat([]byte{'x'}, n))
		if p.Valid || hasImportCode(p, "file_too_large") != (n > MaxOriginalBytes) {
			t.Fatalf("file boundary %d: %+v", n, p)
		}
	}
	for _, n := range []int{1000, 1001} {
		p := ParseCSV("invoice", []byte(invoiceHeader+"\n"+strings.Repeat("I,P,2026-01-01,999999999999.99,INR\n", n)))
		if p.Valid != (n == 1000) || p.RowCount != n || len(p.Rows) != 1000 || p.TotalPaise != "99999999999999000" || p.DuplicateCount != 999 {
			t.Fatalf("row/total boundary %d: %+v", n, p)
		}
	}
	p := ParseCSV("invoice", []byte(invoiceHeader+"\n"+strings.Repeat("SECRET,SECRET,invalid,0,USD\n", 50)))
	if p.Valid || p.ErrorCount != 150 || len(p.Errors) != 100 || p.RowCount != 50 || len(p.Rows) != 0 || p.TotalPaise != "0" {
		t.Fatalf("unbounded or inaccurate errors: %+v", p)
	}
	b, err := json.Marshal(p.Errors)
	if err != nil || bytes.Contains(b, []byte("SECRET")) || bytes.Contains(b, []byte("USD")) {
		t.Fatalf("error value disclosure: %s, %v", b, err)
	}
	if p.Errors[0] != (ImportError{Row: 2, Field: "invoice_date", Code: "invalid_date"}) {
		t.Fatalf("error provenance: %+v", p.Errors[0])
	}
}

func TestParseCSVDuplicatesAndProvenance(t *testing.T) {
	p := ParseCSV("invoice", []byte(invoiceHeader+"\n"+invoiceRecord+"\n"+invoiceRecord+"\nInv-1,Other,2026-01-05,1,INR\ninv-1,Sup/1,2026-01-05,1,INR"))
	if !p.Valid || p.DuplicateCount != 1 || len(p.Rows) != 4 || p.Rows[3].InvoiceID != "inv-1" {
		t.Fatalf("invoice identity preservation: %+v", p)
	}
	p = ParseCSV("payment", []byte(paymentHeader+"\nPay-1,,Party,2026-01-01,1,INR\nPay-1,Inv,Other,2026-01-01,2,INR\npay-1,Inv,Party,2026-01-01,3,INR"))
	if !p.Valid || p.DuplicateCount != 1 || p.Rows[0].InvoiceID != "" || p.Rows[0].PaymentID != "Pay-1" || p.TotalPaise != "600" {
		t.Fatalf("payment identities: %+v", p)
	}
	p = ParseCSV("invoice", []byte(invoiceHeader+"\nI,P,2026-01-01,0,INR\n"+invoiceRecord))
	if p.Valid || len(p.Rows) != 1 || p.Rows[0].Ordinal != 2 || p.RowCount != 2 {
		t.Fatalf("invalid record must retain later provenance: %+v", p)
	}
}

func TestParseCSVOriginalFixturesRemainManifestCompatible(t *testing.T) {
	cases := []struct {
		kind, path, total string
		count, duplicates int
	}{
		{"invoice", "../../docs/evidence/finance/invoices.csv", "125030", 14, 1},
		{"payment", "../../docs/evidence/finance/payments.csv", "123530", 17, 2},
		{"invoice", "testdata/source.csv", "100", 1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			original, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			before := bytes.Clone(original)
			p := ParseCSV(tc.kind, original)
			if !p.Valid || p.RowCount != tc.count || p.DuplicateCount != tc.duplicates || p.TotalPaise != tc.total || p.OriginalSHA256 != Digest(before) || !bytes.Equal(original, before) {
				t.Fatalf("literal fixture preview: %+v", p)
			}
			s := Source{Format: SourceFormat, TenantID: "tenant", ID: "01900000-0000-7000-8000-000000000001", PrincipalID: "principal", SourceType: tc.kind, ParserVersion: p.ParserVersion, OriginalSHA256: p.OriginalSHA256, Rows: p.Rows}
			encoded, err := EncodeSource(s)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Decode(encoded); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func FuzzParseCSV(f *testing.F) {
	for _, seed := range []string{invoiceHeader, invoiceHeader + "\n" + invoiceRecord, invoiceHeader + "\n\n", paymentHeader + "\nP,,S,2026-01-01,1,INR"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		p := ParseCSV("invoice", []byte(input))
		if p.Rows == nil || p.Errors == nil || len(p.Errors) > 100 || p.ErrorCount < len(p.Errors) || len(p.Rows) > MaxSourceRows || p.Valid != (p.ErrorCount == 0) {
			t.Fatal("preview invariant violation")
		}
		if p.Valid {
			for i, row := range p.Rows {
				if row.Ordinal != i+1 {
					t.Fatalf("ordinal %d", row.Ordinal)
				}
			}
		}
	})
}
