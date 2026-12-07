# Turbine Documentation

Turbine is a Go-native backend framework with Lua business logic. The Go engine owns the HTTP server, router, database connections, queue workers, scheduler, cache, and security primitives. Controllers, models, middleware, views, jobs, listeners, and commands are written in Lua.

```text
HTTP request → Go HTTP engine → pooled Lua state → controller → database / cache / queue → response
```

## Start here

| Page | What it covers |
|---|---|
| [Installation](installation.md) | Install with the one-line script, `go install`, or from source. |
| [Quick Start](quick-start.md) | Create a project, add a migration, build a JSON API, and run it. |
| [Architecture](architecture.md) | The Go/Lua boundary, request lifecycle, concurrency, and package map. |
| [Project Structure](user-guide/project-structure.md) | Every directory in a generated Turbine project. |
| [Modules](modules/index.md) | Public Lua and Go API for every framework module. |
| [Tutorials](tutorials/index.md) | Step-by-step guides, including a full CRUD application. |

## Core guides

- [Configuration](modules/config.md) — `turbine.yml`, environment overrides, and the Lua `Config` global.
- [HTTP and routing](modules/http.md) — routes, middleware, `Request`, `Response`, and the outbound HTTP client.
- [Lua runtime](modules/lua-runtime.md) — state pool, script cache, preload scripts, and hot reload.
- [Database](modules/database.md) — models, query builder, raw SQL, transactions, relationships, and soft deletes.
- [Migrations](modules/migrations.md) — the Lua schema DSL, seeders, and migration commands.
- [Authentication](modules/auth.md) — `Auth`, `Session`, JWT claims, roles, and login flows.

## Build features

| Module | Public surface |
|---|---|
| [Cache](modules/cache.md) | `Cache.get/set/remember/pull/add` with memory or Redis drivers. |
| [Queue](modules/queue.md) | `Queue.push/later`, Lua job handlers, and `turbine queue work`. |
| [Scheduler](modules/scheduler.md) | In-process cron jobs and database-backed scheduled tasks. |
| [Events](modules/events.md) | `Event.fire/listen`, event files, and listeners. |
| [Views](modules/views.md) | `View:render`, Pongo2 templates, layouts, and CSRF tokens. |
| [CLI](modules/cli.md) | `turbine init`, `serve`, `migrate`, `seed`, `make <command>`, `queue <command>`, and custom commands. |
| [Logging](modules/logging.md) | `Log.debug/info/warn/error` with structured fields. |
| [Metrics](modules/metrics.md) | Prometheus, JSON, and HTML metrics endpoints. |
| [AI](modules/ai.md) | `Ai.prompt` and `Ai.chat` through OpenAI-compatible providers. |
| [Email](modules/email.md) | `Mail.send` and the fluent mail builder. |
| [pkgbridge](modules/pkgbridge.md) | Expose in-process Go packages to Lua as modules. |

## Tutorials

- [Build a task API](tutorials/build-a-task-api.md) — a complete walkthrough from migration to authenticated endpoints.
- [CRUD example](tutorials/crud.md) — copy-ready create, read, update, and delete handlers for a resource.

## How this site is built

The Markdown files in [`docs/`](https://github.com/memran/turbine/tree/main/docs) are the source of truth. `scripts/build-docs-site.py` renders them into the static site under `/docs/` during the GitHub Pages workflow. To preview locally:

```sh
pip install -r scripts/requirements-docs.txt
python scripts/build-docs-site.py
python -m http.server 8000 --directory site
```

Then open `http://localhost:8000/docs/`.
