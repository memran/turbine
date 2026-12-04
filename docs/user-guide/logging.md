# Logging

The `Log` global provides structured logging backed by Go's `slog`.

## Log Levels

```lua
Log.debug("Debug message")
Log.info("Processing request")
Log.warn("Cache miss detected")
Log.error("Database connection failed")
```

Each function accepts an optional second argument — a table of key-value pairs for structured fields:

```lua
Log.info("User logged in", {
    user_id = 42,
    email = "alice@example.com",
    ip = Request.headers["x-forwarded-for"],
})
```

## Usage Patterns

### Request Logging in Middleware

```lua
function LoggingMiddleware.handle()
    Log.info("Incoming request", {
        method = Request.method,
        path = Request.path,
    })
end
```

### Error Logging in Controllers

```lua
function UserController.show()
    local success, user = pcall(function()
        return db.User:find(Request:input("id"))
    end)
    if not success then
        Log.error("Failed to lookup user", { error = tostring(user) })
        return Response:status(500):json({ error = "Internal error" })
    end
    return Response:json(user)
end
```

### Debug in Development

```lua
if Config.App.Debug then
    Log.debug("Request body: " .. Request.body)
end
```

## Log Output

Logs go to the configured output (stdout by default). The format (text or JSON) is set in `turbine.yml`:

```yaml
# logging:
#   level: info      # debug, info, warn, error
#   format: text     # text or json
```
