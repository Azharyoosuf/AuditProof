// Package finance defines immutable, versioned financial storage manifests.
// It validates supplied internal row assertions; it does not parse CSV, match
// payments, authenticate principals, or prove the truth of source assertions.
package finance

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	SourceFormat     = "auditproof-finance-source-v1"
	RunFormat        = "auditproof-finance-run-v1"
	ReviewFormat     = "auditproof-finance-review-v1"
	MaxManifestBytes = 2 << 20
	// MaxOriginalBytes is an ingestion/storage boundary, not a CSV parser.
	MaxOriginalBytes       = 1 << 20
	MaxSourceRows          = 1000
	MaxResultRows          = 2000
	MaxAmountPaise   int64 = 99999999999999
	MaxTotalPaise    int64 = MaxAmountPaise * MaxSourceRows
)

var ErrInvalid = errors.New("invalid financial manifest")

type SourceRow struct {
	Ordinal        int    `json:"ordinal"`
	InvoiceID      string `json:"invoice_id"`
	PaymentID      string `json:"payment_id"`
	PartyID        string `json:"party_id"`
	Date           string `json:"date"`
	OriginalAmount string `json:"original_amount"`
	AmountPaise    string `json:"amount_paise"`
}
type Source struct {
	Format         string      `json:"format"`
	TenantID       string      `json:"tenant_id"`
	ID             string      `json:"id"`
	PrincipalID    string      `json:"principal_id"`
	SourceType     string      `json:"source_type"`
	ParserVersion  string      `json:"parser_version"`
	OriginalSHA256 string      `json:"original_sha256"`
	Rows           []SourceRow `json:"rows"`
}
type ResultRow struct {
	SourceType    string   `json:"source_type"`
	Ordinal       int      `json:"ordinal"`
	Status        string   `json:"status"`
	DuePaise      *string  `json:"due_paise"`
	AppliedPaise  *string  `json:"applied_paise"`
	VariancePaise *string  `json:"variance_paise"`
	Flags         []string `json:"flags"`
}
type Run struct {
	Format                string      `json:"format"`
	TenantID              string      `json:"tenant_id"`
	ID                    string      `json:"id"`
	PrincipalID           string      `json:"principal_id"`
	InvoiceSourceID       string      `json:"invoice_source_id"`
	PaymentSourceID       string      `json:"payment_source_id"`
	InvoiceManifestSHA256 string      `json:"invoice_manifest_sha256"`
	PaymentManifestSHA256 string      `json:"payment_manifest_sha256"`
	InvoiceFrom           string      `json:"invoice_from"`
	InvoiceTo             string      `json:"invoice_to"`
	PaymentsBefore        string      `json:"payments_before"`
	RuleVersion           string      `json:"rule_version"`
	Rows                  []ResultRow `json:"rows"`
}
type Review struct {
	Format         string `json:"format"`
	TenantID       string `json:"tenant_id"`
	ID             string `json:"id"`
	PrincipalID    string `json:"principal_id"`
	RunID          string `json:"run_id"`
	PreviousSHA256 string `json:"previous_sha256"`
	Kind           string `json:"kind"`
	ProposalID     string `json:"proposal_id"`
	SourceType     string `json:"source_type"`
	Ordinal        int    `json:"ordinal"`
	Decision       string `json:"decision"`
	Reason         string `json:"reason"`
}
type Document struct {
	Kind, TenantID, ID, PrincipalID string
	Canonical                       []byte
	Source                          *Source
	Run                             *Run
	Review                          *Review
}

var businessID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)
var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)
var decimal = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,2})?$`)
var integer = regexp.MustCompile(`^(0|-?[1-9][0-9]{0,16})$`)

func invalid(what string) error { return fmt.Errorf("%w: %s", ErrInvalid, what) }
func validUUID(s string) bool {
	return uuid.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
}
func text(s string, max int) bool {
	if s == "" || len(s) > max || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func reason(s string) bool {
	if len(s) > 2000 || !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func identity(format, want, tenant, id, principal string) error {
	if format != want || !text(tenant, 128) || !validUUID(id) || !text(principal, 128) {
		return invalid("format or identity")
	}
	return nil
}
func date(s string) bool {
	t, e := time.Parse("2006-01-02", s)
	return e == nil && t.Year() >= 1900 && t.Format("2006-01-02") == s
}
func amount(s string) (int64, bool) {
	if !decimal.MatchString(s) {
		return 0, false
	}
	parts := strings.Split(s, ".")
	n, _ := strconv.ParseInt(parts[0], 10, 64)
	n *= 100
	if len(parts) == 2 {
		f := parts[1]
		if len(f) == 1 {
			f += "0"
		}
		v, _ := strconv.ParseInt(f, 10, 64)
		n += v
	}
	return n, n > 0 && n <= MaxAmountPaise
}
func paise(s *string) (int64, bool) {
	if s == nil || !integer.MatchString(*s) {
		return 0, false
	}
	n, e := strconv.ParseInt(*s, 10, 64)
	return n, e == nil && n >= -MaxTotalPaise && n <= MaxTotalPaise
}
func marshal(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil || len(b) > MaxManifestBytes {
		return nil, invalid("encoding or manifest size")
	}
	return b, nil
}

func EncodeSource(s Source) ([]byte, error) {
	if s.Rows == nil {
		s.Rows = []SourceRow{}
	}
	if e := identity(s.Format, SourceFormat, s.TenantID, s.ID, s.PrincipalID); e != nil {
		return nil, e
	}
	if (s.SourceType != "invoice" && s.SourceType != "payment") || s.ParserVersion != "csv-v1" || !digest.MatchString(s.OriginalSHA256) || s.Rows == nil || len(s.Rows) > MaxSourceRows {
		return nil, invalid("source metadata")
	}
	var total int64
	for i, r := range s.Rows {
		n, ok := amount(r.OriginalAmount)
		if r.Ordinal != i+1 || !businessID.MatchString(r.PartyID) || !date(r.Date) || !ok || r.AmountPaise != strconv.FormatInt(n, 10) {
			return nil, invalid("source row")
		}
		if s.SourceType == "invoice" {
			if !businessID.MatchString(r.InvoiceID) || r.PaymentID != "" {
				return nil, invalid("invoice identity")
			}
		} else if !businessID.MatchString(r.PaymentID) || (r.InvoiceID != "" && !businessID.MatchString(r.InvoiceID)) {
			return nil, invalid("payment identity")
		}
		if total > MaxTotalPaise-n {
			return nil, invalid("source total")
		}
		total += n
	}
	return marshal(s)
}

func EncodeRun(r Run) ([]byte, error) {
	if r.Rows == nil {
		r.Rows = []ResultRow{}
	}
	r.Rows = append([]ResultRow{}, r.Rows...)
	for i := range r.Rows {
		if r.Rows[i].Flags == nil {
			r.Rows[i].Flags = []string{}
		}
	}
	if e := identity(r.Format, RunFormat, r.TenantID, r.ID, r.PrincipalID); e != nil {
		return nil, e
	}
	if !validUUID(r.InvoiceSourceID) || !validUUID(r.PaymentSourceID) || r.InvoiceSourceID == r.PaymentSourceID || !digest.MatchString(r.InvoiceManifestSHA256) || !digest.MatchString(r.PaymentManifestSHA256) || !date(r.InvoiceFrom) || !date(r.InvoiceTo) || !date(r.PaymentsBefore) || r.InvoiceFrom >= r.InvoiceTo || r.InvoiceTo > r.PaymentsBefore || r.RuleVersion != "invoice-payment-v1" || r.Rows == nil || len(r.Rows) > MaxResultRows {
		return nil, invalid("run metadata")
	}
	counts := map[string]int{}
	var invoiceApplied, paymentApplied int64
	payments := false
	for _, row := range r.Rows {
		if row.SourceType != "invoice" && row.SourceType != "payment" {
			return nil, invalid("result source")
		}
		if row.SourceType == "payment" {
			payments = true
		} else if payments {
			return nil, invalid("result order")
		}
		counts[row.SourceType]++
		if row.Ordinal != counts[row.SourceType] || row.Ordinal > MaxSourceRows || row.Flags == nil {
			return nil, invalid("result ordinal or flags")
		}
		for i, f := range row.Flags {
			if f != "duplicate_invoice_key" && f != "duplicate_payment_id" && f != "pre_invoice_payment" && f != "also_after_cutoff" {
				return nil, invalid("result flag")
			}
			if i > 0 && row.Flags[i-1] >= f {
				return nil, invalid("flag order")
			}
		}
		d, dok := paise(row.DuePaise)
		a, aok := paise(row.AppliedPaise)
		v, vok := paise(row.VariancePaise)
		if row.SourceType == "invoice" {
			switch row.Status {
			case "ambiguous", "out_of_scope":
				if row.DuePaise != nil || row.AppliedPaise != nil || row.VariancePaise != nil {
					return nil, invalid("excluded invoice amounts")
				}
			case "unpaid", "partial", "exact", "overpaid":
				if !dok || !aok || !vok || d <= 0 || d > MaxAmountPaise || a < 0 || v != d-a {
					return nil, invalid("invoice amounts")
				}
				if invoiceApplied > MaxTotalPaise-a {
					return nil, invalid("invoice applied total")
				}
				invoiceApplied += a
				if (row.Status == "unpaid" && a != 0) || (row.Status == "partial" && (a == 0 || v <= 0)) || (row.Status == "exact" && v != 0) || (row.Status == "overpaid" && v >= 0) {
					return nil, invalid("invoice status")
				}
			default:
				return nil, invalid("invoice status")
			}
		} else {
			if row.DuePaise != nil || row.VariancePaise != nil || !aok || a < 0 || a > MaxAmountPaise {
				return nil, invalid("payment amounts")
			}
			if paymentApplied > MaxTotalPaise-a {
				return nil, invalid("payment applied total")
			}
			paymentApplied += a
			switch row.Status {
			case "applied":
				if a == 0 {
					return nil, invalid("applied amount")
				}
			case "duplicate", "excluded_cutoff", "unallocated", "unmatched", "ambiguous", "out_of_scope":
				if a != 0 {
					return nil, invalid("unapplied amount")
				}
			default:
				return nil, invalid("payment status")
			}
		}
	}
	return marshal(r)
}

func EncodeReview(r Review) ([]byte, error) {
	if e := identity(r.Format, ReviewFormat, r.TenantID, r.ID, r.PrincipalID); e != nil {
		return nil, e
	}
	if !validUUID(r.RunID) || (r.PreviousSHA256 != "" && !digest.MatchString(r.PreviousSHA256)) || !reason(r.Reason) {
		return nil, invalid("review metadata")
	}
	if (r.SourceType == "" && r.Ordinal != 0) || (r.SourceType != "" && (r.SourceType != "invoice" && r.SourceType != "payment" || r.Ordinal < 1 || r.Ordinal > MaxSourceRows)) {
		return nil, invalid("review target")
	}
	switch r.Kind {
	case "proposal", "note":
		if r.ProposalID != "" || r.Decision != "" {
			return nil, invalid("review proposal or note")
		}
	case "disposition":
		if !validUUID(r.ProposalID) || (r.Decision != "needs_information" && r.Decision != "explained" && r.Decision != "disputed" && r.Decision != "reviewed") {
			return nil, invalid("review disposition")
		}
	default:
		return nil, invalid("review kind")
	}
	return marshal(r)
}

// Decode accepts only the exact versioned Go encoding. Re-encoding and byte
// comparison reject duplicate/missing keys, alternate escaping, whitespace and
// number spellings as well as otherwise valid but noncanonical JSON.
func Decode(b []byte) (Document, error) {
	var out Document
	if len(b) == 0 || len(b) > MaxManifestBytes || !utf8.Valid(b) {
		return out, invalid("manifest size or UTF8")
	}
	var head struct {
		Format string `json:"format"`
	}
	if json.Unmarshal(b, &head) != nil {
		return out, invalid("JSON")
	}
	var dst any
	var encode func() ([]byte, error)
	switch head.Format {
	case SourceFormat:
		s := new(Source)
		dst = s
		out.Source = s
		out.Kind = "source"
		encode = func() ([]byte, error) {
			out.TenantID = s.TenantID
			out.ID = s.ID
			out.PrincipalID = s.PrincipalID
			return EncodeSource(*s)
		}
	case RunFormat:
		r := new(Run)
		dst = r
		out.Run = r
		out.Kind = "run"
		encode = func() ([]byte, error) {
			out.TenantID = r.TenantID
			out.ID = r.ID
			out.PrincipalID = r.PrincipalID
			return EncodeRun(*r)
		}
	case ReviewFormat:
		r := new(Review)
		dst = r
		out.Review = r
		out.Kind = "review"
		encode = func() ([]byte, error) {
			out.TenantID = r.TenantID
			out.ID = r.ID
			out.PrincipalID = r.PrincipalID
			return EncodeReview(*r)
		}
	default:
		return Document{}, invalid("format")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil {
		return Document{}, invalid("JSON fields")
	}
	canonical, e := encode()
	if e != nil {
		return Document{}, e
	}
	if !bytes.Equal(b, canonical) {
		return Document{}, invalid("noncanonical bytes")
	}
	out.Canonical = canonical
	return out, nil
}

// RequestDigest is defined for Documents returned by Decode. It binds principal
// and every semantic field while excluding only the generated resource ID.
// Invalid or caller-constructed documents yield the zero digest.
func RequestDigest(d Document) [32]byte {
	checked, e := Decode(d.Canonical)
	if e != nil {
		return [32]byte{}
	}
	var v any
	switch checked.Kind {
	case "source":
		s := *checked.Source
		s.ID = ""
		v = s
	case "run":
		r := *checked.Run
		r.ID = ""
		v = r
	case "review":
		r := *checked.Review
		r.ID = ""
		v = r
	}
	b, _ := json.Marshal(v)
	return sha256.Sum256(append([]byte("auditproof-finance-request-v1\x00"), b...))
}
func Digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
