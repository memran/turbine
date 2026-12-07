# Quick Start

This walkthrough builds a small JSON API in about five minutes: create a project, add a table, write a controller, register routes, and run it.

## 1. Create the project

```sh
turbine init taskboard
cd taskboard
turbine migrate
```

`turbine init` scaffolds the directories, a SQLite configuration, a users migration, a `HomeController`, and `scripts/routes.lua`. `turbine migrate` creates the database and applies the initial migration.

Start the server once to confirm the scaffold works:

```sh
turbine serve
```

Open `http://localhost:8080/`. Stop the server with `Ctrl+C` before continuing.

## 2. Add a migration

Create `database/migrations/<timestamp>_create_tasks_table.lua`. The filename must contain an underscore after the timestamp. Replace `<timestamp>` with a sortable value such as `20261207120000`.

```lua
return {
    name = "create_tasks_table",

    up = function(schema)
        schema:create("tasks", function(t)
            t:id()
            t:string("title")
            t:text("description"):nullable()
            t:boolean("done"):default(false)
            t:timestamps()
        end)
    end,

    down = function(schema)
        schema:drop("tasks")
    end,
}
```

Apply it:

```sh
turbine migrate
```

```text
✓ Migrated: 20261207120000_create_tasks_table (batch 2)
✓ Migrated 1 migration(s)
```

## 3. Write the controller

Create `controllers/TaskController.lua`:

```lua
-- controllers/TaskController.lua
local db = require("db")

local TaskController = {}

function TaskController.index()
    local page = math.max(tonumber(Request:query("page")) or 1, 1)
    local perPage = 20

    local total = db.Task.query():count()
    local tasks = db.Task.query()
        :orderBy("id", "DESC")
        :limit(perPage)
        :offset((page - 1) * perPage)
        :get()

    return Response:json({
        data = tasks,
        page = page,
        per_page = perPage,
        total = total,
    })
end

function TaskController.show()
    local id = tonumber(Request:param("id"))
    local task = db.Task.find(id)

    if not task then
        return Response:status(404):json({ error = "Task not found" })
    end

    return Response:json(task)
end

function TaskController.store()
    local title = Request:input("title")
    local description = Request:input("description")

    if title == "" then
        return Response:status(422):json({ error = "title is required" })
    end

    local task = db.Task.create({
        title = title,
        description = description,
        done = false,
    })

    return Response:status(201):json(task)
end

function TaskController.update()
    local id = tonumber(Request:param("id"))
    local existing = db.Task.find(id)

    if not existing then
        return Response:status(404):json({ error = "Task not found" })
    end

    local data = {}

    if Request:input("title") ~= "" then
        data.title = Request:input("title")
    end

    if Request:input("description") ~= "" then
        data.description = Request:input("description")
    end

    local done = Request:json("done")
    if done ~= nil then
        data.done = done
    end

    if next(data) ~= nil then
        db.Task.update(id, data)
    end

    return Response:json(db.Task.find(id))
end

function TaskController.destroy()
    local id = tonumber(Request:param("id"))
    if not db.Task.find(id) then
        return Response:status(404):json({ error = "Task not found" })
    end

    db.Task.delete(id)
    return Response:no_content()
end

-- The engine resolves string route targets by looking for these globals.
_G.index = TaskController.index
_G.show = TaskController.show
_G.store = TaskController.store
_G.update = TaskController.update
_G.destroy = TaskController.destroy

return TaskController
```

`db.Task` resolves to the `tasks` table by convention. The optional `models/Task.lua` file is metadata for larger applications; it is not required for this example.

## 4. Register the routes

Add these lines to `scripts/routes.lua`:

```lua
Route.get("/api/tasks", "TaskController.index")
Route.get("/api/tasks/{id}", "TaskController.show")
Route.post("/api/tasks", "TaskController.store")
Route.put("/api/tasks/{id}", "TaskController.update")
Route.patch("/api/tasks/{id}", "TaskController.update")
Route.delete("/api/tasks/{id}", "TaskController.destroy")
```

Both `{id}` and `:id` are accepted in patterns. `:id` is normalized to `{id}` before the router is built.

Restart `turbine serve` if it is running. Route additions are picked up by hot reload in development, but a restart is the simplest way to be certain.

## 5. Exercise the API

Create a task:

```sh
curl -X POST http://localhost:8080/api/tasks \
  -H "Content-Type: application/json" \
  -d '{"title":"Write the docs","description":"Ship the first draft"}'
```

```json
{"id":1,"title":"Write the docs","description":"Ship the first draft","done":0,"created_at":"2026-12-07 12:00:00 +0000 UTC","updated_at":"2026-12-07 12:00:00 +0000 UTC"}
```

List tasks:

```sh
curl "http://localhost:8080/api/tasks?page=1"
```

Read, update, and delete:

```sh
curl http://localhost:8080/api/tasks/1

curl -X PATCH http://localhost:8080/api/tasks/1 \
  -H "Content-Type: application/json" \
  -d '{"done":true}'

curl -X DELETE http://localhost:8080/api/tasks/1
```

On Windows PowerShell, use `curl.exe` rather than the `curl` alias, or use `Invoke-RestMethod`.

## 6. Add an HTML page (optional)

Turbine includes the Pongo2 template engine. Add a route that renders a page. Inline route functions cannot capture locals from `routes.lua`, so require the module inside the function:

```lua
Route.get("/tasks", function()
    local db = require("db")
    local tasks = db.Task.query():orderBy("id", "DESC"):get()
    return View:render("tasks.html", { tasks = tasks })
end)
```

Create `views/tasks.html`:

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Tasks</title>
</head>
<body>
  <h1>Tasks</h1>
  <ul>
    {% for task in tasks %}
      <li>{{ task.title }}{% if task.done %} — done{% endif %}</li>
    {% endfor %}
  </ul>
</body>
</html>
```

`View:render` also injects a `csrf_token` when a session is available.

## What just happened?

- `turbine migrate` executed the Lua schema DSL and recorded the migration in the history table.
- The HTTP router matched the request and acquired a clean Lua state from the pool.
- `TaskController.lua` ran with `Request` and `Response` bound to the current request.
- `db.Task` used the query builder to execute SQL and convert rows into Lua tables.
- `Response:json` serialized the result through Go's JSON encoder.

## Next steps

- [CRUD example](tutorials/crud.md) — a complete resource with forms and validation.
- [Database module](modules/database.md) — query builder, transactions, relationships, and soft deletes.
- [Authentication](modules/auth.md) — sessions, roles, and login flows.
- [Architecture](architecture.md) — the full request and application lifecycle.
