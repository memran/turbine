# Admin Starter — Turbine Framework

A TailwindCSS admin panel with RBAC. This file documents the project for coding agents.

## Quick Start

```bash
cd admin-starter
..\turbine.exe migrate
..\turbine.exe seed AdminSeeder
..\turbine.exe serve
```

Login: `admin@admin.com` / `password`

## Project Structure

| Path | Purpose |
|------|---------|
| `turbine.yml` | Config (SQLite, cookie sessions, memory queue) |
| `scripts/routes.lua` | All route definitions |
| `scripts/preload/` | Auto-loaded helpers (globals, auth, helpers) |
| `controllers/AdminController.lua` | 7 admin handlers, exports via `_G.fn = Admin.fn` |
| `middleware/Csrf.lua` | CSRF token validation for POST routes |
| `middleware/AdminAuth.lua` | Auth check, redirects to `/login` |
| `middleware/AdminRole.lua` | Admin role check, returns 403 |
| `database/migrations/001-006` | Tables: users, roles, permissions, role_user, permission_role, settings |
| `database/seeders/AdminSeeder.lua` | Seeds admin user, 3 roles, 6 permissions, join tables, settings |
| `views/` | Pongo2 templates (layout, auth/, admin/) |
| `src/css/app.css` | TailwindCSS entry point |
| `public/css/app.css` | Built CSS (`npm run build`) |

## API Quick Reference

See `README.md` for the full reference. Here are the core patterns used in this project:

### Route → Controller resolution

`scripts/routes.lua` → string route → `scripts/AdminController.lua` + `_G.functionName`:

```lua
-- Route definition (routes.lua)
Route.get("/admin/users", "AdminController.users")

-- Exported handler (AdminController.lua)
_G.users = Admin.users

-- Controller function (AdminController.lua)
function Admin.users()
    local user = requireAuth()
    requirePermission("users.read")
    local qp = db.User:query():orderBy("id", "DESC")
    local result = paginate(qp, page, perPage)
    return View:render("admin/users.html", { user = user, users = result.data })
end
```

### Route → inline handler

```lua
Route.get("/login", function()
    return View:render("auth/login.html", { app_name = "Admin Starter" })
end)
```

### Route with middleware

```lua
Route.post("/login", function()
    -- handler
end, "Csrf")
-- "Csrf" resolves middleware/Csrf.lua, calls its handle()
```

### RBAC permission check

Controllers call `requirePermission("slug")` which:
1. Gets `Auth.user().roles` (role slugs from session)
2. For each role, queries `permission_role` join
3. Returns 403 if none of the user's roles have the permission

### CSRF flow

1. Template calls `{{ csrf_token|safe }}` — injected auto by `View:render` from session
2. Form POST includes `<input type="hidden" name="_token" value="...">`
3. Csrf middleware validates against `Session:get("csrf_token")`

## RBAC Schema

- `roles` — name, slug, description (admin, editor, user)
- `permissions` — name, slug, description (users.read/create/update/delete, roles.manage, settings.manage)
- `role_user` — user_id, role_id
- `permission_role` — permission_id, role_id
- Admin role (id=1) gets all 6 permissions; editor (id=2) gets `users.read` only; user (id=3) gets none

## Key Conventions

1. **Controller pattern**: Lua functions exported via `_G.name = Controller.name` for string-route resolution
2. **Middleware pattern**: Files return `{ handle = function() ... end }` — return a Response to block, nil to pass
3. **Query chaining**: Terminal methods (`get()`, `first()`, `count()`, `update()`) execute the query; non-terminal methods (`where()`, `orderBy()`) return the proxy for chaining
4. **CSRF token**: Auto-injected into every `View:render()` call as `csrf_token` variable from session metadata
5. **Pagination**: `paginate(queryProxy, page, perPage)` calls `:count()`, `:offset()`, `:limit()`, `:get()` on the proxy
6. **Raw SQL for joins**: Complex JOIN queries use `db.raw()`; simple WHERE-based queries use the Query Builder
7. **Template variable injection**: `View:render` automatically adds `csrf_token` from session; all other variables must be passed explicitly
8. **Anonymous sessions**: The framework creates a session for every visitor (needed for CSRF on login/register pages)

## Known Limitations

- No TailwindCSS JIT rebuild in dev (manual `npm run build` after template changes)
- Register flow defaults to `user` role — admin must assign roles via edit user page
- Permission checks are eager (query per role) — a cached helper would be more efficient for large RBAC trees
- Soft deletes not implemented
