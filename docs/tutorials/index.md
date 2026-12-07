# Tutorials

These tutorials build on the [Quick Start](../quick-start.md) and use the same project layout.

## Build a task API

A complete walkthrough that adds:

- a `tasks` table with ownership
- session registration and login
- protected routes
- pagination and validation
- event dispatch when a task is created
- curl examples for every endpoint

[Start the tutorial](build-a-task-api.md)

## CRUD reference

A copy-ready resource with migration, controller, routes, JSON examples, and an optional HTML list. Use it when you already have a project and want the shape of a complete create/read/update/delete flow.

[Open the CRUD example](crud.md)

## Suggested learning path

1. [Installation](../installation.md) — install the CLI and create a project.
2. [Quick Start](../quick-start.md) — get one endpoint running.
3. [Architecture](../architecture.md) — understand the request lifecycle.
4. [Database module](../modules/database.md) — learn the query builder and model conventions.
5. [Authentication module](../modules/auth.md) — add sessions and roles.
6. [Build a task API](build-a-task-api.md) — put the pieces together.

## Before you start

- The CLI is installed and `turbine version` works.
- You can run commands from the application directory (the one containing `turbine.yml`).
- Port `8080` is free, or you know how to override it with `--port` / `APP_PORT`.
