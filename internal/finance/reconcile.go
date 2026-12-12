package finance

import (
	"bytes"
	"strconv"
)

type invoiceKey struct{ party, invoice string }

// Reconcile classifies every row in the two exact selected snapshots. It does
// not authenticate source assertions or change source rows. Caller-supplied
// result rows are forbidden; the service supplies only validated run metadata.
func Reconcile(run Run, invoices Source, payments Source) (Run, error) {
	if len(run.Rows) != 0 {
		return Run{}, invalid("caller result rows")
	}
	if _, err := EncodeRun(run); err != nil {
		return Run{}, err
	}
	ib, err := EncodeSource(invoices)
	if err != nil {
		return Run{}, err
	}
	pb, err := EncodeSource(payments)
	if err != nil {
		return Run{}, err
	}
	if invoices.TenantID != run.TenantID || payments.TenantID != run.TenantID || invoices.SourceType != "invoice" || payments.SourceType != "payment" || invoices.ID != run.InvoiceSourceID || payments.ID != run.PaymentSourceID || Digest(ib) != run.InvoiceManifestSHA256 || Digest(pb) != run.PaymentManifestSHA256 {
		return Run{}, invalid("selected source binding")
	}
	invoiceCounts := make(map[invoiceKey]int, len(invoices.Rows))
	invoiceIndices := make(map[invoiceKey]int, len(invoices.Rows))
	paymentCounts := make(map[string]int, len(payments.Rows))
	for n, row := range invoices.Rows {
		key := invoiceKey{row.PartyID, row.InvoiceID}
		invoiceCounts[key]++
		invoiceIndices[key] = n
	}
	for _, row := range payments.Rows {
		paymentCounts[row.PaymentID]++
	}
	applied := make([]int64, len(invoices.Rows))
	early := make([]bool, len(invoices.Rows))
	paymentResults := make([]ResultRow, 0, len(payments.Rows))
	for _, row := range payments.Rows {
		amount, _ := strconv.ParseInt(row.AmountPaise, 10, 64)
		result := ResultRow{SourceType: "payment", Ordinal: row.Ordinal, AppliedPaise: paiseText(0), Flags: []string{}}
		key := invoiceKey{row.PartyID, row.InvoiceID}
		index, known := invoiceIndices[key]
		switch {
		case paymentCounts[row.PaymentID] > 1:
			result.Status = "duplicate"
			if row.Date >= run.PaymentsBefore {
				result.Flags = append(result.Flags, "also_after_cutoff")
			}
		case row.Date >= run.PaymentsBefore:
			result.Status = "excluded_cutoff"
		case row.InvoiceID == "":
			result.Status = "unallocated"
		case !known:
			result.Status = "unmatched"
		case invoiceCounts[key] > 1:
			result.Status = "ambiguous"
		case invoices.Rows[index].Date < run.InvoiceFrom || invoices.Rows[index].Date >= run.InvoiceTo:
			result.Status = "out_of_scope"
		default:
			result.Status = "applied"
			result.AppliedPaise = paiseText(amount)
			total, err := addPaise(applied[index], amount)
			if err != nil {
				return Run{}, err
			}
			applied[index] = total
			if row.Date < invoices.Rows[index].Date {
				result.Flags = append(result.Flags, "pre_invoice_payment")
				early[index] = true
			}
		}
		paymentResults = append(paymentResults, result)
	}
	run.Rows = make([]ResultRow, 0, len(invoices.Rows)+len(payments.Rows))
	for n, row := range invoices.Rows {
		result := ResultRow{SourceType: "invoice", Ordinal: row.Ordinal, Flags: []string{}}
		switch {
		case invoiceCounts[invoiceKey{row.PartyID, row.InvoiceID}] > 1:
			result.Status = "ambiguous"
			result.Flags = append(result.Flags, "duplicate_invoice_key")
		case row.Date < run.InvoiceFrom || row.Date >= run.InvoiceTo:
			result.Status = "out_of_scope"
		default:
			due, _ := strconv.ParseInt(row.AmountPaise, 10, 64)
			variance, err := subtractPaise(due, applied[n])
			if err != nil {
				return Run{}, err
			}
			result.DuePaise = paiseText(due)
			result.AppliedPaise = paiseText(applied[n])
			result.VariancePaise = paiseText(variance)
			switch {
			case applied[n] == 0:
				result.Status = "unpaid"
			case variance > 0:
				result.Status = "partial"
			case variance == 0:
				result.Status = "exact"
			default:
				result.Status = "overpaid"
			}
			if early[n] {
				result.Flags = append(result.Flags, "pre_invoice_payment")
			}
		}
		run.Rows = append(run.Rows, result)
	}
	run.Rows = append(run.Rows, paymentResults...)
	if _, err := EncodeRun(run); err != nil {
		return Run{}, err
	}
	return run, nil
}

func paiseText(n int64) *string { s := strconv.FormatInt(n, 10); return &s }
func addPaise(a, b int64) (int64, error) {
	if a < 0 || b < 0 || a > MaxTotalPaise || b > MaxTotalPaise-a {
		return 0, invalid("amount total overflow")
	}
	return a + b, nil
}
func subtractPaise(a, b int64) (int64, error) {
	if a < 0 || b < 0 || a > MaxTotalPaise || b > MaxTotalPaise {
		return 0, invalid("amount difference overflow")
	}
	return a - b, nil
}

// SummaryBucket reports asserted source amounts by primary classification. Raw
// duplicate/ambiguous amounts are visible but are not confirmed obligations.
type SummaryBucket struct {
	Count    int    `json:"count"`
	RawPaise string `json:"raw_paise"`
}
type Summary struct {
	InvoiceRows           int                      `json:"invoice_rows"`
	PaymentRows           int                      `json:"payment_rows"`
	InvoiceBuckets        map[string]SummaryBucket `json:"invoice_buckets"`
	PaymentBuckets        map[string]SummaryBucket `json:"payment_buckets"`
	DuePaise              string                   `json:"due_paise"`
	AppliedPaise          string                   `json:"applied_paise"`
	VariancePaise         string                   `json:"variance_paise"`
	PositiveVariancePaise string                   `json:"positive_variance_paise"`
	OverpaymentPaise      string                   `json:"overpayment_paise"`
}

// Summarize first recomputes and compares the canonical result. A self-consistent
// caller-authored run is not accepted as an authoritative arithmetic result.
func Summarize(run Run, invoices Source, payments Source) (Summary, error) {
	metadata := run
	metadata.Rows = nil
	computed, err := Reconcile(metadata, invoices, payments)
	if err != nil {
		return Summary{}, err
	}
	expected, err := EncodeRun(computed)
	if err != nil {
		return Summary{}, err
	}
	actual, err := EncodeRun(run)
	if err != nil {
		return Summary{}, err
	}
	if !bytes.Equal(expected, actual) {
		return Summary{}, invalid("reconciliation result mismatch")
	}
	summary := Summary{InvoiceRows: len(invoices.Rows), PaymentRows: len(payments.Rows), InvoiceBuckets: map[string]SummaryBucket{}, PaymentBuckets: map[string]SummaryBucket{}}
	for _, status := range []string{"ambiguous", "out_of_scope", "unpaid", "partial", "exact", "overpaid"} {
		summary.InvoiceBuckets[status] = SummaryBucket{RawPaise: "0"}
	}
	for _, status := range []string{"duplicate", "excluded_cutoff", "unallocated", "unmatched", "ambiguous", "out_of_scope", "applied"} {
		summary.PaymentBuckets[status] = SummaryBucket{RawPaise: "0"}
	}
	var due, applied, positive, overpayment int64
	for _, row := range computed.Rows {
		buckets := summary.InvoiceBuckets
		source := invoices
		if row.SourceType == "payment" {
			buckets = summary.PaymentBuckets
			source = payments
		}
		raw, _ := strconv.ParseInt(source.Rows[row.Ordinal-1].AmountPaise, 10, 64)
		bucket := buckets[row.Status]
		prior, _ := strconv.ParseInt(bucket.RawPaise, 10, 64)
		total, e := addPaise(prior, raw)
		if e != nil {
			return Summary{}, e
		}
		bucket.Count++
		bucket.RawPaise = strconv.FormatInt(total, 10)
		buckets[row.Status] = bucket
		if row.SourceType == "invoice" && row.DuePaise != nil {
			d, _ := strconv.ParseInt(*row.DuePaise, 10, 64)
			a, _ := strconv.ParseInt(*row.AppliedPaise, 10, 64)
			v, _ := strconv.ParseInt(*row.VariancePaise, 10, 64)
			due, e = addPaise(due, d)
			if e != nil {
				return Summary{}, e
			}
			applied, e = addPaise(applied, a)
			if e != nil {
				return Summary{}, e
			}
			if v > 0 {
				positive, e = addPaise(positive, v)
			} else if v < 0 {
				overpayment, e = addPaise(overpayment, -v)
			}
			if e != nil {
				return Summary{}, e
			}
		}
	}
	variance, err := subtractPaise(due, applied)
	if err != nil {
		return Summary{}, err
	}
	summary.DuePaise = strconv.FormatInt(due, 10)
	summary.AppliedPaise = strconv.FormatInt(applied, 10)
	summary.VariancePaise = strconv.FormatInt(variance, 10)
	summary.PositiveVariancePaise = strconv.FormatInt(positive, 10)
	summary.OverpaymentPaise = strconv.FormatInt(overpayment, 10)
	return summary, nil
}
