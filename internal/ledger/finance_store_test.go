package ledger

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestFinanceRequiresCheckedHistory(t *testing.T) {
	if _, err := (&Store{}).AcceptFinanceChecked(context.Background(), "tenant", FinanceInput{}, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
}

func TestFinancePostgres(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("finance PostgreSQL verification requires explicit disposable AUDITPROOF_TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	control, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close(context.Background())
	random := make([]byte, 10)
	if _, err = rand.Read(random); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(random)
	dbname := "ap_finance_" + suffix
	role := "ap_finance_" + suffix
	if _, err = control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbname}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, err := control.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{dbname}.Sanitize()+" WITH (FORCE)")
		if err != nil {
			t.Error(err)
		}
	}()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + dbname
	admin, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	// Install a registered schema2, append an event there, then prove 003 preserves
	// actual committed bytes and durable publication work during normal upgrade.
	if _, err = admin.Exec(ctx, migrations.SQL); err != nil {
		t.Fatal(err)
	}
	publication, err := os.ReadFile("../../migrations/002_publication_append.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, string(publication)); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, `CREATE TABLE auditproof.schema_migrations(version integer PRIMARY KEY,checksum text NOT NULL); GRANT SELECT ON auditproof.schema_migrations TO auditproof_app,auditproof_reader`); err != nil {
		t.Fatal(err)
	}
	for i, b := range [][]byte{[]byte(migrations.SQL), publication} {
		sum := sha256.Sum256(b)
		if _, err = admin.Exec(ctx, `INSERT INTO auditproof.schema_migrations VALUES($1,$2)`, i+1, hex.EncodeToString(sum[:])); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = control.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" LOGIN PASSWORD '"+suffix+"' INHERIT"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, err := control.Exec(context.Background(), "DROP ROLE "+pgx.Identifier{role}.Sanitize())
		if err != nil {
			t.Error(err)
		}
	}()
	if _, err = control.Exec(ctx, "GRANT auditproof_app TO "+pgx.Identifier{role}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(role, suffix)
	store, err := New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	originalEvent, err := store.Append(ctx, "upgrade", sampleInput("before-finance"))
	if err != nil {
		t.Fatal(err)
	}
	// A legacy generic event cannot silently become an internal finance event.
	setLegacyAction := func(action string) {
		t.Helper()
		if _, e := admin.Exec(ctx, `ALTER TABLE auditproof.events DISABLE TRIGGER auditproof_immutable_rows`); e != nil {
			t.Fatal(e)
		}
		_, update := admin.Exec(ctx, `UPDATE auditproof.events SET action=$1 WHERE tenant_id='upgrade'`, action)
		_, reset := admin.Exec(ctx, `ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_rows`)
		if update != nil || reset != nil {
			t.Fatalf("legacy fixture: %v %v", update, reset)
		}
	}
	setLegacyAction("finance.source.accepted")
	if e := migrations.Apply(ctx, admin); e == nil || !strings.Contains(e.Error(), "reserved finance namespace") {
		t.Fatalf("reserved legacy namespace adopted: %v", e)
	}
	var migrationCount int
	if e := admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.schema_migrations`).Scan(&migrationCount); e != nil || migrationCount != 2 {
		t.Fatalf("failed migration changed registry: %d %v", migrationCount, e)
	}
	setLegacyAction(originalEvent.Action)
	if err = migrations.Apply(ctx, admin); err != nil {
		t.Fatal(err)
	}
	evs, err := store.Records(ctx, "upgrade")
	if err != nil || len(evs) != 1 || evs[0].HashChain != originalEvent.HashChain || string(evs[0].Data) != string(originalEvent.Data) {
		t.Fatalf("upgrade changed event: %v %v", evs, err)
	}
	var count int
	if err = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.publication_tasks WHERE tenant_id='upgrade'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("upgrade task count %d: %v", count, err)
	}
	check := func([]Event) error { return nil }
	var serial int
	uuid := func() string { serial++; return fmt.Sprintf("10000000-0000-0000-0000-%012d", serial) }
	source := func(kind, raw string) FinanceInput {
		s := finance.Source{Format: finance.SourceFormat, TenantID: "finance", ID: uuid(), PrincipalID: "preparer", SourceType: kind, ParserVersion: "csv-v1", OriginalSHA256: finance.Digest([]byte(raw)), Rows: []finance.SourceRow{{Ordinal: 1, InvoiceID: "INV-1", PartyID: "P-1", Date: "2026-01-01", OriginalAmount: "1.00", AmountPaise: "100"}}}
		if kind == "payment" {
			s.Rows[0].PaymentID = "PAY-1"
		}
		b, e := finance.EncodeSource(s)
		if e != nil {
			t.Fatal(e)
		}
		return FinanceInput{RequestID: uuid(), Manifest: b, Original: []byte(raw)}
	}
	accept := func(in FinanceInput) FinanceResult {
		t.Helper()
		r, e := store.AcceptFinanceChecked(ctx, "finance", in, check)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	inv := source("invoice", "invoice original\n")
	ir := accept(inv)
	if r := accept(inv); !r.Replay || r.ID != ir.ID || r.Event.Sequence != ir.Event.Sequence {
		t.Fatal("same-request replay changed result")
	}
	alias := inv
	doc, _ := finance.Decode(inv.Manifest)
	s := *doc.Source
	s.ID = uuid()
	s.PrincipalID = "second-preparer"
	alias.Manifest, _ = finance.EncodeSource(s)
	alias.RequestID = uuid()
	if r := accept(alias); !r.Replay || r.ID != ir.ID {
		t.Fatal("source alias created new resource")
	}
	s.Rows[0].InvoiceID = "CHANGED"
	alias.Manifest, _ = finance.EncodeSource(s)
	if _, err = store.AcceptFinanceChecked(ctx, "finance", alias, check); !errors.Is(err, ErrConflict) {
		t.Fatalf("alias request conflict: %v", err)
	}
	alias.RequestID = uuid()
	if _, err = store.AcceptFinanceChecked(ctx, "finance", alias, check); !errors.Is(err, ErrConflict) {
		t.Fatalf("raw parser identity changed rows: %v", err)
	}
	bad := inv
	bad.Original = []byte("wrong")
	if _, err = store.AcceptFinanceChecked(ctx, "finance", bad, check); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("wrong raw accepted: %v", err)
	}
	if _, err = store.AcceptFinanceChecked(ctx, "other", inv, check); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("wrong tenant accepted: %v", err)
	}
	read, err := store.FinanceRecord(ctx, "finance", "source", ir.ID)
	if err != nil || string(read.Manifest) != string(inv.Manifest) || string(read.Original) != string(inv.Original) {
		t.Fatalf("scoped original read: %v", err)
	}
	if _, err = store.FinanceRecord(ctx, "other", "source", ir.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("cross tenant read: %v", err)
	}
	payment := source("payment", "payment original\n")
	pr := accept(payment)
	ptr := func(s string) *string { return &s }
	run := finance.Run{Format: finance.RunFormat, TenantID: "finance", ID: uuid(), PrincipalID: "preparer", InvoiceSourceID: ir.ID, PaymentSourceID: pr.ID, InvoiceManifestSHA256: finance.Digest(inv.Manifest), PaymentManifestSHA256: finance.Digest(payment.Manifest), InvoiceFrom: "2026-01-01", InvoiceTo: "2026-01-31", PaymentsBefore: "2026-02-01", RuleVersion: "invoice-payment-v1", Rows: []finance.ResultRow{{SourceType: "invoice", Ordinal: 1, Status: "exact", DuePaise: ptr("100"), AppliedPaise: ptr("100"), VariancePaise: ptr("0")}, {SourceType: "payment", Ordinal: 1, Status: "applied", AppliedPaise: ptr("100")}}}
	runInput := func(r finance.Run) FinanceInput {
		b, e := finance.EncodeRun(r)
		if e != nil {
			t.Fatal(e)
		}
		return FinanceInput{RequestID: uuid(), Manifest: b}
	}
	missing := run
	missing.Rows = missing.Rows[:1]
	if _, err = store.AcceptFinanceChecked(ctx, "finance", runInput(missing), check); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("incomplete provenance: %v", err)
	}
	wrong := run
	wrong.InvoiceManifestSHA256 = strings.Repeat("0", 64)
	if _, err = store.AcceptFinanceChecked(ctx, "finance", runInput(wrong), check); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("wrong selected digest: %v", err)
	}
	ri := runInput(run)
	// Request IDs identify a command within its operation, not across all kinds.
	ri.RequestID = inv.RequestID
	rr := accept(ri)
	if replay := accept(ri); !replay.Replay || replay.ID != rr.ID {
		t.Fatal("operation-scoped run replay changed result")
	}
	otherRun := run
	otherRun.ID = uuid()
	otherRunResult := accept(runInput(otherRun))
	review := finance.Review{Format: finance.ReviewFormat, TenantID: "finance", ID: uuid(), PrincipalID: "reviewer", RunID: rr.ID, Kind: "proposal", SourceType: "invoice", Ordinal: 1, Reason: "Investigate source"}
	reviewInput := func(r finance.Review) FinanceInput {
		b, e := finance.EncodeReview(r)
		if e != nil {
			t.Fatal(e)
		}
		return FinanceInput{RequestID: uuid(), Manifest: b}
	}
	proposal := reviewInput(review)
	proposalResult := accept(proposal)
	disposition := review
	disposition.ID = uuid()
	disposition.Kind = "disposition"
	disposition.ProposalID = proposalResult.ID
	disposition.PreviousSHA256 = finance.Digest(proposal.Manifest)
	disposition.Decision = "reviewed"
	disposition.SourceType = "payment"
	if _, err = store.AcceptFinanceChecked(ctx, "finance", reviewInput(disposition), check); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("changed proposal target accepted: %v", err)
	}
	disposition.SourceType = "invoice"
	di := reviewInput(disposition)
	accept(di)
	// Two independently submitted reviews expecting the same head: exactly one wins.
	a := review
	a.ID = uuid()
	a.Kind = "note"
	a.PreviousSHA256 = finance.Digest(di.Manifest)
	a.Reason = "note A"
	b := a
	b.ID = uuid()
	b.Reason = "note B"
	inputs := []FinanceInput{reviewInput(a), reviewInput(b)}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range inputs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = store.AcceptFinanceChecked(ctx, "finance", inputs[i], check)
		}(i)
	}
	wg.Wait()
	if !((errs[0] == nil && errors.Is(errs[1], ErrConflict)) || (errs[1] == nil && errors.Is(errs[0], ErrConflict))) {
		t.Fatalf("review head race: %v", errs)
	}
	// Restrict all mutation verbs on every accepted finance table, including aliases.
	for _, table := range []string{"finance_workspaces", "finance_sources", "finance_source_rows", "finance_runs", "finance_results", "finance_reviews", "finance_commands"} {
		for _, sql := range []string{"INSERT INTO auditproof." + table + " DEFAULT VALUES", "UPDATE auditproof." + table + " SET tenant_id=tenant_id", "DELETE FROM auditproof." + table, "TRUNCATE auditproof." + table} {
			if _, err = store.pool.Exec(ctx, sql); err == nil {
				t.Fatalf("runtime mutation accepted: %s", sql)
			}
		}
	}
	counts := func() string {
		t.Helper()
		var s string
		if e := admin.QueryRow(ctx, `SELECT concat((SELECT count(*) FROM auditproof.events),':',(SELECT count(*) FROM auditproof.publication_tasks),':',(SELECT count(*) FROM auditproof.publication_work),':',(SELECT pending_count FROM auditproof.publication_admission),':',(SELECT count(*) FROM auditproof.finance_workspaces),':',(SELECT count(*) FROM auditproof.finance_sources),':',(SELECT count(*) FROM auditproof.finance_source_rows),':',(SELECT count(*) FROM auditproof.finance_runs),':',(SELECT count(*) FROM auditproof.finance_results),':',(SELECT count(*) FROM auditproof.finance_reviews),':',(SELECT count(*) FROM auditproof.finance_commands))`).Scan(&s); e != nil {
			t.Fatal(e)
		}
		return s
	}

	t.Run("old_review_retry_after_head_advances_returns_original", func(t *testing.T) {
		before := counts()
		r, e := store.AcceptFinanceChecked(ctx, "finance", proposal, check)
		if e != nil || !r.Replay || r.ID != proposalResult.ID || !reflect.DeepEqual(r.Event, proposalResult.Event) {
			t.Fatalf("old review retry: result=%+v error=%v", r, e)
		}
		if counts() != before {
			t.Fatal("old review retry changed accepted state")
		}
	})
	t.Run("regenerated_resource_uuid_keeps_original_command_result", func(t *testing.T) {
		for _, original := range []FinanceInput{inv, ri, proposal} {
			d, e := finance.Decode(original.Manifest)
			if e != nil {
				t.Fatal(e)
			}
			// Capture original before changing the generated ID; the review head
			// has already advanced, so retry must precede expected-head gating.
			expected, e := store.AcceptFinanceChecked(ctx, "finance", original, check)
			if e != nil {
				t.Fatal(e)
			}
			retry := original
			switch d.Kind {
			case "source":
				v := *d.Source
				v.ID = uuid()
				retry.Manifest, e = finance.EncodeSource(v)
			case "run":
				v := *d.Run
				v.ID = uuid()
				retry.Manifest, e = finance.EncodeRun(v)
			case "review":
				v := *d.Review
				v.ID = uuid()
				retry.Manifest, e = finance.EncodeReview(v)
			}
			if e != nil {
				t.Fatal(e)
			}
			before := counts()
			r, e := store.AcceptFinanceChecked(ctx, "finance", retry, check)
			if e != nil || !r.Replay || r.ID != expected.ID || !reflect.DeepEqual(r.Event, expected.Event) {
				t.Fatalf("%s regenerated UUID retry: %+v %v", d.Kind, r, e)
			}
			if counts() != before {
				t.Fatalf("%s regenerated UUID retry changed accepted state", d.Kind)
			}
		}
	})
	t.Run("finance_lock_wait_cancellation_preserves_state_and_retry", func(t *testing.T) {
		in := source("invoice", "cancelled-finance-source")
		before := counts()
		lock, e := admin.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer func() { _ = lock.Rollback(context.Background()) }()
		if _, e = lock.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, auditproof.AdvisoryLockKey("auditproof.events", "finance")); e != nil {
			t.Fatal(e)
		}
		waiting, stop := context.WithCancel(ctx)
		defer stop()
		done := make(chan error, 1)
		called := false
		go func() {
			_, e := store.AcceptFinanceChecked(waiting, "finance", in, func([]Event) error { called = true; return nil })
			done <- e
		}()
		// Prove that the worker reached the DB lock before cancelling it.
		observing, endObservation := context.WithTimeout(ctx, 5*time.Second)
		defer endObservation()
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			var blocked bool
			if e = control.QueryRow(observing, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=$1 AND usename=$2 AND wait_event_type='Lock' AND wait_event='advisory')`, dbname, role).Scan(&blocked); e != nil {
				t.Fatal(e)
			}
			if blocked {
				break
			}
			select {
			case e := <-done:
				t.Fatalf("finance returned before lock wait: %v", e)
			case <-observing.Done():
				t.Fatal("finance did not reach tenant lock")
			case <-tick.C:
			}
		}
		stop()
		select {
		case e = <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("finance cancellation did not return")
		}
		if !errors.Is(e, context.Canceled) || called {
			t.Fatalf("finance cancellation error=%v callback=%v", e, called)
		}
		if e = lock.Rollback(ctx); e != nil {
			t.Fatal(e)
		}
		if counts() != before {
			t.Fatal("cancelled finance command changed accepted state")
		}
		r, e := store.AcceptFinanceChecked(ctx, "finance", in, check)
		if e != nil || r.Replay {
			t.Fatalf("cancelled command could not retry: %+v %v", r, e)
		}
		replay, e := store.AcceptFinanceChecked(ctx, "finance", in, check)
		if e != nil || !replay.Replay || !reflect.DeepEqual(replay.Event, r.Event) {
			t.Fatalf("cancelled command retry not idempotent: %+v %v", replay, e)
		}
	})
	t.Run("mixed_generic_and_finance_writers_share_one_chain", func(t *testing.T) {
		second, e := New(ctx, u.String())
		if e != nil {
			t.Fatal(e)
		}
		defer second.Close()
		before, e := store.Records(ctx, "finance")
		if e != nil {
			t.Fatal(e)
		}
		const n = 4
		financeInputs := make([]FinanceInput, n)
		for i := range financeInputs {
			financeInputs[i] = source("invoice", fmt.Sprintf("mixed-source-%d", i))
		}
		mixed, endMixed := context.WithTimeout(ctx, 15*time.Second)
		defer endMixed()
		start := make(chan struct{})
		done := make(chan error, 2*n)
		for i := 0; i < n; i++ {
			go func(i int) {
				<-start
				_, e := store.AcceptFinanceChecked(mixed, "finance", financeInputs[i], func(events []Event) error { return VerifyEvents("finance", events) })
				done <- e
			}(i)
			go func(i int) {
				<-start
				_, e := second.AppendChecked(mixed, "finance", sampleInput(fmt.Sprintf("mixed-generic-%d", i)), func(events []Event) error { return VerifyEvents("finance", events) })
				done <- e
			}(i)
		}
		close(start)
		for i := 0; i < 2*n; i++ {
			if e := <-done; e != nil {
				t.Errorf("mixed writer: %v", e)
			}
		}
		if t.Failed() {
			return
		}
		after, e := store.Records(ctx, "finance")
		if e != nil {
			t.Fatal(e)
		}
		if len(after) != len(before)+2*n || VerifyEvents("finance", after) != nil {
			t.Fatal("mixed writer chain is not complete and contiguous")
		}
		if !reflect.DeepEqual(after[:len(before)], before) {
			t.Fatal("mixed writes changed earlier history")
		}
		generic, financial := 0, 0
		for _, event := range after[len(before):] {
			switch event.Action {
			case "finance.source.accepted":
				financial++
			default:
				generic++
			}
		}
		if generic != n || financial != n {
			t.Fatalf("mixed events generic=%d finance=%d", generic, financial)
		}
		for _, in := range financeInputs {
			d, e := finance.Decode(in.Manifest)
			if e != nil {
				t.Fatal(e)
			}
			record, e := store.FinanceRecord(ctx, "finance", "source", d.ID)
			if e != nil || string(record.Manifest) != string(in.Manifest) {
				t.Fatalf("mixed finance parent/details missing: %v", e)
			}
		}
		var events, tasks, work, pending int64
		if e = admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM auditproof.events),(SELECT count(*) FROM auditproof.publication_tasks),(SELECT count(*) FROM auditproof.publication_work),(SELECT pending_count FROM auditproof.publication_admission)`).Scan(&events, &tasks, &work, &pending); e != nil {
			t.Fatal(e)
		}
		if events != tasks || events != work || events != pending {
			t.Fatalf("mixed accounting events=%d tasks=%d work=%d pending=%d", events, tasks, work, pending)
		}
	})

	t.Run("cross_tenant_finance_dependencies_are_denied", func(t *testing.T) {
		foreignRun := run
		foreignRun.TenantID = "other"
		foreignRun.ID = uuid()
		b, e := finance.EncodeRun(foreignRun)
		if e != nil {
			t.Fatal(e)
		}
		before := counts()
		if _, e = store.AcceptFinanceChecked(ctx, "other", FinanceInput{RequestID: uuid(), Manifest: b}, check); e == nil {
			t.Fatal("cross-tenant selected sources accepted")
		}
		foreignReview := review
		foreignReview.TenantID = "other"
		foreignReview.ID = uuid()
		b, e = finance.EncodeReview(foreignReview)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = store.AcceptFinanceChecked(ctx, "other", FinanceInput{RequestID: uuid(), Manifest: b}, check); e == nil {
			t.Fatal("cross-tenant run accepted")
		}
		for kind, id := range map[string]string{"source": ir.ID, "run": rr.ID, "review": proposalResult.ID} {
			if _, e = store.FinanceRecord(ctx, "other", kind, id); !errors.Is(e, pgx.ErrNoRows) {
				t.Fatalf("cross-tenant %s read: %v", kind, e)
			}
		}
		if counts() != before {
			t.Fatal("cross-tenant acceptance changed state")
		}
	})
	t.Run("runtime_refuses_finance_write_misconfiguration", func(t *testing.T) {
		for _, privilege := range []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE", "UPDATE (manifest)", "INSERT (manifest)"} {
			grant := fmt.Sprintf("GRANT %s ON auditproof.finance_sources TO %s", privilege, pgx.Identifier{role}.Sanitize())
			revoke := fmt.Sprintf("REVOKE %s ON auditproof.finance_sources FROM %s", privilege, pgx.Identifier{role}.Sanitize())
			if _, e := admin.Exec(ctx, grant); e != nil {
				t.Fatal(e)
			}
			unsafe, e := New(ctx, u.String())
			if unsafe != nil {
				unsafe.Close()
			}
			if _, reset := admin.Exec(ctx, revoke); reset != nil {
				t.Fatal(reset)
			}
			if e == nil {
				t.Fatalf("runtime accepted finance %s privilege", privilege)
			}
		}
	})

	// These bypass Go Decode and call the restricted SQL function directly. A
	// stolen runtime credential can assert false source truth, but cannot insert
	// malformed kinds, missing/null fields or structurally invalid row records.
	directMalformed := func(template FinanceInput, kind string, mutate func(map[string]any), nullArg int) {
		t.Helper()
		var d map[string]any
		if e := json.Unmarshal(template.Manifest, &d); e != nil {
			t.Fatal(e)
		}
		mutate(d)
		manifest, e := json.Marshal(d)
		if e != nil {
			t.Fatal(e)
		}
		id, _ := d["id"].(string)
		principal, _ := d["principal_id"].(string)
		requestID := uuid()
		requestSHA := sha256.Sum256([]byte(requestID))
		withoutID := strings.ReplaceAll(string(manifest), `"id":"`+id+`"`, `"id":""`)
		requestDigest := sha256.Sum256(append([]byte("auditproof-finance-request-v1\x00"), []byte(withoutID)...))
		data, _ := json.Marshal(map[string]string{"finance_format": "auditproof-finance-event-v1", "kind": kind, "id": id, "principal_id": principal, "manifest_sha256": finance.Digest(manifest)})
		events, e := store.Records(ctx, "finance")
		if e != nil {
			t.Fatal(e)
		}
		head := events[len(events)-1]
		event := Event{TenantID: "finance", Sequence: head.Sequence + 1, ID: "finance:" + kind + ":" + hex.EncodeToString(requestSHA[:]), Actor: principal, Action: "finance." + kind + ".accepted", Resource: id, OccurredAt: auditproof.NormalizeTimestampUTC(time.Now()), Data: data}
		event.HashChain = auditproof.ComputeHashV2(Domain("finance"), head.HashChain, event.Record().Fields...)
		args := []any{"finance", event.Sequence, event.ID, event.Actor, event.Action, event.Resource, event.OccurredAt, string(data), event.HashChain, head.HashChain, requestID, requestDigest[:], manifest, append([]byte{}, template.Original...)}
		if nullArg >= 0 {
			args[nullArg] = nil
		}
		before := counts()
		_, e = store.pool.Exec(ctx, `SELECT * FROM auditproof.accept_finance_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, args...)
		var pe *pgconn.PgError
		if !errors.As(e, &pe) || pe.Code != "AP004" {
			t.Fatalf("malformed SQL code = %v", e)
		}
		if after := counts(); before != after {
			t.Fatalf("malformed SQL partially committed: %s -> %s", before, after)
		}
	}
	for i := 0; i < 14; i++ {
		directMalformed(proposal, "review", func(map[string]any) {}, i)
	}
	directMalformed(proposal, "review", func(d map[string]any) { delete(d, "kind") }, -1)
	directMalformed(proposal, "review", func(d map[string]any) { d["kind"] = nil }, -1)
	directMalformed(proposal, "review", func(d map[string]any) { d["kind"] = "approval" }, -1)
	directMalformed(proposal, "review", func(d map[string]any) { d["reason"] = nil }, -1)
	directMalformed(proposal, "review", func(d map[string]any) { d["source_type"] = "invoice"; d["ordinal"] = 0 }, -1)
	directMalformed(proposal, "review", func(d map[string]any) { d["kind"] = "disposition"; d["decision"] = "approved" }, -1)
	directMalformed(inv, "source", func(d map[string]any) { d["rows"] = nil }, -1)
	directMalformed(inv, "source", func(d map[string]any) { d["rows"].([]any)[0].(map[string]any)["amount_paise"] = "101" }, -1)
	directMalformed(inv, "source", func(d map[string]any) { d["rows"].([]any)[0].(map[string]any)["ordinal"] = 2 }, -1)
	directMalformed(inv, "source", func(d map[string]any) { d["rows"].([]any)[0].(map[string]any)["date"] = "2026-02-30" }, -1)
	directMalformed(ri, "run", func(d map[string]any) { d["rows"].([]any)[0].(map[string]any)["applied_paise"] = nil }, -1)
	directMalformed(ri, "run", func(d map[string]any) { d["rows"].([]any)[0].(map[string]any)["status"] = "approved" }, -1)
	directMalformed(ri, "run", func(d map[string]any) { d["rows"].([]any)[0].(map[string]any)["flags"] = []any{"unrecognized"} }, -1)
	directMalformed(ri, "run", func(d map[string]any) { d["rows"].([]any)[1].(map[string]any)["ordinal"] = 2 }, -1)
	before := counts()
	if _, err = admin.Exec(ctx, `CREATE FUNCTION public.fail_finance_detail() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'injected detail failure'; END$$; CREATE TRIGGER fail_detail BEFORE INSERT ON auditproof.finance_source_rows FOR EACH ROW EXECUTE FUNCTION public.fail_finance_detail()`); err != nil {
		t.Fatal(err)
	}
	if _, err = store.AcceptFinanceChecked(ctx, "finance", source("invoice", "failed original"), check); err == nil {
		t.Fatal("detail failure accepted")
	}
	if after := counts(); after != before {
		t.Fatalf("partial finance acceptance %s -> %s", before, after)
	}
	if _, err = admin.Exec(ctx, `DROP TRIGGER fail_detail ON auditproof.finance_source_rows; UPDATE auditproof.publication_admission SET capacity=pending_count`); err != nil {
		t.Fatal(err)
	}
	if _, err = store.AcceptFinanceChecked(ctx, "finance", source("invoice", "at capacity"), check); !errors.Is(err, ErrBackpressure) {
		t.Fatalf("capacity: %v", err)
	}
	if after := counts(); after != before {
		t.Fatalf("capacity partial acceptance %s -> %s", before, after)
	}
	if r := accept(inv); !r.Replay {
		t.Fatal("capacity blocked replay")
	}
	rejection := errors.New("trusted checkpoint rejection")
	if _, err = store.AcceptFinanceChecked(ctx, "finance", inv, func(events []Event) error {
		if len(events) > 0 {
			events[0].Data[0] = 'x'
		}
		return rejection
	}); !errors.Is(err, rejection) {
		t.Fatalf("check rejection: %v", err)
	}
	if after := counts(); after != before {
		t.Fatalf("callback changed state %s -> %s", before, after)
	}
	// Simulate a privileged administrator bypassing triggers in this isolated DB.
	// Each case changes stored metadata while the committed event history stays
	// intact; store checks must detect it before returning or accepting evidence.
	tamper := func(t *testing.T, sql string, args ...any) {
		t.Helper()
		tables := []string{"events", "finance_sources", "finance_source_rows", "finance_results", "finance_reviews", "finance_commands"}
		for _, table := range tables {
			if _, e := admin.Exec(ctx, "ALTER TABLE auditproof."+table+" DISABLE TRIGGER auditproof_immutable_rows"); e != nil {
				t.Fatal(e)
			}
		}
		_, e := admin.Exec(ctx, sql, args...)
		for _, table := range tables {
			if _, reset := admin.Exec(ctx, "ALTER TABLE auditproof."+table+" ENABLE ALWAYS TRIGGER auditproof_immutable_rows"); reset != nil {
				t.Fatal(reset)
			}
		}
		if e != nil {
			t.Fatalf("fixture tamper: %v", e)
		}
	}
	t.Run("source_projection_rewrite_blocks_dependent_acceptance", func(t *testing.T) {
		tamper(t, `UPDATE auditproof.finance_source_rows SET row_data=jsonb_set(row_data,'{party_id}','"FORGED"') WHERE tenant_id='finance' AND source_id=$1::uuid`, ir.ID)
		defer tamper(t, `UPDATE auditproof.finance_source_rows SET row_data=jsonb_set(row_data,'{party_id}','"P-1"') WHERE tenant_id='finance' AND source_id=$1::uuid`, ir.ID)
		before := counts()
		if _, e := store.AcceptFinanceChecked(ctx, "finance", runInput(run), check); !errors.Is(e, ErrIntegrity) {
			t.Fatalf("forged projection accepted: %v", e)
		}
		if counts() != before {
			t.Fatal("forged projection partially accepted")
		}
	})
	t.Run("manifest_rewrite_blocks_read_retry_and_dependency", func(t *testing.T) {
		d, _ := finance.Decode(inv.Manifest)
		forged := *d.Source
		forged.PrincipalID = "forged-principal"
		b, e := finance.EncodeSource(forged)
		if e != nil {
			t.Fatal(e)
		}
		tamper(t, `UPDATE auditproof.finance_sources SET manifest=$1,manifest_sha256=$2 WHERE tenant_id='finance' AND id=$3::uuid`, b, finance.Digest(b), ir.ID)
		defer tamper(t, `UPDATE auditproof.finance_sources SET manifest=$1,manifest_sha256=$2 WHERE tenant_id='finance' AND id=$3::uuid`, inv.Manifest, finance.Digest(inv.Manifest), ir.ID)
		if _, e = store.FinanceRecord(ctx, "finance", "source", ir.ID); !errors.Is(e, ErrIntegrity) {
			t.Fatalf("forged read: %v", e)
		}
		if _, e = store.AcceptFinanceChecked(ctx, "finance", inv, check); !errors.Is(e, ErrIntegrity) {
			t.Fatalf("forged retry: %v", e)
		}
		if _, e = store.AcceptFinanceChecked(ctx, "finance", runInput(run), check); !errors.Is(e, ErrIntegrity) {
			t.Fatalf("forged dependency: %v", e)
		}
	})
	t.Run("command_redirect_does_not_return_other_resource", func(t *testing.T) {
		tamper(t, `UPDATE auditproof.finance_commands SET source_id=$1::uuid,event_sequence=$2 WHERE tenant_id='finance' AND kind='source' AND request_id=$3`, pr.ID, pr.Event.Sequence, inv.RequestID)
		defer tamper(t, `UPDATE auditproof.finance_commands SET source_id=$1::uuid,event_sequence=$2 WHERE tenant_id='finance' AND kind='source' AND request_id=$3`, ir.ID, ir.Event.Sequence, inv.RequestID)
		if _, e := store.AcceptFinanceChecked(ctx, "finance", inv, check); !errors.Is(e, ErrIntegrity) {
			t.Fatalf("redirected command: %v", e)
		}
	})
	t.Run("result_projection_rewrite_blocks_review", func(t *testing.T) {
		tamper(t, `UPDATE auditproof.finance_results SET row_data=jsonb_set(row_data,'{flags}','["also_after_cutoff"]') WHERE tenant_id='finance' AND run_id=$1::uuid AND source_type='invoice'`, rr.ID)
		defer tamper(t, `UPDATE auditproof.finance_results SET row_data=jsonb_set(row_data,'{flags}','[]') WHERE tenant_id='finance' AND run_id=$1::uuid AND source_type='invoice'`, rr.ID)
		if _, e := store.AcceptFinanceChecked(ctx, "finance", reviewInput(review), check); !errors.Is(e, ErrIntegrity) {
			t.Fatalf("forged result: %v", e)
		}
	})
	t.Run("omitted_review_cannot_regress_head", func(t *testing.T) {
		if _, e := admin.Exec(ctx, `CREATE TEMP TABLE saved_review AS SELECT * FROM auditproof.finance_reviews WHERE tenant_id='finance' AND run_id=$1::uuid ORDER BY version DESC LIMIT 1;`, rr.ID); e != nil {
			t.Fatal(e)
		}
		if _, e := admin.Exec(ctx, `CREATE TEMP TABLE saved_command AS SELECT c.* FROM auditproof.finance_commands c JOIN saved_review r ON c.tenant_id=r.tenant_id AND c.review_id=r.id`); e != nil {
			t.Fatal(e)
		}
		tamper(t, `DELETE FROM auditproof.finance_commands WHERE review_id IN(SELECT id FROM saved_review); DELETE FROM auditproof.finance_reviews WHERE id IN(SELECT id FROM saved_review)`)
		defer tamper(t, `INSERT INTO auditproof.finance_reviews SELECT * FROM saved_review; INSERT INTO auditproof.finance_commands SELECT * FROM saved_command`)
		if _, e := store.AcceptFinanceChecked(ctx, "finance", reviewInput(a), check); !errors.Is(e, ErrIntegrity) {
			t.Fatalf("omitted review: %v", e)
		}
	})
	t.Run("relocated_review_cannot_hide_accepted_head", func(t *testing.T) {
		var oldBytes []byte
		var reviewID string
		if e := admin.QueryRow(ctx, `SELECT id::text,manifest FROM auditproof.finance_reviews WHERE tenant_id='finance' AND run_id=$1::uuid ORDER BY version DESC LIMIT 1`, rr.ID).Scan(&reviewID, &oldBytes); e != nil {
			t.Fatal(e)
		}
		d, e := finance.Decode(oldBytes)
		if e != nil {
			t.Fatal(e)
		}
		moved := *d.Review
		moved.RunID = otherRunResult.ID
		b, e := finance.EncodeReview(moved)
		if e != nil {
			t.Fatal(e)
		}
		tamper(t, `UPDATE auditproof.finance_reviews SET run_id=$1::uuid,manifest=$2,manifest_sha256=$3 WHERE tenant_id='finance' AND id=$4::uuid`, otherRunResult.ID, b, finance.Digest(b), reviewID)
		defer tamper(t, `UPDATE auditproof.finance_reviews SET run_id=$1::uuid,manifest=$2,manifest_sha256=$3 WHERE tenant_id='finance' AND id=$4::uuid`, rr.ID, oldBytes, finance.Digest(oldBytes), reviewID)
		if _, e := store.AcceptFinanceChecked(ctx, "finance", reviewInput(a), check); !errors.Is(e, ErrIntegrity) {
			t.Fatalf("relocated review: %v", e)
		}
	})
	t.Run("event_payload_rewrite_is_detected_on_read", func(t *testing.T) {
		tamper(t, `UPDATE auditproof.events SET data='{}' WHERE tenant_id='finance' AND sequence=$1`, ir.Event.Sequence)
		defer tamper(t, `UPDATE auditproof.events SET data=$1 WHERE tenant_id='finance' AND sequence=$2`, string(ir.Event.Data), ir.Event.Sequence)
		if _, e := store.FinanceRecord(ctx, "finance", "source", ir.ID); !errors.Is(e, ErrIntegrity) {
			t.Fatalf("changed event data: %v", e)
		}
	})

}

func TestGenericAppendReservesFinanceNamespace(t *testing.T) {
	for _, action := range []string{"finance.source.accepted", "finance.run.accepted", "finance.review.accepted", "ordinary"} {
		in := sampleInput("ordinary-id")
		in.Action = action
		if action == "ordinary" {
			in.ID = "finance:source:reserved"
		}
		if _, err := (&Store{}).Append(context.Background(), "tenant", in); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("reserved namespace: %v", err)
		}
		if _, err := (&Store{}).AppendChecked(context.Background(), "tenant", in, func([]Event) error { return nil }); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("reserved checked namespace: %v", err)
		}
	}
}
