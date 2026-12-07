# Installation

Turbine ships as a single Go binary. You can install a prebuilt release, use the Go toolchain, or build from source.

## Requirements

- **Prebuilt binary:** no Go toolchain required.
- **`go install` / source build:** Go 1.25 or newer.
- **Database:** SQLite works out of the box. PostgreSQL and MySQL are supported by changing `database.driver` and `database.dsn`.

## Install a release

### Linux, macOS, and FreeBSD

```sh
curl -fsSL https://memran.github.io/turbine/install.sh | sh
```

The installer downloads the matching archive from the latest GitHub release, verifies its SHA-256 checksum, and installs `turbine` to `~/.local/bin`. Override the destination with `TURBINE_INSTALL_DIR`:

```sh
TURBINE_INSTALL_DIR="$HOME/bin" \
  curl -fsSL https://memran.github.io/turbine/install.sh | sh
```

If `~/.local/bin` is not on your `PATH`, add it:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

### Windows

```powershell
irm https://memran.github.io/turbine/install.ps1 | iex
```

The default destination is `%LOCALAPPDATA%\Turbine\bin`. The installer adds that directory to your user `PATH`; open a new terminal afterwards.

To choose a different directory:

```powershell
$env:TURBINE_INSTALL_DIR = "C:\tools\turbine"
irm https://memran.github.io/turbine/install.ps1 | iex
```

### Go toolchain

```sh
go install github.com/memran/turbine/cmd/turbine@latest
```

The binary is written to `$(go env GOPATH)/bin` (usually `~/go/bin` on Unix and `%USERPROFILE%\go\bin` on Windows).

### From source

```sh
git clone https://github.com/memran/turbine.git
cd turbine
go build -o turbine ./cmd/turbine
```

On Windows use `go build -o turbine.exe ./cmd/turbine`. Verify the build and the test suite:

```sh
./turbine version
go test ./...
```

## Verify the installation

```sh
turbine version
```

```text
Turbine Framework

Version: v0.1.2
```

## Create your first project

Run the CLI from inside the directory where the project should live. All paths in `turbine.yml` and the generated command are relative to the project directory.

```sh
turbine init blog
cd blog
turbine migrate
turbine serve
```

Open `http://localhost:8080/`. The scaffold includes a `users` migration, a `HomeController`, a layout, and a `scripts/routes.lua` file.

```text
blog/
├── controllers/        Lua request handlers
├── models/             Model metadata and relationships
├── middleware/         Lua middleware
├── views/              Pongo2 templates and layouts
├── database/
│   ├── migrations/     Lua schema migrations
│   └── seeders/        Lua data seeders
├── jobs/               Queue job handlers
├── events/             Event definitions
├── listeners/          Event listeners
├── commands/           Custom CLI commands
├── config/             Lua configuration helpers
├── scripts/
│   ├── routes.lua      Route definitions
│   └── preload/        Scripts loaded into every Lua state
├── public/             Static files
├── storage/            App, log, and cache storage
└── turbine.yml         Framework configuration
```

## Configure the database

The generated `turbine.yml` uses SQLite:

```yaml
database:
  driver: sqlite
  dsn: blog.db
  pool_size: 0
  migrations_dir: database/migrations
```

For PostgreSQL or MySQL, change the driver and DSN. The CLI binary already registers the SQLite, PostgreSQL, and MySQL drivers.

```yaml
database:
  driver: postgres
  dsn: postgres://turbine:secret@localhost:5432/blog?sslmode=disable
```

```yaml
database:
  driver: mysql
  dsn: turbine:secret@tcp(localhost:3306)/blog?parseTime=true
```

Then run the migrations again against the new database:

```sh
turbine migrate
```

## Environment overrides

Environment variables override `turbine.yml` after it is loaded. The most common ones are:

| Variable | Overrides |
|---|---|
| `APP_NAME` | `app.name` |
| `APP_ENV` | `app.env` |
| `APP_PORT` | `app.port` |
| `DB_DRIVER` | `database.driver` |
| `DB_DSN` | `database.dsn` |
| `JWT_SECRET` | `session.jwt_secret` and `auth.jwt_secret` |
| `SESSION_SECURE` | `session.secure` |
| `SESSION_SAME_SITE` | `session.same_site` |
| `LOG_LEVEL` | `logging.level` |
| `LOG_FORMAT` | `logging.format` |
| `CACHE_DRIVER` | cache driver (`memory` or `redis`) |
| `REDIS_URL` | Redis connection URL |
| `METRICS_TOKEN` | `metrics.token` |

Production should always set a real `JWT_SECRET`:

```sh
export JWT_SECRET="$(turbine key gen)"
```

On Windows PowerShell:

```powershell
$env:JWT_SECRET = (turbine key gen)
```

## Troubleshooting

### `turbine: command not found`

The install directory is not on your `PATH`. Add `~/.local/bin` (Unix) or `%LOCALAPPDATA%\Turbine\bin` (Windows), then open a new terminal.

### `turbine.yml` is not found

Run the command from the application directory, not from the repository root. Turbine reads configuration, scripts, migrations, and views relative to the current working directory.

### Port 8080 is already in use

Start on another port:

```sh
turbine serve --port 8090
```

or set `APP_PORT=8090`.

### A migration was not applied

Check the configured migrations directory and the migration history:

```sh
turbine migrate status
```

Migration filenames must contain an underscore, for example `20261207120000_create_tasks_table.lua`.

## Next steps

- Follow the [Quick Start](quick-start.md) to build a JSON API.
- Read the [Architecture](architecture.md) guide to understand the request lifecycle.
- Browse the [module reference](modules/index.md) for the public API.
