package publication

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

// These in-memory implementations are injection points only. No fake is a
// runtime fallback, and observation counts do not model SQL admission semantics.
type workerTestQueue struct {
	events                               []ledger.Event
	lease                                ledger.PublicationLease
	claimErr, completeErr                error
	failAfterPromotion                   bool
	claims, completions, acknowledgments int
	ttl                                  time.Duration
	deadline                             time.Time
	last                                 ledger.PublicationCompletion
}

func (q *workerTestQueue) Claim(ctx context.Context, tenant, owner string, ttl time.Duration) (ledger.PublicationLease, error) {
	q.claims++
	q.ttl = ttl
	q.deadline, _ = ctx.Deadline()
	if e := ctx.Err(); e != nil {
		return ledger.PublicationLease{}, e
	}
	return q.lease, q.claimErr
}
func (q *workerTestQueue) Snapshot(ctx context.Context, _ string) ([]ledger.Event, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	events := append([]ledger.Event{}, q.events...)
	for i := range events {
		events[i].Data = bytes.Clone(events[i].Data)
	}
	return events, nil
}
func (q *workerTestQueue) Complete(ctx context.Context, lease ledger.PublicationLease, c ledger.PublicationCompletion, promote func(context.Context) error) error {
	q.completions++
	q.last = c
	if e := ctx.Err(); e != nil {
		return e
	}
	if q.completeErr != nil {
		return q.completeErr
	}
	if e := promote(ctx); e != nil {
		return e
	}
	if q.failAfterPromotion {
		return errors.New("injected acknowledgment failure")
	}
	q.acknowledgments++
	return nil
}

type workerTestJournal struct {
	current  Accepted
	failCAS  bool
	casCalls int
}

func (j *workerTestJournal) Current(ctx context.Context, _ string) (Accepted, error) {
	if e := ctx.Err(); e != nil {
		return Accepted{}, e
	}
	return j.current, nil
}
func (j *workerTestJournal) CompareAndSwap(ctx context.Context, tenant, expected string, next Accepted) error {
	j.casCalls++
	if e := ctx.Err(); e != nil {
		return e
	}
	if j.failCAS {
		return errors.New("injected promotion failure")
	}
	d, e := truststate.Digest(j.current.State)
	if e != nil {
		return e
	}
	nd, e := truststate.Digest(next.State)
	if e != nil {
		return e
	}
	if d != expected && d != nd {
		return ErrConflict
	}
	j.current = next
	return nil
}

type workerTestSource struct {
	result           signer.Result
	err              error
	calls            int
	previous, policy string
}

func (s *workerTestSource) Result(previous, policy string) (signer.Result, error) {
	s.calls++
	s.previous = previous
	s.policy = policy
	return s.result, s.err
}

type workerTestCustody struct {
	config                         vault.Config
	bodies                         map[string][]byte
	refs                           map[string]vault.Reference
	publishCalls, verifyCalls      int
	failPublishKind, failVerifySHA string
	lostResponse                   bool
	wrongBody                      bool
	wrongReference                 bool
}

func (c *workerTestCustody) Publish(ctx context.Context, a vault.Artifact, until time.Time) (vault.Reference, error) {
	c.publishCalls++
	if e := ctx.Err(); e != nil {
		return vault.Reference{}, e
	}
	if c.failPublishKind == a.Kind {
		return vault.Reference{}, vault.ErrUnavailable
	}
	key, e := vault.ObjectKey(c.config, a)
	if e != nil {
		return vault.Reference{}, e
	}
	identity := a.Kind + ":" + a.SHA256
	ref, ok := c.refs[identity]
	if !ok {
		ref = vault.Reference{Format: vault.ReferenceFormat, Region: c.config.Region, OwnerAccount: c.config.OwnerAccount, Bucket: c.config.Bucket, Key: key, VersionID: "synthetic-" + a.SHA256, TenantID: a.TenantID, Kind: a.Kind, Identity: a.Identity, SHA256: a.SHA256, RetainUntil: until, KMSKeyARN: c.config.KMSKeyARN}
		c.refs[identity] = ref
		c.bodies[ref.VersionID] = bytes.Clone(a.Bytes)
	}
	if c.lostResponse {
		c.lostResponse = false
		return vault.Reference{}, vault.ErrUnavailable
	}
	if c.wrongReference {
		ref.TenantID = "tenant-b"
	}
	return ref, nil
}
func (c *workerTestCustody) Verify(ctx context.Context, r vault.Reference, expected string, minimum time.Time) ([]byte, error) {
	c.verifyCalls++
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if expected == c.failVerifySHA {
		return nil, vault.ErrUnverified
	}
	body, ok := c.bodies[r.VersionID]
	if !ok || r.SHA256 != expected || workerSHA(body) != expected || r.RetainUntil.Before(minimum) {
		return nil, vault.ErrUnverified
	}
	if c.wrongBody {
		return []byte(`{"wrong":true}`), nil
	}
	return bytes.Clone(body), nil
}

type workerTestFixture struct {
	worker  *Worker
	queue   *workerTestQueue
	journal *workerTestJournal
	source  *workerTestSource
	custody *workerTestCustody
	private ed25519.PrivateKey
	policy  truststate.Policy
	genesis Accepted
}

func workerTestStateSHA(t *testing.T, s truststate.State) string {
	t.Helper()
	d, e := truststate.Digest(s)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func workerTestFixtureNew(t *testing.T, count int) *workerTestFixture {
	t.Helper()
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x19}, 32))
	pub := key.Public().(ed25519.PublicKey)
	domain := ledger.Domain("tenant-a")
	ring := truststate.Keyring{Format: truststate.KeyringFormat, Domain: domain, TenantID: "tenant-a", Keys: []truststate.Key{{ID: "synthetic-worker-key", PublicKey: base64.RawURLEncoding.EncodeToString(pub), Status: "active"}}}
	policy := truststate.Policy{Keyring: ring, Now: now, MaxAge: time.Minute, MaxFutureSkew: 5 * time.Second}
	receipt, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: domain, TenantID: ring.TenantID, KeyID: ring.Keys[0].ID}, key)
	if e != nil {
		t.Fatal(e)
	}
	receiptSHA, e := receipts.Digest(receipt)
	if e != nil {
		t.Fatal(e)
	}
	cp, e := auditproof.SignCheckpoint(auditproof.Checkpoint{Domain: domain, TenantID: ring.TenantID, Sequence: 1, MerkleRoot: auditproof.CalculateMerkleRoot(nil), IssuedAt: now, KeyID: ring.Keys[0].ID}, key)
	if e != nil {
		t.Fatal(e)
	}
	state, e := truststate.Bootstrap(receipt, cp, nil, policy, receiptSHA)
	if e != nil {
		t.Fatal(e)
	}
	custody := &workerTestCustody{config: vault.Config{Region: "us-east-1", OwnerAccount: "123456789012", Bucket: "synthetic-worker-vault", Prefix: "commitments", KMSKeyARN: "arn:aws:kms:us-east-1:123456789012:key/00000000-0000-4000-8000-000000000001", PublisherRole: "synthetic-publisher", VerifierRole: "synthetic-verifier", Profile: "synthetic-profile", TenantID: ring.TenantID}, bodies: map[string][]byte{}, refs: map[string]vault.Reference{}}
	retained := now.Add(24 * time.Hour)
	accepted := Accepted{Format: Format, State: state, Receipt: receipt, References: []ArtifactRef{}}
	keyringBytes, _ := truststate.EncodeKeyring(ring)
	receiptBytes, _ := receipts.Encode(receipt)
	stateBytes, _ := truststate.Encode(state)
	for _, v := range []struct {
		kind string
		body []byte
	}{{"keyring", keyringBytes}, {"receipt", receiptBytes}, {"state", stateBytes}} {
		a, e := vault.Prepare(v.kind, ring.TenantID, v.body, workerSHA(v.body))
		if e != nil {
			t.Fatal(e)
		}
		ref, e := custody.Publish(context.Background(), a, retained)
		if e != nil {
			t.Fatal(e)
		}
		accepted.References = append(accepted.References, ArtifactRef{Kind: v.kind, SHA256: a.SHA256, Reference: ref})
	}
	if e := ValidateAccepted(accepted); e != nil {
		t.Fatal("bootstrap accepted shape", e)
	}
	custody.publishCalls = 0
	custody.verifyCalls = 0
	events := []ledger.Event{}
	previous := auditproof.GenesisHash
	for i := 1; i <= count; i++ {
		event := ledger.Event{TenantID: ring.TenantID, Sequence: int64(i), ID: fmt.Sprintf("event-%d", i), Actor: "synthetic-actor", Action: "synthetic.action", Resource: "synthetic-resource", OccurredAt: now, Data: json.RawMessage(`{"x":1}`)}
		event.HashChain = auditproof.ComputeHashV2(domain, previous, event.Record().Fields...)
		previous = event.HashChain
		events = append(events, event)
	}
	queue := &workerTestQueue{events: events, lease: ledger.PublicationLease{TenantID: ring.TenantID, Owner: strings.Repeat("a", 64), Fence: 1, ExpiresAt: now.Add(10 * time.Minute)}}
	if count > 0 {
		queue.lease.Sequence = 1
		queue.lease.EventHash = events[0].HashChain
	}
	source := &workerTestSource{}
	journal := &workerTestJournal{current: accepted}
	worker := &Worker{Queue: queue, Journal: journal, Source: source, Custody: custody, TenantID: ring.TenantID, Owner: queue.lease.Owner, Keyring: ring, GenesisStateSHA256: workerTestStateSHA(t, state), RetainUntil: retained, MaxAge: policy.MaxAge, MaxFutureSkew: policy.MaxFutureSkew, Now: func() time.Time { return now }}
	fixture := &workerTestFixture{worker: worker, queue: queue, journal: journal, source: source, custody: custody, private: key, policy: policy, genesis: accepted}
	source.result = fixture.signedResult(t, accepted, count > 0)
	return fixture
}
func (f *workerTestFixture) signedResult(t *testing.T, current Accepted, event bool) signer.Result {
	t.Helper()
	additions := []receipts.Receipt{}
	cp := current.State.Checkpoint
	cp.Sequence++
	cp.IssuedAt = cp.IssuedAt.Add(time.Second)
	if event {
		seq := current.State.Receipt.Sequence + 1
		e := f.queue.events[seq-1]
		r, err := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: current.State.Domain, TenantID: current.State.TenantID, EventSequence: seq, RecordCount: seq, EventID: e.ID, HeadHash: e.HashChain, PreviousReceiptSHA256: current.State.Receipt.ReceiptSHA256, KeyID: current.State.Receipt.KeyID}, f.private)
		if err != nil {
			t.Fatal(err)
		}
		additions = append(additions, r)
		cp.RecordCount = seq
		cp.HeadHash = e.HashChain
		leaves := []string{}
		for _, e := range f.queue.events[:seq] {
			leaves = append(leaves, e.HashChain)
		}
		cp.MerkleRoot = auditproof.CalculateMerkleRoot(leaves)
	}
	cp, e := auditproof.SignCheckpoint(cp, f.private)
	if e != nil {
		t.Fatal(e)
	}
	next, e := truststate.RecoverAdvance(current.State, additions, cp, f.queue.events, f.policy)
	if e != nil {
		t.Fatal(e)
	}
	return signer.Result{Format: signer.ResultFormat, PreviousStateSHA256: workerTestStateSHA(t, current.State), Receipts: additions, State: next}
}

func TestWorkerEventPublicationAndBounds(t *testing.T) {
	f := workerTestFixtureNew(t, 2)
	before := time.Now()
	accepted, e := f.worker.RunOnce(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if accepted.State.Receipt.Sequence != 1 || accepted.State.Checkpoint.Sequence != 2 || accepted.Result == nil || len(accepted.Result.Receipts) != 1 {
		t.Fatal("event result binding")
	}
	if f.queue.acknowledgments != 1 || f.journal.casCalls != 1 || f.custody.publishCalls != 4 {
		t.Fatal("publication boundaries", f.queue.acknowledgments, f.journal.casCalls, f.custody.publishCalls)
	}
	if f.queue.ttl != 10*time.Minute || f.queue.deadline.After(before.Add(5*time.Minute+time.Second)) {
		t.Fatal("default operation bounds")
	}
	for _, r := range accepted.References {
		if !r.Reference.RetainUntil.Equal(f.worker.RetainUntil) {
			t.Fatal("rolling retention")
		}
	}
	var metadata struct {
		Format     string        `json:"format"`
		References []ArtifactRef `json:"references"`
	}
	if e = json.Unmarshal(f.queue.last.ReferencesJSON, &metadata); e != nil || metadata.Format != "auditproof-publication-references-v1" || len(metadata.References) != 4 {
		t.Fatal("completion references envelope", e)
	}
	if f.queue.last.StateSHA256 != workerTestStateSHA(t, accepted.State) || f.queue.last.ReceiptSequence != 1 {
		t.Fatal("completion identity")
	}
}
func TestWorkerIdleCarriesReceiptAndStaleFrozenTime(t *testing.T) {
	f := workerTestFixtureNew(t, 0)
	originalReceiptSHA, _ := receipts.Digest(f.genesis.Receipt)
	future := f.policy.Now.Add(2 * time.Minute)
	f.worker.Now = func() time.Time { return future }
	accepted, e := f.worker.RunOnce(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if accepted.State.Receipt != f.genesis.State.Receipt || f.custody.publishCalls != 3 {
		t.Fatal("idle republished or changed receipt")
	}
	if accepted.State.Checkpoint.IssuedAt != f.source.result.State.Checkpoint.IssuedAt {
		t.Fatal("invented checkpoint time")
	}
	var receiptRef ArtifactRef
	for _, r := range accepted.References {
		if r.Kind == "receipt" {
			receiptRef = r
		}
	}
	if receiptRef.SHA256 != originalReceiptSHA || receiptRef.Reference.VersionID != f.genesis.References[1].Reference.VersionID {
		t.Fatal("idle receipt reference changed")
	}
	policy := f.policy
	policy.Now = future
	if e = truststate.VerifyLive(accepted.State, f.queue.events, policy); e == nil {
		t.Fatal("stale frozen checkpoint reported live")
	}
}
func TestWorkerFailureBeforeCompletionPreservesPending(t *testing.T) {
	for _, phase := range []string{"publish", "readback", "promotion", "lease-lost", "lost-upload-response"} {
		t.Run(phase, func(t *testing.T) {
			f := workerTestFixtureNew(t, 1)
			old := workerTestStateSHA(t, f.genesis.State)
			switch phase {
			case "publish":
				f.custody.failPublishKind = "state"
			case "readback":
				f.custody.failVerifySHA = workerTestStateSHA(t, f.source.result.State)
			case "promotion":
				f.journal.failCAS = true
			case "lease-lost":
				f.queue.completeErr = ledger.ErrLeaseLost
			case "lost-upload-response":
				f.custody.lostResponse = true
			}
			if _, e := f.worker.RunOnce(context.Background()); e == nil {
				t.Fatal("injected failure accepted")
			}
			if f.queue.acknowledgments != 0 || workerTestStateSHA(t, f.journal.current.State) != old {
				t.Fatal("failed publication acknowledged or promoted")
			}
			if (phase == "publish" || phase == "readback" || phase == "lost-upload-response") && f.queue.completions != 0 {
				t.Fatal("cloud failure reached completion")
			}
			f.custody.failPublishKind = ""
			f.custody.failVerifySHA = ""
			f.journal.failCAS = false
			f.queue.completeErr = nil
			accepted, e := f.worker.RunOnce(context.Background())
			if e != nil {
				t.Fatal("exact retry", e)
			}
			encoded, e := signer.EncodeResult(*accepted.Result)
			if e != nil {
				t.Fatal(e)
			}
			original, e := signer.EncodeResult(f.source.result)
			if e != nil || !bytes.Equal(encoded, original) {
				t.Fatal("retry resigned result")
			}
			if f.queue.acknowledgments != 1 {
				t.Fatal("retry acknowledgement")
			}
		})
	}
}
func TestWorkerPointerAheadRecoveryReusesReferences(t *testing.T) {
	for _, idle := range []bool{false, true} {
		t.Run(fmt.Sprintf("idle=%v", idle), func(t *testing.T) {
			count := 1
			if idle {
				count = 0
			}
			f := workerTestFixtureNew(t, count)
			f.queue.failAfterPromotion = true
			if _, e := f.worker.RunOnce(context.Background()); e == nil {
				t.Fatal("injected acknowledgment loss")
			}
			promoted := f.journal.current
			encoded, e := EncodeAccepted(promoted)
			if e != nil {
				t.Fatal(e)
			}
			publishes, sources := f.custody.publishCalls, f.source.calls
			f.queue.failAfterPromotion = false
			f.source.err = errors.New("source must not be consulted during reconciliation")
			recovered, e := f.worker.RunOnce(context.Background())
			if e != nil {
				t.Fatal("pointer ahead recovery", e)
			}
			after, e := EncodeAccepted(recovered)
			if e != nil || !bytes.Equal(encoded, after) {
				t.Fatal("reconciliation altered accepted bytes")
			}
			if f.custody.publishCalls != publishes || f.source.calls != sources || f.queue.acknowledgments != 1 {
				t.Fatal("reconciliation uploaded or changed operation", f.custody.publishCalls, f.source.calls, f.queue.acknowledgments)
			}
		})
	}
}
func TestWorkerIdleAfterEventsRecoversUnacknowledgedCycle(t *testing.T) {
	f := workerTestFixtureNew(t, 1)
	eventAccepted, e := f.worker.RunOnce(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	f.queue.lease.CompletedSequence = 1
	f.queue.lease.StateSHA256 = workerTestStateSHA(t, eventAccepted.State)
	f.queue.lease.CheckpointSequence = eventAccepted.State.Checkpoint.Sequence
	f.queue.lease.Sequence = 0
	f.queue.lease.EventHash = ""
	f.source.result = f.signedResult(t, eventAccepted, false)
	f.queue.failAfterPromotion = true
	if _, e = f.worker.RunOnce(context.Background()); e == nil {
		t.Fatal("idle ack failure")
	}
	published := f.custody.publishCalls
	f.queue.failAfterPromotion = false
	f.source.err = os.ErrNotExist
	recovered, e := f.worker.RunOnce(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if recovered.State.Receipt.Sequence != 1 || recovered.State.Checkpoint.Sequence != 3 || f.custody.publishCalls != published {
		t.Fatal("idle floor reconciliation")
	}
}
func TestWorkerRejectsTamperingBeforePublication(t *testing.T) {
	mutations := map[string]func(*workerTestFixture){"tenant": func(f *workerTestFixture) { f.worker.TenantID = "tenant-b" }, "genesis-pin": func(f *workerTestFixture) { f.worker.GenesisStateSHA256 = strings.Repeat("0", 64) }, "history": func(f *workerTestFixture) { f.queue.events[0].Actor = "rewritten" }, "lease-hash": func(f *workerTestFixture) { f.queue.lease.EventHash = "v2:wrong" }, "lease-owner": func(f *workerTestFixture) { f.queue.lease.Owner = strings.Repeat("b", 64) }, "expired": func(f *workerTestFixture) { f.queue.lease.ExpiresAt = f.policy.Now }, "result-previous": func(f *workerTestFixture) { f.source.result.PreviousStateSHA256 = strings.Repeat("0", 64) }, "result-policy": func(f *workerTestFixture) { f.source.result.State.KeyringSHA256 = strings.Repeat("0", 64) }, "result-receipt": func(f *workerTestFixture) { f.source.result.Receipts = nil }, "current-ref": func(f *workerTestFixture) { f.journal.current.References[0].SHA256 = strings.Repeat("0", 64) }, "current-state": func(f *workerTestFixture) { f.journal.current.State.CheckpointSHA256 = strings.Repeat("0", 64) }, "ack-floor": func(f *workerTestFixture) { f.queue.lease.CompletedSequence = 1 }, "cp-floor": func(f *workerTestFixture) {
		f.queue.lease.StateSHA256 = workerTestStateSHA(t, f.genesis.State)
		f.queue.lease.CheckpointSequence = 2
	}, "snapshot-count": func(f *workerTestFixture) { f.queue.events = make([]ledger.Event, 10001) }, "snapshot-bytes": func(f *workerTestFixture) { f.queue.events[0].Data = make([]byte, (16<<20)+1) }}
	for name, change := range mutations {
		t.Run(name, func(t *testing.T) {
			f := workerTestFixtureNew(t, 1)
			change(f)
			if _, e := f.worker.RunOnce(context.Background()); e == nil {
				t.Fatal("tampered input accepted")
			}
			if f.custody.publishCalls != 0 || f.queue.completions != 0 {
				t.Fatal("invalid input caused external acceptance")
			}
		})
	}
}
func TestWorkerRejectsPublishedReferenceOrReadbackMismatch(t *testing.T) {
	for _, wrong := range []string{"reference", "body"} {
		t.Run(wrong, func(t *testing.T) {
			f := workerTestFixtureNew(t, 1)
			if wrong == "reference" {
				f.custody.wrongReference = true
			} else {
				f.custody.wrongBody = true
			}
			if _, e := f.worker.RunOnce(context.Background()); e == nil {
				t.Fatal("invalid readback accepted")
			}
			if f.queue.completions != 0 {
				t.Fatal("unverified artifact acknowledged")
			}
		})
	}
}
func TestWorkerPendingCancellationAndConfiguration(t *testing.T) {
	f := workerTestFixtureNew(t, 1)
	f.source.err = os.ErrNotExist
	if _, e := f.worker.RunOnce(context.Background()); !errors.Is(e, ErrPending) {
		t.Fatal("missing frozen result", e)
	}
	if f.custody.publishCalls != 0 || f.queue.completions != 0 {
		t.Fatal("pending result changed acceptance")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	before := f.queue.claims
	if _, e := f.worker.RunOnce(cancelled); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if f.queue.claims != before {
		t.Fatal("cancelled worker claimed lease")
	}
	for _, ttl := range []time.Duration{time.Second, 16 * time.Minute} {
		f.worker.LeaseTTL = ttl
		if _, e := f.worker.RunOnce(context.Background()); !errors.Is(e, ErrInvalid) {
			t.Fatal("invalid TTL", e)
		}
	}
	f.worker.LeaseTTL = 0
	f.queue.claimErr = ledger.ErrLeaseBusy
	if _, e := f.worker.RunOnce(context.Background()); !errors.Is(e, ledger.ErrLeaseBusy) {
		t.Fatal("busy lease", e)
	}
}

func TestWorkerRefusesDatabaseRollbackBeyondOneOperation(t *testing.T) {
	f := workerTestFixtureNew(t, 2)
	first, e := f.worker.RunOnce(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	f.queue.lease.CompletedSequence = 1
	f.queue.lease.StateSHA256 = workerTestStateSHA(t, first.State)
	f.queue.lease.CheckpointSequence = first.State.Checkpoint.Sequence
	f.queue.lease.Sequence = 2
	f.queue.lease.EventHash = f.queue.events[1].HashChain
	f.source.result = f.signedResult(t, first, true)
	if _, e = f.worker.RunOnce(context.Background()); e != nil {
		t.Fatal(e)
	}
	// SQL was restored past two accepted publications. The worker must not skip
	// the first missing task or decrement its accounting based on latest trust.
	f.queue.lease.CompletedSequence = 0
	f.queue.lease.StateSHA256 = ""
	f.queue.lease.CheckpointSequence = 0
	f.queue.lease.Sequence = 1
	f.queue.lease.EventHash = f.queue.events[0].HashChain
	publications, sources, completions := f.custody.publishCalls, f.source.calls, f.queue.completions
	if _, e = f.worker.RunOnce(context.Background()); !errors.Is(e, ErrTrust) {
		t.Fatal("multi-operation rollback accepted", e)
	}
	if f.custody.publishCalls != publications || f.source.calls != sources || f.queue.completions != completions {
		t.Fatal("rollback performed new work")
	}
}

func TestWorkerRejectsSelfConsistentAcceptedPrefixRewrite(t *testing.T) {
	f := workerTestFixtureNew(t, 2)
	accepted, e := f.worker.RunOnce(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	f.queue.lease.CompletedSequence = 1
	f.queue.lease.StateSHA256 = workerTestStateSHA(t, accepted.State)
	f.queue.lease.CheckpointSequence = 2
	f.queue.lease.Sequence = 2
	f.queue.events[0].Actor = "self-consistent-replacement"
	previous := auditproof.GenesisHash
	for i := range f.queue.events {
		f.queue.events[i].HashChain = auditproof.ComputeHashV2(ledger.Domain(f.worker.TenantID), previous, f.queue.events[i].Record().Fields...)
		previous = f.queue.events[i].HashChain
	}
	f.queue.lease.EventHash = f.queue.events[1].HashChain
	if e = ledger.VerifyEvents(f.worker.TenantID, f.queue.events); e != nil {
		t.Fatal("rewritten chain must pass internal consistency", e)
	}
	published, sources := f.custody.publishCalls, f.source.calls
	if _, e = f.worker.RunOnce(context.Background()); !errors.Is(e, ErrTrust) {
		t.Fatal("self-consistent rewrite accepted", e)
	}
	if f.custody.publishCalls != published || f.source.calls != sources {
		t.Fatal("rewrite caused signing-result/cloud work")
	}
}

func TestWorkerReconciliationCannotRebindPinnedPolicy(t *testing.T) {
	f := workerTestFixtureNew(t, 1)
	f.queue.failAfterPromotion = true
	if _, e := f.worker.RunOnce(context.Background()); e == nil {
		t.Fatal("ack failure")
	}
	f.queue.failAfterPromotion = false
	old := f.worker.Keyring.Keys[0]
	old.Status = "retired"
	old.LastSequence = 1
	replacement := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x22}, 32)).Public().(ed25519.PublicKey)
	f.worker.Keyring.Keys = []truststate.Key{old, {ID: "synthetic-new-policy", PublicKey: base64.RawURLEncoding.EncodeToString(replacement), Status: "active", FirstSequence: 2}}
	published, sources, completed := f.custody.publishCalls, f.source.calls, f.queue.completions
	if _, e := f.worker.RunOnce(context.Background()); !errors.Is(e, ErrTrust) {
		t.Fatal("reconciled old pending policy under replacement policy", e)
	}
	if f.custody.publishCalls != published || f.source.calls != sources || f.queue.completions != completed {
		t.Fatal("policy mismatch altered publication")
	}
}
