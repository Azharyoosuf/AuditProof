package ledger

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func buildLedgerEvents(tenant string, n int) []Event {
	out := make([]Event, n)
	prev := auditproof.GenesisHash
	baseTime := auditproof.NormalizeTimestampUTC(time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
	for i := 0; i < n; i++ {
		e := Event{
			TenantID:   tenant,
			Sequence:   int64(i + 1),
			ID:         fmt.Sprintf("evt-%04d", i+1),
			Actor:      "tester",
			Action:     "record.created",
			Resource:   fmt.Sprintf("res/%d", i+1),
			OccurredAt: baseTime.Add(time.Duration(i) * time.Second),
			Data:       json.RawMessage(fmt.Sprintf(`{"n":%d}`, i+1)),
		}
		e.HashChain = auditproof.ComputeHashV2(Domain(tenant), prev, e.Record().Fields...)
		out[i] = e
		prev = e.HashChain
	}
	return out
}

func TestSummarizeEventsMultiPrefixAndBounds(t *testing.T) {
	const tenant = "tenant-stream-unit"
	events := buildLedgerEvents(tenant, 12)

	// Invalid options must fail closed.
	for name, opts := range map[string]StreamOptions{
		"zero_max_events":    {MaxEvents: 0, MaxBytes: 1 << 20},
		"zero_max_bytes":     {MaxEvents: 100, MaxBytes: 0},
		"negative_timeout":   {MaxEvents: 100, MaxBytes: 1 << 20, Timeout: -time.Second},
		"negative_target":    {MaxEvents: 100, MaxBytes: 1 << 20, PrefixTargets: []int64{-1}},
		"too_many_targets":   {MaxEvents: 100, MaxBytes: 1 << 20, PrefixTargets: make([]int64, MaxPrefixTargets+1)},
		"bad_capture_zero":   {MaxEvents: 100, MaxBytes: 1 << 20, CaptureSeqFrom: 0, CaptureSeqTo: 5},
		"bad_capture_invert": {MaxEvents: 100, MaxBytes: 1 << 20, CaptureSeqFrom: 6, CaptureSeqTo: 5},
		"capture_over_1001":  {MaxEvents: 100, MaxBytes: 1 << 20, CaptureSeqFrom: 1, CaptureSeqTo: MaxReceiptRefEntries + 1},
		"bad_match_id":       {MaxEvents: 100, MaxBytes: 1 << 20, MatchEventID: "bad\nid"},
	} {
		t.Run("invalid/"+name, func(t *testing.T) {
			s, err := SummarizeEvents(tenant, events, opts)
			if !errors.Is(err, ErrInvalidInput) || s.IsSealed() {
				t.Fatalf("got (sealed=%v, err=%v), want ErrInvalidInput", s.IsSealed(), err)
			}
		})
	}

	// Happy path: multiple prefixes + receipt capture window + MatchEventID.
	summary, err := SummarizeEvents(tenant, events, StreamOptions{
		PrefixTargets:  []int64{10, 0, 4, 12},
		CaptureSeqFrom: 4,
		CaptureSeqTo:   10,
		MatchEventID:   "evt-0007",
		MaxEvents:      12,
		MaxBytes:       1 << 20,
	})
	if err != nil || !summary.IsSealed() {
		t.Fatalf("SummarizeEvents failed: sealed=%v err=%v", summary.IsSealed(), err)
	}
	if summary.TenantID() != tenant || summary.Domain() != Domain(tenant) || summary.VerifiedCount() != 12 || summary.HeadSequence() != 12 || summary.HeadHash() != events[11].HashChain {
		t.Fatalf("unexpected summary header: tenant=%q count=%d head=%q", summary.TenantID(), summary.VerifiedCount(), summary.HeadHash())
	}
	for _, boundary := range []int64{0, 4, 10, 12} {
		c, ok := summary.Prefix(boundary)
		if !ok || c.Count != boundary {
			t.Fatalf("missing prefix %d: %+v ok=%v", boundary, c, ok)
		}
		var hashes []string
		for i := int64(0); i < boundary; i++ {
			hashes = append(hashes, events[i].HashChain)
		}
		if c.MerkleRoot != auditproof.CalculateMerkleRoot(hashes) {
			t.Fatalf("prefix %d root mismatch", boundary)
		}
	}
	if _, ok := summary.Prefix(7); ok || summary.HasRequestedPrefix(7) {
		t.Fatal("unrequested prefix 7 must not be reported")
	}
	for seq := int64(4); seq <= 10; seq++ {
		ref, ok := summary.EventRef(seq)
		if !ok || ref.ID != events[seq-1].ID || ref.HashChain != events[seq-1].HashChain {
			t.Fatalf("bad ref at seq %d: %+v ok=%v", seq, ref, ok)
		}
	}
	if _, ok := summary.EventRef(3); ok || summary.CoversSequence(3) {
		t.Fatal("seq 3 outside capture range must not be present")
	}
	matched, ok := summary.MatchedEvent()
	if !ok || matched.ID != "evt-0007" {
		t.Fatalf("expected matched evt-0007, got %+v ok=%v", matched, ok)
	}
	// Mutating returned MatchedEvent().Data must not affect subsequent calls.
	matched.Data[0] = 'X'
	matchedAgain, _ := summary.MatchedEvent()
	if !bytes.Equal(matchedAgain.Data, events[6].Data) {
		t.Fatal("mutating returned MatchedEvent().Data corrupted summary")
	}

	// Exact count cap passes; limit-1 fails with ErrSnapshotLimit.
	if s, err := SummarizeEvents(tenant, events, StreamOptions{MaxEvents: 11, MaxBytes: 1 << 20}); !errors.Is(err, ErrSnapshotLimit) || s.IsSealed() {
		t.Fatalf("expected ErrSnapshotLimit on MaxEvents=11, got sealed=%v err=%v", s.IsSealed(), err)
	}
	// Exact byte cap passes; byte cap - 1 fails with ErrSnapshotLimit.
	if s, err := SummarizeEvents(tenant, events, StreamOptions{MaxEvents: 12, MaxBytes: summary.TotalBytes()}); err != nil || !s.IsSealed() {
		t.Fatalf("exact TotalBytes cap failed: sealed=%v err=%v", s.IsSealed(), err)
	}
	if s, err := SummarizeEvents(tenant, events, StreamOptions{MaxEvents: 12, MaxBytes: summary.TotalBytes() - 1}); !errors.Is(err, ErrSnapshotLimit) || s.IsSealed() {
		t.Fatalf("expected ErrSnapshotLimit on TotalBytes-1, got sealed=%v err=%v", s.IsSealed(), err)
	}
}

func TestStreamReceiptRefCountAndByteCaps(t *testing.T) {
	// Max-length 128B tenant + 128B ID across 1,001 entries stays within MaxReceiptRefBytes (512 KiB).
	longTenant := strings.Repeat("t", 128)
	events := make([]Event, MaxReceiptRefEntries)
	prev := auditproof.GenesisHash
	now := auditproof.NormalizeTimestampUTC(time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC))
	for i := range events {
		id := fmt.Sprintf("%s%04d", strings.Repeat("i", 124), i+1)
		e := Event{
			TenantID:   longTenant,
			Sequence:   int64(i + 1),
			ID:         id,
			Actor:      "a",
			Action:     "b",
			Resource:   "c",
			OccurredAt: now,
			Data:       json.RawMessage(`{}`),
		}
		e.HashChain = auditproof.ComputeHashV2(Domain(longTenant), prev, e.Record().Fields...)
		events[i] = e
		prev = e.HashChain
	}
	summary, err := SummarizeEvents(longTenant, events, StreamOptions{
		PrefixTargets:  []int64{1, int64(MaxReceiptRefEntries)},
		CaptureSeqFrom: 1,
		CaptureSeqTo:   MaxReceiptRefEntries,
		MaxEvents:      MaxReceiptRefEntries,
		MaxBytes:       16 << 20,
	})
	if err != nil || !summary.IsSealed() {
		t.Fatalf("1001 max-length refs failed: %v", err)
	}
	wantRefBytes := int64(MaxReceiptRefEntries) * int64(128+128+46+64)
	if summary.ReceiptRefBytes() != wantRefBytes || summary.ReceiptRefBytes() > MaxReceiptRefBytes {
		t.Fatalf("ReceiptRefBytes() = %d, want %d (<= %d)", summary.ReceiptRefBytes(), wantRefBytes, MaxReceiptRefBytes)
	}

	// Oversized EventID (>128 bytes) inside capture window must fail closed.
	oversized := buildLedgerEvents("tenant-over", 1)
	oversized[0].ID = strings.Repeat("x", 129)
	oversized[0].HashChain = auditproof.ComputeHashV2(Domain("tenant-over"), auditproof.GenesisHash, oversized[0].Record().Fields...)
	if s, err := SummarizeEvents("tenant-over", oversized, StreamOptions{
		CaptureSeqFrom: 1,
		CaptureSeqTo:   1,
		MaxEvents:      10,
		MaxBytes:       1 << 20,
	}); !errors.Is(err, ErrIntegrity) || s.IsSealed() {
		t.Fatalf("oversized ref field must fail with ErrIntegrity, got sealed=%v err=%v", s.IsSealed(), err)
	}
}

func TestStreamAccumulatorCallbackIsolationAndErrors(t *testing.T) {
	const tenant = "tenant-cb"
	events := buildLedgerEvents(tenant, 3)

	// Callback mutation of event.Data must not affect authoritative verification or MatchedEvent.
	acc, err := newStreamAccumulator(tenant, StreamOptions{
		PrefixTargets: []int64{3},
		MatchEventID:  "evt-0002",
		MaxEvents:     10,
		MaxBytes:      1 << 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if err := acc.feed(e, func(ev Event) error {
			if len(ev.Data) > 0 {
				ev.Data[0] = 'Z'
			}
			return nil
		}); err != nil {
			t.Fatalf("feed failed: %v", err)
		}
	}
	summary, err := acc.seal()
	if err != nil || !summary.IsSealed() {
		t.Fatalf("seal failed: %v", err)
	}
	matched, ok := summary.MatchedEvent()
	if !ok || !bytes.Equal(matched.Data, events[1].Data) {
		t.Fatalf("callback mutation leaked into matched event: got %q want %q", matched.Data, events[1].Data)
	}

	// Callback error must prevent sealing.
	acc2, err := newStreamAccumulator(tenant, StreamOptions{MaxEvents: 10, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	cbErr := errors.New("callback abort")
	if err := acc2.feed(events[0], func(Event) error { return cbErr }); !errors.Is(err, cbErr) {
		t.Fatalf("expected callback error, got %v", err)
	}
	if s, err := acc2.seal(); err == nil || s.IsSealed() {
		t.Fatalf("aborted accumulator must never seal: sealed=%v err=%v", s.IsSealed(), err)
	}
}

type fakeStreamRows struct {
	pgx.Rows
	events   []Event
	idx      int
	scanErr  error
	finalErr error
}

func (r *fakeStreamRows) Close()                                       {}
func (r *fakeStreamRows) Err() error                                   { return r.finalErr }
func (r *fakeStreamRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeStreamRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeStreamRows) Next() bool {
	if r.idx >= len(r.events) {
		return false
	}
	r.idx++
	return true
}
func (r *fakeStreamRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	e := r.events[r.idx-1]
	*(dest[0].(*string)) = e.TenantID
	*(dest[1].(*int64)) = e.Sequence
	*(dest[2].(*string)) = e.ID
	*(dest[3].(*string)) = e.Actor
	*(dest[4].(*string)) = e.Action
	*(dest[5].(*string)) = e.Resource
	*(dest[6].(*time.Time)) = e.OccurredAt
	*(dest[7].(*string)) = string(e.Data)
	*(dest[8].(*string)) = e.HashChain
	return nil
}
func (r *fakeStreamRows) Values() ([]any, error) { return nil, nil }
func (r *fakeStreamRows) RawValues() [][]byte    { return nil }
func (r *fakeStreamRows) Conn() *pgx.Conn        { return nil }

type fakeStreamQueryer struct {
	rows *fakeStreamRows
	err  error
}

func (q fakeStreamQueryer) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if q.err != nil {
		return nil, q.err
	}
	return q.rows, nil
}

func TestStreamVerifyQueryHandlesDBErrorsAndCancellation(t *testing.T) {
	const tenant = "tenant-qerr"
	events := buildLedgerEvents(tenant, 3)
	opts := StreamOptions{PrefixTargets: []int64{3}, MaxEvents: 10, MaxBytes: 1 << 20}

	// Query error -> unsealed.
	if s, err := streamVerifyQuery(context.Background(), fakeStreamQueryer{err: errors.New("db down")}, tenant, opts, nil); err == nil || s.IsSealed() {
		t.Fatalf("query error must return unsealed summary: sealed=%v err=%v", s.IsSealed(), err)
	}
	// Scan error -> unsealed.
	if s, err := streamVerifyQuery(context.Background(), fakeStreamQueryer{rows: &fakeStreamRows{events: events, scanErr: errors.New("scan boom")}}, tenant, opts, nil); err == nil || s.IsSealed() {
		t.Fatalf("scan error must return unsealed summary: sealed=%v err=%v", s.IsSealed(), err)
	}
	// rows.Err() after reading all rows -> unsealed.
	if s, err := streamVerifyQuery(context.Background(), fakeStreamQueryer{rows: &fakeStreamRows{events: events, finalErr: errors.New("stream truncated")}}, tenant, opts, nil); err == nil || s.IsSealed() {
		t.Fatalf("rows.Err() must return unsealed summary: sealed=%v err=%v", s.IsSealed(), err)
	}
	// Cancelled context before scan -> unsealed.
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if s, err := streamVerifyQuery(canceled, fakeStreamQueryer{rows: &fakeStreamRows{events: events}}, tenant, opts, nil); !errors.Is(err, context.Canceled) || s.IsSealed() {
		t.Fatalf("canceled context must return unsealed summary: sealed=%v err=%v", s.IsSealed(), err)
	}
	// Context canceled mid-scan -> unsealed.
	midCtx, midCancel := context.WithCancel(context.Background())
	if s, err := streamVerifyQuery(midCtx, fakeStreamQueryer{rows: &fakeStreamRows{events: events}}, tenant, opts, func(e Event) error {
		if e.Sequence == 2 {
			midCancel()
		}
		return nil
	}); !errors.Is(err, context.Canceled) || s.IsSealed() {
		t.Fatalf("mid-scan cancel must return unsealed summary: sealed=%v err=%v", s.IsSealed(), err)
	}
}

func TestStreamMetadataValidationAndDefensiveGuards(t *testing.T) {
	const tenant = "tenant-meta"
	events := buildLedgerEvents(tenant, 3)

	// Valid metadata passes and sets MetadataValidated() = true.
	s, err := SummarizeEvents(tenant, events, StreamOptions{
		PrefixTargets:         []int64{3},
		ValidateEventMetadata: true,
		MaxEvents:             10,
		MaxBytes:              1 << 20,
	})
	if err != nil || !s.IsSealed() || !s.MetadataValidated() {
		t.Fatalf("expected sealed metadata-validated summary, got sealed=%v meta=%v err=%v", s.IsSealed(), s.MetadataValidated(), err)
	}

	// Without ValidateEventMetadata, MetadataValidated() is false.
	sNoMeta, err := SummarizeEvents(tenant, events, StreamOptions{MaxEvents: 10, MaxBytes: 1 << 20})
	if err != nil || !sNoMeta.IsSealed() || sNoMeta.MetadataValidated() {
		t.Fatalf("expected MetadataValidated=false, got %v err=%v", sNoMeta.MetadataValidated(), err)
	}

	// ValidateEventMetadata with MaxEvents > MaxMetadataIDEntries fails closed.
	if _, err := SummarizeEvents(tenant, events, StreamOptions{
		ValidateEventMetadata: true,
		MaxEvents:             MaxMetadataIDEntries + 1,
		MaxBytes:              16 << 20,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for oversized metadata cap, got %v", err)
	}

	// Each malformed metadata case must fail closed with ErrIntegrity even if hash chain is self-consistent.
	for _, tc := range []struct {
		name   string
		mutate func([]Event)
	}{
		{"empty_id", func(es []Event) { es[1].ID = "" }},
		{"empty_actor", func(es []Event) { es[1].Actor = "" }},
		{"empty_action", func(es []Event) { es[1].Action = "" }},
		{"empty_resource", func(es []Event) { es[1].Resource = "" }},
		{"zero_time", func(es []Event) { es[1].OccurredAt = time.Time{} }},
		{"invalid_json", func(es []Event) { es[1].Data = json.RawMessage(`{bad`) }},
		{"duplicate_id", func(es []Event) { es[2].ID = es[0].ID }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copyEvents := buildLedgerEvents(tenant, 3)
			tc.mutate(copyEvents)
			prev := auditproof.GenesisHash
			for i := range copyEvents {
				copyEvents[i].HashChain = auditproof.ComputeHashV2(Domain(tenant), prev, copyEvents[i].Record().Fields...)
				prev = copyEvents[i].HashChain
			}
			got, err := SummarizeEvents(tenant, copyEvents, StreamOptions{
				ValidateEventMetadata: true,
				MaxEvents:             10,
				MaxBytes:              1 << 20,
			})
			if !errors.Is(err, ErrIntegrity) || got.IsSealed() {
				t.Fatalf("%s: expected ErrIntegrity + unsealed, got sealed=%v err=%v", tc.name, got.IsSealed(), err)
			}
		})
	}

	// Nil store, nil check, nil PublicationStore, and pre-canceled ctx in acquireStreamSlot fail closed.
	var nilStore *Store
	if _, err := nilStore.AppendStreamChecked(context.Background(), tenant, Input{ID: "a", Actor: "b", Action: "c", Resource: "d"}, StreamOptions{MaxEvents: 10, MaxBytes: 1 << 20}, func(HistorySummary) error { return nil }); err == nil {
		t.Fatal("nil Store.AppendStreamChecked must fail")
	}
	if _, err := (&Store{}).AppendStreamChecked(context.Background(), tenant, Input{ID: "a", Actor: "b", Action: "c", Resource: "d"}, StreamOptions{MaxEvents: 10, MaxBytes: 1 << 20}, nil); err == nil {
		t.Fatal("nil pool/check AppendStreamChecked must fail")
	}
	var nilPub *PublicationStore
	if s, err := nilPub.StreamVerify(context.Background(), tenant, StreamOptions{MaxEvents: 10, MaxBytes: 1 << 20}); !errors.Is(err, ErrInvalidInput) || s.IsSealed() {
		t.Fatalf("nil PublicationStore.StreamVerify got sealed=%v err=%v", s.IsSealed(), err)
	}
}

func TestStreamVerifyAndAppendStreamPostgres(t *testing.T) {
	base := os.Getenv("AUDITPROOF_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("AUDITPROOF_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	control, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect control DB: %v", err)
	}
	rnd := make([]byte, 8)
	if _, err := rand.Read(rnd); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(rnd)
	dbName := "ap_stream_" + suffix
	appRole := "ap_sapp_" + suffix
	readerRole := "ap_srdr_" + suffix
	pubRole := "ap_spub_" + suffix
	password := suffix + "_stream_synthetic"

	if _, err := control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		control.Close(context.Background())
		t.Fatalf("create isolated DB: %v", err)
	}

	var (
		admin  *pgx.Conn
		stores []*Store
		pubs   []*PublicationStore
	)
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanCancel()
		for _, p := range pubs {
			p.Close()
		}
		for _, s := range stores {
			s.Close()
		}
		if admin != nil {
			_ = admin.Close(cleanCtx)
		}
		if _, err := control.Exec(cleanCtx, "DROP DATABASE "+pgx.Identifier{dbName}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		for _, role := range []string{appRole, readerRole, pubRole} {
			if _, err := control.Exec(cleanCtx, "DROP ROLE IF EXISTS "+pgx.Identifier{role}.Sanitize()); err != nil {
				t.Error(err)
			}
		}
		_ = control.Close(cleanCtx)
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + dbName
	admin, err = pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatalf("connect isolated admin DB: %v", err)
	}
	if err := migrations.Apply(ctx, admin); err != nil {
		t.Fatalf("migrations.Apply: %v", err)
	}
	for _, spec := range []struct{ role, group string }{
		{appRole, "auditproof_app"},
		{readerRole, "auditproof_reader"},
		{pubRole, "auditproof_publisher"},
	} {
		if _, err := control.Exec(ctx, "CREATE ROLE "+pgx.Identifier{spec.role}.Sanitize()+" LOGIN INHERIT PASSWORD '"+password+"'"); err != nil {
			t.Fatal(err)
		}
		if _, err := control.Exec(ctx, "GRANT "+spec.group+" TO "+pgx.Identifier{spec.role}.Sanitize()); err != nil {
			t.Fatal(err)
		}
	}
	roleURL := func(role string) string {
		v := *u
		v.User = url.UserPassword(role, password)
		return v.String()
	}

	store, err := New(ctx, roleURL(appRole))
	if err != nil {
		t.Fatalf("New(appRole): %v", err)
	}
	stores = append(stores, store)
	store2, err := New(ctx, roleURL(appRole))
	if err != nil {
		t.Fatalf("New(appRole #2): %v", err)
	}
	stores = append(stores, store2)
	reader, err := NewReader(ctx, roleURL(readerRole))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	stores = append(stores, reader)
	pubStore, err := NewPublisher(ctx, roleURL(pubRole))
	if err != nil {
		t.Fatalf("NewPublisher: %v", err)
	}
	pubs = append(pubs, pubStore)

	const tenant = "stream-1b-tenant"
	baseOpts := StreamOptions{
		PrefixTargets: []int64{0},
		MaxEvents:     DefaultStreamMaxEvents,
		MaxBytes:      DefaultStreamMaxBytes,
	}

	// 1. AppendStreamChecked happy path, callback rollback, idempotent retry (with mutation attempt), conflict.
	ev1, err := store.AppendStreamChecked(ctx, tenant, Input{
		ID: "s-1", Actor: "alice", Action: "invoice.created", Resource: "inv/1", Data: json.RawMessage(`{"paise":100}`),
	}, baseOpts, func(summary HistorySummary) error {
		if !summary.IsSealed() || summary.TenantID() != tenant || summary.VerifiedCount() != 0 || summary.MatchEventID() != "s-1" {
			return errors.New("unexpected initial summary")
		}
		return nil
	})
	if err != nil || ev1.Sequence != 1 {
		t.Fatalf("first AppendStreamChecked failed: ev=%+v err=%v", ev1, err)
	}

	if _, err := store.AppendStreamChecked(ctx, tenant, Input{
		ID: "s-aborted", Actor: "alice", Action: "invoice.created", Resource: "inv/2", Data: json.RawMessage(`{"paise":200}`),
	}, baseOpts, func(HistorySummary) error { return errors.New("refuse write") }); err == nil {
		t.Fatal("expected check failure to reject append")
	}

	retryEv, err := store.AppendStreamChecked(ctx, tenant, Input{
		ID: "s-1", Actor: "alice", Action: "invoice.created", Resource: "inv/1", Data: json.RawMessage(`{"paise":100}`),
	}, baseOpts, func(summary HistorySummary) error {
		m, ok := summary.MatchedEvent()
		if !ok || m.ID != "s-1" {
			return errors.New("expected matched s-1")
		}
		m.Data[0] = 'X' // must not corrupt store retry comparison
		return nil
	})
	if err != nil || retryEv.Sequence != 1 || retryEv.HashChain != ev1.HashChain {
		t.Fatalf("idempotent retry failed: got=%+v err=%v", retryEv, err)
	}

	if _, err := store.AppendStreamChecked(ctx, tenant, Input{
		ID: "s-1", Actor: "alice", Action: "invoice.created", Resource: "inv/1", Data: json.RawMessage(`{"paise":999}`),
	}, baseOpts, func(HistorySummary) error { return nil }); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	// 2. Concurrent writers across two pools + concurrent StreamVerify reader (REPEATABLE READ isolation).
	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers+2)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st := store
			if i%2 == 1 {
				st = store2
			}
			_, e := st.AppendStreamChecked(ctx, tenant, Input{
				ID:       fmt.Sprintf("concurrent-%d", i),
				Actor:    "worker",
				Action:   "batch.item",
				Resource: fmt.Sprintf("item/%d", i),
				Data:     json.RawMessage(fmt.Sprintf(`{"idx":%d}`, i)),
			}, baseOpts, func(s HistorySummary) error {
				if !s.IsSealed() {
					return errors.New("unsealed summary")
				}
				return nil
			})
			if e != nil {
				errs <- e
			}
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 4; j++ {
			s, e := reader.StreamVerify(ctx, tenant, baseOpts)
			if e != nil || !s.IsSealed() {
				errs <- fmt.Errorf("concurrent StreamVerify: sealed=%v err=%v", s.IsSealed(), e)
				return
			}
		}
	}()
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("concurrent run failed: %v", e)
	}

	// 3. Multi-prefix + receipt capture parity across app, reader, and publisher roles.
	fullOpts := StreamOptions{
		PrefixTargets:         []int64{0, 1, 5, 9},
		CaptureSeqFrom:        1,
		CaptureSeqTo:          9,
		ValidateEventMetadata: true,
		MaxEvents:             9,
		MaxBytes:              DefaultStreamMaxBytes,
	}
	records, err := store.Records(ctx, tenant)
	if err != nil || len(records) != 9 {
		t.Fatalf("Records failed: len=%d err=%v", len(records), err)
	}
	hashes := make([]string, len(records))
	for i, r := range records {
		hashes[i] = r.HashChain
	}
	for name, fn := range map[string]func() (HistorySummary, error){
		"app":       func() (HistorySummary, error) { return store.StreamVerify(ctx, tenant, fullOpts) },
		"reader":    func() (HistorySummary, error) { return reader.StreamVerify(ctx, tenant, fullOpts) },
		"publisher": func() (HistorySummary, error) { return pubStore.StreamVerify(ctx, tenant, fullOpts) },
	} {
		summary, err := fn()
		if err != nil || !summary.IsSealed() || !summary.MetadataValidated() || summary.VerifiedCount() != 9 {
			t.Fatalf("%s StreamVerify failed: sealed=%v meta=%v count=%d err=%v", name, summary.IsSealed(), summary.MetadataValidated(), summary.VerifiedCount(), err)
		}
		for _, b := range []int64{1, 5, 9} {
			c, ok := summary.Prefix(b)
			if !ok || c.MerkleRoot != auditproof.CalculateMerkleRoot(hashes[:b]) || c.HeadHash != records[b-1].HashChain {
				t.Fatalf("%s prefix %d mismatch: %+v", name, b, c)
			}
		}
		for _, r := range records {
			ref, ok := summary.EventRef(r.Sequence)
			if !ok || ref.ID != r.ID || ref.HashChain != r.HashChain {
				t.Fatalf("%s ref mismatch at seq %d", name, r.Sequence)
			}
		}
	}

	// 4. Real PG ErrSnapshotLimit (count & accounted bytes).
	if s, err := reader.StreamVerify(ctx, tenant, StreamOptions{MaxEvents: 8, MaxBytes: DefaultStreamMaxBytes}); !errors.Is(err, ErrSnapshotLimit) || s.IsSealed() {
		t.Fatalf("expected ErrSnapshotLimit on MaxEvents=8, got sealed=%v err=%v", s.IsSealed(), err)
	}
	if s, err := reader.StreamVerify(ctx, tenant, StreamOptions{MaxEvents: 100, MaxBytes: 100}); !errors.Is(err, ErrSnapshotLimit) || s.IsSealed() {
		t.Fatalf("expected ErrSnapshotLimit on MaxBytes=100, got sealed=%v err=%v", s.IsSealed(), err)
	}

	// 5. Global publication_admission backpressure (AP002): new append denied, identical retry succeeds without new work, conflict returns ErrConflict.
	var pendingCount int64
	if err := admin.QueryRow(ctx, `SELECT pending_count FROM auditproof.publication_admission WHERE id=1`).Scan(&pendingCount); err != nil {
		t.Fatal(err)
	}
	if pendingCount != 9 {
		t.Fatalf("expected pending_count=9, got %d", pendingCount)
	}
	if _, err := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=$1 WHERE id=1`, pendingCount); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendStreamChecked(ctx, tenant, Input{
		ID: "at-cap-new", Actor: "alice", Action: "x", Resource: "y", Data: json.RawMessage(`{}`),
	}, baseOpts, func(HistorySummary) error { return nil }); !errors.Is(err, ErrBackpressure) {
		t.Fatalf("expected ErrBackpressure at capacity, got %v", err)
	}
	atCapRetry, err := store.AppendStreamChecked(ctx, tenant, Input{
		ID: "s-1", Actor: "alice", Action: "invoice.created", Resource: "inv/1", Data: json.RawMessage(`{"paise":100}`),
	}, baseOpts, func(HistorySummary) error { return nil })
	if err != nil || atCapRetry.Sequence != 1 {
		t.Fatalf("identical retry at capacity failed: %+v err=%v", atCapRetry, err)
	}
	if _, err := store.AppendStreamChecked(ctx, tenant, Input{
		ID: "s-1", Actor: "alice", Action: "invoice.created", Resource: "inv/1", Data: json.RawMessage(`{"paise":123}`),
	}, baseOpts, func(HistorySummary) error { return nil }); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflict retry at capacity expected ErrConflict, got %v", err)
	}
	var pendingAfter, workCount int64
	if err := admin.QueryRow(ctx, `SELECT pending_count FROM auditproof.publication_admission WHERE id=1`).Scan(&pendingAfter); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.publication_work WHERE tenant_id=$1`, tenant).Scan(&workCount); err != nil {
		t.Fatal(err)
	}
	if pendingAfter != 9 || workCount != 9 {
		t.Fatalf("accounting drifted at capacity: pending=%d work=%d, want 9/9", pendingAfter, workCount)
	}
	if _, err := admin.Exec(ctx, `UPDATE auditproof.publication_admission SET capacity=1000 WHERE id=1`); err != nil {
		t.Fatal(err)
	}

	// 6. Lock-wait cancellation on AppendStreamChecked: callback is never called, history unchanged.
	lockTx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockTx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, auditproof.AdvisoryLockKey("auditproof.events", tenant)); err != nil {
		_ = lockTx.Rollback(ctx)
		t.Fatal(err)
	}
	lockCtx, lockCancel := context.WithTimeout(ctx, 50*time.Millisecond)
	called := false
	_, lockErr := store.AppendStreamChecked(lockCtx, tenant, Input{
		ID: "lock-wait", Actor: "alice", Action: "x", Resource: "y", Data: json.RawMessage(`{}`),
	}, baseOpts, func(HistorySummary) error {
		called = true
		return nil
	})
	lockCancel()
	_ = lockTx.Rollback(ctx)
	if !errors.Is(lockErr, context.DeadlineExceeded) || called {
		t.Fatalf("expected DeadlineExceeded with called=false, got err=%v called=%v", lockErr, called)
	}

	// 7. Saturated concurrency semaphore respects context deadline.
	sat := &Store{pool: store.pool, streamSem: make(chan struct{}, 1)}
	sat.streamSem <- struct{}{}
	shortCtx, shortCancel := context.WithTimeout(ctx, 25*time.Millisecond)
	if s, err := sat.StreamVerify(shortCtx, tenant, baseOpts); !errors.Is(err, context.DeadlineExceeded) || s.IsSealed() {
		shortCancel()
		t.Fatalf("saturated streamSem expected DeadlineExceeded, got sealed=%v err=%v", s.IsSealed(), err)
	}
	shortCancel()
	<-sat.streamSem

	// 8. Privileged DB tamper (preserving ENABLE ALWAYS TRIGGER guards inside a tx) detected immediately.
	tamperTx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tamperTx.Exec(ctx, `ALTER TABLE auditproof.events DISABLE TRIGGER auditproof_immutable_rows`); err != nil {
		_ = tamperTx.Rollback(ctx)
		t.Fatalf("privileged tamper disable trigger: %v", err)
	}
	if _, err := tamperTx.Exec(ctx, `UPDATE auditproof.events SET actor='dba-tampered' WHERE tenant_id=$1 AND sequence=4`, tenant); err != nil {
		_ = tamperTx.Rollback(ctx)
		t.Fatalf("privileged tamper update: %v", err)
	}
	if _, err := tamperTx.Exec(ctx, `ALTER TABLE auditproof.events ENABLE ALWAYS TRIGGER auditproof_immutable_rows`); err != nil {
		_ = tamperTx.Rollback(ctx)
		t.Fatalf("privileged tamper restore trigger: %v", err)
	}
	if err := tamperTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if s, err := reader.StreamVerify(ctx, tenant, baseOpts); !errors.Is(err, ErrIntegrity) || s.IsSealed() {
		t.Fatalf("StreamVerify missed privileged tamper: sealed=%v err=%v", s.IsSealed(), err)
	}
	if _, err := store.AppendStreamChecked(ctx, tenant, Input{
		ID: "after-tamper", Actor: "alice", Action: "x", Resource: "y", Data: json.RawMessage(`{}`),
	}, baseOpts, func(HistorySummary) error { return nil }); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("AppendStreamChecked missed privileged tamper: %v", err)
	}
}
