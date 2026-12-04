# Architecture

Turbine follows a modular monolith pattern with a strict Go/Lua boundary and a central `App` orchestration.

## Package Map

```
cmd/turbine/main.go          Entry point, CLI registration
turbine/
  app.go                      Core App struct, service wiring, lifecycle
  config.go / config_loader   YAML config, env override, defaults
  errors.go                   Sentinels
  http/                       HTTP server (chi), router, context, middleware
  lua/                        Lua engine, state pool, globals, modules, watcher
    engine.go                 LuaEngine: state pool, script cache, hot reload
    globals.go                Route, Request, Response, Json, View, Log, Config
    route_module.go           Route registrar + resolver
    db_module.go              DB Lua module (ORM-like)
    watcher.go                fsnotify hot reload watcher
  database/                   SQL wrapper, fluent query builder
  cache/                      Memory cache with TTL
  queue/                      In-memory job queue, retry
  scheduler/                  Cron scheduler (robfig/cron)
  auth/                       JWT auth, sessions, claims
  events/                     Pub/sub dispatcher
  template/                   Go html/template + Pongo2
  ai/                         OpenAI/Anthropic/Ollama API client
  logging/                    slog-based logger
  pkgbridge/                  External Go package Lua module loader
  cli/                        CLI commands (serve, make, migrate)
```

## Go/Lua Boundary

| Layer | Responsibility |
|---|---|
| **Go (engine)** | HTTP server, router, database connections, Lua runtime, queue processing, cron scheduler, file watcher, auth/JWT, caching |
| **Lua (business)** | Route definitions, controllers, models, middleware, views, validation, job handlers, event listeners, CLI commands |

Data flows from HTTP → Go handler → Lua engine → Lua script → response back through Go.

## Key Design Decisions

- **Module constructor pattern**: Each Lua module is a `lua.LGFunction` that captures Go dependencies via closure and returns a Lua table.
- **Global injection**: Statics (Route, Json, Log, Config, View) are set once at state creation. Per-request (Request, Response) are set fresh per request.
- **State pool**: Fixed-size pool of `lua.LState` instances. Each `release()` closes the old state and creates a new clean one.
- **Script cache**: Compiled `*lua.FunctionProto` cached by file path in `sync.Map`. Hot reload invalidates cache entry.
