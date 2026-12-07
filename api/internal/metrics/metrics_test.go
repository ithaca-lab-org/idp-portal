package metrics

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestMiddlewareLabelsByPatternNotPath(t *testing.T) {
	m := New()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/namespaces/{ns}/workloads", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("GET /ok", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) })
	h := m.Middleware(mux)

	for _, path := range []string{"/api/namespaces/a/workloads", "/api/namespaces/b/workloads", "/ok", "/nope/xyz"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	if got := testutil.ToFloat64(m.requests.WithLabelValues("GET", "GET /api/namespaces/{ns}/workloads", "404")); got != 2 {
		t.Fatalf("namespaced route count = %v, want 2 (one series for both namespaces)", got)
	}
	if got := testutil.ToFloat64(m.requests.WithLabelValues("GET", "GET /ok", "200")); got != 1 {
		t.Fatalf("implicit 200 count = %v, want 1", got)
	}
	if got := testutil.ToFloat64(m.requests.WithLabelValues("GET", "unmatched", "404")); got != 1 {
		t.Fatalf("unmatched count = %v, want 1", got)
	}

	// Invented methods share one series.
	for _, method := range []string{"FOO1", "FOO2", "FOO3"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(method, "/ok", nil))
	}
	if got := testutil.CollectAndCount(m.requests); got > 5 {
		t.Fatalf("series = %d after invented methods, want a bounded number", got)
	}
}
