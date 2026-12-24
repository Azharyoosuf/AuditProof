package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/evidence"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

type streamTrackingStore struct {
	*retainedHTTPStore
	streamVerifyCalls   int
	appendStreamCalls   int
	readerSnapshotCalls int
	appendCheckedCalls  int
	recordsCalls        int
	streamErr           error
	appendErr           error
}

func (s *streamTrackingStore) Records(_ context.Context, tenant string) ([]ledger.Event, error) {
	s.recordsCalls++
	out := make([]ledger.Event, len(s.events[tenant]))
	copy(out, s.events[tenant])
	return out, nil
}

func (s *streamTrackingStore) ReaderSnapshot(ctx context.Context, tenant string, maxEvents int, maxBytes int64) ([]ledger.Event, error) {
	s.readerSnapshotCalls++
	return s.retainedHTTPStore.ReaderSnapshot(ctx, tenant, maxEvents, maxBytes)
}

func (s *streamTrackingStore) AppendChecked(ctx context.Context, tenant string, in ledger.Input, check func([]ledger.Event) error) (ledger.Event, error) {
	s.appendCheckedCalls++
	return s.retainedHTTPStore.AppendChecked(ctx, tenant, in, check)
}

func (s *streamTrackingStore) StreamVerify(_ context.Context, tenant string, opts ledger.StreamOptions) (ledger.HistorySummary, error) {
	s.streamVerifyCalls++
	if s.streamErr != nil {
		return ledger.HistorySummary{}, s.streamErr
	}
	return ledger.SummarizeEvents(tenant, s.events[tenant], opts)
}

func (s *streamTrackingStore) AppendStreamChecked(_ context.Context, tenant string, in ledger.Input, opts ledger.StreamOptions, check func(ledger.HistorySummary) error) (ledger.Event, error) {
	s.appendStreamCalls++
	in, err := ledger.ValidateInput(tenant, in)
	if err != nil {
		return ledger.Event{}, err
	}
	opts.MatchEventID = in.ID
	summary, err := ledger.SummarizeEvents(tenant, s.events[tenant], opts)
	if err != nil {
		return ledger.Event{}, err
	}
	if err := check(summary); err != nil {
		return ledger.Event{}, err
	}
	if existing, ok := summary.MatchedEvent(); ok {
		if existing.Actor != in.Actor || existing.Action != in.Action || existing.Resource != in.Resource || !bytes.Equal(existing.Data, in.Data) {
			return ledger.Event{}, ledger.ErrConflict
		}
		return existing, nil
	}
	if s.appendErr != nil {
		return ledger.Event{}, s.appendErr
	}
	list := s.events[tenant]
	prev := proof.GenesisHash
	if len(list) > 0 {
		prev = list[len(list)-1].HashChain
	}
	ev := ledger.Event{
		TenantID:   tenant,
		Sequence:   int64(len(list) + 1),
		ID:         in.ID,
		Actor:      in.Actor,
		Action:     in.Action,
		Resource:   in.Resource,
		OccurredAt: proof.NormalizeTimestampUTC(time.Now()),
		Data:       in.Data,
	}
	ev.HashChain = proof.ComputeHashV2(ledger.Domain(tenant), prev, ev.Record().Fields...)
	s.events[tenant] = append(list, ev)
	return ev, nil
}

func TestRetainedHTTPStatusReadinessAndAppendUseStreamingWhileExportPreservesV1(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 2, 2)
	tracker := &streamTrackingStore{retainedHTTPStore: f.store}
	f.server.cfg.Store = tracker

	// 1. GET /api/status must use StreamVerify only (never ReaderSnapshot).
	resp := retainedHTTPRequest(f.server, "GET", "/api/status", "", "synthetic-retained-reader")
	if resp.Code != 200 {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
	if tracker.streamVerifyCalls != 1 || tracker.readerSnapshotCalls != 0 {
		t.Fatalf("status calls: streamVerify=%d readerSnapshot=%d, want 1/0", tracker.streamVerifyCalls, tracker.readerSnapshotCalls)
	}

	// 2. GET /api/readiness must use StreamVerify only (never ReaderSnapshot).
	resp = retainedHTTPRequest(f.server, "GET", "/api/readiness", "", "synthetic-retained-reader")
	if resp.Code != 200 {
		t.Fatalf("readyz=%d body=%s", resp.Code, resp.Body.String())
	}
	if tracker.streamVerifyCalls != 2 || tracker.readerSnapshotCalls != 0 {
		t.Fatalf("readyz calls: streamVerify=%d readerSnapshot=%d, want 2/0", tracker.streamVerifyCalls, tracker.readerSnapshotCalls)
	}

	// 3. GET /api/export preserves bounded v1 snapshot path (calls ReaderSnapshot).
	resp = retainedHTTPRequest(f.server, "GET", "/api/export", "", "synthetic-retained-reader")
	if resp.Code != 200 {
		t.Fatalf("export=%d body=%s", resp.Code, resp.Body.String())
	}
	if tracker.readerSnapshotCalls != 1 {
		t.Fatalf("export should use bounded ReaderSnapshot, got %d", tracker.readerSnapshotCalls)
	}

	// 4. POST /api/events uses AppendStreamChecked (never AppendChecked).
	resp = retainedHTTPRequest(f.server, "POST", "/api/events", retainedHTTPEvent, "synthetic-retained-writer")
	if resp.Code != 201 {
		t.Fatalf("append=%d body=%s", resp.Code, resp.Body.String())
	}
	if tracker.appendStreamCalls != 1 || tracker.appendCheckedCalls != 0 {
		t.Fatalf("append calls: appendStream=%d appendChecked=%d, want 1/0", tracker.appendStreamCalls, tracker.appendCheckedCalls)
	}

	// 5. Tampered chain: GET /api/status returns 200 with valid=false, checkpoint_status=invalid;
	// GET /api/readiness returns 503 with ready=false; POST /api/events returns 409.
	f.store.events["synthetic-retained"][0].Actor = "tampered-actor"
	resp = retainedHTTPRequest(f.server, "GET", "/api/status", "", "synthetic-retained-reader")
	if resp.Code != 200 {
		t.Fatalf("tampered status=%d body=%s", resp.Code, resp.Body.String())
	}
	var st status
	if err := json.Unmarshal(resp.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Verification.Valid || st.CheckpointStatus != "invalid" {
		t.Fatalf("tampered status must report invalid, got %+v", st)
	}
	resp = retainedHTTPRequest(f.server, "GET", "/api/readiness", "", "synthetic-retained-reader")
	if resp.Code != 503 {
		t.Fatalf("tampered readyz=%d, want 503", resp.Code)
	}
	resp = retainedHTTPRequest(f.server, "POST", "/api/events", `{"id":"new-evt","actor":"a","action":"b","resource":"c","data":{}}`, "synthetic-retained-writer")
	if resp.Code != 409 {
		t.Fatalf("tampered append=%d, want 409", resp.Code)
	}

	// 6. ErrSnapshotLimit on /api/status returns 503 history_snapshot_limit; ErrBackpressure on POST /api/events returns 503 + Retry-After.
	tracker.streamErr = ledger.ErrSnapshotLimit
	resp = retainedHTTPRequest(f.server, "GET", "/api/status", "", "synthetic-retained-reader")
	if resp.Code != 503 || !bytes.Contains(resp.Body.Bytes(), []byte("history_snapshot_limit")) {
		t.Fatalf("status limit=%d body=%s", resp.Code, resp.Body.String())
	}
	tracker.streamErr = nil

	f2 := retainedHTTPFixtureNew(t, 2, 2)
	tracker2 := &streamTrackingStore{retainedHTTPStore: f2.store, appendErr: ledger.ErrBackpressure}
	f2.server.cfg.Store = tracker2
	resp = retainedHTTPRequest(f2.server, "POST", "/api/events", `{"id":"bp-evt","actor":"a","action":"b","resource":"c","data":{}}`, "synthetic-retained-writer")
	if resp.Code != 503 || resp.Header().Get("Retry-After") != "5" {
		t.Fatalf("backpressure=%d retry-after=%q body=%s", resp.Code, resp.Header().Get("Retry-After"), resp.Body.String())
	}
	// Identical retry at backpressure still succeeds (201) and conflict returns 409.
	ev1 := f2.store.events["synthetic-retained"][0]
	retryBody, _ := json.Marshal(map[string]any{"id": ev1.ID, "actor": ev1.Actor, "action": ev1.Action, "resource": ev1.Resource, "data": json.RawMessage(ev1.Data)})
	resp = retainedHTTPRequest(f2.server, "POST", "/api/events", string(retryBody), "synthetic-retained-writer")
	if resp.Code != 201 {
		t.Fatalf("retry at backpressure=%d body=%s", resp.Code, resp.Body.String())
	}
	conflictBody, _ := json.Marshal(map[string]any{"id": ev1.ID, "actor": "different-actor", "action": ev1.Action, "resource": ev1.Resource, "data": json.RawMessage(ev1.Data)})
	resp = retainedHTTPRequest(f2.server, "POST", "/api/events", string(conflictBody), "synthetic-retained-writer")
	if resp.Code != 409 {
		t.Fatalf("conflict at backpressure=%d body=%s", resp.Code, resp.Body.String())
	}
}

func TestLegacyModeStreamingStatusExportSeparationAndCapacityGuard(t *testing.T) {
	pub, priv, err := proof.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	const tenant = "legacy-stream-tenant"
	dir := evidence.Directory{Path: t.TempDir()}

	// Seed 10,000 valid events (at exact capacity) and seal a checkpoint at 10,000.
	events := make([]ledger.Event, int(ledger.DefaultStreamMaxEvents))
	hashes := make([]string, len(events))
	prev := proof.GenesisHash
	base := proof.NormalizeTimestampUTC(time.Now().Add(-time.Minute))
	for i := range events {
		e := ledger.Event{
			TenantID:   tenant,
			Sequence:   int64(i + 1),
			ID:         "leg-" + string(rune('a'+(i%26))) + "-" + time.Duration(i).String(),
			Actor:      "alice",
			Action:     "act",
			Resource:   "res",
			OccurredAt: base,
			Data:       json.RawMessage(`{}`),
		}
		e.HashChain = proof.ComputeHashV2(ledger.Domain(tenant), prev, e.Record().Fields...)
		events[i] = e
		hashes[i] = e.HashChain
		prev = e.HashChain
	}
	if _, err := dir.Seal(tenant, nil, pub, priv, time.Now().Add(-2*time.Minute).UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := dir.Seal(tenant, events, pub, priv, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	rawStore := &retainedHTTPStore{events: map[string][]ledger.Event{tenant: events}}
	tracker := &streamTrackingStore{retainedHTTPStore: rawStore}
	srv, err := New(Config{
		Store:            tracker,
		Credentials:      []Credential{{TenantID: tenant, Role: "writer", TokenHash: TokenHash("leg-writer")}, {TenantID: tenant, Role: "reader", TokenHash: TokenHash("leg-reader")}},
		PublicKey:        pub,
		Checkpoints:      dir,
		Origin:           "http://localhost",
		MaxCheckpointAge: time.Hour,
		Static:           http.NotFoundHandler(),
	})
	if err != nil {
		t.Fatal(err)
	}

	req := func(method, path, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost"+path, bytes.NewBufferString(body))
		r.Host = "localhost"
		r.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}

	// GET /api/status uses StreamVerify only (0 Records calls).
	w := req("GET", "/api/status", "", "leg-reader")
	if w.Code != 200 || tracker.streamVerifyCalls != 1 || tracker.recordsCalls != 0 {
		t.Fatalf("legacy status=%d stream=%d records=%d body=%s", w.Code, tracker.streamVerifyCalls, tracker.recordsCalls, w.Body.String())
	}

	// POST /api/events with a NEW event at 10,000 events must fail closed with 503 history_snapshot_limit
	// (regression: previously committed #10,001 and bricked /api/status).
	w = req("POST", "/api/events", `{"id":"over-cap","actor":"alice","action":"act","resource":"res","data":{}}`, "leg-writer")
	if w.Code != 503 || !bytes.Contains(w.Body.Bytes(), []byte("history_snapshot_limit")) {
		t.Fatalf("legacy append at cap=%d body=%s", w.Code, w.Body.String())
	}
	if len(rawStore.events[tenant]) != int(ledger.DefaultStreamMaxEvents) {
		t.Fatalf("legacy append at cap mutated history length to %d", len(rawStore.events[tenant]))
	}

	// Identical retry at 10,000 capacity still succeeds (201), and conflict returns 409.
	retryBody, _ := json.Marshal(map[string]any{"id": events[0].ID, "actor": events[0].Actor, "action": events[0].Action, "resource": events[0].Resource, "data": json.RawMessage(events[0].Data)})
	w = req("POST", "/api/events", string(retryBody), "leg-writer")
	if w.Code != 201 {
		t.Fatalf("legacy retry at cap=%d body=%s", w.Code, w.Body.String())
	}

	// GET /api/export preserves legacy evidence.Bundle via Records().
	w = req("GET", "/api/export", "", "leg-reader")
	if w.Code != 200 || tracker.recordsCalls != 1 {
		t.Fatalf("legacy export=%d records=%d", w.Code, tracker.recordsCalls)
	}
}
