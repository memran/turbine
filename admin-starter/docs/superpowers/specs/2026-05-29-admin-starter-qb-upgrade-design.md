# Admin-Starter: QueryBuilder Upgrade + Features

## Goal

Convert the admin-starter project from raw SQL to the Lua QueryBuilder API, and add missing features (CSRF, pagination, permission-based access control). Requires expanding the Lua-facing QueryBuilder to expose methods currently only available in Go.

## Part 1: Framework — Lua QueryBuilder API Expansion

### New methods on query proxy (`db.Table:query()`)

All existing query proxy methods (`where`, `orWhere`, `orderBy`, `limit`, `offset`, `withTrashed`, `onlyTrashed`, `get`, `first`, `count`, `exists`) remain unchanged.

**New chainable methods** (return self):

| Method | Lua signature | Go QB method |
|--------|---------------|-------------|
| `whereIn` | `qp:whereIn("role_id", {1, 2, 3})` | `qb.WhereIn(column, values)` |
| `whereNotIn` | `qp:whereNotIn("status", {"deleted"})` | `qb.WhereNotIn(column, values)` |
| `whereNull` | `qp:whereNull("deleted_at")` | `qb.WhereNull(column)` |
| `whereNotNull` | `qp:whereNotNull("deleted_at")` | `qb.WhereNotNull(column)` |
| `orWhereNull` | `qp:orWhereNull("deleted_at")` | `qb.OrWhereNull(column)` |
| `orWhereNotNull` | `qp:orWhereNotNull("deleted_at")` | `qb.OrWhereNotNull(column)` |
| `join` | `qp:join("roles r", "r.id = ru.role_id")` | `qb.Join(table, on)` |
| `leftJoin` | `qp:leftJoin("roles r", "r.id = ru.role_id")` | `qb.LeftJoin(table, on)` |
| `rightJoin` | `qp:rightJoin("roles r", "r.id = ru.role_id")` | `qb.RightJoin(table, on)` |
| `groupBy` | `qp:groupBy("role_id")` | `qb.GroupBy(columns...)` |
| `select` | `qp:select("id", "name", "email")` | `qb.Select(columns...)` |

**New terminal methods** (execute query):

| Method | Lua signature | Returns | Description |
|--------|---------------|---------|-------------|
| `update` | `qp:update({name = "NewName"})` | number (affected rows) | UPDATE with current WHERE clause |
| `delete` | `qp:delete()` | number (affected rows) | DELETE with current WHERE clause |

### New entry point: `db.Table:query()`

Returns a fresh query proxy with no filters. Enables chaining:

```lua
local qp = db.User:query():where("status", "active"):orderBy("id", "DESC")
local users = qp:get()
local count = qp:count()  -- reuses same filters
```

### Implementation

All new methods are added to `buildQueryProto()` in `turbine/lua/db_module.go`. The `applyQueryProxyToBuilder()` function is extended to handle:
- `_wheres` entries with `operator = "IN"`, `"NOT IN"`, `"IS NULL"`, `"IS NOT NULL"`
- `_joins` entries stored as `{table, on, type}`
- `_groups` entries for GROUP BY
- `_select` for column selection
- `_update` / `_delete` tables for terminal operations

The query proxy's internal state adds new fields: `_joins`, `_groups`, `_select`.

## Part 2: Admin-Starter — Seeder Conversion

`database/seeders/AdminSeeder.lua`:

```lua
-- Before (raw SQL):
execute("INSERT OR IGNORE INTO roles (name, slug, description) VALUES ('Admin', 'admin', 'Full system access')")

-- After (QueryBuilder):
db.Role:create({ name = "Admin", slug = "admin", description = "Full system access" })
```

`INSERT OR IGNORE` behavior: QueryBuilder's `create()` calls `Insert()` which does a plain INSERT (not INSERT OR IGNORE). Since this is a seeder (run once against an empty DB), `INSERT OR IGNORE` is unnecessary — the migration ensures the table exists and the seeder runs once. If re-run safety is needed, a `:query():where("slug", "admin"):exists()` check precedes insertion.

## Part 3: Admin-Starter — Controller Conversion

`controllers/AdminController.lua`:

### Replacements

| Raw SQL | QB Equivalent |
|---------|---------------|
| `db.raw("SELECT ... FROM users WHERE id = ?", id)` → `rows[1]` | `db.User.find(id)` (single row) |
| `db.raw("SELECT ... FROM users ORDER BY id DESC LIMIT 10")` | `db.User:query():orderBy("id", "DESC"):limit(10):get()` |
| `db.raw("SELECT COUNT(*) as cnt FROM users")` → `rows[1].cnt` | `db.User.count()` |
| `db.raw("UPDATE users SET ... WHERE id = ?", ...)` | `db.User.update(id, {...})` |
| `db.raw("SELECT ... FROM roles ORDER BY id")` | `db.Role:query():orderBy("id", "ASC"):get()` |
| `db.raw("SELECT key, value FROM settings")` | `db.Setting.all()` (returns `{key, value}` rows) |
| `db.raw("UPDATE settings SET value = ? WHERE key = ?", ...)` | `db.Setting:query():where("key", key):update({value = val})` |

### JOINs kept as raw SQL

Role/permission JOINs like `SELECT r.slug FROM roles r JOIN role_user ru ON ru.role_id = r.id WHERE ru.user_id = ?` stay as `db.raw()` initially. The `join()` method is exposed in the query proxy, so these CAN be migrated later — but the controller PR keeps the existing JOIN queries to minimize churn. A `loadUserRoles(userId)` preload helper wraps this.

## Part 4: Admin-Starter — CSRF Protection

### Middleware: `middleware/Csrf.lua`

- Generates a CSRF token (random hex string) on GET requests, stores in session via `Auth.user().data.csrf_token`
- On POST/PUT/DELETE requests, reads `_token` from form body or `X-CSRF-TOKEN` header, compares against session token
- Returns 403 if mismatch
- Excludes webhook routes if any

### Template changes

- `views/layouts/admin.html` — add `{% csrf_token %}` before closing `</form>` in logout and all POST forms
- `views/auth/login.html` — add `{% csrf_token %}` to login form
- `views/auth/register.html` — add `{% csrf_token %}` to register form

### View helper: `csrf_token()`

Available in preload globals — generates `<input type="hidden" name="_token" value="...">`.

## Part 5: Admin-Starter — Pagination

### Helper: `paginate(modelOrQuery, page, perPage)`

A Lua function in `scripts/preload/helpers.lua`:

```lua
function paginate(source, page, perPage)
    page = math.max(tonumber(page) or 1, 1)
    perPage = math.max(tonumber(perPage) or 20, 1)
    local total
    local data
    if type(source) == "table" and source.count then
        -- query proxy
        total = source:count()
        data = source:offset((page - 1) * perPage):limit(perPage):get()
    else
        total = #source  -- plain array
        data = source
    end
    return {
        data = data,
        total = total,
        page = page,
        perPage = perPage,
        lastPage = math.ceil(total / perPage),
    }
end
```

Usage in `Admin.users`:
```lua
local page = Request:query("page") or 1
local qp = db.User:query():orderBy("id", "DESC")
local result = paginate(qp, page, 15)
```

Template renders prev/next links.

### Template: `views/admin/users.html`

Add pagination controls at bottom (prev/next page links with `?page=N`).

## Part 6: Admin-Starter — Permission-Based Access Control

### Current state

`middleware/AdminRole.lua` checks `Auth.hasRole("admin")` — binary admin-or-not access.

### New approach

Add permission checks directly in controller functions using a `requirePermission(slug)` helper:

```lua
function Admin.edit_user()
    requirePermission("users.update")
    -- ...
end
```

### Helper: `requirePermission(slug)`

Queries the permission_role and role_user join tables to check if the current user's roles have the given permission slug. Returns 403 if not.

Permission-to-role mapping is already seeded:
- Admin role (id=1) has all 6 permissions
- Editor role (id=2) has `users.read` only
- User role (id=3) has none

Controller permission map:
| Controller method | Permission slug |
|------------------|-----------------|
| `Admin.dashboard` | (none — always accessible if logged in) |
| `Admin.users` | `users.read` |
| `Admin.edit_user` (GET) | `users.read` |
| `Admin.update_user` (POST) | `users.update` + fix missing `requireAuth()` |
| `Admin.roles` | `roles.manage` |
| `Admin.settings` (GET) | `settings.manage` |
| `Admin.update_settings` (POST) | `settings.manage` |

## Part 7: Soft Deletes

No additional work needed — the model proxy already supports soft deletes via `withTrashed()`, `onlyTrashed()`, `forceDelete()`, `restore()`. The `deleted_at` column would need to be added to the users migration to enable soft deletes, but this is out of scope for the current work.

## Files Changed

### Framework (`turbine/lua/db_module.go`)
- `buildQueryProto()` — add whereIn, whereNotIn, whereNull, whereNotNull, orWhereNull, orWhereNotNull, join, leftJoin, rightJoin, groupBy, select, update, delete methods
- `query proxy state` — add `_joins`, `_groups`, `_select` fields
- `applyQueryProxyToBuilder()` — handle new where operators, joins, groups, select, update, delete

### Admin-Starter
- `database/seeders/AdminSeeder.lua` — convert to model methods
- `controllers/AdminController.lua` — convert to QB, add permission checks, add `requireAuth()` to `update_user`
- `scripts/preload/helpers.lua` — add `paginate()`, `requirePermission()`, `loadUserRoles()`, `csrf_token()` helpers
- `scripts/routes.lua` — add CSRF middleware to POST routes
- `middleware/Csrf.lua` — new file
- `views/admin/users.html` — add pagination controls
- `views/layouts/admin.html` — add `{{ csrf_token() }}` to forms
- `views/auth/login.html` — add `{{ csrf_token() }}` to form
- `views/auth/register.html` — add `{{ csrf_token() }}` to form
