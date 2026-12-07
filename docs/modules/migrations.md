# Migrations

Turbine migrations are Lua schema descriptions, not SQL files. `turbine migrate` plans the SQL for the configured driver, runs each migration in a transaction, and records it in `schema_migrations`.

## File layout

```text
database/migrations/
├── 20261207120000_create_users_table.lua
├── 20261207120100_create_posts_table.lua
└── 20261207120200_add_published_to_posts.lua
```

The scanner only reads `*.lua` files whose names contain an underscore. The timestamp prefix determines order.

## Migration structure

```lua
return {
    name = "create_posts_table",

    up = function(schema)
        schema:create("posts", function(t)
            t:id()
            t:string("title")
            t:text("body"):nullable()
            t:boolean("published"):default(false)
            t:timestamps()
        end)
    end,

    down = function(schema)
        schema:drop("posts")
    end,
}
```

`up` is required. `down` is optional; without it the migration cannot be rolled back.

## Schema DSL

### Table operations

| Method | Description |
|---|---|
| `schema:create(name, fn)` | Create a table. |
| `schema:table(name, fn)` | Alter a table (add columns/indexes). |
| `schema:rename(from, to)` | Rename a table. |
| `schema:drop(name)` | Drop a table. |
| `schema:dropIfExists(name)` | Drop a table if present. |

### Column types

| Method | SQL type |
|---|---|
| `t:id()` / `t:bigId()` | Auto-incrementing primary key. |
| `t:string(name)` | `VARCHAR(255)`. |
| `t:text(name)` | Text. |
| `t:integer(name)` | Integer. |
| `t:bigInteger(name)` | Big integer. |
| `t:boolean(name)` | Boolean. |
| `t:float(name)` | Float. |
| `t:decimal(name, precision, scale)` | Decimal. |
| `t:json(name)` | JSON/text. |
| `t:dateTime(name)` | Date and time. |
| `t:timestamp(name)` | Timestamp. |
| `t:timestamps()` | `created_at` and `updated_at` with current-timestamp defaults. |

### Column modifiers

| Method | Description |
|---|---|
| `t:nullable()` | Allow null. |
| `t:default(value)` | Set a default. |
| `t:unique()` | Unique constraint. |
| `t:index()` | Index the current column. |
| `t:primary()` | Primary key. |
| `t:foreign(table)` | Start a foreign key to a table. |
| `t:references(column)` | Complete the foreign key with the referenced column (for example `id`). |
| `t:onDelete(action)` | `CASCADE`, `SET NULL`, etc. |
| `t:onUpdate(action)` | Update action. |

Modifiers apply to the most recently added column:

```lua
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
```

### Altering a table

```lua
schema:table("posts", function(t)
    t:string("slug"):nullable()
    t:index()
end)
```

The alter builder in this release adds columns; dropping or renaming individual columns is not part of the DSL.

## Commands

```sh
turbine migrate
turbine migrate --step 1
turbine migrate --preview true
turbine migrate status
turbine migrate list
turbine migrate rollback
turbine migrate fresh
```

- `--preview true` prints the planned SQL without executing it.
- `migrate rollback` reverts the last batch. Use the Go `RollbackCommand` for named or multi-batch rollbacks.
- `migrate fresh` drops the schema and runs every migration again. Use only in development or with explicit confirmation.
- Migrations are protected by a `migration_locks` row so concurrent runners do not apply the same batch twice.
- History is stored in `schema_migrations` with checksum, batch, duration, operator, and source.

## Seeders

Seeders live in `database/seeders/` and return a table with `run`:

```lua
-- database/seeders/UserSeeder.lua
return {
    run = function()
        execute(
            "INSERT INTO users (name, email, password) VALUES (?, ?, ?)",
            "Alice",
            "alice@example.com",
            "$2a$10$..."
        )
    end,
}
```

```sh
turbine seed UserSeeder
turbine seed all
```

The `execute(query, ...)` helper is injected by the seeder runner. Arguments are converted to strings before execution, so pass numbers as numbers and booleans as `1`/`0`. For complex data, query the database directly with a small Go command or use a structured seed script.

## Configuration

```yaml
database:
  migrations_dir: database/migrations
```

If unset, commands default to `database/migrations`.

## Go API

```go
svc, err := migration.NewService(db, "database/migrations", dispatcher, logger)
if err != nil {
    log.Fatal(err)
}

result, err := svc.Run(ctx, migration.RunCommand{
    Step:     0,
    DryRun:   false,
    Operator: "deploy",
    Source:   "ci",
})

result, err = svc.Rollback(ctx, migration.RollbackCommand{
    Step: 1,
})
```

## Related pages

- [Database](database.md)
- [CRUD example](../tutorials/crud.md)
- [CLI](cli.md)
