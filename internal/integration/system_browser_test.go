package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/web"
)

// Opt-in fixture for interactive agent-driven use of actual visible controls.
func TestSystemUserBrowser(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_SYSTEM_BROWSER_DIR")
	if dir == "" {
		t.Skip("requires approved coordinated interactive browser fixture")
	}
	f := newRecoveryFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	f.Ctx = ctx
	for i := 1; i <= 101; i++ {
		f.Append(t, fmt.Sprintf("user-seed-%03d", i))
	}
	publishAll := func() {
		t.Helper()
		events, e := f.Reader.ReaderSnapshot(ctx, f.Tenant, 10000, 16<<20)
		if e != nil {
			t.Fatal(e)
		}
		for {
			f.Sign(t, true)
			result, e := f.Worker(strings.Repeat("e", 64)).RunOnce(ctx)
			if e != nil {
				t.Fatal(e)
			}
			if result.State.Checkpoint.RecordCount == int64(len(events)) {
				return
			}
		}
	}
	publishAll()
	server := httptest.NewUnstartedServer(nil)
	api, e := httpapi.New(httpapi.Config{Store: f.App, Retained: publication.Providers{f.Tenant: f.Provider}, Credentials: []httpapi.Credential{{TenantID: f.Tenant, Role: "writer", TokenHash: httpapi.TokenHash("system-review-writer")}, {TenantID: f.Tenant, Role: "reader", TokenHash: httpapi.TokenHash("system-review-reader")}}, Origin: "http://" + server.Listener.Addr().String(), Static: web.Handler()})
	if e != nil {
		t.Fatal(e)
	}
	server.Config.Handler = api
	server.Start()
	defer server.Close()
	ready, _ := json.Marshal(map[string]string{"url": server.URL})
	if e = os.WriteFile(filepath.Join(dir, "ready.json"), ready, 0600); e != nil {
		t.Fatal(e)
	}
	for {
		if _, e = os.Stat(filepath.Join(dir, "done")); e == nil {
			break
		}
		if _, e = os.Stat(filepath.Join(dir, "publish")); e == nil {
			publishAll()
			if e = os.Remove(filepath.Join(dir, "publish")); e != nil {
				t.Fatal(e)
			}
		}

		if ctx.Err() != nil {
			t.Fatal("interactive browser coordinator timed out")
		}
		time.Sleep(50 * time.Millisecond)
	}
	events, e := f.Reader.ReaderSnapshot(ctx, f.Tenant, 10000, 16<<20)
	if e != nil || len(events) != 103 {
		t.Fatalf("user journey durable count=%d: %v", len(events), e)
	}
	if events[101].ID != "person-exact" || !bytes.Equal(events[101].Data, []byte(`{"decimal":1.0,"integer":9007199254740993}`)) {
		t.Fatal("interactive append changed exact numeric data")
	}
	if events[102].ID != "person-html" || events[102].Actor != `<img src=x onerror=window.__eventInjected=1>` {
		t.Fatal("interactive hostile-looking text was not preserved")
	}
	faultCounts(t, f, 103, 0, 103)
	t.Log("Actual visible controls, exact append/idempotent conflict/no mutation, hostile text preservation, real browser and PG103 events/completions; no financial-screen or independent-custody claim")
}

// This layout-only harness serves real embedded assets; it does not simulate
// financial workflows or replace the real PostgreSQL user-journey fixture.
func TestSystemLayoutBrowser(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_SYSTEM_LAYOUT_DIR")
	if dir == "" {
		t.Skip("requires approved coordinated layout browser fixture")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/session" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"title":"authentication required"}`))
			return
		}
		web.Handler().ServeHTTP(w, r)
	}))
	defer server.Close()
	raw, _ := json.Marshal(map[string]string{"url": server.URL})
	if e := os.WriteFile(filepath.Join(dir, "ready.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		if _, e := os.Stat(filepath.Join(dir, "done")); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("layout coordinator timeout")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
