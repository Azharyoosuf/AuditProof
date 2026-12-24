package main

import (
	"math"
	"testing"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

func TestSignerStreamOptionsBoundsAndTargets(t *testing.T) {
	// Advance from genesis (seq 0) captures targets [0, 1] and range [1, 1].
	prev0 := truststate.State{
		Receipt:    receipts.Cursor{Sequence: 0},
		Checkpoint: proof.Checkpoint{RecordCount: 0},
	}
	opts0 := signerAdvanceStreamOptions(prev0)
	if len(opts0.PrefixTargets) != 2 || opts0.PrefixTargets[0] != 0 || opts0.PrefixTargets[1] != 1 {
		t.Fatalf("unexpected genesis targets: %+v", opts0.PrefixTargets)
	}
	if opts0.CaptureSeqFrom != 1 || opts0.CaptureSeqTo != 1 {
		t.Fatalf("unexpected genesis capture range: %d..%d", opts0.CaptureSeqFrom, opts0.CaptureSeqTo)
	}

	// Advance from seq 5 captures targets [5, 6] and range [5, 6].
	prev5 := truststate.State{
		Receipt:    receipts.Cursor{Sequence: 5},
		Checkpoint: proof.Checkpoint{RecordCount: 5},
	}
	opts5 := signerAdvanceStreamOptions(prev5)
	if len(opts5.PrefixTargets) != 2 || opts5.PrefixTargets[0] != 5 || opts5.PrefixTargets[1] != 6 {
		t.Fatalf("unexpected seq-5 targets: %+v", opts5.PrefixTargets)
	}
	if opts5.CaptureSeqFrom != 5 || opts5.CaptureSeqTo != 6 {
		t.Fatalf("unexpected seq-5 capture range: %d..%d", opts5.CaptureSeqFrom, opts5.CaptureSeqTo)
	}

	// Advance at math.MaxInt64 must not overflow seq+1.
	prevMax := truststate.State{
		Receipt:    receipts.Cursor{Sequence: math.MaxInt64},
		Checkpoint: proof.Checkpoint{RecordCount: math.MaxInt64},
	}
	optsMax := signerAdvanceStreamOptions(prevMax)
	if len(optsMax.PrefixTargets) != 1 || optsMax.PrefixTargets[0] != math.MaxInt64 {
		t.Fatalf("unexpected MaxInt64 targets: %+v", optsMax.PrefixTargets)
	}
	if optsMax.CaptureSeqFrom != math.MaxInt64 || optsMax.CaptureSeqTo != math.MaxInt64 {
		t.Fatalf("unexpected MaxInt64 capture range: %d..%d", optsMax.CaptureSeqFrom, optsMax.CaptureSeqTo)
	}

	// Retry with 1,000 receipts starting after seq 1 captures full 1,001-entry window [1..1001].
	prev1 := truststate.State{
		Receipt:    receipts.Cursor{Sequence: 1},
		Checkpoint: proof.Checkpoint{RecordCount: 1},
	}
	batch := make([]receipts.Receipt, 1000)
	for i := range batch {
		batch[i] = receipts.Receipt{Payload: receipts.Payload{EventSequence: int64(i + 2)}}
	}
	saved1000 := signer.Result{
		Receipts: batch,
		State: truststate.State{
			Receipt:    receipts.Cursor{Sequence: 1001},
			Checkpoint: proof.Checkpoint{RecordCount: 1001},
		},
	}
	retryOpts := signerRetryStreamOptions(prev1, saved1000)
	if len(retryOpts.PrefixTargets) != 2 || retryOpts.PrefixTargets[0] != 1 || retryOpts.PrefixTargets[1] != 1001 {
		t.Fatalf("unexpected retry targets: %+v", retryOpts.PrefixTargets)
	}
	if retryOpts.CaptureSeqFrom != 1 || retryOpts.CaptureSeqTo != 1001 || retryOpts.CaptureSeqTo-retryOpts.CaptureSeqFrom+1 != ledger.MaxReceiptRefEntries {
		t.Fatalf("unexpected retry capture range: %d..%d", retryOpts.CaptureSeqFrom, retryOpts.CaptureSeqTo)
	}

	// Retry with gap >= MaxReceiptRefEntries leaves capture unset so verification fails closed.
	savedTooWide := signer.Result{
		State: truststate.State{
			Receipt:    receipts.Cursor{Sequence: 1002},
			Checkpoint: proof.Checkpoint{RecordCount: 1002},
		},
	}
	wideOpts := signerRetryStreamOptions(prev1, savedTooWide)
	if wideOpts.CaptureSeqFrom != 0 || wideOpts.CaptureSeqTo != 0 {
		t.Fatalf("oversized retry range must not set capture window: %d..%d", wideOpts.CaptureSeqFrom, wideOpts.CaptureSeqTo)
	}
}
