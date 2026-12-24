package publication

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"sort"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

func workerSHA(body []byte) string { sum := sha256.Sum256(body); return hex.EncodeToString(sum[:]) }
func workerDigest(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && hex.EncodeToString(b) == s
}
func workerFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, vault.ErrConflict) || errors.Is(err, signer.ErrConflict) {
		return ErrConflict
	}
	return ErrTrust
}
func (w *Worker) configuration() (truststate.Policy, time.Duration, error) {
	if w == nil || w.Queue == nil || w.Journal == nil || w.Source == nil || w.Custody == nil || ledger.ValidateTenant(w.TenantID) != nil || len(w.Owner) != 64 || w.Keyring.TenantID != w.TenantID || w.MaxAge <= 0 || w.MaxFutureSkew < 0 || !workerDigest(w.GenesisStateSHA256) {
		return truststate.Policy{}, 0, ErrInvalid
	}
	for _, r := range w.Owner {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return truststate.Policy{}, 0, ErrInvalid
		}
	}
	if _, e := truststate.EncodeKeyring(w.Keyring); e != nil {
		return truststate.Policy{}, 0, ErrInvalid
	}
	now := time.Now()
	if w.Now != nil {
		now = w.Now()
	}
	if now.IsZero() || w.RetainUntil.Location() != time.UTC || w.RetainUntil.Nanosecond() != 0 || !w.RetainUntil.After(now) {
		return truststate.Policy{}, 0, ErrInvalid
	}
	ttl := w.LeaseTTL
	if ttl == 0 {
		ttl = 10 * time.Minute
	}
	if ttl < 30*time.Second || ttl > 15*time.Minute {
		return truststate.Policy{}, 0, ErrInvalid
	}
	return truststate.Policy{Keyring: w.Keyring, Now: now, MaxAge: w.MaxAge, MaxFutureSkew: w.MaxFutureSkew}, ttl, nil
}
func (w *Worker) snapshot(ctx context.Context) ([]ledger.Event, error) {
	events, e := w.Queue.Snapshot(ctx, w.TenantID)
	if e != nil {
		return nil, e
	}
	if len(events) > 10000 {
		return nil, ErrTrust
	}
	remaining := 16 << 20
	for _, event := range events {
		for _, n := range []int{len(event.TenantID), len(event.ID), len(event.Actor), len(event.Action), len(event.Resource), len(event.Data), len(event.HashChain)} {
			if n > remaining {
				return nil, ErrTrust
			}
			remaining -= n
		}
	}
	return events, nil
}

type streamQueue interface {
	StreamVerify(context.Context, string, ledger.StreamOptions) (ledger.HistorySummary, error)
}

func (w *Worker) streamSummary(ctx context.Context, opts ledger.StreamOptions) (ledger.HistorySummary, error) {
	if sq, ok := w.Queue.(streamQueue); ok {
		summary, err := sq.StreamVerify(ctx, w.TenantID, opts)
		if err != nil {
			if errors.Is(err, ledger.ErrSnapshotLimit) || errors.Is(err, ledger.ErrIntegrity) {
				return ledger.HistorySummary{}, ErrTrust
			}
			return ledger.HistorySummary{}, err
		}
		return summary, nil
	}
	events, e := w.snapshot(ctx)
	if e != nil {
		return ledger.HistorySummary{}, e
	}
	summary, e := ledger.SummarizeEvents(w.TenantID, events, opts)
	if e != nil {
		return ledger.HistorySummary{}, ErrTrust
	}
	return summary, nil
}
func workerStreamOptions(lease ledger.PublicationLease, current Accepted) ledger.StreamOptions {
	opts := ledger.StreamOptions{
		MaxEvents: ledger.DefaultStreamMaxEvents,
		MaxBytes:  ledger.DefaultStreamMaxBytes,
	}
	addTarget := func(t int64) {
		if t >= 0 && len(opts.PrefixTargets) < ledger.MaxPrefixTargets {
			opts.PrefixTargets = append(opts.PrefixTargets, t)
		}
	}
	var seqs []int64
	addSeq := func(seq int64) {
		if seq > 0 {
			seqs = append(seqs, seq)
		}
	}
	addTarget(current.State.Checkpoint.RecordCount)
	addSeq(current.State.Receipt.Sequence)
	if lease.Sequence > 0 {
		addTarget(lease.Sequence)
		addSeq(lease.Sequence)
	}
	if len(seqs) > 0 {
		minSeq, maxSeq := seqs[0], seqs[0]
		for _, seq := range seqs[1:] {
			if seq < minSeq {
				minSeq = seq
			}
			if seq > maxSeq {
				maxSeq = seq
			}
		}
		if maxSeq-minSeq < ledger.MaxReceiptRefEntries {
			opts.CaptureSeqFrom = minSeq
			opts.CaptureSeqTo = maxSeq
		}
	}
	return opts
}
func matchingLeaseSummary(lease ledger.PublicationLease, summary ledger.HistorySummary, tenant, owner string, now time.Time) error {
	if !summary.IsSealed() || summary.TenantID() != tenant || lease.TenantID != tenant || lease.Owner != owner || lease.Fence <= 0 || lease.Sequence < 0 || lease.ExpiresAt.IsZero() || !lease.ExpiresAt.After(now) {
		return ErrTrust
	}
	if lease.Sequence == 0 {
		if lease.EventHash != "" {
			return ErrTrust
		}
		return nil
	}
	if lease.Sequence > summary.VerifiedCount() {
		return ErrTrust
	}
	ref, ok := summary.EventRef(lease.Sequence)
	if !ok || ref.TenantID != tenant || ref.Sequence != lease.Sequence || ref.HashChain != lease.EventHash {
		return ErrTrust
	}
	return nil
}
func receiptForLeaseSummary(lease ledger.PublicationLease, r signer.Result, summary ledger.HistorySummary) error {
	if !summary.IsSealed() || summary.TenantID() != lease.TenantID {
		return ErrTrust
	}
	if lease.Sequence == 0 {
		if len(r.Receipts) != 0 || r.State.Receipt.Sequence != summary.VerifiedCount() {
			return ErrTrust
		}
		return nil
	}
	if len(r.Receipts) != 1 {
		return ErrTrust
	}
	p := r.Receipts[0].Payload
	ref, ok := summary.EventRef(lease.Sequence)
	if !ok || ref.TenantID != lease.TenantID || ref.Sequence != lease.Sequence || ref.HashChain != lease.EventHash || p.EventSequence != lease.Sequence || p.RecordCount != lease.Sequence || p.HeadHash != lease.EventHash || p.EventID != ref.ID {
		return ErrTrust
	}
	return nil
}
func (w *Worker) complete(ctx context.Context, lease ledger.PublicationLease, next Accepted) error {
	stateSHA, e := truststate.Digest(next.State)
	if e != nil {
		return ErrTrust
	}
	references, e := json.Marshal(struct {
		Format     string        `json:"format"`
		References []ArtifactRef `json:"references"`
	}{"auditproof-publication-references-v1", next.References})
	if e != nil || len(references) > 64<<10 {
		return ErrTrust
	}
	completion := ledger.PublicationCompletion{PreviousStateSHA256: next.PreviousStateSHA256, StateSHA256: stateSHA, ReceiptSequence: next.State.Receipt.Sequence, CheckpointSequence: next.State.Checkpoint.Sequence, ReferencesJSON: references, IdleRecovery: lease.Sequence > 0 && next.State.Receipt.Sequence == lease.CompletedSequence && next.Result != nil && len(next.Result.Receipts) == 0}
	return w.Queue.Complete(ctx, lease, completion, func(promoteCtx context.Context) error {
		return w.Journal.CompareAndSwap(promoteCtx, w.TenantID, next.PreviousStateSHA256, next)
	})
}

// RunOnce performs one leased event publication or idle renewal. It never reads
// signing keys or creates signing timestamps. Durable publication is historical:
// a stale frozen checkpoint can be retained/recovered, while live API acceptance
// remains separately subject to freshness verification.
func (w *Worker) RunOnce(ctx context.Context) (result Accepted, err error) {
	policy, ttl, e := w.configuration()
	if e != nil {
		return Accepted{}, e
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if e = ctx.Err(); e != nil {
		return Accepted{}, e
	}
	lease, e := w.Queue.Claim(ctx, w.TenantID, w.Owner, ttl)
	if e != nil {
		return Accepted{}, e
	}
	// Failed/pending work releases only this generation. A crash still relies on
	// expiry; no cloud call is made by this bounded best-effort cleanup.
	defer func() {
		if err == nil {
			return
		}
		if releaser, ok := w.Queue.(interface {
			Release(context.Context, ledger.PublicationLease) error
		}); ok {
			releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			if releaseErr := releaser.Release(releaseCtx, lease); releaseErr != nil && !errors.Is(releaseErr, ledger.ErrLeaseLost) {
				err = errors.Join(err, releaseErr)
			}
		}
	}()

	current, currentErr := w.Journal.Current(ctx, w.TenantID)
	if currentErr != nil {
		return Accepted{}, workerFailure(ctx, currentErr)
	}
	if e = ValidateAccepted(current); e != nil || current.State.TenantID != w.TenantID {
		return Accepted{}, ErrTrust
	}
	summary, e := w.streamSummary(ctx, workerStreamOptions(lease, current))
	if e != nil {
		return Accepted{}, e
	}
	if e = matchingLeaseSummary(lease, summary, w.TenantID, w.Owner, policy.Now); e != nil {
		return Accepted{}, e
	}
	if e = ValidateHistorySummary(current, summary, policy, false); e != nil {
		return Accepted{}, ErrTrust
	}
	if e = VerifyAccepted(ctx, current, w.Custody, w.RetainUntil); e != nil {
		return Accepted{}, workerFailure(ctx, e)
	}
	previous, e := truststate.Digest(current.State)
	if e != nil {
		return Accepted{}, ErrTrust
	}
	policySHA, e := truststate.KeyringDigest(policy.Keyring)
	if e != nil {
		return Accepted{}, ErrInvalid
	}
	// SQL's operational acknowledgment floor never authenticates trust. It only
	// identifies an exact interrupted operation relative to independent genesis.
	floor := lease.StateSHA256
	floorCycle := lease.CheckpointSequence
	if floor == "" {
		if lease.CompletedSequence != 0 || floorCycle != 0 {
			return Accepted{}, ErrTrust
		}
		floor = w.GenesisStateSHA256
		floorCycle = 1
	} else if !workerDigest(floor) || floorCycle < 1 {
		return Accepted{}, ErrTrust
	}
	if lease.CompletedSequence < 0 || lease.CompletedSequence > summary.VerifiedCount() || floorCycle == math.MaxInt64 {
		return Accepted{}, ErrTrust
	}
	if lease.Sequence > 0 && (lease.CompletedSequence == math.MaxInt64 || lease.Sequence != lease.CompletedSequence+1) {
		return Accepted{}, ErrTrust
	}
	if previous != floor {
		if current.PreviousStateSHA256 != floor || current.Result == nil || current.Result.PreviousStateSHA256 != floor || current.State.KeyringSHA256 != policySHA || current.State.Checkpoint.Sequence != floorCycle+1 {
			return Accepted{}, ErrTrust
		}
		if len(current.Result.Receipts) == 0 {
			// An already accepted idle CAS can precede a newly appended event. Reconcile
			// only that checkpoint under the new lease; SQL leaves event work pending.
			if current.State.Receipt.Sequence != lease.CompletedSequence {
				return Accepted{}, ErrTrust
			}
		} else if receiptForLeaseSummary(lease, *current.Result, summary) != nil || current.State.Receipt.Sequence != lease.Sequence {
			return Accepted{}, ErrTrust
		}
		if e = w.complete(ctx, lease, current); e != nil {
			return Accepted{}, e
		}
		return current, nil
	}
	if current.State.Receipt.Sequence != lease.CompletedSequence || current.State.Checkpoint.Sequence != floorCycle {
		return Accepted{}, ErrTrust
	}
	if lease.Sequence == 0 && current.State.Receipt.Sequence != summary.VerifiedCount() {
		return Accepted{}, ErrTrust
	}
	frozen, frozenErr := w.Source.Result(previous, policySHA)
	if frozenErr != nil {
		if errors.Is(frozenErr, os.ErrNotExist) || errors.Is(frozenErr, signer.ErrMissing) {
			return Accepted{}, ErrPending
		}
		return Accepted{}, workerFailure(ctx, frozenErr)
	}
	// Round-trip the frozen canonical result before use, isolating caller-owned
	// slices and rejecting any nonversioned or oversized result representation.
	frozenBytes, e := signer.EncodeResult(frozen)
	if e != nil {
		return Accepted{}, ErrTrust
	}
	frozen, e = signer.DecodeResult(frozenBytes)
	if e != nil || frozen.PreviousStateSHA256 != previous || frozen.State.KeyringSHA256 != policySHA {
		return Accepted{}, ErrTrust
	}
	if e = receiptForLeaseSummary(lease, frozen, summary); e != nil {
		return Accepted{}, e
	}
	recovered, e := truststate.RecoverAdvanceStream(current.State, frozen.Receipts, frozen.State.Checkpoint, summary, policy)
	if e != nil {
		return Accepted{}, ErrTrust
	}
	recoveredBytes, e := truststate.Encode(recovered)
	if e != nil {
		return Accepted{}, ErrTrust
	}
	stateBytes, e := truststate.Encode(frozen.State)
	if e != nil || !bytes.Equal(recoveredBytes, stateBytes) {
		return Accepted{}, ErrTrust
	}
	if current.State.Checkpoint.Sequence == math.MaxInt64 || frozen.State.Checkpoint.Sequence != current.State.Checkpoint.Sequence+1 || workerSHA(stateBytes) == previous {
		return Accepted{}, ErrTrust
	}
	receipt := current.Receipt
	if len(frozen.Receipts) == 1 {
		receipt = frozen.Receipts[0]
	}
	next := Accepted{Format: Format, PreviousStateSHA256: previous, State: frozen.State, Receipt: receipt, Result: &frozen, References: []ArtifactRef{}}
	keyringBytes, e := truststate.EncodeKeyring(policy.Keyring)
	if e != nil {
		return Accepted{}, ErrTrust
	}
	receiptBytes, e := receipts.Encode(receipt)
	if e != nil {
		return Accepted{}, ErrTrust
	}
	for _, item := range []struct {
		kind string
		body []byte
	}{{"result", frozenBytes}, {"keyring", keyringBytes}, {"receipt", receiptBytes}, {"state", stateBytes}} {
		if item.kind == "receipt" && len(frozen.Receipts) == 0 {
			found := false
			for _, reference := range current.References {
				if reference.Kind == "receipt" {
					next.References = append(next.References, reference)
					found = true
					break
				}
			}
			if !found {
				return Accepted{}, ErrTrust
			}
			continue
		}
		artifact, e := vault.Prepare(item.kind, w.TenantID, item.body, workerSHA(item.body))
		if e != nil {
			return Accepted{}, ErrTrust
		}
		reference, e := w.Custody.Publish(ctx, artifact, w.RetainUntil)
		if e != nil {
			return Accepted{}, workerFailure(ctx, e)
		}
		body, e := w.Custody.Verify(ctx, reference, artifact.SHA256, w.RetainUntil)
		if e != nil {
			return Accepted{}, workerFailure(ctx, e)
		}
		if !bytes.Equal(body, item.body) {
			return Accepted{}, ErrTrust
		}
		next.References = append(next.References, ArtifactRef{Kind: item.kind, SHA256: artifact.SHA256, Reference: reference})
	}
	sort.Slice(next.References, func(i, j int) bool { return next.References[i].Kind < next.References[j].Kind })
	if e = ValidateAccepted(next); e != nil {
		return Accepted{}, ErrTrust
	}
	if e = ValidateHistorySummary(next, summary, policy, false); e != nil {
		return Accepted{}, ErrTrust
	}
	if e = VerifyAccepted(ctx, next, w.Custody, w.RetainUntil); e != nil {
		return Accepted{}, workerFailure(ctx, e)
	}
	if e = w.complete(ctx, lease, next); e != nil {
		return Accepted{}, e
	}
	return next, nil
}
