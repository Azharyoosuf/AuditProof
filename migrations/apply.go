package migrations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// LatestVersion is the newest schema version understood by this binary.
const LatestVersion = 9

// This lock is separate from the length-prefixed, SHA-derived tenant locks.
const migrationLockKey int64 = 0x415550524f4f4602

type migration struct {
	version int
	source  string
}

type appliedMigration struct {
	version  int
	checksum string
}

func knownMigrations() []migration {
	return []migration{{1, SQL}, {2, publicationSQL}, {3, financeSQL}, {4, publicationWorkerSQL}, {5, importStagingSQL}, {6, financeApprovalSQL}, {7, reportSchedulesSQL}, {8, reportSnapshotsSQL}, {9, humanMFASQL}}
}

func checksum(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}

// migrationBody removes only the exact known outer wrapper in legacy 001. It
// does not attempt to parse arbitrary SQL or strip transaction-like function text.
func migrationBody(m migration) (string, error) {
	if m.version != 1 {
		return m.source, nil
	}
	const prefix = "-- Apply with a migration administrator, never the web application's credentials.\n-- These group roles do not contain passwords. Provision separate LOGIN roles and\n-- grant auditproof_app or auditproof_reader to them outside this migration.\nBEGIN;\n"
	const suffix = "COMMIT;\n"
	if !strings.HasPrefix(m.source, prefix) || !strings.HasSuffix(m.source, suffix) {
		return "", errors.New("migration 001 has an unexpected transaction wrapper")
	}
	return strings.TrimSuffix(strings.TrimPrefix(m.source, prefix), suffix), nil
}

func validateApplied(applied []appliedMigration) error {
	known := knownMigrations()
	for i, item := range applied {
		if i >= len(known) || item.version != known[i].version {
			return fmt.Errorf("unsupported or noncontiguous migration registry at version %d", item.version)
		}
		if item.checksum != checksum(known[i].source) {
			return fmt.Errorf("migration %d checksum mismatch", item.version)
		}
	}
	return nil
}

// Legacy 001 deliberately preserves existing group roles. Refuse unsafe
// pre-existing definitions instead of changing cluster-wide role settings.
func checkRoleSafety(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `SELECT r.rolname FROM pg_catalog.pg_roles r
		WHERE r.rolname IN ('auditproof_owner', 'auditproof_app', 'auditproof_reader', 'auditproof_publisher', 'auditproof_mfa_admin')
		AND (r.rolcanlogin OR r.rolsuper OR r.rolcreaterole OR r.rolcreatedb
			OR r.rolreplication OR r.rolbypassrls
            OR (r.rolname='auditproof_mfa_admin' AND (
             EXISTS(SELECT 1 FROM pg_catalog.pg_auth_members m WHERE m.member=r.oid)
             OR EXISTS(SELECT 1 FROM pg_catalog.pg_roles denied WHERE denied.rolname IN ('auditproof_app','auditproof_reader','auditproof_publisher','auditproof_owner') AND pg_catalog.pg_has_role(denied.oid,r.oid,'MEMBER'))
            ))
			OR (r.rolname IN ('auditproof_app', 'auditproof_reader') AND EXISTS (
				SELECT 1 FROM pg_catalog.pg_roles owner_role
				WHERE owner_role.rolname = 'auditproof_owner'
				AND pg_catalog.pg_has_role(r.oid, owner_role.oid, 'MEMBER')
			)) OR (r.rolname = 'auditproof_publisher' AND EXISTS (
 SELECT 1 FROM pg_catalog.pg_roles denied WHERE denied.rolname IN ('auditproof_owner','auditproof_app','auditproof_reader') AND pg_catalog.pg_has_role(r.oid,denied.oid,'MEMBER')
 )) OR (r.rolname IN ('auditproof_app','auditproof_reader') AND EXISTS (
 SELECT 1 FROM pg_catalog.pg_roles pub WHERE pub.rolname='auditproof_publisher' AND pg_catalog.pg_has_role(r.oid,pub.oid,'MEMBER')
 )) OR (r.rolname = 'auditproof_reader' AND EXISTS (
				SELECT 1 FROM pg_catalog.pg_roles app_role
				WHERE app_role.rolname = 'auditproof_app'
				AND pg_catalog.pg_has_role(r.oid, app_role.oid, 'MEMBER')
			))) ORDER BY r.rolname`)
	if err != nil {
		return fmt.Errorf("inspect existing auditproof group roles: %w", err)
	}
	defer rows.Close()
	var unsafe []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("read existing auditproof group role: %w", err)
		}
		unsafe = append(unsafe, name)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read existing auditproof group roles: %w", err)
	}
	if len(unsafe) != 0 {
		return fmt.Errorf("unsafe existing auditproof group role configuration (%s); review privileges separately; no role settings were changed", strings.Join(unsafe, ", "))
	}
	return nil
}

// Apply atomically applies registered, checksummed migrations using a dedicated
// administrator connection. It refuses legacy adoption and populated 001-to-002
// upgrades; registered later upgrades preserve existing accepted history.
// Unsupported adoption/backfills require separate review and quiesced writers.
// Application/signer connections must never use this function or admin secrets.
func Apply(ctx context.Context, conn *pgx.Conn) error {
	if conn == nil {
		return errors.New("migration administrator connection is required")
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin migrations: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, "SELECT pg_catalog.pg_advisory_xact_lock($1)", migrationLockKey); err != nil {
		return fmt.Errorf("lock migrations: %w", err)
	}
	if err := checkRoleSafety(ctx, tx); err != nil {
		return err
	}
	var schemaExists, registryExists bool
	if err := tx.QueryRow(ctx, `SELECT pg_catalog.to_regnamespace('auditproof') IS NOT NULL,
		pg_catalog.to_regclass('auditproof.schema_migrations') IS NOT NULL`).Scan(&schemaExists, &registryExists); err != nil {
		return fmt.Errorf("inspect migration registry: %w", err)
	}
	if schemaExists && !registryExists {
		return errors.New("unregistered auditproof schema requires a separately reviewed verified migration/adoption path; do not delete history to proceed")
	}
	var applied []appliedMigration
	if registryExists {
		rows, err := tx.Query(ctx, `SELECT version, checksum FROM auditproof.schema_migrations ORDER BY version`)
		if err != nil {
			return fmt.Errorf("read migration registry: %w", err)
		}
		for rows.Next() {
			var item appliedMigration
			if err := rows.Scan(&item.version, &item.checksum); err != nil {
				rows.Close()
				return fmt.Errorf("read migration entry: %w", err)
			}
			applied = append(applied, item)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("read migration registry: %w", err)
		}
		if len(applied) == 0 {
			return errors.New("empty existing migration registry is not a registered bootstrap")
		}
	}
	if err := validateApplied(applied); err != nil {
		return err
	}
	for _, m := range knownMigrations()[len(applied):] {
		if m.version == 2 {
			var populated bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM auditproof.events)").Scan(&populated); err != nil {
				return fmt.Errorf("inspect history before migration 002: %w", err)
			}
			if populated {
				return errors.New("populated history requires a separately reviewed verified migration/backfill path; do not delete history to proceed")
			}
		}
		body, err := migrationBody(m)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, body); err != nil {
			return fmt.Errorf("apply migration %03d: %w", m.version, err)
		}
		if m.version == 1 {
			if _, err := tx.Exec(ctx, `CREATE TABLE auditproof.schema_migrations (
				version integer PRIMARY KEY CHECK (version > 0),
				checksum text NOT NULL CHECK (checksum ~ '^[0-9a-f]{64}$'),
				applied_at timestamptz NOT NULL DEFAULT pg_catalog.clock_timestamp()
			);
			ALTER TABLE auditproof.schema_migrations OWNER TO auditproof_owner;
			REVOKE ALL ON auditproof.schema_migrations FROM PUBLIC, auditproof_app, auditproof_reader;
			GRANT SELECT ON auditproof.schema_migrations TO auditproof_app, auditproof_reader`); err != nil {
				return fmt.Errorf("create migration registry: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, "INSERT INTO auditproof.schema_migrations (version, checksum) VALUES ($1,$2)", m.version, checksum(m.source)); err != nil {
			return fmt.Errorf("register migration %03d: %w", m.version, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	return nil
}
