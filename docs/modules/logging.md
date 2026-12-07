# Logging

Turbine uses Go's `log/slog` for structured logs. Lua code uses the `Log` global.

## Lua API

```lua
Log.debug("cache lookup", { key = "user:1" })
Log.info("user registered", { user_id = 42, email = "alice@example.com" })
Log.warn("slow upstream", { endpoint = "/api/users", duration_ms = 1840 })
Log.error("database error", { error = err })
```

| Method | Level |
|---|---|
| `Log.debug(message, fields?)` | debug |
| `Log.info(message, fields?)` | info |
| `Log.warn(message, fields?)` | warn |
| `Log.error(message, fields?)` | error |

The optional second argument is a Lua table of structured fields. Values are converted through the same bridge as JSON data.

## Configuration

Logging is configured through environment variables in this release:

```sh
LOG_LEVEL=info       # debug, info, warn, error
LOG_FORMAT=text      # text or json
```

`turbine serve --log-requests true` enables structured HTTP access logs.

## Go API

```go
import "github.com/memran/turbine/turbine/logging"

logger := logging.New(&logging.Config{
    Lvl: "info",
    Fmt: "json",
    Out: "stdout",
    Svc: "myapp",
})

logger.Info("server started", "addr", ":8080", "env", "production")
logger.Error("request failed", "path", r.URL.Path, "error", err)
```

The logger is a `*slog.Logger`, so it accepts structured key/value pairs and integrates with the standard library.

```go
app := turbine.New(cfg)
app.WithEvents(events.New(app.Logger()))
```

## Access logs

```sh
turbine serve --log-requests true
```

The request logger records method, path, status, bytes, duration, remote address, and request ID.

## Production guidance

- Use `LOG_FORMAT=json` for log aggregation.
- Use `LOG_LEVEL=info` or `warn` in production; `debug` is noisy.
- Never log secrets, passwords, session tokens, or full request bodies containing credentials.
- Include stable identifiers (user ID, request ID, job ID) rather than free-form text.
- Send logs to stdout and let the process supervisor or platform collect them.

## Related pages

- [Configuration](config.md)
- [Metrics](metrics.md)
- [Request lifecycle](../architecture.md)
