# Middleware (Lua)

Lua middleware intercepts requests before they reach the controller. Middleware files live in `middleware/`.

## Creating Middleware

```sh
turbine make:middleware Auth
```

```lua
-- middleware/Auth.lua

local Auth = {}

function Auth.handle()
    local token = Request.headers["authorization"]
    if not token then
        return Response:status(401):json({ error = "Unauthorized" })
    end
    -- Extract and validate token...
    -- nil return = pass through to controller
end

return Auth
```

## How It Works

The `handle()` function:

- **Return nil** → passes through to the controller (no action)
- **Return a Response** → short-circuits the request (stops processing)

Multiple middleware can be chained for a route.

## Examples

### Rate Limiting Middleware

```lua
-- middleware/Throttle.lua

local Throttle = {}
local attempts = {}

function Throttle.handle()
    local ip = Request.headers["x-forwarded-for"] or "unknown"
    local key = ip .. ":" .. Request.path

    attempts[key] = (attempts[key] or 0) + 1
    if attempts[key] > 100 then
        return Response:status(429):json({ error = "Too many requests" })
    end
end

return Throttle
```

### Maintenance Mode

```lua
-- middleware/Maintenance.lua

local Maintenance = {}

function Maintenance.handle()
    if Config.App and Config.App.Env == "maintenance" then
        return Response:status(503):json({ error = "Down for maintenance" })
    end
end

return Maintenance
```

### Request Logging

```lua
-- middleware/Logger.lua

local Logger = {}

function Logger.handle()
    Log.info("Incoming request", {
        method = Request.method,
        path = Request.path,
    })
end

return Logger
```
