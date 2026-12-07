# Globals Reference

Turbine provides these global tables in every Lua script during request handling.

## Route

Route registration. Used in `scripts/routes.lua`.

```lua
Route.get("/", "HomeController.index")
Route.post("/users", "UserController.store")
Route.put("/users/:id", "UserController.update")
Route.patch("/users/:id", "UserController.update")
Route.delete("/users/:id", "UserController.destroy")
Route.resource("/users", "UserController")
```

## Request

Current HTTP request data. Available in all controller actions.

```lua
Request.method       -- "GET", "POST", etc.
Request.path         -- "/users/42"
Request.body         -- raw body string
Request.headers      -- { ["content-type"] = "application/json" }
Request.query_string -- "page=2"
Request.params       -- { id = "42" }
Request:query("page") -- "2"
Request:input("key") -- get param from params or query
Request:input("key", "default")
```

## Response

Fluent response builder. Call with `:` colon syntax.

```lua
Response:json({ key = "value" })
Response:status(201):json(data)
Response:html("<h1>Hello</h1>")
Response:text("plain")
Response:redirect("/url")
Response:redirect("/url", 301)
Response:no_content()
```

## Json

JSON encoding and decoding.

```lua
local str = Json.encode({ name = "Alice", age = 30 })
-- '{"age":30,"name":"Alice"}'

local tbl = Json.decode('{"name":"Alice","age":30}')
print(tbl.name)  -- "Alice"
```

## Http

Outbound HTTP client. Responses are capped at `lua.http_max_response_bytes`
(10 MB by default) and requests time out after `lua.http_timeout` (30s).

```lua
local res = Http.get("https://api.example.com/users", {
    headers = { Accept = "application/json" },
    timeout = 10,
    max_response_bytes = 2 * 1024 * 1024,
})
if res.is_ok then
    local data = res:json()
end
```

## Crypto

Cryptographically secure randomness. Use this for CSRF tokens, nonces, and
anything security-sensitive — `math.random` is predictable.

```lua
local token = Crypto.random_hex(16)  -- 32 hex characters
```

## Log

Structured logging (Go slog backend).

```lua
Log.debug("Debug message")
Log.info("Processing request", { user_id = 42 })
Log.warn("Cache miss", { key = "users:1" })
Log.error("Database error", { error = "connection refused" })
```

The optional second argument is a table of key-value pairs for structured fields.

## Config

Application configuration (read-only, from `turbine.yml` and env vars).

```lua
Config.App.Name          -- "myapp"
Config.App.Env           -- "development"
Config.App.Port          -- 8080
Config.Database.Driver   -- "sqlite" (DSN is not exposed)
Config.Lua.MaxResults    -- 1000
Config.Queue.Concurrency -- 5
```

Keys are PascalCase because `Config` is the JSON form of the Go config struct. Credential fields are omitted.

## View

Simple template rendering.

```lua
View:render("home.html", { title = "Welcome", name = "Alice" })
```

Replaces `{{ key }}` placeholders (and Pongo2 tags) in the template file with data values.

## More globals

| Global | Purpose | Reference |
|---|---|---|
| `Cache` | Get, set, remember, pull, and add cached values. | [Cache](../modules/cache.md) |
| `Queue` | Push jobs to a registered job handler. | [Queue](../modules/queue.md) |
| `Event` | Fire events and register listeners. | [Events](../modules/events.md) |
| `Session` | Read and write session metadata. | [Auth](../modules/auth.md) |
| `Auth` | Login, registration, roles, and password hashing. | [Auth](../modules/auth.md) |
| `Mail` | Send HTML email over SMTP. | [Email](../modules/email.md) |
| `Ai` | Prompt or chat through an AI provider. | [AI](../modules/ai.md) |
| `Console` / `Command` | CLI output, prompts, and custom commands. | [CLI](../modules/cli.md) |
