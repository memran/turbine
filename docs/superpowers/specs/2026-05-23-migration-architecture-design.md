# Turbine Migration Architecture — Design Spec

**Date:** 2026-05-23
**Status:** Design Approved
**Author:** Claude (AI) with user guidance

## Goal

Refactor Turbine's migration system from a CLI-driven SQL/Lua tool into an **enterprise-grade migration service** — executable from Web API, CLI, and scheduler — with a **pure Lua DSL** for schema definition and **Go-native SQL generation, validation, and execution**.

## Constraints

- Go = engine, Lua = business logic (same as rest of Turbine)
- Pure Lua DSL only — no `.sql` fallback files
- Migration engine lives in `turbine/migration/` (framework), migration files in user project (e.g., `myapp/database/migrations/`)
- Go-native SQL generation, validation, execution — Lua only defines intent
- No new command bus — use existing `events.Dispatcher` for audit
- Web access via REST API endpoints (no embedded admin panel UI)
- Preview shows static SQL plan (no live DB introspection for diff)

---

## 1. Package Structure

### Framework (`turbine/`)

```
turbine/
└── migration/                        # Core migration engine
    ├── service.go                    # MigrationService orchestrator
    ├── registry.go                   # File scanner, validator, checksums
    ├── plan.go                       # MigrationPlan (preview generation)
    ├── commands.go                   # Command types
    ├── history.go                    # schema_migrations CRUD
    ├── lock.go                       # DB advisory lock manager
    ├── audit.go                      # Event publisher wrapper
    ├── dsl/
    │   ├── schema.go                 # SchemaBuilder (top-level operations)
    │   ├── table.go                  # TableBuilder API
    │   ├── column.go                 # ColumnDef types and modifiers
    │   ├── foreign_key.go            # Foreign key definition
    │   └── index.go                  # Index/constraints
    └── sqlgen/
        ├── generator.go              # SQLGenerator interface
        ├── sqlite.go                 # SQLite dialect
        ├── postgres.go               # PostgreSQL dialect
        └── mysql.go                  # MySQL dialect
```

Also affected:
- `turbine/cli/migrate.go` — thin CLI wrappers calling service
- `turbine/http/admin_api.go` — REST API endpoints
- `turbine/lua/migration_loader.go` — load `.lua`, bind DSL proxies

### User Project (`myapp/`)

```
myapp/
├── database/
│   ├── migrations/                   # *.lua migration files
│   └── seeders/                      # seeder files
├── routes/
│   ├── admin.lua                     # admin routes (web)
│   ├── api.lua                       # public API routes
│   └── console.lua                   # CLI command definitions
└── turbine.yml                       # config (migrations dir, DB driver)
```

---

## 2. Lua Migration Definition (DSL)

### File format

```lua
-- database/migrations/20260523_create_users_table.lua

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

### Schema operations

| Method | Description |
|--------|-------------|
| `schema:create(name, fn)` | Create new table |
| `schema:table(name, fn)` | Alter existing table |
| `schema:rename(old, new)` | Rename table |
| `schema:drop(name)` | Drop table |
| `schema:dropIfExists(name)` | Drop if exists |

### Table builder methods

| Method | Returns | Description |
|--------|---------|-------------|
| `table:id()` | — | Auto-incrementing primary key |
| `table:bigId()` | — | Big integer auto-incrementing PK |
| `table:string(name)` | ColumnBuilder | VARCHAR(255) |
| `table:text(name)` | ColumnBuilder | TEXT |
| `table:integer(name)` | ColumnBuilder | INTEGER |
| `table:bigInteger(name)` | ColumnBuilder | BIGINT |
| `table:boolean(name)` | ColumnBuilder | BOOLEAN |
| `table:float(name)` | ColumnBuilder | FLOAT |
| `table:decimal(name, prec, scale)` | ColumnBuilder | DECIMAL(prec, scale) |
| `table:json(name)` | ColumnBuilder | JSON |
| `table:datetime(name)` | ColumnBuilder | DATETIME |
| `table:timestamp(name)` | ColumnBuilder | TIMESTAMP |
| `table:timestamps()` | — | Adds created_at + updated_at with defaults |

### Column builder modifiers (chainable)

| Method | Description |
|--------|-------------|
| `:nullable()` | Allow NULL |
| `:default(value)` | Set default value |
| `:unique()` | Add UNIQUE constraint |
| `:index()` | Create an INDEX on this column |
| `:primary()` | Set as PRIMARY KEY |
| `:foreign(table)` | Start FK: references table |
| `:references(column)` | FK references column |
| `:onDelete(action)` | FK on delete: cascade / restrict / set null |
| `:onUpdate(action)` | FK on update: cascade / restrict / set null |

---

## 3. Architecture: Lua → AST → SQL

```
Lua .lua file
     │
     ▼
Lua executes up()/down() with SchemaProxy
     │
     ▼
Go proxy methods build AST in Go memory ([]Operation)
     │
     ▼
Go validates AST (naming conflicts, FK refs, type checks)
     │
     ▼
Go SQLGenerator produces driver-specific SQL strings
     │
     ▼
Go executes SQL in transaction (or returns SQL for preview)
```

### Core AST types

```go
type SchemaBuilder struct {
    Operations []Operation  // ordered list
}

type Operation interface {
    Type() string
}

type CreateTableOperation struct {
    Name        string
    Columns     []*ColumnDef
    Indexes     []*IndexDef
    Constraints []*TableConstraint
}

type AlterTableOperation struct {
    Name    string
    Columns []*ColumnDef
    Indexes []*IndexDef
}

type DropTableOperation struct {
    Name      string
    IfExists  bool
}

type RenameTableOperation struct {
    From string
    To   string
}

type ColumnDef struct {
    Name          string
    Type          ColumnType
    Size          int
    Precision     int
    Scale         int
    Nullable      bool
    Default       any
    DefaultSet    bool
    Unsigned      bool
    Unique        bool
    Index         bool
    Primary       bool
    AutoIncrement bool
    ForeignKey    *ForeignKeyDef
}

type ForeignKeyDef struct {
    Column     string
    References string
    On         string
    OnDelete   string
    OnUpdate   string
}

type ColumnType int

const (
    ColumnString    ColumnType = iota
    ColumnText
    ColumnInteger
    ColumnBigInteger
    ColumnBoolean
    ColumnFloat
    ColumnDecimal
    ColumnJSON
    ColumnDateTime
    ColumnTimestamp
)
```

---

## 4. SQL Generation

### Interface

```go
type SQLGenerator interface {
    CreateTable(op *CreateTableOperation) ([]string, error)
    AlterTable(op *AlterTableOperation) ([]string, error)
    DropTable(op *DropTableOperation) ([]string, error)
    RenameTable(op *RenameTableOperation) ([]string, error)
}
```

### Driver implementations

- `sqlite.go` — SQLite (modernc.org/sqlite)
- `postgres.go` — PostgreSQL (SERIAL, BOOLEAN, JSONB, TEXT[])
- `mysql.go` — MySQL/MariaDB (AUTO_INCREMENT, TINYINT(1), JSON)

### Type mapping

| DSL Type | SQLite | PostgreSQL | MySQL |
|----------|--------|------------|-------|
| string | TEXT | VARCHAR(255) | VARCHAR(255) |
| text | TEXT | TEXT | TEXT |
| integer | INTEGER | INTEGER | INTEGER |
| bigInteger | INTEGER | BIGINT | BIGINT |
| boolean | INTEGER | BOOLEAN | TINYINT(1) |
| float | REAL | REAL | FLOAT |
| decimal | NUMERIC | DECIMAL | DECIMAL |
| json | TEXT | JSONB | JSON |
| datetime | DATETIME | TIMESTAMP | DATETIME |
| timestamp | DATETIME | TIMESTAMP | TIMESTAMP |

---

## 5. Migration Service

### Interface

```go
type Service struct {
    engine    *database.Engine
    registry  *Registry
    history   *HistoryStore
    locker    *LockManager
    audit     *AuditPublisher
    generator SQLGenerator
    logger    *slog.Logger
    dir       string
}

func NewService(engine *database.Engine, dir string, events *events.Dispatcher, logger *slog.Logger) *Service
```

### Public methods

```go
func (s *Service) Run(ctx context.Context, cmd RunCommand) (*Result, error)
func (s *Service) Rollback(ctx context.Context, cmd RollbackCommand) (*Result, error)
func (s *Service) Preview(ctx context.Context, cmd PreviewCommand) (*PreviewResult, error)
func (s *Service) Status(ctx context.Context) ([]StatusEntry, error)
func (s *Service) List(ctx context.Context) ([]FileEntry, error)
func (s *Service) Fresh(ctx context.Context, operator, source string) (*Result, error)
func (s *Service) SeederRun(ctx context.Context, name string) error
func (s *Service) SeederRunAll(ctx context.Context) error
```

### Command types

```go
type RunCommand struct {
    Step     int    // 0 = all pending, N = run N pending
    DryRun   bool   // preview only, no execution
    Operator string // "cli", "web", "scheduler"
    Source   string // "api", "console"
}

type RollbackCommand struct {
    Step     int    // 0 = last batch, N = rollback N batches
    Name     string // specific migration name (optional)
    DryRun   bool
    Operator string
    Source   string
}

type PreviewCommand struct {
    Names []string // specific migrations, empty = all pending
}
```

### Result types

```go
type Result struct {
    Applied     []MigrationRecord `json:"applied"`
    Reverted    []MigrationRecord `json:"reverted"`
    PlannedSQL  []string          `json:"planned_sql,omitempty"`
    Errors      []error           `json:"errors,omitempty"`
    Duration    time.Duration     `json:"duration"`
}

type PreviewResult struct {
    Migrations []MigrationPreview `json:"migrations"`
}

type MigrationPreview struct {
    Name string   `json:"name"`
    SQL  []string `json:"sql"`
}
```

---

## 6. Execution Flow (Run)

```
1. Acquire DB lock (migration_locks)
       │
2. Scan registry → get all file entries
       │
3. Load history → get map of already-ran migrations
       │
4. Compute pending (registry - history)
       │
5. For each pending migration:
   ┌─────────────────────────────────────┐
   │ a. RunLuaFile → get migration Lua    │
   │ b. Call up() with SchemaProxy        │
   │    → Go proxy builds AST (SchemaBuilder)
   │ c. Validate AST                      │
   │ d. Generate SQL via SQLGenerator     │
   │ e. If DryRun: append to PlannedSQL    │
   │ f. If !DryRun:                        │
   │    - BEGIN transaction                │
   │    - Execute each SQL statement       │
   │    - Record in schema_migrations      │
   │    - COMMIT                           │
   │ g. Dispatch audit event              │
   └─────────────────────────────────────┘
       │
6. Release DB lock
       │
7. Return Result
```

Same flow for Rollback, with `down()` substituted for `up()`.

---

## 7. History Table (`schema_migrations`)

```sql
CREATE TABLE schema_migrations (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,  -- driver-adaptive
    name          VARCHAR(255) NOT NULL,
    batch         INTEGER NOT NULL DEFAULT 1,
    checksum      VARCHAR(64) NOT NULL,              -- SHA256 of file content
    applied_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    duration_ms   INTEGER NOT NULL DEFAULT 0,
    success       BOOLEAN NOT NULL DEFAULT 1,
    rolled_back   BOOLEAN NOT NULL DEFAULT 0,
    operator      VARCHAR(255),                      -- "cli", "web", "scheduler"
    source        VARCHAR(255)                       -- "api", "console"
);
```

Unique constraint: `UNIQUE(name, rolled_back)` — allows a rolled-back migration to be re-applied.

---

## 8. Lock Manager

Table `migration_locks` — singleton row (id=1):

```sql
CREATE TABLE migration_locks (
    id        INTEGER PRIMARY KEY CHECK (id = 1),
    locked    BOOLEAN NOT NULL DEFAULT 0,
    locked_at DATETIME,
    locked_by VARCHAR(255),
    owner     VARCHAR(255)
);
```

Atomic CAS lock acquisition:

```sql
UPDATE migration_locks
SET locked = 1, locked_at = NOW(), locked_by = ?
WHERE id = 1 AND locked = 0;
```

- `RowsAffected == 1` → acquired
- `RowsAffected == 0` → already locked by another caller

Lock is released at the end of every service operation (defer). All callers (Web, CLI, Scheduler) share the same lock.

---

## 9. Audit Events

Dispatched via existing `events.Dispatcher`:

| Event Name | Payload |
|------------|---------|
| `migration.applied` | `{name, batch, duration_ms, operator, source}` |
| `migration.rolled_back` | `{name, batch, operator, source}` |
| `migration.failed` | `{name, error, operator, source}` |
| `migration.locked` | `{locked_by, owner}` |
| `migration.previewed` | `{name, sql_count}` |

---

## 10. Web API Endpoints

Routes registered in Turbine's router:

| Method | Path | Request Body | Response |
|--------|------|-------------|----------|
| GET | `/api/migrations/status` | — | `[]StatusEntry` |
| GET | `/api/migrations/list` | — | `[]FileEntry` |
| POST | `/api/migrations/run` | `{step, dry_run}` | `Result` |
| POST | `/api/migrations/rollback` | `{step, name, dry_run}` | `Result` |
| POST | `/api/migrations/preview` | `{names}` | `PreviewResult` |
| POST | `/api/migrations/fresh` | — | `Result` |

Responses are JSON. Authentication/authorization is assumed at the middleware level.

---

## 11. CLI Commands

Thin wrappers in `turbine/cli/migrate.go`:

```bash
turbine migrate                  # Run pending (POST /api/migrations/run)
turbine migrate --step=3         # Run 3 pending
turbine migrate --preview        # Preview SQL
turbine migrate rollback         # Rollback last batch
turbine migrate rollback --step=2
turbine migrate rollback --name=foo
turbine migrate status           # Show status table
turbine migrate list             # List migration files
turbine migrate fresh            # Fresh: drop all, re-run
```

CLI calls `migration.Service` directly (in-process), not HTTP.

---

## 12. Seeder Architecture

Seeders follow the same architectural pattern but are simpler — they contain data insertion logic, no schema operations.

### Seeder file format

```lua
-- database/seeders/UserSeeder.lua

return {
    name = "users.seed",
    run = function(db)
        db.User:create({
            name = "Alice",
            email = "alice@example.com",
        })
    end
}
```

### Seeder service

```go
type SeederService struct {
    engine *database.Engine
    dir    string
    lua    *lua.Engine  // shares runtime Lua for model access
}

func (s *SeederService) Run(ctx context.Context, name string) error
func (s *SeederService) RunAll(ctx context.Context) error
func (s *SeederService) Preview(ctx context.Context, name string) (*SeederPreview, error)
```

Seeders run AFTER migrations, use the same runtime Lua engine (for db model access), and dispatch `seeder.ran` / `seeder.failed` audit events.

---

## 13. Rollback Rules

- Rollback **never automatic** — always explicit
- Supports: last migration, N-batch rollback, or named single-migration rollback
- Web admin must confirm before executing (DryRun = true for preview, then DryRun = false to execute)
- Only migrations with a defined `down()` function can be rolled back

---

## 14. Performance Design

- **Cached registry**: file list + checksums cached; invalidated on re-scan
- **Immutable snapshot**: registry snapshotted at plan start — files added during execution don't affect current plan
- **No reflection hot path**: all dispatch is via interface method calls
- **context.Context everywhere**: cancellation, timeout, and trace support
- **Driver-adaptive SQL**: each driver gets optimized SQL generation

---

## 15. Migration from Current System

1. Build new `turbine/migration/` package alongside existing `turbine/database/migrator.go`
2. New service uses `schema_migrations` table (new schema)
3. CLI rewritten to call new service
4. Old `migrator.go` deprecated and removed
5. Seeders added as new package

This is a clean replacement, not an incremental migration. Existing apps on old migrate commands will need to re-generate migration files in Lua DSL format.

---

## 16. Open Questions

- Permission model for Web API endpoints (TBD — likely middleware-based)
- Role-based access: admin vs operator vs viewer for migrations
- Migration file timestamp convention: auto-generated or manual?
