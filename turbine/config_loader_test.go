package turbine

import (
	"os"
	"testing"
)

func TestLoadConfigBytes(t *testing.T) {
	yaml := `
app:
  name: turbine-app
  env: local
  port: 8080

lua:
  path: app/scripts

database:
  driver: sqlite
  dsn: storage/database.sqlite

queue:
  driver: database
  concurrency: 5
  retry: 3

session:
  driver: cookie

view:
  engine: pongo2

packages:
  - github.com/acme/turbine-qrcode
`
	cfg, err := LoadConfigBytes([]byte(yaml))
	if err != nil {
		t.Fatalf("LoadConfigBytes failed: %v", err)
	}

	if cfg.App.Name != "turbine-app" {
		t.Errorf("expected App.Name 'turbine-app', got %q", cfg.App.Name)
	}
	if cfg.App.Env != "local" {
		t.Errorf("expected App.Env 'local', got %q", cfg.App.Env)
	}
	if cfg.App.Port != 8080 {
		t.Errorf("expected App.Port 8080, got %d", cfg.App.Port)
	}
	if cfg.Lua.Path != "app/scripts" {
		t.Errorf("expected Lua.Path 'app/scripts', got %q", cfg.Lua.Path)
	}
	if cfg.Database.Driver != "sqlite" {
		t.Errorf("expected Database.Driver 'sqlite', got %q", cfg.Database.Driver)
	}
	if cfg.Database.DSN != "storage/database.sqlite" {
		t.Errorf("expected Database.DSN 'storage/database.sqlite', got %q", cfg.Database.DSN)
	}
	if cfg.Queue.Driver != "database" {
		t.Errorf("expected Queue.Driver 'database', got %q", cfg.Queue.Driver)
	}
	if cfg.Queue.Concurrency != 5 {
		t.Errorf("expected Queue.Concurrency 5, got %d", cfg.Queue.Concurrency)
	}
	if cfg.Queue.Retry != 3 {
		t.Errorf("expected Queue.Retry 3, got %d", cfg.Queue.Retry)
	}
	if cfg.Session.Driver != "cookie" {
		t.Errorf("expected Session.Driver 'cookie', got %q", cfg.Session.Driver)
	}
	if cfg.View.Engine != "pongo2" {
		t.Errorf("expected View.Engine 'pongo2', got %q", cfg.View.Engine)
	}
	if len(cfg.Packages) != 1 || cfg.Packages[0] != "github.com/acme/turbine-qrcode" {
		t.Errorf("unexpected Packages: %v", cfg.Packages)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := LoadConfigBytes([]byte(`app:
  name: minimal
`))
	if err != nil {
		t.Fatalf("LoadConfigBytes failed: %v", err)
	}

	if cfg.App.Name != "minimal" {
		t.Errorf("expected App.Name 'minimal', got %q", cfg.App.Name)
	}

	if cfg.HTTP.Addr != ":8080" {
		t.Errorf("expected HTTP.Addr ':8080' (from resolved default), got %q", cfg.HTTP.Addr)
	}
}

func TestJWTSecretFromYAML(t *testing.T) {
	cfg, err := LoadConfigBytes([]byte("session:\n  jwt_secret: from-yaml\n"))
	if err != nil {
		t.Fatalf("LoadConfigBytes failed: %v", err)
	}
	if cfg.Session.JWTSecret != "from-yaml" {
		t.Errorf("expected Session.JWTSecret 'from-yaml', got %q", cfg.Session.JWTSecret)
	}
	if cfg.Auth.JWTSecret != "from-yaml" {
		t.Errorf("expected Auth.JWTSecret to mirror session secret, got %q", cfg.Auth.JWTSecret)
	}
}

func TestJWTSecretEnvWins(t *testing.T) {
	t.Setenv("JWT_SECRET", "from-env")
	cfg, err := LoadConfigBytes([]byte("session:\n  jwt_secret: from-yaml\n"))
	if err != nil {
		t.Fatalf("LoadConfigBytes failed: %v", err)
	}
	if cfg.Session.JWTSecret != "from-env" {
		t.Errorf("expected env secret to win, got %q", cfg.Session.JWTSecret)
	}
}

func TestJWTIdentityAndSameSiteFromYAML(t *testing.T) {
	cfg, err := LoadConfigBytes([]byte(`session:
  jwt_issuer: my-issuer
  jwt_audience: my-api
  same_site: strict
`))
	if err != nil {
		t.Fatalf("LoadConfigBytes failed: %v", err)
	}
	if cfg.Session.JWTIssuer != "my-issuer" || cfg.Auth.JWTIssuer != "my-issuer" {
		t.Fatalf("issuer not mirrored: session=%q auth=%q", cfg.Session.JWTIssuer, cfg.Auth.JWTIssuer)
	}
	if cfg.Session.JWTAudience != "my-api" || cfg.Auth.JWTAudience != "my-api" {
		t.Fatalf("audience not mirrored: session=%q auth=%q", cfg.Session.JWTAudience, cfg.Auth.JWTAudience)
	}
	if cfg.Session.SameSite != "strict" {
		t.Fatalf("same_site = %q", cfg.Session.SameSite)
	}
}

func TestJWTSecretDefault(t *testing.T) {
	cfg, err := LoadConfigBytes([]byte("app:\n  name: x\n"))
	if err != nil {
		t.Fatalf("LoadConfigBytes failed: %v", err)
	}
	if cfg.Session.JWTSecret != "change-me-in-production" {
		t.Errorf("expected default secret, got %q", cfg.Session.JWTSecret)
	}
}

func TestConfigEnvOverrides(t *testing.T) {
	os.Setenv("APP_NAME", "env-app")
	os.Setenv("APP_PORT", "9090")
	os.Setenv("DB_DSN", "postgres://localhost/mydb")
	defer func() {
		os.Unsetenv("APP_NAME")
		os.Unsetenv("APP_PORT")
		os.Unsetenv("DB_DSN")
	}()

	cfg, err := LoadConfigBytes([]byte(`app:
  name: yaml-app
`))
	if err != nil {
		t.Fatalf("LoadConfigBytes failed: %v", err)
	}

	if cfg.App.Name != "env-app" {
		t.Errorf("expected App.Name 'env-app' (env override), got %q", cfg.App.Name)
	}
	if cfg.App.Port != 9090 {
		t.Errorf("expected App.Port 9090 (env override), got %d", cfg.App.Port)
	}
	if cfg.Database.DSN != "postgres://localhost/mydb" {
		t.Errorf("expected Database.DSN 'postgres://localhost/mydb', got %q", cfg.Database.DSN)
	}
}
