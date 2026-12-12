package ledger

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/jackc/pgx/v5"
)

type ScheduleCommand struct{ RequestID, Kind, Timezone, Anchor, FirstFrom string }
type ReportSchedule struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	PrincipalID string    `json:"principal_id"`
	RequestID   string    `json:"request_id"`
	Kind        string    `json:"kind"`
	Timezone    string    `json:"timezone"`
	Anchor      string    `json:"anchor"`
	FirstFrom   string    `json:"first_from"`
	CreatedAt   time.Time `json:"created_at"`
}
type ReportCapture struct {
	ID                    string    `json:"id"`
	ScheduleID            string    `json:"schedule_id"`
	TenantID              string    `json:"tenant_id"`
	From                  string    `json:"from"`
	To                    string    `json:"to"`
	PaymentsBefore        string    `json:"payments_before"`
	Timezone              string    `json:"timezone"`
	Kind                  string    `json:"kind"`
	InvoiceSourceID       string    `json:"invoice_source_id"`
	PaymentSourceID       string    `json:"payment_source_id"`
	InvoiceManifestSHA256 string    `json:"invoice_manifest_sha256"`
	PaymentManifestSHA256 string    `json:"payment_manifest_sha256"`
	WatermarkHash         string    `json:"watermark_hash"`
	WatermarkSequence     int64     `json:"watermark_sequence"`
	CloseAt               time.Time `json:"close_at"`
	CapturedAt            time.Time `json:"captured_at"`
	MissingInput          bool      `json:"missing_input"`
}
type ScheduleResult struct {
	Schedule ReportSchedule `json:"schedule"`
	Replay   bool           `json:"replay"`
}
type schedulePayload struct {
	Format string `json:"report_format"`
	ReportSchedule
}
type capturePayload struct {
	Format string `json:"report_format"`
	ReportCapture
}

func reportSpec(s ReportSchedule) finance.PeriodSpec {
	return finance.PeriodSpec{Kind: s.Kind, Timezone: s.Timezone, Anchor: s.Anchor}
}
func reportClock(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var t time.Time
	e := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&t)
	return auditproof.NormalizeTimestampUTC(t), e
}

// acceptReport appends the complete canonical payload and its projection in one
// controlled statement; the caller holds the tenant lock and owns the commit.
func acceptReport(ctx context.Context, tx pgx.Tx, tenant, principal, action, id string, now time.Time, payload any, events []Event) ([]Event, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	previous := auditproof.GenesisHash
	if len(events) > 0 {
		previous = events[len(events)-1].HashChain
	}
	e := Event{TenantID: tenant, Sequence: int64(len(events)) + 1, ID: "report:" + id, Actor: principal, Action: action, Resource: id, OccurredAt: now, Data: data}
	e.HashChain = auditproof.ComputeHashV2(Domain(tenant), previous, e.Record().Fields...)
	_, err = tx.Exec(ctx, `SELECT auditproof.accept_report_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, tenant, e.Sequence, e.ID, e.Actor, e.Action, e.Resource, e.OccurredAt, string(data), e.HashChain, previous, data)
	if err != nil {
		return nil, financeError(err)
	}
	return append(events, e), nil
}

func (s *Store) CreateReportScheduleChecked(ctx context.Context, tenant, principal string, in ScheduleCommand, check func([]Event) error) (ScheduleResult, error) {
	if check == nil || !validText(in.RequestID, 128) {
		return ScheduleResult{}, ErrInvalidInput
	}
	spec := finance.PeriodSpec{Kind: in.Kind, Timezone: in.Timezone, Anchor: in.Anchor}
	period, err := finance.PeriodAt(spec, in.FirstFrom)
	if err != nil {
		return ScheduleResult{}, ErrInvalidInput
	}
	in.Timezone = period.Timezone
	tx, events, err := s.beginReconciliation(ctx, tenant, principal, check)
	if err != nil {
		return ScheduleResult{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	schedules, _, err := verifyReportHistory(ctx, tx, tenant, events)
	if err != nil {
		return ScheduleResult{}, err
	}
	for _, old := range schedules {
		if old.RequestID == in.RequestID {
			if old.PrincipalID != principal || old.Kind != in.Kind || old.Timezone != in.Timezone || old.Anchor != in.Anchor || old.FirstFrom != in.FirstFrom {
				return ScheduleResult{}, ErrConflict
			}
			if err = finishReconciliation(ctx, tx, tenant, check); err != nil {
				return ScheduleResult{}, err
			}
			return ScheduleResult{Schedule: old, Replay: true}, nil
		}
	}
	now, err := reportClock(ctx, tx)
	if err != nil {
		return ScheduleResult{}, err
	}
	if !period.CloseAt.After(now) {
		return ScheduleResult{}, ErrInvalidInput
	}
	id, err := reconciliationID(ctx, tx)
	if err != nil {
		return ScheduleResult{}, err
	}
	schedule := ReportSchedule{ID: id, TenantID: tenant, PrincipalID: principal, RequestID: in.RequestID, Kind: in.Kind, Timezone: in.Timezone, Anchor: in.Anchor, FirstFrom: in.FirstFrom, CreatedAt: now}
	events, err = acceptReport(ctx, tx, tenant, principal, "report.schedule.created", id, now, schedulePayload{"auditproof-report-schedule-v1", schedule}, events)
	if err != nil {
		return ScheduleResult{}, err
	}
	if _, _, err = verifyReportHistory(ctx, tx, tenant, events); err != nil {
		return ScheduleResult{}, err
	}
	if err = finishReconciliation(ctx, tx, tenant, check); err != nil {
		return ScheduleResult{}, err
	}
	return ScheduleResult{Schedule: schedule}, nil
}

// reportSourceSelections reparses each accepted original once and records the
// selection at every prefix, so validating old captures stays bounded by history.
type reportInputs struct{ invoice, payment, invoiceHash, paymentHash string }

func reportSourceSelections(ctx context.Context, tx pgx.Tx, tenant string, events []Event) ([]reportInputs, error) {
	selections := make([]reportInputs, len(events)+1)
	for i, e := range events {
		selections[i+1] = selections[i]
		if e.Action != "finance.source.accepted" {
			continue
		}
		var data struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(e.Data, &data) != nil {
			return nil, ErrIntegrity
		}
		in, d, _, err := verifyFinanceRecordData(ctx, tx, tenant, "source", data.ID, events)
		if err != nil {
			return nil, err
		}
		if _, err = reconciliationSource(ctx, tx, tenant, data.ID, events); err != nil {
			return nil, err
		}
		switch d.Source.SourceType {
		case "invoice":
			selections[i+1].invoice, selections[i+1].invoiceHash = data.ID, finance.Digest(in.Manifest)
		case "payment":
			selections[i+1].payment, selections[i+1].paymentHash = data.ID, finance.Digest(in.Manifest)
		default:
			return nil, ErrIntegrity
		}
	}
	return selections, nil
}

func (s *Store) CaptureReportPeriodsChecked(ctx context.Context, tenant, principal, scheduleID string, limit int, check func([]Event) error) ([]ReportCapture, error) {
	if check == nil || limit < 1 || limit > 10 {
		return nil, ErrInvalidInput
	}
	tx, events, err := s.beginReconciliation(ctx, tenant, principal, check)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	schedules, captures, err := verifyReportHistory(ctx, tx, tenant, events)
	if err != nil {
		return nil, err
	}
	var schedule ReportSchedule
	for _, v := range schedules {
		if v.ID == scheduleID {
			schedule = v
		}
	}
	if schedule.ID == "" {
		return nil, ErrImportNotFound
	}
	from := schedule.FirstFrom
	for _, c := range captures {
		if c.ScheduleID == scheduleID {
			from = c.To
		}
	}
	selections, err := reportSourceSelections(ctx, tx, tenant, events)
	if err != nil {
		return nil, err
	}
	selected := selections[len(events)]
	invoice, payment, ih, ph := selected.invoice, selected.payment, selected.invoiceHash, selected.paymentHash
	out := []ReportCapture{}
	for len(out) < limit {
		p, e := finance.PeriodAt(reportSpec(schedule), from)
		if e != nil {
			return nil, ErrIntegrity
		}
		now, e := reportClock(ctx, tx)
		if e != nil {
			return nil, e
		}
		if p.CloseAt.After(now) {
			break
		}
		id, e := reconciliationID(ctx, tx)
		if e != nil {
			return nil, e
		}
		hash := auditproof.GenesisHash
		if len(events) > 0 {
			hash = events[len(events)-1].HashChain
		}
		c := ReportCapture{ID: id, ScheduleID: scheduleID, TenantID: tenant, From: p.From, To: p.To, PaymentsBefore: p.PaymentsBefore, Timezone: p.Timezone, Kind: p.Kind, InvoiceSourceID: invoice, PaymentSourceID: payment, InvoiceManifestSHA256: ih, PaymentManifestSHA256: ph, WatermarkHash: hash, WatermarkSequence: int64(len(events)), CloseAt: p.CloseAt, CapturedAt: now, MissingInput: invoice == "" || payment == ""}
		events, e = acceptReport(ctx, tx, tenant, principal, "report.period.captured", id, now, capturePayload{"auditproof-report-capture-v1", c}, events)
		if e != nil {
			return nil, e
		}
		out = append(out, c)
		from = p.To
	}
	if _, _, err = verifyReportHistory(ctx, tx, tenant, events); err != nil {
		return nil, err
	}
	if err = finishReconciliation(ctx, tx, tenant, check); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) ListReportSchedulesChecked(ctx context.Context, tenant string, check func([]Event) error) ([]ReportSchedule, error) {
	tx, events, err := s.beginReconciliation(ctx, tenant, "read-report", check)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	schedules, _, err := verifyReportHistory(ctx, tx, tenant, events)
	if err != nil {
		return nil, err
	}
	if err = finishReconciliation(ctx, tx, tenant, check); err != nil {
		return nil, err
	}
	return schedules, nil
}
func (s *Store) ListReportCapturesChecked(ctx context.Context, tenant, scheduleID string, check func([]Event) error) ([]ReportCapture, error) {
	tx, events, err := s.beginReconciliation(ctx, tenant, "read-report", check)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	schedules, captures, err := verifyReportHistory(ctx, tx, tenant, events)
	if err != nil {
		return nil, err
	}
	found := false
	for _, v := range schedules {
		if v.ID == scheduleID {
			found = true
		}
	}
	if !found {
		return nil, ErrImportNotFound
	}
	out := []ReportCapture{}
	for _, v := range captures {
		if v.ScheduleID == scheduleID {
			out = append(out, v)
		}
	}
	if err = finishReconciliation(ctx, tx, tenant, check); err != nil {
		return nil, err
	}
	return out, nil
}

// verifyReportHistory binds every projection to an exact accepted event and
// every accepted report event to a projection, including deleted-row attacks.
func verifyReportHistory(ctx context.Context, tx pgx.Tx, tenant string, events []Event) ([]ReportSchedule, []ReportCapture, error) {
	schedules := []ReportSchedule{}
	captures := []ReportCapture{}
	selections, err := reportSourceSelections(ctx, tx, tenant, events)
	if err != nil {
		return nil, nil, err
	}
	seen := map[int64]bool{}
	byID := map[string]ReportSchedule{}
	next := map[string]string{}
	scheduleSequences := map[string]int64{}
	for _, table := range []string{"report_schedules", "report_captures"} {
		rows, err := tx.Query(ctx, `SELECT id::text,payload,event_sequence FROM auditproof.`+table+` WHERE tenant_id=$1 ORDER BY event_sequence`, tenant)
		if err != nil {
			return nil, nil, err
		}
		type record struct {
			id   string
			data []byte
			seq  int64
		}
		records := []record{}
		for rows.Next() {
			var r record
			if err = rows.Scan(&r.id, &r.data, &r.seq); err != nil {
				rows.Close()
				return nil, nil, err
			}
			records = append(records, r)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, nil, err
		}
		for _, r := range records {
			if r.seq < 1 || r.seq > int64(len(events)) || seen[r.seq] {
				return nil, nil, ErrIntegrity
			}
			seen[r.seq] = true
			e := events[r.seq-1]
			if e.Resource != r.id || e.ID != "report:"+r.id || !bytes.Equal(e.Data, r.data) {
				return nil, nil, ErrIntegrity
			}
			if table == "report_schedules" {
				var p schedulePayload
				if json.Unmarshal(r.data, &p) != nil {
					return nil, nil, ErrIntegrity
				}
				canonical, _ := json.Marshal(p)
				period, err := finance.PeriodAt(reportSpec(p.ReportSchedule), p.FirstFrom)
				if err != nil || !bytes.Equal(canonical, r.data) || p.Format != "auditproof-report-schedule-v1" || p.ID != r.id || p.TenantID != tenant || p.PrincipalID != e.Actor || e.Action != "report.schedule.created" || !p.CreatedAt.Equal(e.OccurredAt) || !period.CloseAt.After(p.CreatedAt) || !validText(p.RequestID, 128) {
					return nil, nil, ErrIntegrity
				}
				var request string
				if err = tx.QueryRow(ctx, `SELECT request_id FROM auditproof.report_schedules WHERE tenant_id=$1 AND id::text=$2`, tenant, r.id).Scan(&request); err != nil {
					return nil, nil, err
				}
				if request != p.RequestID {
					return nil, nil, ErrIntegrity
				}
				schedules = append(schedules, p.ReportSchedule)
				byID[p.ID] = p.ReportSchedule
				scheduleSequences[p.ID] = r.seq
				next[p.ID] = p.FirstFrom
			} else {
				var p capturePayload
				if json.Unmarshal(r.data, &p) != nil {
					return nil, nil, ErrIntegrity
				}
				canonical, _ := json.Marshal(p)
				schedule, ok := byID[p.ScheduleID]
				period, err := finance.PeriodAt(reportSpec(schedule), p.From)
				if !ok || scheduleSequences[p.ScheduleID] >= r.seq || err != nil || !bytes.Equal(canonical, r.data) || p.Format != "auditproof-report-capture-v1" || p.ID != r.id || p.TenantID != tenant || e.Action != "report.period.captured" || next[p.ScheduleID] != p.From || p.To != period.To || p.PaymentsBefore != period.PaymentsBefore || p.Kind != period.Kind || p.Timezone != period.Timezone || !p.CloseAt.Equal(period.CloseAt) || p.CapturedAt.Before(p.CloseAt) || !p.CapturedAt.Equal(e.OccurredAt) || p.WatermarkSequence != r.seq-1 {
					return nil, nil, ErrIntegrity
				}
				hash := auditproof.GenesisHash
				if p.WatermarkSequence > 0 {
					hash = events[p.WatermarkSequence-1].HashChain
				}
				if p.WatermarkHash != hash {
					return nil, nil, ErrIntegrity
				}
				selected := selections[p.WatermarkSequence]
				inv, pay, ih, ph := selected.invoice, selected.payment, selected.invoiceHash, selected.paymentHash
				if inv != p.InvoiceSourceID || pay != p.PaymentSourceID || ih != p.InvoiceManifestSHA256 || ph != p.PaymentManifestSHA256 || p.MissingInput != (inv == "" || pay == "") {
					return nil, nil, ErrIntegrity
				}
				var sid, from string
				if err = tx.QueryRow(ctx, `SELECT schedule_id::text,period_from FROM auditproof.report_captures WHERE tenant_id=$1 AND id::text=$2`, tenant, r.id).Scan(&sid, &from); err != nil {
					return nil, nil, err
				}
				if sid != p.ScheduleID || from != p.From {
					return nil, nil, ErrIntegrity
				}
				// A schedule must already exist at the captured watermark.
				if schedule.CreatedAt.After(p.CapturedAt) {
					return nil, nil, ErrIntegrity
				}
				captures = append(captures, p.ReportCapture)
				next[p.ScheduleID] = p.To
			}
		}
	}
	for _, e := range events {
		if (e.Action == "report.schedule.created" || e.Action == "report.period.captured") && !seen[e.Sequence] {
			return nil, nil, ErrIntegrity
		}
	}
	if len(schedules) > 10 || len(captures) > 1000 {
		return nil, nil, ErrIntegrity
	}
	return schedules, captures, nil
}
