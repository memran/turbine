# Database Engine

Located in `turbine/database/`, the engine wraps `database/sql` with a fluent query builder.

## Configuration

```yaml
database:
  driver: sqlite    # sqlite, postgres, mysql
  dsn: app.db
```

```go
db := database.New(database.Config{
    Driver:     "sqlite",
    DSN:        "app.db",
    MaxOpen:    25,
    MaxIdle:    5,
    Lifetime:   300,
    LogQueries: false,
}, logger)

db.Connect()
defer db.Close()
```

## Query Builder (Go)

```go
// Select
rows, err := db.Table("users").
    Where("active", true).
    Where("age >", 18).
    OrderBy("created_at", "DESC").
    Limit(10).
    Get()

// First
row, err := db.Table("users").Where("id", 1).First()

// Insert
result, err := db.Table("users").Insert(map[string]any{
    "name":  "Alice",
    "email": "alice@example.com",
})

// Update
result, err := db.Table("users").Where("id", 1).Update(map[string]any{
    "name": "Alice Updated",
})

// Delete
result, err := db.Table("users").Where("id", 1).Delete()

// Count
count, err := db.Table("users").Where("active", true).Count("")

// Advanced WHERE methods
qb.WhereIn("col", []any{1, 2, 3})
qb.WhereNotIn("col", []any{1, 2, 3})
qb.WhereNull("col")
qb.WhereNotNull("col")
qb.OrWhereNull("col")
qb.OrWhereNotNull("col")

// Joins
qb.Join("role_user", "role_user.user_id = users.id")
qb.LeftJoin("role_user", "role_user.user_id = users.id")
qb.RightJoin("role_user", "role_user.user_id = users.id")

// Group by
qb.GroupBy("col1", "col2")

// Select
qb.Select("col1", "col2")
```

### Where Operator Resolution

The `Where` method auto-detects operators in the column string:

| Pattern | SQL | Example |
|---|---|---|
| `"col"` | `col = ?` | `Where("id", 1)` |
| `"col >"` | `col > ?` | `Where("age >", 18)` |
| `"col !="` | `col != ?` | `Where("status !=", "archived")` |
| `"col LIKE"` | `col LIKE ?` | `Where("name LIKE", "%alice%")` |

## Query Builder → Lua Proxy

The Go QB is exposed to Lua via `db.Table:query()` (see `lua/db_module.go`). A Lua query proxy accumulates chain calls then dispatches to Go:

```go
// In buildQueryProxy — tracks chain state
type queryProxy struct {
    table   string
    wheres  []whereClause    // col, operator, value
    orders  []orderClause
    joins   []joinClause     // table, on, joinType
    groups  []string
    select_ []string
    limit   int
    offset  int
}

func (p *queryProxy) applyToBuilder(qb *database.QueryBuilder) {
    for _, w := range p.wheres {
        switch w.operator {
        case "IN":          qb.WhereIn(w.col, w.values)
        case "NOT IN":      qb.WhereNotIn(w.col, w.values)
        case "IS NULL":     qb.WhereNull(w.col)
        case "IS NOT NULL": qb.WhereNotNull(w.col)
        ...
        }
    }
    for _, j := range p.joins {
        switch j.joinType {
        case "LEFT":  qb.LeftJoin(j.table, j.on)
        case "RIGHT": qb.RightJoin(j.table, j.on)
        default:      qb.Join(j.table, j.on)
        }
    }
    if len(p.select_) > 0 { qb.Select(p.select_...) }
    if len(p.groups) > 0  { qb.GroupBy(p.groups...) }
    ...
}
```

## Raw SQL

```go
// Select
rows, err := db.Query("SELECT * FROM users WHERE active = ?", true)

// Execute
result, err := db.Exec("DELETE FROM sessions WHERE expired_at < ?", time.Now())

// Transaction
tx, err := db.Begin()
// ... operations ...
tx.Commit() // or tx.Rollback()
```

## Driver Support

Drivers must be imported in the consuming application:

```go
import _ "modernc.org/sqlite"    // Pure-Go SQLite
import _ "github.com/lib/pq"     // PostgreSQL
import _ "github.com/go-sql-driver/mysql"  // MySQL
```

The query builder uses `?` placeholders for SQLite/MySQL and `$1, $2` for PostgreSQL based on the configured driver.
