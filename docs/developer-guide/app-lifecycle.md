# App Lifecycle

The `App` struct in `turbine/app.go` is the central orchestrator. It follows a builder + lifecycle pattern.

## Creation

```go
app := turbine.New(cfg)
app.WithDatabase(db)
app.WithLua(luaEng)
app.Init()
app.Start(&turbine.ServeOptions{Addr: ":8080"})
```

## Lifecycle Phases

### 1. Construction (`New`)
- Creates logger from config
- Initializes App with config and logger

### 2. Wiring (`WithXxx` methods)
- `WithDatabase(db *database.Engine)` — inject DB engine
- `WithLua(l *lua.Engine)` — inject Lua engine
- `WithCache(c cache.Cache)` — inject cache
- `WithQueue(q queue.Queue)` — inject queue
- `WithAuth(am *auth.Manager)` — inject auth manager
- `WithEvents(d *events.Dispatcher)` — inject event dispatcher
- `WithScheduler(s *scheduler.Scheduler)` — inject cron scheduler
- `WithTemplate(t template.Renderer)` — inject template renderer
- `WithPkgBridge(m *pkgbridge.Manager)` — inject package bridge

### 3. Init (`Init()`)
- Creates default services if not provided
- Parses config into concrete types
- Creates HTTP server (Go `chi` router)
- Creates Lua engine with global deps (logger, config, view dir)
- Creates cache, template engine

### 4. Start (`Start()`)
- Calls `Init()` if not already called
- Connects database (soft-failure: logs warning, sets db=nil)
- Initializes Lua engine (preloads scripts, starts watcher)
- Registers Lua modules: `route`, `db`
- Sets route registrar on Lua engine, recycles state pool
- Registers Go middleware (recovery, logging, CORS)
- Sets Lua engine on HTTP server
- Auto-registers Lua routes from `scripts/routes/`
- Loads `scripts/routes.lua` via Lua engine
- Starts HTTP server
- Waits for SIGINT/SIGTERM
- Graceful shutdown (10s timeout)

## Service Resolution

Services are resolved in order: explicit `WithXxx` → config-based creation in `Init()` → nil (skipped).

## Error Handling

- Database connection failure is a soft warning, server continues
- Lua init failure returns error, server stops
- Preload script errors return immediately
- Route loading errors are logged but don't stop the server
