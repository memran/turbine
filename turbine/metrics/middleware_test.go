package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricMethodCapsCardinality(t *testing.T) {
	if got := metricMethod("BREW"); got != "OTHER" {
		t.Fatalf("unknown method = %q, want OTHER", got)
	}
	if got := metricMethod(http.MethodGet); got != http.MethodGet {
		t.Fatalf("GET = %q", got)
	}
}

// Label values containing commas must not collide or split into extra labels.
func TestLabelValuesWithCommas(t *testing.T) {
	reg := NewRegistry()
	c := reg.Counter("commas", "test", "a", "b")
	c.With("x,y", "z").Inc()
	c.With("x", "y,z").Inc()

	values := c.SnapshotValues()
	if len(values) != 2 {
		t.Fatalf("expected 2 distinct label sets, got %d: %#v", len(values), values)
	}
}

func TestMiddlewareUnmatchedRouteLabel(t *testing.T) {
	reg := NewRegistry()
	mw := NewMiddleware(reg)
	h := mw.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/definitely/not/a/route", nil))

	found := false
	for key := range mw.requestsTotal.SnapshotValues() {
		if strings.Contains(key, "unmatched") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected an 'unmatched' path label, got %#v", mw.requestsTotal.SnapshotValues())
	}
}

func TestResponseWriterForwardsFlush(t *testing.T) {
	rw := &responseWriter{ResponseWriter: httptest.NewRecorder(), status: http.StatusOK}
	rw.Flush() // must not panic
	if _, ok := any(rw).(http.Flusher); !ok {
		t.Fatal("responseWriter should implement http.Flusher")
	}
}
