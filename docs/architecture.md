# Architecture

Turbine is a modular monolith: one Go binary runs the HTTP engine and the Lua runtime, and Lua owns the business logic that changes most often.

## The Go/Lua boundary

| Layer | Responsibility |
|---|---|
| **Go engine** | HTTP server, chi router, middleware, database pool, migrations, cache, queue workers, scheduler, sessions/JWT, metrics, template rendering |
| **Lua business layer** | Routes, controllers, models, middleware, jobs, listeners, commands, views, validation, response shaping |

The boundary is deliberately narrow. Go provides stable primitives and lifecycle management; Lua provides fast iteration without recompiling the binary.

```text
┌────────────────────────────── Go process ──────────────────────────────┐
│                                                                       │
│  HTTP request                                                         │
│      │                                                                │
│      ▼                                                                │
│  chi router ──► global middleware ──► Lua mux ──► Lua route handler   │
│                                                       │               │
│                                                       ▼               │
│                                         pooled *lua.LState            │
│                                         script cache (compiled proto)│
│                                                       │               │
│                              ┌────────────────────────┼──────────┐    │
│                              ▼            ▼           ▼          ▼    │
│                           Postgres     SQLite      Redis       NATS   │
│                                                                       │
│  Response ◄── LuaResponse ◄── controller ◄── db / cache / queue APIs  │
│                                                                       │
└───────────────────────────────────────────────────────────────────────┘
```

## Request lifecycle

1. The Go HTTP server accepts the connection and applies global middleware (request ID, trusted proxy resolution, recovery, logging, CORS, body limits).
2. The root chi router checks Go routes first. If none match, the dynamic dispatcher tries the current Lua mux.
3. The Lua route handler reads the request body, headers, query string, and chi URL parameters into a `RouteContext`.
4. A clean `*lua.LState` is acquired from the state pool.
5. Per-request globals (`Request`, `Response`) and the session are bound to that state.
6. The controller file is loaded from the script cache. Compiled bytecode is reused; the file is only read and parsed on a cache miss.
7. The target function runs. It can call `db`, `Cache`, `Queue`, `Event`, `Http`, `Auth`, `Session`, `Ai`, `Mail`, and `View` globals.
8. The response globals are converted into a `LuaResponse` with status, headers, cookies, and body.
9. The HTTP server writes the response. The Lua state is closed and replaced with a fresh one before returning to the pool.

The state reset is important: no request can observe another request's Lua globals, module state, or session.

## Application lifecycle

The Go entry point builds an `App`, wires optional services, and starts it:

```go
cfg := turbine.DefaultConfig()
cfg.App.Name = "myapp"
cfg.App.Env = "production"
cfg.App.Port = 8080

app := turbine.New(cfg)
app.WithDatabase(db)
app.WithCache(cache.NewMemory("myapp:"))
app.WithEvents(events.New(logger))
app.Init()

if err := app.Start(&turbine.ServeOptions{Addr: ":8080"}); err != nil {
    log.Fatal(err)
}
```

| Phase | What happens |
|---|---|
| `New` | Creates the logger and stores the config. |
| `WithXxx` | Injects explicit services: database, Lua engine, cache, queue, auth, events, scheduler, template renderer, pkgbridge. |
| `Init` | Fills in defaults, creates the HTTP server, database engine, Lua engine, cache, template renderer, metrics registry, and migrations service. |
| `Start` | Connects the database, initializes Lua preloads and route loading, mounts middleware, starts the HTTP server, and waits for `SIGINT`/`SIGTERM`. |
| Shutdown | Stops accepting requests, drains with a configurable timeout (10s default), stops the queue worker, and logs the shutdown. |

See [App lifecycle](developer-guide/app-lifecycle.md) for the complete boot sequence.

## Concurrency model

- **Lua state pool** — each in-flight Lua request holds one state. The pool size defaults to automatic sizing; `lua.pool_size` can pin it.
- **Compiled script cache** — route targets are compiled once and cached. A cache hit only creates a function from cached bytecode.
- **Database pool** — `database/sql` pool with configurable `max_open`, `max_idle`, and connection lifetime.
- **Queue worker** — `turbine queue work` polls the configured storage and dispatches jobs into fresh Lua states.
- **Scheduler** — in-process cron jobs or database-backed tasks that enqueue jobs for the worker.
- **Timeouts** — Lua execution, outbound HTTP, and database queries have independent timeouts so a stalled dependency cannot pin a state forever.

The default `lua.timeout`, `lua.http_timeout`, and `database.query_timeout` are all 30 seconds.

## Package map

```text
cmd/turbine/main.go       CLI entry point and command registration
turbine/
  app.go                  App wiring and lifecycle
  config.go               Typed configuration and defaults
  http/                   chi server, router, context, middleware, metrics
  lua/                    runtime, state pool, globals, route/db/cache/queue modules
  database/               SQL engine, query builder, statement cache
  migration/              Lua migration DSL, planner, history, seeders
  auth/                   JWT claims, sessions, session stores
  cache/                  memory and Redis cache implementations
  queue/                  memory, database, and NATS storage and workers
  scheduler/              in-process cron and database-backed tasks
  events/                 synchronous dispatcher with panic recovery
  template/               Go html/template and Pongo2 renderers
  email/                  SMTP client
  ai/                     OpenAI-compatible AI gateway
  metrics/                Prometheus/JSON/HTML metrics
  pkgbridge/              in-process Go modules exposed to Lua
  cli/                    serve, migrate, seed, make, queue, scheduler commands
```

## Design decisions

- **Module constructors** — every Lua module is a `lua.LGFunction` that captures Go dependencies in a closure and returns a Lua table.
- **Static vs per-request globals** — `Route`, `Json`, `Log`, `Config`, `View`, `Cache`, `Queue`, `Event`, `Auth`, `Session`, `Ai`, and `Mail` are set when a state is created. `Request` and `Response` are rebound for every request.
- **Script cache** — files are compiled to `*lua.FunctionProto` and cached by target path. Hot reload invalidates the entry and recycles the pool.
- **Explicit services** — `WithDatabase`, `WithCache`, and the other `WithXxx` methods replace the config-derived defaults, which makes the framework testable and embeddable.
- **Fail closed** — Lua middleware errors, missing middleware files, and invalid route targets return an error instead of silently allowing the request through.

## Security defaults

- JWT secret falls back to `change-me-in-production`; production logs a warning and should always set `JWT_SECRET`.
- CORS credentials are off by default, so wildcard origins are allowed only without credentials.
- Request bodies are capped at 10 MB, and outbound Lua HTTP responses at 10 MB.
- `Model.all()` is capped at 1000 rows by default (`lua.max_results`).
- `database.disable_raw_sql: true` rejects `db.raw()` and `db.sql.raw()`.
- Metrics require a bearer token in production unless `metrics.allow_unauthenticated: true` is explicitly set.
- `http.trust_proxy` is off, so `X-Forwarded-For` is ignored until a trusted proxy is configured.

## Extending the engine

- Register Go routes on `app.Get/Post/Put/Patch/Delete` or `app.Router()`.
- Use `pkgbridge` to expose an in-process Go package to Lua as `require("module")`.
- Inject a custom `cache.Cache`, `queue.Queue`, `events.Dispatcher`, `scheduler.Scheduler`, `auth.Manager`, or `template.Renderer` with the matching `WithXxx` method.
- Build a custom `turbine/lua` module constructor when the integration needs more than pkgbridge.

## Read next

- [App lifecycle](developer-guide/app-lifecycle.md)
- [HTTP server and router](developer-guide/http-server.md)
- [Lua engine](developer-guide/lua-engine.md)
- [Database engine](developer-guide/database.md)
- [Modules](modules/index.md)
