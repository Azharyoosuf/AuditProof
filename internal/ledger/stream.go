package ledger

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/jackc/pgx/v5"
)

const (
	// MaxPrefixTargets bounds the number of prefix checkpoint boundaries captured
	// during a single streaming scan.
	MaxPrefixTargets = auditproof.MaxPrefixTargets

	// MaxReceiptRefEntries bounds the number of compact receipt event references
	// retained in a single HistorySummary (existing cursor + up to 1,000 receipt
	// additions supported by truststate transitions).
	MaxReceiptRefEntries = 1001

	// MaxReceiptRefBytes is the hard accounted-byte cap for captured receipt
	// references using the accounting formula len(TenantID)+len(ID)+len(HashChain)+64
	// per entry (with <= 128-byte enforced per-field ceilings; 1,001 * 448 = 448,448
	// accounted bytes <= 512 KiB). This is an accounted payload cap, not a
	// guaranteed maximum Go heap allocation or process RSS.
	MaxReceiptRefBytes = 512 << 10

	// maxReceiptRefFieldBytes bounds each string field copied into a ReceiptEventRef.
	maxReceiptRefFieldBytes = 128

	// DefaultStreamTimeout bounds streaming read transactions when the caller's
	// context does not already carry a tighter deadline.
	DefaultStreamTimeout = 30 * time.Second

	// DefaultStreamMaxEvents and DefaultStreamMaxBytes match the retained-mode
	// bounded snapshot policy.
	DefaultStreamMaxEvents int64 = 10000
	DefaultStreamMaxBytes  int64 = 16 << 20

	// MaxMetadataIDEntries caps the bounded duplicate-ID digest set when
	// ValidateEventMetadata is enabled so legacy metadata checks remain bounded.
	MaxMetadataIDEntries = DefaultStreamMaxEvents

	rollbackTimeout = 5 * time.Second
)

// ReceiptEventRef stores the minimal event commitment fields needed to verify
// receipt cursors and batches without retaining full event payloads in memory.
type ReceiptEventRef struct {
	TenantID  string
	Sequence  int64
	ID        string
	HashChain string
}

// StreamOptions configures a single-pass streaming history scan. Both MaxEvents
// and MaxBytes must be strictly positive; unbounded scans are rejected.
type StreamOptions struct {
	PrefixTargets         []int64
	CaptureSeqFrom        int64
	CaptureSeqTo          int64
	MatchEventID          string
	ValidateEventMetadata bool
	MaxEvents             int64
	MaxBytes              int64
	Timeout               time.Duration
}

// HistorySummary is a sealed, context-bound, immutable summary produced only
// after a streaming scan completes cleanly with zero database, context, limit,
// or cryptographic errors. Callers cannot construct a sealed summary externally
// or mutate authoritative verification data through its accessors.
type HistorySummary struct {
	sealed            bool
	tenantID          string
	domain            string
	verifiedCount     int64
	totalBytes        int64
	headSequence      int64
	headHash          string
	chainSummary      auditproof.ChainSummary
	requestedPrefixes []int64
	captureSeqFrom    int64
	captureSeqTo      int64
	receiptRefBytes   int64
	refs              map[int64]ReceiptEventRef
	matchEventID      string
	matchedEvent      *Event
	metadataValidated bool
}

func (s HistorySummary) IsSealed() bool { return s.sealed }

func (s HistorySummary) MetadataValidated() bool {
	if !s.sealed {
		return false
	}
	return s.metadataValidated
}

func (s HistorySummary) TenantID() string {
	if !s.sealed {
		return ""
	}
	return s.tenantID
}

func (s HistorySummary) Domain() string {
	if !s.sealed {
		return ""
	}
	return s.domain
}

func (s HistorySummary) VerifiedCount() int64 {
	if !s.sealed {
		return 0
	}
	return s.verifiedCount
}

func (s HistorySummary) TotalBytes() int64 {
	if !s.sealed {
		return 0
	}
	return s.totalBytes
}

func (s HistorySummary) HeadSequence() int64 {
	if !s.sealed {
		return 0
	}
	return s.headSequence
}

func (s HistorySummary) HeadHash() string {
	if !s.sealed {
		return ""
	}
	return s.headHash
}

func (s HistorySummary) ChainSummary() auditproof.ChainSummary {
	if !s.sealed {
		return auditproof.ChainSummary{}
	}
	return s.chainSummary
}

func (s HistorySummary) HasRequestedPrefix(count int64) bool {
	if !s.sealed || count < 0 {
		return false
	}
	_, found := slices.BinarySearch(s.requestedPrefixes, count)
	return found
}

func (s HistorySummary) Prefix(count int64) (auditproof.PrefixCommitment, bool) {
	if !s.sealed || count < 0 {
		return auditproof.PrefixCommitment{}, false
	}
	return s.chainSummary.Prefix(count)
}

func (s HistorySummary) CaptureRange() (int64, int64) {
	if !s.sealed {
		return 0, 0
	}
	return s.captureSeqFrom, s.captureSeqTo
}

func (s HistorySummary) CoversSequence(seq int64) bool {
	if !s.sealed || seq <= 0 || s.captureSeqFrom <= 0 {
		return false
	}
	return seq >= s.captureSeqFrom && seq <= s.captureSeqTo
}

func (s HistorySummary) EventRef(seq int64) (ReceiptEventRef, bool) {
	if !s.sealed || seq <= 0 {
		return ReceiptEventRef{}, false
	}
	ref, ok := s.refs[seq]
	return ref, ok
}

func (s HistorySummary) ReceiptRefBytes() int64 {
	if !s.sealed {
		return 0
	}
	return s.receiptRefBytes
}

func (s HistorySummary) MatchEventID() string {
	if !s.sealed {
		return ""
	}
	return s.matchEventID
}

// MatchedEvent returns an isolated clone of the event matching MatchEventID, if
// any was found during the scan. Mutating the returned Event.Data slice cannot
// alter the summary.
func (s HistorySummary) MatchedEvent() (Event, bool) {
	if !s.sealed || s.matchedEvent == nil {
		return Event{}, false
	}
	cp := *s.matchedEvent
	cp.Data = bytes.Clone(s.matchedEvent.Data)
	return cp, true
}

func validateStreamOptions(tenantID string, opts StreamOptions) error {
	if err := ValidateTenant(tenantID); err != nil {
		return err
	}
	if opts.MaxEvents < 1 || opts.MaxBytes < 1 {
		return fmt.Errorf("%w: positive stream event and byte bounds are required", ErrInvalidInput)
	}
	if opts.Timeout < 0 {
		return fmt.Errorf("%w: negative stream timeout", ErrInvalidInput)
	}
	if len(opts.PrefixTargets) > MaxPrefixTargets {
		return fmt.Errorf("%w: too many prefix targets", ErrInvalidInput)
	}
	for _, t := range opts.PrefixTargets {
		if t < 0 {
			return fmt.Errorf("%w: negative prefix target", ErrInvalidInput)
		}
	}
	if opts.CaptureSeqFrom != 0 || opts.CaptureSeqTo != 0 {
		if opts.CaptureSeqFrom < 1 || opts.CaptureSeqTo < opts.CaptureSeqFrom {
			return fmt.Errorf("%w: invalid receipt capture sequence range", ErrInvalidInput)
		}
		if opts.CaptureSeqTo-opts.CaptureSeqFrom >= MaxReceiptRefEntries {
			return fmt.Errorf("%w: receipt capture range exceeds %d entries", ErrInvalidInput, MaxReceiptRefEntries)
		}
	}
	if opts.MatchEventID != "" && !validText(opts.MatchEventID, 128) {
		return fmt.Errorf("%w: invalid match event id", ErrInvalidInput)
	}
	if opts.ValidateEventMetadata && opts.MaxEvents > MaxMetadataIDEntries {
		return fmt.Errorf("%w: metadata validation requires MaxEvents <= %d", ErrInvalidInput, MaxMetadataIDEntries)
	}
	return nil
}

func accountedEventBytes(e Event) int64 {
	return int64(len(e.TenantID)) + int64(len(e.ID)) + int64(len(e.Actor)) + int64(len(e.Action)) + int64(len(e.Resource)) + int64(len(e.Data)) + int64(len(e.HashChain)) + 128
}

type streamAccumulator struct {
	tenantID       string
	domain         string
	opts           StreamOptions
	verifier       *auditproof.ChainVerifier
	count          int64
	totalBytes     int64
	headSequence   int64
	headHash       string
	refs           map[int64]ReceiptEventRef
	receiptRefByte int64
	matchedEvent   *Event
	seenIDs        map[[sha256.Size]byte]struct{}
	failed         bool
}

func newStreamAccumulator(tenantID string, opts StreamOptions) (*streamAccumulator, error) {
	if err := validateStreamOptions(tenantID, opts); err != nil {
		return nil, err
	}
	domain := Domain(tenantID)
	verifier, err := auditproof.NewChainVerifier(domain, nil, opts.PrefixTargets)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	var refs map[int64]ReceiptEventRef
	if opts.CaptureSeqFrom > 0 {
		refs = make(map[int64]ReceiptEventRef)
	}
	var seenIDs map[[sha256.Size]byte]struct{}
	if opts.ValidateEventMetadata {
		seenIDs = make(map[[sha256.Size]byte]struct{})
	}
	return &streamAccumulator{
		tenantID: tenantID,
		domain:   domain,
		opts:     opts,
		verifier: verifier,
		refs:     refs,
		seenIDs:  seenIDs,
	}, nil
}

func (a *streamAccumulator) feed(e Event, onEvent func(Event) error) error {
	if a.failed {
		return ErrIntegrity
	}
	if a.count == math.MaxInt64 || a.count >= a.opts.MaxEvents {
		a.failed = true
		return ErrSnapshotLimit
	}
	size := accountedEventBytes(e)
	if size < 0 || size > a.opts.MaxBytes-a.totalBytes {
		a.failed = true
		return ErrSnapshotLimit
	}
	expectedSeq := a.count + 1
	if e.TenantID != a.tenantID || e.Sequence != expectedSeq {
		a.failed = true
		return fmt.Errorf("%w: unexpected tenant or sequence at entry %d", ErrIntegrity, a.count)
	}
	if a.opts.ValidateEventMetadata {
		if e.ID == "" || e.Actor == "" || e.Action == "" || e.Resource == "" || e.OccurredAt.IsZero() || !json.Valid(e.Data) {
			a.failed = true
			return fmt.Errorf("%w: invalid event metadata at entry %d", ErrIntegrity, a.count)
		}
		if int64(len(a.seenIDs)) >= MaxMetadataIDEntries {
			a.failed = true
			return ErrSnapshotLimit
		}
		idDigest := sha256.Sum256([]byte(e.ID))
		if _, dup := a.seenIDs[idDigest]; dup {
			a.failed = true
			return fmt.Errorf("%w: duplicate event id at entry %d", ErrIntegrity, a.count)
		}
		a.seenIDs[idDigest] = struct{}{}
	}
	e.OccurredAt = auditproof.NormalizeTimestampUTC(e.OccurredAt)
	if err := a.verifier.Feed(e.Record()); err != nil {
		a.failed = true
		return fmt.Errorf("%w: %v", ErrIntegrity, err)
	}

	if a.opts.CaptureSeqFrom > 0 && e.Sequence >= a.opts.CaptureSeqFrom && e.Sequence <= a.opts.CaptureSeqTo {
		if len(e.TenantID) > maxReceiptRefFieldBytes || len(e.ID) > maxReceiptRefFieldBytes || len(e.HashChain) > maxReceiptRefFieldBytes {
			a.failed = true
			return fmt.Errorf("%w: receipt reference field exceeds length bound", ErrIntegrity)
		}
		if len(a.refs) >= MaxReceiptRefEntries {
			a.failed = true
			return ErrSnapshotLimit
		}
		entryBytes := int64(len(e.TenantID)) + int64(len(e.ID)) + int64(len(e.HashChain)) + 64
		if entryBytes > MaxReceiptRefBytes-a.receiptRefByte {
			a.failed = true
			return ErrSnapshotLimit
		}
		a.refs[e.Sequence] = ReceiptEventRef{
			TenantID:  e.TenantID,
			Sequence:  e.Sequence,
			ID:        e.ID,
			HashChain: e.HashChain,
		}
		a.receiptRefByte += entryBytes
	}

	if a.opts.MatchEventID != "" && e.ID == a.opts.MatchEventID {
		if a.matchedEvent != nil {
			a.failed = true
			return fmt.Errorf("%w: duplicate event id %q", ErrIntegrity, e.ID)
		}
		cp := e
		cp.Data = bytes.Clone(e.Data)
		a.matchedEvent = &cp
	}

	a.count++
	a.totalBytes += size
	a.headSequence = e.Sequence
	a.headHash = e.HashChain

	if onEvent != nil {
		// Pass an isolated clone after authoritative verification and capture so
		// callbacks can never mutate verified state or matched retry payloads.
		cloned := e
		cloned.Data = bytes.Clone(e.Data)
		if err := onEvent(cloned); err != nil {
			a.failed = true
			return err
		}
	}
	return nil
}

func (a *streamAccumulator) seal() (HistorySummary, error) {
	if a.failed {
		return HistorySummary{}, ErrIntegrity
	}
	chainSummary, res := a.verifier.Finish()
	if !res.Valid || !chainSummary.IsSealed() || chainSummary.TotalEntries() != a.count || chainSummary.Domain() != a.domain {
		a.failed = true
		return HistorySummary{}, fmt.Errorf("%w: %s", ErrIntegrity, res.ErrorMessage)
	}
	if a.count > 0 && chainSummary.HeadHash() != a.headHash {
		a.failed = true
		return HistorySummary{}, fmt.Errorf("%w: head hash mismatch", ErrIntegrity)
	}
	var refsCopy map[int64]ReceiptEventRef
	if len(a.refs) > 0 {
		refsCopy = make(map[int64]ReceiptEventRef, len(a.refs))
		for k, v := range a.refs {
			refsCopy[k] = v
		}
	}
	var matchedCopy *Event
	if a.matchedEvent != nil {
		cp := *a.matchedEvent
		cp.Data = bytes.Clone(a.matchedEvent.Data)
		matchedCopy = &cp
	}
	return HistorySummary{
		sealed:            true,
		tenantID:          a.tenantID,
		domain:            a.domain,
		verifiedCount:     a.count,
		totalBytes:        a.totalBytes,
		headSequence:      a.headSequence,
		headHash:          a.headHash,
		chainSummary:      chainSummary,
		requestedPrefixes: chainSummary.RequestedTargets(),
		captureSeqFrom:    a.opts.CaptureSeqFrom,
		captureSeqTo:      a.opts.CaptureSeqTo,
		receiptRefBytes:   a.receiptRefByte,
		refs:              refsCopy,
		matchEventID:      a.opts.MatchEventID,
		matchedEvent:      matchedCopy,
		metadataValidated: a.opts.ValidateEventMetadata,
	}, nil
}

// SummarizeEvents verifies an in-memory ordered event slice through the exact
// same single-pass streaming accumulator used for PostgreSQL scans, producing a
// sealed, context-bound HistorySummary.
func SummarizeEvents(tenantID string, events []Event, opts StreamOptions) (HistorySummary, error) {
	acc, err := newStreamAccumulator(tenantID, opts)
	if err != nil {
		return HistorySummary{}, err
	}
	for _, e := range events {
		if err := acc.feed(e, nil); err != nil {
			return HistorySummary{}, err
		}
	}
	return acc.seal()
}

func (s *Store) acquireStreamSlot(ctx context.Context) (func(), error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("store is not initialized")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.streamSem == nil {
		return func() {}, nil
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case s.streamSem <- struct{}{}:
		return func() { <-s.streamSem }, nil
	}
}

// StreamVerify scans and cryptographically verifies a tenant's complete ordered
// history inside a single REPEATABLE READ READ ONLY PostgreSQL transaction
// without materializing an []Event slice in memory. It enforces concurrency,
// timeout, count, accounted-byte, and receipt-reference bounds, and returns a
// sealed HistorySummary only on clean completion.
func (s *Store) StreamVerify(ctx context.Context, tenantID string, opts StreamOptions) (HistorySummary, error) {
	if err := validateStreamOptions(tenantID, opts); err != nil {
		return HistorySummary{}, err
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = DefaultStreamTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	release, err := s.acquireStreamSlot(ctx)
	if err != nil {
		return HistorySummary{}, err
	}
	defer release()

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return HistorySummary{}, fmt.Errorf("begin streaming verify: %w", err)
	}
	defer func() {
		rbCtx, rbCancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer rbCancel()
		_ = tx.Rollback(rbCtx)
	}()

	summary, err := streamVerifyQuery(ctx, tx, tenantID, opts, nil)
	if err != nil {
		return HistorySummary{}, err
	}
	if err := ctx.Err(); err != nil {
		return HistorySummary{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return HistorySummary{}, fmt.Errorf("commit streaming verify: %w", err)
	}
	return summary, nil
}

func streamVerifyQuery(ctx context.Context, q queryer, tenantID string, opts StreamOptions, onEvent func(Event) error) (HistorySummary, error) {
	if err := ctx.Err(); err != nil {
		return HistorySummary{}, err
	}
	acc, err := newStreamAccumulator(tenantID, opts)
	if err != nil {
		return HistorySummary{}, err
	}
	rows, err := q.Query(ctx, `SELECT tenant_id, sequence, event_id, actor, action, resource, occurred_at, data, hash_chain
		FROM auditproof.events WHERE tenant_id = $1 ORDER BY sequence`, tenantID)
	if err != nil {
		return HistorySummary{}, fmt.Errorf("stream events: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return HistorySummary{}, err
		}
		var event Event
		var data string
		if err := rows.Scan(&event.TenantID, &event.Sequence, &event.ID, &event.Actor, &event.Action,
			&event.Resource, &event.OccurredAt, &data, &event.HashChain); err != nil {
			return HistorySummary{}, fmt.Errorf("scan streamed event: %w", err)
		}
		event.Data = json.RawMessage(data)
		if err := acc.feed(event, onEvent); err != nil {
			return HistorySummary{}, err
		}
	}
	if err := rows.Err(); err != nil {
		return HistorySummary{}, fmt.Errorf("stream events: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return HistorySummary{}, err
	}
	return acc.seal()
}
