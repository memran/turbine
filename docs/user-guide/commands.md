# Commands (CLI)

Custom commands are Lua scripts in `commands/`. Turbine discovers them at startup and exposes them through `turbine command run`.

## Create a command

Create `commands/GreetCommand.lua`:

```lua
return Command.define({
    name = "greet",
    description = "Greet a user by name",
    handle = function(ctx)
        local name = ctx.name or Console.ask("Your name")
        Console.success("Hello, " .. name .. "!")
        return { greeted = name }
    end,
})
```

`Command.define` registers the command and returns the definition table. The `ctx` argument is a table of `key=value` arguments passed on the command line.

## Run a command

```sh
turbine command list
turbine command info greet
turbine command run greet name=Alice
```

`command run` parses each remaining argument as `key=value`. An argument without `=` becomes `key=true`.

The command's return value is displayed by the runner:

- a string is shown as a success message;
- a table is printed as key/value output;
- `nil` just prints `Done`.

## Console helpers

The `Console` global is available inside commands:

```lua
local name = Console.ask("Your name")
local password = Console.secret("Password")
local ok = Console.confirm("Continue?", true)
local choice = Console.select("Environment", { "development", "staging", "production" }, "development")

Console.info("Starting...")
Console.success("Done")
Console.warning("Careful")
Console.error("Failed")
Console.line("Plain output")
Console.table({ "Name", "Email" }, {
    { "Alice", "alice@example.com" },
    { "Bob", "bob@example.com" },
})
```

## Command structure

| Field | Required | Description |
|---|---|---|
| `name` | yes | Command name used by `command run`. |
| `description` | no | Shown by `command list` / `command info`. |
| `handle(ctx)` | yes | Command implementation. |

## Database and HTTP access

Commands run in a Lua engine with the same modules as the app, including `db`, `Config`, `Http`, `Log`, `Cache`, `Mail`, and `Ai` when configured. Expose `db` with a preload script or require it directly:

```lua
local db = require("db")

return Command.define({
    name = "users:count",
    description = "Print the number of users",
    handle = function()
        local count = db.User.count()
        Console.success("Users: " .. tostring(count))
        return { count = count }
    end,
})
```

## Scheduling from cron or CI

Commands are ordinary process invocations, so they compose with cron, systemd timers, or CI:

```sh
cd /srv/myapp && /usr/local/bin/turbine command run reports:daily
```

For application-level scheduling use the [scheduler](../modules/scheduler.md) instead.

## Related pages

- [CLI module](../modules/cli.md)
- [Console and Command APIs](../modules/cli.md#console-and-command)
- [Scheduler](../modules/scheduler.md)
