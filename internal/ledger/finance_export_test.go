package ledger

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/finance"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
)

func TestFinanceExportRequiresCheckedHistory(t *testing.T) {
	if _, e := (&Store{}).FinanceExportChecked(context.Background(), "tenant", "run", 0, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := (&Store{}).FinanceExportChecked(context.Background(), "tenant", "run", -1, func([]Event) error { return nil }); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
}

func TestFinanceExportPostgres(t *testing.T) {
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
	name := "ap_fin_export_" + suffix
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

	tenant := "finance44"
	invCSV := "invoice_id,party_id,invoice_date,amount,currency\nI1,P,2026-01-01,10.00,INR\n"
	payCSV := "payment_id,invoice_id,party_id,payment_date,amount,currency\nP1,I1,P,2026-01-02,4.00,INR\n"
	inv := source(tenant, "invoice", "maker", "inv", invCSV)
	pay := source(tenant, "payment", "maker", "pay", payCSV)
	create := func(request string) FinanceResult {
		t.Helper()
		r, e := s.CreateRunChecked(ctx, tenant, "maker", RunCommand{RequestID: request, InvoiceSourceID: inv.ID, PaymentSourceID: pay.ID, InvoiceFrom: "2026-01-01", InvoiceTo: "2026-02-01", PaymentsBefore: "2026-02-01"}, check)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	run := create("run")
	current := func(id string) RunState {
		t.Helper()
		r, e := s.ReadRunChecked(ctx, tenant, id, check)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	reviews := func(id, prefix string) {
		t.Helper()
		st := current(id)
		p, e := s.ReviewRunChecked(ctx, tenant, "maker", id, ReviewCommand{RequestID: prefix + "-proposal", ExpectedReviewSHA256: st.ReviewHeadSHA256, Kind: "proposal", SourceType: "invoice", Ordinal: 1, Reason: "Awaiting settlement"}, check)
		if e != nil {
			t.Fatal(e)
		}
		st = current(id)
		_, e = s.ReviewRunChecked(ctx, tenant, "checker", id, ReviewCommand{RequestID: prefix + "-disposition", ExpectedReviewSHA256: st.ReviewHeadSHA256, Kind: "disposition", ProposalID: p.ID, SourceType: "invoice", Ordinal: 1, Decision: "needs_information", Reason: "Unresolved"}, check)
		if e != nil {
			t.Fatal(e)
		}
	}
	approve := func(id, request string) FinanceResult {
		t.Helper()
		st := current(id)
		r, e := s.ApproveRunChecked(ctx, tenant, "checker", id, ApprovalCommand{RequestID: request, ExpectedReviewSHA256: st.ReviewHeadSHA256, Reason: "Reviewed with unresolved difference"}, check)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	snapshot := func(n int64) FinanceExportSnapshot {
		t.Helper()
		r, e := s.FinanceExportChecked(ctx, tenant, run.ID, n, check)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	t.Run("unapproved retained run and original bytes", func(t *testing.T) {
		r := snapshot(3)
		if len(r.Events) != 3 || len(r.Sources) != 2 || len(r.Reviews) != 0 || len(r.Approvals) != 0 || !bytes.Equal(r.Sources[0].Original, []byte(invCSV)) || !bytes.Equal(r.Sources[1].Original, []byte(payCSV)) {
			t.Fatal("wrong draft snapshot")
		}
		if r.Sources[0].RequestID != "" {
			t.Fatal("internal request leaked")
		}
	})
	reviews(run.ID, "selected")
	approval := approve(run.ID, "selected-approval")
	t.Run("selected pending review or approval refuses old prefix", func(t *testing.T) {
		for _, n := range []int64{2, 3, 5} {
			if _, e := s.FinanceExportChecked(ctx, tenant, run.ID, n, check); !errors.Is(e, ErrExportPending) {
				t.Fatalf("count%d expectedpending, got%v", n, e)
			}
		}
	})
	t.Run("approved snapshot covers all metadata", func(t *testing.T) {
		r := snapshot(6)
		if len(r.Reviews) != 2 || len(r.Approvals) != 1 || len(r.Events) != 6 || !bytes.Contains(r.Approvals[0], []byte(approval.ID)) {
			t.Fatal("incomplete selected metadata")
		}
	})
	other := create("other-run")
	reviews(other.ID, "other")
	approve(other.ID, "other-approval")
	t.Run("unrelated review and approval metadata cannot be omitted", func(t *testing.T) {
		r := snapshot(10)
		if len(r.Events) != 10 || len(r.Reviews) != 4 || len(r.Approvals) != 2 {
			t.Fatal("unrelated metadata omitted")
		}
		if bytes.Contains(r.Run, []byte(other.ID)) {
			t.Fatal("selected run replaced")
		}
	})
	st := current(other.ID)
	_, e = s.ReviewRunChecked(ctx, tenant, "maker", other.ID, ReviewCommand{RequestID: "unrelated-tail", ExpectedReviewSHA256: st.ReviewHeadSHA256, Kind: "note", Reason: "Unrelated unanchored tail"}, check)
	if e != nil {
		t.Fatal(e)
	}
	t.Run("unrelated tail does not silently extend retained prefix", func(t *testing.T) {
		r := snapshot(10)
		if len(r.Events) != 10 || len(r.Reviews) != 4 {
			t.Fatal("unanchored unrelated tail exported")
		}
	})
	st = current(run.ID)
	_, e = s.ReviewRunChecked(ctx, tenant, "maker", run.ID, ReviewCommand{RequestID: "selected-tail", ExpectedReviewSHA256: st.ReviewHeadSHA256, Kind: "note", Reason: "Selected changed after retained head"}, check)
	if e != nil {
		t.Fatal(e)
	}
	t.Run("selected tail cannot export misleading old approval", func(t *testing.T) {
		if _, e := s.FinanceExportChecked(ctx, tenant, run.ID, 10, check); !errors.Is(e, ErrExportPending) {
			t.Fatal(e)
		}
	})
	t.Run("unknown tenant and run", func(t *testing.T) {
		if _, e := s.FinanceExportChecked(ctx, "other-tenant", run.ID, 0, check); !errors.Is(e, ErrImportNotFound) {
			t.Fatal(e)
		}
		if _, e := s.FinanceExportChecked(ctx, tenant, "019b0000-0000-7000-8000-000000000099", 12, check); !errors.Is(e, ErrImportNotFound) {
			t.Fatal(e)
		}
		if _, e := s.FinanceExportChecked(ctx, tenant, run.ID, 13, check); !errors.Is(e, ErrIntegrity) {
			t.Fatal(e)
		}
	})
	t.Run("pre and post authority refusal returns no data", func(t *testing.T) {
		deny := errors.New("testauthority")
		for _, at := range []int{1, 2} {
			calls := 0
			r, e := s.FinanceExportChecked(ctx, tenant, run.ID, 12, func([]Event) error {
				calls++
				if calls == at {
					return deny
				}
				return nil
			})
			if !errors.Is(e, deny) || len(r.Events) != 0 || len(r.Run) != 0 || len(r.Sources) != 0 {
				t.Fatal("authority failed but data returned", e)
			}
		}
	})
	t.Run("callback snapshot isolation", func(t *testing.T) {
		r, e := s.FinanceExportChecked(ctx, tenant, run.ID, 12, func(events []Event) error { events[0].Data = []byte("mutated"); return nil })
		if e != nil || bytes.Equal(r.Events[0].Data, []byte("mutated")) {
			t.Fatal("callback mutated export", e)
		}
	})
	t.Run("cancellation", func(t *testing.T) {
		c, cancel := context.WithCancel(ctx)
		cancel()
		if _, e := s.FinanceExportChecked(c, tenant, run.ID, 12, check); e == nil {
			t.Fatal("canceled export succeeded")
		}
	})
	t.Run("concurrent append keeps repeatable snapshot without writer lock", func(t *testing.T) {
		calls := 0
		r, e := s.FinanceExportChecked(ctx, tenant, run.ID, 12, func(events []Event) error {
			calls++
			if len(events) != 12 {
				return errors.New("snapshot advanced")
			}
			if calls == 1 {
				_, e := s2.AppendChecked(ctx, tenant, sampleInput("during-export"), check)
				return e
			}
			return nil
		})
		if e != nil || len(r.Events) != 12 || calls != 2 {
			t.Fatal("snapshot changed or writer blocked", e)
		}
		events, e := s.Records(ctx, tenant)
		if e != nil || len(events) != 13 {
			t.Fatal("concurrent append not accepted", e)
		}
	})

	t.Run("normalized source projection tamper", func(t *testing.T) {
		if _, e := admin.Exec(ctx, `ALTER TABLE auditproof.finance_source_rows DISABLE TRIGGER USER`); e != nil {
			t.Fatal(e)
		}
		defer func() {
			if _, e := admin.Exec(ctx, `UPDATE auditproof.finance_source_rows SET row_data=jsonb_set(row_data,'{party_id}','"P"') WHERE tenant_id=$1 AND source_id=$2::uuid`, tenant, inv.ID); e != nil {
				t.Error(e)
			}
			if _, e := admin.Exec(ctx, `ALTER TABLE auditproof.finance_source_rows ENABLE ALWAYS TRIGGER auditproof_immutable_rows`); e != nil {
				t.Error(e)
			}
		}()
		if _, e := admin.Exec(ctx, `UPDATE auditproof.finance_source_rows SET row_data=jsonb_set(row_data,'{party_id}','"FORGED"') WHERE tenant_id=$1 AND source_id=$2::uuid`, tenant, inv.ID); e != nil {
			t.Fatal(e)
		}
		if _, e := s.FinanceExportChecked(ctx, tenant, run.ID, 13, check); !errors.Is(e, ErrIntegrity) {
			t.Fatal("forged normalized row exported", e)
		}
	})
	t.Run("rewritten original and untrusted digest are not evidence", func(t *testing.T) {
		in, e := s.FinanceRecord(ctx, tenant, "source", inv.ID)
		if e != nil {
			t.Fatal(e)
		}
		d, e := finance.Decode(in.Manifest)
		if e != nil {
			t.Fatal(e)
		}
		original := []byte(strings.ReplaceAll(invCSV, "\n", "\r\n"))
		changed := *d.Source
		changed.OriginalSHA256 = finance.Digest(original)
		manifest, e := finance.EncodeSource(changed)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := admin.Exec(ctx, `ALTER TABLE auditproof.finance_sources DISABLE TRIGGER USER`); e != nil {
			t.Fatal(e)
		}
		update := func(raw, canonical []byte) error {
			_, e := admin.Exec(ctx, `UPDATE auditproof.finance_sources SET original=$1,original_sha256=$2,manifest=$3,manifest_sha256=$4 WHERE tenant_id=$5 AND id=$6::uuid`, raw, finance.Digest(raw), canonical, finance.Digest(canonical), tenant, inv.ID)
			return e
		}
		defer func() {
			if e := update(in.Original, in.Manifest); e != nil {
				t.Error(e)
			}
			if _, e := admin.Exec(ctx, `ALTER TABLE auditproof.finance_sources ENABLE ALWAYS TRIGGER auditproof_immutable_rows`); e != nil {
				t.Error(e)
			}
		}()
		if e := update(original, manifest); e != nil {
			t.Fatal(e)
		}
		if _, e := s.FinanceExportChecked(ctx, tenant, run.ID, 13, check); !errors.Is(e, ErrIntegrity) {
			t.Fatal("rewritten original/digest exported", e)
		}
	})
	t.Run("missing approval parent fails closed", func(t *testing.T) {
		for _, query := range []string{`ALTER TABLE auditproof.finance_approvals DISABLE TRIGGER USER`, `ALTER TABLE auditproof.finance_approval_commands DISABLE TRIGGER USER`} {
			if _, e := admin.Exec(ctx, query); e != nil {
				t.Fatal(e)
			}
		}
		for _, query := range []string{`DELETE FROM auditproof.finance_approval_commands WHERE tenant_id=$1 AND approval_id=$2::uuid`, `DELETE FROM auditproof.finance_approvals WHERE tenant_id=$1 AND id=$2::uuid`} {
			if _, e := admin.Exec(ctx, query, tenant, approval.ID); e != nil {
				t.Fatal(e)
			}
		}
		if _, e := s.FinanceExportChecked(ctx, tenant, run.ID, 13, check); !errors.Is(e, ErrIntegrity) {
			t.Fatal("missing accepted parent exported", e)
		}
	})
}
