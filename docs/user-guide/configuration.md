# Configuration (Lua)

The `Config` global provides read-only access to application configuration from `turbine.yml` and environment variables. It is the JSON form of the Go config struct, so keys are **PascalCase**.

## Accessing Values

```lua
-- App settings
Config.App.Name        -- "myapp"
Config.App.Env         -- "development"
Config.App.Port        -- 8080
Config.App.Debug       -- true or false

-- Database settings (credentials are omitted)
Config.Database.Driver -- "sqlite"

-- Lua runtime settings
Config.Lua.Path        -- "scripts"
Config.Lua.PoolSize    -- 0 (auto)
Config.Lua.Timeout     -- 30 (seconds)
Config.Lua.MaxResults  -- 1000 (Model.all cap; 0 disables)

-- Queue settings
Config.Queue.Concurrency -- 5
Config.Queue.Retry       -- 3

-- View settings
Config.View.Engine       -- "html" or "go"
```

## Nested Access

Config is a nested table matching the Go config struct:

```lua
Config.App.Name
Config.App.Env
Config.Database.Driver
Config.Lua.MaxResults
Config.Queue.Driver
```

## Environment Overrides

Values set in the environment override YAML config:

```sh
APP_NAME="production-app" turbine serve
DB_DSN="postgres://..." turbine serve
```

```lua
Config.App.Name        -- "production-app"
Config.Database.Driver -- driver name; DSN is intentionally not exposed
```

## Secret Values

Credential-bearing fields are not included in `Config`:

- `Database.DSN`
- `Auth.JWTSecret` / `Session.JWTSecret`
- `Email.Password`
- `AI.APIKey`
- `Cache.RedisURL`
- `Queue.NATSURL`
- `Metrics.Token`

Read those through Go code or environment variables instead of Lua scripts.

## Safe Access

Use Lua's nil-safe pattern for optional values:

```lua
local debug = Config.App and Config.App.Debug or false
local name = Config.App and Config.App.Name or "turbine"
```

## Example: Feature Flags

```lua
-- In a controller
function FeatureController.index()
    if Config.App and Config.App.Debug then
        return Response:json({ debug = true, features = { "beta", "experimental" } })
    end
    return Response:json({ features = { "stable" } })
end
```
