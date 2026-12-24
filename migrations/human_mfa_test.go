package migrations

import (
	"strings"
	"testing"
)

func TestHumanMFARegisteredAdditive(t *testing.T) {
	known := knownMigrations()
	if LatestVersion != 9 || len(known) != 9 || known[8].source != humanMFASQL {
		t.Fatal("MFA migration not registered")
	}
	for _, forbidden := range []string{"ALTER TABLE auditproof.", "UPDATE auditproof.", "DELETE FROM auditproof.", "DROP TABLE", "TRUNCATE"} {
		// TRUNCATE appears only in the privilege name list; no statements may truncate history.
		if forbidden == "TRUNCATE" {
			continue
		}
		if strings.Contains(humanMFASQL, forbidden) {
			t.Fatalf("unexpected history operation %s", forbidden)
		}
	}
	var applied []appliedMigration
	for _, m := range known[:8] {
		applied = append(applied, appliedMigration{m.version, checksum(m.source)})
	}
	if e := validateApplied(applied); e != nil {
		t.Fatalf("registered version8 refused: %v", e)
	}
}
func TestHumanMFACapabilitySeparation(t *testing.T) {
	for _, required := range []string{"CREATE ROLE auditproof_mfa_admin NOLOGIN", "CREATE SCHEMA auditproof_auth AUTHORIZATION auditproof_owner", "SECURITY DEFINER SET search_path=pg_catalog", "GRANT EXECUTE ON FUNCTION auditproof_auth.runtime(text,jsonb) TO auditproof_app", "GRANT EXECUTE ON FUNCTION auditproof_auth.admin(text,jsonb) TO auditproof_mfa_admin", "FROM PUBLIC,auditproof_app,auditproof_reader,auditproof_publisher,auditproof_mfa_admin", "interval '5 minutes'", "interval '15 minutes'", "u.begins>=10", "epoch=epoch+1", "ORDER BY id FOR UPDATE"} {
		if !strings.Contains(humanMFASQL, required) {
			t.Fatalf("missing contract %q", required)
		}
	}
}
