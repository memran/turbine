# Lua Runtime

The Lua engine manages a pool of `gopher-lua` states, compiles scripts once, injects framework globals, and reloads changed scripts in development.

## How a request uses Lua

```text
acquire state → bind Request/Response/session → load compiled controller
      → call action → read response → reset and return state to pool
```

Each state is closed and replaced before it returns to the pool. Module-level locals cannot leak between requests.

## Configuration

```yaml
lua:
  path: scripts            # route and preload scripts
  pool_size: 0             # 0 = automatic
  timeout: 30              # execution timeout in seconds
  max_results: 1000        # Model.all() cap; 0 disables
  http_timeout: 30
  http_max_response_bytes: 10485760
```

## Script resolution

A route target such as `UserController.show` is split into a file and a function. The resolver checks:

1. `<lua.path>/UserController.lua`
2. `<lua.path>/routes/UserController.lua`
3. `controllers/UserController.lua`

Middleware names resolve to:

1. `<lua.path>/<Name>.lua`
2. `<lua.path>/middleware/<Name>.lua`
3. `middleware/<Name>.lua`

If the target has no function part, `handle` is used.

## Preload scripts

Every `*.lua` file in `<lua.path>/preload/` runs in each new state before requests are served. Use preloads for shared helpers and module aliases:

```lua
-- scripts/preload/db.lua
_G.db = require("db")
```

```lua
-- scripts/preload/helpers.lua
function requireUser()
    if not Auth.check() then
        return nil
    end
    return Auth.user()
end
```

Preload scripts run during engine initialization. A preload error stops startup.

## Globals

| Global | API |
|---|---|
| `Route` | `get`, `post`, `put`, `patch`, `delete`, `resource`, `group` |
| `Request` | Request data and `input`, `param`, `query`, `number`, `json`, `all` |
| `Response` | `json`, `html`, `text`, `status`, `redirect`, `no_content`, `set_cookie` |
| `Json` | `encode`, `decode` |
| `Log` | `debug`, `info`, `warn`, `error` |
| `Config` | Read-only configuration tables |
| `View` | `render` |
| `Session` | `get`, `set`, `remove`/`forget`, `clear`, `token`, `exists`, `user` |
| `Auth` | `check`, `user`, `id`, `login`, `attempt`, `register`, `logout`, `hasRole`, `hashPassword` |
| `Queue` | `push`, `later` |
| `Event` | `fire`, `listen` |
| `Cache` | `get`, `set`, `has`, `delete`, `clear`, `remember`, `remember_forever`, `pull`, `add` |
| `Mail` | `send`, fluent `to/subject/body/send` |
| `Ai` | `prompt`, `chat` |
| `Http` | `get`, `post`, `put`, `patch`, `delete`, `head` |
| `Crypto` | `random_hex(n)` |
| `Console` | CLI output and prompts |
| `Command` | `define`, `list`, `run` |
| `db` | `require("db")`; model tables and query builder |

## Script cache and hot reload

Compiled scripts are cached by target path. Inline route functions are cached as prototypes too, so they cannot capture locals from `routes.lua`; require modules inside the function or move the handler into a controller.

Hot reload is enabled when `app.env` is `development`:

```yaml
app:
  env: development
```

The watcher monitors `lua.path` for `.lua` changes. On change it invalidates the cached script and recycles the state pool. Notes:

- Only `lua.path` is watched. Files under `controllers/`, `middleware/`, or `views/` need a restart unless they are inside the watched path.
- Pongo2 caches parsed templates; restart to pick up template edits.
- Route additions and removals in `routes.lua` are picked up because Lua routes live in a swappable mux.

## Go API

```go
eng := lua.New("scripts", "scripts/preload", 8,
    lua.WithLogger(logger),
    lua.WithExecutionTimeout(30*time.Second),
    lua.WithGlobalDeps(lua.GlobalDeps{
        Logger:         logger,
        ConfigData:     cfg.Map(),
        ViewDir:        "views",
        DB:             db,
        Cache:          appCache,
        Auth:           authManager,
        QueueProvider:  queueProvider,
        EventDispatcher: dispatcher,
        HTTPTimeout:    30 * time.Second,
        HTTPMaxResponseBytes: 10 << 20,
    }),
)
defer eng.Close()

if err := eng.Init(); err != nil {
    log.Fatal(err)
}

// Execute a string or file.
val, err := eng.Execute(`return 1 + 2`)
val, err = eng.ExecuteFile("scripts/hello.lua")

// Register a custom module.
eng.RegisterModule("qrcode", NewQRCodeModule())

// Call a global function.
result, err := eng.Call("myFunc", "arg", 42)

// Execute a route handler.
resp, err := eng.ExecuteRouteTarget("controllers/UserController.lua", "show", ctx)

// Recycle every pooled state after changing globals.
eng.RecyclePool()
```

Hot reload is started by `App.Start` when `app.env` is `development`; it is not a Lua engine constructor option. To wire it manually:

```go
watcher := lua.NewWatcher(logger)
go watcher.Watch("scripts", ".lua", func(path string) {
    lua.ClearProtoCache(path)
    eng.RecyclePool()
})
defer watcher.Close()
```

`lua.New(scriptDir, preloadDir string, poolSize int, opts ...Option)` uses `0` for automatic pool sizing.

## Operational notes

- Lua execution is bounded by `lua.timeout`. A timeout closes the state.
- Outbound HTTP is bounded by `lua.http_timeout` and `lua.http_max_response_bytes`.
- `lua.max_results` caps `Model.all()` / `Model:all()`; pass an explicit lower limit when reading large tables.
- Keep per-request work out of preload scripts; preloads run once per state.
- Use `Crypto.random_hex` for security-sensitive tokens, not `math.random`.

## Related pages

- [HTTP and routing](http.md)
- [Database](database.md)
- [Lua engine deep dive](../developer-guide/lua-engine.md)
