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
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

// Unwrap preserves ResponseController deadline and flush support while pausing
// the first body write after the export has pinned and validated its checkpoint.
type streamAppendWriter struct {
	http.ResponseWriter
	once   sync.Once
	before func()
}

func (w *streamAppendWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *streamAppendWriter) Write(p []byte) (int, error) {
	w.once.Do(w.before)
	return w.ResponseWriter.Write(p)
}

// Uses real PostgreSQL, restricted roles, signing and publication. Custody is
// the existing test transport; this does not establish independent custody.
func TestRetainedStreamPostgresOfflinePipeline(t *testing.T) {
	f := newRecoveryFixture(t)
	worker := f.Worker(strings.Repeat("d", 64))
	for i := 1; i <= 3; i++ {
		f.Append(t, fmt.Sprintf("stream-retained-%d", i))
		f.Sign(t, true)
		if _, err := worker.RunOnce(f.Ctx); err != nil {
			t.Fatal(err)
		}
	}
	f.Append(t, "stream-unanchored-tail")
	accepted, err := f.Journal.Current(f.Ctx, f.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	if accepted.State.Checkpoint.RecordCount != 3 {
		t.Fatal("unexpected signed prefix")
	}

	// A real HTTP connection exercises flush and write deadlines as used by downloads.
	appendResult := make(chan int, 1)
	var appendOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") == "stream-v1" {
			w = &streamAppendWriter{ResponseWriter: w, before: func() {
				appendOnce.Do(func() {
					result := integrationRequest(f.Server, "POST", "/api/events", `{"id":"stream-during-export","actor":"actor","action":"append","resource":"resource","data":{}}`)
					appendResult <- result.Code
				})
			}}
		}
		f.Server.ServeHTTP(w, r)
	}))
	defer server.Close()
	download := func(path string) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(f.Ctx, http.MethodGet, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "localhost"
		req.Header.Set("Authorization", "Bearer synthetic-integration-writer")
		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("export status=%d err=%v body=%s", response.StatusCode, err, body)
		}
		return body
	}
	stream := download("/api/export?format=stream-v1")
	select {
	case status := <-appendResult:
		if status != http.StatusCreated {
			t.Fatalf("append during export: status=%d", status)
		}
	default:
		t.Fatal("stream export did not reach append barrier")
	}
	if bytes.Contains(stream, []byte("stream-during-export")) {
		t.Fatal("export included event appended after checkpoint pin")
	}
	count, err := publication.VerifyStream(f.Ctx, bytes.NewReader(stream), f.Tenant, f.Policy.Keyring, accepted.State.Checkpoint.Sequence, publication.DefaultStreamLimits())
	if err != nil || count != 3 || bytes.Contains(stream, []byte("stream-unanchored-tail")) {
		t.Fatalf("signed stream count=%d err=%v", count, err)
	}
	legacy := download("/api/export")
	var bundle publication.Bundle
	if err := json.Unmarshal(legacy, &bundle); err != nil {
		t.Fatal(err)
	}
	if len(bundle.Events) != 3 {
		t.Fatalf("legacy event count=%d", len(bundle.Events))
	}
	if err := publication.VerifyBundle(bundle, f.Tenant, f.Policy.Keyring, accepted.State.Checkpoint.Sequence); err != nil {
		t.Fatal(err)
	}

	binary := filepath.Join(f.Root, "auditproof-source")
	build := exec.CommandContext(f.Ctx, "go", "build", "-o", binary, "./cmd/auditproof")
	build.Dir = "../.."
	build.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOPROXY=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build source CLI: %v %s", err, out)
	}
	policy, err := json.Marshal(f.Policy.Keyring)
	if err != nil {
		t.Fatal(err)
	}
	keyring := filepath.Join(f.Root, "public-keyring.json")
	if err := os.WriteFile(keyring, policy, 0600); err != nil {
		t.Fatal(err)
	}
	run := func(name string, data []byte, format string, valid bool) {
		t.Helper()
		path := filepath.Join(f.Root, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		args := []string{"verify-retained", "--bundle", path, "--tenant", f.Tenant, "--keyring", keyring, "--policy-sha", integrationSHA(policy), "--min-sequence", fmt.Sprint(accepted.State.Checkpoint.Sequence)}
		if format != "" {
			args = append(args, "--format", format)
		}
		cmd := exec.CommandContext(f.Ctx, binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		if valid {
			if err != nil || !strings.Contains(stdout.String(), "Verified 3 historical retained events.") {
				t.Fatalf("%s: err=%v stdout=%s stderr=%s", name, err, &stdout, &stderr)
			}
		} else if err == nil || stdout.Len() != 0 {
			t.Fatalf("%s accepted damaged stream: err=%v stdout=%s", name, err, &stdout)
		}
	}
	run("retained.ndjson", stream, "stream-v1", true)
	run("legacy.json", legacy, "", true)
	// Preserve valid JSON framing while changing an authenticated semantic field.
	corrupted := bytes.Replace(stream, []byte("synthetic-actor"), []byte("different-actor"), 1)
	if bytes.Equal(corrupted, stream) {
		t.Fatal("corruption did not alter source stream")
	}
	run("corrupt.ndjson", corrupted, "stream-v1", false)
	lines := bytes.SplitAfter(stream, []byte("\n"))
	if len(lines) < 3 {
		t.Fatal("missing stream framing")
	}
	run("truncated.ndjson", bytes.Join(lines[:len(lines)-2], nil), "stream-v1", false)
}

func TestExportPagePostgresBoundsAndRelease(t *testing.T) {
	f := newRecoveryFixture(t)
	for i := 1; i <= 5; i++ {
		f.Append(t, fmt.Sprintf("page-%d", i))
	}
	reader, err := ledger.NewReader(f.Ctx, f.ReaderURL)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, tc := range []struct {
		after, through int64
		limit          int
		want           []int64
	}{
		{0, 3, 2, []int64{1, 2}}, {2, 3, 64, []int64{3}}, {3, 3, 1, nil}, {0, 0, 64, nil}, {0, 5, 1, []int64{1}},
	} {
		ctx, cancel := context.WithTimeout(f.Ctx, time.Second)
		page, err := reader.ExportPage(ctx, f.Tenant, tc.after, tc.through, tc.limit)
		cancel()
		if err != nil || len(page) != len(tc.want) {
			t.Fatalf("page after=%d through=%d: count=%d err=%v", tc.after, tc.through, len(page), err)
		}
		for i, seq := range tc.want {
			if page[i].Sequence != seq || page[i].TenantID != f.Tenant {
				t.Fatalf("unexpected page event %+v", page[i])
			}
		}
	}
	ctx, cancel := context.WithCancel(f.Ctx)
	cancel()
	if _, err := reader.ExportPage(ctx, f.Tenant, 0, 5, 1); err == nil {
		t.Fatal("canceled page accepted")
	}
	// The store configures ten pool connections. More than ten successive
	// reads must finish; retaining one connection per page would exhaust it.
	for i := 0; i < 12; i++ {
		ctx, stop := context.WithTimeout(f.Ctx, time.Second)
		page, err := reader.ExportPage(ctx, f.Tenant, 4, 5, 1)
		stop()
		if err != nil || len(page) != 1 {
			t.Fatalf("post-page read %d: count=%d err=%v", i+1, len(page), err)
		}
	}
	if page, err := reader.ExportPage(f.Ctx, "another-tenant", 0, 5, 64); err != nil || len(page) != 0 {
		t.Fatalf("cross tenant page: count=%d err=%v", len(page), err)
	}
}

// Report schedules commit struct-encoded JSON in field order. Those bytes and
// reserved event identifiers must remain valid in both retained export formats.
func TestRetainedStreamReportEventCompatibility(t *testing.T) {
	f := newRecoveryFixture(t)
	scheduleID := seedReportSchedule(t, f)
	f.Sign(t, true)
	accepted, err := f.Worker(strings.Repeat("e", 64)).RunOnce(f.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	source, err := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10, 1<<20)
	if err != nil || len(source) != 1 {
		t.Fatalf("report source count=%d err=%v", len(source), err)
	}
	if source[0].ID != "report:"+scheduleID || !bytes.HasPrefix(source[0].Data, []byte(`{"report_format":`)) {
		t.Fatalf("fixture did not commit a struct-encoded report event: %s", source[0].Data)
	}
	server := httptest.NewServer(f.Server)
	defer server.Close()
	req, err := http.NewRequestWithContext(f.Ctx, http.MethodGet, server.URL+"/api/export?format=stream-v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "localhost"
	req.Header.Set("Authorization", "Bearer synthetic-integration-writer")
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	stream, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("report stream status=%d err=%v body=%s", response.StatusCode, err, stream)
	}
	count, err := publication.VerifyStream(f.Ctx, bytes.NewReader(stream), f.Tenant, f.Policy.Keyring, accepted.State.Checkpoint.Sequence, publication.DefaultStreamLimits())
	if err != nil || count != 1 || !bytes.Contains(stream, []byte(`"report_format"`)) {
		t.Fatalf("report stream count=%d err=%v", count, err)
	}
	legacy := integrationRequest(f.Server, http.MethodGet, "/api/export", "")
	var bundle publication.Bundle
	if err := json.Unmarshal(legacy.Body.Bytes(), &bundle); err != nil || legacy.Code != http.StatusOK || len(bundle.Events) != 1 {
		t.Fatalf("legacy report export status=%d err=%v", legacy.Code, err)
	}
	if !bytes.Equal(bundle.Events[0].Data, source[0].Data) {
		t.Fatal("legacy export changed committed report data bytes")
	}
	if err := publication.VerifyBundle(bundle, f.Tenant, f.Policy.Keyring, accepted.State.Checkpoint.Sequence); err != nil {
		t.Fatal(err)
	}
}
