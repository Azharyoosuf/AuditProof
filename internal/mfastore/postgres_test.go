package mfastore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/mfa"
)

// Run only against a separately approved, migrated disposable PostgreSQL18 fixture.
// This never creates a listener, migrates a database, or removes fixture state.
func TestPostgresSingleConsumptionAndRecovery(t *testing.T) {
	if os.Getenv("AUDITPROOF_MFA_DISPOSABLE_FIXTURE_APPROVED") != "yes" {
		t.Skip("separately approved disposable MFA fixture required")
	}
	runtimeDSN, adminDSN := os.Getenv("AUDITPROOF_MFA_TEST_RUNTIME_URL"), os.Getenv("AUDITPROOF_MFA_TEST_ADMIN_URL")
	if runtimeDSN == "" || adminDSN == "" {
		t.Fatal("approved fixture requires runtime and restricted MFA-admin connections")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, e := New(ctx, runtimeDSN)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	admin, e := NewAdmin(ctx, adminDSN)
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close()
	realm, e := store.Realm(ctx)
	if e != nil {
		t.Fatal("fixture realm must be initialized independently")
	}
	if e = admin.Initialize(ctx, realm); e != nil {
		t.Fatal(e)
	}
	random := func() string {
		b := make([]byte, 32)
		if _, e := rand.Read(b); e != nil {
			t.Fatal(e)
		}
		return hex.EncodeToString(b)
	}
	subject := mfa.Subject{TenantID: "mfa-fixture", PrincipalID: random(), TokenHash: random()}
	grant := random()
	u, e := admin.Grant(ctx, subject, grant, "disposable integration fixture", false)
	if e != nil {
		t.Fatal(e)
	}
	ceremony := func(epoch int64) mfa.Ceremony {
		return mfa.Ceremony{IDHash: random(), Subject: subject, Kind: mfa.Registration, Epoch: epoch, SessionData: json.RawMessage(`{"fixture":true}`), CookieHash: random(), CSRFHash: random()}
	}
	c := ceremony(u.Epoch)
	if e = store.Begin(ctx, c, grant); e != nil {
		t.Fatal(e)
	}
	called := false
	verify := func(latest mfa.User, actual mfa.Ceremony) (mfa.CredentialRecord, error) {
		called = true
		if latest.Subject != subject || actual.IDHash != c.IDHash {
			t.Fatal("wrong locked state")
		}
		return mfa.CredentialRecord{ID: random(), Ciphertext: []byte("fixture ciphertext")}, nil
	}
	if _, e = store.Finish(ctx, c.IDHash, random(), c.CSRFHash, verify); !errors.Is(e, mfa.ErrDenied) {
		t.Fatalf("binding denial: %v", e)
	}
	if called {
		t.Fatal("verification ran despite cookie mismatch")
	}
	if _, e = store.Finish(ctx, c.IDHash, c.CookieHash, c.CSRFHash, verify); !errors.Is(e, mfa.ErrDenied) {
		t.Fatalf("replay: %v", e)
	}
	grant = random()
	u, e = admin.Grant(ctx, subject, grant, "fixture recovery", true)
	if e != nil {
		t.Fatal(e)
	}
	c = ceremony(u.Epoch)
	if e = store.Begin(ctx, c, grant); e != nil {
		t.Fatal(e)
	}
	verified, e := store.Finish(ctx, c.IDHash, c.CookieHash, c.CSRFHash, verify)
	if e != nil {
		t.Fatal(e)
	}
	if verified.Binding.Epoch != u.Epoch+1 {
		t.Fatal("registration did not advance epoch")
	}
	if e = store.CheckBinding(ctx, subject, verified.Binding); e != nil {
		t.Fatal(e)
	}
	if _, e = admin.Grant(ctx, subject, random(), "fixture recovery revocation", true); e != nil {
		t.Fatal(e)
	}
	if e = store.CheckBinding(ctx, subject, verified.Binding); !errors.Is(e, mfa.ErrDenied) {
		t.Fatalf("recovery retained old session binding: %v", e)
	}
}

func TestPostgresRejectsCrossSchemaFunctionMisgrants(t *testing.T) {
	if os.Getenv("AUDITPROOF_MFA_DISPOSABLE_FIXTURE_APPROVED") != "yes" {
		t.Skip("separately approved disposable fixture required")
	}
	dsn := os.Getenv("AUDITPROOF_MFA_TEST_MIGRATION_URL")
	if dsn == "" {
		t.Skip("dedicated fixture migration connection required for privilege regression")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	conn, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal("connect fixture migration administrator")
	}
	defer conn.Close(ctx)
	for _, adminMode := range []bool{false, true} {
		for _, mode := range []string{"direct", "inherited", "set_role"} {
			t.Run(fmt.Sprintf("admin=%v/%s", adminMode, mode), func(t *testing.T) {
				b := make([]byte, 16)
				if _, e := rand.Read(b); e != nil {
					t.Fatal(e)
				}
				suffix := hex.EncodeToString(b)
				login, group, password := "mfa_login_"+suffix, "mfa_grant_"+suffix, "fixture_"+suffix
				ident := func(s string) string { return pgx.Identifier{s}.Sanitize() }
				exec := func(sql string) {
					if _, e := conn.Exec(ctx, sql); e != nil {
						t.Fatal("fixture role setup failed")
					}
				}
				exec("CREATE ROLE " + ident(login) + " LOGIN PASSWORD '" + password + "'")
				defer func() {
					_, _ = conn.Exec(ctx, "DROP OWNED BY "+ident(login))
					_, _ = conn.Exec(ctx, "DROP ROLE "+ident(login))
				}()
				base := "auditproof_app"
				if adminMode {
					base = "auditproof_mfa_admin"
				}
				exec("GRANT " + base + " TO " + ident(login))
				loginDSN := dsn + " user='" + login + "' password='" + password + "'"
				if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
					parsed, e := url.Parse(dsn)
					if e != nil {
						t.Fatal("invalid fixture URL")
					}
					parsed.User = url.UserPassword(login, password)
					query := parsed.Query()
					query.Del("user")
					query.Del("password")
					parsed.RawQuery = query.Encode()
					loginDSN = parsed.String()
				}
				construct := func() error {
					if adminMode {
						s, e := NewAdmin(ctx, loginDSN)
						if s != nil {
							s.Close()
						}
						return e
					}
					s, e := New(ctx, loginDSN)
					if s != nil {
						s.Close()
					}
					return e
				}
				if e := construct(); e != nil {
					t.Fatal("restricted baseline unexpectedly denied")
				}
				target := login
				if mode != "direct" {
					exec("CREATE ROLE " + ident(group) + " NOLOGIN")
					defer func() {
						_, _ = conn.Exec(ctx, "DROP OWNED BY "+ident(group))
						_, _ = conn.Exec(ctx, "DROP ROLE "+ident(group))
					}()
					option := "WITH INHERIT TRUE, SET FALSE"
					if mode == "set_role" {
						option = "WITH INHERIT FALSE, SET TRUE"
					}
					exec("GRANT " + ident(group) + " TO " + ident(login) + " " + option)
					target = group
				}
				functions := []string{"claim_publication_v1", "record_publication_v1"}
				if adminMode {
					functions = []string{"append_event_v1"}
				}
				for _, function := range functions {
					var signature string
					if e := conn.QueryRow(ctx, `SELECT p.oid::regprocedure::text FROM pg_catalog.pg_proc p JOIN pg_catalog.pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname='auditproof' AND p.proname=$1`, function).Scan(&signature); e != nil {
						t.Fatal("fixture missing controlled function")
					}
					exec("GRANT EXECUTE ON FUNCTION " + signature + " TO " + ident(target))
					if e := construct(); !errors.Is(e, mfa.ErrUnavailable) {
						t.Fatal("cross-schema capability accepted")
					}
					exec("REVOKE EXECUTE ON FUNCTION " + signature + " FROM " + ident(target))
				}
			})
		}
	}
}

func TestPostgresAdmissionAndExpiryAfterLockWait(t *testing.T) {
	if os.Getenv("AUDITPROOF_MFA_DISPOSABLE_FIXTURE_APPROVED") != "yes" {
		t.Skip("separately approved disposable fixture required")
	}
	migrationDSN := os.Getenv("AUDITPROOF_MFA_TEST_MIGRATION_URL")
	if migrationDSN == "" {
		t.Skip("dedicated migration connection required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, e := New(ctx, os.Getenv("AUDITPROOF_MFA_TEST_RUNTIME_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	admin, e := NewAdmin(ctx, os.Getenv("AUDITPROOF_MFA_TEST_ADMIN_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close()
	conn, e := pgx.Connect(ctx, migrationDSN)
	if e != nil {
		t.Fatal("fixture migration connection failed")
	}
	defer conn.Close(ctx)
	random := func() string {
		b := make([]byte, 32)
		if _, e := rand.Read(b); e != nil {
			t.Fatal(e)
		}
		return hex.EncodeToString(b)
	}
	prepare := func() (mfa.User, string, mfa.Ceremony) {
		subject := mfa.Subject{TenantID: "mfa-fixture", PrincipalID: random(), TokenHash: random()}
		grant := random()
		u, e := admin.Grant(ctx, subject, grant, "fixture lock and admission regression", false)
		if e != nil {
			t.Fatal(e)
		}
		c := mfa.Ceremony{IDHash: random(), Subject: subject, Kind: mfa.Registration, Epoch: u.Epoch, SessionData: json.RawMessage(`{}`), CookieHash: random(), CSRFHash: random()}
		return u, grant, c
	}
	_, _, invalid := prepare()
	for attempt := 0; attempt < 10; attempt++ {
		invalid.IDHash = random()
		if e := store.Begin(ctx, invalid, random()); !errors.Is(e, mfa.ErrDenied) {
			t.Fatalf("invalid grant attempt %d: %v", attempt, e)
		}
	}
	if e := store.Begin(ctx, invalid, random()); !errors.Is(e, mfa.ErrCapacity) {
		t.Fatalf("invalid grants bypassed admission: %v", e)
	}
	user, grant, c := prepare()
	if e := store.Begin(ctx, c, grant); e != nil {
		t.Fatal(e)
	}
	tx, e := conn.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e := tx.Exec(ctx, `SELECT 1 FROM auditproof_auth.principals WHERE tenant=$1 AND principal=$2 FOR UPDATE`, user.Subject.TenantID, user.Subject.PrincipalID); e != nil {
		t.Fatal(e)
	}
	observer, e := pgx.Connect(ctx, migrationDSN)
	if e != nil {
		t.Fatal("fixture lock observation connection failed")
	}
	defer observer.Close(ctx)
	result := make(chan error, 1)
	go func() { _, e := store.LoadCeremony(ctx, c.IDHash); result <- e }()
	// Observe the actual SQL waiting on this transaction before assigning its
	// expiry. A goroutine-start signal cannot establish when SQL entered.
	blockedCtx, blockedCancel := context.WithTimeout(ctx, 3*time.Second)
	defer blockedCancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var blocked bool
		e := observer.QueryRow(blockedCtx, `SELECT EXISTS (
 SELECT 1 FROM pg_catalog.pg_stat_activity a
 JOIN pg_catalog.pg_locks l ON l.pid=a.pid
 WHERE a.wait_event_type='Lock' AND NOT l.granted
 AND $1::integer=ANY(pg_catalog.pg_blocking_pids(a.pid))
 AND a.query LIKE '%auditproof_auth.runtime%'
)`, conn.PgConn().PID()).Scan(&blocked)
		if e != nil {
			t.Fatal("failed to observe runtime SQL blocked on fixture transaction")
		}
		if blocked {
			break
		}
		select {
		case e := <-result:
			t.Fatalf("runtime request completed before observed lock wait: %v", e)
		case <-blockedCtx.Done():
			t.Fatal("runtime SQL was not observed waiting on fixture transaction")
		case <-ticker.C:
		}
	}
	var expiresAt time.Time
	if e := tx.QueryRow(ctx, `UPDATE auditproof_auth.challenges
 SET expires_at=clock_timestamp()+interval '200 milliseconds'
 WHERE hash=$1 RETURNING expires_at`, c.IDHash).Scan(&expiresAt); e != nil {
		t.Fatal(e)
	}
	// Use the database clock as the expiry oracle before releasing the lock.
	for {
		var expired bool
		if e := observer.QueryRow(ctx, `SELECT clock_timestamp()>$1::timestamptz`, expiresAt).Scan(&expired); e != nil {
			t.Fatal(e)
		}
		if expired {
			break
		}
		select {
		case e := <-result:
			t.Fatalf("runtime request completed while fixture lock held: %v", e)
		case <-ctx.Done():
			t.Fatal("fixture expiry wait timed out")
		case <-ticker.C:
		}
	}
	if e := tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	if e := <-result; !errors.Is(e, mfa.ErrDenied) {
		t.Fatalf("ceremony expired during principal lock wait accepted: %v", e)
	}
}
