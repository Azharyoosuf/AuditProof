package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/reportevidence"
	"github.com/azharyoosuf/auditproof/internal/reports"
	"github.com/azharyoosuf/auditproof/internal/signer"
)

type report62RestartStore struct {
	*ledger.Store
	ready, release chan struct{}
}

func (s *report62RestartStore) CreateReportChecked(ctx context.Context, tenant, principal string, in ledger.ReportCommand, check func([]ledger.Event) error) (ledger.ReportResult, error) {
	calls, initial := 0, 0
	return s.Store.CreateReportChecked(ctx, tenant, principal, in, func(events []ledger.Event) error {
		if err := check(events); err != nil {
			return err
		}
		calls++
		if calls == 1 {
			initial = len(events)
		}
		if calls == 2 {
			if len(events) != initial+1 {
				return ledger.ErrIntegrity
			}
			close(s.ready)
			select {
			case <-s.release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	})
}

// Only the separately authorized coordinator operates the labelled container.
func TestReportDatabaseRestart(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_REPORT62_RESTART_DIR")
	if dir == "" {
		t.Skip("requires separately authorized Phase6.2 PostgreSQL restart coordinator")
	}
	f := newRecoveryFixture(t)
	x := fin55SeedNonempty(t, f)
	h := x.HTTP
	for _, setting := range []string{"fsync", "synchronous_commit", "full_page_writes"} {
		var value string
		if err := f.Admin.QueryRow(f.Ctx, "SHOW "+setting).Scan(&value); err != nil || value != "on" {
			t.Fatalf("durability setting %s must be on", setting)
		}
	}
	original, err := reports.Encode(x.First.Report)
	if err != nil {
		t.Fatal(err)
	}
	h.upload("invoice", "report62-late-invoice", []byte(strings.Replace(fin55Invoices, "PART,A,2000-01-01,200,INR", "PART,A,2000-01-01,250,INR", 1)))
	export := func(path string) []byte {
		t.Helper()
		w := h.request("GET", path, "auditor", "", nil)
		h.expect(w, 200)
		return append([]byte(nil), w.Body.Bytes()...)
	}
	reportPath := "/api/finance/reports/" + x.ReportID + "/export"
	runPath := "/api/finance/runs/" + x.RunID + "/export"
	beforeReport, beforeRun := export(reportPath), export(runPath)
	amend := map[string]string{"request_id": "report62-pending", "capture_id": x.CaptureID, "expected_previous_sha256": x.First.ManifestSHA256, "reason": "late invoice correction"}
	pending := fin55Report(t, h, h.json("POST", "/api/finance/reports", "checker", amend))
	if pending.Report.Version != 2 || pending.Report.Summary == nil || pending.Report.Summary.DuePaise != "69000" || pending.Report.Summary.VariancePaise != "19000" {
		t.Fatal("pending amendment did not match literal financial oracle")
	}
	frozen := f.Sign(t, true)
	frozenBytes, err := signer.EncodeResult(frozen)
	if err != nil {
		t.Fatal(err)
	}
	before := systemRecoverySnapshot(t, f)
	blocked := &report62RestartStore{Store: f.App, ready: make(chan struct{}), release: make(chan struct{})}
	var once sync.Once
	release := func() { once.Do(func() { close(blocked.release) }) }
	t.Cleanup(release)
	cfg := httpapiConfigForFin45(h)
	cfg.Store = blocked
	api, err := httpapi.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	abandoned := map[string]string{"request_id": "report62-abandoned", "capture_id": x.CaptureID, "expected_previous_sha256": pending.ManifestSHA256, "reason": "explicit next version"}
	raw, _ := json.Marshal(abandoned)
	response := make(chan int, 1)
	go func() {
		req := httptest.NewRequest("POST", "http://localhost/api/finance/reports", bytes.NewReader(raw)).WithContext(f.Ctx)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer fin45-checker")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		response <- w.Code
	}()
	select {
	case <-blocked.ready:
	case <-time.After(15 * time.Second):
		t.Fatal("uncommitted report boundary not reached")
	}
	if !reflect.DeepEqual(systemRecoverySnapshot(t, f), before) {
		t.Fatal("tentative report visible outside its transaction")
	}
	mark := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("ready\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(name string) {
		t.Helper()
		deadline := time.Now().Add(50 * time.Second)
		for {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return
			}
			if time.Now().After(deadline) || f.Ctx.Err() != nil {
				t.Fatal("report restart coordinator timeout")
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	mark("ready")
	wait("down")
	downCtx, cancel := context.WithTimeout(f.Ctx, time.Second)
	req := httptest.NewRequest("GET", "http://localhost/api/finance/reports/"+x.ReportID, nil).WithContext(downCtx)
	req.Header.Set("Authorization", "Bearer fin45-auditor")
	w := httptest.NewRecorder()
	h.api.ServeHTTP(w, req)
	cancel()
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("report read did not fail closed during database outage")
	}
	mark("down-checked")
	wait("restarted")
	release()
	select {
	case code := <-response:
		if code != http.StatusServiceUnavailable {
			t.Fatalf("uncommitted report response after crash was %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("interrupted report handler did not terminate")
	}
	f.Reconnect(t)
	h.providers[f.Tenant] = f.Provider
	h.api, err = httpapi.New(httpapiConfigForFin45(h))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(systemRecoverySnapshot(t, f), before) {
		t.Fatal("committed schema8 state changed or tentative report survived restart")
	}
	if !bytes.Equal(beforeReport, export(reportPath)) || !bytes.Equal(beforeRun, export(runPath)) {
		t.Fatal("unchanged retained checkpoint exports changed across crash")
	}
	read := func(id string) ledger.ReportResult {
		t.Helper()
		w := h.request("GET", "/api/finance/reports/"+id, "auditor", "", nil)
		h.expect(w, 200)
		var result ledger.ReportResult
		if json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal("invalid report result")
		}
		return result
	}
	retainedPending := read(pending.Report.ID)
	if !reflect.DeepEqual(retainedPending.Report, pending.Report) || retainedPending.ManifestSHA256 != pending.ManifestSHA256 {
		t.Fatal("committed pending report changed")
	}
	retry := h.json("POST", "/api/finance/reports", "checker", amend)
	h.expect(retry, 200)
	var replay ledger.ReportResult
	if json.Unmarshal(retry.Body.Bytes(), &replay) != nil || !replay.Replay || replay.Report.ID != pending.Report.ID || replay.ManifestSHA256 != pending.ManifestSHA256 || !reflect.DeepEqual(systemRecoverySnapshot(t, f), before) {
		t.Fatal("ambiguous accepted amendment retry changed durable history")
	}
	published, err := f.Worker(strings.Repeat("6", 64)).RunOnce(f.Ctx)
	if err != nil || published.Result == nil {
		t.Fatal("pending publication did not resume")
	}
	actualFrozen, err := signer.EncodeResult(*published.Result)
	if err != nil || !bytes.Equal(frozenBytes, actualFrozen) {
		t.Fatal("restart regenerated frozen signing result")
	}
	currentOriginal := read(x.ReportID)
	originalNow, err := reports.Encode(currentOriginal.Report)
	if err != nil || !bytes.Equal(original, originalNow) {
		t.Fatal("original report manifest changed after publication")
	}
	verify := func(id string, raw []byte, expected ...string) {
		t.Helper()
		bundle, err := reportevidence.Decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		trusted, err := f.Journal.Current(f.Ctx, f.Tenant)
		if err != nil || !reflect.DeepEqual(bundle.Evidence.Accepted.State.Checkpoint, trusted.State.Checkpoint) {
			t.Fatal("export checkpoint differs from separately retained fixture checkpoint")
		}
		fin55VerifyCLI(t, f, "verify-report", id, raw, expected...)
	}
	verify(x.ReportID, export(reportPath), "Due=64000", "variance=14000")
	verify(pending.Report.ID, export("/api/finance/reports/"+pending.Report.ID+"/export"), "Due=69000", "variance=19000")
	next := fin55Report(t, h, h.json("POST", "/api/finance/reports", "checker", abandoned))
	if next.Report.Version != 3 || next.Report.PreviousID != pending.Report.ID || next.ManifestSHA256 == pending.ManifestSHA256 {
		t.Fatal("abandoned transaction did not retry as exactly one next version")
	}
	events, pendingCount, _ := f.Counts(t)
	if events != 9 || pendingCount != 1 {
		t.Fatalf("expected9total events/1pending after retry, got%d/%d", events, pendingCount)
	}
	fin55Publish(t, f)
	verify(next.Report.ID, export("/api/finance/reports/"+next.Report.ID+"/export"), "Due=69000", "variance=19000")
	t.Log("R62-D1: same-volume PostgreSQL SIGKILL/restart preserves exact schema8 committed state, rolls back tentative report, replays amendment, resumes original frozen publication and independently verifies original/amended reports")
}
