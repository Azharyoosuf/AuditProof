package ledger

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"github.com/jackc/pgx/v5"
)

type ReportCommand struct{ RequestID, CaptureID, ExpectedPreviousSHA256, Reason string }
type ReportResult struct {
	Report         reports.Manifest `json:"report"`
	ManifestSHA256 string           `json:"manifest_sha256"`
	Event          Event            `json:"event"`
	Replay         bool             `json:"replay"`
}
type ReportExportSnapshot struct {
	Events  []Event
	Reports [][]byte
	Sources []FinanceInput
}
type reportEvent struct {
	Format         string `json:"report_format"`
	ID             string `json:"id"`
	PrincipalID    string `json:"principal_id"`
	CaptureID      string `json:"capture_id"`
	ManifestSHA256 string `json:"manifest_sha256"`
}
type reportRequest struct {
	RequestID              string `json:"request_id"`
	CaptureID              string `json:"capture_id"`
	ExpectedPreviousSHA256 string `json:"expected_previous_sha256"`
	Reason                 string `json:"reason"`
	PrincipalID            string `json:"principal_id"`
}

func reportCommandBytes(principal string, in ReportCommand) []byte {
	b, _ := json.Marshal(reportRequest{in.RequestID, in.CaptureID, in.ExpectedPreviousSHA256, in.Reason, principal})
	return b
}
func captureSelection(c ReportCapture) reports.Selection {
	return reports.Selection{CapturedAt: c.CapturedAt, WatermarkSequence: c.WatermarkSequence, WatermarkHash: c.WatermarkHash, InvoiceSourceID: c.InvoiceSourceID, PaymentSourceID: c.PaymentSourceID, InvoiceManifestSHA256: c.InvoiceManifestSHA256, PaymentManifestSHA256: c.PaymentManifestSHA256, MissingInput: c.MissingInput}
}
func capturePeriod(c ReportCapture) finance.Period {
	return finance.Period{Kind: c.Kind, Timezone: c.Timezone, From: c.From, To: c.To, PaymentsBefore: c.PaymentsBefore, CloseAt: c.CloseAt}
}
func equalReportPeriod(a, b finance.Period) bool {
	if !a.CloseAt.Equal(b.CloseAt) {
		return false
	}
	a.CloseAt = b.CloseAt
	return a == b
}
func equalReportSelection(a, b reports.Selection) bool {
	if !a.CapturedAt.Equal(b.CapturedAt) {
		return false
	}
	a.CapturedAt = b.CapturedAt
	return a == b
}
func computeReport(ctx context.Context, tx pgx.Tx, tenant string, m reports.Manifest, events []Event) (reports.Manifest, error) {
	var invoice, payment *finance.Source
	for _, v := range []struct {
		id  string
		dst **finance.Source
	}{{m.Selection.InvoiceSourceID, &invoice}, {m.Selection.PaymentSourceID, &payment}} {
		if v.id != "" {
			source, e := reconciliationSource(ctx, tx, tenant, v.id, events)
			if e != nil {
				return m, e
			}
			*v.dst = &source
		}
	}
	computed, e := reports.Compute(m, invoice, payment)
	if e != nil {
		return m, ErrIntegrity
	}
	return computed, nil
}

func (s *Store) beginReportSnapshot(ctx context.Context, tenant, principal string, check func([]Event) error) (pgx.Tx, []Event, error) {
	if check == nil || ValidateTenant(tenant) != nil || !validText(principal, 128) {
		return nil, nil, ErrInvalidInput
	}
	tx, e := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if e != nil {
		return nil, nil, e
	}
	fail := func(err error) (pgx.Tx, []Event, error) {
		_ = tx.Rollback(context.WithoutCancel(ctx))
		return nil, nil, err
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, auditproof.AdvisoryLockKey("auditproof.events", tenant)); e != nil {
		return fail(e)
	}
	var count, size int64
	e = tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(octet_length(data)+octet_length(event_id)+octet_length(actor)+octet_length(action)+octet_length(resource)+octet_length(tenant_id)+octet_length(hash_chain)+128),0)::bigint FROM (SELECT * FROM auditproof.events WHERE tenant_id=$1 ORDER BY sequence LIMIT 10001) bounded`, tenant).Scan(&count, &size)
	if e != nil {
		return fail(e)
	}
	if count > 10000 || size > financeExportBytes {
		return fail(ErrSnapshotLimit)
	}
	events, e := checkedImportHistory(ctx, tx, tenant, check)
	if e != nil {
		return fail(e)
	}
	if e = financeParentCoverage(ctx, tx, tenant, events); e != nil {
		return fail(e)
	}
	return tx, events, nil
}

// verifySnapshots checks the projection, command registry and compact events in
// both directions, then recomputes financial assertions from accepted originals.
func verifySnapshots(ctx context.Context, tx pgx.Tx, tenant string, events []Event) ([]ReportResult, []ReportCapture, error) {
	// Bound raw projection memory before materializing any report manifest.
	var manifestCount, manifestBytes int64
	if err := tx.QueryRow(ctx, `SELECT count(*),coalesce(sum(octet_length(manifest)),0)::bigint FROM (SELECT manifest FROM auditproof.report_snapshots WHERE tenant_id=$1 ORDER BY event_sequence LIMIT 1001) bounded`, tenant).Scan(&manifestCount, &manifestBytes); err != nil {
		return nil, nil, err
	}
	if manifestCount > 1000 || manifestBytes > financeExportBytes {
		return nil, nil, ErrSnapshotLimit
	}
	_, captures, e := verifyReportHistory(ctx, tx, tenant, events)
	if e != nil {
		return nil, nil, e
	}
	capByID := map[string]ReportCapture{}
	for _, c := range captures {
		capByID[c.ID] = c
	}
	selections, e := reportSourceSelections(ctx, tx, tenant, events)
	if e != nil {
		return nil, nil, e
	}
	rows, e := tx.Query(ctx, `SELECT id::text,capture_id::text,version,manifest,manifest_sha256,event_sequence FROM auditproof.report_snapshots WHERE tenant_id=$1 ORDER BY event_sequence LIMIT 1001`, tenant)
	if e != nil {
		return nil, nil, e
	}
	type record struct {
		id, capture, hash string
		version           int
		raw               []byte
		seq               int64
	}
	records := []record{}
	for rows.Next() {
		var r record
		if e = rows.Scan(&r.id, &r.capture, &r.version, &r.raw, &r.hash, &r.seq); e != nil {
			rows.Close()
			return nil, nil, e
		}
		records = append(records, r)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, nil, e
	}
	if len(records) > 1000 {
		return nil, nil, ErrIntegrity
	}
	out := []ReportResult{}
	seen := map[int64]bool{}
	last := map[string]ReportResult{}
	requests := map[string]bool{}
	for _, r := range records {
		m, err := reports.Decode(r.raw)
		if err != nil {
			return nil, nil, ErrIntegrity
		}
		c, ok := capByID[m.CaptureID]
		if !ok || r.seq < 1 || r.seq > int64(len(events)) || seen[r.seq] || m.ID != r.id || m.TenantID != tenant || m.CaptureID != r.capture || m.Version != r.version || finance.Digest(r.raw) != r.hash || requests[m.RequestID] {
			return nil, nil, ErrIntegrity
		}
		event := events[r.seq-1]
		summary, _ := json.Marshal(reportEvent{"auditproof-report-event-v1", m.ID, m.PrincipalID, m.CaptureID, r.hash})
		if event.ID != "report-version:"+m.ID || event.Action != "report.snapshot.issued" || event.Resource != m.ID || event.Actor != m.PrincipalID || !event.OccurredAt.Equal(m.IssuedAt) || !bytes.Equal(event.Data, summary) || !equalReportPeriod(m.Period, capturePeriod(c)) {
			return nil, nil, ErrIntegrity
		}
		parent := last[m.CaptureID]
		if parent.Report.ID == "" {
			if m.Version != 1 || m.PreviousID != "" || m.PreviousSHA256 != "" || !equalReportSelection(m.Selection, captureSelection(c)) {
				return nil, nil, ErrIntegrity
			}
		} else {
			if m.Version != parent.Report.Version+1 || m.PreviousID != parent.Report.ID || m.PreviousSHA256 != parent.ManifestSHA256 || !validText(m.Reason, 2000) || m.Selection.WatermarkSequence != r.seq-1 || !m.Selection.CapturedAt.Equal(m.IssuedAt) {
				return nil, nil, ErrIntegrity
			}
		}
		sel := m.Selection
		if sel.WatermarkSequence < 0 || sel.WatermarkSequence >= r.seq || sel.CapturedAt.After(m.IssuedAt) {
			return nil, nil, ErrIntegrity
		}
		watermark := auditproof.GenesisHash
		if sel.WatermarkSequence > 0 {
			watermark = events[sel.WatermarkSequence-1].HashChain
		}
		selected := selections[sel.WatermarkSequence]
		if sel.WatermarkHash != watermark || sel.InvoiceSourceID != selected.invoice || sel.PaymentSourceID != selected.payment || sel.InvoiceManifestSHA256 != selected.invoiceHash || sel.PaymentManifestSHA256 != selected.paymentHash || sel.MissingInput != (selected.invoice == "" || selected.payment == "") {
			return nil, nil, ErrIntegrity
		}
		recomputed, err := computeReport(ctx, tx, tenant, m, events)
		if err != nil {
			return nil, nil, err
		}
		canonical, err := reports.Encode(recomputed)
		if err != nil || !bytes.Equal(canonical, r.raw) {
			return nil, nil, ErrIntegrity
		}
		command := reportCommandBytes(m.PrincipalID, ReportCommand{m.RequestID, m.CaptureID, m.PreviousSHA256, m.Reason})
		var stored []byte
		var rid, digest string
		if err = tx.QueryRow(ctx, `SELECT report_id::text,command,command_sha256 FROM auditproof.report_commands WHERE tenant_id=$1 AND request_id=$2`, tenant, m.RequestID).Scan(&rid, &stored, &digest); err != nil {
			return nil, nil, ErrIntegrity
		}
		if rid != m.ID || !bytes.Equal(stored, command) || digest != finance.Digest(command) {
			return nil, nil, ErrIntegrity
		}
		result := ReportResult{Report: m, ManifestSHA256: r.hash, Event: event}
		out = append(out, result)
		last[m.CaptureID] = result
		seen[r.seq] = true
		requests[m.RequestID] = true
	}
	var count int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM auditproof.report_commands WHERE tenant_id=$1`, tenant).Scan(&count); e != nil {
		return nil, nil, e
	}
	if count != len(out) {
		return nil, nil, ErrIntegrity
	}
	for _, event := range events {
		if event.Action == "report.snapshot.issued" && !seen[event.Sequence] {
			return nil, nil, ErrIntegrity
		}
	}
	return out, captures, nil
}

func issueSnapshot(ctx context.Context, tx pgx.Tx, tenant, principal string, in ReportCommand, events []Event, existing []ReportResult, captures []ReportCapture) (ReportResult, []Event, error) {
	for _, old := range existing {
		if old.Report.RequestID == in.RequestID {
			if !bytes.Equal(reportCommandBytes(old.Report.PrincipalID, ReportCommand{old.Report.RequestID, old.Report.CaptureID, old.Report.PreviousSHA256, old.Report.Reason}), reportCommandBytes(principal, in)) {
				return ReportResult{}, events, ErrConflict
			}
			old.Replay = true
			return old, events, nil
		}
	}
	var c ReportCapture
	for _, v := range captures {
		if v.ID == in.CaptureID {
			c = v
		}
	}
	if c.ID == "" {
		return ReportResult{}, events, ErrImportNotFound
	}
	var parent ReportResult
	for _, v := range existing {
		if v.Report.CaptureID == c.ID {
			parent = v
		}
	}
	if parent.ManifestSHA256 != in.ExpectedPreviousSHA256 {
		return ReportResult{}, events, ErrConflict
	}
	if parent.Report.ID == "" && in.Reason != "" {
		return ReportResult{}, events, ErrInvalidInput
	}
	if parent.Report.ID != "" && (!validText(in.Reason, 2000) || parent.Report.Version >= reports.MaxVersions) {
		return ReportResult{}, events, ErrInvalidInput
	}
	now, e := reportClock(ctx, tx)
	if e != nil {
		return ReportResult{}, events, e
	}
	id, e := reconciliationID(ctx, tx)
	if e != nil {
		return ReportResult{}, events, e
	}
	selection := captureSelection(c)
	if parent.Report.ID != "" {
		selections, err := reportSourceSelections(ctx, tx, tenant, events)
		if err != nil {
			return ReportResult{}, events, err
		}
		v := selections[len(events)]
		hash := auditproof.GenesisHash
		if len(events) > 0 {
			hash = events[len(events)-1].HashChain
		}
		selection = reports.Selection{CapturedAt: now, WatermarkSequence: int64(len(events)), WatermarkHash: hash, InvoiceSourceID: v.invoice, PaymentSourceID: v.payment, InvoiceManifestSHA256: v.invoiceHash, PaymentManifestSHA256: v.paymentHash, MissingInput: v.invoice == "" || v.payment == ""}
	}
	m := reports.Manifest{Format: reports.Format, TenantID: tenant, ID: id, PrincipalID: principal, RequestID: in.RequestID, CaptureID: c.ID, Version: parent.Report.Version + 1, PreviousID: parent.Report.ID, PreviousSHA256: parent.ManifestSHA256, Reason: in.Reason, IssuedAt: now, Period: capturePeriod(c), Selection: selection}
	m, e = computeReport(ctx, tx, tenant, m, events)
	if e != nil {
		return ReportResult{}, events, e
	}
	raw, e := reports.Encode(m)
	if e != nil {
		return ReportResult{}, events, ErrInvalidInput
	}
	digest := finance.Digest(raw)
	data, _ := json.Marshal(reportEvent{"auditproof-report-event-v1", id, principal, c.ID, digest})
	previous := auditproof.GenesisHash
	if len(events) > 0 {
		previous = events[len(events)-1].HashChain
	}
	event := Event{TenantID: tenant, Sequence: int64(len(events)) + 1, ID: "report-version:" + id, Actor: principal, Action: "report.snapshot.issued", Resource: id, OccurredAt: now, Data: data}
	event.HashChain = auditproof.ComputeHashV2(Domain(tenant), previous, event.Record().Fields...)
	command := reportCommandBytes(principal, in)
	_, e = tx.Exec(ctx, `SELECT auditproof.accept_report_snapshot_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, tenant, event.Sequence, event.ID, principal, event.Action, id, now, string(data), event.HashChain, previous, raw, command)
	if e != nil {
		return ReportResult{}, events, financeError(e)
	}
	return ReportResult{Report: m, ManifestSHA256: digest, Event: event}, append(events, event), nil
}

func (s *Store) CreateReportChecked(ctx context.Context, tenant, principal string, in ReportCommand, check func([]Event) error) (ReportResult, error) {
	if check == nil || reports.ValidateCommand(in.RequestID, in.Reason, in.ExpectedPreviousSHA256 != "") != nil || strings.HasPrefix(in.RequestID, "auto:") || !validText(in.CaptureID, 36) {
		return ReportResult{}, ErrInvalidInput
	}
	tx, events, e := s.beginReportSnapshot(ctx, tenant, principal, check)
	if e != nil {
		return ReportResult{}, e
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	existing, captures, e := verifySnapshots(ctx, tx, tenant, events)
	if e != nil {
		return ReportResult{}, e
	}
	result, events, e := issueSnapshot(ctx, tx, tenant, principal, in, events, existing, captures)
	if e != nil {
		return ReportResult{}, e
	}
	if _, _, e = verifySnapshots(ctx, tx, tenant, events); e != nil {
		return ReportResult{}, e
	}
	if e = finishReconciliation(ctx, tx, tenant, check); e != nil {
		return ReportResult{}, e
	}
	return result, nil
}
func (s *Store) IssueDueReportsChecked(ctx context.Context, tenant, principal string, limit int, check func([]Event) error) ([]ReportResult, error) {
	if check == nil || limit < 1 || limit > 10 {
		return nil, ErrInvalidInput
	}
	tx, events, e := s.beginReportSnapshot(ctx, tenant, principal, check)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	existing, captures, e := verifySnapshots(ctx, tx, tenant, events)
	if e != nil {
		return nil, e
	}
	out := []ReportResult{}
	issued := map[string]bool{}
	for _, r := range existing {
		issued[r.Report.CaptureID] = true
	}
	for _, c := range captures {
		if issued[c.ID] {
			continue
		}
		var r ReportResult
		r, events, e = issueSnapshot(ctx, tx, tenant, principal, ReportCommand{RequestID: "auto:" + c.ID, CaptureID: c.ID}, events, existing, captures)
		if e != nil {
			return nil, e
		}
		existing = append(existing, r)
		out = append(out, r)
		if len(out) == limit {
			break
		}
	}
	if _, _, e = verifySnapshots(ctx, tx, tenant, events); e != nil {
		return nil, e
	}
	if e = finishReconciliation(ctx, tx, tenant, check); e != nil {
		return nil, e
	}
	return out, nil
}
func (s *Store) ReadReportChecked(ctx context.Context, tenant, reportID string, check func([]Event) error) (ReportResult, error) {
	tx, events, e := s.beginReportSnapshot(ctx, tenant, "read-report", check)
	if e != nil {
		return ReportResult{}, e
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	all, _, e := verifySnapshots(ctx, tx, tenant, events)
	if e != nil {
		return ReportResult{}, e
	}
	for _, r := range all {
		if r.Report.ID == reportID {
			if e = finishReconciliation(ctx, tx, tenant, check); e != nil {
				return ReportResult{}, e
			}
			return r, nil
		}
	}
	return ReportResult{}, ErrImportNotFound
}
func (s *Store) ListReportsChecked(ctx context.Context, tenant, captureID string, check func([]Event) error) ([]ReportResult, error) {
	if !validText(captureID, 36) {
		return nil, ErrInvalidInput
	}
	tx, events, e := s.beginReportSnapshot(ctx, tenant, "read-report", check)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	all, captures, e := verifySnapshots(ctx, tx, tenant, events)
	if e != nil {
		return nil, e
	}
	found := false
	for _, c := range captures {
		found = found || c.ID == captureID
	}
	if !found {
		return nil, ErrImportNotFound
	}
	out := []ReportResult{}
	for _, r := range all {
		if r.Report.CaptureID == captureID {
			out = append(out, r)
		}
	}
	if e = finishReconciliation(ctx, tx, tenant, check); e != nil {
		return nil, e
	}
	return out, nil
}

func (s *Store) ReportExportChecked(ctx context.Context, tenant, reportID string, retainedCount int64, check func([]Event) error) (ReportExportSnapshot, error) {
	var out ReportExportSnapshot
	if retainedCount < 0 || !validText(reportID, 36) {
		return out, ErrInvalidInput
	}
	tx, events, e := s.beginReportSnapshot(ctx, tenant, "export-report", check)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if retainedCount > int64(len(events)) {
		return out, ErrIntegrity
	}
	var size int64
	// Bound the actual retained transfer before loading manifests: all prefix
	// metadata, plus originals selected by the requested version and its ancestors.
	e = tx.QueryRow(ctx, `WITH selected AS (
 SELECT capture_id,version FROM auditproof.report_snapshots WHERE tenant_id=$1 AND id::text=$2
 ), original_ids AS (
 SELECT convert_from(r.manifest,'UTF8')::jsonb->'selection'->>'invoice_source_id' id FROM auditproof.report_snapshots r JOIN selected s ON r.capture_id=s.capture_id AND r.version<=s.version WHERE r.tenant_id=$1
 UNION SELECT convert_from(r.manifest,'UTF8')::jsonb->'selection'->>'payment_source_id' FROM auditproof.report_snapshots r JOIN selected s ON r.capture_id=s.capture_id AND r.version<=s.version WHERE r.tenant_id=$1
 ) SELECT coalesce(sum(n),0)::bigint FROM (
 SELECT octet_length(manifest) n FROM auditproof.report_snapshots WHERE tenant_id=$1 AND event_sequence<=$3
 UNION ALL SELECT octet_length(manifest)+CASE WHEN id::text IN (SELECT id FROM original_ids) THEN octet_length(original) ELSE 0 END n FROM auditproof.finance_sources WHERE tenant_id=$1 AND event_sequence<=$3
 UNION ALL SELECT octet_length(data)+octet_length(event_id)+octet_length(actor)+octet_length(action)+octet_length(resource)+octet_length(tenant_id)+octet_length(hash_chain)+128 n FROM auditproof.events WHERE tenant_id=$1 AND sequence<=$3
 ) sizes`, tenant, reportID, retainedCount).Scan(&size)
	if e != nil {
		return out, e
	}
	if size > financeExportBytes {
		return out, ErrSnapshotLimit
	}
	all, _, e := verifySnapshots(ctx, tx, tenant, events)
	if e != nil {
		return out, e
	}
	var selected ReportResult
	for _, r := range all {
		if r.Report.ID == reportID {
			selected = r
		}
	}
	if selected.Report.ID == "" {
		return out, ErrImportNotFound
	}
	if selected.Event.Sequence > retainedCount {
		return out, ErrExportPending
	}
	selectedSources := map[string]bool{}
	for _, r := range all {
		if r.Report.CaptureID == selected.Report.CaptureID && r.Report.Version <= selected.Report.Version {
			if r.Event.Sequence > retainedCount {
				return out, ErrExportPending
			}
			selectedSources[r.Report.Selection.InvoiceSourceID] = true
			selectedSources[r.Report.Selection.PaymentSourceID] = true
		}
	}
	out.Events = append([]Event{}, events[:int(retainedCount)]...)
	out.Reports = [][]byte{}
	out.Sources = []FinanceInput{}
	size = 0
	for _, event := range out.Events {
		size += int64(len(event.Data) + len(event.ID) + len(event.Actor) + len(event.Action) + len(event.Resource) + len(event.TenantID) + len(event.HashChain) + 128)
	}
	for _, r := range all {
		if r.Event.Sequence <= retainedCount {
			raw, err := reports.Encode(r.Report)
			if err != nil {
				return out, ErrIntegrity
			}
			out.Reports = append(out.Reports, raw)
			size += int64(len(raw))
		}
	}
	for _, event := range out.Events {
		if event.Action != "finance.source.accepted" {
			continue
		}
		in, _, _, err := verifyFinanceRecord(ctx, tx, tenant, "source", event.Resource, events)
		if err != nil {
			return out, err
		}
		if !selectedSources[event.Resource] {
			in.Original = nil
		}
		in.RequestID = ""
		out.Sources = append(out.Sources, in)
		size += int64(len(in.Manifest) + len(in.Original))
	}
	if size > financeExportBytes {
		return ReportExportSnapshot{}, ErrSnapshotLimit
	}
	if e = finishReconciliation(ctx, tx, tenant, check); e != nil {
		return ReportExportSnapshot{}, e
	}
	return out, nil
}
