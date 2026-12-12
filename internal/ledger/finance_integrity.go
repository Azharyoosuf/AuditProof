package ledger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/jackc/pgx/v5"
)

// verifyFinanceRecord checks persisted projections against canonical manifests
// and the caller's verified event snapshot. The caller supplies a transaction
// whose snapshot/tenant lock also covers any dependent acceptance. This checks
// storage consistency, not CSV truth, matching, authentication or custody.
func verifyFinanceRecord(ctx context.Context, tx pgx.Tx, tenant, kind, id string, events []Event) (FinanceInput, finance.Document, int64, error) {
	if err := financeParentCoverage(ctx, tx, tenant, events); err != nil {
		return FinanceInput{}, finance.Document{}, 0, err
	}
	return verifyFinanceRecordData(ctx, tx, tenant, kind, id, events)
}

func verifyFinanceRecordData(ctx context.Context, tx pgx.Tx, tenant, kind, id string, events []Event) (FinanceInput, finance.Document, int64, error) {
	var in FinanceInput
	var digest string
	var seq int64
	var d finance.Document
	switch kind {
	case "source":
		var sourceType, parser, originalSHA string
		err := tx.QueryRow(ctx, `SELECT manifest,original,manifest_sha256,event_sequence,source_type,parser_version,original_sha256 FROM auditproof.finance_sources WHERE tenant_id=$1 AND id::text=$2`, tenant, id).Scan(&in.Manifest, &in.Original, &digest, &seq, &sourceType, &parser, &originalSHA)
		if err != nil {
			return in, d, 0, err
		}
		d, err = financeBoundDocument(tenant, kind, id, in, digest, seq, events)
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, err
		}
		if d.Source.SourceType != sourceType || d.Source.ParserVersion != parser || d.Source.OriginalSHA256 != originalSHA {
			return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
		}
		rows, err := tx.Query(ctx, `SELECT ordinal,source_type,row_data FROM auditproof.finance_source_rows WHERE tenant_id=$1 AND source_id::text=$2 ORDER BY ordinal LIMIT 1001`, tenant, id)
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, err
		}
		n := 0
		for rows.Next() {
			var ordinal int
			var typ string
			var raw []byte
			if err = rows.Scan(&ordinal, &typ, &raw); err != nil {
				rows.Close()
				return FinanceInput{}, finance.Document{}, 0, financeProjectionError(err)
			}
			if n >= len(d.Source.Rows) || ordinal != d.Source.Rows[n].Ordinal || typ != sourceType || !financeJSONEqual(raw, d.Source.Rows[n]) {
				rows.Close()
				return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
			}
			n++
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, err
		}
		if n != len(d.Source.Rows) {
			return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
		}
	case "run":
		var invoiceID, paymentID, invoiceType, paymentType string
		err := tx.QueryRow(ctx, `SELECT manifest,manifest_sha256,event_sequence,invoice_source_id::text,payment_source_id::text,invoice_type,payment_type FROM auditproof.finance_runs WHERE tenant_id=$1 AND id::text=$2`, tenant, id).Scan(&in.Manifest, &digest, &seq, &invoiceID, &paymentID, &invoiceType, &paymentType)
		if err != nil {
			return in, d, 0, err
		}
		d, err = financeBoundDocument(tenant, kind, id, in, digest, seq, events)
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, err
		}
		if invoiceID != d.Run.InvoiceSourceID || paymentID != d.Run.PaymentSourceID || invoiceType != "invoice" || paymentType != "payment" {
			return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
		}
		_, invoice, invoiceSeq, err := verifyFinanceRecordData(ctx, tx, tenant, "source", invoiceID, events)
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, financeReferenceError(err)
		}
		_, payment, paymentSeq, err := verifyFinanceRecordData(ctx, tx, tenant, "source", paymentID, events)
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, financeReferenceError(err)
		}
		if invoice.Source.SourceType != "invoice" || payment.Source.SourceType != "payment" || finance.Digest(invoice.Canonical) != d.Run.InvoiceManifestSHA256 || finance.Digest(payment.Canonical) != d.Run.PaymentManifestSHA256 || invoiceSeq >= seq || paymentSeq >= seq || len(d.Run.Rows) != len(invoice.Source.Rows)+len(payment.Source.Rows) {
			return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
		}
		rows, err := tx.Query(ctx, `SELECT source_id::text,source_type,ordinal,row_data FROM auditproof.finance_results WHERE tenant_id=$1 AND run_id::text=$2 ORDER BY source_type COLLATE "C",ordinal LIMIT 2001`, tenant, id)
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, err
		}
		n := 0
		for rows.Next() {
			var sourceID, typ string
			var ordinal int
			var raw []byte
			if err = rows.Scan(&sourceID, &typ, &ordinal, &raw); err != nil {
				rows.Close()
				return FinanceInput{}, finance.Document{}, 0, financeProjectionError(err)
			}
			if n >= len(d.Run.Rows) {
				rows.Close()
				return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
			}
			expected := d.Run.Rows[n]
			selectedID := invoiceID
			sourceRows := invoice.Source.Rows
			if expected.SourceType == "payment" {
				selectedID = paymentID
				sourceRows = payment.Source.Rows
			}
			if sourceID != selectedID || typ != expected.SourceType || ordinal != expected.Ordinal || ordinal < 1 || ordinal > len(sourceRows) || sourceRows[ordinal-1].Ordinal != ordinal || !financeJSONEqual(raw, expected) {
				rows.Close()
				return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
			}
			n++
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, err
		}
		if n != len(d.Run.Rows) {
			return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
		}
	case "review":
		record, err := financeReadReview(ctx, tx, tenant, id)
		if err != nil {
			return in, d, 0, err
		}
		d, err = financeBoundDocument(tenant, kind, id, record.input, record.digest, record.sequence, events)
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, err
		}
		if !record.matches(d.Review) {
			return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
		}
		_, run, runSeq, err := verifyFinanceRecordData(ctx, tx, tenant, "run", record.runID, events)
		if err != nil {
			return FinanceInput{}, finance.Document{}, 0, financeReferenceError(err)
		}
		if err = financeReviewHistory(ctx, tx, tenant, run, runSeq, events); err != nil {
			return FinanceInput{}, finance.Document{}, 0, err
		}
		return record.input, d, record.sequence, nil
	default:
		return FinanceInput{}, finance.Document{}, 0, ErrIntegrity
	}
	return in, d, seq, nil
}

// verifyFinanceReviewHistory also handles a run with no reviews. In particular,
// callers accepting the first review must validate the selected run and sources.
func verifyFinanceReviewHistory(ctx context.Context, tx pgx.Tx, tenant, runID string, events []Event) error {
	if err := financeParentCoverage(ctx, tx, tenant, events); err != nil {
		return err
	}
	_, run, seq, err := verifyFinanceRecordData(ctx, tx, tenant, "run", runID, events)
	if err != nil {
		return financeReferenceError(err)
	}
	return financeReviewHistory(ctx, tx, tenant, run, seq, events)
}

func financeBoundDocument(tenant, kind, id string, in FinanceInput, digest string, seq int64, events []Event) (finance.Document, error) {
	in.RequestID = "finance-integrity-read"
	d, err := financeDocument(tenant, in)
	if err != nil || d.Kind != kind || d.ID != id || finance.Digest(in.Manifest) != digest || seq < 1 || seq > int64(len(events)) {
		return finance.Document{}, ErrIntegrity
	}
	event := events[seq-1]
	expected, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": kind, "id": id, "principal_id": d.PrincipalID, "manifest_sha256": digest})
	if event.TenantID != tenant || event.Sequence != seq || event.Actor != d.PrincipalID || event.Action != "finance."+kind+".accepted" || event.Resource != id || !bytes.Equal(event.Data, expected) {
		return finance.Document{}, ErrIntegrity
	}
	return d, nil
}

// JSONB may reorder keys; compare full JSON values to detect unknown fields and
// every stored projection value without imposing byte ordering on JSONB.
func financeJSONEqual(raw []byte, expected any) bool {
	b, err := json.Marshal(expected)
	if err != nil {
		return false
	}
	var got, want any
	if json.Unmarshal(raw, &got) != nil || json.Unmarshal(b, &want) != nil {
		return false
	}
	return reflect.DeepEqual(got, want)
}
func financeReferenceError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: missing finance reference", ErrIntegrity)
	}
	return err
}
func financeProjectionError(err error) error {
	return fmt.Errorf("%w: malformed finance projection: %v", ErrIntegrity, err)
}

type financeReviewRecord struct {
	input                                                     FinanceInput
	id, runID, previous, digest, kind, proposalID, sourceType string
	version, sequence                                         int64
	ordinal                                                   int
}

func (r financeReviewRecord) matches(d *finance.Review) bool {
	return d != nil && r.id == d.ID && r.runID == d.RunID && r.previous == d.PreviousSHA256 && r.kind == d.Kind && r.proposalID == d.ProposalID && r.sourceType == d.SourceType && r.ordinal == d.Ordinal
}
func financeReadReview(ctx context.Context, tx pgx.Tx, tenant, id string) (financeReviewRecord, error) {
	var r financeReviewRecord
	err := tx.QueryRow(ctx, `SELECT id::text,run_id::text,version,previous_sha256,manifest,manifest_sha256,kind,coalesce(proposal_id::text,''),source_type,ordinal,event_sequence FROM auditproof.finance_reviews WHERE tenant_id=$1 AND id::text=$2`, tenant, id).Scan(&r.id, &r.runID, &r.version, &r.previous, &r.input.Manifest, &r.digest, &r.kind, &r.proposalID, &r.sourceType, &r.ordinal, &r.sequence)
	return r, err
}
func financeReviewHistory(ctx context.Context, tx pgx.Tx, tenant string, run finance.Document, runSeq int64, events []Event) error {
	if run.Run == nil {
		return ErrIntegrity
	}
	rows, err := tx.Query(ctx, `SELECT id::text,run_id::text,version,previous_sha256,manifest,manifest_sha256,kind,coalesce(proposal_id::text,''),source_type,ordinal,event_sequence FROM auditproof.finance_reviews WHERE tenant_id=$1 AND run_id::text=$2 ORDER BY version LIMIT $3`, tenant, run.ID, int64(len(events))+1)
	if err != nil {
		return err
	}
	records := make([]financeReviewRecord, 0)
	for rows.Next() {
		var r financeReviewRecord
		if err = rows.Scan(&r.id, &r.runID, &r.version, &r.previous, &r.input.Manifest, &r.digest, &r.kind, &r.proposalID, &r.sourceType, &r.ordinal, &r.sequence); err != nil {
			rows.Close()
			return financeProjectionError(err)
		}
		records = append(records, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(records) > len(events) {
		return ErrIntegrity
	}
	previous := ""
	previousSeq := runSeq
	seen := make(map[string]*finance.Review, len(records))
	targets := make(map[string]map[int]bool)
	for _, row := range run.Run.Rows {
		if targets[row.SourceType] == nil {
			targets[row.SourceType] = make(map[int]bool)
		}
		targets[row.SourceType][row.Ordinal] = true
	}
	for i, r := range records {
		d, err := financeBoundDocument(tenant, "review", r.id, r.input, r.digest, r.sequence, events)
		if err != nil {
			return err
		}
		if !r.matches(d.Review) || r.runID != run.ID || r.version != int64(i)+1 || r.previous != previous || r.sequence <= previousSeq || seen[r.id] != nil {
			return ErrIntegrity
		}
		review := d.Review
		if review.Ordinal > 0 && !targets[review.SourceType][review.Ordinal] {
			return ErrIntegrity
		}
		if review.Kind == "disposition" {
			proposal := seen[review.ProposalID]
			if proposal == nil || proposal.Kind != "proposal" || proposal.SourceType != review.SourceType || proposal.Ordinal != review.Ordinal {
				return ErrIntegrity
			}
		}
		seen[r.id] = review
		previous = r.digest
		previousSeq = r.sequence
	}
	return nil
}

// Every accepted finance event must still have its typed parent. This catches a
// removed review even when its run can no longer be learned from that row; the
// event summary intentionally does not repeat run IDs. It also detects missing
// source/run parents before returning apparently complete dependent records.
func financeParentCoverage(ctx context.Context, tx pgx.Tx, tenant string, events []Event) error {
	var approvalsPresent bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('auditproof.finance_approvals') IS NOT NULL`).Scan(&approvalsPresent); err != nil {
		return err
	}
	approvalUnion := ""
	if approvalsPresent {
		approvalUnion = ` UNION ALL SELECT 'approval'::text,id::text,event_sequence,manifest_sha256,manifest,run_id::text FROM auditproof.finance_approvals WHERE tenant_id=$1 `
	}
	rows, err := tx.Query(ctx, `SELECT kind,id,event_sequence,manifest_sha256,
 encode(sha256(manifest),'hex'),convert_from(manifest,'UTF8')::jsonb->>'principal_id',
 run_id,CASE WHEN kind IN ('review','approval') THEN convert_from(manifest,'UTF8')::jsonb->>'run_id' ELSE '' END
 FROM (
 SELECT 'source'::text AS kind,id::text,event_sequence,manifest_sha256,manifest,''::text AS run_id FROM auditproof.finance_sources WHERE tenant_id=$1
 UNION ALL SELECT 'run'::text,id::text,event_sequence,manifest_sha256,manifest,''::text FROM auditproof.finance_runs WHERE tenant_id=$1
 UNION ALL SELECT 'review'::text,id::text,event_sequence,manifest_sha256,manifest,run_id::text FROM auditproof.finance_reviews WHERE tenant_id=$1
 `+approvalUnion+` ) AS parents LIMIT $2`, tenant, int64(len(events))+1)
	if err != nil {
		return financeProjectionError(err)
	}
	type key struct{ kind, id string }
	found := make(map[key]int64)
	for rows.Next() {
		var k key
		var seq int64
		var storedSHA, actualSHA, principal, runID, manifestRunID string
		if err = rows.Scan(&k.kind, &k.id, &seq, &storedSHA, &actualSHA, &principal, &runID, &manifestRunID); err != nil {
			rows.Close()
			return financeProjectionError(err)
		}
		if seq < 1 || seq > int64(len(events)) || found[k] != 0 {
			rows.Close()
			return ErrIntegrity
		}
		e := events[seq-1]
		expected, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": k.kind, "id": k.id, "principal_id": principal, "manifest_sha256": actualSHA})
		if storedSHA != actualSHA || runID != manifestRunID || e.Actor != principal || !bytes.Equal(e.Data, expected) || e.TenantID != tenant || e.Sequence != seq || e.Action != "finance."+k.kind+".accepted" || e.Resource != k.id {
			rows.Close()
			return ErrIntegrity
		}
		found[k] = seq
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return financeProjectionError(err)
	}
	for _, e := range events {
		kind := ""
		switch e.Action {
		case "finance.source.accepted":
			kind = "source"
		case "finance.run.accepted":
			kind = "run"
		case "finance.review.accepted":
			kind = "review"
		case "finance.approval.accepted":
			kind = "approval"
		}
		if kind != "" && found[key{kind, e.Resource}] != e.Sequence {
			return ErrIntegrity
		}
	}
	return nil
}
