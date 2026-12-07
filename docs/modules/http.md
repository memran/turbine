# HTTP and Routing

Turbine uses `go-chi/chi/v5` as the HTTP router. Go routes and Lua routes share the same server; Go routes are checked first, then the swappable Lua mux, then static files.

## Route API

Routes are normally declared in `scripts/routes.lua`:

```lua
Route.get("/", "HomeController.index")
Route.post("/api/tasks", "TaskController.store")
Route.put("/api/tasks/{id}", "TaskController.update")
Route.patch("/api/tasks/{id}", "TaskController.update")
Route.delete("/api/tasks/{id}", "TaskController.destroy")
```

| Method | Signature | Description |
|---|---|---|
| `Route.get` | `(pattern, target, ...middleware)` | GET route. |
| `Route.post` | `(pattern, target, ...middleware)` | POST route. |
| `Route.put` | `(pattern, target, ...middleware)` | PUT route. |
| `Route.patch` | `(pattern, target, ...middleware)` | PATCH route. |
| `Route.delete` | `(pattern, target, ...middleware)` | DELETE route. |
| `Route.resource` | `(base, controller, ...middleware)` | Eight RESTful routes. |
| `Route.group` | `(...middleware, fn)` | Registers routes with shared middleware. |

`target` can be a controller action such as `"TaskController.show"` or an inline function:

```lua
Route.get("/health", function()
    return Response:json({ status = "ok", time = os.time() })
end)
```

`:id` and `{id}` are both accepted. `:id` is normalized to `{id}` before the router is built.

Inline route functions are compiled from their prototype and cached. They **cannot capture locals from `routes.lua`**. Require modules inside the function, or use a controller file:

```lua
Route.get("/tasks", function()
    local db = require("db")
    return Response:json({ tasks = db.Task.all() })
end)
```

### Resource routes

```lua
Route.resource("/posts", "PostController")
```

| Method | Path | Action |
|---|---|---|
| GET | `/posts` | `index` |
| GET | `/posts/new` | `new` |
| GET | `/posts/{id}` | `show` |
| GET | `/posts/{id}/edit` | `edit` |
| POST | `/posts` | `store` |
| PUT | `/posts/{id}` | `update` |
| PATCH | `/posts/{id}` | `update` |
| DELETE | `/posts/{id}` | `destroy` |

### Route groups

```lua
Route.group("RequireAuth", "Csrf", function(r)
    r.get("/admin", "AdminController.dashboard")
    r.get("/admin/users", "UsersController.index")
    r.post("/admin/users", "UsersController.store")
end)
```

Group middleware is applied before per-route middleware.

## Middleware

Lua middleware lives in `middleware/` and returns a table with `handle()`:

```lua
local RequireAuth = {}

function RequireAuth.handle()
    if not Auth.check() then
        return Response:status(401):json({ error = "Authentication required" })
    end
end

return RequireAuth
```

- Return `nil` to continue to the controller.
- Return a `Response` to short-circuit.
- Missing files, compile errors, and runtime errors fail closed.

Register middleware as the last argument(s) of a route, or by using `Route.group`.

## Request

`Request` is bound per request.

| Member | Type | Description |
|---|---|---|
| `Request.method` | string | HTTP method. |
| `Request.path` | string | URL path. |
| `Request.body` | string | Raw request body. |
| `Request.ip` | string | Remote address without the port. |
| `Request.headers` | proxy | Case-insensitive header lookup: `Request.headers["authorization"]`. |
| `Request.query_string` | string | Raw query string. |
| `Request.params` | proxy | Route parameters: `Request.params["id"]`. |
| `Request:input(key, default)` | any | Params → query → form → JSON body. |
| `Request:param(key, default)` | string | Route parameter only. |
| `Request:query(key)` | string | Query string only. |
| `Request:number(key, default)` | number | Numeric params/query/JSON value. |
| `Request:json(key, default)` | any | Parsed JSON body or one field. |
| `Request:all(key, default)` | any | Params → JSON body → query; without a key, merges JSON, query, and params. |

`Request:input` returns strings for form/query/param values and preserves JSON booleans and numbers when the value comes from the JSON body.

```lua
local id = tonumber(Request:param("id"))
local page = tonumber(Request:query("page")) or 1
local title = Request:input("title")
local done = Request:json("done")
local body = Request:json() -- entire JSON object
```

## Response

`Response` is a fluent table. Use `:` calls.

| Method | Description |
|---|---|
| `Response:json(data)` | JSON with `application/json`. |
| `Response:html(text)` | HTML with `text/html`. |
| `Response:text(text)` | Plain text. |
| `Response:status(code)` | Set status and return self for chaining. |
| `Response:redirect(url, code)` | Redirect; default `302`. |
| `Response:no_content()` | `204` with no body. |
| `Response:set_cookie(name, value, opts)` | Set a cookie (`max_age`, `path`, `domain`, `http_only`, `secure`, `same_site`). |

```lua
return Response:status(201):json(task)
return Response:status(422):json({ error = "title is required" })
return Response:redirect("/login")
return Response:set_cookie("theme", "dark", { max_age = 3600, path = "/" }):json({ ok = true })
```

## Outbound HTTP

The `Http` global is a bounded client. It supports timeouts, retries, headers, bearer tokens, basic auth, query parameters, JSON bodies, and a response-size cap.

```lua
local res = Http.get("https://api.example.com/users", {
    headers = { Accept = "application/json" },
    timeout = 10,
    retry = 2,
    retry_delay = 1,
    query = { page = 2 },
    max_response_bytes = 2 * 1024 * 1024,
})

if res.is_ok then
    local data = res:json()
    Log.info("users fetched", { count = #data })
end
```

| Method | Body support |
|---|---|
| `Http.get(url, opts)` | no |
| `Http.post(url, opts)` | `json` or `body` |
| `Http.put(url, opts)` | `json` or `body` |
| `Http.patch(url, opts)` | `json` or `body` |
| `Http.delete(url, opts)` | no |
| `Http.head(url, opts)` | no |

Response fields: `status`, `body`, `headers`, `is_ok`, `is_error`, `is_client_error`, `is_server_error`, and `res:json()`.

Options: `headers`, `token`, `auth = {username, password}`, `timeout`, `max_response_bytes`, `query`, `retry`, `retry_delay`, `content_type`, `base_url`, `json`, `body`.

Defaults are `lua.http_timeout: 30` seconds and `lua.http_max_response_bytes: 10 MB`.

## Static files

The application automatically mounts `public/` at `/` when that directory exists. Lua routes still take precedence over static files. You can add another mount from Go:

```go
app.Static("/assets", "public/assets")
```

## Go API

```go
server := turbinehttp.NewServer(":8080", logger)
server.Use(turbinehttp.Recovery(logger))
server.Use(turbinehttp.Logger(logger, true))
server.Use(turbinehttp.CORS(corsCfg))

server.Get("/health", func(w http.ResponseWriter, r *http.Request) {
    w.Write([]byte("ok"))
})

server.LuaRoute("GET", "/users/{id}", "controllers/UserController.lua::show")
server.Static("/assets", "./public")
server.ListenAndServe()
```

`app.Get/Post/Put/Patch/Delete` accept `func(*turbinehttp.Context) error` and are the easiest way to add Go routes alongside Lua routes.

## Related pages

- [Lua runtime](lua-runtime.md)
- [Views](views.md)
- [HTTP server deep dive](../developer-guide/http-server.md)
