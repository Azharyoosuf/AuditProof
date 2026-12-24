package migrations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestHumanMFASharedRoleAcrossFreshDatabasesPostgres(t *testing.T) {
	if os.Getenv("AUDITPROOF_MFA_DISPOSABLE_FIXTURE_APPROVED") != "yes" {
		t.Skip("approved disposable cluster required")
	}
	base := os.Getenv("AUDITPROOF_MFA_TEST_MIGRATION_URL")
	if base == "" {
		t.Skip("fixture migration administrator required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	control, e := pgx.Connect(ctx, base)
	if e != nil {
		t.Fatal("fixture unavailable")
	}
	defer control.Close(ctx)
	for i := 0; i < 2; i++ {
		b := make([]byte, 10)
		if _, e := rand.Read(b); e != nil {
			t.Fatal(e)
		}
		name := "mfa_shared_role_" + hex.EncodeToString(b)
		if _, e := control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); e != nil {
			t.Fatal(e)
		}
		defer func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, e := control.Exec(cleanup, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
				t.Error(e)
			}
		}()
		u, e := url.Parse(base)
		if e != nil || u.Host == "" {
			t.Fatal("fixture migration URL must be postgres URI")
		}
		u.Path = "/" + name
		conn, e := pgx.Connect(ctx, u.String())
		if e != nil {
			t.Fatal("fresh fixture DB unavailable")
		}
		e = Apply(ctx, conn)
		if e != nil {
			conn.Close(ctx)
			t.Fatalf("fresh database %d sharing safe roles: %v", i, e)
		}
		if e = Apply(ctx, conn); e != nil {
			conn.Close(ctx)
			t.Fatal(e)
		}
		var version int
		if e = conn.QueryRow(ctx, "SELECT max(version) FROM auditproof.schema_migrations").Scan(&version); e != nil || version != 9 {
			conn.Close(ctx)
			t.Fatalf("registry=%d error=%v", version, e)
		}
		conn.Close(ctx)
	}
	for _, unsafe := range []string{"ALTER ROLE auditproof_mfa_admin LOGIN", "GRANT auditproof_owner TO auditproof_mfa_admin", "GRANT auditproof_mfa_admin TO auditproof_app"} {
		tx, e := control.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(ctx, unsafe); e != nil {
			tx.Rollback(ctx)
			t.Fatal("unsafe-role regression setup failed")
		}
		e = checkRoleSafety(ctx, tx)
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
		if e == nil {
			t.Fatalf("unsafe existing role accepted: %s", unsafe)
		}
	}
}
