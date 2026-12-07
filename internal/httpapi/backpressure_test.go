package httpapi

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/evidence"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

// Test only the real route's authenticated error plumbing. Database admission
// behavior is separately exercised against PostgreSQL in the ledger tests.
type capacityTestStore struct{ checkedCalls int }

func (s *capacityTestStore) Append(context.Context, string, ledger.Input) (ledger.Event, error) {
	return ledger.Event{}, errors.New("unchecked append must not be used")
}
func (s *capacityTestStore) AppendChecked(_ context.Context, _ string, _ ledger.Input, check func([]ledger.Event) error) (ledger.Event, error) {
	s.checkedCalls++
	if err := check(nil); err != nil {
		return ledger.Event{}, err
	}
	return ledger.Event{}, fmt.Errorf("synthetic private database detail: %w", ledger.ErrBackpressure)
}
func (*capacityTestStore) List(context.Context, string, int64, int) ([]ledger.Event, error) {
	return nil, errors.New("unexpected list")
}
func (*capacityTestStore) Records(context.Context, string) ([]ledger.Event, error) {
	return nil, errors.New("unexpected records")
}
func (*capacityTestStore) Ping(context.Context) error { return nil }

func TestAppendBackpressureIsRetryableAndSanitized(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	directory := evidence.Directory{Path: t.TempDir()}
	if _, err := directory.Seal("synthetic-capacity", nil, pub, priv, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	store := &capacityTestStore{}
	server, err := New(Config{Store: store, Credentials: []Credential{{TenantID: "synthetic-capacity", Role: "writer", TokenHash: TokenHash("synthetic-test-token")}},
		PublicKey: pub, Checkpoints: directory, Origin: "http://localhost", MaxCheckpointAge: time.Minute, Static: http.NotFoundHandler()})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://localhost/api/events", strings.NewReader(`{"id":"capacity-request","actor":"actor","action":"action","resource":"resource","data":{}}`))
	request.Header.Set("Authorization", "Bearer synthetic-test-token")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || response.Header().Get("Retry-After") != "5" || store.checkedCalls != 1 {
		t.Fatalf("status=%d retry-after=%q checked-calls=%d body=%s", response.Code, response.Header().Get("Retry-After"), store.checkedCalls, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "publication_backlog_full") || strings.Contains(response.Body.String(), "private") || strings.Contains(response.Body.String(), "synthetic-test-token") {
		t.Fatalf("response leaked details or hid retryable capacity state: %s", response.Body.String())
	}
	for _, body := range []string{
		`{"id":"ordinary","actor":"actor","action":"finance.source.accepted","resource":"resource","data":{}}`,
		`{"id":"finance:source:reserved","actor":"actor","action":"ordinary","resource":"resource","data":{}}`,
	} {
		request := httptest.NewRequest(http.MethodPost, "http://localhost/api/events", strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer synthetic-test-token")
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		server.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest || store.checkedCalls != 1 {
			t.Fatalf("reserved finance namespace reached store: status=%d calls=%d", response.Code, store.checkedCalls)
		}
	}

}
