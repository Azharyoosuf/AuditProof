package ledger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
)

func sampleInput(id string) Input {
	return Input{ID: id, Actor: "user:123", Action: "document.approved", Resource: "document:456", Data: json.RawMessage(`{"z":2,"a":{"b":1}}`)}
}

func TestValidateInput(t *testing.T) {
	in, err := ValidateInput("tenant-a", sampleInput("event-1"))
	if err != nil || string(in.Data) != `{"a":{"b":1},"z":2}` {
		t.Fatalf("canonical data = %s, error = %v", in.Data, err)
	}
	for name, data := range map[string]string{
		"duplicate": `{"a":1,"a":2}`, "nested_duplicate": `{"a":[{"b":1,"b":2}]}`,
		"trailing": `{} {}`, "array": `[]`, "null": `null`, "bad_json": `{"x":`,
		"too_deep": `{"a":` + strings.Repeat("[", 34) + `0` + strings.Repeat("]", 34) + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			input := sampleInput("event-1")
			input.Data = json.RawMessage(data)
			if _, err := ValidateInput("tenant-a", input); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("invalid input accepted: %s, %v", data, err)
			}
		})
	}
	in = sampleInput("event-1")
	in.Data = json.RawMessage(`{"x":"` + strings.Repeat("a", MaxDataBytes) + `"}`)
	if _, err := ValidateInput("tenant-a", in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("oversized data accepted: %v", err)
	}
	for _, tenant := range []string{"", " ", "tenant\nother", strings.Repeat("a", 129), "\xff"} {
		if err := ValidateTenant(tenant); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid tenant %q accepted: %v", tenant, err)
		}
	}
}

func TestVerifyEventsBindsEveryField(t *testing.T) {
	base := Event{TenantID: "tenant-a", Sequence: 1, ID: "event-1", Actor: "actor", Action: "action", Resource: "resource", OccurredAt: time.Date(2026, 11, 30, 12, 0, 0, 123456000, time.UTC), Data: json.RawMessage(`{"x":1}`)}
	base.HashChain = auditproof.ComputeHashV2(Domain(base.TenantID), auditproof.GenesisHash, base.Record().Fields...)
	if err := VerifyEvents("tenant-a", []Event{base}); err != nil {
		t.Fatal(err)
	}
	mutations := map[string]func(*Event){
		"tenant":   func(e *Event) { e.TenantID = "tenant-b" },
		"sequence": func(e *Event) { e.Sequence = 2 },
		"id":       func(e *Event) { e.ID = "changed" },
		"actor":    func(e *Event) { e.Actor = "changed" },
		"action":   func(e *Event) { e.Action = "changed" },
		"resource": func(e *Event) { e.Resource = "changed" },
		"time":     func(e *Event) { e.OccurredAt = e.OccurredAt.Add(time.Microsecond) },
		"data":     func(e *Event) { e.Data = json.RawMessage(`{"x":2}`) },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			event := base
			mutate(&event)
			if err := VerifyEvents("tenant-a", []Event{event}); !errors.Is(err, ErrIntegrity) {
				t.Fatalf("mutation accepted: %v", err)
			}
		})
	}
}

// This test needs an isolated disposable database with CREATE ROLE privileges.
// Never point AUDITPROOF_TEST_DATABASE_URL at a production database.
func TestPostgresIntegration(t *testing.T) {
	adminURL := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("PostgreSQL integration not run: set AUDITPROOF_TEST_DATABASE_URL to a disposable admin database URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(context.Background()) })
	if _, err := admin.Exec(ctx, migrations.SQL); err != nil {
		t.Fatalf("migration: %v", err)
	}
	if privileged, err := New(ctx, adminURL); err == nil {
		privileged.Close()
		t.Fatal("administrator credentials accepted by runtime store")
	}
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(random)
	role := "ap_test_" + suffix
	password := suffix + "_test_only"
	quotedRole := pgx.Identifier{role}.Sanitize()
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s' INHERIT", quotedRole, password)); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT auditproof_app TO "+quotedRole); err != nil {
		t.Fatal(err)
	}
	appURL, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	appURL.User = url.UserPassword(role, password)
	store, err := New(ctx, appURL.String())
	if err != nil {
		t.Fatal(err)
	}
	second, err := New(ctx, appURL.String())
	if err != nil {
		store.Close()
		t.Fatal(err)
	}
	tenant := "test-" + suffix
	otherTenant := tenant + "-other"
	t.Cleanup(func() {
		store.Close()
		second.Close()
		cleanup, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		// Owned test rows only. The disposable test administrator is intentionally
		// able to disable guards; runtime roles are tested separately below.
		tx, err := admin.Begin(cleanup)
		if err == nil {
			_, err = tx.Exec(cleanup, `ALTER TABLE auditproof.events DISABLE TRIGGER USER`)
			if err == nil {
				_, err = tx.Exec(cleanup, `DELETE FROM auditproof.events WHERE tenant_id IN ($1,$2)`, tenant, otherTenant)
			}
			if err == nil {
				_, err = tx.Exec(cleanup, `ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_rows; ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_table`)
			}
			if err == nil {
				err = tx.Commit(cleanup)
			} else {
				_ = tx.Rollback(cleanup)
			}
		}
		if err != nil {
			t.Errorf("cleanup owned test events: %v", err)
		}
		if _, err := admin.Exec(cleanup, "DROP ROLE "+quotedRole); err != nil {
			t.Errorf("cleanup test role: %v", err)
		}
	})

	t.Run("concurrent_process_safe_append", func(t *testing.T) {
		var wg sync.WaitGroup
		errorsCh := make(chan error, 20)
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				writer := store
				if i%2 == 0 {
					writer = second
				}
				_, err := writer.Append(ctx, tenant, sampleInput(fmt.Sprintf("event-%02d", i)))
				errorsCh <- err
			}(i)
		}
		wg.Wait()
		close(errorsCh)
		for err := range errorsCh {
			if err != nil {
				t.Fatal(err)
			}
		}
		events, err := store.Records(ctx, tenant)
		if err != nil || len(events) != 20 {
			t.Fatalf("records=%d err=%v", len(events), err)
		}
		if err := VerifyEvents(tenant, events); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("idempotent_retry_and_conflicting_payload", func(t *testing.T) {
		original, err := store.Append(ctx, tenant, sampleInput("retry"))
		if err != nil {
			t.Fatal(err)
		}
		retried, err := second.Append(ctx, tenant, sampleInput("retry"))
		if err != nil || retried.HashChain != original.HashChain || retried.Sequence != original.Sequence {
			t.Fatalf("retry changed event: %+v, %v", retried, err)
		}
		conflicting := sampleInput("retry")
		conflicting.Actor = "different"
		if _, err := store.Append(ctx, tenant, conflicting); !errors.Is(err, ErrConflict) {
			t.Fatalf("conflicting retry accepted: %v", err)
		}
		events, err := store.Records(ctx, tenant)
		if err != nil || len(events) != 21 {
			t.Fatalf("failed append modified chain count=%d error=%v", len(events), err)
		}
	})
	t.Run("tenant_scope_and_pagination", func(t *testing.T) {
		if _, err := store.Append(ctx, otherTenant, sampleInput("other")); err != nil {
			t.Fatal(err)
		}
		events, err := store.List(ctx, tenant, 5, 3)
		if err != nil || len(events) != 3 || events[0].Sequence != 6 {
			t.Fatalf("pagination=%+v error=%v", events, err)
		}
		for _, event := range events {
			if event.TenantID != tenant {
				t.Fatal("cross-tenant read")
			}
		}
	})
	t.Run("database_credentials_cannot_mutate_history", func(t *testing.T) {
		for _, sql := range []string{
			`UPDATE auditproof.events SET actor='changed'`,
			`DELETE FROM auditproof.events`,
			`TRUNCATE auditproof.events`,
			`ALTER TABLE auditproof.events DISABLE TRIGGER ALL`,
		} {
			if _, err := store.pool.Exec(ctx, sql); err == nil {
				t.Fatalf("runtime mutation accepted: %s", sql)
			}
		}
	})
	t.Run("tampered_existing_chain_blocks_append", func(t *testing.T) {
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if _, err := tx.Exec(ctx, `ALTER TABLE auditproof.events DISABLE TRIGGER USER`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE auditproof.events SET actor='tampered' WHERE tenant_id=$1 AND sequence=1`, otherTenant); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_rows; ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_table`); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Append(ctx, otherTenant, sampleInput("must-not-append")); !errors.Is(err, ErrIntegrity) {
			t.Fatalf("tampered chain accepted: %v", err)
		}
	})
}
