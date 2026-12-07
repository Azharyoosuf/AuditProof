package ledger

// Phase 2.5: real OS processes, not goroutines or multiple pools masquerading as
// processes. Only the explicitly configured disposable admin fixture is used;
// this suite creates/drops its own database and LOGIN. Children receive only
// that restricted LOGIN URL, never the administrator environment variable.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
)

type processOutput struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *processOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}
func (o *processOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

type appendChild struct {
	cmd     *exec.Cmd
	input   io.WriteCloser
	updates chan string
	output  *processOutput
}

func startAppendChild(t *testing.T, ctx context.Context, dsn, mode, index string) *appendChild {
	t.Helper()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAppendProcessWorker$", "-test.v")
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "AUDITPROOF_TEST_DATABASE_URL=") || strings.HasPrefix(entry, "AUDITPROOF_PROCESS_") {
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	cmd.Env = append(cmd.Env, "AUDITPROOF_PROCESS_URL="+dsn, "AUDITPROOF_PROCESS_MODE="+mode, "AUDITPROOF_PROCESS_INDEX="+index)
	out := &processOutput{}
	cmd.Stderr = out
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	child := &appendChild{cmd: cmd, input: input, updates: make(chan string, 4), output: out}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(child.updates)
		scanner := bufio.NewScanner(pipe)
		for scanner.Scan() {
			line := scanner.Text()
			_, _ = fmt.Fprintln(out, line)
			if line == "AP_READY" || line == "AP_WRITTEN_UNCOMMITTED" {
				child.updates <- line
			}
		}
	}()
	t.Cleanup(func() {
		_ = child.input.Close()
		if child.cmd.ProcessState == nil {
			_ = child.cmd.Process.Kill()
			_ = child.cmd.Wait()
		}
	})
	return child
}

func awaitAppendChild(t *testing.T, ctx context.Context, child *appendChild, expected string) {
	t.Helper()
	select {
	case got, ok := <-child.updates:
		if !ok || got != expected {
			t.Fatalf("child did not reach %s: got=%q output=%s", expected, got, child.output.String())
		}
	case <-ctx.Done():
		t.Fatalf("child wait: %v output=%s", ctx.Err(), child.output.String())
	}
}

func TestAppendProcessWorker(t *testing.T) {
	mode := os.Getenv("AUDITPROOF_PROCESS_MODE")
	if mode == "" {
		t.Skip("worker is run only as an explicitly spawned restricted child")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dsn := os.Getenv("AUDITPROOF_PROCESS_URL")
	store, err := New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fmt.Println("AP_READY")
	input := bufio.NewReader(os.Stdin)
	if line, err := input.ReadString('\n'); err != nil || line != "start\n" {
		t.Fatal("worker did not receive start barrier")
	}
	const tenant = "process-tenant"
	if mode == "append" {
		if _, err := store.AppendChecked(ctx, tenant, sampleInput("process-shared"), func(events []Event) error { return VerifyEvents(tenant, events) }); err != nil {
			t.Fatal(err)
		}
		for i := range 5 {
			id := "process-" + os.Getenv("AUDITPROOF_PROCESS_INDEX") + "-" + strconv.Itoa(i)
			if _, err := store.AppendChecked(ctx, tenant, sampleInput(id), func(events []Event) error { return VerifyEvents(tenant, events) }); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	if mode != "uncommitted" {
		t.Fatal("unknown worker mode")
	}
	events, err := store.Records(ctx, tenant)
	if err != nil || len(events) == 0 {
		t.Fatalf("missing crash-case predecessor: %v", err)
	}
	head := events[len(events)-1]
	in, err := ValidateInput(tenant, sampleInput("process-killed-uncommitted"))
	if err != nil {
		t.Fatal(err)
	}
	event := Event{TenantID: tenant, Sequence: head.Sequence + 1, ID: in.ID, Actor: in.Actor, Action: in.Action, Resource: in.Resource, Data: in.Data, OccurredAt: proof.NormalizeTimestampUTC(time.Now())}
	event.HashChain = proof.ComputeHashV2(Domain(tenant), head.HashChain, event.Record().Fields...)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(ctx, `SELECT auditproof.append_event_v1($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, tenant, event.Sequence, event.ID, event.Actor, event.Action, event.Resource, event.OccurredAt, string(event.Data), event.HashChain, head.HashChain); err != nil {
		t.Fatal(err)
	}
	fmt.Println("AP_WRITTEN_UNCOMMITTED")
	// Parent keeps this pipe open, then kills this process. No explicit rollback
	// runs in the killed child; PostgreSQL must recover on connection death.
	_, _ = input.ReadString('\n')
	t.Fatal("crash worker must be killed before normal return")
}

func TestPostgresSeparateProcesses(t *testing.T) {
	adminURL := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("requires explicitly approved disposable PostgreSQL admin fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(random)
	database := pgx.Identifier{"ap_process_" + suffix}.Sanitize()
	role := pgx.Identifier{"ap_process_login_" + suffix}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+database); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 15*time.Second)
		defer done()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+database); err != nil {
			t.Errorf("drop owned process database: %v", err)
		}
	}()
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/ap_process_" + suffix
	isolated, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer isolated.Close(context.Background())
	if err := migrations.Apply(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s'; GRANT auditproof_app TO %s", role, suffix+"_test_only", role)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if _, err := admin.Exec(cleanup, "DROP ROLE "+role); err != nil {
			t.Errorf("drop owned process login: %v", err)
		}
	}()
	u.User = url.UserPassword("ap_process_login_"+suffix, suffix+"_test_only")
	store, err := New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	t.Run("four_processes_contiguous_chain_and_shared_id", func(t *testing.T) {
		children := make([]*appendChild, 4)
		for i := range children {
			children[i] = startAppendChild(t, ctx, u.String(), "append", strconv.Itoa(i))
		}
		for _, child := range children {
			awaitAppendChild(t, ctx, child, "AP_READY")
		}
		for _, child := range children {
			if _, err := fmt.Fprintln(child.input, "start"); err != nil {
				t.Fatal(err)
			}
		}
		for _, child := range children {
			if err := child.cmd.Wait(); err != nil {
				t.Fatalf("process writer failed: %v %s", err, child.output.String())
			}
		}
		events, err := store.Records(ctx, "process-tenant")
		if err != nil || len(events) != 21 {
			t.Fatalf("want 20 distinct + 1 shared event, count=%d error=%v", len(events), err)
		}
		if err := VerifyEvents("process-tenant", events); err != nil {
			t.Fatal(err)
		}
		var tasks, work, pending int64
		if err := isolated.QueryRow(ctx, `SELECT (SELECT count(*) FROM auditproof.publication_tasks), (SELECT count(*) FROM auditproof.publication_work), (SELECT pending_count FROM auditproof.publication_admission WHERE id=1)`).Scan(&tasks, &work, &pending); err != nil || tasks != 21 || work != 21 || pending != 21 {
			t.Fatalf("process outbox/count mismatch tasks=%d work=%d pending=%d error=%v", tasks, work, pending, err)
		}
	})
	t.Run("killed_process_rolls_back_uncommitted_event_and_job", func(t *testing.T) {
		child := startAppendChild(t, ctx, u.String(), "uncommitted", "crash")
		awaitAppendChild(t, ctx, child, "AP_READY")
		if _, err := fmt.Fprintln(child.input, "start"); err != nil {
			t.Fatal(err)
		}
		awaitAppendChild(t, ctx, child, "AP_WRITTEN_UNCOMMITTED")
		if err := child.cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		if err := child.cmd.Wait(); err == nil {
			t.Fatal("expected killed process exit")
		}
		progress, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		accepted, err := store.AppendChecked(progress, "process-tenant", sampleInput("after-process-death"), func(events []Event) error { return VerifyEvents("process-tenant", events) })
		if err != nil || accepted.Sequence != 22 {
			t.Fatalf("lock not released or uncommitted tail survived: seq=%d error=%v", accepted.Sequence, err)
		}
		events, err := store.Records(ctx, "process-tenant")
		if err != nil || len(events) != 22 {
			t.Fatalf("crash recovery count=%d error=%v", len(events), err)
		}
		for _, event := range events {
			if event.ID == "process-killed-uncommitted" {
				t.Fatal("killed uncommitted event persisted")
			}
		}
		var tasks, work, pending int64
		if err := isolated.QueryRow(ctx, `SELECT (SELECT count(*) FROM auditproof.publication_tasks), (SELECT count(*) FROM auditproof.publication_work), (SELECT pending_count FROM auditproof.publication_admission WHERE id=1)`).Scan(&tasks, &work, &pending); err != nil || tasks != 22 || work != 22 || pending != 22 {
			t.Fatalf("uncommitted job/count survived: tasks=%d work=%d pending=%d error=%v", tasks, work, pending, err)
		}
	})
}
