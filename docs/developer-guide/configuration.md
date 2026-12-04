# Configuration

Turbine configuration is YAML-based with environment variable overrides and sensible defaults.

## turbine.yml

```yaml
app:
  name: myapp
  env: development   # "development" enables hot reload/request logs
  port: 8080

database:
  driver: sqlite
  dsn: myapp.db
  query_timeout: 30
  disable_raw_sql: false

lua:
  path: scripts
  timeout: 30
  max_results: 1000
  http_timeout: 30
  http_max_response_bytes: 10485760

view:
  engine: html       # "html" = Pongo2, "go" = html/template

queue:
  driver: database   # "database", "memory", or "nats"
  concurrency: 5
  retry: 3

session:
  driver: cookie
  same_site: lax
  secure: false
  jwt_secret: change-me-in-production
  jwt_issuer: ""
  jwt_audience: ""

metrics:
  enabled: false
  path: /_metrics
  token: ""                    # production requires this...
  allow_unauthenticated: false # ...unless explicitly set to true
```

## Config Struct

```go
type Config struct {
    App      AppConfig      `yaml:"app"`
    Lua      LuaConfig      `yaml:"lua"`
    Database DatabaseConfig `yaml:"database"`
    Queue    QueueConfig    `yaml:"queue"`
    Session  SessionConfig  `yaml:"session"`
    View     ViewConfig     `yaml:"view"`
    Packages []string       `yaml:"packages"`
    // Derived fields (not in YAML):
    HTTP     HTTPConfig
    Auth     AuthConfig
    Cache    CacheConfig
    Logging  LoggingConfig
    CORS     CORSConfig
}
```

## Loading

```go
// From file
cfg, err := turbine.LoadConfig("turbine.yml")

// From bytes
cfg, err := turbine.LoadConfigBytes(yamlBytes)

// Check existence
if turbine.ConfigExists("turbine.yml") { ... }
```

Config loading order: YAML file → environment variables → defaults.

## Environment Variables

| Env Var | Overrides |
|---|---|
| `APP_NAME` | `app.name` |
| `APP_ENV` | `app.env` |
| `APP_PORT` | `app.port` |
| `APP_DEBUG` | `app.debug` |
| `DB_DRIVER` | `database.driver` |
| `DB_DSN` | `database.dsn` |
| `JWT_SECRET` | `session.jwt_secret` (and `auth.jwt_secret`) |
| `JWT_ISSUER` | `session.jwt_issuer` |
| `JWT_AUDIENCE` | `session.jwt_audience` |
| `SESSION_SECURE` | `session.secure` |
| `SESSION_SAME_SITE` | `session.same_site` |
| `LOG_LEVEL` | `logging.level` |
| `LOG_FORMAT` | `logging.format` |
| `CACHE_DRIVER` | `cache.driver` |
| `REDIS_URL` | `cache.redis_url` |
| `TRUST_PROXY` | `http.trust_proxy` |
| `METRICS_TOKEN` | `metrics.token` |
| `METRICS_ALLOW_UNAUTHENTICATED` | `metrics.allow_unauthenticated` |

## Defaults

```go
cfg := turbine.DefaultConfig()
```

Built-in defaults: port 8080, development mode, sqlite driver, memory cache, automatic Lua pool size, JWT secret "change-me-in-production" (production logs a warning), CORS origins `*` without credentials, 10 MB body limit, 30s DB/Lua/HTTP timeouts, 1000-row `Model.all()` cap.

## Exposing to Lua

```go
eng := lua.New("scripts", "", 4,
    lua.WithGlobalDeps(lua.GlobalDeps{
        ConfigData: cfg.Map(),  // Convert to map[string]any
    }),
)
```

Lua scripts access config via the `Config` global:

```lua
Config.App.Name        -- "myapp"
Config.Database.Driver -- "sqlite" (DSN is not exposed)
```

Keys are PascalCase because `cfg.Map()` is the JSON form of the config struct. Credential fields carry `json:"-"` and are omitted.
