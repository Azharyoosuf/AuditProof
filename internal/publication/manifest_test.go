package publication

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/truststate"
)

func rootClone(t *testing.T, a Accepted) Accepted {
	t.Helper()
	b, e := EncodeAccepted(a)
	if e != nil {
		t.Fatal(e)
	}
	v, e := DecodeAccepted(b)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestAcceptedCanonicalSignatureAndReferenceBindings(t *testing.T) {
	f := workerTestFixtureNew(t, 0)
	a := f.genesis
	b, e := EncodeAccepted(a)
	if e != nil {
		t.Fatal(e)
	}
	for _, bad := range [][]byte{append(bytes.Clone(b), '\n'), append([]byte(`{"unknown":1,`), b[1:]...), []byte(`{}`), bytes.Repeat([]byte("x"), MaxManifestBytes+1)} {
		if _, e := DecodeAccepted(bad); e == nil {
			t.Fatal("accepted noncanonical/malformed manifest")
		}
	}
	for name, change := range map[string]func(*Accepted){
		"missingref":        func(a *Accepted) { a.References = a.References[:2] },
		"duplicateref":      func(a *Accepted) { a.References[1] = a.References[0] },
		"substituteddigest": func(a *Accepted) { a.References[0].SHA256 = strings.Repeat("f", 64) },
		"crosscontext":      func(a *Accepted) { a.References[1].Reference.TenantID = "tenant-b" },
		"nullversion":       func(a *Accepted) { a.References[1].Reference.VersionID = "null" },
		"receipttamper":     func(a *Accepted) { a.Receipt.Payload.HeadHash = "tampered" },
		"receiptid":         func(a *Accepted) { a.Receipt.Payload.EventID = "forged" },
		"checkpointsig":     func(a *Accepted) { a.State.Checkpoint.Signature = strings.Repeat("A", 86) },
		"genesisprev":       func(a *Accepted) { a.PreviousStateSHA256 = strings.Repeat("a", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := rootClone(t, a)
			change(&bad)
			if ValidateAccepted(bad) == nil {
				t.Fatal("accepted altered proof")
			}
		})
	}
	f.custody.wrongBody = true
	if VerifyAccepted(context.Background(), a, f.custody, f.worker.RetainUntil) == nil {
		t.Fatal("accepted wrong retained bytes")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(VerifyAccepted(ctx, a, f.custody, f.worker.RetainUntil), context.Canceled) {
		t.Fatal("lost cancellation")
	}
}
func TestProtectedJournalCASAndNoClobber(t *testing.T) {
	f := workerTestFixtureNew(t, 1)
	ctx := context.Background()
	j := LocalJournal{Dir: filepath.Join(rootTempDir(t), "accepted"), TenantID: "tenant-a", GenesisStateSHA256: f.worker.GenesisStateSHA256}
	if e := j.Initialize(ctx, f.genesis); e != nil {
		t.Fatal(e)
	}
	if e := j.Initialize(ctx, f.genesis); e != nil {
		t.Fatal(e)
	}
	f.worker.Journal = j
	next, e := f.worker.RunOnce(ctx)
	if e != nil {
		t.Fatal(e)
	}
	current, e := j.Current(ctx, "tenant-a")
	if e != nil {
		t.Fatal(e)
	}
	want, _ := truststate.Digest(next.State)
	got, _ := truststate.Digest(current.State)
	if got != want {
		t.Fatal("pointer not advanced")
	}
	if e = j.CompareAndSwap(ctx, "tenant-a", f.worker.GenesisStateSHA256, next); e != nil {
		t.Fatal("exact CAS replay", e)
	}
	different := rootClone(t, next)
	different.References[0].Reference.VersionID = "different-existing-version"
	if e = j.CompareAndSwap(ctx, "tenant-a", f.worker.GenesisStateSHA256, different); !errors.Is(e, ErrConflict) {
		t.Fatal("manifest reference overwrite", e)
	}
	if e = j.Initialize(ctx, f.genesis); e == nil {
		t.Fatal("bootstrap rewound pointer")
	}
	if _, e = j.Current(ctx, "tenant-b"); e == nil {
		t.Fatal("cross-tenant journal")
	}
	if e = os.Remove(filepath.Join(j.Dir, "current")); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(j.file(want), filepath.Join(j.Dir, "current")); e != nil {
		t.Fatal(e)
	}
	if _, e := j.Current(ctx, "tenant-a"); e == nil {
		t.Fatal("followed pointer symlink")
	}
}
func TestBootstrapPinsAndReadbackBeforePointer(t *testing.T) {
	f := workerTestFixtureNew(t, 0)
	ctx := context.Background()
	j := LocalJournal{Dir: filepath.Join(rootTempDir(t), "bootstrap"), TenantID: "tenant-a", GenesisStateSHA256: f.worker.GenesisStateSHA256}
	receiptSHA := f.genesis.State.Receipt.ReceiptSHA256
	if _, e := Bootstrap(ctx, j, f.custody, f.genesis.State, f.genesis.Receipt, f.policy, strings.Repeat("0", 64), receiptSHA, f.worker.RetainUntil); e == nil {
		t.Fatal("accepted wrong initial independent pin")
	}
	f.custody.wrongBody = true
	if _, e := Bootstrap(ctx, j, f.custody, f.genesis.State, f.genesis.Receipt, f.policy, f.worker.GenesisStateSHA256, receiptSHA, f.worker.RetainUntil); e == nil {
		t.Fatal("accepted failed readback")
	}
	if _, e := os.Stat(filepath.Join(j.Dir, "current")); !os.IsNotExist(e) {
		t.Fatal("promoted before readback")
	}
	f.custody.wrongBody = false
	if _, e := Bootstrap(ctx, j, f.custody, f.genesis.State, f.genesis.Receipt, f.policy, f.worker.GenesisStateSHA256, receiptSHA, f.worker.RetainUntil); e != nil {
		t.Fatal(e)
	}
	if _, e := j.Current(ctx, "tenant-a"); e != nil {
		t.Fatal(e)
	}
}
func TestProviderRejectsObservedRollbackAndOfflinePolicySubstitution(t *testing.T) {
	f := workerTestFixtureNew(t, 1)
	p := &Provider{Journal: f.journal, Custody: f.custody, Keyring: f.policy.Keyring, MinimumRetention: f.worker.RetainUntil, MaxAge: time.Minute, MaxFutureSkew: 5 * time.Second, Now: f.worker.Now}
	if view, e := p.Load(context.Background(), "tenant-a"); e != nil {
		t.Fatal(e)
	} else {
		if e := ValidateHistory(view.Accepted, f.queue.events, view.Policy, false); e != nil {
			t.Fatal(e)
		}
		if e := view.Confirm(); e != nil {
			t.Fatal(e)
		}
	}
	next, e := f.worker.RunOnce(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if view, e := p.Load(context.Background(), "tenant-a"); e != nil {
		t.Fatal(e)
	} else {
		if ValidateHistory(view.Accepted, f.queue.events, view.Policy, false) != nil || view.Confirm() != nil {
			t.Fatal("validated observation")
		}
	}
	f.journal.current = f.genesis
	if _, e = p.Load(context.Background(), "tenant-a"); e == nil {
		t.Fatal("accepted observed pointer rollback")
	}
	b := Bundle{Format: BundleFormat, TenantID: "tenant-a", Events: f.queue.events, Accepted: next}
	if e = VerifyBundle(b, "tenant-a", f.policy.Keyring, 2); e != nil {
		t.Fatal(e)
	}
	if VerifyBundle(b, "tenant-b", f.policy.Keyring, 0) == nil || VerifyBundle(b, "tenant-a", f.policy.Keyring, 3) == nil {
		t.Fatal("ignored tenant/minimum")
	}
	changed := f.policy.Keyring
	changed.Keys = append([]truststate.Key(nil), changed.Keys...)
	changed.Keys[0].PublicKey = strings.Repeat("A", 43)
	if VerifyBundle(b, "tenant-a", changed, 0) == nil {
		t.Fatal("trusted bundle's own policy")
	}
	b.Events = nil
	if VerifyBundle(b, "tenant-a", f.policy.Keyring, 0) == nil {
		t.Fatal("accepted truncated bundle")
	}
}

func rootTempDir(t *testing.T) string {
	t.Helper()
	dir, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	return dir
}

func TestWorkerIdlePointerAheadThenEventReconcilesWithoutAcknowledgingEvent(t *testing.T) {
	f := workerTestFixtureNew(t, 0)
	f.queue.failAfterPromotion = true
	if _, e := f.worker.RunOnce(context.Background()); e == nil {
		t.Fatal("missing injected ack failure")
	}
	idle := f.journal.current
	eventFixture := workerTestFixtureNew(t, 1)
	f.queue.events = eventFixture.queue.events
	f.queue.lease.Sequence = 1
	f.queue.lease.EventHash = f.queue.events[0].HashChain
	f.queue.failAfterPromotion = false
	uploads := f.custody.publishCalls
	sourceCalls := f.source.calls
	recovered, e := f.worker.RunOnce(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if !f.queue.last.IdleRecovery || recovered.State.Receipt.Sequence != 0 || f.custody.publishCalls != uploads || f.source.calls != sourceCalls {
		t.Fatal("did not reconcile the already accepted idle operation")
	}
	stateSHA := workerTestStateSHA(t, idle.State)
	f.queue.lease.StateSHA256 = stateSHA
	f.queue.lease.CheckpointSequence = 2
	f.queue.lease.CompletedSequence = 0
	f.source.result = f.signedResult(t, idle, true)
	next, e := f.worker.RunOnce(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if f.queue.last.IdleRecovery || next.State.Receipt.Sequence != 1 {
		t.Fatal("event was skipped after idle recovery")
	}
}

func TestInvalidUnconfirmedObservationDoesNotPoisonProviderFloor(t *testing.T) {
	f := workerTestFixtureNew(t, 1)
	p := &Provider{Journal: f.journal, Custody: f.custody, Keyring: f.policy.Keyring, MinimumRetention: f.worker.RetainUntil, MaxAge: time.Minute, MaxFutureSkew: 5 * time.Second, Now: f.worker.Now}
	if _, e := f.worker.RunOnce(context.Background()); e != nil {
		t.Fatal(e)
	}
	view, e := p.Load(context.Background(), "tenant-a")
	if e != nil {
		t.Fatal(e)
	}
	if ValidateHistory(view.Accepted, nil, view.Policy, true) == nil {
		t.Fatal("truncated history accepted")
	}
	// No Confirm follows failed verification. A later valid observation is usable.
	f.journal.current = f.genesis
	if _, e = p.Load(context.Background(), "tenant-a"); e != nil {
		t.Fatal("unvalidated observation advanced floor", e)
	}
}
