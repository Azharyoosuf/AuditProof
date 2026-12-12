package ledger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
)

func TestReconciliationRequiresCheck(t *testing.T) {
	s := &Store{}
	ctx := context.Background()
	if _, e := s.CreateRunChecked(ctx, "t", "p", RunCommand{}, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.ReviewRunChecked(ctx, "t", "p", "r", ReviewCommand{}, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.ApproveRunChecked(ctx, "t", "p", "r", ApprovalCommand{}, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.ReadRunChecked(ctx, "t", "r", nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
}
func TestReconciliationReservedApproval(t *testing.T) {
	if _, e := ValidateInput("tenant", Input{ID: "ordinary", Actor: "a", Action: "finance.approval.accepted", Resource: "r", Data: []byte(`{}`)}); !errors.Is(e, ErrInvalidInput) {
		t.Fatal("reserved approval action accepted", e)
	}
}

func TestReconciliationPostgres(t *testing.T) {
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
	name := "ap_reconcile_" + suffix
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
	source := func(tenant, kind, principal, request, raw string) FinanceResult {
		t.Helper()
		st, e := s.StageImportChecked(ctx, tenant, principal, StageImportInput{RequestID: request, SourceType: kind, Filename: "input.csv", Original: []byte(raw)}, check)
		if e != nil {
			t.Fatal(e)
		}
		r, e := s.FinalizeImportChecked(ctx, tenant, principal, st.ID, request, st.ManifestSHA256, check)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	invCSV := "invoice_id,party_id,invoice_date,amount,currency\nI1,P,2026-01-01,10.00,INR\n"
	payCSV := "payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I1,P,2026-01-02,4.00,INR\n"
	inv := source("finance43", "invoice", "maker", "inv", invCSV)
	pay := source("finance43", "payment", "maker", "pay", payCSV)
	command := RunCommand{RequestID: "run-one", InvoiceSourceID: inv.ID, PaymentSourceID: pay.ID, InvoiceFrom: "2026-01-01", InvoiceTo: "2026-02-01", PaymentsBefore: "2026-02-01"}
	run, e := s.CreateRunChecked(ctx, "finance43", "maker", command, check)
	if e != nil {
		t.Fatal(e)
	}
	state := func() RunState {
		t.Helper()
		r, e := s.ReadRunChecked(ctx, "finance43", run.ID, check)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	counts := func() string {
		t.Helper()
		var text string
		if e := admin.QueryRow(ctx, `SELECT concat((SELECT count(*) FROM auditproof.events),':',(SELECT count(*) FROM auditproof.finance_runs),':',(SELECT count(*) FROM auditproof.finance_reviews),':',(SELECT count(*) FROM auditproof.finance_approvals),':',(SELECT count(*) FROM auditproof.publication_tasks),':',(SELECT count(*) FROM auditproof.publication_work),':',(SELECT pending_count FROM auditproof.publication_admission),':',(SELECT count(*) FROM auditproof.finance_approval_commands))`).Scan(&text); e != nil {
			t.Fatal(e)
		}
		return text
	}
	t.Run("run exact computation and retry", func(t *testing.T) {
		st := state()
		if st.Run.Rows[0].Status != "partial" || *st.Run.Rows[0].VariancePaise != "600" || st.ExceptionCount != 1 || st.UnresolvedCount != 1 || st.Approved {
			t.Fatalf("run unexpected: %+v", st)
		}
		if st.Run.ID[14] != '7' {
			t.Fatal("not uuidv7")
		}
		before := counts()
		again, e := s.CreateRunChecked(ctx, "finance43", "maker", command, check)
		if e != nil || !again.Replay || again.ID != run.ID || counts() != before {
			t.Fatal("run retry changed state", e)
		}
		bad := command
		bad.PaymentsBefore = "2026-03-01"
		if _, e = s.CreateRunChecked(ctx, "finance43", "maker", bad, check); !errors.Is(e, ErrConflict) {
			t.Fatal(e)
		}
	})
	t.Run("tenant isolation and source kinds", func(t *testing.T) {
		if _, e := s.ReadRunChecked(ctx, "other", run.ID, check); !errors.Is(e, ErrImportNotFound) {
			t.Fatal(e)
		}
		bad := command
		bad.RequestID = "wrong-kinds"
		bad.InvoiceSourceID = pay.ID
		bad.PaymentSourceID = inv.ID
		if _, e := s.CreateRunChecked(ctx, "finance43", "maker", bad, check); !errors.Is(e, ErrInvalidInput) {
			t.Fatal(e)
		}
	})
	t.Run("incomplete and self approval denied", func(t *testing.T) {
		before := counts()
		if _, e := s.ApproveRunChecked(ctx, "finance43", "maker", run.ID, ApprovalCommand{RequestID: "self", Reason: "no"}, check); !errors.Is(e, ErrSeparation) {
			t.Fatal(e)
		}
		if _, e := s.ApproveRunChecked(ctx, "finance43", "checker", run.ID, ApprovalCommand{RequestID: "incomplete", Reason: "no"}, check); !errors.Is(e, ErrReviewIncomplete) {
			t.Fatal(e)
		}
		if counts() != before {
			t.Fatal("denied approval persisted")
		}
	})
	t.Run("postcheck run and review rollback", func(t *testing.T) {
		before := counts()
		deny := errors.New("authorization revoked")
		for _, kind := range []string{"run", "review"} {
			calls := 0
			post := func([]Event) error {
				calls++
				if calls == 2 {
					return deny
				}
				return nil
			}
			var err error
			if kind == "run" {
				cmd := command
				cmd.RequestID = "rollback-run"
				_, err = s.CreateRunChecked(ctx, "finance43", "maker", cmd, post)
			} else {
				_, err = s.ReviewRunChecked(ctx, "finance43", "maker", run.ID, ReviewCommand{RequestID: "rollback-review", Kind: "note", Reason: "Must not persist"}, post)
			}
			if !errors.Is(err, deny) || calls != 2 || counts() != before {
				t.Fatal("postcheck atomic rollback", kind, err, calls, counts(), before)
			}
		}
	})
	proposal, e := s.ReviewRunChecked(ctx, "finance43", "maker", run.ID, ReviewCommand{RequestID: "proposal-one", Kind: "proposal", SourceType: "invoice", Ordinal: 1, Reason: "Await remaining transfer"}, check)
	if e != nil {
		t.Fatal(e)
	}
	head := state().ReviewHeadSHA256
	dispositionCommand := ReviewCommand{RequestID: "disposition-one", ExpectedReviewSHA256: head, Kind: "disposition", ProposalID: proposal.ID, SourceType: "invoice", Ordinal: 1, Decision: "needs_information", Reason: "Known unresolved difference"}
	disposition, e := s.ReviewRunChecked(ctx, "finance43", "checker", run.ID, dispositionCommand, check)
	if e != nil {
		t.Fatal(e)
	}
	t.Run("stale current command conflicts, accepted retry succeeds", func(t *testing.T) {
		before := counts()
		again, e := s.ReviewRunChecked(ctx, "finance43", "checker", run.ID, dispositionCommand, check)
		if e != nil || !again.Replay || again.ID != disposition.ID || counts() != before {
			t.Fatal("accepted retry", e)
		}
		stale := dispositionCommand
		stale.RequestID = "stale"
		if _, e = s.ReviewRunChecked(ctx, "finance43", "checker", run.ID, stale, check); !errors.Is(e, ErrConflict) {
			t.Fatal(e)
		}
	})
	approveCommand := ApprovalCommand{RequestID: "approval-one", ExpectedReviewSHA256: state().ReviewHeadSHA256, Reason: "Review performed; difference remains unresolved"}
	approval, e := s.ApproveRunChecked(ctx, "finance43", "checker", run.ID, approveCommand, check)
	if e != nil {
		t.Fatal(e)
	}
	t.Run("maker checker scope and unresolved approval", func(t *testing.T) {
		st := state()
		if !st.Approved || st.UnresolvedCount != 1 || st.Approval == nil || len(st.Approval.Entries) != 1 || st.Approval.Entries[0].ProposalPrincipalID != "maker" || st.Approval.Entries[0].DispositionPrincipalID != "checker" || st.Approval.Entries[0].Decision != "needs_information" {
			t.Fatalf("approval scope %+v", st)
		}
		if *st.Run.Rows[0].VariancePaise != "600" {
			t.Fatal("review changed numeric difference")
		}
	})
	t.Run("approval guards and role misgrant", func(t *testing.T) {
		for _, table := range []string{"finance_approvals", "finance_approval_commands"} {
			for _, sql := range []string{"UPDATE auditproof." + table + " SET tenant_id='bad'", "DELETE FROM auditproof." + table, "TRUNCATE auditproof." + table} {
				if _, e := s.pool.Exec(ctx, sql); e == nil {
					t.Fatal("direct accepted mutation")
				}
			}
			if _, e := admin.Exec(ctx, "GRANT UPDATE ON auditproof."+table+" TO "+pgx.Identifier{name}.Sanitize()); e != nil {
				t.Fatal(e)
			}
			unsafe, e := New(ctx, u.String())
			if e == nil {
				unsafe.Close()
				t.Fatal("unsafe approval writer accepted")
			}
			if _, e = admin.Exec(ctx, "REVOKE UPDATE ON auditproof."+table+" FROM "+pgx.Identifier{name}.Sanitize()); e != nil {
				t.Fatal(e)
			}
		}
	})
	t.Run("new review invalidates current approval, old approval retries", func(t *testing.T) {
		st := state()
		_, e := s.ReviewRunChecked(ctx, "finance43", "checker", run.ID, ReviewCommand{RequestID: "note", ExpectedReviewSHA256: st.ReviewHeadSHA256, Kind: "note", Reason: "Subsequent note"}, check)
		if e != nil {
			t.Fatal(e)
		}
		if st = state(); st.Approved || st.Approval == nil {
			t.Fatal("old approval did not invalidate")
		}
		before := counts()
		retry, e := s.ApproveRunChecked(ctx, "finance43", "checker", run.ID, approveCommand, check)
		if e != nil || !retry.Replay || retry.ID != approval.ID || counts() != before {
			t.Fatal("old approval retry", e)
		}
	})
	t.Run("postcheck failure rolls back approval and publication", func(t *testing.T) {
		before := counts()
		calls := 0
		denied := errors.New("revoked at final check")
		cmd := ApprovalCommand{RequestID: "rollback-approval", ExpectedReviewSHA256: state().ReviewHeadSHA256, Reason: "Should rollback"}
		_, e := s.ApproveRunChecked(ctx, "finance43", "third", run.ID, cmd, func([]Event) error {
			calls++
			if calls == 2 {
				return denied
			}
			return nil
		})
		if !errors.Is(e, denied) || calls != 2 || counts() != before {
			t.Fatal("postcheck rollback", e, calls, counts(), before)
		}
	})
	t.Run("latest proposal author separation and stale disposition", func(t *testing.T) {
		st := state()
		replacement, e := s.ReviewRunChecked(ctx, "finance43", "checker", run.ID, ReviewCommand{RequestID: "replacement", ExpectedReviewSHA256: st.ReviewHeadSHA256, Kind: "proposal", SourceType: "invoice", Ordinal: 1, Reason: "Replacement assertion"}, check)
		if e != nil {
			t.Fatal(e)
		}
		head := state().ReviewHeadSHA256
		bad := dispositionCommand
		bad.RequestID = "old-proposal-disposition"
		bad.ExpectedReviewSHA256 = head
		if _, e := s.ReviewRunChecked(ctx, "finance43", "third", run.ID, bad, check); !errors.Is(e, ErrConflict) {
			t.Fatal(e)
		}
		if _, e = s.ApproveRunChecked(ctx, "finance43", "third", run.ID, ApprovalCommand{RequestID: "missing-new-disposition", ExpectedReviewSHA256: head, Reason: "No"}, check); !errors.Is(e, ErrReviewIncomplete) {
			t.Fatal(e)
		}
		if _, e = s.ReviewRunChecked(ctx, "finance43", "third", run.ID, ReviewCommand{RequestID: "replacement-disposition", ExpectedReviewSHA256: head, Kind: "disposition", ProposalID: replacement.ID, SourceType: "invoice", Ordinal: 1, Decision: "reviewed", Reason: "Reviewed replacement"}, check); e != nil {
			t.Fatal(e)
		}
		if _, e = s.ApproveRunChecked(ctx, "finance43", "checker", run.ID, ApprovalCommand{RequestID: "replacement-self", ExpectedReviewSHA256: state().ReviewHeadSHA256, Reason: "No"}, check); !errors.Is(e, ErrSeparation) {
			t.Fatal(e)
		}
	})
	t.Run("two pool concurrent identical approval", func(t *testing.T) {
		cmd := ApprovalCommand{RequestID: "concurrent", ExpectedReviewSHA256: state().ReviewHeadSHA256, Reason: "Concurrent checker"}
		before := counts()
		var wg sync.WaitGroup
		results := make(chan FinanceResult, 2)
		errs := make(chan error, 2)
		for _, store := range []*Store{s, s2} {
			wg.Add(1)
			go func(store *Store) {
				defer wg.Done()
				r, e := store.ApproveRunChecked(ctx, "finance43", "fourth", run.ID, cmd, check)
				results <- r
				errs <- e
			}(store)
		}
		wg.Wait()
		close(results)
		close(errs)
		for e := range errs {
			if e != nil {
				t.Fatal(e)
			}
		}
		id := ""
		replays := 0
		for r := range results {
			if id != "" && r.ID != id {
				t.Fatal("forked approval")
			}
			id = r.ID
			if r.Replay {
				replays++
			}
		}
		if replays != 1 {
			t.Fatal("wrong replay count", replays)
		}
		beforeParts, afterParts := strings.Split(before, ":"), strings.Split(counts(), ":")
		for i, b := range beforeParts {
			old, _ := strconv.Atoi(b)
			now, _ := strconv.Atoi(afterParts[i])
			delta := 0
			if i == 0 || i == 3 || i >= 4 {
				delta = 1
			}
			if now != old+delta {
				t.Fatalf("concurrent accounting column%d before%d after%d wantdelta%d", i, old, now, delta)
			}
		}
	})
	t.Run("cancellation and backpressure preserve acceptance", func(t *testing.T) {
		before := counts()
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if _, e := s.CreateRunChecked(cancelled, "finance43", "maker", command, check); e == nil {
			t.Fatal("cancelled request accepted")
		}
		if counts() != before {
			t.Fatal("cancelled state changed")
		}
		if _, e := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=pending_count WHERE id=1`); e != nil {
			t.Fatal(e)
		}
		cmd := ApprovalCommand{RequestID: "full-capacity", ExpectedReviewSHA256: state().ReviewHeadSHA256, Reason: "backpressure"}
		if _, e := s.ApproveRunChecked(ctx, "finance43", "fifth", run.ID, cmd, check); !errors.Is(e, ErrBackpressure) {
			t.Fatal(e)
		}
		if counts() != before {
			t.Fatal("backpressure changed acceptance")
		}
		if _, e := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=1000 WHERE id=1`); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("separate import makers and run maker with no exceptions", func(t *testing.T) {
		invoice := source("separate-makers", "invoice", "invoice-maker", "separate-invoice", invCSV)
		payment := source("separate-makers", "payment", "payment-maker", "separate-payment", strings.Replace(payCSV, "4.00", "10.00", 1))
		cmd := command
		cmd.RequestID = "separate-run"
		cmd.InvoiceSourceID = invoice.ID
		cmd.PaymentSourceID = payment.ID
		created, e := s.CreateRunChecked(ctx, "separate-makers", "run-maker", cmd, check)
		if e != nil {
			t.Fatal(e)
		}
		st, e := s.ReadRunChecked(ctx, "separate-makers", created.ID, check)
		if e != nil || st.ExceptionCount != 0 || st.Approved {
			t.Fatal("exact run scope", e, st.ExceptionCount)
		}
		before := counts()
		for _, maker := range []string{"invoice-maker", "payment-maker", "run-maker"} {
			if _, e := s.ApproveRunChecked(ctx, "separate-makers", maker, created.ID, ApprovalCommand{RequestID: "deny-" + maker, Reason: "Maker cannot approve"}, check); !errors.Is(e, ErrSeparation) {
				t.Fatal(maker, e)
			}
		}
		if counts() != before {
			t.Fatal("maker denial mutated acceptance")
		}
		accepted, e := s.ApproveRunChecked(ctx, "separate-makers", "independent-checker", created.ID, ApprovalCommand{RequestID: "separate-approval", Reason: "Checked exact run"}, check)
		if e != nil || accepted.Replay {
			t.Fatal(e)
		}
		st, e = s.ReadRunChecked(ctx, "separate-makers", created.ID, check)
		if e != nil || !st.Approved || len(st.Approval.Entries) != 0 {
			t.Fatal("empty-scope approval", e)
		}
		old, _ := strconv.Atoi(strings.Split(before, ":")[0])
		now, _ := strconv.Atoi(strings.Split(counts(), ":")[0])
		if now != old+1 {
			t.Fatal("checker acceptance event count", old, now)
		}
	})
	t.Run("approval column mutation misgrant refused", func(t *testing.T) {
		role := pgx.Identifier{name}.Sanitize()
		if _, e := admin.Exec(ctx, "GRANT UPDATE(manifest) ON auditproof.finance_approvals TO "+role); e != nil {
			t.Fatal(e)
		}
		defer func() {
			if _, e := admin.Exec(ctx, "REVOKE UPDATE(manifest) ON auditproof.finance_approvals FROM "+role); e != nil {
				t.Error(e)
			}
		}()
		unsafe, e := New(ctx, u.String())
		if e == nil {
			unsafe.Close()
			t.Fatal("column mutation grant accepted")
		}
	})
	t.Run("rewritten request binding cannot alias another command", func(t *testing.T) {
		before := counts()
		for _, kind := range []string{"run", "approval"} {
			table := "finance_commands"
			original := "run-one"
			if kind == "approval" {
				table = "finance_approval_commands"
				original = "approval-one"
			}
			if _, e := admin.Exec(ctx, "ALTER TABLE auditproof."+table+" DISABLE TRIGGER auditproof_immutable_rows"); e != nil {
				t.Fatal(e)
			}
			restore := func() {
				if _, e := admin.Exec(ctx, "UPDATE auditproof."+table+" SET request_id=$1 WHERE tenant_id='finance43' AND request_id=$2", original, "rewritten-"+kind); e != nil {
					t.Error(e)
				}
				if _, e := admin.Exec(ctx, "ALTER TABLE auditproof."+table+" ENABLE ALWAYS TRIGGER auditproof_immutable_rows"); e != nil {
					t.Error(e)
				}
			}
			if _, e := admin.Exec(ctx, "UPDATE auditproof."+table+" SET request_id=$1 WHERE tenant_id='finance43' AND request_id=$2", "rewritten-"+kind, original); e != nil {
				restore()
				t.Fatal(e)
			}
			var err error
			if kind == "run" {
				cmd := command
				cmd.RequestID = "rewritten-run"
				_, err = s.CreateRunChecked(ctx, "finance43", "maker", cmd, check)
			} else {
				cmd := approveCommand
				cmd.RequestID = "rewritten-approval"
				_, err = s.ApproveRunChecked(ctx, "finance43", "checker", run.ID, cmd, check)
			}
			restore()
			if !errors.Is(err, ErrIntegrity) || counts() != before {
				t.Fatal("rewritten retry binding accepted", kind, err)
			}
		}
	})
	t.Run("tampered missing approval fails reads and writes", func(t *testing.T) {
		if _, e := admin.Exec(ctx, `ALTER TABLE auditproof.finance_approvals DISABLE TRIGGER ALL`); e != nil {
			t.Fatal(e)
		}
		if _, e := admin.Exec(ctx, `DELETE FROM auditproof.finance_approvals WHERE tenant_id='finance43' AND id=$1::uuid`, approval.ID); e != nil {
			t.Fatal(e)
		}
		if _, e := s.ReadRunChecked(ctx, "finance43", run.ID, check); !errors.Is(e, ErrIntegrity) {
			t.Fatal("missing approval not detected", e)
		}
		if _, e := s.CreateRunChecked(ctx, "finance43", "maker", RunCommand{RequestID: "tamper", InvoiceSourceID: inv.ID, PaymentSourceID: pay.ID, InvoiceFrom: "2026-01-01", InvoiceTo: "2026-02-01", PaymentsBefore: "2026-02-01"}, check); !errors.Is(e, ErrIntegrity) {
			t.Fatal("missing approval allowed write", e)
		}
	})
}

func TestFinancePayloadBudget(t *testing.T) {
	remaining := 16 << 20
	if e := consumeFinancePayload(&remaining, 9999, 16<<20); e != nil || remaining != 0 {
		t.Fatal("exact bounded payload refused", e, remaining)
	}
	if e := consumeFinancePayload(&remaining, 9999, 1); !errors.Is(e, ErrSnapshotLimit) || remaining != 0 {
		t.Fatal("overshoot accepted or budget mutated", e, remaining)
	}
	remaining = 16 << 20
	if e := consumeFinancePayload(&remaining, 10000, 1); !errors.Is(e, ErrSnapshotLimit) || remaining != 16<<20 {
		t.Fatal("row capacity bypass", e)
	}
	remaining = 10
	if e := consumeFinancePayload(&remaining, 1, 11); !errors.Is(e, ErrSnapshotLimit) || remaining != 10 {
		t.Fatal("overbudget accepted", e)
	}
}
