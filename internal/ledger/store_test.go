package ledger

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

func TestAppendCheckedRequiresHistoryCheck(t *testing.T) {
	// Validation must reject nil before attempting to use an uninitialized pool.
	store := &Store{}
	if _, err := store.AppendChecked(context.Background(), "tenant-a", sampleInput("nil-check"), nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("nil history check accepted or wrong error: %v", err)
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
	if err := migrations.Apply(ctx, admin); err != nil {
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
	ownedTenants := []string{tenant, otherTenant}
	t.Cleanup(func() {
		store.Close()
		second.Close()
		cleanup, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		// Owned test rows only. The disposable test administrator is intentionally
		// able to disable guards; runtime roles are tested separately below.
		tx, err := admin.Begin(cleanup)
		if err == nil {
			_, err = tx.Exec(cleanup, `ALTER TABLE auditproof.publication_tasks DISABLE TRIGGER USER; ALTER TABLE auditproof.events DISABLE TRIGGER USER`)
			if err == nil {
				_, err = tx.Exec(cleanup, `DELETE FROM auditproof.publication_work WHERE tenant_id=ANY($1::text[])`, ownedTenants)
			}
			if err == nil {
				_, err = tx.Exec(cleanup, `DELETE FROM auditproof.publication_tasks WHERE tenant_id=ANY($1::text[])`, ownedTenants)
			}
			if err == nil {
				_, err = tx.Exec(cleanup, `DELETE FROM auditproof.events WHERE tenant_id=ANY($1::text[])`, ownedTenants)
			}
			if err == nil {
				_, err = tx.Exec(cleanup, `ALTER TABLE auditproof.publication_tasks ENABLE ALWAYS TRIGGER auditproof_immutable_rows;
				ALTER TABLE auditproof.publication_tasks ENABLE ALWAYS TRIGGER auditproof_immutable_table;
				ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_rows;
				ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_table;
				UPDATE auditproof.publication_admission SET pending_count=(SELECT count(*) FROM auditproof.publication_work WHERE state<>'completed') WHERE id=1`)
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

	// Phase 2.3 acceptance checks use only this isolated fixture. Privileged
	// failure injection and metadata changes are restored before each case ends.
	// Counts are checked across events/tasks/work/admission so a phantom job or
	// an event accepted without publication work cannot pass unnoticed.
	assertPublicationAccounting := func(t *testing.T) {
		t.Helper()
		var events, tasks, work, pending, noncompleted, malformed int64
		if err := admin.QueryRow(ctx, `SELECT
            (SELECT count(*) FROM auditproof.events),
            (SELECT count(*) FROM auditproof.publication_tasks),
            (SELECT count(*) FROM auditproof.publication_work),
            (SELECT pending_count FROM auditproof.publication_admission WHERE id=1),
            (SELECT count(*) FROM auditproof.publication_work WHERE state<>'completed'),
            (SELECT count(*) FROM auditproof.publication_tasks t JOIN auditproof.events e ON e.tenant_id=t.tenant_id AND e.sequence=t.event_sequence
                WHERE t.event_hash<>e.hash_chain OR t.predecessor_sequence<>t.event_sequence-1)`).Scan(&events, &tasks, &work, &pending, &noncompleted, &malformed); err != nil {
			t.Fatal(err)
		}
		if events != tasks || tasks != work || pending != noncompleted || malformed != 0 {
			t.Fatalf("publication accounting events=%d tasks=%d work=%d pending=%d actual_pending=%d malformed=%d", events, tasks, work, pending, noncompleted, malformed)
		}
	}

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
	// P1-C08 acceptance: trusted-history callbacks see a verified but isolated
	// snapshot. Rejection/cancellation cannot accept an event, and callbacks run
	// before retry/conflict decisions. Separate field and byte mutations ensure
	// that a shallow copy of []Event is insufficient.
	t.Run("checked_rejection_preserves_history_for_new_and_retry", func(t *testing.T) {
		original, err := store.Append(ctx, tenant, sampleInput("checked-reject-existing"))
		if err != nil {
			t.Fatal(err)
		}
		before, err := store.Records(ctx, tenant)
		if err != nil {
			t.Fatal(err)
		}
		rejection := errors.New("synthetic independent checkpoint rejection")
		conflict := sampleInput(original.ID)
		conflict.Actor = "different-actor"
		for _, input := range []Input{sampleInput("checked-reject-new"), sampleInput(original.ID), conflict} {
			calls := 0
			_, err := second.AppendChecked(ctx, tenant, input, func(events []Event) error {
				calls++
				if !reflect.DeepEqual(events, before) {
					t.Error("callback did not receive the verified existing history")
				}
				return rejection
			})
			if !errors.Is(err, rejection) || calls != 1 {
				t.Fatalf("callback calls=%d error=%v; rejection must precede new/retry/conflict decisions", calls, err)
			}
		}
		after, err := store.Records(ctx, tenant)
		if err != nil || !reflect.DeepEqual(after, before) {
			t.Fatalf("rejected checked append changed history: error=%v", err)
		}
	})
	t.Run("checked_retry_snapshot_isolates_fields_and_data_bytes", func(t *testing.T) {
		original, err := store.Append(ctx, tenant, sampleInput("checked-isolated-retry"))
		if err != nil {
			t.Fatal(err)
		}
		before, err := store.Records(ctx, tenant)
		if err != nil {
			t.Fatal(err)
		}
		for name, mutate := range map[string]func(*Event){
			"event_fields": func(event *Event) { event.Actor = "callback-mutated-actor" },
			"data_backing_bytes": func(event *Event) {
				event.Data[0] = '['
			},
		} {
			t.Run(name, func(t *testing.T) {
				calls := 0
				retried, err := second.AppendChecked(ctx, tenant, sampleInput(original.ID), func(events []Event) error {
					calls++
					if len(events) != len(before) || events[len(events)-1].ID != original.ID {
						return errors.New("unexpected callback snapshot")
					}
					mutate(&events[len(events)-1])
					return nil
				})
				if err != nil || calls != 1 || !reflect.DeepEqual(retried, original) {
					t.Fatalf("callback altered idempotent retry: calls=%d event=%+v error=%v", calls, retried, err)
				}
				after, err := store.Records(ctx, tenant)
				if err != nil || !reflect.DeepEqual(after, before) {
					t.Fatalf("callback mutation changed persisted history: %v", err)
				}
			})
		}
	})
	t.Run("checked_append_cancelled_while_waiting_for_tenant_lock", func(t *testing.T) {
		before, err := store.Records(ctx, tenant)
		if err != nil {
			t.Fatal(err)
		}
		lock, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = lock.Rollback(context.Background()) }()
		if _, err := lock.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, auditproof.AdvisoryLockKey("auditproof.events", tenant)); err != nil {
			t.Fatal(err)
		}
		waiting, stop := context.WithTimeout(ctx, 200*time.Millisecond)
		defer stop()
		called := false
		_, err = second.AppendChecked(waiting, tenant, sampleInput("checked-lock-timeout"), func([]Event) error {
			called = true
			return nil
		})
		if !errors.Is(err, context.DeadlineExceeded) || called {
			t.Fatalf("cancelled lock wait error=%v callback_called=%v", err, called)
		}
		if err := lock.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		after, err := store.Records(ctx, tenant)
		if err != nil || !reflect.DeepEqual(after, before) {
			t.Fatalf("cancelled append changed history: %v", err)
		}
	})
	t.Run("checked_append_uses_original_predecessor_and_normalized_time", func(t *testing.T) {
		before, err := store.Records(ctx, tenant)
		if err != nil || len(before) == 0 {
			t.Fatalf("missing predecessor: %v", err)
		}
		head := before[len(before)-1]
		event, err := store.AppendChecked(ctx, tenant, sampleInput("checked-isolated-new"), func(events []Event) error {
			if !reflect.DeepEqual(events, before) {
				return errors.New("unexpected callback history")
			}
			// A buggy trusted callback must not determine the accepted predecessor.
			events[len(events)-1].Sequence += 100
			events[len(events)-1].HashChain = "v2:callback-mutated-head"
			events[len(events)-1].Data[0] = '['
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if event.Sequence != head.Sequence+1 {
			t.Fatalf("callback changed next sequence: got=%d want=%d", event.Sequence, head.Sequence+1)
		}
		if expected := auditproof.ComputeHashV2(Domain(tenant), head.HashChain, event.Record().Fields...); event.HashChain != expected {
			t.Fatalf("callback changed predecessor commitment: got=%s want=%s", event.HashChain, expected)
		}
		_, offset := event.OccurredAt.Zone()
		if offset != 0 || event.OccurredAt.Nanosecond()%1000 != 0 {
			t.Fatalf("timestamp not canonical UTC microseconds: %s", event.OccurredAt.Format(time.RFC3339Nano))
		}
		after, err := store.Records(ctx, tenant)
		if err != nil || len(after) != len(before)+1 || !reflect.DeepEqual(after[:len(before)], before) {
			t.Fatalf("checked append changed original history: %v", err)
		}
		if err := VerifyEvents(tenant, after); err != nil {
			t.Fatalf("checked append produced invalid chain: %v", err)
		}
		if !reflect.DeepEqual(after[len(after)-1], event) {
			t.Fatal("accepted event differs after database timestamp/data roundtrip")
		}
	})
	t.Run("publication_tasks_and_accounting_match_accepted_events", func(t *testing.T) {
		assertPublicationAccounting(t)
	})
	t.Run("identical_retry_at_capacity_creates_no_publication_work", func(t *testing.T) {
		input := sampleInput("capacity-retry")
		original, err := store.Append(ctx, tenant, input)
		if err != nil {
			t.Fatal(err)
		}
		var pending, capacity int64
		if err := admin.QueryRow(ctx, `SELECT pending_count,capacity FROM auditproof.publication_admission WHERE id=1`).Scan(&pending, &capacity); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=$1 WHERE id=1`, capacity); err != nil {
				t.Errorf("restore capacity: %v", err)
			}
		}()
		if _, err := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=pending_count WHERE id=1`); err != nil {
			t.Fatal(err)
		}
		retried, err := second.AppendChecked(ctx, tenant, input, func([]Event) error { return nil })
		if err != nil || !reflect.DeepEqual(original, retried) {
			t.Fatalf("identical retry failed at capacity: %v", err)
		}
		input.Actor = "conflicting"
		if _, err := second.Append(ctx, tenant, input); !errors.Is(err, ErrConflict) {
			t.Fatalf("conflicting retry error=%v", err)
		}
		if _, err := second.Append(ctx, tenant, sampleInput("capacity-new-denied")); !errors.Is(err, ErrBackpressure) {
			t.Fatalf("new append at capacity error=%v", err)
		}
		var after int64
		if err := admin.QueryRow(ctx, `SELECT pending_count FROM auditproof.publication_admission WHERE id=1`).Scan(&after); err != nil || after != pending {
			t.Fatalf("retry/refusal changed pending count=%d want=%d error=%v", after, pending, err)
		}
		assertPublicationAccounting(t)
	})
	t.Run("global_capacity_is_atomic_for_same_and_cross_tenant_writers", func(t *testing.T) {
		for _, crossTenant := range []bool{false, true} {
			t.Run(fmt.Sprintf("cross_tenant_%t", crossTenant), func(t *testing.T) {
				var baseline, capacity int64
				if err := admin.QueryRow(ctx, `SELECT pending_count,capacity FROM auditproof.publication_admission WHERE id=1`).Scan(&baseline, &capacity); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if _, err := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=$1 WHERE id=1`, capacity); err != nil {
						t.Errorf("restore capacity: %v", err)
					}
				}()
				if _, err := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=pending_count+3 WHERE id=1`); err != nil {
					t.Fatal(err)
				}
				start := make(chan struct{})
				outcomes := make(chan error, 12)
				for i := range 12 {
					go func(i int) {
						<-start
						selectedTenant := tenant
						writer := store
						if i%2 != 0 {
							writer = second
							if crossTenant {
								selectedTenant = otherTenant
							}
						}
						_, err := writer.Append(ctx, selectedTenant, sampleInput(fmt.Sprintf("cap-%t-%d", crossTenant, i)))
						outcomes <- err
					}(i)
				}
				close(start)
				accepted, refused := 0, 0
				for range 12 {
					err := <-outcomes
					if err == nil {
						accepted++
					} else if errors.Is(err, ErrBackpressure) {
						refused++
					} else {
						t.Errorf("unexpected concurrent outcome: %v", err)
					}
				}
				var pending int64
				if err := admin.QueryRow(ctx, `SELECT pending_count FROM auditproof.publication_admission WHERE id=1`).Scan(&pending); err != nil {
					t.Fatal(err)
				}
				if accepted != 3 || refused != 9 || pending != baseline+3 {
					t.Fatalf("admission accepted=%d refused=%d pending=%d baseline=%d", accepted, refused, pending, baseline)
				}
				assertPublicationAccounting(t)
			})
		}
	})
	t.Run("work_insert_failure_rolls_back_event_task_and_admission", func(t *testing.T) {
		var before int64
		if err := admin.QueryRow(ctx, `SELECT pending_count FROM auditproof.publication_admission WHERE id=1`).Scan(&before); err != nil {
			t.Fatal(err)
		}
		functionName := pgx.Identifier{"auditproof", "fail_work_" + suffix}.Sanitize()
		triggerName := pgx.Identifier{"fail_work_" + suffix}.Sanitize()
		if _, err := admin.Exec(ctx, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $test$ BEGIN IF NEW.tenant_id='%s' THEN RAISE EXCEPTION 'synthetic publication work failure' USING ERRCODE='P0001'; END IF; RETURN NEW; END $test$`, functionName, strings.ReplaceAll(tenant, "'", "''"))); err != nil {
			t.Fatal(err)
		}
		defer func() {
			cleanup, done := context.WithTimeout(context.Background(), 5*time.Second)
			defer done()
			if _, err := admin.Exec(cleanup, fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON auditproof.publication_work; DROP FUNCTION %s()`, triggerName, functionName)); err != nil {
				t.Errorf("remove owned work failure trigger: %v", err)
			}
		}()
		if _, err := admin.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON auditproof.publication_work FOR EACH ROW EXECUTE FUNCTION %s()`, triggerName, functionName)); err != nil {
			t.Fatal(err)
		}
		_, err := store.Append(ctx, tenant, sampleInput("work-failure"))
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "P0001" {
			t.Fatalf("injected work insertion failure not observed: %v", err)
		}
		var events, pending int64
		if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM auditproof.events WHERE tenant_id=$1 AND event_id='work-failure'),pending_count FROM auditproof.publication_admission WHERE id=1`, tenant).Scan(&events, &pending); err != nil || events != 0 || pending != before {
			t.Fatalf("partial accepted state after work failure events=%d pending=%d before=%d error=%v", events, pending, before, err)
		}
		assertPublicationAccounting(t)
	})
	t.Run("caller_transaction_rollback_leaves_no_event_or_work", func(t *testing.T) {
		before, err := store.Records(ctx, tenant)
		if err != nil || len(before) == 0 {
			t.Fatalf("read predecessor: %v", err)
		}
		head := before[len(before)-1]
		input, err := ValidateInput(tenant, sampleInput("forced-rollback"))
		if err != nil {
			t.Fatal(err)
		}
		event := Event{TenantID: tenant, Sequence: head.Sequence + 1, ID: input.ID, Actor: input.Actor, Action: input.Action, Resource: input.Resource, OccurredAt: auditproof.NormalizeTimestampUTC(time.Now()), Data: input.Data}
		event.HashChain = auditproof.ComputeHashV2(Domain(tenant), head.HashChain, event.Record().Fields...)
		tx, err := store.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		if _, err := tx.Exec(ctx, `SELECT auditproof.append_event_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, tenant, event.Sequence, event.ID, event.Actor, event.Action, event.Resource, event.OccurredAt, string(event.Data), event.HashChain, head.HashChain); err != nil {
			t.Fatal(err)
		}
		var inside int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM auditproof.publication_work WHERE tenant_id=$1 AND event_sequence=$2`, tenant, event.Sequence).Scan(&inside); err != nil || inside != 1 {
			t.Fatalf("atomic function did not create work before rollback: count=%d error=%v", inside, err)
		}
		if err := tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		after, err := store.Records(ctx, tenant)
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("forced rollback changed accepted history: %v", err)
		}
		assertPublicationAccounting(t)
	})
	t.Run("controlled_writes_and_repeated_migration_preserve_permissions", func(t *testing.T) {
		if err := migrations.Apply(ctx, admin); err != nil {
			t.Fatalf("repeated migration: %v", err)
		}
		for _, sql := range []string{
			`INSERT INTO auditproof.events SELECT * FROM auditproof.events LIMIT 1`,
			`INSERT INTO auditproof.publication_tasks SELECT * FROM auditproof.publication_tasks LIMIT 1`,
			`INSERT INTO auditproof.publication_work SELECT * FROM auditproof.publication_work LIMIT 1`,
			`UPDATE auditproof.publication_admission SET pending_count=pending_count+1`,
			`UPDATE auditproof.publication_tasks SET event_hash=event_hash`,
			`DELETE FROM auditproof.publication_tasks`,
			`TRUNCATE auditproof.publication_tasks`,
			`UPDATE auditproof.publication_work SET state='completed'`,
		} {
			_, err := store.pool.Exec(ctx, sql)
			var pgerr *pgconn.PgError
			if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
				t.Fatalf("direct runtime write must be permission-denied: sql=%s error=%v", sql, err)
			}
		}
		reader, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = reader.Rollback(context.Background()) }()
		if _, err := reader.Exec(ctx, `SET LOCAL ROLE auditproof_reader`); err != nil {
			t.Fatal(err)
		}
		_, err = reader.Exec(ctx, `SELECT auditproof.append_event_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, tenant, int64(1), "reader-denied", "actor", "action", "resource", time.Now(), `{}`, "v2:0000000000000000000000000000000000000000000", "")
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatalf("reader executed controlled append: %v", err)
		}
		if err := reader.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		assertPublicationAccounting(t)
	})
	t.Run("runtime_refuses_individually_granted_insert_privilege", func(t *testing.T) {
		if _, err := admin.Exec(ctx, "GRANT INSERT ON auditproof.events TO "+quotedRole); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := admin.Exec(ctx, "REVOKE INSERT ON auditproof.events FROM "+quotedRole); err != nil {
				t.Errorf("restore restricted test role: %v", err)
			}
		}()
		if unsafe, err := New(ctx, appURL.String()); err == nil {
			unsafe.Close()
			t.Fatal("runtime accepted a login with direct INSERT despite restricted group grants")
		}
	})
	t.Run("task_guards_reject_privileged_mutation_without_disabling", func(t *testing.T) {
		for _, statement := range []string{
			`UPDATE auditproof.publication_tasks SET event_hash=event_hash WHERE tenant_id=$1`,
			`DELETE FROM auditproof.publication_tasks WHERE tenant_id=$1`,
		} {
			_, err := admin.Exec(ctx, statement, tenant)
			var pgerr *pgconn.PgError
			if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
				t.Fatalf("task guard did not reject ordinary privileged mutation: %v", err)
			}
		}
	})
	t.Run("sql_tenant_lock_key_matches_go_byte_framing", func(t *testing.T) {
		for _, id := range []string{"a", "tenant-ascii", "José-账单", strings.Repeat("é", 64), strings.Repeat("x", 128)} {
			var key int64
			if err := store.pool.QueryRow(ctx, `SELECT auditproof.tenant_lock_key($1)`, id).Scan(&key); err != nil {
				t.Fatal(err)
			}
			if expected := auditproof.AdvisoryLockKey("auditproof.events", id); key != expected {
				t.Fatalf("tenant %q SQL key=%d Go key=%d", id, key, expected)
			}
		}
	})
	t.Run("migration_refuses_reader_membership_in_writer", func(t *testing.T) {
		bridge := pgx.Identifier{"ap_guard_bridge_" + suffix}.Sanitize()
		if _, err := admin.Exec(ctx, "CREATE ROLE "+bridge+" NOLOGIN"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			cleanup, done := context.WithTimeout(context.Background(), 5*time.Second)
			defer done()
			if _, err := admin.Exec(cleanup, "REVOKE "+bridge+" FROM auditproof_reader; REVOKE auditproof_app FROM "+bridge+"; DROP ROLE "+bridge); err != nil {
				t.Errorf("cleanup test reader bridge: %v", err)
			}
		}()
		for _, transitive := range []bool{false, true} {
			t.Run(fmt.Sprintf("transitive_%t", transitive), func(t *testing.T) {
				grant, revoke := "GRANT auditproof_app TO auditproof_reader", "REVOKE auditproof_app FROM auditproof_reader"
				if transitive {
					grant = "GRANT auditproof_app TO " + bridge + "; GRANT " + bridge + " TO auditproof_reader"
					revoke = "REVOKE " + bridge + " FROM auditproof_reader; REVOKE auditproof_app FROM " + bridge
				}
				if _, err := admin.Exec(ctx, grant); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if _, err := admin.Exec(ctx, revoke); err != nil {
						t.Errorf("restore reader membership: %v", err)
					}
				}()
				if err := migrations.Apply(ctx, admin); err == nil || !strings.Contains(err.Error(), "unsafe existing auditproof group role") {
					t.Fatalf("reader inherited writer privileges without refusal: %v", err)
				}
				var stillMember bool
				if err := admin.QueryRow(ctx, `SELECT pg_has_role('auditproof_reader','auditproof_app','MEMBER')`).Scan(&stillMember); err != nil || !stillMember {
					t.Fatalf("migration changed cluster membership instead of refusing: member=%t error=%v", stillMember, err)
				}
			})
		}
		if err := migrations.Apply(ctx, admin); err != nil {
			t.Fatalf("migration unusable after explicit operator restoration: %v", err)
		}
	})
	t.Run("controlled_function_rejects_null_and_wrong_predecessor", func(t *testing.T) {
		assertPublicationAccounting(t)
		var before, after int64
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.events`).Scan(&before); err != nil {
			t.Fatal(err)
		}
		for _, test := range []struct {
			args []any
			code string
		}{
			{[]any{nil, int64(1), "null-denied", "actor", "action", "resource", time.Now().UTC(), `{}`, "v2:0000000000000000000000000000000000000000000", ""}, "22023"},
			{[]any{tenant, int64(1), "wrong-head-denied", "actor", "action", "resource", time.Now().UTC(), `{}`, "v2:0000000000000000000000000000000000000000000", "wrong"}, "AP001"},
		} {
			_, err := store.pool.Exec(ctx, `SELECT auditproof.append_event_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, test.args...)
			var pgerr *pgconn.PgError
			if !errors.As(err, &pgerr) || pgerr.Code != test.code {
				t.Fatalf("invalid direct function input not refused: %v", err)
			}
		}
		assertPublicationAccounting(t)
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.events`).Scan(&after); err != nil || after != before {
			t.Fatal("rejected function call changed accepted state")
		}
	})
	t.Run("migration_registry_refuses_checksum_newer_version_and_gap", func(t *testing.T) {
		var checksum string
		if err := admin.QueryRow(ctx, `SELECT checksum FROM auditproof.schema_migrations WHERE version=1`).Scan(&checksum); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"checksum", "newer", "gap"} {
			t.Run(name, func(t *testing.T) {
				defer func() {
					cleanup, done := context.WithTimeout(context.Background(), 5*time.Second)
					defer done()
					if _, err := admin.Exec(cleanup, `DELETE FROM auditproof.schema_migrations WHERE version=999`); err != nil {
						t.Errorf("remove test newer registry version: %v", err)
					}
					if _, err := admin.Exec(cleanup, `INSERT INTO auditproof.schema_migrations(version,checksum) VALUES(1,$1) ON CONFLICT(version) DO UPDATE SET checksum=EXCLUDED.checksum`, checksum); err != nil {
						t.Errorf("restore registry: %v", err)
					}
				}()
				var err error
				switch name {
				case "checksum":
					_, err = admin.Exec(ctx, `UPDATE auditproof.schema_migrations SET checksum=$1 WHERE version=1`, strings.Repeat("0", 64))
				case "newer":
					_, err = admin.Exec(ctx, `INSERT INTO auditproof.schema_migrations(version,checksum) VALUES(999,$1)`, strings.Repeat("0", 64))
				case "gap":
					_, err = admin.Exec(ctx, `DELETE FROM auditproof.schema_migrations WHERE version=1`)
				}
				if err != nil {
					t.Fatal(err)
				}
				if err := migrations.Apply(ctx, admin); err == nil {
					t.Fatal("invalid migration registry accepted")
				}
			})
		}
		if err := migrations.Apply(ctx, admin); err != nil {
			t.Fatalf("restored registry unusable: %v", err)
		}
	})
	t.Run("late_migration_failure_rolls_back_fresh_schema", func(t *testing.T) {
		// This additional database lives only inside the same disposable fixture.
		// Its event trigger fails late in migration 002, after migration 001 DDL.
		database := "ap_migration_" + suffix
		quotedDatabase := pgx.Identifier{database}.Sanitize()
		if _, err := admin.Exec(ctx, "CREATE DATABASE "+quotedDatabase); err != nil {
			t.Fatal(err)
		}
		defer func() {
			cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
			defer done()
			if _, err := admin.Exec(cleanup, "DROP DATABASE "+quotedDatabase); err != nil {
				t.Errorf("drop owned migration database: %v", err)
			}
		}()
		migrationURL, err := url.Parse(adminURL)
		if err != nil {
			t.Fatal(err)
		}
		migrationURL.Path = "/" + database
		isolated, err := pgx.Connect(ctx, migrationURL.String())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = isolated.Close(context.Background()) }()
		if _, err := isolated.Exec(ctx, `CREATE FUNCTION public.fail_append_creation() RETURNS event_trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $test$
            BEGIN
                IF EXISTS (SELECT 1 FROM pg_event_trigger_ddl_commands() WHERE object_identity LIKE 'auditproof.append_event_v1(%') THEN
                    RAISE EXCEPTION 'synthetic late migration failure' USING ERRCODE='P0001';
                END IF;
            END $test$;
            CREATE EVENT TRIGGER fail_append_creation ON ddl_command_end WHEN TAG IN ('CREATE FUNCTION') EXECUTE FUNCTION public.fail_append_creation()`); err != nil {
			t.Fatal(err)
		}
		err = migrations.Apply(ctx, isolated)
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "P0001" {
			t.Fatalf("late migration failure not observed: %v", err)
		}
		var schemas int
		if err := isolated.QueryRow(ctx, `SELECT count(*) FROM pg_namespace WHERE nspname='auditproof'`).Scan(&schemas); err != nil || schemas != 0 {
			t.Fatalf("migration failure left partially accepted schema/registry: count=%d error=%v", schemas, err)
		}
		if _, err := isolated.Exec(ctx, `DROP EVENT TRIGGER fail_append_creation; DROP FUNCTION public.fail_append_creation()`); err != nil {
			t.Fatal(err)
		}
		if err := migrations.Apply(ctx, isolated); err != nil {
			t.Fatalf("clean migration retry after injected failure: %v", err)
		}
	})
	t.Run("legacy_schema_and_populated_upgrade_are_refused_without_data_loss", func(t *testing.T) {
		for _, registered := range []bool{false, true} {
			t.Run(fmt.Sprintf("registered_%t", registered), func(t *testing.T) {
				database := "ap_legacy_" + suffix + fmt.Sprintf("_%t", registered)
				quotedDatabase := pgx.Identifier{database}.Sanitize()
				if _, err := admin.Exec(ctx, "CREATE DATABASE "+quotedDatabase); err != nil {
					t.Fatal(err)
				}
				defer func() {
					cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
					defer done()
					if _, err := admin.Exec(cleanup, "DROP DATABASE "+quotedDatabase); err != nil {
						t.Errorf("drop owned legacy database: %v", err)
					}
				}()
				u, err := url.Parse(adminURL)
				if err != nil {
					t.Fatal(err)
				}
				u.Path = "/" + database
				legacy, err := pgx.Connect(ctx, u.String())
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = legacy.Close(context.Background()) }()
				if _, err := legacy.Exec(ctx, migrations.SQL); err != nil {
					t.Fatal(err)
				}
				if _, err := legacy.Exec(ctx, `INSERT INTO auditproof.events VALUES('legacy',1,'preserve','actor','action','resource',now(),'{}','v2:0000000000000000000000000000000000000000000')`); err != nil {
					t.Fatal(err)
				}
				if registered {
					if _, err := legacy.Exec(ctx, `CREATE TABLE auditproof.schema_migrations(version integer PRIMARY KEY,checksum text NOT NULL)`); err != nil {
						t.Fatal(err)
					}
					sum := sha256.Sum256([]byte(migrations.SQL))
					if _, err := legacy.Exec(ctx, `INSERT INTO auditproof.schema_migrations VALUES(1,$1)`, hex.EncodeToString(sum[:])); err != nil {
						t.Fatal(err)
					}
				}
				if err := migrations.Apply(ctx, legacy); err == nil || !strings.Contains(err.Error(), "separately reviewed") {
					t.Fatalf("unsupported legacy adoption did not fail safely: %v", err)
				}
				var count int
				var tasksExist bool
				if err := legacy.QueryRow(ctx, `SELECT (SELECT count(*) FROM auditproof.events WHERE event_id='preserve'), to_regclass('auditproof.publication_tasks') IS NOT NULL`).Scan(&count, &tasksExist); err != nil || count != 1 || tasksExist {
					t.Fatalf("refused migration changed original history or left partial tables: events=%d tasks=%t error=%v", count, tasksExist, err)
				}
			})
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
