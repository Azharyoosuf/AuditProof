package httpapi

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/publication"
)

type exportBudgetTrust struct {
	RetainedTrust
	calls        int
	remaining    time.Duration
	contextError error
}

func (p *exportBudgetTrust) Load(ctx context.Context, tenant string) (publication.View, error) {
	p.calls++
	p.contextError = ctx.Err()
	d, ok := ctx.Deadline()
	p.remaining = time.Until(d)
	if !ok || p.remaining < 21*time.Second {
		return publication.View{}, publication.ErrTrust
	}
	return p.RetainedTrust.Load(ctx, tenant)
}

func TestRetainedExportPreservesParentBoundary(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		t.Run(map[bool]string{false: "short_parent", true: "canceled_parent"}[canceled], func(t *testing.T) {
			f := retainedHTTPFixtureNew(t, 1, 1)
			p := &exportBudgetTrust{RetainedTrust: f.server.cfg.Retained}
			f.server.cfg.Retained = p
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if canceled {
				cancel()
			}
			r := httptest.NewRequest("GET", "http://localhost/api/export", nil).WithContext(ctx)
			r.Header.Set("Authorization", "Bearer synthetic-retained-reader")
			w := httptest.NewRecorder()
			f.server.ServeHTTP(w, r)
			if w.Code < 400 {
				t.Fatal("insufficient or canceled export context reported success")
			}
			if p.calls > 0 && (p.remaining > 50*time.Millisecond || (canceled && p.contextError != context.Canceled)) {
				t.Fatal("export extended parent boundary")
			}
		})
	}
}
func TestRetainedExportAllowsBothBoundedTrustReads(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 1, 1)
	p := &exportBudgetTrust{RetainedTrust: f.server.cfg.Retained}
	f.server.cfg.Retained = p
	w := retainedHTTPRequest(f.server, "GET", "/api/export", "", "synthetic-retained-reader")
	if w.Code != 200 || p.calls != 2 {
		t.Fatalf("export lost second trust validation or sufficient budget: status=%d calls=%d remaining=%s", w.Code, p.calls, p.remaining)
	}
	if p.remaining > 25*time.Second || p.remaining < 21*time.Second {
		t.Fatal("export budget is not bounded to its25second contract")
	}
}
