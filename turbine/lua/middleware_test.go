package lua

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newMiddlewareTestEngine(t *testing.T, files map[string]string) *Engine {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	eng := New(dir, "", 2)
	if err := eng.Init(); err != nil {
		t.Fatalf("engine init: %v", err)
	}
	t.Cleanup(eng.Close)
	return eng
}

// A missing middleware file used to be silently treated as "no response",
// letting the request reach the handler unauthenticated.
func TestMiddlewareMissingFailsClosed(t *testing.T) {
	eng := newMiddlewareTestEngine(t, nil)

	_, err := eng.ExecuteRouteWithMiddleware("missing-route", "handle", []string{"DoesNotExist"}, &RequestData{})
	if err == nil {
		t.Fatal("expected missing middleware to fail the request")
	}
	if !strings.Contains(err.Error(), "middleware") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A middleware that raises at runtime must not fall through to the handler.
func TestMiddlewareRuntimeErrorFailsClosed(t *testing.T) {
	eng := newMiddlewareTestEngine(t, map[string]string{
		"Broken.lua": `local M = {}
function M.handle()
    error("boom")
end
return M`,
	})

	_, err := eng.ExecuteRouteWithMiddleware("missing-route", "handle", []string{"Broken"}, &RequestData{})
	if err == nil {
		t.Fatal("expected middleware runtime error to fail the request")
	}
}

// A middleware returning a response must short-circuit the route handler.
func TestMiddlewareResponseShortCircuits(t *testing.T) {
	eng := newMiddlewareTestEngine(t, map[string]string{
		"Block.lua": `local M = {}
function M.handle()
    return Response:status(401):text("blocked")
end
return M`,
	})

	resp, err := eng.ExecuteRouteWithMiddleware("missing-route", "handle", []string{"Block"}, &RequestData{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected middleware response")
	}
	if resp.Status != 401 {
		t.Fatalf("status = %d, want 401", resp.Status)
	}
	if resp.Body != "blocked" {
		t.Fatalf("body = %q, want blocked", resp.Body)
	}
}
