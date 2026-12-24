package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

type calibrationSample struct {
	Completed bool    `json:"completed"`
	Index     int     `json:"index"`
	Status    int     `json:"status"`
	LatencyMS float64 `json:"scheduled_commit_ms"`
	PublishMS float64 `json:"scheduled_to_local_retained_ms"`
	SignMS    float64 `json:"signer_ms"`
	WorkerMS  float64 `json:"publication_worker_ms"`
	Skipped   bool    `json:"skipped"`
	Error     bool    `json:"transport_error"`
	Timeout   bool    `json:"timeout"`
	Attempted bool    `json:"attempted"`
	Accepted  bool    `json:"accepted"`
	Retained  bool    `json:"retained"`
}

// A rename gives external samplers either the old or new complete snapshot.
func calibrationAtomicJSON(path string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".calibration-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// This is the production streaming signing flow adapted in process; it does
// not measure CLI startup, deployment isolation, or private-key custody.
func calibrationSign(ctx context.Context, f *recoveryFixture) error {
	current, err := f.Journal.Current(ctx, f.Tenant)
	if err != nil {
		return err
	}
	previous := current.State
	expected, err := truststate.Digest(previous)
	if err != nil {
		return err
	}
	seq := previous.Receipt.Sequence
	opts := ledger.StreamOptions{MaxEvents: ledger.DefaultStreamMaxEvents, MaxBytes: ledger.DefaultStreamMaxBytes, PrefixTargets: []int64{previous.Checkpoint.RecordCount, seq + 1}, CaptureSeqFrom: seq, CaptureSeqTo: seq + 1}
	if seq == 0 {
		opts.CaptureSeqFrom = 1
	}
	summary, err := f.Reader.StreamVerify(ctx, f.Tenant, opts)
	if err != nil {
		return err
	}
	ring := f.Policy.Keyring
	if err = truststate.VerifyStreamHistorical(previous, summary, ring); err != nil {
		return err
	}
	key, err := truststate.ReceiptKey(ring, seq+1)
	if err != nil || key.Status != "active" {
		return fmt.Errorf("active receipt key unavailable: %w", err)
	}
	ref, ok := summary.EventRef(seq + 1)
	if !ok {
		return fmt.Errorf("missing next streamed event")
	}
	receipt, err := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: ring.Domain, TenantID: ring.TenantID, EventSequence: seq + 1, RecordCount: seq + 1, EventID: ref.ID, HeadHash: ref.HashChain, PreviousReceiptSHA256: previous.Receipt.ReceiptSHA256, KeyID: key.ID}, f.Private)
	if err != nil {
		return err
	}
	commitment, ok := summary.Prefix(seq + 1)
	if !ok {
		return fmt.Errorf("missing streamed commitment")
	}
	cp, err := proof.SignCheckpoint(proof.Checkpoint{Domain: ring.Domain, TenantID: ring.TenantID, Sequence: previous.Checkpoint.Sequence + 1, HeadHash: commitment.HeadHash, MerkleRoot: commitment.MerkleRoot, RecordCount: seq + 1, IssuedAt: proof.NormalizeTimestampUTC(time.Now()), KeyID: key.ID}, f.Private)
	if err != nil {
		return err
	}
	policy := f.Policy
	policy.Now = time.Now().UTC()
	additions := []receipts.Receipt{receipt}
	next, err := truststate.AdvanceStream(previous, additions, cp, summary, policy)
	if err != nil {
		return err
	}
	return f.Source.CommitResult(ctx, expected, signer.Result{Format: signer.ResultFormat, PreviousStateSHA256: expected, Receipts: additions, State: next})
}

// The scheduler never waits for HTTP or publication. Queues and HTTP workers
// are fixed; saturation produces explicit unsent arrivals rather than bursts.
func calibrationDispatch(ctx context.Context, n int, interval time.Duration, start time.Time, attempt func(context.Context, int, time.Time), unsent func(int), publish func(context.Context) error, report func(error)) {
	jobs := make(chan int, 2)
	accepted := make(chan struct{}, n)
	var requests sync.WaitGroup
	for w := 0; w < 2; w++ {
		requests.Add(1)
		go func() {
			defer requests.Done()
			for i := range jobs {
				attempt(ctx, i, start.Add(time.Duration(i)*interval))
				select {
				case accepted <- struct{}{}:
				case <-ctx.Done():
				}
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		failed := false
		for range accepted {
			if failed {
				continue
			}
			if err := publish(ctx); err != nil {
				failed = true
				report(err)
			}
		}
	}()
	for i := 0; i < n; i++ {
		due := start.Add(time.Duration(i) * interval)
		timer := time.NewTimer(max(time.Duration(0), time.Until(due)))
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
		}
		if ctx.Err() != nil || time.Since(due) >= interval {
			unsent(i)
			continue
		}
		select {
		case jobs <- i:
		default:
			unsent(i)
		}
	}
	close(jobs)
	requests.Wait()
	close(accepted)
	<-done
}

func TestCalibrationDispatchPublisherDoesNotBlockArrivals(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	block := make(chan struct{})
	var mu sync.Mutex
	attempted, skipped := 0, 0
	done := make(chan struct{})
	go func() {
		defer close(done)
		calibrationDispatch(ctx, 5, 5*time.Millisecond, time.Now(), func(context.Context, int, time.Time) { mu.Lock(); attempted++; mu.Unlock() }, func(int) { mu.Lock(); skipped++; mu.Unlock() }, func(context.Context) error { <-block; return nil }, func(error) {})
	}()
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	got, missed := attempted, skipped
	mu.Unlock()
	close(block)
	<-done
	if got != 5 || missed != 0 {
		t.Fatalf("blocked publication suppressed scheduled arrivals: attempted=%d unsent=%d", got, missed)
	}
}

func TestCalibrationDispatchBoundedHTTPQueue(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	block := make(chan struct{})
	var mu sync.Mutex
	attempted, unsent := 0, 0
	done := make(chan struct{})
	go func() {
		defer close(done)
		calibrationDispatch(ctx, 10, 5*time.Millisecond, time.Now(), func(context.Context, int, time.Time) { mu.Lock(); attempted++; mu.Unlock(); <-block }, func(int) { mu.Lock(); unsent++; mu.Unlock() }, func(context.Context) error { return nil }, func(error) {})
	}()
	time.Sleep(80 * time.Millisecond)
	close(block)
	<-done
	if attempted > 4 || attempted+unsent != 10 || unsent < 6 {
		t.Fatalf("unbounded queue or missing denominator: attempted=%d unsent=%d", attempted, unsent)
	}
}

func TestCalibrationAtomicSnapshots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "progress.json")
	if err := calibrationAtomicJSON(path, map[string]any{"last_failure": "publication failed", "accepted": 1, "pending": 1}); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	errs := make(chan error, 1)
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			b, e := os.ReadFile(path)
			if e != nil {
				errs <- e
				return
			}
			var v map[string]any
			if e = json.Unmarshal(b, &v); e != nil {
				errs <- e
				return
			}
			if v["last_failure"] != "publication failed" {
				errs <- fmt.Errorf("failure evidence lost")
				return
			}
		}
	}()
	for i := 0; i < 100; i++ {
		if err := calibrationAtomicJSON(path, map[string]any{"last_failure": "publication failed", "accepted": 1, "pending": 1, "update": i}); err != nil {
			t.Fatal(err)
		}
	}
	<-done
	select {
	case err := <-errs:
		t.Fatal(err)
	default:
	}
}
