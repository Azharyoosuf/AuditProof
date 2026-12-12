package ledger

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
)

func TestImportRequiresCheckedHistory(t *testing.T) {
	s := &Store{}
	ctx := context.Background()
	if _, e := s.StageImportChecked(ctx, "tenant", "principal", StageImportInput{}, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.ImportStageChecked(ctx, "tenant", "principal", "id", nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.FinalizeImportChecked(ctx, "tenant", "principal", "id", "request", strings.Repeat("a", 64), nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if _, e := s.FinanceRecordChecked(ctx, "tenant", "source", "id", nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
}

// Uses its own database and login on the explicitly supplied disposable cluster.
func TestImportPostgres(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("import PostgreSQL verification requires explicit disposable AUDITPROOF_TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	control, e := pgx.Connect(ctx, base)
	if e != nil {
		t.Fatal(e)
	}
	defer control.Close(context.Background())
	random := make([]byte, 10)
	if _, e = rand.Read(random); e != nil {
		t.Fatal(e)
	}
	suffix := hex.EncodeToString(random)
	name := "ap_import_" + suffix
	if _, e = control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, e := control.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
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
		t.Fatal(e)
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
	csv := []byte("invoice_id,party_id,invoice_date,amount,currency\nI1,P1,2026-01-01,10.00,INR\n")
	stage := func(tenant, principal, request string, raw []byte) ImportStage {
		t.Helper()
		st, e := s.StageImportChecked(ctx, tenant, principal, StageImportInput{RequestID: request, SourceType: "invoice", Filename: "invoices.csv", Original: raw}, check)
		if e != nil {
			t.Fatal(e)
		}
		return st
	}
	finalize := func(tenant, principal string, st ImportStage, request string) FinanceResult {
		t.Helper()
		r, e := s.FinalizeImportChecked(ctx, tenant, principal, st.ID, request, st.ManifestSHA256, check)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	t.Run("restricted roles", func(t *testing.T) {
		var reader, publisher, app bool
		if e := admin.QueryRow(ctx, `SELECT has_table_privilege('auditproof_reader','auditproof.import_stages','SELECT'),has_table_privilege('auditproof_publisher','auditproof.import_stages','SELECT'),has_table_privilege('auditproof_app','auditproof.import_stages','INSERT,UPDATE,DELETE,TRUNCATE')`).Scan(&reader, &publisher, &app); e != nil || reader || publisher || app {
			t.Fatalf("staging ACLs: %t %t %t %v", reader, publisher, app, e)
		}
		for _, q := range []string{`DELETE FROM auditproof.import_stages`, `UPDATE auditproof.import_stages SET filename='bad'`, `TRUNCATE auditproof.import_stages`, `INSERT INTO auditproof.import_stages(tenant_id) VALUES('bad')`} {
			if _, e := s.pool.Exec(ctx, q); e == nil {
				t.Fatal("direct staging mutation allowed")
			}
		}
	})
	t.Run("runtime refuses staging table and column mutation grants", func(t *testing.T) {
		for _, privilege := range []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE", "UPDATE (original)", "INSERT (original)"} {
			target := pgx.Identifier{name}.Sanitize()
			if _, e := admin.Exec(ctx, fmt.Sprintf("GRANT %s ON auditproof.import_stages TO %s", privilege, target)); e != nil {
				t.Fatal(e)
			}
			unsafe, e := New(ctx, u.String())
			if unsafe != nil {
				unsafe.Close()
			}
			if _, reset := admin.Exec(ctx, fmt.Sprintf("REVOKE %s ON auditproof.import_stages FROM %s", privilege, target)); reset != nil {
				t.Fatal(reset)
			}
			if e == nil {
				t.Fatalf("unsafe staging %s grant accepted", privilege)
			}
		}
	})

	t.Run("preview ownership stable upload and acceptance", func(t *testing.T) {
		st := stage("main", "owner", "upload", csv)
		if !st.Preview.Valid || st.Preview.RowCount != 1 || len(st.ManifestSHA256) != 64 || st.Replay || st.ID[14] != '7' {
			t.Fatalf("bad preview: %+v", st)
		}
		repeat := stage("main", "owner", "upload", csv)
		if !repeat.Replay || repeat.ID != st.ID || !repeat.ExpiresAt.Equal(st.ExpiresAt) {
			t.Fatal("upload retry changed identity/lifetime")
		}
		if _, e := s.StageImportChecked(ctx, "main", "owner", StageImportInput{RequestID: "upload", SourceType: "invoice", Original: []byte("different")}, check); !errors.Is(e, ErrConflict) {
			t.Fatal(e)
		}
		for _, scope := range [][2]string{{"main", "stranger"}, {"other", "owner"}} {
			if _, e := s.ImportStageChecked(ctx, scope[0], scope[1], st.ID, check); !errors.Is(e, ErrImportNotFound) {
				t.Fatal(e)
			}
		}
		if ev, e := s.Records(ctx, "main"); e != nil || len(ev) != 0 {
			t.Fatal("draft emitted an event", e)
		}
		if _, e := s.FinalizeImportChecked(ctx, "main", "owner", st.ID, "final", strings.Repeat("a", 64), check); !errors.Is(e, ErrConflict) {
			t.Fatal(e)
		}
		var pendingBefore int64
		if e := admin.QueryRow(ctx, `SELECT pending_count FROM auditproof.publication_admission`).Scan(&pendingBefore); e != nil {
			t.Fatal(e)
		}
		calls := 0
		deny := errors.New("postacceptance denied")
		_, e := s.FinalizeImportChecked(ctx, "main", "owner", st.ID, "final", st.ManifestSHA256, func(events []Event) error {
			calls++
			if len(events) > 0 {
				return deny
			}
			return nil
		})
		if !errors.Is(e, deny) || calls != 2 {
			t.Fatalf("postcheck: %v calls=%d", e, calls)
		}
		if ev, _ := s.Records(ctx, "main"); len(ev) != 0 {
			t.Fatal("postcheck did not rollback event")
		}
		var pendingAfter, tasks, work, source, commands int64
		if e := admin.QueryRow(ctx, `SELECT (SELECT pending_count FROM auditproof.publication_admission),(SELECT count(*) FROM auditproof.publication_tasks WHERE tenant_id='main'),(SELECT count(*) FROM auditproof.publication_work WHERE tenant_id='main'),(SELECT count(*) FROM auditproof.finance_sources WHERE tenant_id='main'),(SELECT count(*) FROM auditproof.finance_commands WHERE tenant_id='main')`).Scan(&pendingAfter, &tasks, &work, &source, &commands); e != nil || pendingAfter != pendingBefore || tasks != 0 || work != 0 || source != 0 || commands != 0 {
			t.Fatalf("postcheck partially committed publication/finance state: %d %d %d %d %d %v", pendingAfter, tasks, work, source, commands, e)
		}
		r := finalize("main", "owner", st, "final")
		if r.Replay || r.ID != st.ID {
			t.Fatal("first acceptance replayed")
		}
		finalizedUpload := stage("main", "owner", "upload", csv)
		if !finalizedUpload.Replay || finalizedUpload.ID != st.ID || finalizedUpload.Finalized == nil || finalizedUpload.Finalized.ID != r.ID || finalizedUpload.Finalized.Event.HashChain != r.Event.HashChain || !finalizedUpload.CreatedAt.Equal(st.CreatedAt) || !finalizedUpload.ExpiresAt.Equal(st.ExpiresAt) {
			t.Fatal("upload retry after finalization changed binding or lifetime")
		}
		repeatResult := finalize("main", "owner", st, "final")
		alias := finalize("main", "owner", st, "alias")
		if !repeatResult.Replay || !alias.Replay || alias.Event.HashChain != r.Event.HashChain {
			t.Fatal("accepted retry changed event")
		}
		if _, e := s.FinalizeImportChecked(ctx, "main", "owner", st.ID, "final", st.ManifestSHA256, func([]Event) error { return deny }); !errors.Is(e, deny) {
			t.Fatal("accepted retry skipped authority", e)
		}
		var raw []byte
		if e := admin.QueryRow(ctx, `SELECT original FROM auditproof.import_stages WHERE tenant_id='main' AND id=$1::uuid`, st.ID).Scan(&raw); e != nil || raw != nil {
			t.Fatal("redundant raw draft remains", e)
		}
		in, e := s.FinanceRecordChecked(ctx, "main", "source", r.ID, check)
		if e != nil || !bytes.Equal(in.Original, csv) {
			t.Fatal("accepted original missing", e)
		}
		// Backdate both timestamps together to preserve the fixed TTL constraint.
		if _, e = admin.Exec(ctx, `UPDATE auditproof.import_stages SET created_at=created_at-interval '2 days',expires_at=expires_at-interval '2 days' WHERE tenant_id='main'`); e != nil {
			t.Fatal(e)
		}
		if r := finalize("main", "owner", st, "after-expiry"); !r.Replay {
			t.Fatal("finalized retry after expiry appended")
		}
		preview, e := s.ImportStageChecked(ctx, "main", "owner", st.ID, check)
		if e != nil || preview.Finalized == nil {
			t.Fatal("accepted preview after expiry", e)
		}
		expiredFinalizedUpload := stage("main", "owner", "upload", csv)
		if !expiredFinalizedUpload.Replay || expiredFinalizedUpload.ID != preview.ID || expiredFinalizedUpload.Finalized == nil || expiredFinalizedUpload.Finalized.ID != r.ID || !expiredFinalizedUpload.CreatedAt.Equal(preview.CreatedAt) || !expiredFinalizedUpload.ExpiresAt.Equal(preview.ExpiresAt) {
			t.Fatal("upload retry reclaimed or extended finalized stage after draft TTL")
		}
		if ev, e := s.Records(ctx, "main"); e != nil || len(ev) != 1 {
			t.Fatal("finalized upload retries created extra events", e)
		}
		other := stage("main", "another", "other-upload", csv)
		dedup := finalize("main", "another", other, "other-final")
		if !dedup.Replay || dedup.ID != r.ID {
			t.Fatal("raw dedup created a new source")
		}
		accepted, e := s.FinanceRecord(ctx, "main", "source", dedup.ID)
		if e != nil || !bytes.Contains(accepted.Manifest, []byte(`"principal_id":"owner"`)) {
			t.Fatal("dedup changed original principal", e)
		}
	})
	t.Run("invalid expiry quotas and cancellation", func(t *testing.T) {
		invalid := stage("invalid", "owner", "bad", []byte{})
		if invalid.Preview.Valid {
			t.Fatal("invalid CSV accepted")
		}
		if _, e := s.FinalizeImportChecked(ctx, "invalid", "owner", invalid.ID, "bad-final", strings.Repeat("a", 64), check); !errors.Is(e, ErrImportInvalid) {
			t.Fatal(e)
		}
		for i := 0; i < 10; i++ {
			stage("quota", "owner", fmt.Sprint(i), csv)
		}
		if _, e := s.StageImportChecked(ctx, "quota", "owner", StageImportInput{RequestID: "overflow", SourceType: "invoice", Original: csv}, check); !errors.Is(e, ErrImportQuota) {
			t.Fatal(e)
		}
		if _, e := admin.Exec(ctx, `UPDATE auditproof.import_stages SET created_at=created_at-interval '2 days',expires_at=expires_at-interval '2 days' WHERE tenant_id='quota'`); e != nil {
			t.Fatal(e)
		}
		var expiredID, expiredRequestID string
		var expiredAt time.Time
		if e := admin.QueryRow(ctx, `SELECT id::text,request_id,expires_at FROM auditproof.import_stages WHERE tenant_id='quota' LIMIT 1`).Scan(&expiredID, &expiredRequestID, &expiredAt); e != nil {
			t.Fatal(e)
		}
		if _, e := s.ImportStageChecked(ctx, "quota", "owner", expiredID, check); !errors.Is(e, ErrImportExpired) {
			t.Fatal(e)
		}
		if _, e := s.FinalizeImportChecked(ctx, "quota", "owner", expiredID, "expired", strings.Repeat("a", 64), check); !errors.Is(e, ErrImportExpired) {
			t.Fatal(e)
		}
		reclaimed := stage("quota", "owner", expiredRequestID, csv)
		if reclaimed.Replay || reclaimed.ID == expiredID || !reclaimed.CreatedAt.After(expiredAt) || reclaimed.Finalized != nil {
			t.Fatal("expired upload request did not begin a new draft retry window")
		}
		if _, e := s.ImportStageChecked(ctx, "quota", "owner", expiredID, check); !errors.Is(e, ErrImportNotFound) {
			t.Fatal("reclaimed expired stage remained addressable", e)
		}
		reclaimedRetry := stage("quota", "owner", expiredRequestID, csv)
		if !reclaimedRetry.Replay || reclaimedRetry.ID != reclaimed.ID || !reclaimedRetry.ExpiresAt.Equal(reclaimed.ExpiresAt) {
			t.Fatal("new draft retry binding did not remain stable")
		}
		if ev, e := s.Records(ctx, "quota"); e != nil || len(ev) != 0 {
			t.Fatal("draft reclamation created accepted history", e)
		}
		lock, e := admin.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = lock.Exec(ctx, `SELECT pg_advisory_xact_lock(auditproof.tenant_lock_key('cancel'))`); e != nil {
			t.Fatal(e)
		}
		short, done := context.WithTimeout(ctx, 50*time.Millisecond)
		defer done()
		if _, e := s.StageImportChecked(short, "cancel", "owner", StageImportInput{RequestID: "cancel", SourceType: "invoice", Original: csv}, check); e == nil {
			t.Fatal("lock wait ignored cancellation")
		}
		if e := lock.Rollback(ctx); e != nil {
			t.Fatal(e)
		}
		var count int
		if e := admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.import_stages WHERE tenant_id='cancel'`).Scan(&count); e != nil || count != 0 {
			t.Fatal("cancelled upload persisted", e)
		}
	})
	t.Run("concurrent finalize", func(t *testing.T) {
		st := stage("concurrent", "owner", "up", csv)
		var wg sync.WaitGroup
		results := make(chan FinanceResult, 2)
		errs := make(chan error, 2)
		for _, store := range []*Store{s, s2} {
			wg.Add(1)
			go func(store *Store) {
				defer wg.Done()
				r, e := store.FinalizeImportChecked(ctx, "concurrent", "owner", st.ID, "same", st.ManifestSHA256, check)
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
		fresh := 0
		for r := range results {
			if !r.Replay {
				fresh++
			}
		}
		ev, e := s.Records(ctx, "concurrent")
		if e != nil || len(ev) != 1 || fresh != 1 {
			t.Fatal("concurrent finalize duplicated acceptance", e)
		}
	})
	t.Run("publication backpressure rolls back staging acceptance", func(t *testing.T) {
		st := stage("publication-full", "owner", "upload", csv)
		if _, e := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=pending_count`); e != nil {
			t.Fatal(e)
		}
		_, finalErr := s.FinalizeImportChecked(ctx, "publication-full", "owner", st.ID, "final", st.ManifestSHA256, check)
		// Restore admission even when the assertion fails so later tests remain useful.
		if _, e := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=1000`); e != nil {
			t.Fatal(e)
		}
		if !errors.Is(finalErr, ErrBackpressure) {
			t.Fatal(finalErr)
		}
		got, e := s.ImportStageChecked(ctx, "publication-full", "owner", st.ID, check)
		if e != nil || got.Finalized != nil {
			t.Fatal("publication failure finalized draft", e)
		}
		if ev, e := s.Records(ctx, "publication-full"); e != nil || len(ev) != 0 {
			t.Fatal("publication failure committed event", e)
		}
	})

	t.Run("draft and finalized candidate tamper", func(t *testing.T) {
		st := stage("tamper", "owner", "up", csv)
		if _, e := admin.Exec(ctx, `UPDATE auditproof.import_stages SET manifest_sha256=$1 WHERE tenant_id='tamper'`, strings.Repeat("0", 64)); e != nil {
			t.Fatal(e)
		}
		if _, e := s.ImportStageChecked(ctx, "tamper", "owner", st.ID, check); !errors.Is(e, ErrIntegrity) {
			t.Fatal("tampered candidate returned", e)
		}
		if _, e := s.FinalizeImportChecked(ctx, "tamper", "owner", st.ID, "bad", strings.Repeat("0", 64), check); !errors.Is(e, ErrIntegrity) {
			t.Fatal("tampered candidate accepted", e)
		}
		acceptedStage := stage("tamper-final", "owner", "up", csv)
		finalize("tamper-final", "owner", acceptedStage, "final")
		if _, e := admin.Exec(ctx, `UPDATE auditproof.import_stages SET principal_id='rewritten' WHERE tenant_id='tamper-final'`); e != nil {
			t.Fatal(e)
		}
		if _, e := s.FinalizeImportChecked(ctx, "tamper-final", "rewritten", acceptedStage.ID, "retry", acceptedStage.ManifestSHA256, check); !errors.Is(e, ErrIntegrity) {
			t.Fatal("finalized pointer alone trusted", e)
		}
	})
	t.Run("global admission and byte budgets", func(t *testing.T) {
		// Reclaim expired drafts without touching finalized tombstones or evidence.
		if _, e := admin.Exec(ctx, `UPDATE auditproof.import_stages SET created_at=created_at-interval '2 days',expires_at=expires_at-interval '2 days' WHERE finalized_source_id IS NULL`); e != nil {
			t.Fatal(e)
		}
		oneMiB := bytes.Repeat([]byte("x"), 1<<20)
		for i := 0; i < 10; i++ {
			stage("byte-budget", "owner", fmt.Sprint(i), oneMiB)
		}
		var total int
		if e := admin.QueryRow(ctx, `SELECT sum(octet_length(original)) FROM auditproof.import_stages WHERE tenant_id='byte-budget'`).Scan(&total); e != nil || total != 10<<20 {
			t.Fatalf("tenant byte accounting: %d %v", total, e)
		}
		if _, e := s.StageImportChecked(ctx, "byte-budget", "owner", StageImportInput{RequestID: "eleventh", SourceType: "invoice", Original: []byte("x")}, check); !errors.Is(e, ErrImportQuota) {
			t.Fatal(e)
		}
		// Exactly 100 live stages are admitted across tenants, regardless of count
		// or source aliases in the permanent finalized metadata.
		for tenant := 0; tenant < 9; tenant++ {
			for i := 0; i < 10; i++ {
				stage(fmt.Sprint("global-", tenant), "owner", fmt.Sprint(i), oneMiB)
			}
		}
		if e := admin.QueryRow(ctx, `SELECT sum(octet_length(original)) FROM auditproof.import_stages WHERE finalized_source_id IS NULL`).Scan(&total); e != nil || total != 100<<20 {
			t.Fatalf("global byte accounting: %d %v", total, e)
		}
		if _, e := s.StageImportChecked(ctx, "global-overflow", "owner", StageImportInput{RequestID: "overflow", SourceType: "invoice", Original: csv}, check); !errors.Is(e, ErrImportQuota) {
			t.Fatal(e)
		}
		// An existing accepted retry works even while draft admission is full.
		var id, sha string
		if e := admin.QueryRow(ctx, `SELECT id::text,manifest_sha256 FROM auditproof.import_stages WHERE tenant_id='main' AND principal_id='owner'`).Scan(&id, &sha); e != nil {
			t.Fatal(e)
		}
		if r, e := s.FinalizeImportChecked(ctx, "main", "owner", id, "at-stage-capacity", sha, check); e != nil || !r.Replay {
			t.Fatal("accepted retry blocked at staging capacity", e)
		}
	})

}
