# Turbine Framework Documentation

Turbine is a Go-native high-performance backend framework with Lua scripting for business logic. Go handles the engine (HTTP server, router, database, queue, scheduler), Lua handles business logic (controllers, models, middleware, views, jobs, commands).

---

## Developer Guide (Golang)

For developers extending the framework, adding Go services, or working on the engine.

| Section | Description |
|---|---|
| [Architecture](developer-guide/architecture.md) | Framework design, packages, and Go/Lua boundary |
| [App Lifecycle](developer-guide/app-lifecycle.md) | App initialization, service wiring, Start/Stop |
| [HTTP Server & Router](developer-guide/http-server.md) | Chi router, Go/Lua routes, static files |
| [Database Engine](developer-guide/database.md) | Query builder, connections, migrations |
| [Lua Engine](developer-guide/lua-engine.md) | State pool, script cache, modules, hot reload |
| [CLI Commands](developer-guide/cli.md) | Command registration, make commands, init |
| [Configuration](developer-guide/configuration.md) | turbine.yml, env overrides, defaults |
| [Middleware](developer-guide/middleware.md) | Go middleware, CORS, rate limiting, recovery |
| [Templates](developer-guide/templates.md) | Go html/template and Pongo2 engines |
| [Cache](developer-guide/cache.md) | Memory cache, TTL, noop implementation |
| [Queue](developer-guide/queue.md) | Job dispatch, handlers, retry |
| [Scheduler](developer-guide/scheduler.md) | Cron jobs, Go task registration |
| [Auth](developer-guide/auth.md) | JWT tokens, sessions, claims |
| [Events](developer-guide/events.md) | Dispatcher, listeners, panic recovery |
| [AI Gateway](developer-guide/ai-gateway.md) | OpenAI/Anthropic/Ollama API client |

---

## User Guide (Lua Scripting)

For developers writing application business logic in Lua.

| Section | Description |
|---|---|
| [Getting Started](user-guide/getting-started.md) | Install, create project, serve |
| [Project Structure](user-guide/project-structure.md) | Directory layout and conventions |
| [Routing](user-guide/routing.md) | `Route` global, methods, resources, groups |
| [Controllers](user-guide/controllers.md) | Writing controllers, actions, return values |
| [Request](user-guide/request.md) | `Request` global: params, query, headers, body, input |
| [Response](user-guide/response.md) | `Response` global: json, html, text, redirect, status codes |
| [Models & Database](user-guide/models.md) | `db` module, CRUD, table conventions |
| [Globals Reference](user-guide/globals.md) | Route, Request, Response, Json, Log, Config, View |
| [JSON](user-guide/json.md) | `Json.encode()`, `Json.decode()` |
| [Logging](user-guide/logging.md) | `Log.info()`, `.debug()`, `.warn()`, `.error()` |
| [Configuration](user-guide/configuration.md) | `Config` global, accessing app/database settings |
| [Views](user-guide/views.md) | `View.render()`, templates, layouts |
| [Middleware](user-guide/middleware.md) | Writing Lua middleware, auth checks |
| [Jobs & Queue](user-guide/jobs.md) | Job dispatching, handlers, retry |
| [Commands](user-guide/commands.md) | CLI command scripts |
| [Events & Listeners](user-guide/events.md) | Event dispatch, listener registration |
