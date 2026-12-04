# Models & Database

The `db` module provides ORM-like database access with a chainable query builder. It is loaded automatically as a preload module.

## Table Convention

Model names (PascalCase) are automatically mapped to table names (snake_case, pluralized):

| Model Name | Table Name |
|---|---|
| `User` | `users` |
| `Role` | `roles` |
| `Permission` | `permissions` |
| `Setting` | `settings` |

When a model table doesn't exist as a stand-alone file, Turbine resolves it automatically from the naming convention.

## Model Methods (immediate return)

These methods execute immediately and return the result:

```lua
-- Get records; capped by lua.max_results (default 1000, 0 disables)
local users = db.User:all()

-- Lower the cap for large tables
local recent = db.User:all(100)

-- Find by ID (returns record or nil)
local user = db.User:find(1)

-- Count all records
local total = db.User:count()

-- Create a new record
local user = db.User:create({ name = "Alice", email = "alice@example.com" })

-- Update by primary key
db.User:update(1, { name = "Alice Updated" })

-- Delete by primary key
db.User:delete(1)
```

## Query Builder (chainable, terminal methods)

Chain non-terminal methods, then call a terminal method to execute:

```lua
-- Start a query
local q = db.User:query()

-- Chain filters
q = q:where("active", true)
q = q:orderBy("created_at", "DESC")
q = q:limit(10)

-- Terminal: get all matching rows
local users = q:get()
```

### Non-terminal (chainable) methods

```lua
:select("id", "name", "email")          -- Specific columns
:where("col", value)                     -- WHERE col = ?
:whereIn("col", {1, 2, 3})              -- WHERE col IN (?,?,?)
:whereNotIn("col", {1, 2, 3})           -- WHERE col NOT IN (?,?,?)
:whereNull("col")                        -- WHERE col IS NULL
:whereNotNull("col")                     -- WHERE col IS NOT NULL
:orWhereNull("col")                      -- OR col IS NULL
:orWhereNotNull("col")                   -- OR col IS NOT NULL
:orderBy("col", "DESC")                  -- ORDER BY col DESC
:limit(n)                                -- LIMIT n
:offset(n)                               -- OFFSET n
:join("table", "lhs = rhs")             -- INNER JOIN
:leftJoin("table", "lhs = rhs")         -- LEFT JOIN
:rightJoin("table", "lhs = rhs")        -- RIGHT JOIN
:groupBy("col1", "col2")                -- GROUP BY
```

### Terminal methods (execute the query)

```lua
:get()                                   -- Returns table of records
:first()                                 -- Returns single record or nil
:count()                                 -- Returns integer count of matched rows
:update({ name = "new", email = "e" })   -- Updates matched rows, returns affected count
:delete()                                -- Deletes matched rows (hard delete)
```

### Full example

```lua
local result = db.User:query()
    :select("id", "name", "email", "created_at")
    :where("active", true)
    :orderBy("id", "DESC")
    :limit(15)
    :offset(0)
    :get()
```

## Raw SQL (for complex joins / aggregates)

```lua
-- Positional ? placeholders with variadic args
local rows = db.raw("SELECT * FROM users WHERE email = ?", email)

-- Multiple placeholders
local rows = db.raw("SELECT r.slug FROM roles r JOIN role_user ru ON ru.role_id = r.id WHERE ru.user_id = ?", tostring(userId))

-- Aggregate queries
local count_row = db.raw("SELECT COUNT(*) as cnt FROM users WHERE date(created_at) = date('now')")
local count = count_row[1].cnt
```

Returns a Lua array-table of row-tables (each row is `{ column = value }`).

Raw SQL is an intentional escape hatch, so parameterize every value and never interpolate user input. Set `database.disable_raw_sql: true` to reject `db.raw()` and `db.sql.raw()` entirely.

## Transactions

```lua
db:transaction(function(tx)
    tx.User:create({ name = "Alice" })
    tx.Profile:create({ user_id = 1, bio = "Hello" })
end)
```

`tx.Model` and `db.Model` both resolve through the active transaction while the
callback runs. Returning normally commits; raising an error rolls back. Calling
`tx:commit()` or `tx:rollback()` commits/rolls back explicitly.

## Pagination Pattern

```lua
function paginate(source, page, perPage)
    page = math.max(tonumber(page) or 1, 1)
    perPage = math.max(tonumber(perPage) or 20, 1)
    local total = source:count()
    local data = source:offset((page - 1) * perPage):limit(perPage):get()
    return {
        data = data,
        total = total,
        page = page,
        perPage = perPage,
        lastPage = math.ceil(total / perPage),
    }
end

-- Usage:
local qp = db.User:query():orderBy("id", "DESC")
local result = paginate(qp, 1, 15)
-- result.data, result.page, result.lastPage, result.total
```

## Model Definition (custom models)

```lua
-- models/User.lua

local User = {}

function User.table()
    return "users"
end

function User.fillable()
    return { "name", "email", "password" }
end

function User.hidden()
    return { "password" }
end

function User.rules()
    return {
        name = "required",
        email = "required|email|unique:users",
        password = "required|min:8",
    }
end

return User
```
