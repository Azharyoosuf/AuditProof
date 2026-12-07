package finance

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func vector(t *testing.T, kind string) Document {
	t.Helper()
	b, e := os.ReadFile("testdata/" + kind + ".json")
	if e != nil {
		t.Fatal(e)
	}
	d, e := Decode(b)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func ptr(s string) *string { return &s }
func TestLiteralVectors(t *testing.T) {
	original, err := os.ReadFile("testdata/source.csv")
	if err != nil {
		t.Fatal(err)
	}
	if Digest(original) != vector(t, "source").Source.OriginalSHA256 {
		t.Fatal("literal raw source binding")
	}
	b, e := os.ReadFile("testdata/sha256.json")
	if e != nil {
		t.Fatal(e)
	}
	var sums map[string]struct {
		SHA256  string `json:"sha256"`
		Request string `json:"request_sha256"`
	}
	if e = json.Unmarshal(b, &sums); e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"source", "run", "review"} {
		t.Run(kind, func(t *testing.T) {
			d := vector(t, kind)
			if d.Kind != kind || d.TenantID != "tenant-a" {
				t.Fatal("document metadata")
			}
			if Digest(d.Canonical) != sums[kind].SHA256 {
				t.Fatal("literal document digest")
			}
			r := RequestDigest(d)
			if hex.EncodeToString(r[:]) != sums[kind].Request {
				t.Fatal("literal request digest")
			}
			var encoded []byte
			switch kind {
			case "source":
				encoded, e = EncodeSource(*d.Source)
			case "run":
				encoded, e = EncodeRun(*d.Run)
			case "review":
				encoded, e = EncodeReview(*d.Review)
			}
			if e != nil || !bytes.Equal(encoded, d.Canonical) {
				t.Fatal("literal encoding", e)
			}
			// Changing a generated ID preserves request identity, while attribution
			// remains semantic. Full manifest digest commits both fields.
			changed := bytes.Replace(d.Canonical, []byte(`"id":"00000000-0000-4000-8000-`), []byte(`"id":"10000000-0000-4000-8000-`), 1)
			other, e := Decode(changed)
			if e != nil {
				t.Fatal(e)
			}
			if RequestDigest(other) != r || Digest(changed) == Digest(d.Canonical) {
				t.Fatal("generated ID identity")
			}
			changed = bytes.Replace(d.Canonical, []byte(`"principal_id":"`), []byte(`"principal_id":"other-`), 1)
			other, e = Decode(changed)
			if e != nil {
				t.Fatal(e)
			}
			if RequestDigest(other) == r {
				t.Fatal("attribution not bound")
			}
		})
	}
}

func TestStrictDecode(t *testing.T) {
	d := vector(t, "source")
	b := d.Canonical
	cases := map[string][]byte{
		"leading whitespace": append([]byte(" "), b...), "trailing whitespace": append(append([]byte{}, b...), '\n'),
		"trailing data": append(append([]byte{}, b...), []byte(`{}`)...), "unknown": bytes.Replace(b, []byte(`"format":`), []byte(`"extra":0,"format":`), 1),
		"duplicate":            bytes.Replace(b, []byte(`"tenant_id":"tenant-a"`), []byte(`"tenant_id":"tenant-a","tenant_id":"tenant-a"`), 1),
		"case folded key":      bytes.Replace(b, []byte(`"tenant_id"`), []byte(`"TENANT_ID"`), 1),
		"missing empty key":    bytes.Replace(b, []byte(`"payment_id":"",`), nil, 1),
		"integer exponent":     bytes.Replace(b, []byte(`"ordinal":1`), []byte(`"ordinal":1e0`), 1),
		"alternative escaping": bytes.Replace(b, []byte(`tenant-a`), []byte(`tenant-\u0061`), 1),
		"invalid UTF8":         bytes.Replace(b, []byte(`tenant-a`), []byte{'t', 0xff}, 1),
		"surrogate":            bytes.Replace(b, []byte(`tenant-a`), []byte(`tenant-\ud800`), 1),
		"oversize":             bytes.Repeat([]byte(" "), MaxManifestBytes+1),
	}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			if _, e := Decode(bad); !errors.Is(e, ErrInvalid) {
				t.Fatal("accepted invalid JSON", e)
			}
		})
	}
	for _, kind := range []string{"source", "run"} {
		d := vector(t, kind)
		bad := bytes.Replace(d.Canonical, []byte(`"rows":[`), []byte(`"rows":null,"discard":[`), 1)
		if _, e := Decode(bad); e == nil {
			t.Fatal("null rows")
		}
	}
}

func TestSourceValidation(t *testing.T) {
	base := *vector(t, "source").Source
	cases := map[string]func(*Source){
		"format": func(s *Source) { s.Format = "v2" }, "tenant": func(s *Source) { s.TenantID = "a\nb" }, "principal": func(s *Source) { s.PrincipalID = "" }, "zero UUID": func(s *Source) { s.ID = strings.Repeat("0", 8) + "-0000-0000-0000-000000000000" },
		"uppercase UUID": func(s *Source) { s.ID = "ABCDEF00-0000-4000-8000-000000000001" }, "digest": func(s *Source) { s.OriginalSHA256 = strings.Repeat("A", 64) }, "parser": func(s *Source) { s.ParserVersion = "csv-v2" },
		"ordinal": func(s *Source) { s.Rows[0].Ordinal = 2 }, "ID grammar": func(s *Source) { s.Rows[0].InvoiceID = "I 1" }, "ID bound": func(s *Source) { s.Rows[0].PartyID = strings.Repeat("x", 65) }, "invoice payment ID": func(s *Source) { s.Rows[0].PaymentID = "P1" }, "mismatched paise": func(s *Source) { s.Rows[0].AmountPaise = "101" },
		"row count": func(s *Source) { s.Rows = make([]SourceRow, 1001) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s := base
			s.Rows = append([]SourceRow{}, base.Rows...)
			change(&s)
			if _, e := EncodeSource(s); e == nil {
				t.Fatal("accepted invalid source")
			}
		})
	}
	for _, bad := range []string{"0", "0.00", "-1", "+1", "01", "1.", "1.001", "1e2", " 1", "1000000000000", "999999999999.999"} {
		s := base
		s.Rows = append([]SourceRow{}, base.Rows...)
		s.Rows[0].OriginalAmount = bad
		if _, e := EncodeSource(s); e == nil {
			t.Fatalf("amount %q", bad)
		}
	}
	for _, bad := range []string{"1899-12-31", "2026-02-29", "1900-02-29", "2026-1-01", "10000-01-01"} {
		s := base
		s.Rows = append([]SourceRow{}, base.Rows...)
		s.Rows[0].Date = bad
		if _, e := EncodeSource(s); e == nil {
			t.Fatalf("date %q", bad)
		}
	}
	for _, pair := range [][2]string{{"1", "100"}, {"1.0", "100"}, {"0.01", "1"}, {"999999999999.99", "99999999999999"}} {
		s := base
		s.Rows = append([]SourceRow{}, base.Rows...)
		s.Rows[0].OriginalAmount = pair[0]
		s.Rows[0].AmountPaise = pair[1]
		s.Rows[0].Date = "2000-02-29"
		if _, e := EncodeSource(s); e != nil {
			t.Fatal(pair, e)
		}
	}
	s := base
	s.Rows = nil
	b, e := EncodeSource(s)
	if e != nil || !bytes.Contains(b, []byte(`"rows":[]`)) {
		t.Fatal("empty array", e)
	}
	s = base
	s.Rows = make([]SourceRow, 1000)
	for i := range s.Rows {
		s.Rows[i] = base.Rows[0]
		s.Rows[i].Ordinal = i + 1
		s.Rows[i].OriginalAmount = "999999999999.99"
		s.Rows[i].AmountPaise = "99999999999999"
	}
	if _, e := EncodeSource(s); e != nil {
		t.Fatal("maximum total and duplicate business IDs", e)
	}
	s = base
	s.SourceType = "payment"
	s.Rows = append([]SourceRow{}, base.Rows...)
	s.Rows[0].PaymentID = "P1"
	s.Rows[0].InvoiceID = ""
	if _, e := EncodeSource(s); e != nil {
		t.Fatal("unallocated payment", e)
	}
}

func TestRunValidation(t *testing.T) {
	base := *vector(t, "run").Run
	cases := map[string]func(*Run){
		"window": func(r *Run) { r.InvoiceTo = r.InvoiceFrom }, "cutoff": func(r *Run) { r.PaymentsBefore = r.InvoiceFrom }, "same sources": func(r *Run) { r.PaymentSourceID = r.InvoiceSourceID }, "rules": func(r *Run) { r.RuleVersion = "v2" }, "row cap": func(r *Run) { r.Rows = make([]ResultRow, 2001) },
		"ordinal": func(r *Run) { r.Rows[0].Ordinal = 2 }, "order": func(r *Run) { r.Rows[0], r.Rows[1] = r.Rows[1], r.Rows[0] }, "flags": func(r *Run) { r.Rows[0].Flags = []string{"unknown"} }, "duplicate flags": func(r *Run) { r.Rows[0].Flags = []string{"pre_invoice_payment", "pre_invoice_payment"} },
		"null invoice": func(r *Run) { r.Rows[0].DuePaise = nil }, "variance": func(r *Run) { r.Rows[0].VariancePaise = ptr("71") }, "status": func(r *Run) { r.Rows[0].Status = "exact" }, "noncanonical paise": func(r *Run) { r.Rows[0].DuePaise = ptr("0100") }, "overflow": func(r *Run) { r.Rows[0].DuePaise = ptr("9223372036854775808") }, "negative zero": func(r *Run) { r.Rows[0].AppliedPaise = ptr("-0") },
		"payment due": func(r *Run) { r.Rows[1].DuePaise = ptr("30") }, "excluded applied": func(r *Run) { r.Rows[1].Status = "excluded_cutoff" }, "payment null": func(r *Run) { r.Rows[1].AppliedPaise = nil },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := base
			r.Rows = append([]ResultRow{}, base.Rows...)
			change(&r)
			if _, e := EncodeRun(r); e == nil {
				t.Fatal("accepted invalid run")
			}
		})
	}
	for _, status := range []string{"duplicate", "excluded_cutoff", "unallocated", "unmatched", "ambiguous", "out_of_scope"} {
		r := base
		r.Rows = append([]ResultRow{}, base.Rows...)
		r.Rows[1].Status = status
		r.Rows[1].AppliedPaise = ptr("0")
		if _, e := EncodeRun(r); e != nil {
			t.Fatal(status, e)
		}
	}
	for _, status := range []string{"ambiguous", "out_of_scope"} {
		r := base
		r.Rows = append([]ResultRow{}, base.Rows...)
		r.Rows[0].Status = status
		r.Rows[0].DuePaise = nil
		r.Rows[0].AppliedPaise = nil
		r.Rows[0].VariancePaise = nil
		if _, e := EncodeRun(r); e != nil {
			t.Fatal(status, e)
		}
	}
	r := base
	r.Rows = append([]ResultRow{}, base.Rows...)
	r.Rows[0].Flags = nil
	b, e := EncodeRun(r)
	if e != nil || bytes.Contains(b, []byte(`"flags":null`)) || r.Rows[0].Flags != nil {
		t.Fatal("flags normalization mutates caller", e)
	}
}

func TestReviewValidation(t *testing.T) {
	base := *vector(t, "review").Review
	cases := map[string]func(*Review){"reason cap": func(r *Review) { r.Reason = strings.Repeat("é", 1001) }, "reason control": func(r *Review) { r.Reason = "bad\ntext" }, "reason empty": func(r *Review) { r.Reason = "" }, "previous": func(r *Review) { r.PreviousSHA256 = "bad" }, "target": func(r *Review) { r.Ordinal = 1 }, "note decision": func(r *Review) { r.Decision = "reviewed" }, "disposition ref": func(r *Review) { r.Kind = "disposition"; r.Decision = "reviewed" }, "kind": func(r *Review) { r.Kind = "approval" }}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := base
			change(&r)
			if _, e := EncodeReview(r); e == nil {
				t.Fatal("accepted invalid review")
			}
		})
	}
	for _, kind := range []string{"note", "proposal", "disposition"} {
		for _, row := range []bool{false, true} {
			r := base
			r.Kind = kind
			r.Reason = strings.Repeat("é", 1000)
			if row {
				r.SourceType = "invoice"
				r.Ordinal = 1000
			}
			if kind == "disposition" {
				r.ProposalID = "00000000-0000-4000-8000-000000000099"
				r.Decision = "reviewed"
			}
			if _, e := EncodeReview(r); e != nil {
				t.Fatal(kind, row, e)
			}
		}
	}
}

func TestCanonicalArraysAndEscaping(t *testing.T) {
	s := *vector(t, "source").Source
	s.Rows = nil
	b, e := EncodeSource(s)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Decode(bytes.Replace(b, []byte(`"rows":[]`), []byte(`"rows":null`), 1)); e == nil {
		t.Fatal("accepted null rows")
	}
	r := *vector(t, "run").Run
	if _, e = Decode(bytes.Replace(vector(t, "run").Canonical, []byte(`"flags":[]`), []byte(`"flags":null`), 1)); e == nil {
		t.Fatal("accepted null flags")
	}
	r.Rows = nil
	b, e = EncodeRun(r)
	if e != nil || !bytes.Contains(b, []byte(`"rows":[]`)) {
		t.Fatal("empty run", e)
	}
	review := *vector(t, "review").Review
	review.Reason = "  <é> & \u2028  "
	b, e = EncodeReview(review)
	if e != nil {
		t.Fatal(e)
	}
	d, e := Decode(b)
	if e != nil || d.Review.Reason != review.Reason {
		t.Fatal("preserved UTF8 reason", e)
	}
	if !bytes.Contains(b, []byte(`\u003c`)) || !bytes.Contains(b, []byte(`\u2028`)) {
		t.Fatal("Go versioned escaping")
	}
}

func TestRunRowAndAggregateBounds(t *testing.T) {
	r := *vector(t, "run").Run
	r.Rows = make([]ResultRow, 2000)
	for i := 0; i < 1000; i++ {
		r.Rows[i] = ResultRow{SourceType: "invoice", Ordinal: i + 1, Status: "unpaid", DuePaise: ptr("99999999999999"), AppliedPaise: ptr("0"), VariancePaise: ptr("99999999999999"), Flags: []string{}}
		r.Rows[1000+i] = ResultRow{SourceType: "payment", Ordinal: i + 1, Status: "applied", AppliedPaise: ptr("99999999999999"), Flags: []string{}}
	}
	if _, e := EncodeRun(r); e != nil {
		t.Fatal("maximum row/amount bounds", e)
	}
	r.Rows = r.Rows[:2]
	for i := range r.Rows {
		r.Rows[i].Status = "overpaid"
		r.Rows[i].AppliedPaise = ptr("99999999999999000")
		r.Rows[i].VariancePaise = ptr("-99900000000000001")
	}
	// Use exact per-row differences: both are individually representable but
	// their combined applied amount exceeds the selected-source workload bound.
	r.Rows[0].VariancePaise = ptr("-99899999999999001")
	r.Rows[1].VariancePaise = ptr("-99899999999999001")
	if _, e := EncodeRun(r); e == nil {
		t.Fatal("accepted excessive aggregate applied amount")
	}
}
