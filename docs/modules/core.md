# Core and App

The `turbine` package is the application container. It wires the HTTP server, database, Lua runtime, cache, queue, auth, events, scheduler, templates, metrics, and pkgbridge into one process.

## Quick start

```go
package main

import (
    "log"

    "github.com/memran/turbine/turbine"
    "github.com/memran/turbine/turbine/cache"
)

func main() {
    cfg := turbine.DefaultConfig()
    cfg.App.Name = "myapp"
    cfg.App.Env = "development"
    cfg.App.Port = 8080

    app := turbine.New(cfg)
    app.WithCache(cache.NewMemory("myapp:"))

    if err := app.Start(&turbine.ServeOptions{
        Addr:        ":8080",
        LogRequests: true,
    }); err != nil {
        log.Fatal(err)
    }
}
```

For most applications the CLI runs this path for you:

```sh
turbine serve
```

## Public API

### Construction

| Function | Description |
|---|---|
| `turbine.DefaultConfig() *turbine.Config` | Returns the built-in defaults. |
| `turbine.LoadConfig(path string) (*turbine.Config, error)` | Reads YAML and applies environment overrides. |
| `turbine.LoadConfigBytes(data []byte) (*turbine.Config, error)` | Loads configuration from bytes. |
| `turbine.New(cfg *turbine.Config) *turbine.App` | Creates the application container and logger. |

### App accessors

| Method | Returns |
|---|---|
| `Config()` | `*turbine.Config` |
| `Logger()` | `*slog.Logger` |
| `Server()` | `*http.Server` |
| `Router()` | `*http.Router` |
| `DB()` | `*database.Engine` |
| `Lua()` | `*lua.Engine` |
| `Cache()` | `cache.Cache` |
| `Queue()` | `queue.Queue` |
| `AI()` | `*ai.Gateway` |
| `Email()` | `*email.Client` |
| `Auth()` | `*auth.Manager` |
| `Events()` | `*events.Dispatcher` |
| `Scheduler()` | `*scheduler.Scheduler` |
| `PkgBridge()` | `*pkgbridge.Manager` |
| `Migration()` | `*migration.Service` |
| `Metrics()` | `*metrics.Registry` |

### Service injection

All `WithXxx` methods return the app, so they can be chained:

```go
app := turbine.New(cfg).
    WithDatabase(db).
    WithCache(cache.NewMemory("app:")).
    WithEvents(events.New(logger)).
    WithScheduler(scheduler.New(logger))
```

| Method | Service |
|---|---|
| `WithDatabase(*database.Engine)` | SQL engine |
| `WithLua(*lua.Engine)` | Lua runtime |
| `WithCache(cache.Cache)` | Cache implementation |
| `WithQueue(queue.Queue)` | Queue implementation |
| `WithAuth(*auth.Manager)` | JWT/session manager |
| `WithEvents(*events.Dispatcher)` | Event dispatcher |
| `WithScheduler(*scheduler.Scheduler)` | Cron scheduler |
| `WithTemplate(template.Renderer)` | Template renderer |
| `WithPkgBridge(*pkgbridge.Manager)` | Go-to-Lua module bridge |

### Lifecycle

| Method | Description |
|---|---|
| `Init() error` | Creates defaults and initializes services. Called automatically by `Start`. |
| `Start(*ServeOptions) error` | Initializes, starts the HTTP server, and blocks until shutdown. |
| `ServeOptions{Addr, Profile, BenchMode, LogRequests}` | Server startup options. |

### Go routes

```go
import turbinehttp "github.com/memran/turbine/turbine/http"

app.Get("/api/health", func(c *turbinehttp.Context) error {
    c.JSON(200, map[string]any{"status": "ok"})
    return nil
})

app.Post("/api/items", func(c *turbinehttp.Context) error {
    var body struct {
        Name string `json:"name"`
    }
    if err := c.BindJSON(&body); err != nil {
        c.JSON(422, map[string]string{"error": "invalid JSON"})
        return nil
    }
    c.JSON(201, body)
    return nil
})

app.Static("/assets", "public")
```

Go routes are matched before Lua routes. When a Go handler returns an error, the router writes a `500` JSON response.

## Lua globals

These globals are injected into every Lua state:

| Global | Purpose |
|---|---|
| `Route` | Register routes and groups. |
| `Request` / `Response` | Current request and response builder. |
| `Json` | `encode` / `decode`. |
| `Log` | Structured logging. |
| `Config` | Read-only configuration. |
| `View` | Render templates. |
| `Session` / `Auth` | Sessions, login, roles. |
| `Queue` / `Event` | Background jobs and events. |
| `Cache` / `Mail` / `Ai` | Cache, email, and AI gateways. |
| `Http` | Outbound HTTP client. |
| `Crypto` | Cryptographically secure random hex. |
| `Console` / `Command` | CLI output and custom commands. |
| `db` | Database module, available with `require("db")`. |

## Related pages

- [Configuration](config.md)
- [HTTP and routing](http.md)
- [Lua runtime](lua-runtime.md)
- [App lifecycle](../developer-guide/app-lifecycle.md)
