package http

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/memran/turbine/turbine/lua"
	"github.com/memran/turbine/turbine/metrics"
)

func testServerLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func request(t *testing.T, s *Server, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestResponseWriterPreservesContentTypeSniffing(t *testing.T) {
	s := NewServer(":0", testServerLogger())
	s.Get("/html", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<!doctype html><title>x</title>"))
	})

	rec := request(t, s, "GET", "/html")
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", got)
	}
}

func TestLuaRoutesCanBeReplaced(t *testing.T) {
	s := NewServer(":0", testServerLogger())
	s.LuaRoute("GET", "/old", "old.lua")

	if rec := request(t, s, "GET", "/old"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("/old before reload = %d, want 500 (engine missing)", rec.Code)
	}

	s.BeginLuaRouteUpdate()
	s.LuaRoute("GET", "/new", "new.lua")
	s.CommitLuaRouteUpdate()

	if rec := request(t, s, "GET", "/old"); rec.Code != http.StatusNotFound {
		t.Fatalf("/old after reload = %d, want 404", rec.Code)
	}
	if rec := request(t, s, "GET", "/new"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("/new after reload = %d, want 500 (engine missing)", rec.Code)
	}

	routes := s.Router().Routes()
	if len(routes) != 1 || routes[0].Pattern != "/new" || routes[0].Type != "lua" {
		t.Fatalf("route list not replaced: %#v", routes)
	}
}

func TestLuaRoutesTakePrecedenceOverStatic(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "asset.txt"), []byte("static"), 0o644); err != nil {
		t.Fatalf("write static file: %v", err)
	}

	s := NewServer(":0", testServerLogger())
	s.Static("/", dir)
	s.LuaRoute("GET", "/asset.txt", "controller.lua")

	// Without an engine the Lua handler returns 500; the important part is that
	// the static wildcard did not swallow the route.
	if rec := request(t, s, "GET", "/asset.txt"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("lua route = %d, want 500", rec.Code)
	}

	s.BeginLuaRouteUpdate()
	s.CommitLuaRouteUpdate()

	rec := request(t, s, "GET", "/asset.txt")
	if rec.Code != http.StatusOK || rec.Body.String() != "static" {
		t.Fatalf("static fallback = %d %q", rec.Code, rec.Body.String())
	}
}

func TestLuaRoutePatternIsRecordedByMetrics(t *testing.T) {
	reg := metrics.NewRegistry()
	s := NewServer(":0", testServerLogger())
	s.Use(metrics.NewMiddleware(reg).Handler)
	s.LuaRoute("GET", "/items/{id}", "missing.lua")

	request(t, s, "GET", "/items/42")

	counter := reg.CounterByName("http_requests_total")
	if counter == nil {
		t.Fatal("requests counter missing")
	}
	found := false
	for labels := range counter.SnapshotValues() {
		if strings.Contains(labels, "/items/{id}") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("route pattern not recorded: %#v", counter.SnapshotValues())
	}
}

func TestLuaRouteParamsSurviveNestedMux(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "show.lua")
	if err := os.WriteFile(script, []byte(`
function handle()
    return Response:json({ id = Request:param("id") })
end
`), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}

	eng := lua.New(dir, "", 1, lua.WithLogger(testServerLogger()))
	if err := eng.Init(); err != nil {
		t.Fatalf("lua init: %v", err)
	}
	defer eng.Close()

	s := NewServer(":0", testServerLogger())
	s.SetLuaEngine(eng)
	s.LuaRoute("GET", "/items/{id}", script+"::handle")

	rec := request(t, s, "GET", "/items/42")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if body := strings.TrimSpace(rec.Body.String()); body != `{"id":"42"}` {
		t.Fatalf("body = %q", body)
	}
}
