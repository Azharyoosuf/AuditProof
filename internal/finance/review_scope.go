package finance

type ReviewTarget struct {
	SourceType string `json:"source_type"`
	Ordinal    int    `json:"ordinal"`
}

// ReviewTargets separates physical scope from duplicate-first classification.
// Excluded rows remain in results; exact early payments still require review.
func ReviewTargets(run Run, invoices Source, payments Source) ([]ReviewTarget, error) {
	if _, e := Summarize(run, invoices, payments); e != nil {
		return nil, e
	}
	targets := []ReviewTarget{}
	for _, row := range run.Rows {
		if row.SourceType == "invoice" {
			date := invoices.Rows[row.Ordinal-1].Date
			if date >= run.InvoiceFrom && date < run.InvoiceTo && (row.Status != "exact" || len(row.Flags) > 0) {
				targets = append(targets, ReviewTarget{row.SourceType, row.Ordinal})
			}
		} else {
			if payments.Rows[row.Ordinal-1].Date < run.PaymentsBefore && row.Status != "out_of_scope" && (row.Status != "applied" || len(row.Flags) > 0) {
				targets = append(targets, ReviewTarget{row.SourceType, row.Ordinal})
			}
		}
	}
	return targets, nil
}
