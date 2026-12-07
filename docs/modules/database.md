# Database

The `db` module is an ORM-like layer over `database/sql` with a chainable query builder, model conventions, transactions, relationships, and soft deletes.

## Load the module

```lua
local db = require("db")
```

Most applications expose it as a global in a preload script:

```lua
-- scripts/preload/db.lua
_G.db = require("db")
```

Then every controller can use `db.User`, `db.Post`, and so on.

## Model conventions

PascalCase model names map to snake_case plural table names:

| Model | Table |
|---|---|
| `User` | `users` |
| `Post` | `posts` |
| `Category` | `categories` |
| `AuditLog` | `audit_logs` |

`db.Post` is resolved lazily and cached per Lua state. A `models/Post.lua` file is optional metadata; the table name comes from the convention unless you pass a different table name to a model builder.

## Model API

These methods execute immediately:

| Method | Returns | Description |
|---|---|---|
| `db.Model.all(limit?)` | array | All rows, capped by `lua.max_results`. |
| `db.Model.find(id)` | row or nil | Find by primary key. |
| `db.Model.first()` | row or nil | First row. |
| `db.Model.where(field, value)` | array | Shorthand equality query. |
| `db.Model.orWhere(field, value)` | array | Shorthand OR query. |
| `db.Model.orderBy(column, direction?)` | array | Shorthand sorted query. |
| `db.Model.limit(n)` | array | Shorthand limited query. |
| `db.Model.offset(n)` | array | Shorthand offset query. |
| `db.Model.count()` | number | Count all rows. |
| `db.Model.exists()` | boolean | Whether any row exists. |
| `db.Model.create(data)` | row | Insert and return the created row. |
| `db.Model.update(id, data)` | number | Update by primary key; returns affected rows. |
| `db.Model.delete(id)` | number | Delete by primary key (soft delete when supported). |
| `db.Model.restore(id)` | number | Clear `deleted_at`. |
| `db.Model.forceDelete(id)` | number | Hard delete. |
| `db.Model.truncate()` | — | Delete all rows. |
| `db.Model.describe()` | array | Column metadata. |
| `db.Model.query()` | query proxy | Start a chainable query. |
| `db.Model.withTrashed()` | query proxy | Include soft-deleted rows. |
| `db.Model.onlyTrashed()` | query proxy | Only soft-deleted rows. |

Rows returned by `find`, `first`, `create`, and relationship methods also have a `save()` method:

```lua
local user = db.User.find(1)
user.name = "Alice Updated"
user:save()
```

## Query builder

```lua
local users = db.User.query()
    :select("id", "name", "email")
    :where("active", true)
    :where("age >", 18)
    :orderBy("created_at", "DESC")
    :limit(20)
    :offset(0)
    :get()
```

### Chainable methods

| Method | SQL |
|---|---|
| `:select(...)` | `SELECT` columns |
| `:where(field, value)` | `WHERE field = ?` |
| `:orWhere(field, value)` | `OR field = ?` |
| `:whereIn(field, table)` | `WHERE field IN (...)` |
| `:whereNotIn(field, table)` | `WHERE field NOT IN (...)` |
| `:whereNull(field)` | `WHERE field IS NULL` |
| `:whereNotNull(field)` | `WHERE field IS NOT NULL` |
| `:orWhereNull(field)` | `OR field IS NULL` |
| `:orWhereNotNull(field)` | `OR field IS NOT NULL` |
| `:join(table, on)` | `INNER JOIN` |
| `:leftJoin(table, on)` | `LEFT JOIN` |
| `:rightJoin(table, on)` | `RIGHT JOIN` |
| `:groupBy(...)` | `GROUP BY` |
| `:orderBy(column, direction?)` | `ORDER BY` |
| `:limit(n)` / `:offset(n)` | Pagination |
| `:withTrashed()` / `:onlyTrashed()` | Soft-delete scope |

### Terminal methods

| Method | Returns |
|---|---|
| `:get()` | Array of rows |
| `:first()` | Row or nil |
| `:count()` | Number |
| `:exists()` | Boolean |
| `:update(data)` | Affected row count |
| `:delete()` | Affected row count |

Operators are detected in the field name: `"age >"`, `"score >="`, `"name LIKE"`, `"status !="`.

## Raw SQL

```lua
local rows = db.raw(
    "SELECT id, name FROM users WHERE email = ?",
    email
)

local affected = db.raw(
    "UPDATE users SET active = ? WHERE id = ?",
    true, id
)
```

`db.raw()` returns rows for `SELECT`/`WITH`/`PRAGMA`-style statements and an affected-row count for writes. `db.sql.raw()` is the same escape hatch.

Raw SQL is disabled when `database.disable_raw_sql: true`; both `db.raw()` and `db.sql.raw()` raise an error in that mode.

## Transactions

```lua
db:transaction(function(tx)
    local user = tx.User.create({ name = "Alice", email = "alice@example.com" })
    tx.Profile.create({ user_id = user.id, bio = "Hello" })
end)
```

Returning normally commits. Raising an error rolls back. `db:begin()` returns a transaction table with `commit()`, `rollback()`, and model access:

```lua
local tx = db:begin()
local ok, err = pcall(function()
    tx.User.create({ name = "Bob" })
end)

if ok then
    tx:commit()
else
    tx:rollback()
end
```

All `db.*` calls inside `db:transaction` use the active transaction automatically.

## Relationships

Rows expose `hasMany` and `belongsTo` helpers:

```lua
local user = db.User.find(1)

-- SELECT * FROM posts WHERE user_id = ?
local posts = user:hasMany("posts"):orderBy("id", "DESC"):get()

-- SELECT * FROM users WHERE id = ?
local author = post:belongsTo("user")
```

The foreign key is derived from the related model: `posts` → `post_id` for `hasMany`, `user` → `user_id` for `belongsTo`.

## Soft deletes

If the table has a `deleted_at` column:

```lua
db.Post.delete(1)                 -- sets deleted_at
db.Post.withTrashed():get()       -- includes deleted rows
db.Post.onlyTrashed():get()       -- only deleted rows
db.Post.restore(1)                -- clears deleted_at
db.Post.forceDelete(1)            -- DELETE FROM posts
```

Soft-delete detection is cached for five minutes per table and driver.

## Pagination pattern

```lua
local function paginate(source, page, perPage)
    page = math.max(tonumber(page) or 1, 1)
    perPage = math.max(tonumber(perPage) or 20, 1)

    local total = source:count()
    local data = source
        :offset((page - 1) * perPage)
        :limit(perPage)
        :get()

    return {
        data = data,
        total = total,
        page = page,
        per_page = perPage,
        last_page = math.ceil(total / perPage),
    }
end
```

## Go API

```go
import "github.com/memran/turbine/turbine/database"

db := database.New(database.Config{
    Driver:       "sqlite",
    DSN:          "app.db",
    MaxOpen:      25,
    MaxIdle:      5,
    QueryTimeout: 30,
}, logger)

if err := db.Connect(); err != nil {
    log.Fatal(err)
}
defer db.Close()

rows, err := db.Table("users").
    Where("active", true).
    OrderBy("created_at", "DESC").
    Limit(20).
    Get()

_, err = db.Table("users").Insert(map[string]any{
    "name":  "Alice",
    "email": "alice@example.com",
})

_, err = db.Table("users").Where("id", 1).Update(map[string]any{
    "name": "Alice Updated",
})

_, err = db.Table("users").Where("id", 1).Delete()

count, err := db.Table("users").Where("active", true).Count("")
```

`database/sql` drivers must be imported by the application:

```go
import (
    _ "modernc.org/sqlite"
    _ "github.com/jackc/pgx/v5/stdlib"
    _ "github.com/go-sql-driver/mysql"
)
```

The query builder uses `?` placeholders for SQLite/MySQL and `$1, $2` for PostgreSQL.

## Related pages

- [Migrations](migrations.md)
- [CRUD example](../tutorials/crud.md)
- [Database engine deep dive](../developer-guide/database.md)
