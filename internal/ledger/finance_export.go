package ledger

import (
	"bytes"
	"context"
	"errors"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/jackc/pgx/v5"
)

var ErrExportPending = errors.New("selected financial state is not fully retained")

// FinanceExportSnapshot contains only one consistent retained prefix and the
// selected run's inputs. All prefix review/approval metadata is included because
// historical event summaries do not contain the run ID needed to prove omission.
// It deliberately has no public bundle encoding or caller trust policy.
type FinanceExportSnapshot struct {
	Events             []Event
	Run                []byte
	Sources            []FinanceInput
	Reviews, Approvals [][]byte
}

const financeExportBytes = 16 << 20

func exportHistoryCheck(events []Event, check func([]Event) error) error {
	snapshot := make([]Event, len(events))
	for i, e := range events {
		snapshot[i] = e
		snapshot[i].Data = bytes.Clone(e.Data)
	}
	return check(snapshot)
}

func (s *Store) FinanceExportChecked(ctx context.Context, tenant, runID string, retainedCount int64, check func([]Event) error) (FinanceExportSnapshot, error) {
	var out FinanceExportSnapshot
	if check == nil || ValidateTenant(tenant) != nil || !validText(runID, 36) || retainedCount < 0 {
		return out, ErrInvalidInput
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var count, size int64
	err = tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(octet_length(tenant_id)+octet_length(event_id)+octet_length(actor)+octet_length(action)+octet_length(resource)+octet_length(data)+octet_length(hash_chain)+128),0)::bigint FROM (SELECT tenant_id,event_id,actor,action,resource,data,hash_chain FROM auditproof.events WHERE tenant_id=$1 ORDER BY sequence LIMIT 10001) bounded`, tenant).Scan(&count, &size)
	if err != nil {
		return out, err
	}
	if count > 10000 || size > financeExportBytes {
		return out, ErrSnapshotLimit
	}
	events, err := readEvents(ctx, tx, tenant, 0, 10001)
	if err != nil {
		return out, err
	}
	if int64(len(events)) != count || retainedCount > count {
		return out, ErrIntegrity
	}
	if err = VerifyEvents(tenant, events); err != nil {
		return out, err
	}
	if err = exportHistoryCheck(events, check); err != nil {
		return out, err
	}
	if err = financeParentCoverage(ctx, tx, tenant, events); err != nil {
		return out, err
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auditproof.finance_runs WHERE tenant_id=$1 AND id::text=$2)`, tenant, runID).Scan(&exists); err != nil {
		return out, err
	}
	if !exists {
		return out, ErrImportNotFound
	}
	// The raw transfer cap is checked before loading all prefix metadata. Existing
	// selected-run helpers separately bound each normalized/review history read.
	err = tx.QueryRow(ctx, `SELECT coalesce(sum(size),0)::bigint FROM (
 SELECT octet_length(s.manifest)+octet_length(s.original) AS size FROM auditproof.finance_sources s JOIN auditproof.finance_runs r ON r.tenant_id=s.tenant_id AND (r.invoice_source_id=s.id OR r.payment_source_id=s.id) WHERE r.tenant_id=$1 AND r.id::text=$2
 UNION ALL SELECT octet_length(manifest) FROM auditproof.finance_runs WHERE tenant_id=$1 AND id::text=$2
 UNION ALL SELECT octet_length(manifest) FROM auditproof.finance_reviews WHERE tenant_id=$1 AND event_sequence<=$3
 UNION ALL SELECT octet_length(manifest) FROM auditproof.finance_approvals WHERE tenant_id=$1 AND event_sequence<=$3
 ) payload`, tenant, runID, retainedCount).Scan(&size)
	if err != nil {
		return out, err
	}
	if size > financeExportBytes {
		return out, ErrSnapshotLimit
	}
	details, err := readRunDetails(ctx, tx, tenant, runID, events)
	if err != nil {
		return out, err
	}
	approvals, err := readApprovals(ctx, tx, tenant, runID, events, details)
	if err != nil {
		return out, err
	}
	selected := map[string]bool{"finance.run.accepted\x00" + runID: true}
	for _, r := range details.state.Reviews {
		selected["finance.review.accepted\x00"+r.ID] = true
	}
	for _, a := range approvals {
		selected["finance.approval.accepted\x00"+a.ID] = true
	}
	for _, e := range events {
		if e.Sequence > retainedCount && selected[e.Action+"\x00"+e.Resource] {
			return out, ErrExportPending
		}
	}
	input, _, _, err := verifyFinanceRecord(ctx, tx, tenant, "run", runID, events)
	if err != nil {
		return out, err
	}
	out.Run = bytes.Clone(input.Manifest)
	out.Sources = make([]FinanceInput, 0, 2)
	for _, id := range []string{details.state.Run.InvoiceSourceID, details.state.Run.PaymentSourceID} {
		in, _, seq, e := verifyFinanceRecord(ctx, tx, tenant, "source", id, events)
		if e != nil {
			return FinanceExportSnapshot{}, e
		}
		if seq > retainedCount {
			return FinanceExportSnapshot{}, ErrExportPending
		}
		out.Sources = append(out.Sources, FinanceInput{Manifest: bytes.Clone(in.Manifest), Original: bytes.Clone(in.Original)})
	}
	out.Reviews = [][]byte{}
	out.Approvals = [][]byte{}
	for _, kind := range []string{"review", "approval"} {
		table := "auditproof.finance_reviews"
		if kind == "approval" {
			table = "auditproof.finance_approvals"
		}
		rows, e := tx.Query(ctx, `SELECT manifest,event_sequence FROM `+table+` WHERE tenant_id=$1 AND event_sequence<=$2 ORDER BY event_sequence LIMIT 10001`, tenant, retainedCount)
		if e != nil {
			return FinanceExportSnapshot{}, e
		}
		n := 0
		for rows.Next() {
			if e = ctx.Err(); e != nil {
				rows.Close()
				return FinanceExportSnapshot{}, e
			}
			var raw []byte
			var seq int64
			if e = rows.Scan(&raw, &seq); e != nil {
				rows.Close()
				return FinanceExportSnapshot{}, e
			}
			n++
			if n > 10000 {
				rows.Close()
				return FinanceExportSnapshot{}, ErrSnapshotLimit
			}
			if seq < 1 || seq > retainedCount {
				rows.Close()
				return FinanceExportSnapshot{}, ErrIntegrity
			}
			if kind == "review" {
				d, e := finance.Decode(raw)
				if e != nil || d.Review == nil {
					rows.Close()
					return FinanceExportSnapshot{}, ErrIntegrity
				}
				out.Reviews = append(out.Reviews, raw)
			} else {
				if _, e := finance.DecodeApproval(raw); e != nil {
					rows.Close()
					return FinanceExportSnapshot{}, ErrIntegrity
				}
				out.Approvals = append(out.Approvals, raw)
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return FinanceExportSnapshot{}, e
		}
	}
	out.Events = append([]Event{}, events[:int(retainedCount)]...)
	if err = exportHistoryCheck(events, check); err != nil {
		return FinanceExportSnapshot{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return FinanceExportSnapshot{}, err
	}
	return out, nil
}
