# Turbine Framework

**Go-native backend runtime. Lua business logic. One small binary.**

Turbine is a backend framework that keeps the performance-critical engine in Go while letting you write controllers, models, middleware, jobs, events, and views in Lua. It ships with an HTTP server, chi router, database layer, migrations, queues, scheduler, cache, auth, templates, metrics, and a hot-reloading Lua runtime.

[![CI](https://github.com/memran/turbine/actions/workflows/ci.yml/badge.svg)](https://github.com/memran/turbine/actions/workflows/ci.yml)
[![Release](https://github.com/memran/turbine/actions/workflows/release.yml/badge.svg)](https://github.com/memran/turbine/actions/workflows/release.yml)
[![Docs](https://img.shields.io/badge/docs-GitHub%20Pages-42d6c5)](https://memran.github.io/turbine/docs/)

## Install

### Online installer

Linux, macOS, FreeBSD:

```sh
curl -fsSL https://memran.github.io/turbine/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://memran.github.io/turbine/install.ps1 | iex
```

Both installers download the latest GitHub release, verify the published SHA-256 checksum, and put `turbine` on your PATH. Set `TURBINE_INSTALL_DIR` to choose a different directory.

### Go toolchain

```sh
go install github.com/memran/turbine/cmd/turbine@latest
```

Every `v*` tag builds release archives for Windows, macOS, Linux, and FreeBSD on amd64/arm64 (plus 386 where supported). See [releases](https://github.com/memran/turbine/releases).

## Quick start

```sh
turbine init blog
cd blog
turbine migrate
turbine serve
```

Open <http://localhost:8080>.

Full documentation: <https://memran.github.io/turbine/docs/> — installation, quick start, architecture, module/API reference, tutorials, and a complete CRUD example.

## What is in the box

- **Go engine** — chi router, middleware, timeouts, body limits, CORS, security headers, metrics, graceful shutdown.
- **Lua runtime** — pooled states, script cache, hot reload, execution timeout, route swapping.
- **Database** — SQLite, PostgreSQL, MySQL; query builder, transactions, streaming rows, Lua migrations.
- **Application services** — queue, scheduler, cache, JWT/session auth, events, templates, mail, AI gateway.
- **CLI** — `init`, `serve`, `migrate`, `seed`, `make <command>`, `route list`, `queue <command>`, `key gen`.

## Use as a Go library

```go
package main

import (
    "log/slog"
    "os"

    "github.com/memran/turbine/turbine"
)

func main() {
    cfg, err := turbine.LoadConfig("turbine.yml")
    if err != nil {
        cfg = turbine.DefaultConfig()
    }

    app := turbine.New(cfg)
    app.Logger().Info("starting", "name", cfg.App.Name)

    if err := app.Start(nil); err != nil {
        slog.Error("start", "error", err)
        os.Exit(1)
    }
}
```

## Documentation

Start at [docs/index.md](docs/index.md). The published site is <https://memran.github.io/turbine/>.

## Repository layout

| Path | Purpose |
|---|---|
| `cmd/turbine/` | CLI entry point |
| `turbine/` | Framework packages |
| `docs/` | Developer and Lua user guides |
| `admin-starter/` | Example admin application (Lua) |
| `myapp/` | Example benchmark/demo application (Lua) |
| `site/` | GitHub Pages landing page and installers |
| `.github/workflows/` | CI, release, and Pages deployment |

## Development

```sh
go build ./...
go vet ./...
go test ./...
go test github.com/memran/go-consolekit/console/ -run TestHttp
```

Run apps from their own directory because config, scripts, views, and migrations are CWD-relative:

```sh
cd admin-starter
..\turbine.exe migrate
..\turbine.exe seed AdminSeeder
..\turbine.exe serve
```

## License

MIT — see [LICENSE](LICENSE).

## Release

Push a version tag; the release workflow builds every target, generates checksums, and publishes the GitHub release:

```sh
git tag v0.1.0
git push origin v0.1.0
```

The Pages workflow deploys `site/` on every push to `main`, so the online installers always point at the latest release.
