package ledger

import (
	"context"
	"errors"
	"testing"
)

func TestExportPageRejectsInvalidBoundsBeforeDatabase(t *testing.T) {
	store := &Store{}
	for _, tc := range []struct {
		name, tenant   string
		after, through int64
		limit          int
	}{
		{"tenant", "", 0, 1, 1},
		{"negative after", "tenant-a", -1, 1, 1},
		{"reversed range", "tenant-a", 2, 1, 1},
		{"zero limit", "tenant-a", 0, 1, 0},
		{"negative limit", "tenant-a", 0, 1, -1},
		{"oversized page", "tenant-a", 0, 100, MaxExportPageEvents + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := store.ExportPage(context.Background(), tc.tenant, tc.after, tc.through, tc.limit); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("got %v, want ErrInvalidInput", err)
			}
		})
	}
}
