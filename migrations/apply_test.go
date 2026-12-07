package migrations

import (
	"context"
	"strings"
	"testing"
)

func TestMigrationRegistryRejectsDriftAndGaps(t *testing.T) {
	base := []appliedMigration{{1, checksum(SQL)}, {2, checksum(publicationSQL)}, {3, checksum(financeSQL)}, {4, checksum(publicationWorkerSQL)}}
	if err := validateApplied(base); err != nil {
		t.Fatalf("known registry rejected: %v", err)
	}
	for name, records := range map[string][]appliedMigration{
		"checksum":  {{1, strings.Repeat("0", 64)}},
		"gap":       {{2, checksum(publicationSQL)}},
		"duplicate": {base[0], base[0]},
		"newer":     {base[0], base[1], base[2], base[3], {5, strings.Repeat("0", 64)}},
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
