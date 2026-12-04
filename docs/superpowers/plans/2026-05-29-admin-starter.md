# Admin Starter Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a standalone admin starter project (`admin-starter/`) with TailwindCSS, RBAC authentication, and full CRUD admin panel powered by the Turbine framework.

**Architecture:** The admin-starter is a self-contained project folder with its own config, views, controllers, middleware, migrations, and seeders. It depends on the Turbine framework binary (Go engine at `turbine/`). Framework Go code (Auth.attempt/register) is modified to support role-based sessions from the DB. All UI uses TailwindCSS via CSS build pipeline. Templates use Pongo2.

**Tech Stack:** Turbine Go framework, gopher-lua, Pongo2 templates, TailwindCSS v3 (npm + postcss), SQLite, bcrypt, JWT cookie sessions.

---

## File Structure

**New project: `admin-starter/`**
```
admin-starter/
├── package.json
├── tailwind.config.js
├── postcss.config.js
├── src/css/app.css
├── turbine.yml
├── scripts/
│   └── routes.lua
├── controllers/
│   └── AdminController.lua
├── middleware/
│   ├── AdminAuth.lua
│   └── AdminRole.lua
├── views/
│   ├── layouts/
│   │   └── admin.html
│   ├── admin/
│   │   ├── dashboard.html
│   │   ├── users.html
│   │   ├── users_create.html
│   │   ├── users_edit.html
│   │   ├── roles.html
│   │   └── settings.html
│   └── auth/
│       ├── login.html
│       └── register.html
├── database/
│   ├── migrations/
│   │   ├── 001_create_users_table.lua
│   │   ├── 002_create_roles_table.lua
│   │   ├── 003_create_permissions_table.lua
│   │   ├── 004_create_role_user_table.lua
│   │   ├── 005_create_permission_role_table.lua
│   │   └── 006_create_settings_table.lua
│   └── seeders/
│       └── AdminSeeder.lua
└── public/
    └── css/       # compiled TailwindCSS output
```

**Modified framework files:**
- `turbine/lua/globals.go` — Auth.attempt (query roles from DB), Auth.register (assign default role), new Auth.hasRole

---

### Task 1: Scaffold admin-starter directory structure

**Files:** Create directories only

- [ ] **Step 1: Create all directories**

```bash
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\scripts" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\controllers" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\midlleware" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\views\layouts" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\views\admin" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\views\auth" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\database\migrations" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\database\seeders" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\public\css" -Force
New-Item -ItemType Directory -Path "F:\turbine-framework\admin-starter\src\css" -Force
```

---

### Task 2: Set up TailwindCSS (Node/NPM build pipeline)

**Files:** Create `admin-starter/package.json`, `tailwind.config.js`, `postcss.config.js`, `src/css/app.css`

- [ ] **Step 1: Create package.json**

```json
{
  "name": "admin-starter",
  "private": true,
  "scripts": {
    "dev": "tailwindcss -i ./src/css/app.css -o ./public/css/app.css --watch",
    "build": "tailwindcss -i ./src/css/app.css -o ./public/css/app.css --minify"
  },
  "devDependencies": {
    "tailwindcss": "^3.4.0",
    "postcss": "^8.4.0",
    "autoprefixer": "^10.4.0"
  }
}
```

- [ ] **Step 2: Create tailwind.config.js**

```js
/** @type {import('tailwindcss').Config} */
module.exports = {
  content: ["./views/**/*.html", "./scripts/**/*.lua"],
  theme: {
    extend: {
      colors: {
        primary: {
          50: '#eff6ff', 100: '#dbeafe', 200: '#bfdbfe', 300: '#93c5fd',
          400: '#60a5fa', 500: '#3b82f6', 600: '#2563eb', 700: '#1d4ed8',
          800: '#1e40af', 900: '#1e3a8a',
        },
      },
    },
  },
  plugins: [],
}
```

- [ ] **Step 3: Create postcss.config.js**

```js
module.exports = {
  plugins: {
    tailwindcss: {},
    autoprefixer: {},
  },
}
```

- [ ] **Step 4: Create src/css/app.css**

```css
@tailwind base;
@tailwind components;
@tailwind utilities;
```

- [ ] **Step 5: Install dependencies**

Run: `cd F:\turbine-framework\admin-starter && npm install`
Expected: Creates `node_modules/`, `package-lock.json`

- [ ] **Step 6: Build initial CSS**

Run: `cd F:\turbine-framework\admin-starter && npm run build`
Expected: Creates `public/css/app.css` with TailwindCSS output

---

### Task 3: Create turbine.yml config

**Files:** Create `admin-starter/turbine.yml`

- [ ] **Step 1: Write config**

```yaml
app:
  name: Admin Starter
  env: development
  port: 8080
  debug: true

database:
  driver: sqlite
  dsn: admin.db
  pool_size: 0
  migrations_dir: database/migrations

lua:
  path: scripts
  pool_size: 0

queue:
  driver: memory
  concurrency: 5
  retry: 3

session:
  driver: cookie
  jwt_secret: admin-starter-secret-key-change-in-production
```

---

### Task 4: Create database migrations

**Files:** Create 6 Lua migration files in `admin-starter/database/migrations/`

- [ ] **Step 1: Create 001_create_users_table.lua**

```lua
return {
    name = "create_users_table",
    up = function(schema)
        schema:create("users", function(table)
            table:id()
            table:string("name")
            table:string("email"):unique()
            table:string("password")
            table:boolean("active"):default(true)
            table:timestamps()
        end)
    end,
    down = function(schema)
        schema:drop("users")
    end
}
```

- [ ] **Step 2: Create 002_create_roles_table.lua**

```lua
return {
    name = "create_roles_table",
    up = function(schema)
        schema:create("roles", function(table)
            table:id()
            table:string("name")
            table:string("slug"):unique()
            table:text("description"):nullable()
            table:timestamps()
        end)
    end,
    down = function(schema)
        schema:drop("roles")
    end
}
```

- [ ] **Step 3: Create 003_create_permissions_table.lua**

```lua
return {
    name = "create_permissions_table",
    up = function(schema)
        schema:create("permissions", function(table)
            table:id()
            table:string("name")
            table:string("slug"):unique()
            table:text("description"):nullable()
            table:timestamps()
        end)
    end,
    down = function(schema)
        schema:drop("permissions")
    end
}
```

- [ ] **Step 4: Create 004_create_role_user_table.lua**

```lua
return {
    name = "create_role_user_table",
    up = function(schema)
        schema:create("role_user", function(table)
            table:integer("user_id")
            table:integer("role_id")
        end)
    end,
    down = function(schema)
        schema:drop("role_user")
    end
}
```

- [ ] **Step 5: Create 005_create_permission_role_table.lua**

```lua
return {
    name = "create_permission_role_table",
    up = function(schema)
        schema:create("permission_role", function(table)
            table:integer("permission_id")
            table:integer("role_id")
        end)
    end,
    down = function(schema)
        schema:drop("permission_role")
    end
}
```

- [ ] **Step 6: Create 006_create_settings_table.lua**

```lua
return {
    name = "create_settings_table",
    up = function(schema)
        schema:create("settings", function(table)
            table:id()
            table:string("key"):unique()
            table:text("value")
            table:timestamps()
        end)
    end,
    down = function(schema)
        schema:drop("settings")
    end
}
```

---

### Task 5: Modify Go framework — Auth.attempt to query roles from DB

**Files:** Modify `turbine/lua/globals.go` lines 593-620

Currently `Auth.attempt` hardcodes `[]string{"user"}` roles. Change it to query roles from the `role_user` + `roles` join.

- [ ] **Step 1: Modify the attempt function in globals.go**

Replace lines 593-620 with:

```go
tbl.RawSetString("attempt", ls.NewFunction(func(ls *lua.LState) int {
    email := ls.CheckString(1)
    password := ls.CheckString(2)
    if deps.Auth == nil || deps.DB == nil {
        ls.Push(lua.LBool(false))
        return 1
    }
    var userID, userEmail, hashedPw string
    err := deps.DB.QueryRow("SELECT id, email, password FROM users WHERE email = ?", email).
        Scan(&userID, &userEmail, &hashedPw)
    if err != nil {
        ls.Push(lua.LBool(false))
        return 1
    }
    if err := bcrypt.CompareHashAndPassword([]byte(hashedPw), []byte(password)); err != nil {
        ls.Push(lua.LBool(false))
        return 1
    }
    // Query roles from DB
    roleRows, err := deps.DB.Query(
        "SELECT r.slug FROM roles r JOIN role_user ru ON ru.role_id = r.id WHERE ru.user_id = ?",
        userID,
    )
    var roles []string
    if err == nil {
        defer roleRows.Close()
        for roleRows.Next() {
            var slug string
            roleRows.Scan(&slug)
            roles = append(roles, slug)
        }
    }
    if len(roles) == 0 {
        roles = []string{"user"}
    }
    session, token, err := deps.Auth.CreateSession(userID, userEmail, roles)
    if err != nil {
        ls.Push(lua.LBool(false))
        return 1
    }
    storeSession(ls, token, session)
    markSessionDirty(ls)
    ls.Push(lua.LBool(true))
    return 1
}))
```

- [ ] **Step 2: Verify the build compiles**

Run: `Set-Location F:\turbine-framework; go build .\cmd\turbine\ 2>&1`
Expected: No errors

---

### Task 6: Modify Go framework — Auth.register to assign default role

**Files:** Modify `turbine/lua/globals.go` lines 571-591

Currently `Auth.register` only inserts a user. Add default "User" role assignment via `role_user` table.

- [ ] **Step 1: Modify the register function in globals.go**

Replace lines 571-591 with:

```go
tbl.RawSetString("register", ls.NewFunction(func(ls *lua.LState) int {
    name := ls.CheckString(1)
    email := ls.CheckString(2)
    password := ls.CheckString(3)
    if deps.DB == nil {
        ls.Push(lua.LBool(false))
        ls.Push(lua.LString("Database not available"))
        return 2
    }
    var count int
    err := deps.DB.QueryRow("SELECT COUNT(*) FROM users WHERE email = ?", email).Scan(&count)
    if err == nil && count > 0 {
        ls.Push(lua.LBool(false))
        ls.Push(lua.LString("Email already registered"))
        return 2
    }
    hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
    if err != nil {
        ls.Push(lua.LBool(false))
        ls.Push(lua.LString("Failed to hash password"))
        return 2
    }
    res, err := deps.DB.Exec("INSERT INTO users (name, email, password) VALUES (?, ?, ?)", name, email, string(hash))
    if err != nil {
        ls.Push(lua.LBool(false))
        ls.Push(lua.LString("Registration failed"))
        return 2
    }
    // Assign default "user" role
    userID, _ := res.LastInsertId()
    if userID > 0 {
        deps.DB.Exec("INSERT INTO role_user (user_id, role_id) SELECT ?, id FROM roles WHERE slug = 'user'", userID)
    }
    ls.Push(lua.LBool(true))
    ls.Push(lua.LNil)
    return 2
}))
```

- [ ] **Step 2: Verify the build compiles**

Run: `Set-Location F:\turbine-framework; go build .\cmd\turbine\ 2>&1`
Expected: No errors

---

### Task 7: Add Auth.hasRole method

**Files:** Modify `turbine/lua/globals.go` — add `hasRole` method to auth table after the existing methods (after `tbl.RawSetString("login", ...)` block, before the return)

- [ ] **Step 1: Add hasRole method**

Find the `return tbl` line at the end of `buildAuthGlobal` (around line 630). Add before it:

```go
tbl.RawSetString("hasRole", ls.NewFunction(func(ls *lua.LState) int {
    slug := ls.CheckString(1)
    session, _ := getSession(ls)
    if session == nil {
        ls.Push(lua.LBool(false))
        return 1
    }
    for _, r := range session.Roles {
        if r == slug {
            ls.Push(lua.LBool(true))
            return 1
        }
    }
    ls.Push(lua.LBool(false))
    return 1
}))
```

- [ ] **Step 2: Verify the build compiles**

Run: `Set-Location F:\turbine-framework; go build .\cmd\turbine\ 2>&1`
Expected: No errors

---

### Task 8: Create database seeder

**Files:** Create `admin-starter/database/seeders/AdminSeeder.lua`

- [ ] **Step 1: Create seeder**

```lua
-- Admin Seeder
-- Creates: admin user, roles, permissions, default settings

local function execute()
    -- Roles
    DB.exec("INSERT OR IGNORE INTO roles (name, slug, description) VALUES ('Admin', 'admin', 'Full system access')")
    DB.exec("INSERT OR IGNORE INTO roles (name, slug, description) VALUES ('Editor', 'editor', 'Can manage content')")
    DB.exec("INSERT OR IGNORE INTO roles (name, slug, description) VALUES ('User', 'user', 'Basic access')")

    -- Permissions
    DB.exec("INSERT OR IGNORE INTO permissions (name, slug, description) VALUES ('View Users', 'users.read', 'Can view user list')")
    DB.exec("INSERT OR IGNORE INTO permissions (name, slug, description) VALUES ('Create Users', 'users.create', 'Can create users')")
    DB.exec("INSERT OR IGNORE INTO permissions (name, slug, description) VALUES ('Edit Users', 'users.update', 'Can edit users')")
    DB.exec("INSERT OR IGNORE INTO permissions (name, slug, description) VALUES ('Delete Users', 'users.delete', 'Can delete users')")
    DB.exec("INSERT OR IGNORE INTO permissions (name, slug, description) VALUES ('Manage Roles', 'roles.manage', 'Can manage roles')")
    DB.exec("INSERT OR IGNORE INTO permissions (name, slug, description) VALUES ('Manage Settings', 'settings.manage', 'Can manage settings')")

    -- Assign permissions to admin role
    for _, permSlug in ipairs({ "users.read", "users.create", "users.update", "users.delete", "roles.manage", "settings.manage" }) do
        DB.exec("INSERT OR IGNORE INTO permission_role (permission_id, role_id) SELECT p.id, r.id FROM permissions p, roles r WHERE p.slug = ? AND r.slug = 'admin'", permSlug)
    end

    -- Assign content permissions to editor
    for _, permSlug in ipairs({ "users.read" }) do
        DB.exec("INSERT OR IGNORE INTO permission_role (permission_id, role_id) SELECT p.id, r.id FROM permissions p, roles r WHERE p.slug = ? AND r.slug = 'editor'", permSlug)
    end

    -- Create admin user (password: "password")
    local hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
    DB.exec("INSERT OR IGNORE INTO users (name, email, password) VALUES ('Admin', 'admin@admin.com', ?)", hash)

    -- Assign admin role to admin user
    DB.exec("INSERT OR IGNORE INTO role_user (user_id, role_id) SELECT u.id, r.id FROM users u, roles r WHERE u.email = 'admin@admin.com' AND r.slug = 'admin'")

    -- Default settings
    DB.exec("INSERT OR IGNORE INTO settings (key, value) VALUES ('app_name', 'Admin Starter')")
    DB.exec("INSERT OR IGNORE INTO settings (key, value) VALUES ('app_description', 'A Turbine Framework admin panel')")
end
```

---

### Task 9: Create middleware

**Files:** Create `admin-starter/middleware/AdminAuth.lua` and `admin-starter/middleware/AdminRole.lua`

- [ ] **Step 1: Create AdminAuth.lua**

```lua
-- AdminAuth Middleware
-- Checks the user is authenticated, redirects to /login if not

local AdminAuth = {}

function AdminAuth.handle()
    if not Auth.check() then
        return Response:redirect("/login")
    end
end

return AdminAuth
```

- [ ] **Step 2: Create AdminRole.lua**

```lua
-- AdminRole Middleware
-- Checks the user has the required role (default: "admin")
-- Usage: Route.group("AdminRole(admin)", ...) or Route.group("AdminRole(editor)", ...)

local AdminRole = {}

function AdminRole.handle()
    if not Auth.hasRole("admin") then
        return Response:status(403):json({ error = "Forbidden: admin role required" })
    end
end

return AdminRole
```

---

### Task 10: Create admin layout

**Files:** Create `admin-starter/views/layouts/admin.html`

- [ ] **Step 1: Create admin.html layout**

```html
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{% block title %}Dashboard{% endblock %} — {{ app_name }}</title>
    <link rel="stylesheet" href="/css/app.css">
</head>
<body class="bg-gray-100">

<div class="flex h-screen">
    <!-- Sidebar -->
    <aside class="w-64 bg-gray-900 text-white flex flex-col flex-shrink-0">
        <div class="h-14 flex items-center px-6 border-b border-gray-700">
            <span class="text-lg font-bold">{{ app_name }}</span>
        </div>
        <nav class="flex-1 py-4 px-3 space-y-1">
            <a href="/admin" class="flex items-center gap-3 px-3 py-2 rounded-lg text-sm font-medium hover:bg-gray-700 transition-colors {% if current_page == 'dashboard' %}bg-gray-700{% endif %}">
                <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M3 12l2-2m0 0l7-7 7 7M5 10v10a1 1 0 001 1h3m10-11l2 2m-2-2v10a1 1 0 01-1 1h-3m-6 0a1 1 0 001-1v-4a1 1 0 011-1h2a1 1 0 011 1v4a1 1 0 001 1m-6 0h6"/></svg>
                Dashboard
            </a>
            <a href="/admin/users" class="flex items-center gap-3 px-3 py-2 rounded-lg text-sm font-medium hover:bg-gray-700 transition-colors {% if current_page == 'users' %}bg-gray-700{% endif %}">
                <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197m13.5-9a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0z"/></svg>
                Users
            </a>
            <a href="/admin/roles" class="flex items-center gap-3 px-3 py-2 rounded-lg text-sm font-medium hover:bg-gray-700 transition-colors {% if current_page == 'roles' %}bg-gray-700{% endif %}">
                <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z"/></svg>
                Roles
            </a>
            <a href="/admin/settings" class="flex items-center gap-3 px-3 py-2 rounded-lg text-sm font-medium hover:bg-gray-700 transition-colors {% if current_page == 'settings' %}bg-gray-700{% endif %}">
                <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.066 2.573c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.573 1.066c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.066-2.573c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"/><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"/></svg>
                Settings
            </a>
        </nav>
        <div class="p-3 border-t border-gray-700">
            <form method="POST" action="/logout">
                <button type="submit" class="flex items-center gap-3 w-full px-3 py-2 rounded-lg text-sm font-medium text-gray-400 hover:text-white hover:bg-gray-700 transition-colors">
                    <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1"/></svg>
                    Logout
                </button>
            </form>
        </div>
    </aside>

    <!-- Main Content -->
    <div class="flex-1 flex flex-col overflow-hidden">
        <!-- Top Bar -->
        <header class="h-14 bg-white border-b border-gray-200 flex items-center justify-between px-6 flex-shrink-0">
            <h1 class="text-lg font-semibold text-gray-900">{% block header %}Dashboard{% endblock %}</h1>
            <div class="flex items-center gap-4">
                <span class="text-sm text-gray-600">{{ user.email }}</span>
                <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium
                    {% for role in user.roles %}
                        {% if role == 'admin' %}bg-purple-100 text-purple-800{% elseif role == 'editor' %}bg-blue-100 text-blue-800{% else %}bg-gray-100 text-gray-800{% endif %}
                    {% endfor %}">
                    {% for role in user.roles %}{{ role }}{% if not forloop.Last %}, {% endif %}{% endfor %}
                </span>
            </div>
        </header>

        <!-- Page Content -->
        <main class="flex-1 overflow-y-auto p-6">
            {% block content %}{% endblock %}
        </main>
    </div>
</div>

</body>
</html>
```

---

### Task 11: Create admin page templates

**Files:** Create 6 templates in `admin-starter/views/admin/`

- [ ] **Step 1: Create dashboard.html**

```html
{% extends "layouts/admin.html" %}
{% block header %}Dashboard{% endblock %}
{% block content %}
<div class="grid grid-cols-1 md:grid-cols-3 gap-6 mb-6">
    <div class="bg-white rounded-lg shadow-sm border border-gray-200 p-6">
        <div class="flex items-center justify-between">
            <div>
                <p class="text-sm font-medium text-gray-500">Total Users</p>
                <p class="text-3xl font-bold text-gray-900">{{ stats.user_count }}</p>
            </div>
            <div class="p-3 bg-blue-50 rounded-full">
                <svg class="w-6 h-6 text-blue-600" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4.354a4 4 0 110 5.292M15 21H3v-1a6 6 0 0112 0v1zm0 0h6v-1a6 6 0 00-9-5.197m13.5-9a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0z"/></svg>
            </div>
        </div>
    </div>
    <div class="bg-white rounded-lg shadow-sm border border-gray-200 p-6">
        <div class="flex items-center justify-between">
            <div>
                <p class="text-sm font-medium text-gray-500">Total Roles</p>
                <p class="text-3xl font-bold text-gray-900">{{ stats.role_count }}</p>
            </div>
            <div class="p-3 bg-green-50 rounded-full">
                <svg class="w-6 h-6 text-green-600" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z"/></svg>
            </div>
        </div>
    </div>
    <div class="bg-white rounded-lg shadow-sm border border-gray-200 p-6">
        <div class="flex items-center justify-between">
            <div>
                <p class="text-sm font-medium text-gray-500">Total Permissions</p>
                <p class="text-3xl font-bold text-gray-900">{{ stats.permission_count }}</p>
            </div>
            <div class="p-3 bg-yellow-50 rounded-full">
                <svg class="w-6 h-6 text-yellow-600" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z"/></svg>
            </div>
        </div>
    </div>
</div>

<div class="bg-white rounded-lg shadow-sm border border-gray-200">
    <div class="px-6 py-4 border-b border-gray-200 flex items-center justify-between">
        <h2 class="text-lg font-semibold text-gray-900">Recent Users</h2>
        <a href="/admin/users" class="text-sm text-blue-600 hover:text-blue-800">View All</a>
    </div>
    <div class="overflow-x-auto">
        <table class="w-full text-sm">
            <thead>
                <tr class="bg-gray-50 text-left text-gray-500">
                    <th class="px-6 py-3 font-medium">Name</th>
                    <th class="px-6 py-3 font-medium">Email</th>
                    <th class="px-6 py-3 font-medium">Registered</th>
                </tr>
            </thead>
            <tbody class="divide-y divide-gray-200">
                {% for user in recent_users %}
                <tr class="hover:bg-gray-50">
                    <td class="px-6 py-4 font-medium text-gray-900">{{ user.name }}</td>
                    <td class="px-6 py-4 text-gray-600">{{ user.email }}</td>
                    <td class="px-6 py-4 text-gray-500">{{ user.created_at }}</td>
                </tr>
                {% endfor %}
                {% if not recent_users %}
                <tr>
                    <td colspan="3" class="px-6 py-8 text-center text-gray-500">No users yet.</td>
                </tr>
                {% endif %}
            </tbody>
        </table>
    </div>
</div>
{% endblock %}
```

- [ ] **Step 2: Create users.html**

```html
{% extends "layouts/admin.html" %}
{% block header %}Users{% endblock %}
{% block content %}
<div class="bg-white rounded-lg shadow-sm border border-gray-200">
    <div class="px-6 py-4 border-b border-gray-200 flex items-center justify-between">
        <div class="flex items-center gap-4">
            <h2 class="text-lg font-semibold text-gray-900">All Users</h2>
            <span class="text-sm text-gray-500">({{ total }} total)</span>
        </div>
        <div class="flex items-center gap-3">
            <form method="GET" action="/admin/users" class="flex items-center gap-2">
                <input type="text" name="search" value="{{ search }}" placeholder="Search users..."
                    class="px-3 py-1.5 text-sm border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
                <button type="submit" class="px-3 py-1.5 text-sm bg-gray-100 text-gray-700 rounded-lg hover:bg-gray-200">Search</button>
            </form>
            <a href="/admin/users/create" class="px-4 py-1.5 text-sm bg-blue-600 text-white rounded-lg hover:bg-blue-700">+ New User</a>
        </div>
    </div>
    <div class="overflow-x-auto">
        <table class="w-full text-sm">
            <thead>
                <tr class="bg-gray-50 text-left text-gray-500">
                    <th class="px-6 py-3 font-medium">ID</th>
                    <th class="px-6 py-3 font-medium">Name</th>
                    <th class="px-6 py-3 font-medium">Email</th>
                    <th class="px-6 py-3 font-medium">Roles</th>
                    <th class="px-6 py-3 font-medium">Active</th>
                    <th class="px-6 py-3 font-medium">Actions</th>
                </tr>
            </thead>
            <tbody class="divide-y divide-gray-200">
                {% for user in users %}
                <tr class="hover:bg-gray-50">
                    <td class="px-6 py-4 text-gray-600">{{ user.id }}</td>
                    <td class="px-6 py-4 font-medium text-gray-900">{{ user.name }}</td>
                    <td class="px-6 py-4 text-gray-600">{{ user.email }}</td>
                    <td class="px-6 py-4">
                        <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium bg-blue-100 text-blue-800">
                            {{ user.role_names }}
                        </span>
                    </td>
                    <td class="px-6 py-4">
                        {% if user.active == 1 or user.active == true %}
                        <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium bg-green-100 text-green-800">Active</span>
                        {% else %}
                        <span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-medium bg-red-100 text-red-800">Inactive</span>
                        {% endif %}
                    </td>
                    <td class="px-6 py-4">
                        <div class="flex items-center gap-2">
                            <a href="/admin/users/{{ user.id }}/edit" class="text-blue-600 hover:text-blue-800 text-sm">Edit</a>
                            <form method="POST" action="/admin/users/{{ user.id }}/delete" class="inline" onsubmit="return confirm('Delete this user?')">
                                <button type="submit" class="text-red-600 hover:text-red-800 text-sm">Delete</button>
                            </form>
                        </div>
                    </td>
                </tr>
                {% endfor %}
                {% if not users %}
                <tr>
                    <td colspan="6" class="px-6 py-8 text-center text-gray-500">No users found.</td>
                </tr>
                {% endif %}
            </tbody>
        </table>
    </div>
    {% if total_pages > 1 %}
    <div class="px-6 py-4 border-t border-gray-200 flex items-center justify-between">
        <span class="text-sm text-gray-500">Page {{ page }} of {{ total_pages }}</span>
        <div class="flex items-center gap-2">
            {% if page > 1 %}
            <a href="/admin/users?page={{ page - 1 }}{% if search %}&search={{ search }}{% endif %}" class="px-3 py-1.5 text-sm border border-gray-300 rounded-lg hover:bg-gray-50">Previous</a>
            {% endif %}
            {% if page < total_pages %}
            <a href="/admin/users?page={{ page + 1 }}{% if search %}&search={{ search }}{% endif %}" class="px-3 py-1.5 text-sm border border-gray-300 rounded-lg hover:bg-gray-50">Next</a>
            {% endif %}
        </div>
    </div>
    {% endif %}
</div>
{% endblock %}
```

- [ ] **Step 3: Create users_create.html**

```html
{% extends "layouts/admin.html" %}
{% block header %}Create User{% endblock %}
{% block content %}
<div class="max-w-2xl mx-auto">
    <div class="bg-white rounded-lg shadow-sm border border-gray-200">
        <div class="px-6 py-4 border-b border-gray-200">
            <h2 class="text-lg font-semibold text-gray-900">New User</h2>
        </div>
        <form method="POST" action="/admin/users" class="p-6 space-y-4">
            <div>
                <label class="block text-sm font-medium text-gray-700 mb-1">Name</label>
                <input type="text" name="name" required
                    class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
            </div>
            <div>
                <label class="block text-sm font-medium text-gray-700 mb-1">Email</label>
                <input type="email" name="email" required
                    class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
            </div>
            <div>
                <label class="block text-sm font-medium text-gray-700 mb-1">Password</label>
                <input type="password" name="password" required
                    class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
            </div>
            <div>
                <label class="block text-sm font-medium text-gray-700 mb-1">Role</label>
                <select name="role" class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
                    {% for role in roles %}
                    <option value="{{ role.id }}">{{ role.name }}</option>
                    {% endfor %}
                </select>
            </div>
            <div class="flex items-center gap-3 pt-2">
                <button type="submit" class="px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700">Create User</button>
                <a href="/admin/users" class="px-4 py-2 text-gray-700 border border-gray-300 rounded-lg hover:bg-gray-50">Cancel</a>
            </div>
        </form>
    </div>
</div>
{% endblock %}
```

- [ ] **Step 4: Create users_edit.html**

```html
{% extends "layouts/admin.html" %}
{% block header %}Edit User{% endblock %}
{% block content %}
<div class="max-w-2xl mx-auto">
    <div class="bg-white rounded-lg shadow-sm border border-gray-200">
        <div class="px-6 py-4 border-b border-gray-200">
            <h2 class="text-lg font-semibold text-gray-900">Edit User: {{ user.name }}</h2>
        </div>
        <form method="POST" action="/admin/users/{{ user.id }}" class="p-6 space-y-4">
            <div>
                <label class="block text-sm font-medium text-gray-700 mb-1">Name</label>
                <input type="text" name="name" value="{{ user.name }}" required
                    class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
            </div>
            <div>
                <label class="block text-sm font-medium text-gray-700 mb-1">Email</label>
                <input type="email" name="email" value="{{ user.email }}" required
                    class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
            </div>
            <div>
                <label class="block text-sm font-medium text-gray-700 mb-1">Password (leave blank to keep current)</label>
                <input type="password" name="password"
                    class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
            </div>
            <div>
                <label class="block text-sm font-medium text-gray-700 mb-1">Role</label>
                <select name="role" class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
                    {% for role in roles %}
                    <option value="{{ role.id }}" {% if role.id == user.role_id %}selected{% endif %}>{{ role.name }}</option>
                    {% endfor %}
                </select>
            </div>
            <div>
                <label class="flex items-center gap-2">
                    <input type="checkbox" name="active" value="1" {% if user.active == 1 or user.active == true %}checked{% endif %}
                        class="rounded border-gray-300 text-blue-600 focus:ring-blue-500">
                    <span class="text-sm text-gray-700">Active</span>
                </label>
            </div>
            <div class="flex items-center gap-3 pt-2">
                <button type="submit" class="px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700">Update User</button>
                <a href="/admin/users" class="px-4 py-2 text-gray-700 border border-gray-300 rounded-lg hover:bg-gray-50">Cancel</a>
            </div>
        </form>
    </div>
</div>
{% endblock %}
```

- [ ] **Step 5: Create roles.html**

```html
{% extends "layouts/admin.html" %}
{% block header %}Roles & Permissions{% endblock %}
{% block content %}
<div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
    <!-- Role List -->
    <div class="lg:col-span-1 bg-white rounded-lg shadow-sm border border-gray-200">
        <div class="px-6 py-4 border-b border-gray-200 flex items-center justify-between">
            <h2 class="text-lg font-semibold text-gray-900">Roles</h2>
        </div>
        <div class="p-4 space-y-2">
            {% for role in roles %}
            <div class="p-3 rounded-lg border border-gray-200 hover:bg-gray-50">
                <div class="flex items-center justify-between">
                    <div>
                        <p class="font-medium text-gray-900">{{ role.name }}</p>
                        <p class="text-sm text-gray-500">{{ role.description }}</p>
                    </div>
                    <span class="text-xs text-gray-400 bg-gray-100 px-2 py-1 rounded">{{ role.user_count }} users</span>
                </div>
            </div>
            {% endfor %}
        </div>
    </div>

    <!-- Permissions Matrix -->
    <div class="lg:col-span-2 bg-white rounded-lg shadow-sm border border-gray-200">
        <div class="px-6 py-4 border-b border-gray-200">
            <h2 class="text-lg font-semibold text-gray-900">Permission Matrix</h2>
        </div>
        <div class="overflow-x-auto">
            <table class="w-full text-sm">
                <thead>
                    <tr class="bg-gray-50 text-left text-gray-500">
                        <th class="px-6 py-3 font-medium">Permission</th>
                        {% for role in roles %}
                        <th class="px-6 py-3 font-medium text-center">{{ role.name }}</th>
                        {% endfor %}
                    </tr>
                </thead>
                <tbody class="divide-y divide-gray-200">
                    {% for perm in permissions %}
                    <tr class="hover:bg-gray-50">
                        <td class="px-6 py-3 text-gray-900">{{ perm.name }}</td>
                        {% for role in roles %}
                        <td class="px-6 py-3 text-center">
                            {% if perm.roles and perm.roles[role.id] %}
                            <span class="text-green-600">&#10003;</span>
                        {% else %}
                            <span class="text-gray-300">—</span>
                        {% endif %}
                        </td>
                        {% endfor %}
                    </tr>
                    {% endfor %}
                </tbody>
            </table>
        </div>
    </div>
</div>
{% endblock %}
```

- [ ] **Step 6: Create settings.html**

```html
{% extends "layouts/admin.html" %}
{% block header %}Settings{% endblock %}
{% block content %}
<div class="max-w-2xl mx-auto">
    <div class="bg-white rounded-lg shadow-sm border border-gray-200">
        <div class="px-6 py-4 border-b border-gray-200">
            <h2 class="text-lg font-semibold text-gray-900">Application Settings</h2>
        </div>
        <form method="POST" action="/admin/settings" class="p-6 space-y-4">
            {% for setting in settings %}
            <div>
                <label class="block text-sm font-medium text-gray-700 mb-1">{{ setting.key }}</label>
                <input type="text" name="{{ setting.key }}" value="{{ setting.value }}"
                    class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
            </div>
            {% endfor %}
            <div class="pt-2">
                <button type="submit" class="px-4 py-2 bg-blue-600 text-white rounded-lg hover:bg-blue-700">Save Settings</button>
            </div>
        </form>
    </div>
</div>
{% endblock %}
```

---

### Task 12: Create auth templates (login, register)

**Files:** Create `admin-starter/views/auth/login.html` and `admin-starter/views/auth/register.html`

- [ ] **Step 1: Create login.html**

```html
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Login — {{ app_name }}</title>
    <link rel="stylesheet" href="/css/app.css">
</head>
<body class="bg-gray-100 min-h-screen flex items-center justify-center">
    <div class="w-full max-w-md">
        <div class="text-center mb-8">
            <h1 class="text-3xl font-bold text-gray-900">{{ app_name }}</h1>
            <p class="text-gray-500 mt-1">Sign in to your account</p>
        </div>
        <div class="bg-white rounded-lg shadow-sm border border-gray-200 p-8">
            {% if registered %}
            <div class="mb-4 p-3 bg-green-50 border border-green-200 rounded-lg text-sm text-green-700">
                Registration successful! Please log in.
            </div>
            {% endif %}
            {% if error %}
            <div class="mb-4 p-3 bg-red-50 border border-red-200 rounded-lg text-sm text-red-700">
                {{ error }}
            </div>
            {% endif %}
            <form method="POST" action="/login" class="space-y-4">
                <div>
                    <label class="block text-sm font-medium text-gray-700 mb-1">Email</label>
                    <input type="email" name="email" required
                        class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
                </div>
                <div>
                    <label class="block text-sm font-medium text-gray-700 mb-1">Password</label>
                    <input type="password" name="password" required
                        class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
                </div>
                <button type="submit" class="w-full py-2 px-4 bg-blue-600 text-white rounded-lg hover:bg-blue-700 font-medium">
                    Sign In
                </button>
            </form>
            <p class="mt-4 text-center text-sm text-gray-500">
                Don't have an account? <a href="/register" class="text-blue-600 hover:text-blue-800">Register</a>
            </p>
        </div>
    </div>
</body>
</html>
```

- [ ] **Step 2: Create register.html**

```html
<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Register — {{ app_name }}</title>
    <link rel="stylesheet" href="/css/app.css">
</head>
<body class="bg-gray-100 min-h-screen flex items-center justify-center">
    <div class="w-full max-w-md">
        <div class="text-center mb-8">
            <h1 class="text-3xl font-bold text-gray-900">{{ app_name }}</h1>
            <p class="text-gray-500 mt-1">Create a new account</p>
        </div>
        <div class="bg-white rounded-lg shadow-sm border border-gray-200 p-8">
            {% if error %}
            <div class="mb-4 p-3 bg-red-50 border border-red-200 rounded-lg text-sm text-red-700">
                {{ error }}
            </div>
            {% endif %}
            <form method="POST" action="/register" class="space-y-4">
                <div>
                    <label class="block text-sm font-medium text-gray-700 mb-1">Name</label>
                    <input type="text" name="name" required
                        class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
                </div>
                <div>
                    <label class="block text-sm font-medium text-gray-700 mb-1">Email</label>
                    <input type="email" name="email" required
                        class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
                </div>
                <div>
                    <label class="block text-sm font-medium text-gray-700 mb-1">Password</label>
                    <input type="password" name="password" required
                        class="w-full px-3 py-2 border border-gray-300 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500">
                </div>
                <button type="submit" class="w-full py-2 px-4 bg-blue-600 text-white rounded-lg hover:bg-blue-700 font-medium">
                    Register
                </button>
            </form>
            <p class="mt-4 text-center text-sm text-gray-500">
                Already have an account? <a href="/login" class="text-blue-600 hover:text-blue-800">Sign In</a>
            </p>
        </div>
    </div>
</body>
</html>
```

---

### Task 13: Create AdminController.lua

**Files:** Create `admin-starter/controllers/AdminController.lua`

- [ ] **Step 1: Create the controller**

```lua
-- AdminController
local db = require("db")
local Admin = {}

function Admin.dashboard()
    local userCount = db.raw("SELECT COUNT(*) as count FROM users")
    local roleCount = db.raw("SELECT COUNT(*) as count FROM roles")
    local permCount = db.raw("SELECT COUNT(*) as count FROM permissions")
    local recentUsers = db.raw("SELECT id, name, email, created_at FROM users ORDER BY created_at DESC LIMIT 5")
    local user = Auth.user()
    return View:render("admin/dashboard.html", {
        current_page = "dashboard",
        app_name = "Admin Starter",
        user = user,
        stats = {
            user_count = userCount and userCount[1] and userCount[1].count or 0,
            role_count = roleCount and roleCount[1] and roleCount[1].count or 0,
            permission_count = permCount and permCount[1] and permCount[1].count or 0,
        },
        recent_users = recentUsers or {},
    })
end

function Admin.users()
    local user = Auth.user()
    local search = Request:query("search")
    local page = tonumber(Request:query("page")) or 1
    local perPage = 10
    local offset = (page - 1) * perPage

    local where = ""
    local params = {}
    if search and search ~= "" then
        where = " WHERE u.name LIKE ? OR u.email LIKE ? "
        params = { "%" .. search .. "%", "%" .. search .. "%" }
    end

    local totalResult = db.raw("SELECT COUNT(*) as count FROM users u" .. where, table.unpack(params))
    local total = totalResult and totalResult[1] and totalResult[1].count or 0
    local totalPages = math.max(1, math.ceil(total / perPage))

    local allParams = {}
    for _, v in ipairs(params) do
        table.insert(allParams, v)
    end
    table.insert(allParams, perPage)
    table.insert(allParams, offset)

    local users = db.raw(
        "SELECT u.*, GROUP_CONCAT(r.name, ', ') as role_names " ..
        "FROM users u " ..
        "LEFT JOIN role_user ru ON ru.user_id = u.id " ..
        "LEFT JOIN roles r ON r.id = ru.role_id " ..
        where ..
        "GROUP BY u.id ORDER BY u.created_at DESC LIMIT ? OFFSET ?",
        table.unpack(allParams)
    )

    return View:render("admin/users.html", {
        current_page = "users",
        app_name = "Admin Starter",
        user = user,
        users = users or {},
        total = total,
        page = page,
        perPage = perPage,
        total_pages = totalPages,
        search = search or "",
    })
end

function Admin.usersCreate()
    local user = Auth.user()
    local roles = db.raw("SELECT id, name FROM roles ORDER BY name")
    return View:render("admin/users_create.html", {
        current_page = "users",
        app_name = "Admin Starter",
        user = user,
        roles = roles or {},
    })
end

function Admin.usersStore()
    local name = Request:input("name")
    local email = Request:input("email")
    local password = Request:input("password")
    local roleId = Request:input("role")

    if not name or not email or not password then
        return Response:redirect("/admin/users/create?error=All+fields+required")
    end

    local ok, err = Auth.register(name, email, password)
    if not ok then
        return Response:redirect("/admin/users/create?error=" .. err)
    end

    -- Update role if specified
    if roleId then
        local userRes = db.raw("SELECT id FROM users WHERE email = ?", email)
        if userRes and userRes[1] then
            db.raw("DELETE FROM role_user WHERE user_id = ?", userRes[1].id)
            db.raw("INSERT INTO role_user (user_id, role_id) VALUES (?, ?)", userRes[1].id, tonumber(roleId))
        end
    end

    return Response:redirect("/admin/users?created=1")
end

function Admin.usersEdit()
    local id = Request:param("id")
    local user = Auth.user()
    local target = db.raw("SELECT * FROM users WHERE id = ?", tonumber(id))

    if not target or not target[1] then
        return Response:redirect("/admin/users?error=User+not+found")
    end

    local roles = db.raw("SELECT r.id, r.name FROM roles r ORDER BY r.name")
    local userRole = db.raw("SELECT role_id FROM role_user WHERE user_id = ?", tonumber(id))

    local targetUser = target[1]
    if userRole and userRole[1] then
        targetUser.role_id = userRole[1].role_id
    end

    return View:render("admin/users_edit.html", {
        current_page = "users",
        app_name = "Admin Starter",
        user = user,
        edit_user = targetUser,
        roles = roles or {},
    })
end

function Admin.usersUpdate()
    local id = Request:param("id")
    local name = Request:input("name")
    local email = Request:input("email")
    local password = Request:input("password")
    local roleId = Request:input("role")
    local active = Request:input("active")

    local actVal = active == "1" and 1 or 0

    if password and password ~= "" then
        db.raw("UPDATE users SET name = ?, email = ?, password = ?, active = ? WHERE id = ?",
            name, email, password, actVal, tonumber(id))
    else
        db.raw("UPDATE users SET name = ?, email = ?, active = ? WHERE id = ?",
            name, email, actVal, tonumber(id))
    end

    if roleId then
        db.raw("DELETE FROM role_user WHERE user_id = ?", tonumber(id))
        db.raw("INSERT INTO role_user (user_id, role_id) VALUES (?, ?)", tonumber(id), tonumber(roleId))
    end

    return Response:redirect("/admin/users?updated=1")
end

function Admin.usersDelete()
    local id = Request:param("id")
    db.raw("DELETE FROM role_user WHERE user_id = ?", tonumber(id))
    db.raw("DELETE FROM users WHERE id = ?", tonumber(id))
    return Response:redirect("/admin/users?deleted=1")
end

function Admin.roles()
    local user = Auth.user()
    local roles = db.raw([[
        SELECT r.*, COUNT(ru.user_id) as user_count
        FROM roles r
        LEFT JOIN role_user ru ON ru.role_id = r.id
        GROUP BY r.id
        ORDER BY r.name
    ]])
    local permissions = db.raw("SELECT * FROM permissions ORDER BY name")
    local permRoles = db.raw("SELECT * FROM permission_role")

    -- Build permission->roles map
    local permMap = {}
    if permRoles then
        for _, pr in ipairs(permRoles) do
            if not permMap[pr.permission_id] then
                permMap[pr.permission_id] = {}
            end
            permMap[pr.permission_id][pr.role_id] = true
        end
    end

    -- Attach roles to permissions
    if permissions then
        for _, perm in ipairs(permissions) do
            perm.roles = permMap[perm.id] or {}
        end
    end

    return View:render("admin/roles.html", {
        current_page = "roles",
        app_name = "Admin Starter",
        user = user,
        roles = roles or {},
        permissions = permissions or {},
    })
end

function Admin.settings()
    local user = Auth.user()
    local settings = db.raw("SELECT * FROM settings ORDER BY key")
    return View:render("admin/settings.html", {
        current_page = "settings",
        app_name = "Admin Starter",
        user = user,
        settings = settings or {},
    })
end

function Admin.settingsUpdate()
    local settings = db.raw("SELECT * FROM settings ORDER BY key")
    if settings then
        for _, setting in ipairs(settings) do
            local val = Request:input(setting.key)
            if val then
                db.raw("UPDATE settings SET value = ? WHERE key = ?", val, setting.key)
            end
        end
    end
    return Response:redirect("/admin/settings?saved=1")
end

-- Export controller functions as globals for route resolution
_G.dashboard = Admin.dashboard
_G.users = Admin.users
_G.usersCreate = Admin.usersCreate
_G.usersStore = Admin.usersStore
_G.usersEdit = Admin.usersEdit
_G.usersUpdate = Admin.usersUpdate
_G.usersDelete = Admin.usersDelete
_G.roles = Admin.roles
_G.settings = Admin.settings
_G.settingsUpdate = Admin.settingsUpdate

return Admin
```

---

### Task 14: Create routes.lua

**Files:** Create `admin-starter/scripts/routes.lua`

- [ ] **Step 1: Create routes file**

```lua
-- Route Definitions
local admin = require("controllers.AdminController")

-- Auth routes
Route.get("/login", function()
    return View:render("auth/login.html", {
        app_name = "Admin Starter",
        error = Request:query("error"),
        registered = Request:query("registered"),
    })
end)

Route.post("/login", function()
    local email = Request:input("email")
    local password = Request:input("password")
    if Auth.attempt(email, password) then
        return Response:redirect("/admin")
    end
    return Response:redirect("/login?error=Invalid+email+or+password")
end)

Route.get("/register", function()
    return View:render("auth/register.html", {
        app_name = "Admin Starter",
        error = Request:query("error"),
    })
end)

Route.post("/register", function()
    local name = Request:input("name")
    local email = Request:input("email")
    local password = Request:input("password")
    local ok, err = Auth.register(name, email, password)
    if ok then
        return Response:redirect("/login?registered=1")
    end
    return Response:redirect("/register?error=" .. (err or "Registration+failed"))
end)

Route.post("/logout", function()
    Auth.logout()
    return Response:redirect("/login")
end)

-- Admin routes (authenticated + admin role)
Route.group("AdminAuth", "AdminRole", function(r)
    r:get("/admin", "AdminController.dashboard")
    r:get("/admin/users", "AdminController.users")
    r:get("/admin/users/create", "AdminController.usersCreate")
    r:post("/admin/users", "AdminController.usersStore")
    r:get("/admin/users/{id}/edit", "AdminController.usersEdit")
    r:post("/admin/users/{id}", "AdminController.usersUpdate")
    r:post("/admin/users/{id}/delete", "AdminController.usersDelete")
    r:get("/admin/roles", "AdminController.roles")
    r:get("/admin/settings", "AdminController.settings")
    r:post("/admin/settings", "AdminController.settingsUpdate")
end)
```

---

### Task 15: Build Go binary with framework changes

- [ ] **Step 1: Build Go binary**

Run: `Set-Location F:\turbine-framework; go build -o turbine.exe .\cmd\turbine\ 2>&1`
Expected: No errors, `turbine.exe` created

---

### Task 16: Run migrations and seed

- [ ] **Step 1: Run migrations**

Run: `Start-Process -NoNewWindow -FilePath "F:\turbine-framework\turbine.exe" -ArgumentList "migrate" -WorkingDirectory "F:\turbine-framework\admin-starter"; Start-Sleep -Seconds 3`
Expected: All 6 migrations applied

- [ ] **Step 2: Run seeder**

Run: `Start-Process -NoNewWindow -FilePath "F:\turbine-framework\turbine.exe" -ArgumentList "db:seed" -WorkingDirectory "F:\turbine-framework\admin-starter"; Start-Sleep -Seconds 3`
Expected: Admin seeder executed

- [ ] **Step 3: Verify data**

Run: `Set-Location F:\turbine-framework\admin-starter; & "..\turbine.exe" db:seed`
Check for any errors in output

---

### Task 17: Start server and test

- [ ] **Step 1: Start the server**

Run: `Start-Process -NoNewWindow -FilePath "F:\turbine-framework\turbine.exe" -ArgumentList "serve" -WorkingDirectory "F:\turbine-framework\admin-starter"; Start-Sleep -Seconds 5`
Expected: Server starts on port 8080

- [ ] **Step 2: Test login page**

Run: `curl -s -o /dev/null -w "%{http_code}" http://localhost:8080/login`
Expected: 200

- [ ] **Step 3: Test admin dashboard (should redirect to login)**

Run: `curl -s -o /dev/null -w "%{http_code} %{redirect_url}" http://localhost:8080/admin`
Expected: 302 redirect to /login

- [ ] **Step 4: Test login with admin credentials**

Run: `curl -v -X POST http://localhost:8080/login -d "email=admin@admin.com&password=password" -c cookies.txt 2>&1`
Expected: 302 redirect to /admin with Set-Cookie header

- [ ] **Step 5: Test admin dashboard with cookie**

Run: `curl -s -b cookies.txt http://localhost:8080/admin | Select-String -Pattern "Dashboard"`
Expected: Dashboard HTML with "Dashboard" header and stats

- [ ] **Step 6: Test users list**

Run: `curl -s -b cookies.txt http://localhost:8080/admin/users | Select-String -Pattern "All Users"`
Expected: Users page HTML

---

## Spec Coverage Check

| Spec Requirement | Task |
|---|---|
| TailwindCSS build pipeline | Task 2 |
| turbine.yml config | Task 3 |
| Database: users, roles, permissions, pivot, settings tables | Task 4 |
| Auth.attempt queries roles from DB | Task 5 |
| Auth.register assigns default role | Task 6 |
| Auth.hasRole method | Task 7 |
| Seeder: admin user, roles, permissions | Task 8 |
| AdminAuth middleware | Task 9 |
| AdminRole middleware | Task 9 |
| Admin layout (sidebar + topbar) | Task 10 |
| Dashboard page | Task 11 |
| Users CRUD pages | Task 11 |
| Roles page | Task 11 |
| Settings page | Task 11 |
| Auth pages (login, register) | Task 12 |
| AdminController with full CRUD | Task 13 |
| Route definitions | Task 14 |
| Migration + seeding | Task 16 |
| End-to-end test | Task 17 |
