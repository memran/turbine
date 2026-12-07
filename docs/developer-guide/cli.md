# CLI Commands

The CLI is built on `go-consolekit`'s `console.App`. Commands are registered in `cmd/turbine/main.go` and `turbine/cli/`.

## Command Structure

```go
app.Command("name").
    Description("Description").
    Option("opt-name").
        Shortcut("o").
        Default("value").
        Description("Option description").
    Argument("arg-name").
        Required().
        Description("Argument description").
    Handle(func(ctx *console.Context) error {
        // Command logic
        ctx.Success("Done!")
        return nil
    })
```

## Built-in Commands

### `turbine init <name>`
Creates a new Turbine project with Laravel-style directory structure.

### `turbine serve`
Starts the HTTP server.

Options:
- `--port, -p` — Port to listen on
- `--env, -e` — Environment (development, production)
- `--config, -c` — Path to config file (default: turbine.yml)

### `turbine key gen`
Generates a 32-byte (64 hex char) cryptographically random key. Copy the output into `turbine.yml` as `session.jwt_secret`.

### `turbine version`
Shows framework version.

### `turbine route list`
Lists all registered routes.

### `turbine migrate`
Runs pending migrations. Supports `--step, -s` to limit batch size.

### `turbine migrate rollback`
Rolls back the last migration batch.

### `turbine migrate status`
Shows migration status.

### `turbine migrate fresh`
Drops all tables and re-runs all migrations.

## Generator Commands

| Command | Creates |
|---|---|
| `make controller <Name>` | `controllers/<snake_name>.lua` |
| `make model <Name>` | `models/<snake_name>.lua` |
| `make migration <Name>` | `database/migrations/<timestamp>_<name>.lua` |
| `make middleware <Name>` | `middleware/<snake_name>.lua` |
| `make event <Name>` | `events/<snake_name>.lua` |
| `make listener <Name>` | `listeners/<snake_name>.lua` |
| `make command <Name>` | `commands/<snake_name>.lua` |
| `make job <Name>` | `jobs/<snake_name>.lua` |
| `make route <Name>` | `scripts/<name>.lua` |

Generated controller, model, middleware, event, job, and command filenames are snake_case. Route targets must use the actual filename stem, for example `"user_controller.index"` for `controllers/user_controller.lua`.

## Registration

```go
func main() {
    app := console.New("turbine").
        Version("0.1.0").
        Description("Turbine Framework")

    cli.RegisterServe(app, cfg, setRouteSource)
    cli.RegisterMakeCommands(app)
    cli.RegisterMigrateCommands(app)
    cli.RegisterRouteList(app, getRoutes)

    app.Command("custom"). /* ... */
    app.Run()
}
```

## Context Helpers

```go
ctx.Info("message")        // Blue info text
ctx.Success("message")     // Green success text
ctx.Warning("message")     // Yellow warning text
ctx.Title("title")         // Styled title
ctx.Output().Table()...    // Table output
ctx.Input().Confirm()      // Interactive confirmation
ctx.Arg("name")            // Read argument
ctx.Option("name")         // Read option
```
