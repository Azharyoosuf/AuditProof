package ledger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"
)

func TestReportRequiresCheck(t *testing.T) {
	s := &Store{}
	ctx := context.Background()
	if _, e := s.CreateReportScheduleChecked(ctx, "t", "p", ScheduleCommand{}, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.CaptureReportPeriodsChecked(ctx, "t", "p", "id", 1, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.ListReportSchedulesChecked(ctx, "t", nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.ListReportCapturesChecked(ctx, "t", "id", nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
}
func TestReportSchedulesPostgres(t *testing.T) {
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
	name := "ap_reports_" + suffix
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

	command := ScheduleCommand{RequestID: "future", Kind: "year", Timezone: "UTC", FirstFrom: "9998-01-01"}
	made, e := s.CreateReportScheduleChecked(ctx, "future", "maker", command, check)
	if e != nil {
		t.Fatal(e)
	}
	again, e := s.CreateReportScheduleChecked(ctx, "future", "maker", command, check)
	if e != nil || !again.Replay || again.Schedule != made.Schedule {
		t.Fatalf("replay: %+v %v", again, e)
	}
	command.Kind = "week"
	command.FirstFrom = "9998-01-05"
	if _, e = s.CreateReportScheduleChecked(ctx, "future", "maker", command, check); !errors.Is(e, ErrConflict) {
		t.Fatal("conflict", e)
	}
	if _, e = s.CreateReportScheduleChecked(ctx, "future", "maker", ScheduleCommand{RequestID: "past", Kind: "year", Timezone: "UTC", FirstFrom: "2000-01-01"}, check); !errors.Is(e, ErrInvalidInput) {
		t.Fatal("backfill", e)
	}
	seed := func(tenant string) ReportSchedule {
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
		schedule := ReportSchedule{ID: id, TenantID: tenant, PrincipalID: "maker", RequestID: "seed", Kind: "year", Timezone: "UTC", FirstFrom: "2000-01-01", CreatedAt: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)}
		if _, e = acceptReport(ctx, tx, tenant, "maker", "report.schedule.created", id, schedule.CreatedAt, schedulePayload{"auditproof-report-schedule-v1", schedule}, events); e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
		return schedule
	}
	schedule := seed("due")
	denied := errors.New("revoked")
	calls := 0
	if _, e = s.CaptureReportPeriodsChecked(ctx, "due", "worker", schedule.ID, 2, func([]Event) error {
		calls++
		if calls > 1 {
			return denied
		}
		return nil
	}); !errors.Is(e, denied) {
		t.Fatal("revocation", e)
	}
	empty, e := s.ListReportCapturesChecked(ctx, "due", schedule.ID, check)
	if e != nil || len(empty) != 0 {
		t.Fatal("rollback", e, len(empty))
	}
	var wg sync.WaitGroup
	var batches [2][]ReportCapture
	var errs [2]error
	for i, store := range []*Store{s, s2} {
		wg.Add(1)
		go func(i int, store *Store) {
			defer wg.Done()
			batches[i], errs[i] = store.CaptureReportPeriodsChecked(ctx, "due", "worker", schedule.ID, 2, check)
		}(i, store)
	}
	wg.Wait()
	for _, e = range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	captures, e := s.ListReportCapturesChecked(ctx, "due", schedule.ID, check)
	if e != nil || len(captures) != 4 {
		t.Fatal("concurrent captures", e, len(captures))
	}
	for i, c := range captures {
		if !c.MissingInput || c.InvoiceSourceID != "" || c.PaymentSourceID != "" || c.WatermarkSequence != int64(i+1) || c.CapturedAt.Before(c.CloseAt) {
			t.Fatalf("capture %d: %+v", i, c)
		}
		if i > 0 && captures[i-1].To != c.From {
			t.Fatal("period gap")
		}
	}
	// A new original selected only for subsequent capture; previous jobs freeze.
	raw := []byte("invoice_id,party_id,invoice_date,amount,currency\nI,P,2000-01-01,1,INR\n")
	stage, e := s.StageImportChecked(ctx, "due", "importer", StageImportInput{RequestID: "invoice", SourceType: "invoice", Filename: "i.csv", Original: raw}, check)
	if e != nil {
		t.Fatal(e)
	}
	src, e := s.FinalizeImportChecked(ctx, "due", "importer", stage.ID, "invoice", stage.ManifestSHA256, check)
	if e != nil {
		t.Fatal(e)
	}
	newer, e := s.CaptureReportPeriodsChecked(ctx, "due", "worker", schedule.ID, 1, check)
	if e != nil || len(newer) != 1 || newer[0].InvoiceSourceID != src.ID || !newer[0].MissingInput {
		t.Fatal("late import", e, newer)
	}
	frozen, e := s.ListReportCapturesChecked(ctx, "due", schedule.ID, check)
	if e != nil || frozen[0] != captures[0] {
		t.Fatal("capture changed", e)
	}
	// Later source versions and all intervening event kinds belong to the actual capture watermark.
	raw2 := []byte("invoice_id,party_id,invoice_date,amount,currency\nI2,P,2000-01-01,2,INR\n")
	stage2, e := s.StageImportChecked(ctx, "due", "importer", StageImportInput{RequestID: "invoice2", SourceType: "invoice", Filename: "i2.csv", Original: raw2}, check)
	if e != nil {
		t.Fatal(e)
	}
	src2, e := s.FinalizeImportChecked(ctx, "due", "importer", stage2.ID, "invoice2", stage2.ManifestSHA256, check)
	if e != nil {
		t.Fatal(e)
	}
	paymentRaw := []byte("payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I2,P,2000-01-02,2,INR\n")
	paymentStage, e := s.StageImportChecked(ctx, "due", "importer", StageImportInput{RequestID: "payment", SourceType: "payment", Filename: "p.csv", Original: paymentRaw}, check)
	if e != nil {
		t.Fatal(e)
	}
	payment, e := s.FinalizeImportChecked(ctx, "due", "importer", paymentStage.ID, "payment", paymentStage.ManifestSHA256, check)
	if e != nil {
		t.Fatal(e)
	}
	// A normal event after both sources must also be included in the watermark.
	ordinary, e := s.AppendChecked(ctx, "due", Input{ID: "after-sources", Actor: "worker", Action: "ordinary", Resource: "test", Data: []byte(`{}`)}, check)
	if e != nil {
		t.Fatal(e)
	}
	both, e := s.CaptureReportPeriodsChecked(ctx, "due", "worker", schedule.ID, 1, check)
	if e != nil || len(both) != 1 {
		t.Fatal(e)
	}
	if both[0].MissingInput || both[0].InvoiceSourceID != src2.ID || both[0].PaymentSourceID != payment.ID || both[0].WatermarkSequence != ordinary.Sequence || both[0].WatermarkHash != ordinary.HashChain {
		t.Fatalf("latest/full watermark: %+v", both)
	}
	// Closing and recreating a database pool preserves jobs and resumes after the last exclusive end.
	s2.Close()
	restarted, e := New(ctx, u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer restarted.Close()
	persisted, e := restarted.ListReportCapturesChecked(ctx, "due", schedule.ID, check)
	if e != nil || len(persisted) != 6 || persisted[0] != captures[0] {
		t.Fatal("fresh pool frozen capture", e)
	}
	resumed, e := restarted.CaptureReportPeriodsChecked(ctx, "due", "worker", schedule.ID, 1, check)
	if e != nil || len(resumed) != 1 || resumed[0].From != both[0].To {
		t.Fatal("fresh pool resume", e, resumed)
	}
	// Trust/current authorization failure after insertion rolls back schedule, event and publication task together.
	before, e := s.ListReportSchedulesChecked(ctx, "rollback", check)
	if e != nil || len(before) != 0 {
		t.Fatal(e)
	}
	createCalls := 0
	_, e = s.CreateReportScheduleChecked(ctx, "rollback", "maker", ScheduleCommand{RequestID: "rollback", Kind: "year", Timezone: "UTC", FirstFrom: "9998-01-01"}, func([]Event) error {
		createCalls++
		if createCalls > 1 {
			return denied
		}
		return nil
	})
	if !errors.Is(e, denied) {
		t.Fatal("create postcheck", e)
	}
	var acceptedCount int
	if e = admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM auditproof.events WHERE tenant_id='rollback')+(SELECT count(*) FROM auditproof.report_schedules WHERE tenant_id='rollback')+(SELECT count(*) FROM auditproof.publication_tasks WHERE tenant_id='rollback')`).Scan(&acceptedCount); e != nil || acceptedCount != 0 {
		t.Fatal("create rollback rows", e, acceptedCount)
	}
	if _, e = s.ListReportCapturesChecked(ctx, "other", schedule.ID, check); !errors.Is(e, ErrImportNotFound) {
		t.Fatal("tenant isolation", e)
	}
	for _, table := range []string{"report_schedules", "report_captures"} {
		for _, stmt := range []string{"DELETE FROM ", "UPDATE ", "TRUNCATE ", "INSERT INTO "} {
			sql := stmt + "auditproof." + table
			switch stmt {
			case "UPDATE ":
				sql += " SET payload=payload"
			case "INSERT INTO ":
				sql += " SELECT * FROM auditproof." + table + " LIMIT 1"
			}
			_, e = s.pool.Exec(ctx, sql)
			var deniedSQL *pgconn.PgError
			if !errors.As(e, &deniedSQL) || deniedSQL.Code != "42501" {
				t.Fatal("runtime mutation did not fail at ACL", table, stmt, e)
			}
		}
	}
	for _, role := range []string{"auditproof_reader", "auditproof_publisher"} {
		var allowed bool
		if e = admin.QueryRow(ctx, `SELECT has_function_privilege($1,'auditproof.accept_report_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,bytea)','EXECUTE')`, role).Scan(&allowed); e != nil || allowed {
			t.Fatal("report function privilege", role, e, allowed)
		}
	}
	// Global schedule admission is independently bounded from publication work.
	for i := 0; i < 10; i++ {
		cmd := ScheduleCommand{RequestID: fmt.Sprintf("quota-%d", i), Kind: "year", Timezone: "UTC", FirstFrom: "9998-01-01"}
		if _, e = s.CreateReportScheduleChecked(ctx, "quota", "maker", cmd, check); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = s.CreateReportScheduleChecked(ctx, "quota", "maker", ScheduleCommand{RequestID: "overflow", Kind: "year", Timezone: "UTC", FirstFrom: "9998-01-01"}, check); !errors.Is(e, ErrBackpressure) {
		t.Fatal("schedule quota", e)
	}
	if list, e := s.ListReportSchedulesChecked(ctx, "quota", check); e != nil || len(list) != 10 {
		t.Fatal("quota rollback", e, len(list))
	}
	// Definer entry point rejects malformed payloads even without the Go verifier.
	tx, history, e := s.beginReconciliation(ctx, "due", "worker", check)
	if e != nil {
		t.Fatal(e)
	}
	p, e := finance.PeriodAt(reportSpec(schedule), resumed[0].To)
	if e != nil {
		t.Fatal(e)
	}
	now, e := reportClock(ctx, tx)
	if e != nil {
		t.Fatal(e)
	}
	bad := capturePayload{"auditproof-report-capture-v1", ReportCapture{
		ScheduleID: schedule.ID, TenantID: "due", From: p.From, To: p.To, PaymentsBefore: p.PaymentsBefore, Timezone: p.Timezone, Kind: p.Kind,
		InvoiceSourceID: src2.ID, PaymentSourceID: payment.ID, InvoiceManifestSHA256: both[0].InvoiceManifestSHA256, PaymentManifestSHA256: both[0].PaymentManifestSHA256,
		WatermarkSequence: int64(len(history)), WatermarkHash: "v2:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", CloseAt: p.CloseAt, CapturedAt: now,
	}}
	bad.ID, e = reconciliationID(ctx, tx)
	if e != nil {
		t.Fatal(e)
	}
	data, e := json.Marshal(bad)
	if e != nil {
		t.Fatal(e)
	}
	previous := history[len(history)-1].HashChain
	event := Event{TenantID: "due", Sequence: int64(len(history)) + 1, ID: "report:" + bad.ID, Actor: "worker", Action: "report.period.captured", Resource: bad.ID, OccurredAt: now, Data: data}
	event.HashChain = auditproof.ComputeHashV2(Domain("due"), previous, event.Record().Fields...)
	_, e = tx.Exec(ctx, `SELECT auditproof.accept_report_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, event.TenantID, event.Sequence, event.ID, event.Actor, event.Action, event.Resource, event.OccurredAt, string(data), event.HashChain, previous, data)
	var watermarkError *pgconn.PgError
	if !errors.As(e, &watermarkError) || watermarkError.Code != "AP004" || watermarkError.Message != "capture watermark mismatch" {
		t.Fatal("direct malformed capture must fail specifically on watermark", e)
	}
	_ = tx.Rollback(ctx)
	// The controlled SQL boundary must reject an exclusive end outside the Go date domain.
	upperTx, upperEvents, e := s.beginReconciliation(ctx, "upper-bound", "maker", check)
	if e != nil {
		t.Fatal(e)
	}
	defer upperTx.Rollback(ctx)
	upperNow, e := reportClock(ctx, upperTx)
	if e != nil {
		t.Fatal(e)
	}
	upperID, e := reconciliationID(ctx, upperTx)
	if e != nil {
		t.Fatal(e)
	}
	upper := ReportSchedule{ID: upperID, TenantID: "upper-bound", PrincipalID: "maker", RequestID: "upper-bound", Kind: "year", Timezone: "UTC", FirstFrom: "9999-01-01", CreatedAt: upperNow}
	if _, e = acceptReport(ctx, upperTx, "upper-bound", "maker", "report.schedule.created", upperID, upperNow, schedulePayload{"auditproof-report-schedule-v1", upper}, upperEvents); !errors.Is(e, ErrInvalidInput) {
		t.Fatal("SQL accepted schedule whose exclusive end is year 10000", e)
	}
	_ = upperTx.Rollback(ctx)
	// Accepted payload versus projection, then accepted-event omission.
	if _, e = admin.Exec(ctx, `ALTER TABLE auditproof.report_captures DISABLE TRIGGER USER`); e != nil {
		t.Fatal(e)
	}
	if _, e = admin.Exec(ctx, `DELETE FROM auditproof.report_captures WHERE tenant_id='due' AND id::text=$1`, newer[0].ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ListReportCapturesChecked(ctx, "due", schedule.ID, check); !errors.Is(e, ErrIntegrity) {
		t.Fatal("deleted projection", e)
	}
}
