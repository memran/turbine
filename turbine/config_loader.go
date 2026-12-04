package turbine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/memran/go-consolekit/console"
	"gopkg.in/yaml.v3"
)

func LoadConfig(paths ...string) (*Config, error) {
	path := "turbine.yml"
	if len(paths) > 0 && paths[0] != "" {
		path = paths[0]
	}

	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if _, err2 := os.ReadFile("turbine.yaml"); err2 == nil {
				data, err = os.ReadFile("turbine.yaml")
			} else {
				applyEnvOverrides(cfg)
				return cfg, nil
			}
		} else {
			return nil, fmt.Errorf("failed to read config %s: %w", path, err)
		}
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config %s: %w", path, err)
	}

	resolveDerived(cfg)
	applyEnvOverrides(cfg)

	return cfg, nil
}

func LoadConfigBytes(data []byte) (*Config, error) {
	cfg := DefaultConfig()

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	resolveDerived(cfg)
	applyEnvOverrides(cfg)

	return cfg, nil
}

func resolveDerived(cfg *Config) {
	if cfg.App.Port > 0 {
		cfg.HTTP.Addr = fmt.Sprintf(":%d", cfg.App.Port)
	}
	if cfg.App.Version == "" {
		cfg.App.Version = "0.1.0"
	}

	if cfg.Session.JWTSecret == "" {
		cfg.Session.JWTSecret = cfg.Auth.JWTSecret
		if cfg.Session.JWTSecret == "" {
			cfg.Session.JWTSecret = "change-me-in-production"
		}
	}

	if cfg.Auth.JWTSecret == "" {
		cfg.Auth.JWTSecret = cfg.Session.JWTSecret
	}

	// Issuer/audience may be configured in either section; mirror the value so
	// both the auth manager and Lua Config see the same setting.
	if cfg.Session.JWTIssuer == "" {
		cfg.Session.JWTIssuer = cfg.Auth.JWTIssuer
	}
	if cfg.Auth.JWTIssuer == "" {
		cfg.Auth.JWTIssuer = cfg.Session.JWTIssuer
	}
	if cfg.Session.JWTAudience == "" {
		cfg.Session.JWTAudience = cfg.Auth.JWTAudience
	}
	if cfg.Auth.JWTAudience == "" {
		cfg.Auth.JWTAudience = cfg.Session.JWTAudience
	}
}

func applyEnvOverrides(cfg *Config) {
	env := console.NewEnv()
	if v := env.Get("APP_NAME"); v != "" {
		cfg.App.Name = v
	}
	if v := env.Get("APP_ENV"); v != "" {
		cfg.App.Env = v
	}
	if v := env.GetInt("APP_PORT"); v != 0 {
		cfg.App.Port = v
		cfg.HTTP.Addr = fmt.Sprintf(":%d", v)
	}
	if env.GetBool("TRUST_PROXY", false) {
		cfg.HTTP.TrustProxy = true
	}
	cfg.App.Debug = env.GetBool("APP_DEBUG", false)

	if v := env.Get("DB_DRIVER"); v != "" {
		cfg.Database.Driver = v
	}
	if v := env.Get("DB_DSN"); v != "" {
		cfg.Database.DSN = v
	}

	if v := env.Get("JWT_SECRET"); v != "" {
		cfg.Auth.JWTSecret = v
		cfg.Session.JWTSecret = v
	}
	if v := env.Get("JWT_ISSUER"); v != "" {
		cfg.Auth.JWTIssuer = v
		cfg.Session.JWTIssuer = v
	}
	if v := env.Get("JWT_AUDIENCE"); v != "" {
		cfg.Auth.JWTAudience = v
		cfg.Session.JWTAudience = v
	}
	if v := env.Get("SESSION_SAME_SITE"); v != "" {
		cfg.Session.SameSite = v
	}
	if env.GetBool("SESSION_SECURE", false) {
		cfg.Session.Secure = true
	}
	if env.GetBool("METRICS_ALLOW_UNAUTHENTICATED", false) {
		cfg.Metrics.AllowUnauthenticated = true
	}

	if v := env.Get("LOG_LEVEL"); v != "" {
		cfg.Logging.Level = v
	}
	if v := env.Get("LOG_FORMAT"); v != "" {
		cfg.Logging.Format = v
	}

	if v := env.Get("CACHE_DRIVER"); v != "" {
		cfg.Cache.Driver = v
	}
	if v := env.Get("REDIS_URL"); v != "" {
		cfg.Cache.RedisURL = v
	}
	if v := env.Get("METRICS_TOKEN"); v != "" {
		cfg.Metrics.Token = v
	}
}

func ConfigExists(paths ...string) bool {
	path := "turbine.yml"
	if len(paths) > 0 && paths[0] != "" {
		path = paths[0]
	}

	if console.File(path).Exists() {
		return true
	}
	if p := strings.TrimSuffix(path, filepath.Ext(path)) + ".yaml"; p != path {
		if console.File(p).Exists() {
			return true
		}
	}
	return false
}
