package turbine

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	turbinehttp "github.com/memran/turbine/turbine/http"
)

func testMetricsApp(env, token string, allowUnauthenticated bool) *App {
	cfg := DefaultConfig()
	cfg.App.Env = env
	cfg.Metrics.Enabled = true
	cfg.Metrics.Token = token
	cfg.Metrics.AllowUnauthenticated = allowUnauthenticated

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &App{
		config: cfg,
		logger: logger,
		server: turbinehttp.NewServer(":0", logger),
	}
}

func metricsStatus(t *testing.T, app *App) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, app.config.Metrics.Path, nil)
	rec := httptest.NewRecorder()
	app.server.Handler().ServeHTTP(rec, req)
	return rec.Code
}

func TestMetricsFailsClosedInProductionWithoutToken(t *testing.T) {
	app := testMetricsApp("production", "", false)
	app.initMetrics()
	if status := metricsStatus(t, app); status != http.StatusNotFound {
		t.Fatalf("metrics without token = %d, want 404", status)
	}
}

func TestMetricsAllowsExplicitUnauthenticatedProduction(t *testing.T) {
	app := testMetricsApp("production", "", true)
	app.initMetrics()
	if status := metricsStatus(t, app); status != http.StatusOK {
		t.Fatalf("explicit unauthenticated metrics = %d, want 200", status)
	}
}

func TestMetricsRequiresConfiguredToken(t *testing.T) {
	app := testMetricsApp("production", "secret", false)
	app.initMetrics()
	if status := metricsStatus(t, app); status != http.StatusUnauthorized {
		t.Fatalf("metrics without bearer token = %d, want 401", status)
	}

	req := httptest.NewRequest(http.MethodGet, app.config.Metrics.Path, nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	app.server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics with bearer token = %d, want 200", rec.Code)
	}
}
