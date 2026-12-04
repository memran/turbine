# Controllers

Controllers handle incoming HTTP requests and return responses. They are Lua files in `controllers/` with action functions.

## Structure

```lua
-- controllers/UserController.lua

local UserController = {}

function UserController.index()
    return Response:json({ users = {} })
end

function UserController.show()
    local id = Request:input("id")
    return Response:json({ id = id })
end

function UserController.store()
    local body = Json.decode(Request.body)
    -- create resource
    return Response:status(201):json(body)
end

function UserController.update()
    local id = Request:input("id")
    local body = Json.decode(Request.body)
    return Response:json({ id = id, updated = body })
end

function UserController.destroy()
    local id = Request:input("id")
    return Response:no_content()
end

return UserController
```

## Available Globals

From any controller action, the following globals are available:

| Global | Purpose |
|---|---|
| `Request` | Request data (method, path, body, headers, query, params) |
| `Response` | Response builder (json, html, text, redirect, status codes) |
| `Json` | JSON encoding/decoding |
| `Config` | Application configuration |
| `Log` | Structured logging |
| `View` | Template rendering |
| `Route` | Route registration (in routes.lua) |

## Return Values

Controllers must return a `Response` object or use `Response:` fluent methods:

```lua
-- JSON response
return Response:json({ key = "value" })

-- With status code
return Response:status(201):json({ created = item })

-- HTML response
return Response:html("<h1>Hello</h1>")

-- Plain text
return Response:text("OK")

-- Redirect
return Response:redirect("/dashboard")
return Response:redirect("/login", 301)

-- No content (204)
return Response:no_content()
```

## Legacy Return Format

The old `{ status = 200, body = "..." }` table return format is still supported for backward compatibility.
