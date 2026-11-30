package auditproof

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
)

// AdvisoryLockKey derives a positive 63-bit PostgreSQL advisory lock key from
// scope and tenantID for use with SELECT pg_advisory_xact_lock($1). The tuple
// uses length prefixes; keys differ from the original colon-delimited encoding.
// Deploy all writers together when changing this lock-key format.
func AdvisoryLockKey(scope, tenantID string) int64 {
	var tuple bytes.Buffer
	writeLengthPrefixedString(&tuple, scope)
	writeLengthPrefixedString(&tuple, tenantID)
	sum := sha256.Sum256(tuple.Bytes())
	return int64(binary.BigEndian.Uint64(sum[:8]) & 0x7fffffffffffffff)
}

// PostgresAppendOnlyTriggerSQL returns idempotent PostgreSQL DDL creating a
// BEFORE UPDATE OR DELETE trigger that rejects any mutation on tableName.
func PostgresAppendOnlyTriggerSQL(tableName, funcName string) string {
	qTable := quotePGQualifiedIdent(tableName)
	qFunc := quotePGQualifiedIdent(funcName)
	qTrig := quotePGIdent("trg_" + tableName + "_append_only")

	qTruncate := quotePGIdent("trg_" + tableName + "_append_only_truncate")
	return fmt.Sprintf(`CREATE OR REPLACE FUNCTION %s() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'append-only table %% forbids %% operations', TG_TABLE_NAME, TG_OP;
END;
$$ LANGUAGE plpgsql SET search_path = pg_catalog;

DROP TRIGGER IF EXISTS %s ON %s;
CREATE TRIGGER %s
    BEFORE UPDATE OR DELETE ON %s
    FOR EACH ROW EXECUTE FUNCTION %s();
DROP TRIGGER IF EXISTS %s ON %s;
CREATE TRIGGER %s
    BEFORE TRUNCATE ON %s
    FOR EACH STATEMENT EXECUTE FUNCTION %s();`,
		qFunc, qTrig, qTable, qTrig, qTable, qFunc,
		qTruncate, qTable, qTruncate, qTable, qFunc)
}

// PostgresSettledFreezeTriggerSQL returns idempotent PostgreSQL DDL creating a
// BEFORE UPDATE OR DELETE trigger that rejects mutations once OLD.<settledColumn>
// is TRUE.
func PostgresSettledFreezeTriggerSQL(tableName, settledColumn, funcName string) string {
	qTable := quotePGQualifiedIdent(tableName)
	qCol := quotePGIdent(settledColumn)
	qFunc := quotePGQualifiedIdent(funcName)
	qTrig := quotePGIdent("trg_" + tableName + "_settled_freeze")

	body := fmt.Sprintf(`BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.%s IS TRUE THEN
            RAISE EXCEPTION 'settled record in %% cannot be deleted', TG_TABLE_NAME;
        END IF;
        RETURN OLD;
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF OLD.%s IS TRUE THEN
            RAISE EXCEPTION 'settled record in %% is immutable', TG_TABLE_NAME;
        END IF;
        RETURN NEW;
    END IF;
    RETURN NULL;
END;`, qCol, qCol)
	// Quote the whole body as a SQL string rather than using a fixed dollar
	// delimiter: even a quoted column identifier can contain that delimiter.
	return fmt.Sprintf(`CREATE OR REPLACE FUNCTION %s() RETURNS trigger AS %s LANGUAGE plpgsql SET search_path = pg_catalog;

DROP TRIGGER IF EXISTS %s ON %s;
CREATE TRIGGER %s
    BEFORE UPDATE OR DELETE ON %s
    FOR EACH ROW EXECUTE FUNCTION %s();`,
		qFunc, quotePGLiteral(body), qTrig, qTable, qTrig, qTable, qFunc)
}

func quotePGIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

// Qualified names are supplied as unquoted schema.name components. A literal
// dot inside one identifier is intentionally unsupported by this convenience API.
func quotePGQualifiedIdent(ident string) string {
	parts := strings.Split(ident, ".")
	for i := range parts {
		parts[i] = quotePGIdent(parts[i])
	}
	return strings.Join(parts, ".")
}

func quotePGLiteral(value string) string {
	// E literals make escaping independent of standard_conforming_strings.
	value = strings.ReplaceAll(value, `\`, `\\`)
	return "E'" + strings.ReplaceAll(value, "'", "''") + "'"
}
