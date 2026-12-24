package publication

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"
	"io"
	"unicode/utf8"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

const StreamBundleFormat = "auditproof-retained-stream-v1"
const MaxStreamLineBytes = 512 << 10

type StreamLimits struct {
	MaxEvents int64
	MaxBytes  int64
}

func DefaultStreamLimits() StreamLimits { return StreamLimits{10000, 64 << 20} }

// Validate rejects unbounded or excessive stream resource limits.
func (l StreamLimits) Validate() error {
	if !l.valid() {
		return ErrInvalid
	}
	return nil
}

func (l StreamLimits) valid() bool {
	return l.MaxEvents > 0 && l.MaxEvents <= 1000000 && l.MaxBytes > 0 && l.MaxBytes <= 1<<30
}

type streamHeader struct {
	RecordType    string   `json:"record_type"`
	Format        string   `json:"format"`
	TenantID      string   `json:"tenant_id"`
	ExpectedCount int64    `json:"expected_count"`
	Accepted      Accepted `json:"accepted"`
}
type streamEvent struct {
	RecordType string       `json:"record_type"`
	Sequence   int64        `json:"sequence"`
	Event      ledger.Event `json:"event"`
}
type streamTrailer struct {
	RecordType   string `json:"record_type"`
	EventCount   int64  `json:"event_count"`
	StreamSHA256 string `json:"stream_sha256"`
}

// StreamEncoder writes a single authenticated stream. It must not be copied after
// first use and is not safe for concurrent use.
type StreamEncoder struct {
	ctx            context.Context
	w              io.Writer
	header         streamHeader
	ring           truststate.Keyring
	limits         StreamLimits
	verifier       ledger.HistoryVerifier
	digest         hash.Hash
	count, written int64
	terminal       bool
}

func streamVerifier(a Accepted, tenant string, ring truststate.Keyring, minCycle int64, limits StreamLimits) (ledger.HistoryVerifier, error) {
	if !limits.valid() || minCycle < 0 || tenant != a.State.TenantID || ring.TenantID != tenant || ring.Domain != ledger.Domain(tenant) || a.State.Domain != ring.Domain || a.State.Checkpoint.Sequence < minCycle || a.State.Checkpoint.RecordCount < 0 || a.State.Checkpoint.RecordCount > limits.MaxEvents {
		return nil, ErrTrust
	}
	if _, err := EncodeAccepted(a); err != nil {
		return nil, err
	}
	pub, err := truststate.PublicKey(ring, a.State.Checkpoint.KeyID)
	if err != nil || proof.VerifyCheckpoint(a.State.Checkpoint, pub) != nil {
		return nil, ErrTrust
	}
	key, err := truststate.ReceiptKey(ring, a.State.Receipt.Sequence)
	if err != nil || key.ID != a.State.Receipt.KeyID {
		return nil, ErrTrust
	}
	pub, err = truststate.PublicKey(ring, key.ID)
	if err != nil || receipts.Verify(a.Receipt, pub, receipts.Policy{Domain: ring.Domain, TenantID: tenant, KeyID: key.ID}) != nil {
		return nil, ErrTrust
	}
	opts := ledger.StreamOptions{MaxEvents: limits.MaxEvents, MaxBytes: limits.MaxBytes, PrefixTargets: []int64{a.State.Checkpoint.RecordCount}}
	if a.State.Receipt.Sequence > 0 {
		opts.CaptureSeqFrom = a.State.Receipt.Sequence
		opts.CaptureSeqTo = opts.CaptureSeqFrom
	}
	return ledger.NewHistoryVerifier(tenant, opts)
}

func NewStreamEncoder(ctx context.Context, w io.Writer, a Accepted, tenant string, ring truststate.Keyring, minCycle int64, limits StreamLimits) (*StreamEncoder, error) {
	if ctx == nil || w == nil {
		return nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ring.Keys = append([]truststate.Key(nil), ring.Keys...)
	v, err := streamVerifier(a, tenant, ring, minCycle, limits)
	if err != nil {
		return nil, err
	}
	// Isolate retained commitments from caller mutation.
	raw, _ := json.Marshal(a)
	var owned Accepted
	if json.Unmarshal(raw, &owned) != nil {
		return nil, ErrInvalid
	}
	e := &StreamEncoder{ctx: ctx, w: w, header: streamHeader{"header", StreamBundleFormat, tenant, a.State.Checkpoint.RecordCount, owned}, ring: ring, limits: limits, verifier: v, digest: sha256.New()}
	if err = e.write(e.header, true); err != nil {
		return nil, err
	}
	return e, nil
}
func (e *StreamEncoder) Count() int64 { return e.count }
func (e *StreamEncoder) write(v any, hashed bool) error {
	if err := e.ctx.Err(); err != nil {
		e.terminal = true
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		e.terminal = true
		return ErrInvalid
	}
	b = append(b, '\n')
	if len(b) > MaxStreamLineBytes || int64(len(b)) > e.limits.MaxBytes-e.written {
		e.terminal = true
		return ErrInvalid
	}
	n, err := e.w.Write(b)
	if err != nil || n != len(b) {
		e.terminal = true
		if err != nil {
			return err
		}
		return io.ErrShortWrite
	}
	e.written += int64(n)
	if hashed {
		_, _ = e.digest.Write(b)
	}
	return nil
}
func (e *StreamEncoder) WriteEvent(event ledger.Event) error {
	if e.terminal {
		return ErrInvalid
	}
	if e.count >= e.header.ExpectedCount {
		e.terminal = true
		return ErrTrust
	}
	if err := e.verifier.Feed(event); err != nil {
		e.terminal = true
		return err
	}
	if err := e.write(streamEvent{"event", e.count + 1, event}, true); err != nil {
		return err
	}
	e.count++
	return nil
}
func (e *StreamEncoder) Finish() error {
	if e.terminal {
		return ErrInvalid
	}
	e.terminal = true
	if e.count != e.header.ExpectedCount {
		return ErrTrust
	}
	summary, err := e.verifier.Finish()
	if err != nil {
		return err
	}
	if err = ValidateHistorySummary(e.header.Accepted, summary, truststate.Policy{Keyring: e.ring}, false); err != nil {
		return err
	}
	return e.write(streamTrailer{"trailer", e.count, hex.EncodeToString(e.digest.Sum(nil))}, false)
}

// decodeStreamLine requires the exact compact encoding emitted by the protocol.
// Re-encoding rejects unknown and duplicate object fields at every typed level.
func decodeStreamLine(b []byte, v any) error {
	if !utf8.Valid(b) || len(b) < 2 || b[len(b)-1] != '\n' {
		return ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(b[:len(b)-1]))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return ErrInvalid
	}
	canonical, err := json.Marshal(v)
	if err != nil || !bytes.Equal(canonical, b[:len(b)-1]) {
		return ErrInvalid
	}
	return nil
}
func VerifyStream(ctx context.Context, r io.Reader, tenant string, ring truststate.Keyring, minCycle int64, limits StreamLimits) (int64, error) {
	if ctx == nil || r == nil || !limits.valid() {
		return 0, ErrInvalid
	}
	// Freeze caller policy before invoking any potentially callback-backed reader.
	ring.Keys = append([]truststate.Key(nil), ring.Keys...)
	reader := bufio.NewReaderSize(r, MaxStreamLineBytes)
	var total int64
	read := func() ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b, err := reader.ReadSlice('\n')
		if err != nil {
			return nil, ErrInvalid
		}
		if len(b) > MaxStreamLineBytes || int64(len(b)) > limits.MaxBytes-total {
			return nil, ErrInvalid
		}
		total += int64(len(b))
		return b, nil
	}
	b, err := read()
	if err != nil {
		return 0, err
	}
	var h streamHeader
	if decodeStreamLine(b, &h) != nil || h.RecordType != "header" || h.Format != StreamBundleFormat || h.TenantID != tenant || h.ExpectedCount != h.Accepted.State.Checkpoint.RecordCount {
		return 0, ErrInvalid
	}
	v, err := streamVerifier(h.Accepted, tenant, ring, minCycle, limits)
	if err != nil {
		return 0, err
	}
	digest := sha256.New()
	_, _ = digest.Write(b)
	for count := int64(0); count < h.ExpectedCount; count++ {
		b, err = read()
		if err != nil {
			return 0, err
		}
		var event streamEvent
		if decodeStreamLine(b, &event) != nil || event.RecordType != "event" || event.Sequence != count+1 || event.Event.Sequence != event.Sequence {
			return 0, ErrInvalid
		}
		if err = v.Feed(event.Event); err != nil {
			return 0, err
		}
		_, _ = digest.Write(b)
	}
	b, err = read()
	if err != nil {
		return 0, err
	}
	var trailer streamTrailer
	if decodeStreamLine(b, &trailer) != nil || trailer.RecordType != "trailer" || trailer.EventCount != h.ExpectedCount || trailer.StreamSHA256 != hex.EncodeToString(digest.Sum(nil)) {
		return 0, ErrTrust
	}
	if _, err = reader.ReadByte(); err != io.EOF {
		return 0, ErrInvalid
	}
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	summary, err := v.Finish()
	if err != nil {
		return 0, err
	}
	if err = ValidateHistorySummary(h.Accepted, summary, truststate.Policy{Keyring: ring}, false); err != nil {
		return 0, err
	}
	return h.ExpectedCount, nil
}
