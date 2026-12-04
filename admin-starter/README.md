# Admin Starter

A TailwindCSS admin panel with RBAC, built on **Turbine Framework**.

## Quick Start

```bash
cd admin-starter
..\turbine.exe migrate
..\turbine.exe seed AdminSeeder
..\turbine.exe serve
```

Login: `admin@admin.com` / `password`

## Routes

Defined in `scripts/routes.lua`. All HTTP methods:

```lua
Route.get("/path", handler [, middleware])
Route.post("/path", handler [, middleware])
Route.put("/path", handler [, middleware])
Route.patch("/path", handler [, middleware])
Route.delete("/path", handler [, middleware])
```

Two handler styles:

- **Inline**: `Route.get("/path", function() ... end)`
- **Controller string**: `Route.get("/path", "AdminController.dashboard")` — resolves `scripts/AdminController.lua` + `_G.dashboard`
- **Middleware**: appended after handler — `Route.post("/path", handler, "Csrf")` — resolves `middleware/Csrf.lua` + calls its `handle()`
- **Path params**: `Route.get("/admin/users/{id}/edit")` — read via `Request:param("id")`

## Auth API

```lua
Auth.check()                          -- boolean, is logged in
Auth.user()                           -- table { id, email, roles = {"admin", ...} } or nil
Auth.hasRole("admin")                 -- boolean
Auth.attempt("email", "password")     -- boolean, login
Auth.register("name", "email", "pw")  -- ok, err
Auth.logout()                         -- clear session
```

Helper pattern (`scripts/preload/auth.lua`):

```lua
function requireAuth()
    if not Auth.check() then return nil end
    return Auth.user()
end
```

## Request API

```lua
Request:query("page")         -- GET query param (string or nil)
Request:input("email")        -- POST form body (string or nil)
Request:param("id")           -- URL path param {id}
Request.method               -- "GET", "POST", etc.
Request.headers["X-CSRF-TOKEN"] -- request header (string or nil)
```

## Response API

```lua
Response:redirect("/login")                          -- 302 redirect
Response:status(403):json({ error = "..." })         -- 403 JSON
Response:status(403):html("Missing CSRF token")      -- 403 HTML
```

## View / Template API

```lua
View:render("auth/login.html", {
    app_name = "Admin Starter",
    error = "message",       -- nil if no error
    registered = "message",  -- nil if not registered
})
```

Templates are Pongo2 (Django/Jinja2-like). Template variables are passed from the Lua table above.

**Template syntax:**

```
{{ variable }}
{{ variable|safe }}           -- raw HTML (no escaping)
{{ variable|join:", " }}      -- array join
{{ variable|length }}         -- array length

{% block name %}...{% endblock %}
{% extends "layouts/admin.html" %}
{% if condition %}...{% elif condition %}...{% else %}...{% endif %}
{% for item in collection %}...{{ forloop.Last }}...{% endfor %}
```

**Available template variables** (auto-injected on every `View:render` call):
- `{{ csrf_token|safe }}` — CSRF hidden `<input>` tag (from session)

## Session API

```lua
Session:get("key")             -- value or nil
Session:set("key", value)      -- stores in session metadata
Session:forget("key")          -- removes from session metadata
```

## Database ORM

Models are auto-resolved from table names (singular, PascalCase). Given table `users`, model is `db.User`.

### Model methods (immediate return)

```lua
db.User.create({ name = "a", email = "b" })  -- insert, returns record
db.User.find(id)                               -- find by primary key, returns record or nil
db.User.count()                                -- integer
db.User.all()                                  -- table of all records
db.User.update(id, { name = "new" })           -- update by primary key
```

### Query Builder (chainable, terminal method returns result)

```lua
db.User:query()
    :select("id", "name", "email", "created_at")
    :where("key", "value")          -- WHERE key = ?
    :orderBy("id", "DESC")          -- ORDER BY
    :limit(10)                       -- LIMIT
    :offset(20)                      -- OFFSET
    :get()                           -- execute, return table of records
    :first()                         -- first record or nil
    :count()                         -- count of matched rows
    :update({ name = "new" })        -- update matched rows
```

Advanced chainable methods:

```lua
:whereIn("col", {1,2,3})
:whereNotIn("col", {1,2,3})
:whereNull("col")
:whereNotNull("col")
:orWhereNull("col")
:orWhereNotNull("col")
:join("other_table", "lhs = rhs")
:leftJoin("other_table", "lhs = rhs")
:rightJoin("other_table", "lhs = rhs")
:groupBy("col1", "col2")
```

### Raw SQL (for complex joins/aggregates not yet covered by QB)

```lua
db.raw("SELECT COUNT(*) as cnt FROM users WHERE date(created_at) = date('now')")
db.raw("SELECT r.slug FROM roles r JOIN role_user ru ON ru.role_id = r.id WHERE ru.user_id = ?", tostring(userId))
```

`db.raw()` with `?` placeholders passes positional args for parameter binding. Returns a Lua array-table of row-tables (each row is a `{ col = value }` map).

## Middleware Pattern

Middleware files in `middleware/` return a table with a `handle()` function:

```lua
-- middleware/Csrf.lua
return {
    handle = function()
        local token = Request:input("_token")
        if token == nil or token == "" then
            token = Request.headers["X-CSRF-TOKEN"]
        end
        if not token then
            return Response:status(403):html("Missing CSRF token")
        end
        local expected = Session:get("csrf_token")
        if not expected or token ~= expected then
            return Response:status(403):html("Invalid CSRF token")
        end
    end
}
```

If `handle()` returns a Response (non-nil), the route handler is skipped. If it returns nil, execution continues.

## Migrations

Files in `database/migrations/` named with numeric prefixes:

```lua
schema:create("users", function(table)
    table:id()                                    -- auto-increment PK
    table:string("email"):unique()                -- VARCHAR with unique constraint
    table:string("name")
    table:boolean("active"):default(true)          -- BOOLEAN with default
    table:text("description"):nullable()           -- TEXT allowing NULL
    table:integer("foreign_key_id")                -- INTEGER
    table:timestamps()                             -- created_at, updated_at
end)

schema:drop("users")                               -- rollback
```

## Seeders

Files in `database/seeders/`. Run via `..\turbine.exe seed SeederName`.

```lua
db.Role:create({ name = "Admin", slug = "admin", description = "Full access" })
db.User:create({ name = "Admin", email = "admin@admin.com", password = Auth.bcrypt("password") })
db.RoleUser:create({ user_id = 1, role_id = 1 })
db.Permission:create({ name = "View Users", slug = "users.read", description = "Can view users" })
```

## Preload Scripts

Files in `scripts/preload/` are loaded before routes. Define global helper functions:

```lua
-- scripts/preload/helpers.lua

function paginate(source, page, perPage)    -- query proxy or table
    total = source:count()
    data = source:offset(n):limit(n):get()
    return { data, total, page, perPage, lastPage = ceil(total/perPage) }
end

function loadUserRoles(userId)
    return db.raw("SELECT r.slug FROM roles r JOIN role_user ru ON ru.role_id = r.id WHERE ru.user_id = ?", userId)
end
```

## Config (`turbine.yml`)

```yaml
app:
  name: "Admin Starter"
  port: 8080
database:
  driver: sqlite
  dsn: "admin.db"
  migrations_dir: "database/migrations"
lua:
  path: "scripts"
session:
  driver: cookie
  jwt_secret: "<32-hex-chars>"
```

## Tech Stack

| Layer | Technology |
|-------|-----------|
| Language | Go (Chi router, Pongo2 templates, gopher-lua, bcrypt) |
| Scripting | Lua 5.1 via gopher-lua |
| Templates | Pongo2 (Django/Jinja2 syntax) |
| CSS | TailwindCSS v3 (npm/postcss build) |
| Database | SQLite |
| Sessions | Cookie-based JWT |
