package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicAssetBoundary(t *testing.T) {
	h := Handler()
	for _, path := range []string{"/", "/styles.css", "/app.js", "/helpers.mjs", "/finance.mjs", "/finance-helpers.mjs", "/reports.mjs"} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		if r.Code != http.StatusOK || r.Body.Len() == 0 {
			t.Fatalf("GET %s: status=%d bytes=%d", path, r.Code, r.Body.Len())
		}
	}
	for _, path := range []string{"/public/", "/assets.go", "/helpers_test.mjs", "/finance_test.mjs", "/reports_test.mjs", "/missing", "/index.html"} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		if r.Code != http.StatusNotFound {
			t.Fatalf("GET %s: status=%d, want 404", path, r.Code)
		}
	}
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("test")))
	if r.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /: status=%d, want 405", r.Code)
	}
}
