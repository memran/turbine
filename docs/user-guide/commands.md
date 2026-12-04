# Commands (CLI)

Custom CLI commands are Lua scripts in `commands/` that can be invoked from the terminal.

## Creating a Command

```sh
turbine make:command Greet
```

```lua
-- commands/Greet.lua

local Greet = {}

function Greet.name()
    return "greet"
end

function Greet.description()
    return "Greet a user by name"
end

function Greet.handle(args)
    Log.info("Running greet command")
    print("Hello, " .. (args.name or "World") .. "!")
end

return Greet
```

## Command Structure

| Method | Returns | Purpose |
|---|---|---|
| `name()` | string | Command name |
| `description()` | string | Help text |
| `handle(args)` | — | Command logic (args is a table) |

## Examples

### Database Seed Command

```lua
-- commands/SeedDatabase.lua
-- Name: seed:database
-- Description: Seed the database with test data

function SeedDatabase.handle(args)
    Log.info("Seeding database...")
    db.User:create({ name = "Admin", email = "admin@example.com" })
    db.User:create({ name = "User", email = "user@example.com" })
    Log.info("Seeded 2 users")
end
```

### Cache Clear Command

```lua
-- commands/ClearCache.lua
-- Name: cache:clear
-- Description: Clear application cache

function ClearCache.handle(args)
    Log.info("Clearing cache...")
    cache.clear()
    Log.info("Cache cleared")
end
```
