package migrations

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"strings"
	"testing"
)

func TestMigrationRegistryRejectsDriftAndGaps(t *testing.T) {
	base := []appliedMigration{{1, checksum(SQL)}, {2, checksum(publicationSQL)}, {3, checksum(financeSQL)}, {4, checksum(publicationWorkerSQL)}, {5, checksum(importStagingSQL)}, {6, checksum(financeApprovalSQL)}, {7, checksum(reportSchedulesSQL)}, {8, checksum(reportSnapshotsSQL)}}
	if err := validateApplied(base); err != nil {
		t.Fatalf("known registry rejected: %v", err)
	}
	for name, records := range map[string][]appliedMigration{
		"checksum":  {{1, strings.Repeat("0", 64)}},
		"gap":       {{2, checksum(publicationSQL)}},
		"duplicate": {base[0], base[0]},
		"newer":     {base[0], base[1], base[2], base[3], base[4], base[5], {7, strings.Repeat("0", 64)}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateApplied(records); err == nil {
				t.Fatal("invalid registry accepted")
			}
		})
	}
}

func TestLegacyWrapperRemovalIsNarrow(t *testing.T) {
	body, err := migrationBody(migration{1, SQL})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "BEGIN\n") || strings.HasSuffix(body, "COMMIT;\n") {
		t.Fatal("function BEGIN should survive; outer COMMIT should be removed")
	}
	for _, modified := range []string{strings.Replace(SQL, "BEGIN;\n", "BEGIN TRANSACTION;\n", 1), strings.TrimSuffix(SQL, "\n"), SQL + "-- drift\n"} {
		if _, err := migrationBody(migration{1, modified}); err == nil {
			t.Fatal("unexpected legacy wrapper accepted")
		}
	}
	other := "BEGIN; arbitrary future migration body; COMMIT;"
	if body, err := migrationBody(migration{2, other}); err != nil || body != other {
		t.Fatal("nonlegacy migration was rewritten")
	}
}

func TestApplyRejectsMissingConnection(t *testing.T) {
	if err := Apply(context.Background(), nil); err == nil {
		t.Fatal("missing admin connection accepted")
	}
}

// The registry and legacy byte commitments survive a populated schema-4 upgrade.
func TestImportMigrationFreshAndUpgradePostgres(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("migration PostgreSQL verification requires explicit disposable AUDITPROOF_TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	control, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close(context.Background())
	for _, upgrade := range []bool{false, true} {
		t.Run(fmt.Sprint("upgrade=", upgrade), func(t *testing.T) {
			random := make([]byte, 10)
			if _, err := rand.Read(random); err != nil {
				t.Fatal(err)
			}
			name := "ap_import_migration_" + hex.EncodeToString(random)
			if _, err := control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := control.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
					t.Error(err)
				}
			}()
			u, err := url.Parse(base)
			if err != nil {
				t.Fatal(err)
			}
			u.Path = "/" + name
			admin, err := pgx.Connect(ctx, u.String())
			if err != nil {
				t.Fatal(err)
			}
			defer admin.Close(context.Background())
			if upgrade {
				for _, m := range knownMigrations()[:4] {
					body, err := migrationBody(m)
					if err != nil {
						t.Fatal(err)
					}
					if _, err = admin.Exec(ctx, body); err != nil {
						t.Fatal(err)
					}
					if m.version == 1 {
						if _, err = admin.Exec(ctx, `CREATE TABLE auditproof.schema_migrations(version integer PRIMARY KEY,checksum text NOT NULL); ALTER TABLE auditproof.schema_migrations OWNER TO auditproof_owner; GRANT SELECT ON auditproof.schema_migrations TO auditproof_app,auditproof_reader`); err != nil {
							t.Fatal(err)
						}
					}
					if _, err = admin.Exec(ctx, `INSERT INTO auditproof.schema_migrations VALUES($1,$2)`, m.version, checksum(m.source)); err != nil {
						t.Fatal(err)
					}
				}

				// Opaque committed bytes must not be rewritten by a later staging migration.
				if _, err = admin.Exec(ctx, `INSERT INTO auditproof.events VALUES('upgrade',1,'old','actor','action','resource','2026-01-01T00:00:00Z','{"old":"bytes"}','v2:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA')`); err != nil {
					t.Fatal(err)
				}
			}
			if err = Apply(ctx, admin); err != nil {
				t.Fatal(err)
			}
			if err = Apply(ctx, admin); err != nil {
				t.Fatal(err)
			}
			var count int
			if err = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.schema_migrations`).Scan(&count); err != nil || count != LatestVersion {
				t.Fatalf("registry: %d %v", count, err)
			}
			for _, m := range knownMigrations() {
				var got string
				if err = admin.QueryRow(ctx, `SELECT checksum FROM auditproof.schema_migrations WHERE version=$1`, m.version).Scan(&got); err != nil || got != checksum(m.source) {
					t.Fatalf("migration %d changed: %v", m.version, err)
				}
			}
			if upgrade {
				var data, hash string
				if err = admin.QueryRow(ctx, `SELECT data,hash_chain FROM auditproof.events WHERE tenant_id='upgrade'`).Scan(&data, &hash); err != nil || data != `{"old":"bytes"}` || hash != "v2:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" {
					t.Fatalf("old committed bytes changed: %v", err)
				}
			}
			var publicExec, readerExec, publisherExec bool
			if err = admin.QueryRow(ctx, `SELECT has_function_privilege('auditproof_reader','auditproof.stage_import_v1(text,text,text,text,text,bytea,uuid,bytea)','EXECUTE'),has_function_privilege('auditproof_reader','auditproof.finish_import_v1(text,text,uuid,text,uuid,text)','EXECUTE'),has_function_privilege('auditproof_publisher','auditproof.finish_import_v1(text,text,uuid,text,uuid,text)','EXECUTE')`).Scan(&publicExec, &readerExec, &publisherExec); err != nil || publicExec || readerExec || publisherExec {
				t.Fatalf("unexpected import function grants: %t %t %t %v", publicExec, readerExec, publisherExec, err)
			}
		})
	}
}

func TestApprovalMigrationSchema5AndCollisionPostgres(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("requires approved disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	control, e := pgx.Connect(ctx, base)
	if e != nil {
		t.Fatal("connect approved fixture")
	}
	defer control.Close(context.Background())
	for _, collision := range []bool{false, true} {
		t.Run(fmt.Sprint("collision=", collision), func(t *testing.T) {
			random := make([]byte, 10)
			if _, e := rand.Read(random); e != nil {
				t.Fatal(e)
			}
			name := "ap_approval_migration_" + hex.EncodeToString(random)
			if _, e := control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); e != nil {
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
				t.Fatal("open isolated migration database")
			}
			defer admin.Close(context.Background())
			for _, m := range knownMigrations()[:5] {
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
			action := "ordinary"
			if collision {
				action = "finance.approval.accepted"
			}
			if _, e = admin.Exec(ctx, `INSERT INTO auditproof.events VALUES('upgrade',1,'ordinary','actor',$1,'resource','2026-01-01T00:00:00Z','{"old":"bytes"}','v2:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA')`, action); e != nil {
				t.Fatal(e)
			}
			e = Apply(ctx, admin)
			if collision {
				if e == nil || !strings.Contains(e.Error(), "reserved approval namespace") {
					t.Fatal("collision silently adopted", e)
				}
				var count int
				var tablePresent bool
				if e = admin.QueryRow(ctx, `SELECT count(*),to_regclass('auditproof.finance_approvals') IS NOT NULL FROM auditproof.schema_migrations`).Scan(&count, &tablePresent); e != nil || count != 5 || tablePresent {
					t.Fatal("failed migration changed schema", e, count, tablePresent)
				}
			} else {
				if e != nil {
					t.Fatal(e)
				}
				var count int
				if e = admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.schema_migrations`).Scan(&count); e != nil || count != LatestVersion {
					t.Fatal(e, count)
				}
				var reader, publisher, app bool
				if e = admin.QueryRow(ctx, `SELECT has_function_privilege('auditproof_reader','auditproof.accept_approval_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,text,bytea,bytea)','EXECUTE'),has_function_privilege('auditproof_publisher','auditproof.accept_approval_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,text,bytea,bytea)','EXECUTE'),has_function_privilege('auditproof_app','auditproof.accept_approval_v1(text,bigint,text,text,text,text,timestamptz,text,text,text,text,bytea,bytea)','EXECUTE')`).Scan(&reader, &publisher, &app); e != nil || reader || publisher || !app {
					t.Fatal("approval capability grants", e, reader, publisher, app)
				}
			}
			var data, gotAction string
			if e = admin.QueryRow(ctx, `SELECT data,action FROM auditproof.events WHERE tenant_id='upgrade'`).Scan(&data, &gotAction); e != nil || data != `{"old":"bytes"}` || gotAction != action {
				t.Fatal("migration changed existing event", e)
			}
		})
	}
}
