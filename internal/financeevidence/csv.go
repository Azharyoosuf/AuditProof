package financeevidence

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"strings"
	"unicode"
)

// RenderCSV is a spreadsheet-safe convenience view of a verified result, not
// independently verifiable evidence. The original CSV bytes are never altered.
func RenderCSV(result Result) ([]byte, error) {
	if result.Scope != "selected_run_historical" || result.LiveFreshnessVerified || result.IndependentCustodyVerified || len(result.Run.Rows) > 2000 || len(result.Reviews) > 10000 || len(result.Sources) != 2 {
		return nil, ErrInvalid
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	write := func(cells []string) error {
		for i := range cells {
			if len(cells[i]) > 4096 {
				return ErrInvalid
			}
			cells[i] = safeCell(cells[i])
		}
		return w.Write(cells)
	}
	header := []string{"scope", "run_id", "approved", "exception_count", "unresolved_count", "due_total_paise", "applied_total_paise", "net_variance_paise", "positive_variance_paise", "overpayment_paise", "invoice_from", "invoice_to", "payments_before", "rule_version", "currency", "basis", "row_kind", "source_type", "ordinal", "invoice_id", "payment_id", "party_id", "date", "original_amount", "status", "due_paise", "applied_paise", "variance_paise", "flags", "review_id", "principal_id", "decision", "reason"}
	if write(header) != nil {
		return nil, ErrInvalid
	}
	base := func(kind string) []string {
		row := make([]string, len(header))
		copy(row, []string{result.Scope, result.Run.ID, strconv.FormatBool(result.Approved), strconv.Itoa(result.ExceptionCount), strconv.Itoa(result.UnresolvedCount), result.Summary.DuePaise, result.Summary.AppliedPaise, result.Summary.VariancePaise, result.Summary.PositiveVariancePaise, result.Summary.OverpaymentPaise, result.Run.InvoiceFrom, result.Run.InvoiceTo, result.Run.PaymentsBefore, result.Run.RuleVersion, "INR", "invoice-cohort reconciliation with payments through cutoff", kind})
		return row
	}
	if write(base("summary")) != nil {
		return nil, ErrInvalid
	}
	value := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	for _, r := range result.Run.Rows {
		source := result.Sources[0]
		if r.SourceType == "payment" {
			source = result.Sources[1]
		} else if r.SourceType != "invoice" {
			return nil, ErrInvalid
		}
		if r.Ordinal < 1 || r.Ordinal > len(source.Rows) {
			return nil, ErrInvalid
		}
		input := source.Rows[r.Ordinal-1]
		row := base("result")
		copy(row[17:], []string{r.SourceType, strconv.Itoa(r.Ordinal), input.InvoiceID, input.PaymentID, input.PartyID, input.Date, input.OriginalAmount, r.Status, value(r.DuePaise), value(r.AppliedPaise), value(r.VariancePaise), strings.Join(r.Flags, "|")})
		if write(row) != nil {
			return nil, ErrInvalid
		}
	}
	for _, r := range result.Reviews {
		row := base("review")
		row[17] = r.SourceType
		row[18] = strconv.Itoa(r.Ordinal)
		row[24] = r.Kind
		copy(row[29:], []string{r.ID, r.PrincipalID, r.Decision, r.Reason})
		if write(row) != nil {
			return nil, ErrInvalid
		}
	}
	w.Flush()
	if w.Error() != nil || out.Len() > MaxBundleBytes {
		return nil, ErrInvalid
	}
	return out.Bytes(), nil
}
func safeCell(s string) string {
	trimmed := strings.TrimLeftFunc(s, unicode.IsSpace)
	if trimmed != "" && (strings.ContainsRune("=+-@", rune(trimmed[0])) || strings.ContainsAny(s, "\t\r\n")) {
		return "'" + s
	}
	return s
}
