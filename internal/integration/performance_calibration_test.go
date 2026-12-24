package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

func calibrationQuantile(values []float64, q float64) float64 {
	if len(values) == 0 {
		return 0
	}
	copyValues := append([]float64(nil), values...)
	sort.Float64s(copyValues)
	index := int(float64(len(copyValues)) * q)
	if float64(index) < float64(len(copyValues))*q {
		index++
	}
	if index < 1 {
		index = 1
	}
	if index > len(copyValues) {
		index = len(copyValues)
	}
	return copyValues[index-1]
}
func TestCalibrationQuantiles(t *testing.T) {
	v := []float64{4, 1, 3, 2}
	if calibrationQuantile(v, .5) != 2 || calibrationQuantile(v, .99) != 4 || calibrationQuantile(nil, .95) != 0 || v[0] != 4 {
		t.Fatal("nearest-rank quantile or input preservation")
	}
}

// Synthetic local custody and an in-process API/signer/driver are intentional:
// this is a bounded thermal calibration, not independent AWS or B1 acceptance.
func TestPerformanceCalibration(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_PERF64_DIR")
	if dir == "" {
		t.Skip("requires approved performance coordinator")
	}
	seconds, err := strconv.Atoi(os.Getenv("AUDITPROOF_PERF64_SECONDS"))
	if err != nil || seconds < 2 || seconds > 3600 {
		t.Fatal("calibration duration outside2..3600 seconds")
	}
	if !filepath.IsAbs(dir) {
		t.Fatal("absolute coordinator output required")
	}
	f := newRecoveryFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds+90)*time.Second)
	defer cancel()
	f.Ctx = ctx
	server := httptest.NewServer(f.Server)
	defer server.Close()
	client := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	samples := make([]calibrationSample, seconds)
	for i := range samples {
		samples[i].Index = i
	}
	latencies := []float64{}
	accepted := map[string]ledger.Event{}
	attempted := map[string]string{}
	started := time.Now()
	var mu sync.Mutex
	result := map[string]any{"status": "FAIL", "duration_requested_seconds": seconds, "offered": seconds, "rate_events_per_second": 1, "tenants": 1, "initial_events": 0, "data_bytes_per_event": 1024, "utc_start": started.UTC().Format(time.RFC3339Nano), "utc_window_end": started.Add(time.Duration(seconds) * time.Second).UTC().Format(time.RFC3339Nano), "limits": []string{"In-process streaming signer adapter, not CLI deployment performance.", "API/signer/publication/driver share one Go process; resource samples cannot isolate service overhead.", "Synthetic local custody, not independently administered AWS or B1 acceptance.", "Resource cap is not a measured heap claim."}}
	persist := func() error {
		result["samples"] = samples
		result["attempted"] = len(attempted)
		result["accepted"] = len(accepted)
		offered, unsent, timeouts, errors, rejected, retained, inflight := 0, 0, 0, 0, 0, 0, 0
		for _, s := range samples {
			if s.Attempted || s.Skipped {
				offered++
			}
			if s.Skipped {
				unsent++
			}
			if s.Timeout {
				timeouts++
			}
			if s.Error {
				errors++
			}
			if s.Attempted && !s.Completed {
				inflight++
			}
			if s.Completed && !s.Accepted && !s.Error {
				rejected++
			}
			if s.Retained {
				retained++
			}
		}
		result["offered_so_far"], result["unsent"], result["timeouts"], result["transport_errors"], result["rejected"] = offered, unsent, timeouts, errors, rejected
		result["in_flight"] = inflight
		result["pending"] = len(accepted) - retained
		result["local_retained"] = retained
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		result["heap_alloc_bytes"], result["goroutines"] = m.HeapAlloc, runtime.NumGoroutine()
		result["elapsed_seconds"] = time.Since(started).Seconds()
		if e := calibrationAtomicJSON(filepath.Join(dir, "progress.json"), result); e != nil {
			return e
		}
		return calibrationAtomicJSON(filepath.Join(dir, "result.json"), result)
	}
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		if t.Failed() {
			if _, ok := result["last_failure"]; !ok {
				result["last_failure"] = "final calibration assertion failed; see Go test output"
			}
		}
		result["utc_end"] = time.Now().UTC().Format(time.RFC3339Nano)
		if e := persist(); e != nil {
			t.Error(e)
		}
	}()
	recordError := func(e error) {
		mu.Lock()
		defer mu.Unlock()
		result["last_failure"] = e.Error()
		if err := persist(); err != nil {
			result["last_failure"] = err.Error()
		}
	}
	if e := persist(); e != nil {
		t.Fatal(e)
	}
	post := func(body string) (int, ledger.Event, error) {
		req, e := http.NewRequestWithContext(ctx, "POST", server.URL+"/api/events", strings.NewReader(body))
		if e != nil {
			return 0, ledger.Event{}, e
		}
		req.Host = "localhost"
		req.Header.Set("Authorization", "Bearer synthetic-integration-writer")
		req.Header.Set("Content-Type", "application/json")
		response, e := client.Do(req)
		if e != nil {
			return 0, ledger.Event{}, e
		}
		defer response.Body.Close()
		raw, e := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if e != nil {
			return response.StatusCode, ledger.Event{}, e
		}
		var event ledger.Event
		if response.StatusCode == 201 {
			e = json.Unmarshal(raw, &event)
		}
		return response.StatusCode, event, e
	}
	data := fmt.Sprintf(`{"pad":%q}`, strings.Repeat("x", 1014))
	if len(data) != 1024 {
		t.Fatal("literal payload size")
	}
	type retainedTiming struct {
		at               time.Time
		signMS, workerMS float64
	}
	retained := map[int64]retainedTiming{}
	applyRetained := func(i int, event ledger.Event) {
		if r, ok := retained[event.Sequence]; ok {
			s := &samples[i]
			s.Retained = true
			s.SignMS = r.signMS
			s.WorkerMS = r.workerMS
			s.PublishMS = float64(r.at.Sub(started.Add(time.Duration(i)*time.Second))) / float64(time.Millisecond)
		}
	}
	var workerFailure error
	calibrationDispatch(ctx, seconds, time.Second, started, func(requestCtx context.Context, i int, due time.Time) {
		id := fmt.Sprintf("calibration-%06d", i)
		body := fmt.Sprintf(`{"id":%q,"actor":"synthetic-calibration","action":"calibration.append","resource":"local-load","data":%s}`, id, data)
		mu.Lock()
		attempted[id] = body
		samples[i].Attempted = true
		if e := persist(); e != nil {
			workerFailure = e
		}
		mu.Unlock()
		status, event, e := post(body)
		mu.Lock()
		defer mu.Unlock()
		s := &samples[i]
		s.Completed = true
		s.Status = status
		s.Error = e != nil
		s.LatencyMS = float64(time.Since(due)) / float64(time.Millisecond)
		if e != nil {
			result["last_failure"] = e.Error()
			if ne, ok := e.(interface{ Timeout() bool }); ok {
				s.Timeout = ne.Timeout()
			}
		}
		latencies = append(latencies, s.LatencyMS)
		if e == nil && status == 201 {
			if event.ID != id || event.TenantID != f.Tenant || !bytes.Equal(event.Data, []byte(data)) {
				workerFailure = fmt.Errorf("response differs from submitted semantic fields")
			} else {
				accepted[id] = event
				s.Accepted = true
				applyRetained(i, event)
			}
		}
		if e := persist(); e != nil {
			workerFailure = e
		}
	}, func(i int) {
		mu.Lock()
		defer mu.Unlock()
		samples[i].Skipped = true
		if e := persist(); e != nil {
			workerFailure = e
		}
	}, func(workerCtx context.Context) error {
		mu.Lock()
		pending := len(accepted) > len(retained)
		mu.Unlock()
		if !pending {
			return nil
		}
		signStart := time.Now()
		if e := calibrationSign(workerCtx, f); e != nil {
			return e
		}
		signMS := float64(time.Since(signStart)) / float64(time.Millisecond)
		workerStart := time.Now()
		work, e := f.Worker(strings.Repeat("b", 64)).RunOnce(workerCtx)
		if e != nil {
			return e
		}
		if work.Result == nil {
			return fmt.Errorf("local durable publication missing result")
		}
		mu.Lock()
		defer mu.Unlock()
		// Publication is serialized in history sequence, independent of HTTP response order.
		sequence := work.Result.State.Receipt.Sequence
		retained[sequence] = retainedTiming{at: time.Now(), signMS: signMS, workerMS: float64(time.Since(workerStart)) / float64(time.Millisecond)}
		for id, event := range accepted {
			if event.Sequence == sequence {
				var i int
				if _, e := fmt.Sscanf(id, "calibration-%06d", &i); e != nil {
					return e
				}
				applyRetained(i, event)
			}
		}
		return persist()
	}, func(e error) { recordError(e); mu.Lock(); workerFailure = e; mu.Unlock(); cancel() })
	if workerFailure != nil {
		result["last_failure"] = workerFailure.Error()
		t.Fatal(workerFailure)
	}
	// Keep the observation window fixed; don't stop just after the last request.
	if wait := time.Until(started.Add(time.Duration(seconds) * time.Second)); wait > 0 {
		time.Sleep(wait)
	}
	result["utc_final_check_start"] = time.Now().UTC().Format(time.RFC3339Nano)
	events, e := f.Reader.ReaderSnapshot(ctx, f.Tenant, 10000, 16<<20)
	if e != nil || ledger.VerifyEvents(f.Tenant, events) != nil {
		t.Fatal("final committed history invalid")
	}
	for _, event := range events {
		if _, ok := attempted[event.ID]; !ok {
			t.Fatal("unexpected committed event")
		}
		if ack, ok := accepted[event.ID]; ok && !reflect.DeepEqual(ack, event) {
			t.Fatal("acknowledged event changed")
		}
	}
	present := map[string]bool{}
	for _, event := range events {
		present[event.ID] = true
	}
	for id := range accepted {
		if !present[id] {
			t.Fatal("acknowledged event lost")
		}
	}
	view, e := f.Provider.Load(ctx, f.Tenant)
	if e != nil || publication.ValidateHistory(view.Accepted, events, view.Policy, false) != nil {
		t.Fatal("final local protected trust invalid")
	}
	eventCount, pending, completions := f.Counts(t)
	result["samples"] = samples
	result["attempted"] = len(attempted)
	result["accepted"] = len(accepted)
	result["not_accepted"] = seconds - len(accepted)
	result["committed_events"] = eventCount
	result["pending"] = pending
	result["completions"] = completions
	result["p50_scheduled_commit_ms"] = calibrationQuantile(latencies, .5)
	result["p95_scheduled_commit_ms"] = calibrationQuantile(latencies, .95)
	result["p99_scheduled_commit_ms"] = calibrationQuantile(latencies, .99)
	result["latency_scope"] = "all attempted requests, including errors; unsent arrivals are counted as failures separately"
	if len(accepted) > 0 {
		first := events[0]
		status, replay, e := post(attempted[first.ID])
		if e != nil || status != 201 || !reflect.DeepEqual(first, replay) {
			t.Fatal("exact retry changed event")
		}
		changed := strings.Replace(attempted[first.ID], "synthetic-calibration", "changed-calibration", 1)
		status, _, e = post(changed)
		if e != nil || status != 409 {
			t.Fatal("conflicting retry not rejected")
		}
		after, e := f.Reader.ReaderSnapshot(ctx, f.Tenant, 10000, 16<<20)
		if e != nil || !reflect.DeepEqual(events, after) {
			t.Fatal("retry modified history")
		}
		result["retry_and_conflict_verified"] = true
	}
	if eventCount != int64(len(accepted)) || pending != 0 || completions != eventCount || len(accepted) != seconds {
		t.Error("calibration had unsent/failed/ambiguous requests or undrained work")
		return
	}
	result["status"] = "PASS_CALIBRATION_ONLY"
	result["acknowledged_history_and_local_trust_verified"] = true
}
