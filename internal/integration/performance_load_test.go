package integration_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	proof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

// perfLoadDispatch has no publication dependency. Every scheduled slot has exactly
// one outcome, including arrivals that expire while the bounded queue is full.
func perfLoadDispatch(ctx context.Context, n, workers int, step time.Duration, start time.Time, attempt func(context.Context, int, time.Time), unsent func(int)) {
	jobs := make(chan int, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					unsent(i)
					continue
				}
				attempt(ctx, i, start.Add(time.Duration(i)*step))
			}
		}()
	}
	for i := 0; i < n; i++ {
		due := start.Add(time.Duration(i) * step)
		timer := time.NewTimer(max(0, time.Until(due)))
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
		}
		if ctx.Err() != nil || time.Since(due) >= step {
			unsent(i)
			continue
		}
		select {
		case jobs <- i:
		default:
			unsent(i)
		}
	}
	close(jobs)
	wg.Wait()
}

func TestPerfLoadDispatchBoundAndDenominator(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	block := make(chan struct{})
	done := make(chan struct{})
	var mu sync.Mutex
	seen := make([]int, 20)
	active, peak, missed := 0, 0, 0
	go func() {
		defer close(done)
		perfLoadDispatch(ctx, 20, 3, time.Millisecond, time.Now(), func(_ context.Context, i int, _ time.Time) {
			mu.Lock()
			seen[i]++
			active++
			peak = max(peak, active)
			mu.Unlock()
			<-block
			mu.Lock()
			active--
			mu.Unlock()
		}, func(i int) { mu.Lock(); seen[i]++; missed++; mu.Unlock() })
	}()
	time.Sleep(50 * time.Millisecond)
	close(block)
	<-done
	for i, n := range seen {
		if n != 1 {
			t.Fatalf("arrival %d has %d outcomes", i, n)
		}
	}
	if peak > 3 || missed < 14 {
		t.Fatalf("worker/queue bound: peak=%d unsent=%d", peak, missed)
	}
}
func TestPerfLoadDispatchCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	missed := 0
	perfLoadDispatch(ctx, 50, 50, time.Second, time.Now(), func(context.Context, int, time.Time) { t.Error("attempt after cancellation") }, func(int) { missed++ })
	if missed != 50 {
		t.Fatalf("canceled denominator %d", missed)
	}
}
func TestPerfLoadAtomicFailureEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.json")
	original := map[string]any{"status": "FAIL", "unsent": 3}
	if err := calibrationAtomicJSON(path, original); err != nil {
		t.Fatal(err)
	}
	if err := calibrationAtomicJSON(path, make(chan int)); err == nil {
		t.Fatal("unsupported result serialized")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if json.Unmarshal(raw, &got) != nil || got["status"] != "FAIL" || got["unsent"] != float64(3) {
		t.Fatal("failed update destroyed evidence")
	}
}

func TestPerformanceLoadIncrement(t *testing.T) {
	if os.Getenv("AUDITPROOF_PERF64_APPROVED") != "1" {
		t.Skip("requires owner-approved bounded fixture")
	}
	dir := os.Getenv("AUDITPROOF_PERF64_EXT_DIR")
	if !filepath.IsAbs(dir) {
		t.Fatal("absolute external output directory required")
	}
	seconds, rate, tenants, workers := 120, 10, 10, 10
	profile := os.Getenv("AUDITPROOF_PERF64_PROFILE")
	switch profile {
	case "b1-short":
	case "b2-burst":
		seconds, rate, tenants, workers = 60, 50, 1, 50
	default:
		t.Fatal("unknown bounded load profile")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds+60)*time.Second)
	defer cancel()
	fixtures := make([]*recoveryFixture, tenants)
	urls := make([]string, tenants)
	base := newRecoveryFixture(t)
	base.Ctx = ctx
	for i := range fixtures {
		fixtures[i] = perfLoadTenant(t, base, fmt.Sprintf("synthetic-load-tenant-%02d", i))
		fixtures[i].Ctx = ctx
		s := httptest.NewServer(fixtures[i].Server)
		defer s.Close()
		urls[i] = s.URL
	}
	// Distinct tenant credentials and histories share the same restricted SQL stores.
	n := seconds * rate
	samples := make([]calibrationSample, n)
	acks := make([]ledger.Event, n)
	bodies := make([]string, n)
	data := fmt.Sprintf(`{"pad":%q}`, strings.Repeat("x", 1014))
	if len(data) != 1024 {
		t.Fatal("payload size")
	}
	for i := range bodies {
		samples[i].Index = i
		bodies[i] = fmt.Sprintf(`{"id":"load-%06d","actor":"synthetic-load","action":"load.append","resource":"local-load","data":%s}`, i, data)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	post := func(c context.Context, lane int, body string) (int, ledger.Event, error) {
		req, e := http.NewRequestWithContext(c, "POST", urls[lane]+"/api/events", strings.NewReader(body))
		if e != nil {
			return 0, ledger.Event{}, e
		}
		req.Host = "localhost"
		req.Header.Set("Authorization", "Bearer synthetic-integration-writer")
		req.Header.Set("Content-Type", "application/json")
		r, e := client.Do(req)
		if e != nil {
			return 0, ledger.Event{}, e
		}
		defer r.Body.Close()
		raw, e := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		var event ledger.Event
		if e == nil && r.StatusCode == 201 {
			e = json.Unmarshal(raw, &event)
		}
		return r.StatusCode, event, e
	}
	var mu sync.Mutex
	var failure error
	started := time.Now()
	result := map[string]any{"status": "FAIL", "profile": profile, "scheduled": n, "offered": n, "tenants": tenants, "workers": workers, "queue_capacity": workers, "utc_start": started.UTC(), "utc_window_end": started.Add(time.Duration(seconds) * time.Second).UTC(), "limitations": []string{"Synthetic local custody; shared API/signer/worker/driver process.", "Distinct tenant histories share one database and restricted SQL pools.", "Short observation does not establish original B1/soak or AWS acceptance.", "External coordinator owns RSS/thermal/disk abort monitoring."}}
	persist := func() error {
		accepted, attempted, completed, unsent, rejected, timeouts, errors := 0, 0, 0, 0, 0, 0, 0
		lat := []float64{}
		for _, s := range samples {
			if s.Attempted {
				attempted++
			}
			if s.Completed {
				completed++
				lat = append(lat, s.LatencyMS)
			}
			if s.Accepted {
				accepted++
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
			if s.Completed && !s.Accepted && !s.Error {
				rejected++
			}
		}
		result["attempted"], result["completed"], result["accepted"], result["unsent"], result["rejected"], result["timeouts"], result["transport_errors"] = attempted, completed, accepted, unsent, rejected, timeouts, errors
		result["not_accepted"] = n - accepted
		result["samples"] = samples
		result["p50_scheduled_commit_ms"], result["p95_scheduled_commit_ms"], result["p99_scheduled_commit_ms"] = calibrationQuantile(lat, .5), calibrationQuantile(lat, .95), calibrationQuantile(lat, .99)
		result["latency_scope"] = "all completed attempts including failures; unsent retained separately in offered denominator"
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		result["heap_alloc_bytes"], result["goroutines"] = m.HeapAlloc, runtime.NumGoroutine()
		if failure != nil {
			result["last_failure"] = failure.Error()
		}
		if e := calibrationAtomicJSON(filepath.Join(dir, "progress.json"), result); e != nil {
			return e
		}
		return calibrationAtomicJSON(filepath.Join(dir, "result.json"), result)
	}
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		result["utc_end"] = time.Now().UTC()
		if t.Failed() {
			result["status"] = "FAIL"
		}
		if e := persist(); e != nil {
			t.Error(e)
		}
	}()
	if e := persist(); e != nil {
		t.Fatal(e)
	}
	// Poll durable counts rather than dropping completion notifications. Signing
	// and publication remain serial; no queue size can lose a committed job.
	requestsDone := make(chan struct{})
	publisherDone := make(chan struct{})
	go func() {
		defer close(publisherDone)
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		for {
			// Only a scan begun after all requests finish can establish final drain.
			requestsFinished := false
			select {
			case <-requestsDone:
				requestsFinished = true
			default:
			}
			drained := true
			for _, f := range fixtures {
				var count int64
				e := f.Admin.QueryRow(ctx, `SELECT count(*) FROM auditproof.events WHERE tenant_id=$1`, f.Tenant).Scan(&count)
				if e == nil {
					var current publication.Accepted
					current, e = f.Journal.Current(ctx, f.Tenant)
					if e == nil && current.State.Receipt.Sequence < count {
						drained = false
						at := time.Now()
						e = calibrationSign(ctx, f)
						signMS := float64(time.Since(at)) / float64(time.Millisecond)
						at = time.Now()
						if e == nil {
							work, err := f.Worker(strings.Repeat("c", 64)).RunOnce(ctx)
							e = err
							if e == nil && work.Result == nil {
								e = fmt.Errorf("publication missing durable result")
							}
						}
						mu.Lock()
						result["last_signer_ms"] = signMS
						result["last_worker_ms"] = float64(time.Since(at)) / float64(time.Millisecond)
						mu.Unlock()
					}
				}
				if e != nil {
					mu.Lock()
					failure = e
					mu.Unlock()
					cancel()
					return
				}
			}
			if requestsFinished && drained {
				return
			}
			mu.Lock()
			if e := persist(); e != nil {
				failure = e
				cancel()
			}
			mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	perfLoadDispatch(ctx, n, workers, time.Second/time.Duration(rate), started, func(c context.Context, i int, due time.Time) {
		mu.Lock()
		samples[i].Attempted = true
		mu.Unlock()
		c, stop := context.WithTimeout(c, 3*time.Second)
		defer stop()
		status, event, e := post(c, i%tenants, bodies[i])
		mu.Lock()
		defer mu.Unlock()
		s := &samples[i]
		s.Completed = true
		s.Status = status
		s.Error = e != nil
		s.Timeout = c.Err() != nil
		s.LatencyMS = float64(time.Since(due)) / float64(time.Millisecond)
		if e == nil && status == 201 {
			if event.ID != fmt.Sprintf("load-%06d", i) || event.TenantID != fixtures[i%tenants].Tenant || event.Actor != "synthetic-load" || event.Action != "load.append" || event.Resource != "local-load" || !bytes.Equal(event.Data, []byte(data)) {
				failure = fmt.Errorf("acknowledged semantic fields differ")
				cancel()
			} else {
				s.Accepted = true
				acks[i] = event
			}
		}
	}, func(i int) { mu.Lock(); samples[i].Skipped = true; mu.Unlock() })
	close(requestsDone)
	<-publisherDone
	if failure != nil {
		t.Fatal(failure)
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	committed := int64(0)
	heads := make([]string, tenants)
	tenantCounts := make([]int64, tenants)
	for lane, f := range fixtures {
		events, e := f.Reader.ReaderSnapshot(ctx, f.Tenant, 10000, 16<<20)
		if e != nil || ledger.VerifyEvents(f.Tenant, events) != nil {
			t.Fatal("final history invalid")
		}
		expected := map[string]ledger.Event{}
		for i, ack := range acks {
			if i%tenants == lane && samples[i].Accepted {
				expected[ack.ID] = ack
			}
		}
		if len(events) != len(expected) {
			t.Fatal("committed count differs from exact acknowledgments")
		}
		for i, event := range events {
			if event.Sequence != int64(i+1) || !reflect.DeepEqual(expected[event.ID], event) {
				t.Fatal("committed history differs from literal acknowledged events")
			}
		}
		view, e := f.Provider.Load(ctx, f.Tenant)
		if e != nil || publication.ValidateHistory(view.Accepted, events, view.Policy, false) != nil {
			t.Fatal("local retained trust invalid")
		}
		count, pending, done := f.Counts(t)
		if pending != 0 || done != count || count != int64(len(expected)) {
			t.Fatal("publication not fully drained")
		}
		committed += count
		tenantCounts[lane] = count
		if len(events) > 0 {
			heads[lane] = events[len(events)-1].HashChain
			first := events[0]
			var body string
			for i, ack := range acks {
				if i%tenants == lane && ack.ID == first.ID {
					body = bodies[i]
					break
				}
			}
			status, replay, e := post(ctx, lane, body)
			if e != nil || status != 201 || !reflect.DeepEqual(first, replay) {
				t.Fatal("replay changed acknowledgment")
			}
			status, _, e = post(ctx, lane, strings.Replace(body, "synthetic-load", "conflicting-load", 1))
			if e != nil || status != 409 {
				t.Fatal("conflicting replay accepted")
			}
			after, e := f.Reader.ReaderSnapshot(ctx, f.Tenant, 10000, 16<<20)
			if e != nil || !reflect.DeepEqual(events, after) {
				t.Fatal("replay mutated history")
			}
		}
	}
	result["committed_events"], result["heads"], result["pending"], result["local_retained"] = committed, heads, 0, committed
	result["correctness_oracle"] = true
	result["per_tenant_committed_counts"] = tenantCounts
	result["rate_target_met"] = committed == int64(n)
	if profile == "b1-short" {
		var latencies []float64
		for _, sample := range samples {
			if sample.Completed {
				latencies = append(latencies, sample.LatencyMS)
			}
		}
		p95, p99 := calibrationQuantile(latencies, .95), calibrationQuantile(latencies, .99)
		thresholdMet := perfLoadB1Thresholds(n, int(committed), p95, p99)
		result["b1_thresholds"] = map[string]any{"p95_limit_ms": 500, "p99_limit_ms": 2000, "minimum_offered_acceptance": 0.995, "offered_acceptance": float64(committed) / float64(n), "met_in_short_window": thresholdMet, "original_60_minute_acceptance_established": false}
		if !thresholdMet {
			t.Error("short B1 observation did not meet original latency/acceptance thresholds")
			return
		}
	}
	if committed != int64(n) {
		result["status"] = "CORRECT_WITH_CAPACITY_FAILURE"
		t.Errorf("offered=%d accepted=%d: capacity target not met", n, committed)
		return
	}
	result["status"] = "PASS_SHORT_OBSERVATION_ONLY"
}

func perfLoadTenant(t *testing.T, base *recoveryFixture, tenant string) *recoveryFixture {
	t.Helper()
	ctx := base.Ctx
	now := proof.NormalizeTimestampUTC(time.Now())
	domain := ledger.Domain(tenant)
	private := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x56}, 32))
	public := private.Public().(ed25519.PublicKey)
	ring := truststate.Keyring{Format: truststate.KeyringFormat, Domain: domain, TenantID: tenant, Keys: []truststate.Key{{ID: "synthetic-pipeline-key", PublicKey: base64.RawURLEncoding.EncodeToString(public), Status: "active"}}}
	policy := truststate.Policy{Keyring: ring, Now: now, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	genesis, e := receipts.Sign(receipts.Payload{Format: receipts.Format, Domain: domain, TenantID: tenant, KeyID: ring.Keys[0].ID}, private)
	if e != nil {
		t.Fatal(e)
	}
	genesisReceiptSHA, e := receipts.Digest(genesis)
	if e != nil {
		t.Fatal(e)
	}
	cp, e := proof.SignCheckpoint(proof.Checkpoint{Domain: domain, TenantID: tenant, Sequence: 1, MerkleRoot: proof.CalculateMerkleRoot(nil), IssuedAt: now, KeyID: ring.Keys[0].ID}, private)
	if e != nil {
		t.Fatal(e)
	}
	state, e := truststate.Bootstrap(genesis, cp, nil, policy, genesisReceiptSHA)
	if e != nil {
		t.Fatal(e)
	}
	genesisStateSHA := integrationStateSHA(t, state)
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	journal := publication.LocalJournal{Dir: filepath.Join(root, "accepted"), TenantID: tenant, GenesisStateSHA256: genesisStateSHA}
	source := signer.LocalStore{Dir: filepath.Join(root, "public-signer-results")}
	if e = source.Initialize(ctx, state); e != nil {
		t.Fatal(e)
	}
	custody := &recoveryCustody{Config: vault.Config{Region: "us-east-1", OwnerAccount: "123456789012", Bucket: "synthetic-integration-vault", Prefix: "commitments", KMSKeyARN: "arn:aws:kms:us-east-1:123456789012:key/00000000-0000-4000-8000-000000000001", PublisherRole: "synthetic-publisher", VerifierRole: "synthetic-verifier", Profile: "synthetic-profile", TenantID: tenant}}
	custody.Dir = filepath.Join(root, "custody")
	until := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	_, e = publication.Bootstrap(ctx, journal, custody, state, genesis, policy, genesisStateSHA, genesisReceiptSHA, until)
	if e != nil {
		t.Fatal("real local bootstrap", e)
	}
	provider := &publication.Provider{Journal: journal, Custody: custody, Keyring: ring, MinimumRetention: until, MaxAge: time.Hour, MaxFutureSkew: 5 * time.Second}
	server, e := httpapi.New(httpapi.Config{Store: base.App, Retained: publication.Providers{tenant: provider}, Credentials: []httpapi.Credential{{TenantID: tenant, Role: "writer", TokenHash: httpapi.TokenHash("synthetic-integration-writer")}}, Origin: "http://localhost", Static: http.NotFoundHandler()})
	if e != nil {
		t.Fatal(e)
	}

	f := *base
	f.Tenant = tenant
	f.Root = root
	f.Journal = journal
	f.Source = source
	f.Custody = custody
	f.Policy = policy
	f.Provider = provider
	f.Server = server
	f.Private = private
	f.Until = until
	f.GenesisStateSHA = genesisStateSHA
	return &f
}

// The denominator includes unsent and failed arrivals; latency alone cannot pass.
func perfLoadB1Thresholds(offered, accepted int, p95, p99 float64) bool {
	return offered > 0 && accepted > 0 && float64(accepted)/float64(offered) >= 0.995 && p95 <= 500 && p99 <= 2000
}
func TestPerfLoadB1Thresholds(t *testing.T) {
	for _, c := range []struct {
		offered, accepted int
		p95, p99          float64
		want              bool
	}{
		{1000, 995, 500, 2000, true}, {1000, 994, 1, 1, false}, {1000, 1000, 500.01, 2000, false}, {1000, 1000, 500, 2000.01, false}, {0, 0, 0, 0, false},
	} {
		if got := perfLoadB1Thresholds(c.offered, c.accepted, c.p95, c.p99); got != c.want {
			t.Fatalf("threshold case %+v got %v", c, got)
		}
	}
}
