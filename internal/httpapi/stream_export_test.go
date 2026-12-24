package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/publication"
)

type streamPageStore struct {
	*streamTrackingStore
	pages   int
	through int64
	change  func([]ledger.Event) ([]ledger.Event, error)
}

func (s *streamPageStore) ExportPage(ctx context.Context, tenant string, after, through int64, limit int) ([]ledger.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.pages++
	s.through = through
	var page []ledger.Event
	for _, e := range s.events[tenant] {
		if e.Sequence > after && e.Sequence <= through && len(page) < limit {
			e.Data = bytes.Clone(e.Data)
			page = append(page, e)
		}
	}
	if s.change != nil {
		return s.change(page)
	}
	return page, nil
}

type streamRecorder struct {
	*httptest.ResponseRecorder
	failWrite bool
	onWrite   func()
}

func (w *streamRecorder) SetWriteDeadline(time.Time) error { return nil }
func (w *streamRecorder) Write(b []byte) (int, error) {
	if w.failWrite {
		return 0, io.ErrClosedPipe
	}
	n, err := w.ResponseRecorder.Write(b)
	if w.onWrite != nil {
		w.onWrite()
	}
	return n, err
}
func (w *streamRecorder) FlushError() error { w.Flush(); return nil }

func streamHTTPSetup(t *testing.T, total, retained int) (*retainedHTTPFixture, *streamPageStore) {
	t.Helper()
	f := retainedHTTPFixtureNew(t, total, retained)
	store := &streamPageStore{streamTrackingStore: &streamTrackingStore{retainedHTTPStore: f.store}}
	f.server.cfg.Store = store
	return f, store
}
func streamHTTPGet(f *retainedHTTPFixture, ctx context.Context) *streamRecorder {
	r := httptest.NewRequest("GET", "http://localhost/api/export?format=stream-v1", nil).WithContext(ctx)
	r.Header.Set("Authorization", "Bearer synthetic-retained-reader")
	w := &streamRecorder{ResponseRecorder: httptest.NewRecorder()}
	f.server.ServeHTTP(w, r)
	return w
}

func TestStreamingExportPinnedPagesAndDefaultCompatibility(t *testing.T) {
	for _, count := range []int{0, 65} {
		t.Run(fmt.Sprintf("retained_%d", count), func(t *testing.T) {
			f, s := streamHTTPSetup(t, count+1, count)
			w := streamHTTPGet(f, context.Background())
			if w.Code != 200 || w.Header().Get("Content-Type") != "application/x-ndjson" {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			got, err := publication.VerifyStream(context.Background(), bytes.NewReader(w.Body.Bytes()), f.accepted.State.TenantID, f.trust.rings[f.accepted.State.TenantID], f.accepted.State.Checkpoint.Sequence, publication.DefaultStreamLimits())
			if err != nil || got != int64(count) {
				t.Fatalf("count=%d err=%v", got, err)
			}
			if count == 65 && (s.pages != 2 || s.through != 65) {
				t.Fatalf("pages=%d through=%d", s.pages, s.through)
			}
			if count == 0 && s.pages != 0 {
				t.Fatal("queried a zero-record prefix")
			}
			if s.readerSnapshotCalls != 0 {
				t.Fatal("stream export used legacy materialized snapshot")
			}
			legacy := retainedHTTPRequest(f.server, "GET", "/api/export", "", "synthetic-retained-reader")
			if legacy.Code != 200 || !strings.Contains(legacy.Body.String(), publication.BundleFormat) || legacy.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("default export changed: %d", legacy.Code)
			}
		})
	}
}

func TestStreamingExportFailureNeverProducesVerifiedTrailer(t *testing.T) {
	for _, name := range []string{"gap", "tamper", "page_error", "empty", "rollback", "cancel"} {
		t.Run(name, func(t *testing.T) {
			f, s := streamHTTPSetup(t, 2, 2)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch name {
			case "gap":
				s.change = func(p []ledger.Event) ([]ledger.Event, error) { return p[1:], nil }
			case "tamper":
				s.change = func(p []ledger.Event) ([]ledger.Event, error) { p[0].Data = []byte(`{"tampered":true}`); return p, nil }
			case "page_error":
				s.change = func([]ledger.Event) ([]ledger.Event, error) { return nil, errors.New("synthetic page error") }
			case "empty":
				s.change = func([]ledger.Event) ([]ledger.Event, error) { return nil, nil }
			case "rollback":
				view := f.trust.views[f.accepted.State.TenantID]
				calls := 0
				view.Confirm = func() error {
					calls++
					if calls > 1 {
						return errors.New("rollback")
					}
					return nil
				}
				f.trust.views[f.accepted.State.TenantID] = view
			case "cancel":
				s.change = func(p []ledger.Event) ([]ledger.Event, error) { cancel(); return p, nil }
			}
			w := streamHTTPGet(f, ctx)
			if strings.Contains(w.Body.String(), `"record_type":"trailer"`) {
				t.Fatal("failure emitted trailer")
			}
			if _, err := publication.VerifyStream(context.Background(), bytes.NewReader(w.Body.Bytes()), f.accepted.State.TenantID, f.trust.rings[f.accepted.State.TenantID], 0, publication.DefaultStreamLimits()); err == nil {
				t.Fatal("partial stream verified")
			}
		})
	}
}

func TestStreamingExportAdmissionAndAuthorization(t *testing.T) {
	f, _ := streamHTTPSetup(t, 1, 1)
	for _, path := range []string{"/api/export?format=unknown", "/api/export?format=stream-v1&format=stream-v1"} {
		if got := retainedHTTPRequest(f.server, "GET", path, "", "synthetic-retained-reader"); got.Code != 400 {
			t.Fatalf("format status=%d", got.Code)
		}
	}
	if got := retainedHTTPRequest(f.server, "GET", "/api/export?format=stream-v1", "", ""); got.Code != 401 {
		t.Fatalf("anonymous status=%d", got.Code)
	}
	if got := retainedHTTPRequest(f.server, "GET", "/api/export?format=stream-v1", "", "synthetic-other-tenant"); got.Code == 200 {
		t.Fatal("other tenant exported prefix")
	}
	// A server cannot bound a slow download if its wrapper hides deadlines.
	if got := retainedHTTPRequest(f.server, "GET", "/api/export?format=stream-v1", "", "synthetic-retained-reader"); got.Code != 503 {
		t.Fatalf("unsupported deadlines status=%d", got.Code)
	}
	for i := 0; i < cap(f.server.exportSlots); i++ {
		f.server.exportSlots <- struct{}{}
	}
	got := streamHTTPGet(f, context.Background())
	if got.Code != 503 || got.Header().Get("Retry-After") == "" {
		t.Fatalf("admission status=%d", got.Code)
	}
	for len(f.server.exportSlots) > 0 {
		<-f.server.exportSlots
	}
	if got := streamHTTPGet(f, context.Background()); got.Code != 200 {
		t.Fatalf("slot not released: %d", got.Code)
	}
}

func TestStreamHTTPWriterErrorsAndConfiguration(t *testing.T) {
	for _, config := range []StreamExportConfig{{}, {MaxEvents: 1, MaxBytes: 1, Timeout: time.Second, Concurrency: 5}, {MaxEvents: 1, MaxBytes: 1, Timeout: 3 * time.Minute, Concurrency: 1}} {
		if _, err := streamExportConfig(&config); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
	f, _ := streamHTTPSetup(t, 1, 1)
	r := httptest.NewRequest("GET", "http://localhost/api/export?format=stream-v1", nil)
	r.Header.Set("Authorization", "Bearer synthetic-retained-reader")
	w := &streamRecorder{ResponseRecorder: httptest.NewRecorder(), failWrite: true}
	f.server.ServeHTTP(w, r)
	if strings.Contains(w.Body.String(), `"record_type":"trailer"`) {
		t.Fatal("write failure emitted trailer")
	}
	if len(f.server.exportSlots) != 0 {
		t.Fatal("write failure leaked slot")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&streamHTTPWriter{ctx: ctx}).Write([]byte("x")); !errors.Is(err, context.Canceled) {
		t.Fatalf("lost cancel: %v", err)
	}
}

func TestStreamingExportRealHTTPTransport(t *testing.T) {
	f, _ := streamHTTPSetup(t, 3, 2)
	server := httptest.NewServer(f.server)
	defer server.Close()
	r, err := http.NewRequest("GET", server.URL+"/api/export?format=stream-v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer synthetic-retained-reader")
	r.Host = "localhost"
	resp, err := server.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	count, err := publication.VerifyStream(context.Background(), resp.Body, f.accepted.State.TenantID, f.trust.rings[f.accepted.State.TenantID], 0, publication.DefaultStreamLimits())
	if resp.StatusCode != 200 || err != nil || count != 2 {
		t.Fatalf("status=%d count=%d error=%v", resp.StatusCode, count, err)
	}
}

type blockedStreamResponse struct{ net.Conn }

func (w blockedStreamResponse) Header() http.Header { return make(http.Header) }
func (w blockedStreamResponse) WriteHeader(int)     {}
func (w blockedStreamResponse) FlushError() error   { return nil }

func TestStreamHTTPWriterBoundsBlockedWrite(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	w := blockedStreamResponse{Conn: server}
	output := &streamHTTPWriter{ctx: ctx, writer: w, control: http.NewResponseController(w)}
	done := make(chan error, 1)
	go func() { _, err := output.Write([]byte("blocked")); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("blocked consumer unexpectedly accepted bytes")
		}
	case <-time.After(2 * time.Second):
		_ = server.Close()
		<-done
		t.Fatal("write exceeded its bounded deadline")
	}
}

func TestStreamingExportAllowsHTTPConnectionReuse(t *testing.T) {
	f, _ := streamHTTPSetup(t, 2, 2)
	f.server.exportConfig.Timeout = 500 * time.Millisecond
	server := httptest.NewServer(f.server)
	defer server.Close()
	request, err := http.NewRequest("GET", server.URL+"/api/export?format=stream-v1", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = "localhost"
	request.Header.Set("Authorization", "Bearer synthetic-retained-reader")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_, err = publication.VerifyStream(context.Background(), response.Body, f.accepted.State.TenantID, f.trust.rings[f.accepted.State.TenantID], 0, publication.DefaultStreamLimits())
	_ = response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	// Pass the export deadline before reusing the same HTTP/1 connection.
	time.Sleep(600 * time.Millisecond)
	reused := make(chan bool, 1)
	request, err = http.NewRequest("GET", server.URL+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = "localhost"
	request = request.WithContext(httptrace.WithClientTrace(request.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { reused <- info.Reused }}))
	response, err = server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || !<-reused {
		t.Fatal("successful export prevented connection reuse")
	}
}
