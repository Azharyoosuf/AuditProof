package ledger

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
)

func TestPublicationQueueValidation(t *testing.T) {
	p := &PublicationStore{}
	for _, ttl := range []time.Duration{0, 29 * time.Second, 16 * time.Minute} {
		if _, e := p.Claim(context.Background(), "tenant", strings.Repeat("a", 64), ttl); !errors.Is(e, ErrInvalidInput) {
			t.Fatal(e)
		}
	}
	if _, e := p.Claim(context.Background(), "tenant", "BAD", time.Minute); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	if e := p.Complete(context.Background(), PublicationLease{}, PublicationCompletion{}, nil); !errors.Is(e, ErrInvalidInput) {
		t.Fatal(e)
	}
	for _, refs := range []string{`[]`, `{"a":1,"a":2}`, `{} {}`, strings.Repeat("x", 65537)} {
		if _, e := normalizePublicationCompletion("tenant", PublicationCompletion{PreviousStateSHA256: strings.Repeat("1", 64), StateSHA256: strings.Repeat("2", 64), ReceiptSequence: 0, CheckpointSequence: 2, ReferencesJSON: []byte(refs)}); !errors.Is(e, ErrInvalidInput) {
			t.Fatal(e)
		}
	}
}

// The child consumes only synthetic disposable fixture credentials via its
// environment. It never prints a DSN, callback state, owner token or references.
func TestPublicationQueueChild(t *testing.T) {
	dsn := os.Getenv("AUDITPROOF_PUBLICATION_CHILD_DSN")
	if dsn == "" {
		t.Skip("publication process helper")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p, e := NewPublisher(ctx, dsn)
	if e != nil {
		t.Fatal("child publisher connection refused")
	}
	defer p.Close()
	_, e = p.Claim(ctx, os.Getenv("AUDITPROOF_PUBLICATION_CHILD_TENANT"), os.Getenv("AUDITPROOF_PUBLICATION_CHILD_OWNER"), time.Minute)
	if errors.Is(e, ErrLeaseBusy) {
		fmt.Println("publication-child:busy")
		return
	}
	if e != nil {
		t.Fatal("child publication claim failed")
	}
	fmt.Println("publication-child:claimed")
}
func TestPublicationQueuePostgres(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("set AUDITPROOF_TEST_DATABASE_URL to the explicitly approved disposable fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	control, e := pgx.Connect(ctx, base)
	if e != nil {
		t.Fatal("connect disposable PostgreSQL fixture")
	}
	random := make([]byte, 10)
	if _, e = rand.Read(random); e != nil {
		t.Fatal(e)
	}
	suffix := hex.EncodeToString(random)
	db := "ap_pub_" + suffix
	if _, e = control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{db}.Sanitize()); e != nil {
		control.Close(context.Background())
		t.Fatal(e)
	}
	roles := []string{"ap_pub_" + suffix, "ap_app_" + suffix, "ap_reader_" + suffix}
	password := suffix + "_synthetic"
	var stores []*Store
	var pubs []*PublicationStore
	var admin *pgx.Conn
	t.Cleanup(func() {
		cleanup, c := context.WithTimeout(context.Background(), 20*time.Second)
		defer c()
		for _, p := range pubs {
			p.Close()
		}
		for _, s := range stores {
			s.Close()
		}
		if admin != nil {
			admin.Close(cleanup)
		}
		if _, e := control.Exec(cleanup, "DROP DATABASE "+pgx.Identifier{db}.Sanitize()+" WITH (FORCE)"); e != nil {
			t.Error(e)
		}
		for _, role := range roles {
			if _, e := control.Exec(cleanup, "DROP ROLE IF EXISTS "+pgx.Identifier{role}.Sanitize()); e != nil {
				t.Error(e)
			}
		}
		control.Close(cleanup)
	})
	u, e := url.Parse(base)
	if e != nil {
		t.Fatal(e)
	}
	u.Path = "/" + db
	admin, e = pgx.Connect(ctx, u.String())
	if e != nil {
		t.Fatal(e)
	}
	// Registered schema3->4 must preserve actual event bytes and durable jobs.
	sources := [][]byte{[]byte(migrations.SQL)}
	for _, file := range []string{"002_publication_append.sql", "003_finance.sql"} {
		b, e := os.ReadFile("../../migrations/" + file)
		if e != nil {
			t.Fatal(e)
		}
		sources = append(sources, b)
	}
	for _, source := range sources {
		if _, e = admin.Exec(ctx, string(source)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = admin.Exec(ctx, `CREATE TABLE auditproof.schema_migrations(version integer PRIMARY KEY,checksum text NOT NULL); ALTER TABLE auditproof.schema_migrations OWNER TO auditproof_owner; GRANT SELECT ON auditproof.schema_migrations TO auditproof_app,auditproof_reader`); e != nil {
		t.Fatal(e)
	}
	for i, b := range sources {
		s := sha256.Sum256(b)
		if _, e = admin.Exec(ctx, `INSERT INTO auditproof.schema_migrations VALUES($1,$2)`, i+1, hex.EncodeToString(s[:])); e != nil {
			t.Fatal(e)
		}
	}
	for i, role := range roles {
		if _, e = control.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" LOGIN INHERIT PASSWORD '"+password+"'"); e != nil {
			t.Fatal(e)
		}
		if i > 0 {
			group := []string{"", "auditproof_app", "auditproof_reader"}[i]
			if _, e = control.Exec(ctx, "GRANT "+group+" TO "+pgx.Identifier{role}.Sanitize()); e != nil {
				t.Fatal(e)
			}
		}
	}
	roleURL := func(index int) string { v := *u; v.User = url.UserPassword(roles[index], password); return v.String() }
	app, e := New(ctx, roleURL(1))
	if e != nil {
		t.Fatal(e)
	}
	stores = append(stores, app)
	original, e := app.Append(ctx, "upgrade", sampleInput("before-publication-worker"))
	if e != nil {
		t.Fatal(e)
	}
	if e = migrations.Apply(ctx, admin); e != nil {
		t.Fatal(e)
	}
	if e = migrations.Apply(ctx, admin); e != nil {
		t.Fatal(e)
	}
	if _, e = control.Exec(ctx, "GRANT auditproof_publisher TO "+pgx.Identifier{roles[0]}.Sanitize()); e != nil {
		t.Fatal(e)
	}
	pub, e := NewPublisher(ctx, roleURL(0))
	if e != nil {
		t.Fatal(e)
	}
	pubs = append(pubs, pub)
	other, e := NewPublisher(ctx, roleURL(0))
	if e != nil {
		t.Fatal(e)
	}
	pubs = append(pubs, other)
	events, e := pub.Snapshot(ctx, "upgrade")
	if e != nil || len(events) != 1 || events[0].HashChain != original.HashChain || string(events[0].Data) != string(original.Data) {
		t.Fatalf("schema3 upgrade changed committed event: %v", e)
	}
	var jobs int
	if e = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.publication_work WHERE tenant_id='upgrade' AND state='pending'`).Scan(&jobs); e != nil || jobs != 1 {
		t.Fatal("upgrade changed pending publication work")
	}
	t.Run("restricted_roles", func(t *testing.T) {
		for _, dsn := range []string{u.String(), roleURL(1), roleURL(2)} {
			if p, e := NewPublisher(ctx, dsn); e == nil {
				p.Close()
				t.Fatal("unsafe/nonpublisher role accepted")
			}
		}

		if s, e := New(ctx, roleURL(0)); e == nil {
			s.Close()
			t.Fatal("dedicated publisher credentials accepted by API constructor")
		}
		// Direct per-function grants are unsafe even without publisher membership.
		// Exercise both the API login and a genuine signer-reader login, restoring
		// every capability after the bounded case rather than changing group roles.
		signatures := []string{"claim_publication_v1(text,text,bigint)", "renew_publication_v1(text,bigint,text,text,bigint,bigint)", "check_publication_completion_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)", "record_publication_v1(text,bigint,text,text,bigint,text,text,bigint,bigint,text,boolean)", "release_publication_v1(text,bigint,text,text,bigint)"}
		for _, signature := range signatures {
			for _, index := range []int{1, 2} {
				func() {
					role := pgx.Identifier{roles[index]}.Sanitize()
					if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION auditproof."+signature+" TO "+role); err != nil {
						t.Fatal(err)
					}
					defer func() {
						if _, err := admin.Exec(ctx, "REVOKE EXECUTE ON FUNCTION auditproof."+signature+" FROM "+role); err != nil {
							t.Error(err)
						}
					}()
					if s, err := New(ctx, roleURL(index)); err == nil {
						s.Close()
						t.Fatalf("API accepted direct publisher function grant: %s", signature)
					}
					if s, err := NewReader(ctx, roleURL(index)); err == nil {
						s.Close()
						t.Fatalf("reader accepted direct publisher function grant: %s", signature)
					}
				}()
				if s, err := New(ctx, roleURL(index)); err != nil {
					t.Fatalf("ordinary API-safe login failed after revoke: %v", err)
				} else {
					s.Close()
				}
				if index == 2 {
					if s, err := NewReader(ctx, roleURL(index)); err != nil {
						t.Fatalf("reader login failed after revoke: %v", err)
					} else {
						s.Close()
					}
				}
			}
		}
		if s, err := NewPublisher(ctx, roleURL(0)); err != nil {
			t.Fatalf("dedicated publisher lost its capabilities: %v", err)
		} else {
			s.Close()
		}
		if r, e := NewReader(ctx, roleURL(0)); e == nil {
			r.Close()
			t.Fatal("publisher accepted as signer reader")
		}

		for _, setting := range []string{"role=" + roles[1], "session_authorization=" + roles[1]} {
			masked := *u
			q := masked.Query()
			q.Set("options", "-c "+setting)
			masked.RawQuery = q.Encode()
			if s, err := New(ctx, masked.String()); err == nil {
				s.Close()
				t.Fatal("API accepted masked original/session identity")
			}
		}
		for _, setting := range []string{"role=" + roles[0], "session_authorization=" + roles[0]} {
			masked := *u
			q := masked.Query()
			q.Set("options", "-c "+setting)
			masked.RawQuery = q.Encode()
			if p, e := NewPublisher(ctx, masked.String()); e == nil {
				p.Close()
				t.Fatal("original/session identity masking accepted")
			}
		}
		for _, group := range []string{"auditproof_app", "auditproof_reader"} {
			if _, e = control.Exec(ctx, "GRANT "+group+" TO "+pgx.Identifier{roles[0]}.Sanitize()); e != nil {
				t.Fatal(e)
			}
			if p, e := NewPublisher(ctx, roleURL(0)); e == nil {
				p.Close()
				t.Fatal("publisher cross-role membership accepted")
			}
			if _, e = control.Exec(ctx, "REVOKE "+group+" FROM "+pgx.Identifier{roles[0]}.Sanitize()); e != nil {
				t.Fatal(e)
			}
		}
		for _, grant := range []string{"INSERT", "INSERT(tenant_id)"} {
			if _, e = admin.Exec(ctx, "GRANT "+grant+" ON auditproof.publication_tenants TO "+pgx.Identifier{roles[0]}.Sanitize()); e != nil {
				t.Fatal(e)
			}
			if p, e := NewPublisher(ctx, roleURL(0)); e == nil {
				p.Close()
				t.Fatal("direct queue write capability accepted")
			}
			if _, e = admin.Exec(ctx, "REVOKE "+grant+" ON auditproof.publication_tenants FROM "+pgx.Identifier{roles[0]}.Sanitize()); e != nil {
				t.Fatal(e)
			}
		}
		for _, table := range []string{"events", "publication_tasks", "publication_work", "publication_admission", "publication_tenants", "publication_completions"} {
			for _, sql := range []string{"INSERT INTO auditproof." + table + " DEFAULT VALUES", "UPDATE auditproof." + table + " SET tenant_id=tenant_id", "DELETE FROM auditproof." + table, "TRUNCATE auditproof." + table} {
				if table == "publication_admission" && strings.HasPrefix(sql, "UPDATE") {
					sql = "UPDATE auditproof.publication_admission SET pending_count=pending_count"
				}
				if _, e = pub.store.pool.Exec(ctx, sql); e == nil {
					t.Fatalf("publisher direct mutation accepted: %s", sql)
				}
			}
		}
		for _, s := range []*Store{app} {
			if _, e = s.pool.Exec(ctx, `SELECT * FROM auditproof.claim_publication_v1('tenant',$1,60000000)`, strings.Repeat("a", 64)); e == nil {
				t.Fatal("app called publication lease function")
			}
		}
		if _, e = pub.store.Append(ctx, "tenant", sampleInput("publisher-cannot-append")); e == nil {
			t.Fatal("publisher appended event")
		}
	})
	ownerA := strings.Repeat("a", 64)
	ownerB := strings.Repeat("b", 64)
	appendEvent := func(tenant, id string) Event {
		t.Helper()
		v, e := app.Append(ctx, tenant, sampleInput(id))
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	claim := func(tenant, owner string) PublicationLease {
		t.Helper()
		v, e := pub.Claim(ctx, tenant, owner, time.Minute)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	completion := func(prev, next string, receipt, cycle int64) PublicationCompletion {
		return PublicationCompletion{PreviousStateSHA256: strings.Repeat(prev, 64), StateSHA256: strings.Repeat(next, 64), ReceiptSequence: receipt, CheckpointSequence: cycle, ReferencesJSON: []byte(`{"z":"synthetic","a":1}`)}
	}
	count := func() int64 {
		t.Helper()
		var n int64
		if e := admin.QueryRow(ctx, `SELECT pending_count FROM auditproof.publication_admission WHERE id=1`).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	expire := func(tenant string) {
		t.Helper()
		if _, e := admin.Exec(ctx, `UPDATE auditproof.publication_tenants SET expires_at=clock_timestamp()-interval '1 second' WHERE tenant_id=$1`, tenant); e != nil {
			t.Fatal(e)
		}
	}
	first := appendEvent("tenant-a", "a-1")
	second := appendEvent("tenant-a", "a-2")
	appendEvent("tenant-b", "b-1")
	lease := claim("tenant-a", ownerA)
	if lease.Sequence != 1 || lease.EventHash != first.HashChain || lease.CompletedSequence != 0 || lease.StateSHA256 != "" || lease.CheckpointSequence != 0 {
		t.Fatal("initial lease/floor binding")
	}
	if _, e = other.Claim(ctx, "tenant-a", ownerB, time.Minute); !errors.Is(e, ErrLeaseBusy) {
		t.Fatalf("tenant fencing: %v", e)
	}
	distinct := claim("tenant-b", ownerB)
	if distinct.Sequence != 1 {
		t.Fatal("distinct tenant blocked")
	}
	renewed, e := pub.Renew(ctx, lease, 2*time.Minute)
	if e != nil || !renewed.ExpiresAt.After(lease.ExpiresAt) {
		t.Fatalf("lease renewal: %v", e)
	}
	lease = renewed
	expire("tenant-a")
	if _, e = pub.Renew(ctx, lease, time.Minute); !errors.Is(e, ErrLeaseLost) {
		t.Fatalf("expired renewal: %v", e)
	}
	replacement := claim("tenant-a", ownerB)
	if replacement.Fence <= lease.Fence || replacement.Sequence != lease.Sequence {
		t.Fatal("takeover fence did not advance")
	}
	before := count()
	calls := 0
	c1 := completion("1", "2", 1, 2)
	promote := func(context.Context) error { calls++; return nil }
	if e = pub.Complete(ctx, lease, c1, promote); !errors.Is(e, ErrLeaseLost) || calls != 0 {
		t.Fatalf("stale fence promoted: %v", e)
	}
	forged := replacement
	forged.Sequence = 2
	forged.EventHash = second.HashChain
	if e = pub.Complete(ctx, forged, c1, promote); !errors.Is(e, ErrLeaseLost) || calls != 0 {
		t.Fatalf("wrong task lease promoted: %v", e)
	}
	bad := c1
	bad.ReceiptSequence = 2
	if e = pub.Complete(ctx, replacement, bad, promote); !errors.Is(e, ErrIntegrity) || calls != 0 {
		t.Fatalf("wrong count promoted: %v", e)
	}
	failed := errors.New("synthetic local CAS failure")
	if e = pub.Complete(ctx, replacement, c1, func(context.Context) error { return failed }); !errors.Is(e, failed) || count() != before {
		t.Fatalf("failed CAS changed work/accounting: %v", e)
	}
	if e = pub.Complete(ctx, replacement, c1, promote); e != nil || calls != 1 || count() != before-1 {
		t.Fatalf("completion/accounting: %v", e)
	}
	if e = pub.Complete(ctx, replacement, c1, promote); e != nil || calls != 1 || count() != before-1 {
		t.Fatalf("duplicate completion was not exact idempotent: %v", e)
	}
	bad = c1
	bad.ReferencesJSON = []byte(`{"changed":true}`)
	if e = pub.Complete(ctx, replacement, bad, promote); !errors.Is(e, ErrIntegrity) || calls != 1 {
		t.Fatalf("conflicting completion: %v", e)
	}
	next := claim("tenant-a", ownerA)
	if next.Sequence != 2 || next.CompletedSequence != 1 || next.StateSHA256 != c1.StateSHA256 || next.CheckpointSequence != 2 {
		t.Fatal("next lease missing accepted floor")
	}
	c2 := completion("2", "3", 2, 3)
	bad = c2
	bad.CheckpointSequence = 4
	if e = pub.Complete(ctx, next, bad, promote); !errors.Is(e, ErrIntegrity) {
		t.Fatalf("checkpoint cycle gap: %v", e)
	}
	if e = pub.Complete(ctx, next, c2, promote); e != nil {
		t.Fatal(e)
	}
	idle := claim("tenant-a", ownerA)
	if idle.Sequence != 0 || idle.EventHash != "" || idle.CompletedSequence != 2 {
		t.Fatal("idle claim differs from completed prefix")
	}
	appendEvent("tenant-a", "a-3")
	idleCalls := 0
	if e = pub.Complete(ctx, idle, completion("3", "4", 2, 4), func(context.Context) error { idleCalls++; return nil }); !errors.Is(e, ErrIntegrity) || idleCalls != 0 {
		t.Fatalf("idle task-race promoted before precheck: %v", e)
	}
	expire("tenant-a")
	next = claim("tenant-a", ownerB)
	if next.Sequence != 3 {
		t.Fatal("expired idle did not select next event")
	}
	if e = pub.Complete(ctx, next, completion("3", "4", 3, 4), promote); e != nil {
		t.Fatal(e)
	}
	idle = claim("tenant-a", ownerA)
	before = count()
	if e = pub.Complete(ctx, idle, completion("4", "5", 3, 5), promote); e != nil || count() != before {
		t.Fatalf("idle decremented admission: %v", e)
	}
	before = count()
	if e = pub.Complete(ctx, replacement, c1, func(context.Context) error { t.Fatal("historical exact ack repeated CAS"); return nil }); e != nil || count() != before {
		t.Fatalf("historical exact ack changed accounting: %v", e)
	}

	t.Run("idle_CAS_rollback_then_new_event_reconciles_without_decrement", func(t *testing.T) {
		tenant := "idle-recovery"
		idle := claim(tenant, ownerA)
		frozen := completion("1", "2", 0, 2)
		invalid := frozen
		invalid.IdleRecovery = true
		attempts := 0
		promote := func(context.Context) error { attempts++; return nil }
		if err := pub.Complete(ctx, idle, invalid, promote); !errors.Is(err, ErrInvalidInput) || attempts != 0 {
			t.Fatalf("recovery flag on idle0: %v", err)
		}
		// The protected pointer can survive even when its surrounding DB work rolls
		// back. Model that external effect separately from SQL's authoritative lease.
		pointerAdvanced := false
		lostAck := errors.New("synthetic SQL rollback after external idle CAS")
		if err := pub.Complete(ctx, idle, frozen, func(context.Context) error { pointerAdvanced = true; return lostAck }); !errors.Is(err, lostAck) || !pointerAdvanced {
			t.Fatal("idle crash fixture did not preserve external effect")
		}
		event := appendEvent(tenant, "arrived-after-idle-CAS")
		pending := count()
		expire(tenant)
		takeover := claim(tenant, ownerB)
		if takeover.Sequence != 1 || takeover.EventHash != event.HashChain || takeover.CompletedSequence != 0 || takeover.StateSHA256 != "" {
			t.Fatal("event takeover context changed")
		}
		if err := pub.Complete(ctx, takeover, frozen, promote); !errors.Is(err, ErrIntegrity) || attempts != 0 {
			t.Fatalf("implicit idle count mismatch accepted: %v", err)
		}
		recovery := frozen
		recovery.IdleRecovery = true
		invalid = recovery
		invalid.ReceiptSequence = 1
		if err := pub.Complete(ctx, takeover, invalid, promote); !errors.Is(err, ErrIntegrity) || attempts != 0 {
			t.Fatalf("recovery advanced receipt count: %v", err)
		}
		if err := pub.Complete(ctx, takeover, recovery, promote); err != nil || attempts != 1 {
			t.Fatalf("explicit idle metadata recovery: %v", err)
		}
		var work string
		var prefix, cycle, fence int64
		var state string
		var active, flag bool
		if err := admin.QueryRow(ctx, `SELECT w.state,t.completed_sequence,t.checkpoint_sequence,t.state_sha256,t.fence,t.active,c.idle_recovery FROM auditproof.publication_tenants t JOIN auditproof.publication_work w ON w.tenant_id=t.tenant_id AND w.event_sequence=1 JOIN auditproof.publication_completions c ON c.tenant_id=t.tenant_id AND c.fence=t.fence WHERE t.tenant_id=$1`, tenant).Scan(&work, &prefix, &cycle, &state, &fence, &active, &flag); err != nil {
			t.Fatal(err)
		}
		if work != "pending" || prefix != 0 || cycle != 2 || state != recovery.StateSHA256 || fence != takeover.Fence || active || !flag || count() != pending {
			t.Fatal("idle recovery completed event/decremented admission/changed generation")
		}
		if err := pub.Complete(ctx, takeover, recovery, promote); err != nil || attempts != 1 || count() != pending {
			t.Fatalf("idle recovery exact retry: %v", err)
		}
		invalid = recovery
		invalid.IdleRecovery = false
		if err := pub.Complete(ctx, takeover, invalid, promote); !errors.Is(err, ErrIntegrity) {
			t.Fatalf("idempotent identity ignored recovery flag: %v", err)
		}
		next := claim(tenant, ownerA)
		if next.Sequence != 1 || next.Fence <= takeover.Fence || next.CompletedSequence != 0 || next.StateSHA256 != recovery.StateSHA256 || next.CheckpointSequence != 2 {
			t.Fatal("next event lost recovered checkpoint floor")
		}
		if err := pub.Complete(ctx, next, completion("2", "3", 1, 3), promote); err != nil || count() != pending-1 {
			t.Fatalf("subsequent event publication did not decrement exactly once: %v", err)
		}
	})
	t.Run("controlled_release_preserves_work_and_fences_new_owner", func(t *testing.T) {
		appendEvent("release-event", "r-1")
		initial := claim("release-event", ownerA)
		pending := count()
		if e := pub.Release(ctx, initial); e != nil {
			t.Fatal(e)
		}
		var state string
		var completions int
		var floor int64
		if e := admin.QueryRow(ctx, `SELECT w.state,(SELECT count(*) FROM auditproof.publication_completions WHERE tenant_id=$1),t.completed_sequence FROM auditproof.publication_work w JOIN auditproof.publication_tenants t ON t.tenant_id=w.tenant_id WHERE w.tenant_id=$1 AND w.event_sequence=1`, initial.TenantID).Scan(&state, &completions, &floor); e != nil {
			t.Fatal(e)
		}
		if state != "pending" || completions != 0 || floor != 0 || count() != pending {
			t.Fatal("release changed accounting/completion/floor")
		}
		next := claim("release-event", ownerB)
		if next.Fence <= initial.Fence || next.Sequence != initial.Sequence {
			t.Fatal("release did not permit immediate higher-fence claim")
		}
		if e := pub.Release(ctx, initial); !errors.Is(e, ErrLeaseLost) {
			t.Fatalf("stale release canceled replacement: %v", e)
		}
		wrong := next
		wrong.TenantID = "wrong-release-tenant"
		if e := pub.Release(ctx, wrong); !errors.Is(e, ErrLeaseLost) {
			t.Fatalf("wrong-tenant release: %v", e)
		}
		if _, e := pub.Renew(ctx, next, time.Minute); e != nil {
			t.Fatal("stale/wrong release changed live generation")
		}
		expire("release-event")
		if e := pub.Release(ctx, next); !errors.Is(e, ErrLeaseLost) {
			t.Fatalf("expired release: %v", e)
		}
		idle := claim("release-idle", ownerA)
		appendEvent("release-idle", "idle-became-event")
		if e := pub.Release(ctx, idle); e != nil {
			t.Fatal("idle release failed after an event arrived")
		}
		live := claim("release-idle", ownerB)
		if live.Sequence != 1 || live.Fence <= idle.Fence {
			t.Fatal("released idle did not expose pending event immediately")
		}
		if e := pub.Release(ctx, live); e != nil {
			t.Fatal(e)
		}
		if e := pub.Release(ctx, live); !errors.Is(e, ErrLeaseLost) {
			t.Fatalf("repeat release: %v", e)
		}
	})
	t.Run("lease_transaction_fences_local_promotion", func(t *testing.T) {
		appendEvent("tenant-c", "c-1")
		l := claim("tenant-c", ownerA)
		entered := make(chan struct{})
		release := make(chan struct{})
		result := make(chan error, 1)
		go func() {
			result <- pub.Complete(ctx, l, completion("1", "2", 1, 2), func(local context.Context) error {
				close(entered)
				select {
				case <-release:
					return nil
				case <-local.Done():
					return local.Err()
				}
			})
		}()
		<-entered
		waitCtx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
		_, waitErr := other.Claim(waitCtx, "tenant-c", ownerB, time.Minute)
		cancel()
		if !errors.Is(waitErr, context.DeadlineExceeded) {
			close(release)
			<-result
			t.Fatalf("canceled lock wait: %v", waitErr)
		}
		// A distinct tenant claim does not wait on this tenant's local CAS.
		if _, e = other.Claim(ctx, "tenant-d", ownerB, time.Minute); e != nil {
			close(release)
			<-result
			t.Fatal(e)
		}
		close(release)
		if e = <-result; e != nil {
			t.Fatal(e)
		}
	})
	t.Run("true_process_same_tenant_claim", func(t *testing.T) {
		executable, e := os.Executable()
		if e != nil {
			t.Fatal(e)
		}
		var wg sync.WaitGroup
		outputs := make([]string, 2)
		errs := make([]error, 2)
		for i, owner := range []string{ownerA, ownerB} {
			wg.Add(1)
			go func(i int, owner string) {
				defer wg.Done()
				command := exec.CommandContext(ctx, executable, "-test.run=^TestPublicationQueueChild$")
				command.Env = append(os.Environ(), "AUDITPROOF_PUBLICATION_CHILD_DSN="+roleURL(0), "AUDITPROOF_PUBLICATION_CHILD_TENANT=process-tenant", "AUDITPROOF_PUBLICATION_CHILD_OWNER="+owner)
				b, err := command.CombinedOutput()
				outputs[i] = string(b)
				errs[i] = err
			}(i, owner)
		}
		wg.Wait()
		claimed, busy := 0, 0
		for i, output := range outputs {
			if errs[i] != nil {
				t.Fatal("publication child process failed")
			}
			if strings.Contains(output, "publication-child:claimed") {
				claimed++
			}
			if strings.Contains(output, "publication-child:busy") {
				busy++
			}
		}
		if claimed != 1 || busy != 1 {
			t.Fatalf("process fencing winners=%d busy=%d", claimed, busy)
		}
	})
}
