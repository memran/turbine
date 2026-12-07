# CLI

The `turbine` binary is the application runner, migration tool, generator, queue worker, and scheduler entry point.

## Global behavior

Run commands from the application directory. Configuration, scripts, views, migrations, and seeders are resolved relative to the current working directory.

Commands registered as `group:action` are invoked with a space, for example `turbine make controller`, `turbine migrate status`, and `turbine queue work`.

```sh
turbine <command> [options]
```

`turbine --version` and `turbine version` are fast, side-effect-free paths.

> Options declared as string flags require a value. Use `--profile true`, `--bench-mode true`, `--log-requests true`, `--preview true`, and `--once true`.

## Commands

### Project and server

| Command | Description |
|---|---|
| `turbine init <name>` | Scaffold a new project. |
| `turbine serve` | Start the HTTP server. |
| `turbine version` / `--version` | Print the framework version. |
| `turbine key gen` | Generate a 64-character hex key for `session.jwt_secret`. |
| `turbine route list` | List registered Go and Lua routes. |

`serve` options:

| Option | Default | Description |
|---|---|---|
| `--port, -p` | config port | Listening port. |
| `--env, -e` | config env | `development` or `production`. |
| `--config, -c` | `turbine.yml` | Config path. |
| `--profile true` | `false` | Enable pprof under `/debug/pprof`. |
| `--bench-mode true` | `false` | Disable debug logs, hot reload, and template reload. |
| `--log-requests true` | `false` | Structured request logs. |

### Migrations and seeders

| Command | Description |
|---|---|
| `turbine migrate` | Run pending migrations. |
| `turbine migrate --step N` | Run at most N pending migrations. |
| `turbine migrate --preview true` | Print planned SQL without executing it. |
| `turbine migrate rollback` | Roll back the last batch. |
| `turbine migrate status` | Show applied and pending migrations. |
| `turbine migrate list` | List migration files. |
| `turbine migrate fresh` | Drop all tables and re-run migrations. |
| `turbine seed <Name>` | Run one seeder from `database/seeders/`. |
| `turbine seed all` | Run every seeder. |

### Generators

| Command | Output |
|---|---|
| `turbine make controller UserController` | `controllers/user_controller.lua` |
| `turbine make model Post` | `models/post.lua` |
| `turbine make migration create_posts_table` | `database/migrations/<timestamp>_create_posts_table.lua` |
| `turbine make middleware RequireAuth` | `middleware/require_auth.lua` |
| `turbine make job SendEmail` | `jobs/send_email.lua` |
| `turbine make event OrderPlaced` | `events/order_placed.lua` |
| `turbine make listener SendReceipt` | `listeners/send_receipt.lua` |
| `turbine make command Greet` | `commands/greet.lua` |
| `turbine make route api` | `scripts/api.lua` |

Generator filenames are snake_case. Route targets must match the actual file path; use the generated name in the target, for example `"user_controller.index"` for `controllers/user_controller.lua`, or rename the file to `UserController.lua` and target `"UserController.index"`.

### Queue and scheduler

| Command | Description |
|---|---|
| `turbine queue migrate` | Create database queue tables. |
| `turbine queue work` | Process jobs continuously. |
| `turbine queue work --queue emails` | Process one queue. |
| `turbine queue work --once true` | Process one job and exit. |
| `turbine schedule migrate` | Create the `scheduled_tasks` table. |
| `turbine scheduler run` | Run the database-backed scheduler. |

### Custom commands

| Command | Description |
|---|---|
| `turbine command list` | List discovered Lua commands. |
| `turbine command info <name>` | Show a command description. |
| `turbine command run <name> key=value` | Run a command. |

## Custom command files

```lua
return Command.define({
    name = "greet",
    description = "Greet a user",
    handle = function(ctx)
        local name = ctx.name or Console.ask("Your name")
        Console.success("Hello, " .. name)
        return { name = name }
    end,
})
```

```sh
turbine command run greet name=Alice
```

See [Commands](../user-guide/commands.md) for the full `Console` helper list.

## Console and Command

`Console` is available in command scripts:

| Method | Description |
|---|---|
| `Console.ask(prompt)` | Read a line. |
| `Console.secret(prompt)` | Read a hidden line. |
| `Console.confirm(prompt, default)` | Yes/no prompt. |
| `Console.select(prompt, options, default)` | Select from a list. |
| `Console.info/success/warning/error(text)` | Colored output. |
| `Console.line(text)` | Plain line. |
| `Console.table(headers, rows)` | Render a table. |
| `Console.spinner(text)` | Start a spinner and return it. |

`Command` exposes:

| Method | Description |
|---|---|
| `Command.define({name, description, handle})` | Register a command. |
| `Command.list()` | Return registered commands. |
| `Command.run(name, payload)` | Run a registered command. |

## Go registration

CLI commands are built on `go-consolekit`:

```go
app := console.New("turbine").
    Version("0.1.0").
    Description("Turbine Framework")

turbinecli.RegisterServe(app, cfg, setRouteSource)
turbinecli.RegisterMakeCommands(app)
turbinecli.RegisterMigrateCommands(app, cfg)
turbinecli.RegisterRouteList(app, getRoutes)
turbinecli.RegisterQueueCommands(app, cfg)

app.Run()
```

## Related pages

- [Commands guide](../user-guide/commands.md)
- [Migrations](migrations.md)
- [CLI deep dive](../developer-guide/cli.md)
