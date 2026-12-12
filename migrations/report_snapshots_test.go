package migrations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestReportSnapshotMigrationPostgres(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("requires explicitly approved disposable PostgreSQL fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	control, e := pgx.Connect(ctx, base)
	if e != nil {
		t.Fatal("approved migration fixture unavailable")
	}
	defer control.Close(context.Background())
	for _, collision := range []string{"", "action", "id"} {
		t.Run("collision_"+collision, func(t *testing.T) {
			random := make([]byte, 10)
			if _, e := rand.Read(random); e != nil {
				t.Fatal(e)
			}
			name := "ap_snapshot_migration_" + hex.EncodeToString(random)
			if _, e := control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); e != nil {
				t.Fatal(e)
			}
			defer func() {
				if _, e := control.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); e != nil {
					t.Error(e)
				}
			}()
			u, e := url.Parse(base)
			if e != nil {
				t.Fatal("invalid fixture URL")
			}
			u.Path = "/" + name
			admin, e := pgx.Connect(ctx, u.String())
			if e != nil {
				t.Fatal("isolated migration DB unavailable")
			}
			defer admin.Close(context.Background())
			for _, m := range knownMigrations()[:7] {
				body, e := migrationBody(m)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = admin.Exec(ctx, body); e != nil {
					t.Fatal(e)
				}
				if m.version == 1 {
					if _, e = admin.Exec(ctx, `CREATE TABLE auditproof.schema_migrations(version integer PRIMARY KEY,checksum text NOT NULL); ALTER TABLE auditproof.schema_migrations OWNER TO auditproof_owner; GRANT SELECT ON auditproof.schema_migrations TO auditproof_app,auditproof_reader`); e != nil {
						t.Fatal(e)
					}
				}
				if _, e = admin.Exec(ctx, `INSERT INTO auditproof.schema_migrations VALUES($1,$2)`, m.version, checksum(m.source)); e != nil {
					t.Fatal(e)
				}
			}
			action, id := "ordinary", "ordinary"
			if collision == "action" {
				action = "report.snapshot.issued"
			}
			if collision == "id" {
				id = "report-version:previously-generic"
			}
			const data = `{"old":"unchanged source bytes"}`
			if _, e = admin.Exec(ctx, `INSERT INTO auditproof.events VALUES('upgrade',1,$1,'actor',$2,'resource','2026-01-01T00:00:00Z',$3,'v2:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA')`, id, action, data); e != nil {
				t.Fatal(e)
			}
			e = Apply(ctx, admin)
			var count int
			var present bool
			if collision != "" {
				if e == nil || !strings.Contains(e.Error(), "report snapshot namespace") {
					t.Fatal("report collision was adopted", e)
				}
			} else if e != nil {
				t.Fatal(e)
			}
			if e = admin.QueryRow(ctx, `SELECT count(*),to_regclass('auditproof.report_snapshots') IS NOT NULL FROM auditproof.schema_migrations`).Scan(&count, &present); e != nil {
				t.Fatal(e)
			}
			if collision != "" {
				if count != 7 || present {
					t.Fatal("failed migration did not rollback", count, present)
				}
			} else {
				if count != LatestVersion || !present {
					t.Fatal("registered7→8 upgrade failed", count, present)
				}
				if e = Apply(ctx, admin); e != nil {
					t.Fatal("repeat migration", e)
				}
			}
			var got string
			if e = admin.QueryRow(ctx, `SELECT data FROM auditproof.events WHERE tenant_id='upgrade'`).Scan(&got); e != nil || got != data {
				t.Fatal("migration changed accepted bytes", e)
			}
		})
	}
}
