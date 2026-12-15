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
	type sample struct {
		Index     int     `json:"index"`
		Status    int     `json:"status"`
		LatencyMS float64 `json:"scheduled_commit_ms"`
		PublishMS float64 `json:"local_publish_ms"`
		Skipped   bool    `json:"skipped"`
		Error     bool    `json:"transport_error"`
	}
	samples := make([]sample, 0, seconds)
	latencies := []float64{}
	accepted := map[string]ledger.Event{}
	attempted := map[string]string{}
	started := time.Now()
	result := map[string]any{"status": "FAIL", "duration_requested_seconds": seconds, "offered": seconds, "rate_events_per_second": 1, "tenants": 1, "initial_events": 0, "data_bytes_per_event": 1024, "limits": []string{"Short single-tenant1/s calibration, not B1/B4/million-event acceptance.", "API/signer/worker/driver share one Go test process; combined resource samples cannot isolate service overhead.", "Custody transport is synthetic local storage, not independently administered AWS.", "No race instrumentation in timed lane; correctness checks run separately."}}
	defer func() {
		result["elapsed_seconds"] = time.Since(started).Seconds()
		b, e := json.MarshalIndent(result, "", "  ")
		if e != nil {
			t.Error("encode calibration result")
			return
		}
		if e = os.WriteFile(filepath.Join(dir, "result.json"), append(b, '\n'), 0600); e != nil {
			t.Error("write calibration result")
		}
	}()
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
	for i := 0; i < seconds; i++ {
		due := started.Add(time.Duration(i) * time.Second)
		if wait := time.Until(due); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				t.Fatal("calibration canceled")
			}
		}
		s := sample{Index: i}
		if time.Since(due) >= time.Second {
			s.Skipped = true
			samples = append(samples, s)
			continue
		}
		id := fmt.Sprintf("calibration-%06d", i)
		body := fmt.Sprintf(`{"id":%q,"actor":"synthetic-calibration","action":"calibration.append","resource":"local-load","data":%s}`, id, data)
		attempted[id] = body
		status, event, e := post(body)
		s.Status = status
		s.Error = e != nil
		s.LatencyMS = float64(time.Since(due)) / float64(time.Millisecond)
		latencies = append(latencies, s.LatencyMS)
		if e == nil && status == 201 {
			if event.ID != id || event.TenantID != f.Tenant || !bytes.Equal(event.Data, []byte(data)) {
				t.Fatal("response differs from submitted semantic fields")
			}
			accepted[id] = event
			publicationStarted := time.Now()
			f.Policy.Now = time.Now().UTC()
			f.Sign(t, true)
			work, e := f.Worker(strings.Repeat("b", 64)).RunOnce(ctx)
			if e != nil || work.Result == nil {
				t.Fatal("local durable publication failed")
			}
			s.PublishMS = float64(time.Since(publicationStarted)) / float64(time.Millisecond)
		}
		samples = append(samples, s)
		if i%10 == 0 {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			progress := map[string]any{"offered_so_far": i + 1, "accepted": len(accepted), "heap_alloc_bytes": m.HeapAlloc, "goroutines": runtime.NumGoroutine()}
			b, _ := json.Marshal(progress)
			if e = os.WriteFile(filepath.Join(dir, "progress.json"), b, 0600); e != nil {
				t.Fatal("write calibration progress")
			}
		}
	}
	// Keep the observation window fixed; don't stop just after the last request.
	if wait := time.Until(started.Add(time.Duration(seconds) * time.Second)); wait > 0 {
		time.Sleep(wait)
	}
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
