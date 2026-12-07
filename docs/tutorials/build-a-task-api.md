# Build a Task API

This tutorial builds a small multi-user task API with session authentication, ownership checks, pagination, and an event. It assumes you have completed the [Quick Start](../quick-start.md) or are comfortable with routes, controllers, and migrations.

## 1. Create the project

```sh
turbine init taskapi
cd taskapi
turbine migrate
```

The scaffold creates the `users` table and a session-backed auth flow. Check `turbine.yml` and make sure `session.driver` is `cookie` (the default):

```yaml
session:
  driver: cookie
  same_site: lax
  secure: false
```

Set a real secret before production. For local development the generated secret is enough:

```sh
turbine key gen
```

## 2. Add the tasks table

Create `database/migrations/<timestamp>_create_tasks_table.lua`:

```lua
return {
    name = "create_tasks_table",

    up = function(schema)
        schema:create("tasks", function(t)
            t:id()
            t:integer("user_id")
            t:index()
            t:foreign("users")
            t:references("id")
            t:onDelete("cascade")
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

`t:index()` applies to the current column (`user_id`). `t:foreign("users")` starts the foreign key and `t:references("id")` completes it; `t:onDelete("cascade")` removes a user's tasks when the user is deleted.

Apply it:

```sh
turbine migrate
```

## 3. Add an auth middleware

The scaffolded `middleware/Auth.lua` only checks for a bearer token. For a session-backed API, create `middleware/RequireAuth.lua`:

```lua
local RequireAuth = {}

function RequireAuth.handle()
    if not Auth.check() then
        return Response:status(401):json({ error = "Authentication required" })
    end
end

return RequireAuth
```

Returning a `Response` short-circuits the request. Returning `nil` lets it continue.

## 4. Write the controller

Create `controllers/TaskController.lua`:

```lua
local db = require("db")

local TaskController = {}

local function userID()
    local user = Auth.user()
    if not user then
        return nil
    end
    return tonumber(user.id)
end

local function findOwnedTask(id)
    local uid = userID()
    if not uid then
        return nil, Response:status(401):json({ error = "Authentication required" })
    end

    local task = db.Task.query()
        :where("id", id)
        :where("user_id", uid)
        :first()

    if not task then
        return nil, Response:status(404):json({ error = "Task not found" })
    end

    return task
end

function TaskController.index()
    local uid = userID()
    if not uid then
        return Response:status(401):json({ error = "Authentication required" })
    end

    local page = math.max(tonumber(Request:query("page")) or 1, 1)
    local perPage = math.min(math.max(tonumber(Request:query("per_page")) or 20, 1), 100)
    local status = Request:query("status")

    local query = db.Task.query():where("user_id", uid)

    if status == "open" then
        query:where("done", false)
    elseif status == "done" then
        query:where("done", true)
    end

    local total = query:count()
    local tasks = query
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
    local task, err = findOwnedTask(id)
    if err then
        return err
    end
    return Response:json(task)
end

function TaskController.store()
    local uid = userID()
    if not uid then
        return Response:status(401):json({ error = "Authentication required" })
    end

    local title = Request:input("title")
    local description = Request:input("description")

    if title == "" then
        return Response:status(422):json({ error = "title is required" })
    end

    local task = db.Task.create({
        user_id = uid,
        title = title,
        description = description,
        done = false,
    })

    Event.fire("task.created", {
        id = task.id,
        user_id = uid,
        title = task.title,
    })

    return Response:status(201):json(task)
end

function TaskController.update()
    local id = tonumber(Request:param("id"))
    local task, err = findOwnedTask(id)
    if err then
        return err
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
    local task, err = findOwnedTask(id)
    if err then
        return err
    end

    db.Task.delete(id)
    return Response:no_content()
end

_G.index = TaskController.index
_G.show = TaskController.show
_G.store = TaskController.store
_G.update = TaskController.update
_G.destroy = TaskController.destroy

return TaskController
```

## 5. Add the routes

In `scripts/routes.lua`:

```lua
Route.post("/api/register", function()
    local name = Request:input("name")
    local email = Request:input("email")
    local password = Request:input("password")

    if name == "" or email == "" or password == "" then
        return Response:status(422):json({ error = "name, email, and password are required" })
    end

    local ok, err = Auth.register(name, email, password)
    if not ok then
        return Response:status(422):json({ error = err })
    end

    return Response:status(201):json({ registered = true })
end)

Route.post("/api/login", function()
    local email = Request:input("email")
    local password = Request:input("password")

    local user = Auth.login(email, password)
    if not user then
        return Response:status(401):json({ error = "Invalid email or password" })
    end

    return Response:json({ user = Auth.user() })
end)

Route.post("/api/logout", function()
    Auth.logout()
    return Response:no_content()
end)

Route.get("/api/tasks", "TaskController.index", "RequireAuth")
Route.get("/api/tasks/{id}", "TaskController.show", "RequireAuth")
Route.post("/api/tasks", "TaskController.store", "RequireAuth")
Route.put("/api/tasks/{id}", "TaskController.update", "RequireAuth")
Route.patch("/api/tasks/{id}", "TaskController.update", "RequireAuth")
Route.delete("/api/tasks/{id}", "TaskController.destroy", "RequireAuth")
```

The last argument on each route is the middleware name. The engine resolves `RequireAuth` to `middleware/RequireAuth.lua` and calls its `handle()`.

## 6. Add an event listener

Create `events/TaskCreated.lua`:

```lua
local TaskCreated = {}

TaskCreated.event = "task.created"
TaskCreated.description = "Log newly created tasks"

function TaskCreated.handle(payload)
    Log.info("task created", {
        id = payload.id,
        user_id = payload.user_id,
        title = payload.title,
    })
end

return TaskCreated
```

Listener files are discovered from `events/` at startup. A file becomes a listener when it returns a table with `event` and `handle`. `Event.fire` also accepts an inline listener:

```lua
Event.listen("task.created", function(payload)
    Log.info("inline listener", { id = payload.id })
end)
```

## 7. Run and test

```sh
turbine serve
```

Register a user:

```sh
curl -c cookies.txt -X POST http://localhost:8080/api/register \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice","email":"alice@example.com","password":"secret123"}'
```

Log in and store the session cookie:

```sh
curl -c cookies.txt -X POST http://localhost:8080/api/login \
  -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","password":"secret123"}'
```

Create and list tasks:

```sh
curl -b cookies.txt -X POST http://localhost:8080/api/tasks \
  -H "Content-Type: application/json" \
  -d '{"title":"Ship the API","description":"Deploy the first version"}'

curl -b cookies.txt "http://localhost:8080/api/tasks?status=open&page=1"
```

Update and delete:

```sh
curl -b cookies.txt -X PATCH http://localhost:8080/api/tasks/1 \
  -H "Content-Type: application/json" \
  -d '{"done":true}'

curl -b cookies.txt -X DELETE http://localhost:8080/api/tasks/1
```

Requests without the session cookie should return `401`. Requests for another user's task should return `404` because the query includes `user_id`.

## 8. What to change for production

- Set `JWT_SECRET` to a strong value and use HTTPS.
- Set `session.secure: true` and an appropriate `session.same_site`.
- Add rate limiting and CSRF protection for cookie-based browser forms.
- Replace the `RequireAuth` middleware with your full authorization policy.
- Move long-running work to a queue job and run `turbine queue work`.
- Add database indexes for the query patterns you actually use.

## Next steps

- [CRUD example](crud.md) — a compact resource implementation.
- [Auth module](../modules/auth.md) — session, JWT, and role APIs.
- [Queue module](../modules/queue.md) — background jobs and workers.
- [Events module](../modules/events.md) — event and listener discovery.
