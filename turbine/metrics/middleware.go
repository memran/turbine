package metrics

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

type Middleware struct {
	reg              *Registry
	requestsTotal    *Counter
	requestDuration  *Histogram
	requestsInFlight *Gauge
	responseSize     *Counter
	ignorePaths      map[string]bool
}

func NewMiddleware(reg *Registry) *Middleware {
	return &Middleware{
		reg: reg,
		requestsTotal: reg.Counter("http_requests_total",
			"Total HTTP requests", "method", "path", "status"),
		requestDuration: reg.Histogram("http_request_duration_seconds",
			"HTTP request duration in seconds", nil, "method", "path"),
		requestsInFlight: reg.Gauge("http_requests_in_flight",
			"Current HTTP requests in flight", "method"),
		responseSize: reg.Counter("http_response_size_bytes_total",
			"Total HTTP response bytes", "method", "path"),
		ignorePaths: map[string]bool{"/_metrics": true, "/debug": true},
	}
}

func (m *Middleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		for ignore := range m.ignorePaths {
			if strings.HasPrefix(path, ignore) {
				next.ServeHTTP(w, r)
				return
			}
		}

		method := metricMethod(r.Method)

		m.requestsInFlight.With(method).Inc()
		// Decrement even if the handler panics (Recovery runs further up).
		defer m.requestsInFlight.With(method).Dec()

		ww := &responseWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(ww, r)
		dur := time.Since(start)

		routePath := "unmatched"
		if chiCtx := chi.RouteContext(r.Context()); chiCtx != nil {
			if pattern := chiCtx.RoutePattern(); pattern != "" {
				routePath = pattern
			}
		}

		statusStr := http.StatusText(ww.status)
		if statusStr == "" {
			statusStr = http.StatusText(http.StatusOK)
		}

		m.requestsTotal.With(method, routePath, statusStr).Inc()
		m.requestDuration.With(method, routePath).Observe(dur.Seconds())
		m.responseSize.With(method, routePath).Add(int64(ww.size))
	})
}

// metricMethod limits the method label to known verbs so arbitrary client
// methods cannot blow up label cardinality.
func metricMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodHead, http.MethodOptions:
		return method
	default:
		return "OTHER"
	}
}

type responseWriter struct {
	http.ResponseWriter
	status      int
	size        int
	wroteHeader bool
}

func (rw *responseWriter) WriteHeader(code int) {
	if rw.wroteHeader {
		return
	}
	rw.wroteHeader = true
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	// Do not call WriteHeader(200) here: that would suppress net/http's
	// Content-Type sniffing on the first write.
	rw.wroteHeader = true
	n, err := rw.ResponseWriter.Write(b)
	rw.size += n
	return n, err
}

func (rw *responseWriter) Unwrap() http.ResponseWriter {
	return rw.ResponseWriter
}

func (rw *responseWriter) Flush() {
	rw.wroteHeader = true
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (rw *responseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := rw.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("http.ResponseWriter does not implement http.Hijacker")
	}
	return h.Hijack()
}
