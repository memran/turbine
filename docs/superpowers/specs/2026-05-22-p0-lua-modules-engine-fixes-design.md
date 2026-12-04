# P0: Lua Modules, State Pool Fix, Template Cache, Migration Execution

**Date:** 2026-05-22  
**Status:** Approved  
**Scope:** All P0 items from Turbine architecture audit

---

## 1. Missing Lua Modules (9 modules)

### Pattern

All modules follow the existing constructor pattern used by `route` and `db` modules:
- A Go file in `turbine/lua/` exports a `New<Name>Module(...)` function returning `lua.LGFunction`
- Dependencies are captured via closure
- Registered in `app.go` `Start()` via `e.RegisterModule(name, moduleConstructor)`

### Module Specifications

#### 1.1 `cache` module (`cache_module.go`)
- **Constructor:** `NewCacheModule(c cache.Cache)` — captures any `Cache` impl
- **Lua API:**
  - `cache.get(key)` → `value` or `nil`
  - `cache.set(key, value, ttl_seconds)` — value auto-converted between Lua/Go
  - `cache.delete(key)`
  - `cache.has(key)` → `bool`
  - `cache.clear()`
  - `cache.remember(key, ttl_seconds, callback_fn)` — calls callback to generate value on miss

#### 1.2 `config` module (`config_module.go`)
- **Constructor:** `NewConfigModule(cfg *turbine.Config)` — captures full config
- **Lua API:** Returns a read-only nested table mirroring the config struct:
  - `config.app.name`, `config.app.port`, `config.app.env`
  - `config.database.driver`, `config.database.dsn`
  - `config.lua.enabled`, `config.queue.driver`
  - etc.

#### 1.3 `json` module (`json_module.go`)
- **Constructor:** `NewJSONModule()` — no dependencies
- **Lua API:**
  - `json.encode(table)` → `string` (JSON)
  - `json.decode(string)` → `table` (Lua table from JSON)

#### 1.4 `log` module (`log_module.go`)
- **Constructor:** `NewLogModule(logger *slog.Logger)`
- **Lua API:**
  - `log.debug(msg)`, `log.info(msg)`, `log.warn(msg)`, `log.error(msg)`
  - Each accepts optional second arg: `{ key = "value" }` → structured logging fields

#### 1.5 `auth` module (`auth_module.go`)
- **Constructor:** `NewAuthModule(mgr *auth.Manager)` — captures auth manager
- **Lua API:**
  - `auth.attempt(email, password)` → `token` or `nil, error`
  - `auth.validate(token)` → `claims_table` or `nil, error`
  - `auth.user(token)` → `{ user_id, email, roles }` (convenience wrapper)
  - `auth.revoke(token)`
  - Does NOT handle password hashing — that's a future module

#### 1.6 `event` module (`event_module.go`)
- **Constructor:** `NewEventModule(dispatcher *events.Dispatcher)`
- **Lua API:**
  - `event.dispatch(name, payload_table)` — fires event to registered listeners
  - `event.listen(name, callback_fn)` — registers a Lua callback as listener
  - Lua listeners are stored separately from Go `Listener` functions in the event module's own callback map, since Lua function references are state-dependent
  - `event.dispatch()` fires both Go listeners (via `Dispatcher.Dispatch`) and Lua callbacks (acquiring a state to execute each one)

#### 1.7 `queue` module (`queue_module.go`)
- **Constructor:** `NewQueueModule(q queue.Queue)` — captures any `Queue` impl
- **Lua API:**
  - `queue.push(queue_name, job_type, payload_table)` → dispatches job
  - `queue.len(queue_name)` → `number`

#### 1.8 `scheduler` module (`scheduler_module.go`)
- **Constructor:** `NewSchedulerModule(s *scheduler.Scheduler, luaEngine *Engine)`
- **Lua API:**
  - `scheduler.cron(schedule_expr, script_path_or_fn)` — runs Lua script/fn on cron
  - Internally creates a Go Job whose `Task` calls the Lua engine

#### 1.9 `http` module (`http_module.go`)
- **Constructor:** `NewHTTPModule()` — uses go-consolekit `console.Http()`
- **Lua API:**
  - `http.get(url, headers_table)` → `{ status, body, headers }`
  - `http.post(url, body_string, headers_table)` → `{ status, body, headers }`
  - `http.put(url, body_string, headers_table)` → `{ status, body, headers }`
  - `http.delete(url, headers_table)` → `{ status, body, headers }`

### Registration

In `app.go` `Start()`, after the existing `db` and `route` module registrations:

```go
if a.cache != nil {
    a.lua.RegisterModule("cache", lua.NewCacheModule(a.cache))
}
if a.auth != nil {
    a.lua.RegisterModule("auth", lua.NewAuthModule(a.auth))
}
if a.events != nil {
    a.lua.RegisterModule("event", lua.NewEventModule(a.events))
}
if a.queue != nil {
    a.lua.RegisterModule("queue", lua.NewQueueModule(a.queue))
}
if a.scheduler != nil {
    a.lua.RegisterModule("scheduler", lua.NewSchedulerModule(a.scheduler, a.lua))
}
// Always-available modules (no infrastructure dependency):
a.lua.RegisterModule("config", lua.NewConfigModule(a.config))
a.lua.RegisterModule("json", lua.NewJSONModule())
a.lua.RegisterModule("log", lua.NewLogModule(a.logger))
a.lua.RegisterModule("http", lua.NewHTTPModule())
```

---

## 2. State Pool Fix (`engine.go`)

### Problem
`release()` pushes state back into the channel without clearing globals. Scripts loaded via `DoFile` in `ExecuteRouteTarget` leave globals in the state. When re-acquired, those globals persist into the next request.

### Fix
Replace the current no-op `release()` with close-and-recreate:

```go
func (e *Engine) release(ls *lua.LState) {
    ls.Close()
    e.states <- e.newState()
}
```

This guarantees every `acquire()` returns a sterile state with only registered modules. The pool capacity controls concurrency, not state reuse.

### Trade-off
One `lua.NewState()` allocation per release. At typical request rates and pool size 4, this is negligible compared to HTTP/DB overhead. `NewState` is lightweight (allocates the LState struct, initializes Go/Lua function tables).

---

## 3. Template Compilation Cache

### Go Templates (`engine.go`)
**Problem:** `renderFile()` calls `ParseFiles()` from disk on every uncached template render.  
**Fix:** When a template is not found in the preloaded map during `Render()`, load it into the map synchronously (with write lock), then render. Subsequent requests hit the cache.

```go
func (e *Engine) Render(w io.Writer, name string, data any) error {
    e.mu.RLock()
    tmpl, ok := e.templates[name]
    e.mu.RUnlock()
    if ok {
        return tmpl.ExecuteTemplate(w, name, data)
    }
    
    e.mu.Lock()
    tmpl, ok = e.templates[name]
    if !ok {
        tmpl, err := template.New(name).Funcs(e.funcMap).ParseFiles(filepath.Join(e.dir, name))
        if err != nil { e.mu.Unlock(); return err }
        e.templates[name] = tmpl
    }
    e.mu.Unlock()
    return tmpl.ExecuteTemplate(w, name, data)
}
```

### Pongo2 (`pongo2.go`)
**Problem:** `Render()` calls `pongo2.FromFile()` which parses from disk every request.  
**Fix:** Add a `cache map[string]*pongo2.Template` with read-heavy RWMutex. Parse on miss, serve from cache on hit.

---

## 4. Migration Execution (`migrate.go`)

### Problem
The `migrate` command only logs SQL — never executes it. `rollback` is a stub.

### Fix
1. Add a `RegisterMigrateCommands(app *console.App, db *database.Engine)` signature — requires DB reference
2. On first `migrate`, create a `migrations` tracking table if not exists
3. Before running each migration, check tracking table for already-executed migrations (by filename)
4. Execute each unapplied migration's `-- Up` section SQL via `db.Exec()`
5. Record successful migration in tracking table
6. `migrate:rollback` reads tracking table records, executes `-- Down` section of most recent migrations
7. `migrate:status` reads tracking table and filesystem to show applied/pending state
8. The timestamp prefix in generated filenames (`00000000000000_`) is replaced with actual time-based prefix in the `make:migration` command

### CLI Wiring
Update `cmd/turbine/main.go` and `turbine/cli/serve.go` `RegisterServe` to pass `*database.Engine` to `RegisterMigrateCommands`. When no DB is available, migrate commands show a warning.

---

## 5. Files Changed

| File | Change |
|---|---|
| `turbine/lua/cache_module.go` | New — cache Lua module |
| `turbine/lua/config_module.go` | New — config Lua module |
| `turbine/lua/json_module.go` | New — JSON Lua module |
| `turbine/lua/log_module.go` | New — log Lua module |
| `turbine/lua/auth_module.go` | New — auth Lua module |
| `turbine/lua/event_module.go` | New — event Lua module |
| `turbine/lua/queue_module.go` | New — queue Lua module |
| `turbine/lua/scheduler_module.go` | New — scheduler Lua module |
| `turbine/lua/http_module.go` | New — HTTP client Lua module |
| `turbine/lua/engine.go` | Modify `release()` for state pool fix |
| `turbine/app.go` | Register all 9 new modules in `Start()` |
| `turbine/cli/migrate.go` | Migration execution + tracking table |
| `turbine/cli/serve.go` | Pass DB to `RegisterMigrateCommands` |
| `cmd/turbine/main.go` | Wire DB into migrate command registration |
| `turbine/template/engine.go` | Add lazy-load cache for Go templates |
| `turbine/template/pongo2.go` | Add parse cache for Pongo2 templates |
