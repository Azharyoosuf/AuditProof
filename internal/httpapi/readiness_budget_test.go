package httpapi

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/publication"
)

type readinessBudgetTrust struct {
	RetainedTrust
	remaining    time.Duration
	contextError error
	called       bool
}

func (p *readinessBudgetTrust) Load(ctx context.Context, tenant string) (publication.View, error) {
	p.called = true
	deadline, ok := ctx.Deadline()
	p.remaining = time.Until(deadline)
	p.contextError = ctx.Err()
	// A dependency with a ten-second work estimate refuses an insufficient budget.
	if !ok || p.remaining < 10*time.Second || p.contextError != nil {
		return publication.View{}, publication.ErrTrust
	}
	return p.RetainedTrust.Load(ctx, tenant)
}
func TestReadinessAllowsBoundedRetainedVerification(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 1, 1)
	p := &readinessBudgetTrust{RetainedTrust: f.server.cfg.Retained}
	f.server.cfg.Retained = p
	w := retainedHTTPRequest(f.server, "GET", "/api/readiness", "", "synthetic-retained-reader")
	if w.Code != 200 {
		t.Fatalf("valid retained dependency denied sufficient work budget: status=%d remaining=%s", w.Code, p.remaining)
	}
	if p.remaining > 15*time.Second || p.remaining < 10*time.Second {
		t.Fatalf("unbounded or insufficient readiness budget: %s", p.remaining)
	}
}
func TestReadinessPreservesShorterParentAndCancellation(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		t.Run(map[bool]string{false: "short_parent", true: "canceled_parent"}[canceled], func(t *testing.T) {
			f := retainedHTTPFixtureNew(t, 1, 1)
			p := &readinessBudgetTrust{RetainedTrust: f.server.cfg.Retained}
			f.server.cfg.Retained = p
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if canceled {
				cancel()
			}
			r := httptest.NewRequest("GET", "http://localhost/api/readiness", nil).WithContext(ctx)
			r.Header.Set("Authorization", "Bearer synthetic-retained-reader")
			w := httptest.NewRecorder()
			f.server.ServeHTTP(w, r)
			if w.Code != 503 || p.remaining > 50*time.Millisecond {
				t.Fatalf("parent boundary bypassed: status=%d remaining=%s", w.Code, p.remaining)
			}
			if canceled && p.called && p.contextError != context.Canceled {
				t.Fatal("cancellation not propagated")
			}
		})
	}
}
