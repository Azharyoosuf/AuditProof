package integration_test

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
)

// The external approved-fixture coordinator kills/restarts PostgreSQL only
// after these markers. This test never operates Docker or a customer database.
func TestPublicationDatabaseRestart(t *testing.T) {
	dir := os.Getenv("AUDITPROOF_RECOVERY_RESTART_DIR")
	if dir == "" {
		t.Skip("requires separately coordinated approved PostgreSQL crash/restart")
	}
	f := newRecoveryFixture(t)
	for _, setting := range []string{"fsync", "synchronous_commit", "full_page_writes"} {
		var value string
		if e := f.Admin.QueryRow(f.Ctx, "SHOW "+setting).Scan(&value); e != nil || value != "on" {
			t.Fatalf("required durability setting %s=%q: %v", setting, value, e)
		}
	}
	event := f.Append(t, "database-restart-event")
	frozen := f.Sign(t, true)
	want, e := signer.EncodeResult(frozen)
	if e != nil {
		t.Fatal(e)
	}
	before, e := publication.EncodeAccepted(faultCurrent(t, f))
	if e != nil {
		t.Fatal(e)
	}
	faultCounts(t, f, 1, 1, 0)
	mark := func(name string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(dir, name), []byte("ready\n"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	wait := func(name string) {
		t.Helper()
		deadline := time.Now().Add(60 * time.Second)
		for {
			if _, e := os.Stat(filepath.Join(dir, name)); e == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("coordinator timeout: %s", name)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	mark("ready")
	wait("down")
	// Execute a real authenticated request with a bounded deadline while the
	// database is down. It must not fabricate an accepted append.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	req := httptest.NewRequest("POST", "http://localhost/api/events", strings.NewReader(`{"id":"while-database-down","actor":"fixture","action":"append","resource":"fixture","data":{}}`)).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer synthetic-integration-writer")
	req.Header.Set("Origin", "http://localhost")
	req.Header.Set("Content-Type", "application/json")
	r := httptest.NewRecorder()
	f.Server.ServeHTTP(r, req)
	cancel()
	if r.Code != 503 {
		t.Fatalf("unavailable database append status: %d body %s", r.Code, r.Body.String())
	}
	mark("down-checked")
	wait("restarted")
	f.Reconnect(t)
	events, e := f.Reader.ReaderSnapshot(f.Ctx, f.Tenant, 10000, 16<<20)
	if e != nil || len(events) != 1 || !reflect.DeepEqual(events[0], event) {
		t.Fatal("committed event changed across database restart", e)
	}
	after, e := publication.EncodeAccepted(faultCurrent(t, f))
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("database restart changed protected pointer", e)
	}
	// Source bytes are preserved outside PostgreSQL and publication consumes
	// precisely the originally frozen signed result after reconnect.
	if retried := f.Append(t, "database-restart-event"); !reflect.DeepEqual(retried, event) {
		t.Fatal("retry after restart changed original acknowledged event")
	}
	faultCounts(t, f, 1, 1, 0)
	accepted, e := f.Worker(strings.Repeat("d", 64)).RunOnce(f.Ctx)
	if e != nil || accepted.Result == nil {
		t.Fatal("resume committed pending work", e)
	}
	got, e := signer.EncodeResult(*accepted.Result)
	if e != nil || !bytes.Equal(want, got) {
		t.Fatal("restart regenerated frozen signed evidence", e)
	}
	faultCounts(t, f, 1, 0, 1)
	faultStatus(t, f, true)
	faultExport(t, f, 1)
	t.Log("REC35-D1: PostgreSQL SIGKILL/restart; durability settings on; committed event and pending publication preserved; unavailable append refused; original frozen result published")
}
