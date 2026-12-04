# Request

The `Request` global provides access to the current HTTP request. It is set per-request.

## Properties

| Property | Type | Description |
|---|---|---|
| `Request.method` | string | HTTP method (GET, POST, etc.) |
| `Request.path` | string | URL path |
| `Request.body` | string | Raw request body |
| `Request.headers` | table | Request headers (key-value) |
| `Request.query_string` | string | Raw query string |
| `Request.params` | table | Route parameters (e.g., `:id`) |

## Input Helper

```lua
-- Get a parameter, checking params then query, with optional default
local id = Request:input("id")
local name = Request:input("name", "default_value")

-- Read a single query parameter
local page = Request:query("page")
```

Input resolution order: route params → query parameters → default value.

## Examples

```lua
function UserController.index()
    -- Read query parameter: /users?page=2
    local page = Request:query("page") or "1"

    -- Read header
    local auth = Request.headers["authorization"]

    -- Read JSON body: POST /users { "name": "Alice" }
    local body = Json.decode(Request.body)
    local name = body.name

    -- Read route parameter: /users/42
    local id = Request:input("id")

    return Response:json({
        page = page,
        name = name,
        id = id,
    })
end
```
