package ledger

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestReportSnapshotsRequireCheck(t *testing.T) {
	s := &Store{}
	ctx := context.Background()
	if _, e := s.CreateReportChecked(ctx, "t", "p", ReportCommand{}, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.IssueDueReportsChecked(ctx, "t", "p", 1, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.ReadReportChecked(ctx, "t", "r", nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.ListReportsChecked(ctx, "t", "c", nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.ReportExportChecked(ctx, "t", "r", 0, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
}
func TestReportSnapshotsInvalidCommandsNoDB(t *testing.T) {
	const captureID = "018f0f00-0000-7000-8000-000000000001"
	for _, tc := range []struct{ name, request, reason, previous string }{
		{name: "empty request"},
		{name: "long request", request: strings.Repeat("r", 129)},
		{name: "request leading space", request: " request"},
		{name: "request trailing space", request: "request "},
		{name: "request whitespace", request: "   "},
		{name: "request C1 control", request: "request\u0085x"},
		{name: "initial reason", request: "request", reason: "initial"},
		{name: "empty amendment reason", request: "request", previous: strings.Repeat("a", 64)},
		{name: "whitespace amendment reason", request: "request", reason: " ", previous: strings.Repeat("a", 64)},
		{name: "amendment leading space", request: "request", reason: " reason", previous: strings.Repeat("a", 64)},
		{name: "amendment trailing space", request: "request", reason: "reason ", previous: strings.Repeat("a", 64)},
		{name: "amendment C1 control", request: "request", reason: "reason\u0085x", previous: strings.Repeat("a", 64)},
		{name: "long amendment reason", request: "request", reason: strings.Repeat("r", 2001), previous: strings.Repeat("a", 64)},
		{name: "reserved worker alias", request: "auto:" + captureID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Store{}
			_, err := s.CreateReportChecked(context.Background(), "tenant", "reviewer", ReportCommand{RequestID: tc.request, CaptureID: captureID, ExpectedPreviousSHA256: tc.previous, Reason: tc.reason}, func([]Event) error { t.Fatal("invalid command reached history check"); return nil })
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("invalid command: %v", err)
			}
		})
	}
}

func TestReportSnapshotsPostgres(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("requires explicitly approved disposable PostgreSQL fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	control, e := pgx.Connect(ctx, base)
	if e != nil {
		t.Fatal("connect approved fixture")
	}
	defer control.Close(context.Background())
	random := make([]byte, 10)
	if _, e = rand.Read(random); e != nil {
		t.Fatal(e)
	}
	suffix := hex.EncodeToString(random)
	name := "ap_snapshots_" + suffix
	if _, e = control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	defer func() {
		_, e := control.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
		if e != nil {
			t.Error(e)
		}
	}()
	u, e := url.Parse(base)
	if e != nil {
		t.Fatal(e)
	}
	u.Path = "/" + name
	admin, e := pgx.Connect(ctx, u.String())
	if e != nil {
		t.Fatal("open isolated database")
	}
	defer admin.Close(context.Background())
	if e = migrations.Apply(ctx, admin); e != nil {
		t.Fatal(e)
	}
	if _, e = control.Exec(ctx, "CREATE ROLE "+pgx.Identifier{name}.Sanitize()+" LOGIN PASSWORD '"+suffix+"' INHERIT"); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, e := control.Exec(context.Background(), "DROP ROLE "+pgx.Identifier{name}.Sanitize()); e != nil {
			t.Error(e)
		}
	}()
	if _, e = control.Exec(ctx, "GRANT auditproof_app TO "+pgx.Identifier{name}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	u.User = url.UserPassword(name, suffix)
	s, e := New(ctx, u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s2, e := New(ctx, u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer s2.Close()
	check := func([]Event) error { return nil }

	seed := func(tenant string, zones ...string) ReportSchedule {
		zone := "UTC"
		if len(zones) > 0 {
			zone = zones[0]
		}
		t.Helper()
		tx, events, e := s.beginReconciliation(ctx, tenant, "maker", check)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		id, e := reconciliationID(ctx, tx)
		if e != nil {
			t.Fatal(e)
		}
		schedule := ReportSchedule{ID: id, TenantID: tenant, PrincipalID: "maker", RequestID: "seed", Kind: "year", Timezone: zone, FirstFrom: "2000-01-01", CreatedAt: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}
		if _, e = acceptReport(ctx, tx, tenant, "maker", "report.schedule.created", id, schedule.CreatedAt, schedulePayload{"auditproof-report-schedule-v1", schedule}, events); e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
		return schedule
	}

	aliasSchedule := seed("alias")
	aliasCaptures, e := s.CaptureReportPeriodsChecked(ctx, "alias", "worker", aliasSchedule.ID, 2, check)
	if e != nil || len(aliasCaptures) != 2 {
		t.Fatal(e)
	}
	_, e = s.CreateReportChecked(ctx, "alias", "reviewer", ReportCommand{RequestID: "auto:" + aliasCaptures[1].ID, CaptureID: aliasCaptures[0].ID}, check)
	if !errors.Is(e, ErrInvalidInput) {
		t.Fatal("manual worker request alias accepted", e)
	}
	aliasVersions, e := s.ListReportsChecked(ctx, "alias", aliasCaptures[0].ID, check)
	if e != nil || len(aliasVersions) != 0 {
		t.Fatal("reserved alias mutated report history", e)
	}
	aliasIssued, e := s.IssueDueReportsChecked(ctx, "alias", "worker", 2, check)
	if e != nil || len(aliasIssued) != 2 || aliasIssued[1].Report.CaptureID != aliasCaptures[1].ID {
		t.Fatal("reserved alias blocked automatic issuance", e)
	}

	for _, zone := range []string{"Asia/Kolkata", "America/New_York"} {
		tenant := "zone-" + zone
		schedule := seed(tenant, zone)
		caps, err := s.CaptureReportPeriodsChecked(ctx, tenant, "worker", schedule.ID, 1, check)
		if err != nil || len(caps) != 1 {
			t.Fatal("non-UTC capture", zone, err)
		}
		initial, err := s.CreateReportChecked(ctx, tenant, "reviewer", ReportCommand{RequestID: "initial", CaptureID: caps[0].ID}, check)
		if err != nil {
			t.Fatal("non-UTC issuance", zone, err)
		}
		amended, err := s.CreateReportChecked(ctx, tenant, "reviewer", ReportCommand{RequestID: "amend", CaptureID: caps[0].ID, ExpectedPreviousSHA256: initial.ManifestSHA256, Reason: "recompute"}, check)
		if err != nil {
			t.Fatal("non-UTC amendment", zone, err)
		}
		if _, err = s.ReportExportChecked(ctx, tenant, amended.Report.ID, amended.Event.Sequence, check); err != nil {
			t.Fatal("non-UTC export", zone, err)
		}
	}
	schedule := seed("snap")
	captures, e := s.CaptureReportPeriodsChecked(ctx, "snap", "worker", schedule.ID, 2, check)
	if e != nil || len(captures) != 2 {
		t.Fatal(e)
	}
	first, e := s.CreateReportChecked(ctx, "snap", "reviewer", ReportCommand{RequestID: "initial", CaptureID: captures[0].ID}, check)
	if e != nil {
		t.Fatal("initial", e)
	}
	if first.Report.Status != "missing_input" || first.Report.Version != 1 || first.Report.Run != nil {
		t.Fatal("missing input report", first)
	}
	retry, e := s2.CreateReportChecked(ctx, "snap", "reviewer", ReportCommand{RequestID: "initial", CaptureID: captures[0].ID}, check)
	if e != nil || !retry.Replay || retry.ManifestSHA256 != first.ManifestSHA256 {
		t.Fatal("retry", e)
	}
	if _, e = s.CreateReportChecked(ctx, "snap", "other", ReportCommand{RequestID: "initial", CaptureID: captures[0].ID}, check); !errors.Is(e, ErrConflict) {
		t.Fatal("principal conflict", e)
	}
	denied := errors.New("denied")
	calls := 0
	_, e = s.CreateReportChecked(ctx, "snap", "reviewer", ReportCommand{RequestID: "rollback", CaptureID: captures[1].ID}, func([]Event) error {
		calls++
		if calls > 1 {
			return denied
		}
		return nil
	})
	if !errors.Is(e, denied) {
		t.Fatal("post-check", e)
	}
	untouched, e := s.ListReportsChecked(ctx, "snap", captures[1].ID, check)
	if e != nil || len(untouched) != 0 {
		t.Fatal("rollback", e)
	}
	source := func(kind, request, raw string) FinanceResult {
		t.Helper()
		stage, e := s.StageImportChecked(ctx, "snap", "importer", StageImportInput{RequestID: request, SourceType: kind, Filename: "input.csv", Original: []byte(raw)}, check)
		if e != nil {
			t.Fatal(e)
		}
		r, e := s.FinalizeImportChecked(ctx, "snap", "importer", stage.ID, request, stage.ManifestSHA256, check)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	invoice := source("invoice", "invoice", "invoice_id,party_id,invoice_date,amount,currency\nI,P,2000-01-01,1,INR\n")
	payment := source("payment", "payment", "payment_id,invoice_id,party_id,payment_date,amount,currency\nP,I,P,2000-01-02,1,INR\n")
	frozen, e := s.CreateReportChecked(ctx, "snap", "reviewer", ReportCommand{RequestID: "frozen", CaptureID: captures[1].ID}, check)
	if e != nil || frozen.Report.Status != "missing_input" {
		t.Fatal("late imports mutated frozen selection", e)
	}
	amendment := ReportCommand{RequestID: "amend", CaptureID: captures[0].ID, ExpectedPreviousSHA256: first.ManifestSHA256, Reason: "late source inputs"}
	amended, e := s.CreateReportChecked(ctx, "snap", "reviewer", amendment, check)
	if e != nil {
		t.Fatal("amend", e)
	}
	if amended.Report.Version != 2 || amended.Report.Status != "unapproved" || amended.Report.Selection.InvoiceSourceID != invoice.ID || amended.Report.Selection.PaymentSourceID != payment.ID || amended.Report.Selection.WatermarkSequence != amended.Event.Sequence-1 || !amended.Report.Selection.CapturedAt.Equal(amended.Report.IssuedAt) {
		t.Fatal("fresh selection", amended)
	}
	old, e := s.ReadReportChecked(ctx, "snap", first.Report.ID, check)
	if e != nil || old.ManifestSHA256 != first.ManifestSHA256 || old.Report.Status != "missing_input" {
		t.Fatal("old changed", e)
	}
	before, e := s.ListReportCapturesChecked(ctx, "snap", schedule.ID, check)
	if e != nil || before[0] != captures[0] {
		t.Fatal("capture changed", e)
	}
	if _, e = s.ReportExportChecked(ctx, "snap", amended.Report.ID, amended.Event.Sequence-1, check); !errors.Is(e, ErrExportPending) {
		t.Fatal("pending", e)
	}
	historical, e := s.ReportExportChecked(ctx, "snap", first.Report.ID, first.Event.Sequence, check)
	if e != nil || len(historical.Reports) != 1 || len(historical.Sources) != 0 {
		t.Fatal("historical prefix", e)
	}
	exported, e := s.ReportExportChecked(ctx, "snap", amended.Report.ID, amended.Event.Sequence, check)
	if e != nil || len(exported.Reports) != 3 || len(exported.Sources) != 2 {
		t.Fatal("export", e, len(exported.Reports), len(exported.Sources))
	}
	for _, v := range exported.Sources {
		if len(v.Original) == 0 {
			t.Fatal("missing selected original")
		}
	}
	// The identical old command is still replayable after a newer amendment.
	same, e := s2.CreateReportChecked(ctx, "snap", "reviewer", amendment, check)
	if e != nil || !same.Replay || same.Report.ID != amended.Report.ID {
		t.Fatal("historical retry", e)
	}
	var wg sync.WaitGroup
	var results [2]ReportResult
	var errs [2]error
	for i, store := range []*Store{s, s2} {
		wg.Add(1)
		go func(i int, store *Store) {
			defer wg.Done()
			results[i], errs[i] = store.CreateReportChecked(ctx, "snap", "reviewer", ReportCommand{RequestID: []string{"race-a", "race-b"}[i], CaptureID: captures[0].ID, ExpectedPreviousSHA256: amended.ManifestSHA256, Reason: "recompute"}, check)
		}(i, store)
	}
	wg.Wait()
	success, conflict := 0, 0
	for _, err := range errs {
		if err == nil {
			success++
		} else if errors.Is(err, ErrConflict) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("CAS race", errs)
	}
	reopened, e := New(ctx, u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	versions, e := reopened.ListReportsChecked(ctx, "snap", captures[0].ID, check)
	if e != nil || len(versions) != 3 {
		t.Fatal("fresh pool", e)
	}

	unrelated := source("invoice", "unrelated", "invoice_id,party_id,invoice_date,amount,currency\nNEW,P,2001-01-01,7,INR\n")
	withMetadata, e := s.ReportExportChecked(ctx, "snap", amended.Report.ID, unrelated.Event.Sequence, check)
	if e != nil || len(withMetadata.Sources) != 3 {
		t.Fatal("complete prefix source metadata", e)
	}
	foundMetadata := false
	for _, v := range withMetadata.Sources {
		var doc struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(v.Manifest, &doc) != nil {
			t.Fatal("source manifest")
		}
		if doc.ID == unrelated.ID {
			foundMetadata = true
			if len(v.Original) != 0 {
				t.Fatal("unselected original leaked")
			}
		}
	}
	if !foundMetadata {
		t.Fatal("unselected source metadata omitted")
	}
	// New missing captures are issued in bounded order; previous reports are skipped.
	more, e := s.CaptureReportPeriodsChecked(ctx, "snap", "worker", schedule.ID, 2, check)
	if e != nil || len(more) != 2 {
		t.Fatal(e)
	}
	due, e := s.IssueDueReportsChecked(ctx, "snap", "worker", 1, check)
	if e != nil || len(due) != 1 || due[0].Report.CaptureID != more[0].ID {
		t.Fatal("issue due", e)
	}
	// SELECT does not confer accepted write, mutation or truncate authority.
	for _, table := range []string{"report_snapshots", "report_commands"} {
		for _, verb := range []string{"UPDATE auditproof." + table + " SET tenant_id=tenant_id", "DELETE FROM auditproof." + table, "TRUNCATE auditproof." + table} {
			if _, err := s.pool.Exec(ctx, verb); err == nil {
				t.Fatal("runtime mutation allowed", verb)
			}
		}
	}
	var eventCount, taskCount, reportCount int
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.events WHERE tenant_id='snap' AND action='report.snapshot.issued'`).Scan(&eventCount); e != nil {
		t.Fatal(e)
	}
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.publication_tasks p JOIN auditproof.events e ON p.tenant_id=e.tenant_id AND p.event_sequence=e.sequence WHERE e.tenant_id='snap' AND e.action='report.snapshot.issued'`).Scan(&taskCount); e != nil {
		t.Fatal(e)
	}
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.report_snapshots WHERE tenant_id='snap'`).Scan(&reportCount); e != nil || eventCount != reportCount || taskCount != reportCount {
		t.Fatal("publication atomicity", e, eventCount, taskCount, reportCount)
	}

	// The controlled SQL boundary rejects malformed embedded results and unknown summary fields.
	for _, mutation := range []string{"run", "summary", "duplicate"} {
		tx, events, err := s.beginReportSnapshot(ctx, "snap", "reviewer", check)
		if err != nil {
			t.Fatal(err)
		}
		now, err := reportClock(ctx, tx)
		if err != nil {
			t.Fatal(err)
		}
		id, err := reconciliationID(ctx, tx)
		if err != nil {
			t.Fatal(err)
		}
		parent := versions[len(versions)-1]
		m := parent.Report
		m.ID = id
		m.RequestID = "bad-" + mutation
		m.Version++
		m.PreviousID = parent.Report.ID
		m.PreviousSHA256 = parent.ManifestSHA256
		m.Reason = "direct SQL malformed"
		m.IssuedAt = now
		m.Selection.CapturedAt = now
		m.Selection.WatermarkSequence = int64(len(events))
		m.Selection.WatermarkHash = events[len(events)-1].HashChain
		m, err = computeReport(ctx, tx, "snap", m, events)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := reports.Encode(m)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if json.Unmarshal(raw, &fields) != nil {
			t.Fatal("JSON")
		}
		if mutation == "run" {
			fields["run"].(map[string]any)["rows"].([]any)[0].(map[string]any)["status"] = "invented"
		}
		if mutation == "summary" {
			fields["summary"].(map[string]any)["extra"] = "unknown"
		}
		raw, _ = json.Marshal(fields)
		if mutation == "duplicate" {
			raw = append([]byte(`{"format":"forged",`), raw[1:]...)
		}
		summary, _ := json.Marshal(reportEvent{"auditproof-report-event-v1", id, "reviewer", m.CaptureID, financeDigestForTest(raw)})
		previous := events[len(events)-1].HashChain
		event := Event{TenantID: "snap", Sequence: int64(len(events)) + 1, ID: "report-version:" + id, Actor: "reviewer", Action: "report.snapshot.issued", Resource: id, OccurredAt: now, Data: summary}
		event.HashChain = auditproof.ComputeHashV2(Domain("snap"), previous, event.Record().Fields...)
		_, err = tx.Exec(ctx, `SELECT auditproof.accept_report_snapshot_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, "snap", event.Sequence, event.ID, event.Actor, event.Action, id, now, string(summary), event.HashChain, previous, raw, reportCommandBytes("reviewer", ReportCommand{m.RequestID, m.CaptureID, m.PreviousSHA256, m.Reason}))
		var pe *pgconn.PgError
		if !errors.As(err, &pe) || pe.Code != "AP004" {
			t.Fatal("malformed SQL accepted", mutation, err)
		}
		_ = tx.Rollback(ctx)
	}
	for _, role := range []string{"auditproof_app", "auditproof_reader", "auditproof_publisher"} {
		var execute, selectTable bool
		if e = admin.QueryRow(ctx, `SELECT has_function_privilege($1,'auditproof.accept_report_snapshot_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,bytea,bytea)','EXECUTE'),has_table_privilege($1,'auditproof.report_snapshots','SELECT')`, role).Scan(&execute, &selectTable); e != nil {
			t.Fatal(e)
		}
		if execute != (role == "auditproof_app") || selectTable != (role != "auditproof_publisher") {
			t.Fatal("report privileges", role, execute, selectTable)
		}
	}

	// Reject oversized aggregate projections before allocating or decoding them.
	budgetSchedule := seed("budget")
	budgetCaptures, err := s.CaptureReportPeriodsChecked(ctx, "budget", "worker", budgetSchedule.ID, 9, check)
	if err != nil || len(budgetCaptures) != 9 {
		t.Fatal("budget capture fixture", err)
	}
	budgetReports, err := s.IssueDueReportsChecked(ctx, "budget", "worker", 9, check)
	if err != nil || len(budgetReports) != 9 {
		t.Fatal("budget report fixture", err)
	}
	if _, err = admin.Exec(ctx, `ALTER TABLE auditproof.report_snapshots DISABLE TRIGGER auditproof_immutable_rows`); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, `UPDATE auditproof.report_snapshots SET manifest=convert_to(repeat('x',2097152),'UTF8'),manifest_sha256=encode(sha256(convert_to(repeat('x',2097152),'UTF8')),'hex') WHERE tenant_id='budget'`); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, `ALTER TABLE auditproof.report_snapshots ENABLE ALWAYS TRIGGER auditproof_immutable_rows`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ReadReportChecked(ctx, "budget", budgetReports[0].Report.ID, check); !errors.Is(err, ErrSnapshotLimit) {
		t.Fatal("aggregate projection cap was not checked before decode", err)
	}
	// A privileged registry rewrite cannot redirect an old request to another version.
	if _, e = admin.Exec(ctx, `ALTER TABLE auditproof.report_commands DISABLE TRIGGER auditproof_immutable_rows`); e != nil {
		t.Fatal(e)
	}
	var command []byte
	if e = admin.QueryRow(ctx, `SELECT command FROM auditproof.report_commands WHERE tenant_id='snap' AND request_id='initial'`).Scan(&command); e != nil {
		t.Fatal(e)
	}
	var changed map[string]any
	if json.Unmarshal(command, &changed) != nil {
		t.Fatal("decode")
	}
	changed["principal_id"] = "attacker"
	bad, _ := json.Marshal(changed)
	if _, e = admin.Exec(ctx, `UPDATE auditproof.report_commands SET command=$1,command_sha256=encode(sha256($1),'hex') WHERE tenant_id='snap' AND request_id='initial'`, bad); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ReadReportChecked(ctx, "snap", first.Report.ID, check); !errors.Is(e, ErrIntegrity) {
		t.Fatal("registry tamper accepted", e)
	}
	if bytes.Equal(command, bad) {
		t.Fatal("tamper fixture unchanged")
	}
}

func financeDigestForTest(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}
