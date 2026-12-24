package publication

import (
	"context"
	"errors"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

type streamCapableTestQueue struct {
	*workerTestQueue
	streamCalls int
	streamErr   error
}

func (q *streamCapableTestQueue) StreamVerify(_ context.Context, tenant string, opts ledger.StreamOptions) (ledger.HistorySummary, error) {
	q.streamCalls++
	if q.streamErr != nil {
		return ledger.HistorySummary{}, q.streamErr
	}
	return ledger.SummarizeEvents(tenant, q.events, opts)
}

type failingTestJournal struct {
	err error
}

func (j failingTestJournal) Current(context.Context, string) (Accepted, error) {
	return Accepted{}, j.err
}
func (j failingTestJournal) CompareAndSwap(context.Context, string, string, Accepted) error {
	return j.err
}

func TestWorkerStreamQueuePathAndSelfLoopRejection(t *testing.T) {
	// 1. Verify Worker uses StreamVerify directly when Queue implements streamQueue.
	f := workerTestFixtureNew(t, 1)
	sq := &streamCapableTestQueue{workerTestQueue: f.queue}
	f.worker.Queue = sq

	got, err := f.worker.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce with streamQueue failed: %v", err)
	}
	if sq.streamCalls != 1 {
		t.Fatalf("expected exactly 1 StreamVerify call, got %d", sq.streamCalls)
	}
	if got.State.Receipt.Sequence != 1 || got.State.Checkpoint.Sequence != 2 {
		t.Fatalf("unexpected accepted state: %+v", got.State)
	}

	// 2. StreamVerify ErrSnapshotLimit/ErrIntegrity maps to ErrTrust; transient error passes through.
	fLim := workerTestFixtureNew(t, 1)
	sqLim := &streamCapableTestQueue{workerTestQueue: fLim.queue, streamErr: ledger.ErrSnapshotLimit}
	fLim.worker.Queue = sqLim
	if _, err := fLim.worker.RunOnce(context.Background()); !errors.Is(err, ErrTrust) {
		t.Fatalf("ErrSnapshotLimit should map to ErrTrust, got %v", err)
	}
	transient := errors.New("connection reset")
	fTrans := workerTestFixtureNew(t, 1)
	sqTrans := &streamCapableTestQueue{workerTestQueue: fTrans.queue, streamErr: transient}
	fTrans.worker.Queue = sqTrans
	if _, err := fTrans.worker.RunOnce(context.Background()); !errors.Is(err, transient) {
		t.Fatalf("transient DB error should pass through, got %v", err)
	}

	// 3. Corrupt/unavailable journal fails fast BEFORE running StreamVerify.
	fBadJ := workerTestFixtureNew(t, 1)
	sqBadJ := &streamCapableTestQueue{workerTestQueue: fBadJ.queue}
	fBadJ.worker.Queue = sqBadJ
	fBadJ.worker.Journal = failingTestJournal{err: errors.New("journal unreadable")}
	if _, err := fBadJ.worker.RunOnce(context.Background()); !errors.Is(err, ErrTrust) {
		t.Fatalf("expected ErrTrust on journal error, got %v", err)
	}
	if sqBadJ.streamCalls != 0 {
		t.Fatalf("corrupt journal should fail before StreamVerify, got %d calls", sqBadJ.streamCalls)
	}

	// 4. Regression for self-loop idle signer.Result (frozen.State == current.State):
	// must fail with ErrTrust BEFORE any external custody Publish call!
	fLoop := workerTestFixtureNew(t, 0)
	sqLoop := &streamCapableTestQueue{workerTestQueue: fLoop.queue}
	fLoop.worker.Queue = sqLoop
	prevSHA := workerTestStateSHA(t, fLoop.journal.current.State)
	fLoop.source.result = signer.Result{
		Format:              signer.ResultFormat,
		PreviousStateSHA256: prevSHA,
		Receipts:            []receipts.Receipt{},
		State:               fLoop.journal.current.State,
	}
	pubBefore := fLoop.custody.publishCalls
	if _, err := fLoop.worker.RunOnce(context.Background()); !errors.Is(err, ErrTrust) {
		t.Fatalf("self-loop idle result must fail with ErrTrust, got %v", err)
	}
	if fLoop.custody.publishCalls != pubBefore {
		t.Fatalf("self-loop idle result performed %d external custody publishes!", fLoop.custody.publishCalls-pubBefore)
	}
}

func TestValidateHistorySummaryNegatives(t *testing.T) {
	f := workerTestFixtureNew(t, 1)
	accepted := f.journal.current
	policy := truststate.Policy{Keyring: f.worker.Keyring, Now: f.worker.Now(), MaxAge: f.worker.MaxAge, MaxFutureSkew: f.worker.MaxFutureSkew}

	if err := ValidateHistorySummary(accepted, ledger.HistorySummary{}, policy, false); !errors.Is(err, ErrTrust) {
		t.Fatalf("unsealed summary must return ErrTrust, got %v", err)
	}
	missingTarget, err := ledger.SummarizeEvents(f.worker.TenantID, f.queue.events, ledger.StreamOptions{
		PrefixTargets: []int64{1},
		MaxEvents:     10,
		MaxBytes:      1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateHistorySummary(accepted, missingTarget, policy, false); !errors.Is(err, ErrTrust) {
		t.Fatalf("missing checkpoint boundary 0 must return ErrTrust, got %v", err)
	}
}
