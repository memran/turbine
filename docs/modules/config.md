# Configuration

Turbine reads `turbine.yml` (or `turbine.yaml`) from the current working directory, then applies environment overrides.

## Full example

```yaml
app:
  name: myapp
  env: development       # development enables hot reload and debug behavior
  port: 8080
  # debug is not read from YAML; use APP_DEBUG

database:
  driver: sqlite         # sqlite, postgres, mysql
  dsn: myapp.db
  migrations_dir: database/migrations
  pool_size: 0
  max_open: 25
  max_idle: 5
  lifetime: 300
  log_queries: false
  query_timeout: 30
  disable_raw_sql: false

lua:
  path: scripts
  pool_size: 0
  commands_dir: commands
  timeout: 30
  max_results: 1000
  http_timeout: 30
  http_max_response_bytes: 10485760

queue:
  driver: database       # database or nats
  concurrency: 5
  retry: 3
  nats_url: nats://localhost:4222
  nats_stream: jobs

session:
  driver: cookie
  secure: false
  same_site: lax
  jwt_secret: change-me-in-production
  jwt_issuer: ""
  jwt_audience: ""

view:
  engine: pongo2         # pongo2 or go

metrics:
  enabled: false
  path: /_metrics
  token: ""
  allow_unauthenticated: false

ai:
  provider: ""           # openai, anthropic, ollama
  api_key: ""
  base_url: ""
  model: ""

email:
  host: ""
  port: 587
  username: ""
  password: ""
  from: ""

packages: []
```

## Environment overrides

These variables are applied after YAML is loaded:

| Variable | Effect |
|---|---|
| `APP_NAME` | `app.name` |
| `APP_ENV` | `app.env` |
| `APP_PORT` | `app.port` and HTTP listen address |
| `APP_DEBUG` | `app.debug` |
| `TRUST_PROXY` | `http.trust_proxy` |
| `DB_DRIVER` | `database.driver` |
| `DB_DSN` | `database.dsn` |
| `JWT_SECRET` | session and auth JWT secret |
| `JWT_ISSUER` | session and auth issuer |
| `JWT_AUDIENCE` | session and auth audience |
| `SESSION_SAME_SITE` | `session.same_site` |
| `SESSION_SECURE` | `session.secure` |
| `LOG_LEVEL` | logging level (`debug`, `info`, `warn`, `error`) |
| `LOG_FORMAT` | `text` or `json` |
| `CACHE_DRIVER` | `memory` or `redis` |
| `REDIS_URL` | Redis connection URL |
| `METRICS_TOKEN` | metrics bearer token |
| `METRICS_ALLOW_UNAUTHENTICATED` | allow unauthenticated metrics |

In this release, logging, cache, CORS, and HTTP timing are configured through defaults and environment variables; the `http:`, `cache:`, `logging:`, and `cors:` YAML blocks are not decoded. Keep those concerns in environment variables or Go code.

## Defaults

| Setting | Default |
|---|---|
| App environment | `development` |
| Port | `8080` |
| Database | SQLite, `turbine.db` |
| Database timeouts | 30 seconds |
| Lua timeout | 30 seconds |
| Lua HTTP timeout / response cap | 30 seconds / 10 MB |
| `Model.all()` cap | 1000 rows |
| Request body limit | 10 MB |
| Session driver | cookie |
| Session SameSite | lax |
| JWT secret | `change-me-in-production` (production logs a warning) |
| Cache | memory |
| Queue | database storage |
| View engine | Pongo2 |

## Lua `Config` global

The `Config` global is the JSON form of the Go config struct, so keys are **PascalCase**:

```lua
Config.App.Name
Config.App.Env
Config.App.Port
Config.Database.Driver
Config.Lua.MaxResults
Config.Queue.Concurrency
Config.Metrics.Enabled
```

Credential fields are omitted from the JSON representation:

- `Database.DSN`
- `Session.JWTSecret` / `Auth.JWTSecret`
- `Email.Password`
- `AI.APIKey`
- `Cache.RedisURL`
- `Queue.NATSURL`
- `Metrics.Token`

Use nil-safe access for optional values:

```lua
local isDev = Config.App and Config.App.Env == "development"
local maxResults = Config.Lua and Config.Lua.MaxResults or 1000
```

## Go API

```go
cfg, err := turbine.LoadConfig("turbine.yml")
if err != nil {
    log.Fatal(err)
}

cfg.App.Name = "myapp"
cfg.App.Env = "production"

data := cfg.Map() // PascalCase map exposed to Lua as Config
```

```go
cfg := turbine.DefaultConfig()
```

Loading order: built-in defaults → YAML → derived values → environment overrides.

## Validation and production notes

- Production should set `JWT_SECRET`; the default is public.
- Set `SESSION_SECURE=true` behind HTTPS and choose `same_site` deliberately.
- Metrics in production require `METRICS_TOKEN` unless `metrics.allow_unauthenticated: true` is explicitly set.
- Keep `database.disable_raw_sql: true` if your Lua code should not execute raw SQL.
- `http.trust_proxy` is off, so `X-Forwarded-For` is ignored until enabled.

## Related pages

- [Configuration deep dive](../developer-guide/configuration.md)
- [Installation](../installation.md)
- [Logging](logging.md)
- [Metrics](metrics.md)
