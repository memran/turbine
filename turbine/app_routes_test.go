package turbine

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	turbinehttp "github.com/memran/turbine/turbine/http"
	"github.com/memran/turbine/turbine/lua"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func newRouteTestEngine(t *testing.T, dir string, server *turbinehttp.Server) *lua.Engine {
	t.Helper()
	eng := lua.New(dir, "", 1, lua.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	registrar := lua.MakeRouteRegistrar(server, dir, eng.Cache())
	eng.RegisterModule("route", lua.NewRouteModule(registrar, dir))
	eng.SetGlobalDeps(lua.GlobalDeps{RouteRegistrar: registrar})
	if err := eng.Init(); err != nil {
		t.Fatalf("engine init: %v", err)
	}
	return eng
}

func appRequest(t *testing.T, server *turbinehttp.Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestAppReloadsLuaRouteDefinitions(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "AController.lua"), `
local A = {}
function A.index() return Response:json({ route = "a" }) end
return A
`)
	writeFile(t, filepath.Join(dir, "BController.lua"), `
local B = {}
function B.index() return Response:json({ route = "b" }) end
return B
`)
	writeFile(t, filepath.Join(dir, "routes.lua"), `Route.get("/a", "AController.index")`)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := turbinehttp.NewServer(":0", logger)
	server.SetEnv("development")
	eng := newRouteTestEngine(t, dir, server)
	defer eng.Close()
	server.SetLuaEngine(eng)

	app := &App{config: DefaultConfig(), logger: logger, server: server, lua: eng}
	server.BeginLuaRouteUpdate()
	if err := app.loadLuaRoutes(eng); err != nil {
		t.Fatalf("load routes: %v", err)
	}
	if err := eng.PreloadScriptCache(); err != nil {
		t.Fatalf("preload cache: %v", err)
	}
	server.CommitLuaRouteUpdate()

	if rec := appRequest(t, server, "/a"); rec.Code != http.StatusOK {
		t.Fatalf("/a initial = %d %s", rec.Code, rec.Body.String())
	}

	// Change routes.lua: remove /a, add /b.
	writeFile(t, filepath.Join(dir, "routes.lua"), `
local Route = require("route")
Route.get("/b", "BController.index")
Route.get("/inline", function()
    return Response:json({ route = "inline" })
end)
`)
	lua.ClearProtoCache(filepath.Join(dir, "routes.lua"))
	newEng, err := eng.Fork()
	if err != nil {
		t.Fatalf("fork: %v", err)
	}
	defer newEng.Close()

	server.BeginLuaRouteUpdate()
	if err := app.loadLuaRoutes(newEng); err != nil {
		server.AbortLuaRouteUpdate()
		t.Fatalf("reload routes: %v", err)
	}
	if err := newEng.PreloadScriptCache(); err != nil {
		server.AbortLuaRouteUpdate()
		t.Fatalf("preload new cache: %v", err)
	}
	server.CommitLuaRouteUpdate()
	server.SwapLuaEngine(newEng)

	if rec := appRequest(t, server, "/a"); rec.Code != http.StatusNotFound {
		t.Fatalf("/a after reload = %d, want 404", rec.Code)
	}
	if rec := appRequest(t, server, "/b"); rec.Code != http.StatusOK {
		t.Fatalf("/b after reload = %d %s", rec.Code, rec.Body.String())
	}
	if rec := appRequest(t, server, "/inline"); rec.Code != http.StatusOK {
		t.Fatalf("/inline after reload = %d %s", rec.Code, rec.Body.String())
	}
}
