package publication

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/azharyoosuf/auditproof/internal/signer"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/vault"
	"io"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/truststate"
)

type shortStreamWriter struct{}

func (shortStreamWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestStreamBundleRoundtripAndRejections(t *testing.T) {
	for _, n := range []int{0, 1} {
		t.Run(string(rune('0'+n)), func(t *testing.T) {
			f := workerTestFixtureNew(t, n)
			a := f.genesis
			if n > 0 {
				var err error
				a, err = f.worker.RunOnce(context.Background())
				if err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			e, err := NewStreamEncoder(context.Background(), &out, a, "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits())
			if err != nil {
				t.Fatal(err)
			}
			for _, event := range f.queue.events {
				if err = e.WriteEvent(event); err != nil {
					t.Fatal(err)
				}
			}
			if err = e.Finish(); err != nil {
				t.Fatal(err)
			}
			if err = e.Finish(); err == nil {
				t.Fatal("second finish succeeded")
			}
			raw := bytes.Clone(out.Bytes())
			verify := func(b []byte, ring truststate.Keyring, min int64, l StreamLimits) error {
				_, err := VerifyStream(context.Background(), bytes.NewReader(b), "tenant-a", ring, min, l)
				return err
			}
			if count, err := VerifyStream(context.Background(), bytes.NewReader(raw), "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits()); err != nil || count != int64(n) {
				t.Fatalf("roundtrip %d: %v", count, err)
			}
			for name, b := range map[string][]byte{
				"missingLF":      raw[:len(raw)-1],
				"missingTrailer": raw[:bytes.LastIndex(raw[:len(raw)-1], []byte{'\n'})+1],
				"trailing":       append(bytes.Clone(raw), 'x'),
				"duplicate":      bytes.Replace(raw, []byte(`"record_type":"header"`), []byte(`"record_type":"header","record_type":"header"`), 1),
				"unknown":        bytes.Replace(raw, []byte(`"record_type":"header"`), []byte(`"extra":1,"record_type":"header"`), 1),
				"format":         bytes.Replace(raw, []byte(StreamBundleFormat), []byte("future-format"), 1),
				"digest":         bytes.Replace(raw, []byte(`"stream_sha256":"`), []byte(`"stream_sha256":"0`), 1),
				"noncanonical":   append([]byte{' '}, raw...),
			} {
				t.Run(name, func(t *testing.T) {
					if verify(b, f.policy.Keyring, 1, DefaultStreamLimits()) == nil {
						t.Fatal("accepted invalid stream")
					}
				})
			}
			if verify(raw, f.policy.Keyring, a.State.Checkpoint.Sequence+1, DefaultStreamLimits()) == nil {
				t.Fatal("ignored floor")
			}
			if verify(raw, truststate.Keyring{}, 1, DefaultStreamLimits()) == nil {
				t.Fatal("self trusted header")
			}
			limits := DefaultStreamLimits()
			limits.MaxBytes = int64(len(raw) - 1)
			if verify(raw, f.policy.Keyring, 1, limits) == nil {
				t.Fatal("ignored byte cap")
			}
			limits.MaxBytes = int64(len(raw))
			if verify(raw, f.policy.Keyring, 1, limits) != nil {
				t.Fatal("exact byte cap")
			}
		})
	}
}

func TestStreamEncoderFailureIsTerminal(t *testing.T) {
	f := workerTestFixtureNew(t, 1)
	a, err := f.worker.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = NewStreamEncoder(context.Background(), shortStreamWriter{}, a, "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits()); err != io.ErrShortWrite {
		t.Fatalf("short write: %v", err)
	}
	var out bytes.Buffer
	e, err := NewStreamEncoder(context.Background(), &out, a, "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits())
	if err != nil {
		t.Fatal(err)
	}
	bad := f.queue.events[0]
	bad.Data = []byte(`{"x":1,"x":1}`)
	if e.WriteEvent(bad) == nil || e.Finish() == nil || strings.Contains(out.String(), `"trailer"`) {
		t.Fatal("failed event emitted trailer")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = NewStreamEncoder(ctx, &out, a, "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits()); err != context.Canceled {
		t.Fatal("ignored cancellation")
	}
}

// headerBoundaryReader invokes mutation only once header authentication has
// completed and the verifier requests the next record.
type headerBoundaryReader struct {
	header, rest []byte
	mutate       func()
}

func (r *headerBoundaryReader) Read(p []byte) (int, error) {
	if len(r.header) > 0 {
		n := copy(p, r.header)
		r.header = r.header[n:]
		return n, nil
	}
	if r.mutate != nil {
		r.mutate()
		r.mutate = nil
	}
	if len(r.rest) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.rest)
	r.rest = r.rest[n:]
	return n, nil
}

func TestVerifyStreamFreezesCallerKeyring(t *testing.T) {
	f := workerTestFixtureNew(t, 0)
	var out bytes.Buffer
	e, err := NewStreamEncoder(context.Background(), &out, f.genesis, "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits())
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Finish(); err != nil {
		t.Fatal(err)
	}
	raw := out.Bytes()
	boundary := bytes.IndexByte(raw, '\n') + 1
	ring := f.policy.Keyring
	called := false
	reader := &headerBoundaryReader{header: raw[:boundary], rest: raw[boundary:], mutate: func() { called = true; ring.Keys[0].PublicKey = "mutated-after-header-authentication" }}
	if _, err = VerifyStream(context.Background(), reader, "tenant-a", ring, 1, DefaultStreamLimits()); err != nil {
		t.Fatalf("caller mutation changed frozen trust: %v", err)
	}
	if !called {
		t.Fatal("mutation callback did not run")
	}
}

func TestStreamAuthenticInconsistentCommitments(t *testing.T) {
	for _, scenario := range []string{"root", "head", "count", "receiptEventID"} {
		t.Run(scenario, func(t *testing.T) {
			f := workerTestFixtureNew(t, 2)
			accepted, err := f.worker.RunOnce(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			a := rootClone(t, accepted)
			cp := a.State.Checkpoint
			payload := a.Receipt.Payload
			switch scenario {
			case "root":
				cp.MerkleRoot = proof.CalculateMerkleRoot(nil)
			case "head":
				cp.HeadHash = f.queue.events[1].HashChain
				payload.HeadHash = cp.HeadHash
			case "count":
				cp.RecordCount = 2
				cp.HeadHash = f.queue.events[1].HashChain
				cp.MerkleRoot = proof.CalculateMerkleRoot([]string{f.queue.events[0].HashChain, f.queue.events[1].HashChain})
				payload.RecordCount = 2
				payload.EventSequence = 2
				payload.HeadHash = cp.HeadHash
				payload.EventID = f.queue.events[1].ID
			case "receiptEventID":
				payload.EventID = "signed-but-wrong-event-id"
			}
			a = testResignStreamAccepted(t, f, a, cp, payload)
			pub := f.private.Public().(ed25519.PublicKey)
			if proof.VerifyCheckpoint(a.State.Checkpoint, pub) != nil || receipts.Verify(a.Receipt, pub, receipts.Policy{TenantID: "tenant-a", Domain: a.State.Domain, KeyID: payload.KeyID}) != nil {
				t.Fatal("test commitment signature invalid")
			}
			var out bytes.Buffer
			encoder, err := NewStreamEncoder(context.Background(), &out, a, "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits())
			if err != nil {
				t.Fatal("authentic header rejected before history", err)
			}
			if err = encoder.WriteEvent(f.queue.events[0]); err != nil {
				t.Fatal(err)
			}
			if err = encoder.Finish(); err == nil {
				t.Fatal("signed inconsistent history got trailer")
			}
			if bytes.Contains(out.Bytes(), []byte(`"record_type":"trailer"`)) {
				t.Fatal("error emitted trailer")
			}
			// Build complete framing independently so decoder rejection cannot depend
			// merely on the production encoder refusing to emit a trailer.
			raw := testStreamWire(t, a, f.queue.events[:1])
			if count, err := VerifyStream(context.Background(), bytes.NewReader(raw), "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits()); err == nil || count != 0 {
				t.Fatal("signed inconsistent stream verified", count, err)
			}
		})
	}
}

func testStreamWire(t *testing.T, a Accepted, events []ledger.Event) []byte {
	t.Helper()
	var out bytes.Buffer
	line := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(b)
		out.WriteByte('\n')
	}
	line(streamHeader{"header", StreamBundleFormat, "tenant-a", a.State.Checkpoint.RecordCount, a})
	for _, event := range events {
		line(streamEvent{"event", event.Sequence, event})
	}
	sum := sha256.Sum256(out.Bytes())
	line(streamTrailer{"trailer", int64(len(events)), hex.EncodeToString(sum[:])})
	return out.Bytes()
}

func testResignStreamAccepted(t *testing.T, f *workerTestFixture, a Accepted, cp proof.Checkpoint, payload receipts.Payload) Accepted {
	t.Helper()
	cp, err := proof.SignCheckpoint(cp, f.private)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := receipts.Sign(payload, f.private)
	if err != nil {
		t.Fatal(err)
	}
	a.Receipt = receipt
	a.State.Checkpoint = cp
	a.State.CheckpointSHA256, err = truststate.CheckpointDigest(cp)
	if err != nil {
		t.Fatal(err)
	}
	a.State.Receipt.Sequence = payload.EventSequence
	a.State.Receipt.HeadHash = payload.HeadHash
	a.State.Receipt.ReceiptSHA256, err = receipts.Digest(receipt)
	if err != nil {
		t.Fatal(err)
	}
	a.Result.State = a.State
	a.Result.Receipts = []receipts.Receipt{receipt}
	bodies, err := Artifacts(a)
	if err != nil {
		t.Fatal(err)
	}
	a.References = nil
	for _, kind := range []string{"state", "keyring", "receipt", "result"} {
		artifact, err := vault.Prepare(kind, "tenant-a", bodies[kind], digest(bodies[kind]))
		if err != nil {
			t.Fatal(err)
		}
		ref, err := f.custody.Publish(context.Background(), artifact, f.worker.RetainUntil)
		if err != nil {
			t.Fatal(err)
		}
		a.References = append(a.References, ArtifactRef{Kind: kind, SHA256: artifact.SHA256, Reference: ref})
	}
	if err = ValidateAccepted(a); err != nil {
		t.Fatal("test commitment not structurally accepted", err)
	}
	return a
}

func TestStreamBundleBeyondLegacyEncodedLimit(t *testing.T) {
	// This is a bounded acceptance case, not a memory or throughput benchmark.
	// Sign the final commitment once; do not build every intermediate prefix.
	f := workerTestFixtureNew(t, 140)
	previous := proof.GenesisHash
	hashes := make([]string, 0, len(f.queue.events))
	for i := range f.queue.events {
		event := &f.queue.events[i]
		event.Data = []byte(`{"padding":"` + strings.Repeat("a", ledger.MaxDataBytes-len(`{"padding":""}`)) + `"}`)
		event.HashChain = proof.ComputeHashV2(ledger.Domain("tenant-a"), previous, event.Record().Fields...)
		previous = event.HashChain
		hashes = append(hashes, event.HashChain)
	}
	a := rootClone(t, f.genesis)
	a.PreviousStateSHA256 = workerTestStateSHA(t, f.genesis.State)
	a.Result = &signer.Result{Format: signer.ResultFormat, PreviousStateSHA256: a.PreviousStateSHA256}
	last := f.queue.events[len(f.queue.events)-1]
	cp := a.State.Checkpoint
	cp.Sequence++
	cp.RecordCount = last.Sequence
	cp.HeadHash = last.HashChain
	cp.MerkleRoot = proof.CalculateMerkleRoot(hashes)
	payload := a.Receipt.Payload
	payload.EventSequence = last.Sequence
	payload.RecordCount = last.Sequence
	payload.EventID = last.ID
	payload.HeadHash = last.HashChain
	payload.PreviousReceiptSHA256 = a.State.Receipt.ReceiptSHA256
	a = testResignStreamAccepted(t, f, a, cp, payload)
	if err := VerifyBundle(Bundle{Format: BundleFormat, TenantID: "tenant-a", Events: f.queue.events, Accepted: a}, "tenant-a", f.policy.Keyring, 1); err != nil {
		t.Fatal("signed final commitment", err)
	}
	if _, err := EncodeBundle(Bundle{Format: BundleFormat, TenantID: "tenant-a", Events: f.queue.events, Accepted: a}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("legacy encoded limit: %v", err)
	}
	var out bytes.Buffer
	encoder, err := NewStreamEncoder(context.Background(), &out, a, "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits())
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range f.queue.events {
		if err = encoder.WriteEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	if err = encoder.Finish(); err != nil {
		t.Fatal(err)
	}
	if out.Len() <= MaxBundleBytes {
		t.Fatal("test did not exceed legacy limit")
	}
	count, err := VerifyStream(context.Background(), bytes.NewReader(out.Bytes()), "tenant-a", f.policy.Keyring, 1, DefaultStreamLimits())
	if err != nil || count != int64(len(f.queue.events)) {
		t.Fatalf("large stream verified %d events: %v", count, err)
	}
	t.Logf("stream_bytes=%d events=%d legacy_cap=%d", out.Len(), count, MaxBundleBytes)
}
