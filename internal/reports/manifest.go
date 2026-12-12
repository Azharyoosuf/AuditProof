// Package reports defines immutable financial report snapshots. It does not
// assert approval, source truth, or independent custody.
package reports

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/azharyoosuf/auditproof/internal/finance"
)

const Format = "auditproof-financial-report-v1"
const MaxManifestBytes = 2 << 20
const MaxVersions = 20

var ErrInvalid = errors.New("invalid report manifest")

type Selection struct {
	CapturedAt            time.Time `json:"captured_at"`
	WatermarkSequence     int64     `json:"watermark_sequence"`
	WatermarkHash         string    `json:"watermark_hash"`
	InvoiceSourceID       string    `json:"invoice_source_id"`
	PaymentSourceID       string    `json:"payment_source_id"`
	InvoiceManifestSHA256 string    `json:"invoice_manifest_sha256"`
	PaymentManifestSHA256 string    `json:"payment_manifest_sha256"`
	MissingInput          bool      `json:"missing_input"`
}
type Manifest struct {
	Format         string           `json:"format"`
	TenantID       string           `json:"tenant_id"`
	ID             string           `json:"id"`
	PrincipalID    string           `json:"principal_id"`
	CaptureID      string           `json:"capture_id"`
	RequestID      string           `json:"request_id"`
	Version        int              `json:"version"`
	PreviousID     string           `json:"previous_id"`
	PreviousSHA256 string           `json:"previous_sha256"`
	Reason         string           `json:"reason"`
	IssuedAt       time.Time        `json:"issued_at"`
	Period         finance.Period   `json:"period"`
	Selection      Selection        `json:"selection"`
	Status         string           `json:"status"`
	ReviewStatus   string           `json:"review_status"`
	Run            *finance.Run     `json:"run"`
	Summary        *finance.Summary `json:"summary"`
	ExceptionCount *int             `json:"exception_count"`
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var sha = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validID(s string) bool {
	return uuid.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
}
func text(s string, n int) bool {
	if s == "" || len(s) > n || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ValidateCommand applies the same request and reason rules as report manifests.
func ValidateCommand(requestID, reason string, amend bool) error {
	if !text(requestID, 128) {
		return ErrInvalid
	}
	if amend {
		if !text(reason, 2000) {
			return ErrInvalid
		}
	} else if reason != "" {
		return ErrInvalid
	}
	return nil
}
func utc(t time.Time) bool { return !t.IsZero() && t.Year() >= 1900 && t.Location() == time.UTC }
func validate(m Manifest) error {
	s := m.Selection
	if m.Format != Format || ValidateCommand(m.RequestID, m.Reason, m.Version > 1) != nil || !text(m.TenantID, 128) || !text(m.PrincipalID, 128) || !validID(m.ID) || !validID(m.CaptureID) || m.Version < 1 || m.Version > MaxVersions || !utc(m.IssuedAt) || !utc(s.CapturedAt) || s.CapturedAt.After(m.IssuedAt) || s.CapturedAt.Before(m.Period.CloseAt) || s.WatermarkSequence < 0 || !watermark(s.WatermarkSequence, s.WatermarkHash) || m.ReviewStatus != "not_assessed" {
		return ErrInvalid
	}
	spec := finance.PeriodSpec{Kind: m.Period.Kind, Timezone: m.Period.Timezone}
	if spec.Kind == "30_day" {
		spec.Anchor = m.Period.From
	}
	expected, err := finance.PeriodAt(spec, m.Period.From)
	if err != nil || expected.Kind != m.Period.Kind || expected.Timezone != m.Period.Timezone || expected.To != m.Period.To || expected.PaymentsBefore != m.Period.PaymentsBefore || !expected.CloseAt.Equal(m.Period.CloseAt) {
		return ErrInvalid
	}
	if m.Version == 1 {
		if m.PreviousID != "" || m.PreviousSHA256 != "" {
			return ErrInvalid
		}
	} else if !validID(m.PreviousID) || m.PreviousID == m.ID || !sha.MatchString(m.PreviousSHA256) {
		return ErrInvalid
	}
	for _, p := range [][2]string{{s.InvoiceSourceID, s.InvoiceManifestSHA256}, {s.PaymentSourceID, s.PaymentManifestSHA256}} {
		if p[0] == "" {
			if p[1] != "" {
				return ErrInvalid
			}
		} else if !validID(p[0]) || !sha.MatchString(p[1]) {
			return ErrInvalid
		}
	}
	if s.MissingInput != (s.InvoiceSourceID == "" || s.PaymentSourceID == "") {
		return ErrInvalid
	}
	if s.MissingInput {
		if m.Status != "missing_input" || m.Run != nil || m.Summary != nil || m.ExceptionCount != nil {
			return ErrInvalid
		}
		return nil
	}
	if m.Status != "unapproved" || m.Run == nil || m.Summary == nil || m.ExceptionCount == nil || *m.ExceptionCount < 0 || *m.ExceptionCount > finance.MaxResultRows {
		return ErrInvalid
	}
	r := m.Run
	if r.ID != m.ID || r.TenantID != m.TenantID || r.PrincipalID != m.PrincipalID || r.InvoiceSourceID != s.InvoiceSourceID || r.PaymentSourceID != s.PaymentSourceID || r.InvoiceManifestSHA256 != s.InvoiceManifestSHA256 || r.PaymentManifestSHA256 != s.PaymentManifestSHA256 || r.InvoiceFrom != m.Period.From || r.InvoiceTo != m.Period.To || r.PaymentsBefore != m.Period.PaymentsBefore || r.RuleVersion != "invoice-payment-v1" {
		return ErrInvalid
	}
	if _, err := finance.EncodeRun(*r); err != nil {
		return ErrInvalid
	}
	return nil
}
func Encode(m Manifest) ([]byte, error) {
	if validate(m) != nil {
		return nil, ErrInvalid
	}
	raw, e := json.Marshal(m)
	if e != nil || len(raw) > MaxManifestBytes {
		return nil, ErrInvalid
	}
	return raw, nil
}
func Decode(raw []byte) (Manifest, error) {
	var m Manifest
	if len(raw) == 0 || len(raw) > MaxManifestBytes || !utf8.Valid(raw) {
		return m, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&m) != nil {
		return Manifest{}, ErrInvalid
	}
	b, e := Encode(m)
	if e != nil || !bytes.Equal(raw, b) {
		return Manifest{}, ErrInvalid
	}
	return m, nil
}

// Compute replaces all derived assertions with deterministic reconciliation.
func Compute(m Manifest, invoice, payment *finance.Source) (Manifest, error) {
	m.Run = nil
	m.Summary = nil
	m.ExceptionCount = nil
	m.ReviewStatus = "not_assessed"
	for _, p := range []struct {
		s              *finance.Source
		kind, id, hash string
	}{{invoice, "invoice", m.Selection.InvoiceSourceID, m.Selection.InvoiceManifestSHA256}, {payment, "payment", m.Selection.PaymentSourceID, m.Selection.PaymentManifestSHA256}} {
		if p.id == "" {
			if p.s != nil {
				return Manifest{}, ErrInvalid
			}
			continue
		}
		if p.s == nil {
			return Manifest{}, ErrInvalid
		}
		raw, e := finance.EncodeSource(*p.s)
		if e != nil || p.s.TenantID != m.TenantID || p.s.SourceType != p.kind || p.s.ID != p.id || finance.Digest(raw) != p.hash {
			return Manifest{}, ErrInvalid
		}
	}
	if m.Selection.MissingInput {
		m.Status = "missing_input"
	} else {
		if invoice == nil || payment == nil {
			return Manifest{}, ErrInvalid
		}
		s := m.Selection
		r, e := finance.Reconcile(finance.Run{Format: finance.RunFormat, TenantID: m.TenantID, ID: m.ID, PrincipalID: m.PrincipalID, InvoiceSourceID: s.InvoiceSourceID, PaymentSourceID: s.PaymentSourceID, InvoiceManifestSHA256: s.InvoiceManifestSHA256, PaymentManifestSHA256: s.PaymentManifestSHA256, InvoiceFrom: m.Period.From, InvoiceTo: m.Period.To, PaymentsBefore: m.Period.PaymentsBefore, RuleVersion: "invoice-payment-v1"}, *invoice, *payment)
		if e != nil {
			return Manifest{}, e
		}
		summary, e := finance.Summarize(r, *invoice, *payment)
		if e != nil {
			return Manifest{}, e
		}
		targets, e := finance.ReviewTargets(r, *invoice, *payment)
		if e != nil {
			return Manifest{}, e
		}
		n := len(targets)
		m.Run = &r
		m.Summary = &summary
		m.ExceptionCount = &n
		m.Status = "unapproved"
	}
	if _, e := Encode(m); e != nil {
		return Manifest{}, e
	}
	return m, nil
}

func watermark(seq int64, s string) bool {
	if seq == 0 {
		return s == ""
	}
	if !strings.HasPrefix(s, "v2:") {
		return false
	}
	raw, e := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, "v2:"))
	return e == nil && len(raw) == 32 && s == "v2:"+base64.RawURLEncoding.EncodeToString(raw)
}
