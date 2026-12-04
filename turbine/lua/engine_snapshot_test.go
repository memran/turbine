package lua

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/memran/turbine/turbine/template"
	glua "github.com/yuin/gopher-lua"
)

func createTestEngine(t *testing.T) *Engine {
	t.Helper()
	dir := t.TempDir()
	eng := New(dir, "", 2, WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	return eng
}

func TestEngineSnapshot_StaysAliveDuringRequest(t *testing.T) {
	eng := createTestEngine(t)
	if err := eng.Init(); err != nil {
		t.Fatal(err)
	}

	if !eng.acquire() {
		t.Fatal("acquire should succeed")
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(100 * time.Millisecond)
		eng.release()
	}()

	time.Sleep(10 * time.Millisecond)

	closeDone := make(chan struct{})
	go func() {
		eng.Close()
		close(closeDone)
	}()

	select {
	case <-closeDone:
		t.Fatal("Close should have blocked while request active")
	case <-time.After(50 * time.Millisecond):
	}

	<-done
	<-closeDone
}

func TestEngineSnapshot_ForkCreatesIndependentEngine(t *testing.T) {
	eng := createTestEngine(t)
	if err := eng.Init(); err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	newEng, err := eng.Fork()
	if err != nil {
		t.Fatal(err)
	}
	defer newEng.Close()

	if newEng.pool == eng.pool {
		t.Fatal("Fork should create new pool")
	}

	_, err = newEng.Execute(`return 1+1`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestInlineFunctionRoute(t *testing.T) {
	dir := t.TempDir()
	eng := New(dir, "", 2, WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	if err := eng.Init(); err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	ls := eng.pool.Get()
	script := `
		local fn = function()
			return Response:json({ name = "test" })
		end
		return fn
	`
	if err := ls.DoString(script); err != nil {
		t.Fatal(err)
	}
	proto := ls.Get(-1).(*glua.LFunction).Proto
	ls.Pop(1)

	eng.Cache().StoreInlineProto("inline:GET:/hello/:name::handle", proto)
	if err := eng.PreloadScriptCache(); err != nil {
		t.Fatal(err)
	}

	eng.pool.Put(ls)

	r, _ := http.NewRequest("GET", "/hello/test", nil)
	rd := &RequestData{
		Request:   r,
		Body:      "",
		ChiParams: map[string]string{},
	}

	resp, err := eng.ExecuteRouteTarget("inline:GET:/hello/:name", "handle", rd)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != 200 {
		t.Fatalf("expected 200, got %d", resp.Status)
	}
	if resp.Body != `{"name":"test"}` {
		t.Fatalf("unexpected body: %s", resp.Body)
	}
}

func TestInlineRouteRegistration(t *testing.T) {
	dir := t.TempDir()
	eng := New(dir, "", 2, WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))

	mockServer := &mockLuaServer{}
	registrar := MakeRouteRegistrar(mockServer, dir, eng.Cache())
	eng.SetGlobalDeps(GlobalDeps{
		RouteRegistrar: registrar,
	})

	if err := eng.Init(); err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	script := `
		Route.get("/hello/:name", function()
			return Response:json({ name = "test" })
		end)
	`
	if err := eng.DoString(script); err != nil {
		t.Fatal(err)
	}

	if err := eng.PreloadScriptCache(); err != nil {
		t.Fatal(err)
	}

	r, _ := http.NewRequest("GET", "/hello/test", nil)
	rd := &RequestData{
		Request:   r,
		Body:      "",
		ChiParams: map[string]string{},
	}

	resp, err := eng.ExecuteRouteTarget("inline:GET:/hello/:name", "handle", rd)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != 200 {
		t.Fatalf("expected 200, got %d", resp.Status)
	}
	if resp.Body != `{"name":"test"}` {
		t.Fatalf("unexpected body: %s", resp.Body)
	}
}

func TestViewWithPongo2(t *testing.T) {
	dir := t.TempDir()
	viewDir := t.TempDir()
	os.WriteFile(filepath.Join(viewDir, "test.html"), []byte("{{ title }} says {{ message }}"), 0644)

	eng := New(dir, "", 2, WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	eng.SetGlobalDeps(GlobalDeps{
		ViewDir:  viewDir,
		Renderer: template.NewPongo2(viewDir),
	})

	if err := eng.Init(); err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	result, err := eng.Execute(`return View:render("test.html", { title = "Hello", message = "World" })`)
	if err != nil {
		t.Fatal(err)
	}
	s := result.(glua.LString)
	if string(s) != "Hello says World" {
		t.Fatalf("unexpected result: %q", string(s))
	}
}

type mockLuaServer struct{}

func (m *mockLuaServer) LuaRoute(method, pattern, scriptPath string, middleware ...string) {}

func TestPongoNumericRendering(t *testing.T) {
	dir := t.TempDir()
	viewDir := t.TempDir()
	os.WriteFile(filepath.Join(viewDir, "test.html"), []byte("n={{ n }},f={{ f }},z={{ z }}"), 0644)

	eng := New(dir, "", 2, WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	eng.SetGlobalDeps(GlobalDeps{
		ViewDir:  viewDir,
		Renderer: template.NewPongo2(viewDir),
	})

	if err := eng.Init(); err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	result, err := eng.Execute(`return View:render("test.html", { n = 42, f = 3.14, z = 0 })`)
	if err != nil {
		t.Fatal(err)
	}
	out := string(result.(glua.LString))
	if out != "n=42,f=3.140000,z=0" {
		t.Errorf("unexpected result: %q", out)
	}
}

func TestInlineRouteWithView(t *testing.T) {
	dir := t.TempDir()
	viewDir := t.TempDir()
	os.WriteFile(filepath.Join(viewDir, "test.html"), []byte("{{ message }}"), 0644)

	eng := New(dir, "", 2, WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))

	mockServer := &mockLuaServer{}
	registrar := MakeRouteRegistrar(mockServer, dir, eng.Cache())
	eng.SetGlobalDeps(GlobalDeps{
		RouteRegistrar: registrar,
		ViewDir:        viewDir,
		Renderer:       template.NewPongo2(viewDir),
	})

	if err := eng.Init(); err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	script := `
		Route.get("/view-page", function()
			return View:render("test.html", { message = "Pongo2 works!" })
		end)
	`
	if err := eng.DoString(script); err != nil {
		t.Fatal(err)
	}

	if err := eng.PreloadScriptCache(); err != nil {
		t.Fatal(err)
	}

	r, _ := http.NewRequest("GET", "/view-page", nil)
	rd := &RequestData{Request: r, Body: "", ChiParams: map[string]string{}}

	resp, err := eng.ExecuteRouteTarget("inline:GET:/view-page", "handle", rd)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != 200 {
		t.Fatalf("expected 200, got %d", resp.Status)
	}
	if resp.Body != "Pongo2 works!" {
		t.Fatalf("unexpected body: %q", resp.Body)
	}
}
