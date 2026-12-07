# Turbine Framework

Go-native backend framework: Go engine (HTTP, DB, queue, scheduler, Lua runtime) + Lua business scripts. Single Go module (`github.com/memran/turbine`, Go 1.25). No linter or Makefile; `.github/workflows/ci.yml` runs the commands below, including the external `go-consolekit` HTTP tests.

## Layout

- `cmd/turbine/main.go` — CLI entry (`serve`, `migrate`, `seed`, `make <command>`, `route list`, `queue <command>`, `init`); more commands registered in `turbine/cli/`.
- `turbine/` — framework packages. `app.go` wires everything (`Init`/`Start`); `http/` = chi router + middleware; `lua/` = engine, state pool, globals, hot-reload watcher; `migration/` = Lua-DSL schema migrations; plus `database/ queue/ scheduler/ auth/ cache/ template/ ai/ events/ logging/ metrics/ cli/ pkgbridge/`.
- `myapp/`, `admin-starter/` — example Lua apps, **not** part of the Go build; each has its own `turbine.yml`, scripts, views, sqlite db. `admin-starter/AGENTS.md` has app-specific conventions (RBAC, CSRF, Tailwind `npm run build`).
- `_deps/go-consolekit/` — optional local development checkout of the CLI framework. The module is consumed normally as `github.com/memran/go-consolekit` (currently v0.3.0); `_deps/` is ignored by git and not required to build.
- `docs/` — start at `docs/index.md`; `developer-guide/` (Go) vs `user-guide/` (Lua); `modules/` and `tutorials/` feed the generated `/docs/` site via `scripts/build-docs-site.py`. `docs/superpowers/` = dated plans/specs, not current truth.
- Root `turbine.exe`, `turbine.db`, `cookies.txt` and `myapp/*.log`, `*.db*` are build/runtime artifacts, not source.

## Commands

```sh
go build ./...
go vet ./...
go test ./...                            # main module tests (turbine/)
go test -run TestName ./turbine/lua/     # single test
go build -o turbine.exe ./cmd/turbine    # rebuild root CLI binary
go test github.com/memran/go-consolekit/console/ -run TestHttp   # dependency HTTP tests
```

Order: build → vet → test. No external services required — Redis cache tests skip automatically when Redis is absent. On Windows `go test` can exit 1 at cleanup (`turbine.test.exe ... being used by another process`) while every package line still says `ok`; judge by package lines.

Run apps from inside the app directory — config, script, view, and migration paths are all CWD-relative:

```sh
cd admin-starter          # or myapp
..\turbine.exe migrate    # CLI reads ./turbine.yml
..\turbine.exe seed AdminSeeder
..\turbine.exe serve
```

## Config gotchas (verified against code)

- `turbine.yml` (or `.yaml`) is read from CWD; env vars override afterwards: `APP_NAME APP_ENV APP_PORT APP_DEBUG DB_DRIVER DB_DSN JWT_SECRET JWT_ISSUER JWT_AUDIENCE SESSION_SECURE SESSION_SAME_SITE LOG_LEVEL LOG_FORMAT CACHE_DRIVER REDIS_URL TRUST_PROXY METRICS_TOKEN METRICS_ALLOW_UNAUTHENTICATED`.
- `app.debug` in YAML is ignored (`yaml:"-"`); dev features (hot reload, request logging) key off `app.env: development`, not `debug`. The JWT secret is read from `session.jwt_secret`/`auth.jwt_secret`, overridden by `JWT_SECRET`, and finally falls back to `change-me-in-production`. `session.jwt_issuer`/`session.jwt_audience` add `iss`/`aud` claims and validation when set.
- The Lua `Config` global is the JSON of the Go config struct → **PascalCase**: `Config.App.Name`, `Config.Database.Driver`. Secrets (`Database.DSN`, `Auth/Session.JWTSecret`, `Email.Password`, `AI.APIKey`, `Cache.RedisURL`, `Queue.NATSURL`, `Metrics.Token`) are omitted. Docs and the `turbine init` scaffold use this form.
- Security defaults: CORS credentials off (wildcard origins allowed only without credentials), `http.body_limit` 10 MB, 30s `database.query_timeout`/`lua.timeout`/`lua.http_timeout`, `lua.http_max_response_bytes` 10 MB, `lua.max_results` 1000 rows for `Model.all()`, `http.trust_proxy` off (X-Forwarded-For is ignored until enabled). Production refuses to mount metrics without `metrics.token` unless `metrics.allow_unauthenticated: true`.
- `database.disable_raw_sql: true` rejects `db.raw()`/`db.sql.raw()`; raw SQL is allowed by default. `session.same_site` accepts `lax` (default), `strict`, `none`, or `default`.
- `pkgbridge` modules are in-process Go code with full application privileges; only register trusted packages.

## Lua script resolution

- Route target `"Ctrl.fn"` resolves to the first existing of: `<lua.path>/Ctrl.lua`, `<lua.path>/routes/Ctrl.lua`, `controllers/Ctrl.lua`. Middleware name → `<lua.path>/`, `<lua.path>/middleware/`, `middleware/`. All CWD-relative; `lua.path` defaults to `scripts`.
- `serve` loads `<lua.path>/routes.lua`; every `<lua.path>/routes/<name>.lua` auto-registers GET+POST `/<name>`; `<lua.path>/preload/*.lua` runs in every Lua state.
- Hot reload only activates with `app.env: development` and only watches `lua.path` — edits under `controllers/`, `middleware/`, or `views/` need a restart (Pongo2, the default view engine, also caches parsed templates after first render). Route additions/removals in `routes.lua` are picked up: Lua routes live in a swappable mux and a catch-all dispatcher serves them ahead of static files. `myapp` runs `production`, `admin-starter` runs `development`.

## Migrations & seeders

- Schema migrations are **Lua DSL, not SQL**: `database/migrations/<timestamp>_<name>.lua` returning `{ name, up = fn(schema), down = fn(schema) }` (dir set by `database.migrations_dir`). The scanner picks only `*.lua` and silently skips names without `_`.
- `make migration` writes there; `.sql` files are never executed.
- `migrate`, `serve`, and `make migration` all default to `database/migrations` when `migrations_dir` is unset; `turbine init` scaffolds `database/migrations/*.lua` and sets `migrations_dir`.
- Seeders: `database/seeders/*.lua`; `turbine seed <Name>` / `seed all` (path hardcoded to CWD).
