# Lua Engine

The Lua engine (`turbine/lua/engine.go`) manages the gopher-lua runtime: state pooling, script compilation cache, hot reload, and global injection.

## Architecture

```
LuaEngine
├── State pool (chan *lua.LState)
│   └── release() closes old state, creates fresh via newState()
├── Script cache (sync.Map)
│   └── path → *lua.FunctionProto (compile once, reuse)
├── Global deps (GlobalDeps)
│   └── Logger, RouteRegistrar, ConfigData, ViewDir
├── Module registry (map[string]lua.LGFunction)
│   └── Registered via RegisterModule(name, fn)
└── Watcher (fsnotify)
    └── Invalidates cache entry + recycles pool on file change
```

## Creating an Engine

```go
eng := lua.New("scripts", "scripts/preload", 4,
    lua.WithLogger(logger),
    lua.WithGlobalDeps(lua.GlobalDeps{
        Logger:         logger,
        RouteRegistrar: registrar,
        ConfigData:     config.Map(),
        ViewDir:        "views",
    }),
)
defer eng.Close()
eng.Init()
```

## State Pool

Fixed pool size (default 4). Each request sequence:

```
acquire()         take from channel
                  ↓
set per-request globals (Request, Response)
                  ↓
execute Lua script (cached compile)
                  ↓
read response
                  ↓
release()         close state, create fresh, push to channel
```

Static globals (Route, Json, Log, Config, View) are set at `newState()` time. Per-request globals (Request, Response) are set in `ExecuteRouteTarget()`.

## Script Compilation Cache

Scripts are compiled once via `parse.Parse` + `lua.Compile` into `*lua.FunctionProto` and cached in a `sync.Map`. On subsequent requests, `ls.NewFunctionFromProto(proto)` creates a function from cached bytecode, avoiding filesystem reads and re-parsing.

Cache invalidation happens when:
1. Hot reload detects file change → `.Delete(path)` on cache
2. State pool is recycled → all future states pick up new bytecode

## Hot Reload

`App.Start` enables hot reload when `app.env` is `development`. It creates an fsnotify watcher, not a Lua engine constructor option. To wire it manually:

```go
watcher := lua.NewWatcher(logger)
go watcher.Watch("scripts", ".lua", func(path string) {
    lua.ClearProtoCache(path)
    eng.RecyclePool()
})
defer watcher.Close()
```

When enabled, the watcher monitors the script directory for `.lua` file changes. On change:
1. Cache entry for the file is deleted
2. `RecyclePool()` is called — all pool states are closed and recreated

## Registering Modules

```go
eng.RegisterModule("db", lua.NewDBModule(myDB))
eng.RegisterModule("qrcode", NewQRCodeModule())
```

Modules follow the `lua.LGFunction` pattern: they receive an `*lua.LState`, configure a Lua table, push it, and return 1.

## Executing Scripts

```go
// Execute a Lua string
val, err := eng.Execute(`return 1 + 2`)

// Execute a Lua file
val, err := eng.ExecuteFile("scripts/hello.lua")

// Execute a route handler (calls handle)
resp, err := eng.ExecuteRoute("scripts/users.lua", &lua.RequestData{
    Request:   r,
    Body:      string(body),
    ChiParams: map[string]string{"id": "42"},
})

// Execute a specific function
resp, err := eng.ExecuteRouteTarget("scripts/users.lua", "index", &lua.RequestData{
    Request:   r,
    Body:      string(body),
    ChiParams: map[string]string{"id": "42"},
})

// Call a global Lua function
result, err := eng.Call("myFunc", "arg1", 42)
```

## RecyclePool

```go
eng.RecyclePool()
```

Forcefully closes all states in the pool and creates fresh ones. Used after hot reload or when global deps change.
