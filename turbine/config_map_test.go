package turbine

import "testing"

// The Lua Config global is the JSON of the Config struct; credential-bearing
// fields must not be exposed to scripts or templates.
func TestConfigMapRedactsSecrets(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Database.DSN = "postgres://user:pass@host/db"
	cfg.Session.JWTSecret = "session-secret"
	cfg.Auth.JWTSecret = "auth-secret"
	cfg.Email.Password = "email-password"
	cfg.AI.APIKey = "ai-key"
	cfg.Cache.RedisURL = "redis://:pass@host:6379"
	cfg.Queue.NATSURL = "nats://user:pass@host:4222"
	cfg.Metrics.Token = "metrics-secret"

	m := cfg.Map()

	check := func(section, key string) {
		t.Helper()
		value, ok := m[section]
		if !ok {
			t.Fatalf("missing section %s", section)
		}
		fields, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("section %s is not a map", section)
		}
		if _, leaked := fields[key]; leaked {
			t.Fatalf("%s.%s leaked into Config", section, key)
		}
	}

	check("Database", "DSN")
	check("Session", "JWTSecret")
	check("Auth", "JWTSecret")
	check("Email", "Password")
	check("AI", "APIKey")
	check("Cache", "RedisURL")
	check("Queue", "NATSURL")
	check("Metrics", "Token")

	// Non-secret values must still be available.
	if app, ok := m["App"].(map[string]any); !ok || app["Name"] == nil {
		t.Fatalf("App.Name missing from Config: %#v", m["App"])
	}
}
