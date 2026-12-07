package ledger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
)

func TestPostgresRoleReachabilityGuards(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("requires an explicitly approved disposable PostgreSQL fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	control, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal("connect disposable fixture")
	}
	random := make([]byte, 10)
	if _, err = rand.Read(random); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(random)
	db := "ap_guard_" + suffix
	roles := []string{"ap_guard_app_" + suffix, "ap_guard_reader_" + suffix, "ap_guard_pub_" + suffix, "ap_guard_cap_" + suffix, "ap_guard_bridge_" + suffix}
	ident := func(s string) string { return pgx.Identifier{s}.Sanitize() }
	var admin *pgx.Conn
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		if admin != nil {
			_ = admin.Close(cleanup)
		}
		if _, err := control.Exec(cleanup, "DROP DATABASE IF EXISTS "+ident(db)+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		for _, role := range roles {
			if _, err := control.Exec(cleanup, "DROP ROLE IF EXISTS "+ident(role)); err != nil {
				t.Error(err)
			}
		}
		_ = control.Close(cleanup)
	})
	exec := func(t *testing.T, sql string) {
		t.Helper()
		if _, err := control.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, "CREATE DATABASE "+ident(db))
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal("parse disposable fixture configuration")
	}
	u.Path = "/" + db
	admin, err = pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal("connect isolated guard database")
	}
	if err = migrations.Apply(ctx, admin); err != nil {
		t.Fatal(err)
	}
	for i, role := range roles {
		if i < 3 {
			exec(t, "CREATE ROLE "+ident(role)+" LOGIN PASSWORD '"+suffix+"'")
			exec(t, "GRANT "+[]string{"auditproof_app", "auditproof_reader", "auditproof_publisher"}[i]+" TO "+ident(role))
		} else {
			exec(t, "CREATE ROLE "+ident(role)+" NOLOGIN")
		}
	}
	dsn := func(i int) string {
		v := *u
		v.User = url.UserPassword(roles[i], suffix)
		return v.String()
	}
	assertAccepted := func(t *testing.T) {
		t.Helper()
		app, err := New(ctx, dsn(0))
		if err != nil {
			t.Fatalf("restricted app refused: %v", err)
		}
		app.Close()
		reader, err := NewReader(ctx, dsn(1))
		if err != nil {
			t.Fatalf("restricted reader refused: %v", err)
		}
		reader.Close()
		publisher, err := NewPublisher(ctx, dsn(2))
		if err != nil {
			t.Fatalf("restricted publisher refused: %v", err)
		}
		publisher.Close()
	}
	assertRefused := func(t *testing.T) {
		t.Helper()
		for i := 0; i < 2; i++ {
			s, err := New(ctx, dsn(i))
			if err == nil {
				s.Close()
				t.Errorf("runtime accepted unsafe role %d", i)
			}
		}
		if s, err := NewReader(ctx, dsn(1)); err == nil {
			s.Close()
			t.Error("signer accepted unsafe reader")
		}
	}
	assertAccepted(t)
	for _, flag := range []string{"SUPERUSER", "CREATEROLE", "CREATEDB", "REPLICATION", "BYPASSRLS"} {
		t.Run("current_"+flag, func(t *testing.T) {
			for _, role := range roles[:2] {
				exec(t, "ALTER ROLE "+ident(role)+" "+flag)
			}
			assertRefused(t)
			for _, role := range roles[:2] {
				exec(t, "ALTER ROLE "+ident(role)+" NO"+flag)
			}
		})
	}
	for _, transitive := range []bool{false, true} {
		for _, capability := range []string{"SUPERUSER", "CREATEROLE", "CREATEDB", "REPLICATION", "BYPASSRLS", "table_update", "column_update"} {
			name := capability + "_direct"
			if transitive {
				name = capability + "_transitive"
			}
			t.Run(name, func(t *testing.T) {
				if capability != "table_update" && capability != "column_update" {
					exec(t, "ALTER ROLE "+ident(roles[3])+" "+capability)
				} else {
					privilege := "UPDATE"
					if capability == "column_update" {
						privilege = "UPDATE (data)"
					}
					if _, err := admin.Exec(ctx, "GRANT "+privilege+" ON auditproof.events TO "+ident(roles[3])); err != nil {
						t.Fatal(err)
					}
				}
				target := roles[3]
				if transitive {
					exec(t, "GRANT "+ident(roles[3])+" TO "+ident(roles[4])+" WITH INHERIT FALSE, SET TRUE")
					target = roles[4]
				}
				for _, role := range roles[:2] {
					exec(t, "GRANT "+ident(target)+" TO "+ident(role)+" WITH INHERIT FALSE, SET TRUE")
				}
				assertRefused(t)
				for _, role := range roles[:2] {
					exec(t, "REVOKE "+ident(target)+" FROM "+ident(role))
				}
				if transitive {
					exec(t, "REVOKE "+ident(roles[3])+" FROM "+ident(roles[4]))
				}
				exec(t, "ALTER ROLE "+ident(roles[3])+" NOSUPERUSER NOCREATEROLE NOCREATEDB NOREPLICATION NOBYPASSRLS")
				if _, err := admin.Exec(ctx, "REVOKE ALL PRIVILEGES ON auditproof.events FROM "+ident(roles[3])+"; REVOKE UPDATE (data) ON auditproof.events FROM "+ident(roles[3])); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
	t.Run("inherited_administrative_capability", func(t *testing.T) {
		exec(t, "ALTER ROLE "+ident(roles[3])+" CREATEROLE")
		for _, role := range roles[:2] {
			exec(t, "GRANT "+ident(roles[3])+" TO "+ident(role)+" WITH INHERIT TRUE, SET FALSE")
		}
		assertRefused(t)
		for _, role := range roles[:2] {
			exec(t, "REVOKE "+ident(roles[3])+" FROM "+ident(role))
		}
		exec(t, "ALTER ROLE "+ident(roles[3])+" NOCREATEROLE")
	})
	t.Run("set_only_signer_write_function", func(t *testing.T) {
		if _, err := admin.Exec(ctx, "GRANT USAGE ON SCHEMA auditproof TO "+ident(roles[3])+"; GRANT EXECUTE ON FUNCTION auditproof.append_event_v1(text,bigint,text,text,text,text,timestamptz,text,text,text) TO "+ident(roles[3])); err != nil {
			t.Fatal(err)
		}
		exec(t, "GRANT "+ident(roles[3])+" TO "+ident(roles[1])+" WITH INHERIT FALSE, SET TRUE")
		if s, err := NewReader(ctx, dsn(1)); err == nil {
			s.Close()
			t.Error("signer accepted SET-only accepted-write function capability")
		}
		exec(t, "REVOKE "+ident(roles[3])+" FROM "+ident(roles[1]))
	})
	assertAccepted(t)
}
