# HTTP Server & Router

Turbine uses `go-chi/chi/v5` as its HTTP router. The `http.Server` wraps chi with Lua route support, middleware, and template integration.

## Creating a Server

```go
server := http.NewServer(":8080", logger)
server.Use(http.Recovery(logger))
server.Use(http.Logger(logger, true))
server.Use(http.CORS(corsCfg))

// Go handler
server.Get("/health", func(w http.ResponseWriter, r *http.Request) {
    w.Write([]byte("ok"))
})

// Lua route
server.LuaRoute("GET", "/users", "controllers/UserController.lua::show")

// Static files
server.Static("/assets", "./public")

server.ListenAndServe()
```

## Lua Route System

### Registration
Routes are registered through the `RouteRegistrar` interface:

```go
type RouteRegistrar interface {
    AddLuaRoute(method, pattern, target string)
}
```

The `target` format is `ControllerFile.functionName`. The registrar resolves the file across multiple search paths:

1. `scripts/<file>` (legacy)
2. `scripts/routes/<file>`
3. `controllers/<file>`

Middleware has its own resolution path: `scripts/<Name>.lua`, `scripts/middleware/<Name>.lua`, then `middleware/<Name>.lua`.

### Request Flow for Lua Routes

Lua routes live in a dedicated chi mux that can be swapped at runtime. The root chi router handles Go routes and a catch-all dispatcher; the dispatcher tries the Lua mux first, then static files.

```
HTTP Request
    ↓
root chi router (Go routes)
    ↓ no match
Lua mux (current route table)
    ↓ no match
static mounts / 404
    ↓ match
LuaRoute handler:
  1. Read request body
  2. Extract headers, query, chi URL params
  3. Build lua.RequestData
  4. splitTarget(target) → scriptPath + funcName
  5. LuaEngine.ExecuteRouteTarget(scriptPath, funcName, ctx)
     ├─ acquire() clean state from pool
     ├─ setRequestGlobals(state, ctx) → Request + Response globals
     ├─ executeCached(state, scriptPath) → compile or cache-hit
     ├─ Look up global function by name
     ├─ PCall(function)
     └─ readResponseGlobals(state) → LuaResponse
  6. Write LuaResponse (status, headers, body) to http.ResponseWriter
  7. release(state) → close old, create fresh
```

`BeginLuaRouteUpdate` / `CommitLuaRouteUpdate` replace the table atomically; `AbortLuaRouteUpdate` keeps the old table. This is what hot reload uses, so adding or removing routes in `routes.lua` no longer needs a restart. Static mounts are also served from the not-found chain so they never shadow Lua routes.

## Server API

```go
server.Get(pattern, handler)       // GET route
server.Post(pattern, handler)      // POST route
server.Put(pattern, handler)       // PUT route
server.Patch(pattern, handler)     // PATCH route
server.Delete(pattern, handler)    // DELETE route
server.Head(pattern, handler)      // HEAD route
server.Options(pattern, handler)   // OPTIONS route
server.Static(prefix, root)        // File server
server.LuaRoute(method, pattern, target)  // Lua route
server.LuaGet(pattern, scriptPath)        // Shorthand GET
server.LuaPost(pattern, scriptPath)       // Shorthand POST
server.Group(fn)                   // Chi route group
server.SetTemplateEngine(t)        // Set template renderer
server.SetLuaEngine(l)            // Set Lua engine
server.Use(mw...)                  // Add global middleware
```

## Route Listing

```go
routes := server.Router().Routes()
for _, r := range routes {
    fmt.Printf("%s %s → %s (%s)\n", r.Method, r.Pattern, r.Handler, r.Type)
}
```
