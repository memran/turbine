# JSON

The `Json` global provides JSON encoding and decoding.

## Encode

Convert a Lua table to a JSON string:

```lua
local data = { name = "Alice", age = 30, active = true }
local str = Json.encode(data)
-- '{"active":true,"age":30,"name":"Alice"}'
```

Handles nested tables, arrays, booleans, numbers, and nil values:

```lua
Json.encode({ users = { "Alice", "Bob" } })
-- '{"users":["Alice","Bob"]}'

Json.encode({ items = { { id = 1 }, { id = 2 } } })
-- '{"items":[{"id":1},{"id":2}]}'
```

## Decode

Convert a JSON string to a Lua table:

```lua
local str = '{"name":"Alice","age":30}'
local data = Json.decode(str)
print(data.name)  -- "Alice"
print(data.age)   -- 30
```

## Common Patterns

### Reading Request Body

```lua
function UserController.store()
    local body = Json.decode(Request.body)
    local name = body.name
    local email = body.email
    -- ...
end
```

### Returning JSON

```lua
function ApiController.status()
    return Response:json({
        status = "ok",
        timestamp = os.time(),
    })
end
```
