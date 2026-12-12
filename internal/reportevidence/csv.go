package reportevidence

import (
	"bytes"
	"encoding/csv"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"strconv"
	"strings"
	"unicode"
)

// RenderCSV produces a derived convenience view. The JSON bundle is the proof.
func RenderCSV(r Result) ([]byte, error) {
	if r.Scope != "selected_report_historical" || r.LiveFreshnessVerified || r.IndependentCustodyVerified {
		return nil, ErrInvalid
	}
	m := r.Report
	if _, e := reports.Encode(m); e != nil {
		return nil, e
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	write := func(row []string) error {
		for i, s := range row {
			t := strings.TrimLeftFunc(s, unicode.IsSpace)
			if t != "" && strings.ContainsRune("=+-@\t\r\n", rune(t[0])) {
				row[i] = "'" + s
			}
		}
		return w.Write(row)
	}
	header := []string{"scope", "report_id", "version", "previous_id", "capture_id", "issued_at", "status", "review_status", "period_kind", "timezone", "invoice_from", "invoice_to", "payments_before", "invoice_source_id", "payment_source_id", "invoice_manifest_sha256", "payment_manifest_sha256", "captured_at", "watermark_sequence", "watermark_hash", "missing_input", "currency", "row_kind", "source_type", "ordinal", "status", "due_paise", "applied_paise", "variance_paise", "flags", "previous_sha256", "reason", "request_id", "close_at", "exception_count"}
	if write(header) != nil {
		return nil, ErrInvalid
	}
	base := func(kind string) []string {
		s := m.Selection
		row := make([]string, len(header))
		copy(row, []string{r.Scope, m.ID, strconv.Itoa(m.Version), m.PreviousID, m.CaptureID, m.IssuedAt.Format("2006-01-02T15:04:05.999999999Z07:00"), m.Status, m.ReviewStatus, m.Period.Kind, m.Period.Timezone, m.Period.From, m.Period.To, m.Period.PaymentsBefore, s.InvoiceSourceID, s.PaymentSourceID, s.InvoiceManifestSHA256, s.PaymentManifestSHA256, s.CapturedAt.Format("2006-01-02T15:04:05.999999999Z07:00"), strconv.FormatInt(s.WatermarkSequence, 10), s.WatermarkHash, strconv.FormatBool(s.MissingInput), "INR", kind})
		row[30] = m.PreviousSHA256
		row[31] = m.Reason
		row[32] = m.RequestID
		row[33] = m.Period.CloseAt.Format("2006-01-02T15:04:05.999999999Z07:00")
		if m.ExceptionCount != nil {
			row[34] = strconv.Itoa(*m.ExceptionCount)
		}
		return row
	}
	row := base("summary")
	if m.Summary != nil {
		row[26] = m.Summary.DuePaise
		row[27] = m.Summary.AppliedPaise
		row[28] = m.Summary.VariancePaise
	}
	if write(row) != nil {
		return nil, ErrInvalid
	}
	v := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	if m.Run != nil {
		for _, rr := range m.Run.Rows {
			row := base("result")
			copy(row[23:], []string{rr.SourceType, strconv.Itoa(rr.Ordinal), rr.Status, v(rr.DuePaise), v(rr.AppliedPaise), v(rr.VariancePaise), strings.Join(rr.Flags, "|")})
			if write(row) != nil {
				return nil, ErrInvalid
			}
		}
	}
	w.Flush()
	if w.Error() != nil {
		return nil, ErrInvalid
	}
	return out.Bytes(), nil
}
