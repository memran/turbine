package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memran/turbine/turbine/lua"
)

func corsCfg(origins []string, credentials bool) *CORSCfg {
	return &CORSCfg{
		Origins:     origins,
		Methods:     []string{"GET", "POST"},
		Headers:     []string{"Content-Type"},
		Credentials: credentials,
		MaxAgeSec:   600,
	}
}

func TestRecoveryDoesNotAppendAfterPartialWrite(t *testing.T) {
	h := Recovery(testServerLogger())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("partial"))
		panic("boom")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if rec.Body.String() != "partial" {
		t.Fatalf("body = %q, error document must not be appended", rec.Body.String())
	}
}

func TestRecoveryWrites500BeforeAnyOutput(t *testing.T) {
	h := Recovery(testServerLogger())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Internal Server Error") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestCORSReflectsOnlyAllowedOrigin(t *testing.T) {
	called := false
	h := CORS(corsCfg([]string{"https://app.example.com"}, false))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("disallowed origin got ACAO %q", got)
	}
	if !called {
		t.Fatal("request should still reach the handler")
	}
}

func TestCORSAllowsExactOriginWithCredentials(t *testing.T) {
	h := CORS(corsCfg([]string{"https://app.example.com"}, true))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Origin", "https://app.example.com")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("ACAO = %q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("credentials header = %q", got)
	}
}

func TestCORSWildcardWithoutCredentials(t *testing.T) {
	h := CORS(corsCfg([]string{"*"}, false))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Origin", "https://anything.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("ACAO = %q, want *", got)
	}
}

// A wildcard combined with credentials must reflect the origin, never emit "*".
func TestCORSWildcardWithCredentialsReflectsOrigin(t *testing.T) {
	h := CORS(corsCfg([]string{"*"}, true))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Origin", "https://anything.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://anything.example" {
		t.Fatalf("ACAO = %q, want reflected origin", got)
	}
}

func TestCORSPreflightDisallowedOriginHasNoHeaders(t *testing.T) {
	h := CORS(corsCfg([]string{"https://app.example.com"}, false))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("preflight must not reach the handler")
	}))

	req := httptest.NewRequest("OPTIONS", "/", nil)
	req.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("preflight leaked ACAO %q", got)
	}
}

func TestProductionErrorResponseHidesLocation(t *testing.T) {
	w := httptest.NewRecorder()
	detail := &lua.LuaErrorDetail{Message: "boom: SELECT * FROM secrets", File: "scripts/x.lua", Line: 12}

	renderLuaErrorJSON(w, detail, "production")
	body := w.Body.String()
	if strings.Contains(body, "scripts/x.lua") || strings.Contains(body, `"line"`) || strings.Contains(body, "SELECT") {
		t.Fatalf("production error leaked details: %s", body)
	}
	if !strings.Contains(body, "Internal Server Error") {
		t.Fatalf("expected a generic error message: %s", body)
	}

	// Development mode keeps the detail.
	w = httptest.NewRecorder()
	renderLuaErrorJSON(w, detail, "development")
	if !strings.Contains(w.Body.String(), "scripts/x.lua") {
		t.Fatalf("development error should include the location: %s", w.Body.String())
	}
}
