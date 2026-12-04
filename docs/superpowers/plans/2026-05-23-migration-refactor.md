# Migration Architecture Refactor — Implementation Plan

> **For agentic workers:** Use subagent-driven-development or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Refactor migration system from CLI-only SQL/Lua tool into an enterprise-grade Lua DSL → AST → SQL generation service, callable from CLI, Web API, and scheduler.

**Architecture:** Lua migration files define schema via a fluent DSL. Go proxy methods build an AST in memory. A driver-specific SQLGenerator converts the AST to SQL. A MigrationService orchestrates loading, validation, plan generation, transactional execution, history recording, and audit events. Seeders follow the same pattern for data insertion.

**Tech Stack:** Go 1.22+, gopher-lua, chi router, modernc.org/sqlite, pgx, go-sql-driver/mysql

---

## Phase 1: Core DSL Types

### Task 1: Column types and ColumnDef

**Files:**
- Create: `turbine/migration/dsl/column.go`

- [ ] **Step 1: Create column definitions**

```go
// turbine/migration/dsl/column.go
package dsl

import "fmt"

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

func (c ColumnType) String() string {
	switch c {
	case ColumnString:
		return "string"
	case ColumnText:
		return "text"
	case ColumnInteger:
		return "integer"
	case ColumnBigInteger:
		return "bigInteger"
	case ColumnBoolean:
		return "boolean"
	case ColumnFloat:
		return "float"
	case ColumnDecimal:
		return "decimal"
	case ColumnJSON:
		return "json"
	case ColumnDateTime:
		return "datetime"
	case ColumnTimestamp:
		return "timestamp"
	default:
		return "unknown"
	}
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
	Unique        bool
	Index         bool
	Primary       bool
	AutoIncrement bool
	ForeignKey    *ForeignKeyDef
}

func (c *ColumnDef) Validate() error {
	if c.Name == "" {
		return fmt.Errorf("column name is required")
	}
	if c.Type.String() == "unknown" {
		return fmt.Errorf("unknown column type for %s", c.Name)
	}
	return nil
}
```

- [ ] **Step 2: Build and verify**

```bash
go build ./turbine/migration/dsl/...
```

Expected: compiles cleanly.

---

### Task 2: ForeignKey and Index definitions

**Files:**
- Create: `turbine/migration/dsl/foreign_key.go`
- Create: `turbine/migration/dsl/index.go`

- [ ] **Step 1: Create ForeignKeyDef**

```go
// turbine/migration/dsl/foreign_key.go
package dsl

type ForeignKeyDef struct {
	Column     string
	References string
	On         string
	OnDelete   string
	OnUpdate   string
}
```

- [ ] **Step 2: Create IndexDef**

```go
// turbine/migration/dsl/index.go
package dsl

type IndexDef struct {
	Name    string
	Columns []string
	Unique  bool
}
```

- [ ] **Step 3: Build and verify**

```bash
go build ./turbine/migration/dsl/...
```

---

### Task 3: TableBuilder (fluent API for table operations)

**Files:**
- Create: `turbine/migration/dsl/table.go`

- [ ] **Step 1: Define CreateTableOp and AlterTableOp**

```go
// turbine/migration/dsl/table.go
package dsl

type CreateTableOp struct {
	Name    string
	Columns []*ColumnDef
	Indexes []*IndexDef
}

type AlterTableOp struct {
	Name    string
	Columns []*ColumnDef
	Indexes []*IndexDef
}
```

- [ ] **Step 2: Define TableBuilder with fluent methods**

```go
type TableBuilder struct {
	Create *CreateTableOp
	Alter  *AlterTableOp
	current *ColumnDef
}

func NewCreateTableBuilder(name string) *TableBuilder {
	return &TableBuilder{
		Create: &CreateTableOp{Name: name},
	}
}

func NewAlterTableBuilder(name string) *TableBuilder {
	return &TableBuilder{
		Alter: &AlterTableOp{Name: name},
	}
}

func (tb *TableBuilder) addColumn(def *ColumnDef) {
	if tb.Create != nil {
		tb.Create.Columns = append(tb.Create.Columns, def)
	} else if tb.Alter != nil {
		tb.Alter.Columns = append(tb.Alter.Columns, def)
	}
	tb.current = def
}

func (tb *TableBuilder) ID() *TableBuilder {
	tb.addColumn(&ColumnDef{
		Name:          "id",
		Type:          ColumnBigInteger,
		AutoIncrement: true,
		Primary:       true,
	})
	return tb
}

func (tb *TableBuilder) BigID() *TableBuilder {
	tb.addColumn(&ColumnDef{
		Name:          "id",
		Type:          ColumnBigInteger,
		AutoIncrement: true,
		Primary:       true,
	})
	return tb
}

func (tb *TableBuilder) String(name string) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnString, Size: 255})
	return tb
}

func (tb *TableBuilder) Text(name string) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnText})
	return tb
}

func (tb *TableBuilder) Integer(name string) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnInteger})
	return tb
}

func (tb *TableBuilder) BigInteger(name string) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnBigInteger})
	return tb
}

func (tb *TableBuilder) Boolean(name string) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnBoolean})
	return tb
}

func (tb *TableBuilder) Float(name string) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnFloat})
	return tb
}

func (tb *TableBuilder) Decimal(name string, precision, scale int) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnDecimal, Precision: precision, Scale: scale})
	return tb
}

func (tb *TableBuilder) JSON(name string) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnJSON})
	return tb
}

func (tb *TableBuilder) DateTime(name string) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnDateTime})
	return tb
}

func (tb *TableBuilder) Timestamp(name string) *TableBuilder {
	tb.addColumn(&ColumnDef{Name: name, Type: ColumnTimestamp})
	return tb
}

func (tb *TableBuilder) Timestamps() *TableBuilder {
	tb.addColumn(&ColumnDef{
		Name:    "created_at",
		Type:    ColumnDateTime,
		Default: "CURRENT_TIMESTAMP",
		DefaultSet: true,
	})
	tb.addColumn(&ColumnDef{
		Name:    "updated_at",
		Type:    ColumnDateTime,
		Default: "CURRENT_TIMESTAMP",
		DefaultSet: true,
	})
	return tb
}

func (tb *TableBuilder) Nullable() *TableBuilder {
	if tb.current != nil {
		tb.current.Nullable = true
	}
	return tb
}

func (tb *TableBuilder) Default(value any) *TableBuilder {
	if tb.current != nil {
		tb.current.Default = value
		tb.current.DefaultSet = true
	}
	return tb
}

func (tb *TableBuilder) Unique() *TableBuilder {
	if tb.current != nil {
		tb.current.Unique = true
	}
	return tb
}

func (tb *TableBuilder) Index(name ...string) *TableBuilder {
	if tb.current != nil {
		tb.current.Index = true
	}
	return tb
}

func (tb *TableBuilder) Primary() *TableBuilder {
	if tb.current != nil {
		tb.current.Primary = true
	}
	return tb
}

func (tb *TableBuilder) Foreign(table string) *TableBuilder {
	if tb.current != nil {
		tb.current.ForeignKey = &ForeignKeyDef{
			Column: tb.current.Name,
			On:     table,
		}
	}
	return tb
}

func (tb *TableBuilder) References(column string) *TableBuilder {
	if tb.current != nil && tb.current.ForeignKey != nil {
		tb.current.ForeignKey.References = column
	}
	return tb
}

func (tb *TableBuilder) OnDelete(action string) *TableBuilder {
	if tb.current != nil && tb.current.ForeignKey != nil {
		tb.current.ForeignKey.OnDelete = action
	}
	return tb
}

func (tb *TableBuilder) OnUpdate(action string) *TableBuilder {
	if tb.current != nil && tb.current.ForeignKey != nil {
		tb.current.ForeignKey.OnUpdate = action
	}
	return tb
}
```

- [ ] **Step 3: Build and verify**

```bash
go build ./turbine/migration/dsl/...
```

---

### Task 4: SchemaBuilder and commands

**Files:**
- Create: `turbine/migration/dsl/schema.go`
- Create: `turbine/migration/commands.go`

- [ ] **Step 1: Define DropTableOp and RenameTableOp in schema.go**

```go
// turbine/migration/dsl/schema.go
package dsl

type DropTableOp struct {
	Name     string
	IfExists bool
}

type RenameTableOp struct {
	From string
	To   string
}
```

- [ ] **Step 2: Define SchemaBuilder**

```go
type SchemaBuilder struct {
	CreateTables []*CreateTableOp
	AlterTables  []*AlterTableOp
	DropTables   []*DropTableOp
	RenameTables []*RenameTableOp
}

func NewSchemaBuilder() *SchemaBuilder {
	return &SchemaBuilder{}
}

func (sb *SchemaBuilder) Create(name string, fn func(tb *TableBuilder)) {
	tb := NewCreateTableBuilder(name)
	fn(tb)
	sb.CreateTables = append(sb.CreateTables, tb.Create)
}

func (sb *SchemaBuilder) Table(name string, fn func(tb *TableBuilder)) {
	tb := NewAlterTableBuilder(name)
	fn(tb)
	sb.AlterTables = append(sb.AlterTables, tb.Alter)
}

func (sb *SchemaBuilder) Rename(from, to string) {
	sb.RenameTables = append(sb.RenameTables, &RenameTableOp{From: from, To: to})
}

func (sb *SchemaBuilder) Drop(name string) {
	sb.DropTables = append(sb.DropTables, &DropTableOp{Name: name})
}

func (sb *SchemaBuilder) DropIfExists(name string) {
	sb.DropTables = append(sb.DropTables, &DropTableOp{Name: name, IfExists: true})
}
```

- [ ] **Step 3: Create command types**

```go
// turbine/migration/commands.go
package migration

import "time"

type RunCommand struct {
	Step     int
	DryRun   bool
	Operator string
	Source   string
}

type RollbackCommand struct {
	Step     int
	Name     string
	DryRun   bool
	Operator string
	Source   string
}

type PreviewCommand struct {
	Names []string
}

type MigrationRecord struct {
	Name       string    `json:"name"`
	Batch      int       `json:"batch"`
	Checksum   string    `json:"checksum"`
	AppliedAt  time.Time `json:"applied_at"`
	DurationMS int64     `json:"duration_ms"`
	Success    bool      `json:"success"`
	RolledBack bool      `json:"rolled_back"`
	Operator   string    `json:"operator,omitempty"`
	Source     string    `json:"source,omitempty"`
}

type Result struct {
	Applied    []MigrationRecord `json:"applied"`
	Reverted   []MigrationRecord `json:"reverted"`
	PlannedSQL []string          `json:"planned_sql,omitempty"`
	Errors     []string          `json:"errors,omitempty"`
	Duration   time.Duration     `json:"duration"`
}

type StatusEntry struct {
	Name   string `json:"name"`
	Batch  int    `json:"batch"`
	Status string `json:"status"` // "Ran" or "Pending"
}

type FileEntry struct {
	Name      string `json:"name"`
	Timestamp string `json:"timestamp"`
}

type PreviewResult struct {
	Migrations []MigrationPreview `json:"migrations"`
}

type MigrationPreview struct {
	Name string   `json:"name"`
	SQL  []string `json:"sql"`
}
```

- [ ] **Step 4: Build and verify**

```bash
go build ./turbine/migration/... ./turbine/migration/dsl/...
```

---

## Phase 2: SQL Generator

### Task 5: SQLGenerator interface

**Files:**
- Create: `turbine/migration/sqlgen/generator.go`

- [ ] **Step 1: Define SQLGenerator interface**

```go
// turbine/migration/sqlgen/generator.go
package sqlgen

import "github.com/memran/turbine/turbine/migration/dsl"

type SQLGenerator interface {
	CreateTable(op *dsl.CreateTableOp) ([]string, error)
	AlterTable(op *dsl.AlterTableOp) ([]string, error)
	DropTable(op *dsl.DropTableOp) ([]string, error)
	RenameTable(op *dsl.RenameTableOp) ([]string, error)
}
```

- [ ] **Step 2: Build**

```bash
go build ./turbine/migration/sqlgen/...
```

---

### Task 6: SQLite SQL generator

**Files:**
- Create: `turbine/migration/sqlgen/sqlite.go`

- [ ] **Step 1: Implement SQLite generator**

```go
// turbine/migration/sqlgen/sqlite.go
package sqlgen

import (
	"fmt"
	"strings"

	"github.com/memran/turbine/turbine/migration/dsl"
)

type SQLiteGenerator struct{}

func NewSQLiteGenerator() *SQLiteGenerator {
	return &SQLiteGenerator{}
}

func (g *SQLiteGenerator) CreateTable(op *dsl.CreateTableOp) ([]string, error) {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("CREATE TABLE %s (\n", op.Name))

	parts := make([]string, 0, len(op.Columns)+len(op.Indexes))
	for _, col := range op.Columns {
		parts = append(parts, "  "+g.columnSQL(col))
	}
	for _, idx := range op.Indexes {
		parts = append(parts, g.indexSQL(idx))
	}
	b.WriteString(strings.Join(parts, ",\n"))
	b.WriteString("\n);")
	return []string{b.String()}, nil
}

func (g *SQLiteGenerator) AlterTable(op *dsl.AlterTableOp) ([]string, error) {
	var queries []string
	for _, col := range op.Columns {
		queries = append(queries, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s;", op.Name, g.columnSQL(col)))
	}
	return queries, nil
}

func (g *SQLiteGenerator) DropTable(op *dsl.DropTableOp) ([]string, error) {
	if op.IfExists {
		return []string{fmt.Sprintf("DROP TABLE IF EXISTS %s;", op.Name)}, nil
	}
	return []string{fmt.Sprintf("DROP TABLE %s;", op.Name)}, nil
}

func (g *SQLiteGenerator) RenameTable(op *dsl.RenameTableOp) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s RENAME TO %s;", op.From, op.To)}, nil
}

func (g *SQLiteGenerator) columnSQL(col *dsl.ColumnDef) string {
	var parts []string
	parts = append(parts, col.Name)

	switch col.Type {
	case dsl.ColumnString:
		if col.Size > 0 {
			parts = append(parts, fmt.Sprintf("TEXT")) // SQLite uses TEXT for VARCHAR
		} else {
			parts = append(parts, "TEXT")
		}
	case dsl.ColumnText:
		parts = append(parts, "TEXT")
	case dsl.ColumnInteger:
		parts = append(parts, "INTEGER")
	case dsl.ColumnBigInteger:
		parts = append(parts, "INTEGER")
	case dsl.ColumnBoolean:
		parts = append(parts, "INTEGER")
	case dsl.ColumnFloat:
		parts = append(parts, "REAL")
	case dsl.ColumnDecimal:
		if col.Precision > 0 {
			parts = append(parts, fmt.Sprintf("NUMERIC(%d,%d)", col.Precision, col.Scale))
		} else {
			parts = append(parts, "NUMERIC")
		}
	case dsl.ColumnJSON:
		parts = append(parts, "TEXT")
	case dsl.ColumnDateTime:
		parts = append(parts, "DATETIME")
	case dsl.ColumnTimestamp:
		parts = append(parts, "DATETIME")
	}

	if col.Primary && col.AutoIncrement {
		parts = append(parts, "PRIMARY KEY AUTOINCREMENT")
	} else if col.Primary {
		parts = append(parts, "PRIMARY KEY")
	}

	if !col.Nullable {
		parts = append(parts, "NOT NULL")
	}

	if col.DefaultSet {
		switch v := col.Default.(type) {
		case string:
			if v == "CURRENT_TIMESTAMP" {
				parts = append(parts, fmt.Sprintf("DEFAULT %s", v))
			} else {
				parts = append(parts, fmt.Sprintf("DEFAULT '%s'", strings.ReplaceAll(v, "'", "''")))
			}
		case bool:
			if v {
				parts = append(parts, "DEFAULT 1")
			} else {
				parts = append(parts, "DEFAULT 0")
			}
		case int, int64, float64:
			parts = append(parts, fmt.Sprintf("DEFAULT %v", v))
		case nil:
			parts = append(parts, "DEFAULT NULL")
		}
	}

	if col.Unique {
		parts = append(parts, "UNIQUE")
	}

	if col.ForeignKey != nil {
		fk := col.ForeignKey
		fkSQL := fmt.Sprintf("REFERENCES %s(%s)", fk.On, fk.References)
		if fk.OnDelete != "" {
			fkSQL += fmt.Sprintf(" ON DELETE %s", strings.ToUpper(fk.OnDelete))
		}
		if fk.OnUpdate != "" {
			fkSQL += fmt.Sprintf(" ON UPDATE %s", strings.ToUpper(fk.OnUpdate))
		}
		parts = append(parts, fkSQL)
	}

	return strings.Join(parts, " ")
}

func (g *SQLiteGenerator) indexSQL(idx *dsl.IndexDef) string {
	unique := ""
	if idx.Unique {
		unique = "UNIQUE "
	}
	return fmt.Sprintf("  %sINDEX %s (%s)", unique, idx.Name, strings.Join(idx.Columns, ", "))
}
```

- [ ] **Step 2: Build**

```bash
go build ./turbine/migration/sqlgen/...
```

---

### Task 7: PostgreSQL SQL generator

**Files:**
- Create: `turbine/migration/sqlgen/postgres.go`

- [ ] **Step 1: Implement PostgreSQL generator**

```go
// turbine/migration/sqlgen/postgres.go
package sqlgen

import (
	"fmt"
	"strings"

	"github.com/memran/turbine/turbine/migration/dsl"
)

type PostgresGenerator struct{}

func NewPostgresGenerator() *PostgresGenerator {
	return &PostgresGenerator{}
}

func (g *PostgresGenerator) CreateTable(op *dsl.CreateTableOp) ([]string, error) {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("CREATE TABLE %s (\n", op.Name))

	parts := make([]string, 0, len(op.Columns)+len(op.Indexes))
	for _, col := range op.Columns {
		parts = append(parts, "  "+g.columnSQL(col))
	}
	for _, idx := range op.Indexes {
		parts = append(parts, g.indexSQL(idx))
	}
	b.WriteString(strings.Join(parts, ",\n"))
	b.WriteString("\n);")
	return []string{b.String()}, nil
}

func (g *PostgresGenerator) AlterTable(op *dsl.AlterTableOp) ([]string, error) {
	var queries []string
	for _, col := range op.Columns {
		queries = append(queries, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s;", op.Name, g.columnSQL(col)))
	}
	return queries, nil
}

func (g *PostgresGenerator) DropTable(op *dsl.DropTableOp) ([]string, error) {
	if op.IfExists {
		return []string{fmt.Sprintf("DROP TABLE IF EXISTS %s;", op.Name)}, nil
	}
	return []string{fmt.Sprintf("DROP TABLE %s;", op.Name)}, nil
}

func (g *PostgresGenerator) RenameTable(op *dsl.RenameTableOp) ([]string, error) {
	return []string{fmt.Sprintf("ALTER TABLE %s RENAME TO %s;", op.From, op.To)}, nil
}

func (g *PostgresGenerator) columnSQL(col *dsl.ColumnDef) string {
	var parts []string
	parts = append(parts, fmt.Sprintf(`"%s"`, col.Name))

	switch col.Type {
	case dsl.ColumnString:
		size := col.Size
		if size == 0 {
			size = 255
		}
		parts = append(parts, fmt.Sprintf("VARCHAR(%d)", size))
	case dsl.ColumnText:
		parts = append(parts, "TEXT")
	case dsl.ColumnInteger:
		parts = append(parts, "INTEGER")
	case dsl.ColumnBigInteger:
		if col.AutoIncrement {
			parts = append(parts, "BIGSERIAL")
			return strings.Join(parts, " ") // skip NOT NULL, PRIMARY KEY for serial
		}
		parts = append(parts, "BIGINT")
	case dsl.ColumnBoolean:
		parts = append(parts, "BOOLEAN")
	case dsl.ColumnFloat:
		parts = append(parts, "REAL")
	case dsl.ColumnDecimal:
		if col.Precision > 0 {
			parts = append(parts, fmt.Sprintf("DECIMAL(%d,%d)", col.Precision, col.Scale))
		} else {
			parts = append(parts, "DECIMAL")
		}
	case dsl.ColumnJSON:
		parts = append(parts, "JSONB")
	case dsl.ColumnDateTime:
		parts = append(parts, "TIMESTAMP")
	case dsl.ColumnTimestamp:
		parts = append(parts, "TIMESTAMP")
	}

	if col.Primary {
		parts = append(parts, "PRIMARY KEY")
	}

	if !col.Nullable {
		parts = append(parts, "NOT NULL")
	}

	if col.DefaultSet {
		switch v := col.Default.(type) {
		case string:
			if v == "CURRENT_TIMESTAMP" {
				parts = append(parts, fmt.Sprintf("DEFAULT %s", v))
			} else {
				parts = append(parts, fmt.Sprintf("DEFAULT '%s'", strings.ReplaceAll(v, "'", "''")))
			}
		case bool:
			parts = append(parts, fmt.Sprintf("DEFAULT %t", v))
		case int, int64, float64:
			parts = append(parts, fmt.Sprintf("DEFAULT %v", v))
		case nil:
			parts = append(parts, "DEFAULT NULL")
		}
	}

	if col.Unique {
		parts = append(parts, "UNIQUE")
	}

	if col.ForeignKey != nil {
		fk := col.ForeignKey
		fkSQL := fmt.Sprintf("REFERENCES %s(%s)", fk.On, fk.References)
		if fk.OnDelete != "" {
			fkSQL += fmt.Sprintf(" ON DELETE %s", strings.ToUpper(fk.OnDelete))
		}
		if fk.OnUpdate != "" {
			fkSQL += fmt.Sprintf(" ON UPDATE %s", strings.ToUpper(fk.OnUpdate))
		}
		parts = append(parts, fkSQL)
	}

	return strings.Join(parts, " ")
}

func (g *PostgresGenerator) indexSQL(idx *dsl.IndexDef) string {
	unique := ""
	if idx.Unique {
		unique = "UNIQUE "
	}
	return fmt.Sprintf("  %sINDEX %s (%s)", unique, idx.Name, strings.Join(idx.Columns, ", "))
}
```

- [ ] **Step 2: Build**

```bash
go build ./turbine/migration/sqlgen/...
```

---

### Task 8: MySQL SQL generator

**Files:**
- Create: `turbine/migration/sqlgen/mysql.go`

- [ ] **Step 1: Implement MySQL generator**

```go
// turbine/migration/sqlgen/mysql.go
package sqlgen

import (
	"fmt"
	"strings"

	"github.com/memran/turbine/turbine/migration/dsl"
)

type MySQLGenerator struct{}

func NewMySQLGenerator() *MySQLGenerator {
	return &MySQLGenerator{}
}

func (g *MySQLGenerator) CreateTable(op *dsl.CreateTableOp) ([]string, error) {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("CREATE TABLE %s (\n", op.Name))

	parts := make([]string, 0, len(op.Columns)+len(op.Indexes))
	for _, col := range op.Columns {
		parts = append(parts, "  "+g.columnSQL(col))
	}
	for _, idx := range op.Indexes {
		parts = append(parts, g.indexSQL(idx))
	}
	b.WriteString(strings.Join(parts, ",\n"))
	b.WriteString(fmt.Sprintf("\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;"))
	return []string{b.String()}, nil
}

func (g *MySQLGenerator) AlterTable(op *dsl.AlterTableOp) ([]string, error) {
	var queries []string
	for _, col := range op.Columns {
		queries = append(queries, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s;", op.Name, g.columnSQL(col)))
	}
	return queries, nil
}

func (g *MySQLGenerator) DropTable(op *dsl.DropTableOp) ([]string, error) {
	if op.IfExists {
		return []string{fmt.Sprintf("DROP TABLE IF EXISTS %s;", op.Name)}, nil
	}
	return []string{fmt.Sprintf("DROP TABLE %s;", op.Name)}, nil
}

func (g *MySQLGenerator) RenameTable(op *dsl.RenameTableOp) ([]string, error) {
	return []string{fmt.Sprintf("RENAME TABLE %s TO %s;", op.From, op.To)}, nil
}

func (g *MySQLGenerator) columnSQL(col *dsl.ColumnDef) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("`%s`", col.Name))

	switch col.Type {
	case dsl.ColumnString:
		size := col.Size
		if size == 0 {
			size = 255
		}
		parts = append(parts, fmt.Sprintf("VARCHAR(%d)", size))
	case dsl.ColumnText:
		parts = append(parts, "TEXT")
	case dsl.ColumnInteger:
		parts = append(parts, "INT")
	case dsl.ColumnBigInteger:
		parts = append(parts, "BIGINT")
	case dsl.ColumnBoolean:
		parts = append(parts, "TINYINT(1)")
	case dsl.ColumnFloat:
		parts = append(parts, "FLOAT")
	case dsl.ColumnDecimal:
		if col.Precision > 0 {
			parts = append(parts, fmt.Sprintf("DECIMAL(%d,%d)", col.Precision, col.Scale))
		} else {
			parts = append(parts, "DECIMAL(10,0)")
		}
	case dsl.ColumnJSON:
		parts = append(parts, "JSON")
	case dsl.ColumnDateTime:
		parts = append(parts, "DATETIME")
	case dsl.ColumnTimestamp:
		parts = append(parts, "TIMESTAMP")
	}

	if col.Primary && col.AutoIncrement {
		parts = append(parts, "AUTO_INCREMENT PRIMARY KEY")
	} else if col.Primary {
		parts = append(parts, "PRIMARY KEY")
	}

	if !col.Nullable {
		parts = append(parts, "NOT NULL")
	}

	if col.DefaultSet {
		switch v := col.Default.(type) {
		case string:
			if v == "CURRENT_TIMESTAMP" {
				parts = append(parts, fmt.Sprintf("DEFAULT %s", v))
			} else {
				parts = append(parts, fmt.Sprintf("DEFAULT '%s'", strings.ReplaceAll(v, "'", "\\'")))
			}
		case bool:
			if v {
				parts = append(parts, "DEFAULT 1")
			} else {
				parts = append(parts, "DEFAULT 0")
			}
		case int, int64, float64:
			parts = append(parts, fmt.Sprintf("DEFAULT %v", v))
		case nil:
			parts = append(parts, "DEFAULT NULL")
		}
	}

	if col.Unique {
		parts = append(parts, "UNIQUE")
	}

	if col.ForeignKey != nil {
		fk := col.ForeignKey
		fkSQL := fmt.Sprintf("REFERENCES %s(%s)", fk.On, fk.References)
		if fk.OnDelete != "" {
			fkSQL += fmt.Sprintf(" ON DELETE %s", strings.ToUpper(fk.OnDelete))
		}
		if fk.OnUpdate != "" {
			fkSQL += fmt.Sprintf(" ON UPDATE %s", strings.ToUpper(fk.OnUpdate))
		}
		parts = append(parts, fkSQL)
	}

	return strings.Join(parts, " ")
}

func (g *MySQLGenerator) indexSQL(idx *dsl.IndexDef) string {
	unique := ""
	if idx.Unique {
		unique = "UNIQUE "
	}
	cols := make([]string, len(idx.Columns))
	for i, c := range idx.Columns {
		cols[i] = fmt.Sprintf("`%s`", c)
	}
	return fmt.Sprintf("  %sINDEX %s (%s)", unique, idx.Name, strings.Join(cols, ", "))
}
```

- [ ] **Step 2: Build**

```bash
go build ./turbine/migration/sqlgen/...
```

---

## Phase 3: Service Layer

### Task 9: History store

**Files:**
- Create: `turbine/migration/history.go`

- [ ] **Step 1: Implement HistoryStore**

```go
// turbine/migration/history.go
package migration

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/memran/turbine/turbine/database"
)

type HistoryStore struct {
	engine    *database.Engine
	tableName string
}

func NewHistoryStore(engine *database.Engine) *HistoryStore {
	return &HistoryStore{
		engine:    engine,
		tableName: "schema_migrations",
	}
}

func (h *HistoryStore) EnsureTable() error {
	var query string
	switch h.engine.Driver() {
	case "postgres":
		query = `CREATE TABLE IF NOT EXISTS schema_migrations (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			batch INTEGER NOT NULL DEFAULT 1,
			checksum VARCHAR(64) NOT NULL,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			duration_ms BIGINT NOT NULL DEFAULT 0,
			success BOOLEAN NOT NULL DEFAULT true,
			rolled_back BOOLEAN NOT NULL DEFAULT false,
			operator VARCHAR(255),
			source VARCHAR(255)
		)`
	case "mysql":
		query = `CREATE TABLE IF NOT EXISTS schema_migrations (
			id INTEGER AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			batch INTEGER NOT NULL DEFAULT 1,
			checksum VARCHAR(64) NOT NULL,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			duration_ms BIGINT NOT NULL DEFAULT 0,
			success TINYINT(1) NOT NULL DEFAULT 1,
			rolled_back TINYINT(1) NOT NULL DEFAULT 0,
			operator VARCHAR(255),
			source VARCHAR(255)
		)`
	default:
		query = `CREATE TABLE IF NOT EXISTS schema_migrations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name VARCHAR(255) NOT NULL,
			batch INTEGER NOT NULL DEFAULT 1,
			checksum VARCHAR(64) NOT NULL,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			duration_ms INTEGER NOT NULL DEFAULT 0,
			success INTEGER NOT NULL DEFAULT 1,
			rolled_back INTEGER NOT NULL DEFAULT 0,
			operator VARCHAR(255),
			source VARCHAR(255)
		)`
	}

	_, err := h.engine.Exec(query)
	return err
}

func (h *HistoryStore) Record(tx *sql.Tx, name, checksum string, batch int, duration time.Duration, operator, source string) error {
	var query string
	switch h.engine.Driver() {
	case "postgres":
		query = `INSERT INTO schema_migrations (name, batch, checksum, applied_at, duration_ms, success, rolled_back, operator, source)
			VALUES ($1, $2, $3, $4, $5, true, false, $6, $7)`
	default:
		query = `INSERT INTO schema_migrations (name, batch, checksum, applied_at, duration_ms, success, rolled_back, operator, source)
			VALUES (?, ?, ?, ?, ?, 1, 0, ?, ?)`
	}
	_, err := tx.Exec(query, name, batch, checksum, time.Now(), duration.Milliseconds(), operator, source)
	return err
}

func (h *HistoryStore) GetRan() (map[string]MigrationRecord, error) {
	query := `SELECT name, batch, checksum, applied_at, duration_ms, success, rolled_back, COALESCE(operator,''), COALESCE(source,'')
		FROM schema_migrations
		WHERE rolled_back = 0
		ORDER BY id ASC`

	rows, err := h.engine.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]MigrationRecord)
	for rows.Next() {
		var r MigrationRecord
		var successInt, rolledBackInt int
		if err := rows.Scan(&r.Name, &r.Batch, &r.Checksum, &r.AppliedAt, &r.DurationMS, &successInt, &rolledBackInt, &r.Operator, &r.Source); err != nil {
			return nil, err
		}
		r.Success = successInt != 0
		r.RolledBack = rolledBackInt != 0
		result[r.Name] = r
	}
	return result, rows.Err()
}

func (h *HistoryStore) GetLastBatch() (int, error) {
	var batch int
	switch h.engine.Driver() {
	case "postgres":
		_ = h.engine.QueryRow("SELECT COALESCE(MAX(batch), 0) FROM schema_migrations").Scan(&batch)
	default:
		_ = h.engine.QueryRow("SELECT COALESCE(MAX(batch), 0) FROM schema_migrations").Scan(&batch)
	}
	return batch, nil
}

func (h *HistoryStore) GetByBatch(batch int) ([]MigrationRecord, error) {
	query := `SELECT name, batch, checksum, applied_at, duration_ms, success, rolled_back, COALESCE(operator,''), COALESCE(source,'')
		FROM schema_migrations
		WHERE batch = ? AND rolled_back = 0
		ORDER BY id DESC`

	rows, err := h.engine.Query(query, batch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []MigrationRecord
	for rows.Next() {
		var r MigrationRecord
		var successInt, rolledBackInt int
		if err := rows.Scan(&r.Name, &r.Batch, &r.Checksum, &r.AppliedAt, &r.DurationMS, &successInt, &rolledBackInt, &r.Operator, &r.Source); err != nil {
			return nil, err
		}
		r.Success = successInt != 0
		r.RolledBack = rolledBackInt != 0
		records = append(records, r)
	}
	return records, rows.Err()
}

func (h *HistoryStore) MarkRolledBack(tx *sql.Tx, names []string) error {
	for _, name := range names {
		query := `UPDATE schema_migrations SET rolled_back = 1 WHERE name = ?`
		if h.engine.Driver() == "postgres" {
			query = `UPDATE schema_migrations SET rolled_back = true WHERE name = $1`
		}
		if _, err := tx.Exec(query, name); err != nil {
			return fmt.Errorf("failed to mark %s as rolled back: %w", name, err)
		}
	}
	return nil
}

func (h *HistoryStore) GetAll() ([]StatusEntry, error) {
	query := `SELECT name, batch FROM schema_migrations WHERE rolled_back = 0 ORDER BY id ASC`
	rows, err := h.engine.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []StatusEntry
	for rows.Next() {
		var e StatusEntry
		if err := rows.Scan(&e.Name, &e.Batch); err != nil {
			return nil, err
		}
		e.Status = "Ran"
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func (h *HistoryStore) DropAll() error {
	query := `DELETE FROM schema_migrations`
	_, err := h.engine.Exec(query)
	return err
}
```

- [ ] **Step 2: Build**

```bash
go build ./turbine/migration/...
```

---

### Task 10: Lock manager

**Files:**
- Create: `turbine/migration/lock.go`

- [ ] **Step 1: Implement LockManager**

```go
// turbine/migration/lock.go
package migration

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/memran/turbine/turbine/database"
)

type LockManager struct {
	engine *database.Engine
}

func NewLockManager(engine *database.Engine) *LockManager {
	return &LockManager{engine: engine}
}

func (lm *LockManager) EnsureTable() error {
	var query string
	switch lm.engine.Driver() {
	case "postgres":
		query = `CREATE TABLE IF NOT EXISTS migration_locks (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			locked BOOLEAN NOT NULL DEFAULT false,
			locked_at TIMESTAMP,
			locked_by VARCHAR(255),
			owner VARCHAR(255)
		)`
	case "mysql":
		query = `CREATE TABLE IF NOT EXISTS migration_locks (
			id INTEGER PRIMARY KEY,
			locked TINYINT(1) NOT NULL DEFAULT 0,
			locked_at DATETIME,
			locked_by VARCHAR(255),
			owner VARCHAR(255)
		)`
	default:
		query = `CREATE TABLE IF NOT EXISTS migration_locks (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			locked INTEGER NOT NULL DEFAULT 0,
			locked_at DATETIME,
			locked_by VARCHAR(255),
			owner VARCHAR(255)
		)`
	}

	_, err := lm.engine.Exec(query)
	if err != nil {
		return err
	}

	var count int
	if err := lm.engine.QueryRow("SELECT COUNT(*) FROM migration_locks").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		_, err = lm.engine.Exec("INSERT INTO migration_locks (id, locked) VALUES (1, 0)")
	}
	return err
}

func (lm *LockManager) Acquire(ctx context.Context) error {
	hostname, _ := os.Hostname()

	var query string
	switch lm.engine.Driver() {
	case "postgres":
		query = `UPDATE migration_locks SET locked = true, locked_at = $1, locked_by = $2 WHERE id = 1 AND locked = false`
	default:
		query = `UPDATE migration_locks SET locked = 1, locked_at = ?, locked_by = ? WHERE id = 1 AND locked = 0`
	}

	result, err := lm.engine.Exec(query, time.Now(), hostname)
	if err != nil {
		return fmt.Errorf("failed to acquire migration lock: %w", err)
	}

	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("migration lock is held by another process")
	}
	return nil
}

func (lm *LockManager) Release(ctx context.Context) error {
	var query string
	switch lm.engine.Driver() {
	case "postgres":
		query = `UPDATE migration_locks SET locked = false, locked_at = NULL, locked_by = NULL WHERE id = 1`
	default:
		query = `UPDATE migration_locks SET locked = 0, locked_at = NULL, locked_by = NULL WHERE id = 1`
	}

	_, err := lm.engine.Exec(query)
	return err
}

func (lm *LockManager) IsLocked(ctx context.Context) (bool, string, error) {
	query := `SELECT locked, COALESCE(locked_by,'') FROM migration_locks WHERE id = 1`
	var locked int
	var lockedBy string
	err := lm.engine.QueryRow(query).Scan(&locked, &lockedBy)
	if err != nil {
		return false, "", err
	}
	return locked != 0, lockedBy, nil
}
```

- [ ] **Step 2: Build**

```bash
go build ./turbine/migration/...
```

---

### Task 11: Registry (file scanner with checksums)

**Files:**
- Create: `turbine/migration/registry.go`

- [ ] **Step 1: Implement Registry**

```go
// turbine/migration/registry.go
package migration

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	lua "github.com/yuin/gopher-lua"
	"github.com/memran/turbine/turbine/migration/dsl"
)

type MigrationFile struct {
	Path      string
	Name      string
	Timestamp string
	Checksum  string
}

type LoadedMigration struct {
	File    MigrationFile
	Up      func(sb *dsl.SchemaBuilder)
	Down    func(sb *dsl.SchemaBuilder)
}

type Registry struct {
	dir string
}

func NewRegistry(dir string) *Registry {
	return &Registry{dir: dir}
}

func (r *Registry) Dir() string { return r.dir }

func (r *Registry) Scan() ([]MigrationFile, error) {
	pattern := filepath.Join(r.dir, "*.lua")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("failed to scan migrations: %w", err)
	}

	var files []MigrationFile
	for _, match := range matches {
		filename := filepath.Base(match)
		name := strings.TrimSuffix(filename, ".lua")

		parts := strings.SplitN(name, "_", 2)
		if len(parts) < 2 {
			continue
		}

		data, err := os.ReadFile(match)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", match, err)
		}

		checksum := fmt.Sprintf("%x", sha256.Sum256(data))

		files = append(files, MigrationFile{
			Path:      match,
			Name:      name,
			Timestamp: parts[0],
			Checksum:  checksum,
		})
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].Timestamp < files[j].Timestamp
	})

	return files, nil
}

func (r *Registry) Load(file MigrationFile) (*LoadedMigration, error) {
	ls := lua.NewState()
	defer ls.Close()

	if err := ls.DoFile(file.Path); err != nil {
		return nil, fmt.Errorf("failed to execute migration %s: %w", file.Name, err)
	}

	tbl := ls.Get(-1)
	if tbl.Type() != lua.LTTable {
		return nil, fmt.Errorf("migration %s must return a table", file.Name)
	}

	lt := tbl.(*lua.LTable)

	upFn := lt.RawGetString("up")
	if upFn.Type() != lua.LTFunction {
		return nil, fmt.Errorf("migration %s must define an up function", file.Name)
	}

	downFn := lt.RawGetString("down")
	if downFn.Type() != lua.LTFunction {
		downFn = lua.LNil
	}

	lm := &LoadedMigration{
		File: file,
	}

	lm.Up = func(sb *dsl.SchemaBuilder) {
		schemaUD := newSchemaProxy(ls, sb)
		ls.Push(upFn)
		ls.Push(schemaUD)
		ls.Call(1, 0)
	}

	if downFn.Type() == lua.LTFunction {
		lm.Down = func(sb *dsl.SchemaBuilder) {
			schemaUD := newSchemaProxy(ls, sb)
			ls.Push(downFn)
			ls.Push(schemaUD)
			ls.Call(1, 0)
		}
	}

	return lm, nil
}
```

- [ ] **Step 2: Define schema proxy functions (in same file)**

Append to `registry.go`:

```go
func newSchemaProxy(ls *lua.LState, sb *dsl.SchemaBuilder) *lua.LUserData {
	ud := ls.NewUserData()
	ud.Value = sb
	mt := ls.NewTable()
	mt.RawSetString("__index", ls.NewFunction(func(ls *lua.LState) int {
		ud := ls.CheckUserData(1)
		method := ls.CheckString(2)
		sb := ud.Value.(*dsl.SchemaBuilder)

		switch method {
		case "create":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				name := ls.CheckString(1)
				fn := ls.CheckFunction(2)
				tb := dsl.NewCreateTableBuilder(name)
				tableUD := newTableBuilderProxy(ls, tb)
				ls.Push(fn)
				ls.Push(tableUD)
				ls.Call(1, 0)
				sb.CreateTables = append(sb.CreateTables, tb.Create)
				return 0
			}))
		case "table":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				name := ls.CheckString(1)
				fn := ls.CheckFunction(2)
				tb := dsl.NewAlterTableBuilder(name)
				tableUD := newTableBuilderProxy(ls, tb)
				ls.Push(fn)
				ls.Push(tableUD)
				ls.Call(1, 0)
				sb.AlterTables = append(sb.AlterTables, tb.Alter)
				return 0
			}))
		case "rename":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				from := ls.CheckString(1)
				to := ls.CheckString(2)
				sb.RenameTables = append(sb.RenameTables, &dsl.RenameTableOp{From: from, To: to})
				return 0
			}))
		case "drop":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				name := ls.CheckString(1)
				sb.DropTables = append(sb.DropTables, &dsl.DropTableOp{Name: name})
				return 0
			}))
		case "dropIfExists":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				name := ls.CheckString(1)
				sb.DropTables = append(sb.DropTables, &dsl.DropTableOp{Name: name, IfExists: true})
				return 0
			}))
		default:
			ls.Push(lua.LNil)
		}
		return 1
	}))
	ls.SetMetatable(ud, mt)
	return ud
}

func newTableBuilderProxy(ls *lua.LState, tb *dsl.TableBuilder) *lua.LUserData {
	ud := ls.NewUserData()
	ud.Value = tb
	mt := ls.NewTable()
	mt.RawSetString("__index", ls.NewFunction(func(ls *lua.LState) int {
		ud := ls.CheckUserData(1)
		method := ls.CheckString(2)
		tb := ud.Value.(*dsl.TableBuilder)

		switch method {
		case "id":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.ID()
				ls.Push(ud)
				return 1
			}))
		case "bigId":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.BigID()
				ls.Push(ud)
				return 1
			}))
		case "string":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.String(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "text":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Text(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "integer":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Integer(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "bigInteger":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.BigInteger(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "boolean":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Boolean(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "float":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Float(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "decimal":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Decimal(ls.CheckString(1), ls.CheckInt(2), ls.CheckInt(3))
				ls.Push(ud)
				return 1
			}))
		case "json":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.JSON(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "datetime":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.DateTime(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "timestamp":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Timestamp(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "timestamps":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Timestamps()
				ls.Push(ud)
				return 1
			}))
		case "nullable":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Nullable()
				ls.Push(ud)
				return 1
			}))
		case "default":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				val := toGoValue(ls.Get(1))
				tb.Default(val)
				ls.Push(ud)
				return 1
			}))
		case "unique":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Unique()
				ls.Push(ud)
				return 1
			}))
		case "index":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Index()
				ls.Push(ud)
				return 1
			}))
		case "primary":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Primary()
				ls.Push(ud)
				return 1
			}))
		case "foreign":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Foreign(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "references":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.References(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "onDelete":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.OnDelete(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		case "onUpdate":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.OnUpdate(ls.CheckString(1))
				ls.Push(ud)
				return 1
			}))
		default:
			ls.Push(lua.LNil)
		}
		return 1
	}))
	ls.SetMetatable(ud, mt)
	return ud
}

func toGoValue(v lua.LValue) any {
	switch v.Type() {
	case lua.LTNil:
		return nil
	case lua.LTBool:
		return bool(v.(lua.LBool))
	case lua.LTNumber:
		n := float64(v.(lua.LNumber))
		if n == float64(int64(n)) {
			return int64(n)
		}
		return n
	case lua.LTString:
		return string(v.(lua.LString))
	default:
		return nil
	}
}
```

- [ ] **Step 3: Build**

```bash
go build ./turbine/migration/...
```

---

### Task 12: Audit publisher and plan builder

**Files:**
- Create: `turbine/migration/audit.go`
- Create: `turbine/migration/plan.go`

- [ ] **Step 1: Create audit publisher**

```go
// turbine/migration/audit.go
package migration

import (
	"github.com/memran/turbine/turbine/events"
)

type AuditPublisher struct {
	dispatcher *events.Dispatcher
}

func NewAuditPublisher(dispatcher *events.Dispatcher) *AuditPublisher {
	return &AuditPublisher{dispatcher: dispatcher}
}

func (a *AuditPublisher) MigrationApplied(record MigrationRecord) {
	if a.dispatcher == nil {
		return
	}
	a.dispatcher.Dispatch(events.Event{
		Name: "migration.applied",
		Payload: map[string]any{
			"name":       record.Name,
			"batch":      record.Batch,
			"duration_ms": record.DurationMS,
			"operator":   record.Operator,
			"source":     record.Source,
		},
	})
}

func (a *AuditPublisher) MigrationRolledBack(record MigrationRecord) {
	if a.dispatcher == nil {
		return
	}
	a.dispatcher.Dispatch(events.Event{
		Name: "migration.rolled_back",
		Payload: map[string]any{
			"name":     record.Name,
			"batch":    record.Batch,
			"operator": record.Operator,
			"source":   record.Source,
		},
	})
}

func (a *AuditPublisher) MigrationFailed(name, operator, source string, err error) {
	if a.dispatcher == nil {
		return
	}
	a.dispatcher.Dispatch(events.Event{
		Name: "migration.failed",
		Payload: map[string]any{
			"name":     name,
			"error":    err.Error(),
			"operator": operator,
			"source":   source,
		},
	})
}

func (a *AuditPublisher) MigrationLocked(lockedBy string) {
	if a.dispatcher == nil {
		return
	}
	a.dispatcher.Dispatch(events.Event{
		Name: "migration.locked",
		Payload: map[string]any{
			"locked_by": lockedBy,
		},
	})
}
```

- [ ] **Step 2: Create plan builder**

```go
// turbine/migration/plan.go
package migration

import (
	"github.com/memran/turbine/turbine/migration/dsl"
	"github.com/memran/turbine/turbine/migration/sqlgen"
)

type Planner struct {
	generator sqlgen.SQLGenerator
}

func NewPlanner(generator sqlgen.SQLGenerator) *Planner {
	return &Planner{generator: generator}
}

func (p *Planner) BuildSQL(sb *dsl.SchemaBuilder) ([]string, error) {
	var allSQL []string

	for _, op := range sb.CreateTables {
		sql, err := p.generator.CreateTable(op)
		if err != nil {
			return nil, err
		}
		allSQL = append(allSQL, sql...)
	}

	for _, op := range sb.AlterTables {
		sql, err := p.generator.AlterTable(op)
		if err != nil {
			return nil, err
		}
		allSQL = append(allSQL, sql...)
	}

	for _, op := range sb.DropTables {
		sql, err := p.generator.DropTable(op)
		if err != nil {
			return nil, err
		}
		allSQL = append(allSQL, sql...)
	}

	for _, op := range sb.RenameTables {
		sql, err := p.generator.RenameTable(op)
		if err != nil {
			return nil, err
		}
		allSQL = append(allSQL, sql...)
	}

	return allSQL, nil
}
```

- [ ] **Step 3: Build**

```bash
go build ./turbine/migration/...
```

---

### Task 13: MigrationService orchestrator

**Files:**
- Create: `turbine/migration/service.go`

- [ ] **Step 1: Implement Service struct, constructor, Run, Rollback, Preview, Status, Fresh**

```go
// turbine/migration/service.go
package migration

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/memran/turbine/turbine/database"
	"github.com/memran/turbine/turbine/events"
	"github.com/memran/turbine/turbine/migration/dsl"
	"github.com/memran/turbine/turbine/migration/sqlgen"
)

type Service struct {
	engine    *database.Engine
	registry  *Registry
	history   *HistoryStore
	locker    *LockManager
	audit     *AuditPublisher
	planner   *Planner
	logger    *slog.Logger
}

func NewService(engine *database.Engine, dir string, dispatcher *events.Dispatcher, logger *slog.Logger) (*Service, error) {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	gen := newGenerator(engine.Driver())

	if err := engine.Connect(); err != nil {
		return nil, fmt.Errorf("failed to connect database: %w", err)
	}

	svc := &Service{
		engine:   engine,
		registry: NewRegistry(dir),
		history:  NewHistoryStore(engine),
		locker:   NewLockManager(engine),
		audit:    NewAuditPublisher(dispatcher),
		planner:  NewPlanner(gen),
		logger:   logger,
	}

	if err := svc.history.EnsureTable(); err != nil {
		return nil, fmt.Errorf("failed to create history table: %w", err)
	}
	if err := svc.locker.EnsureTable(); err != nil {
		return nil, fmt.Errorf("failed to create lock table: %w", err)
	}

	return svc, nil
}

func newGenerator(driver string) sqlgen.SQLGenerator {
	switch driver {
	case "postgres":
		return sqlgen.NewPostgresGenerator()
	case "mysql":
		return sqlgen.NewMySQLGenerator()
	default:
		return sqlgen.NewSQLiteGenerator()
	}
}

func (s *Service) Engine() *database.Engine { return s.engine }

func (s *Service) Run(ctx context.Context, cmd RunCommand) (*Result, error) {
	if err := s.locker.Acquire(ctx); err != nil {
		return nil, err
	}
	defer s.locker.Release(ctx)

	start := time.Now()
	result := &Result{}

	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}

	ran, err := s.history.GetRan()
	if err != nil {
		return nil, err
	}

	var pending []MigrationFile
	for _, f := range files {
		if _, ok := ran[f.Name]; !ok {
			pending = append(pending, f)
		}
	}

	if len(pending) == 0 {
		return result, nil
	}

	if cmd.Step > 0 && cmd.Step < len(pending) {
		pending = pending[:cmd.Step]
	}

	batch, _ := s.history.GetLastBatch()
	batch++

	for _, f := range pending {
		migStart := time.Now()

		loaded, err := s.registry.Load(f)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			s.audit.MigrationFailed(f.Name, cmd.Operator, cmd.Source, err)
			continue
		}

		sb := dsl.NewSchemaBuilder()
		loaded.Up(sb)

		planSQL, err := s.planner.BuildSQL(sb)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			s.audit.MigrationFailed(f.Name, cmd.Operator, cmd.Source, err)
			continue
		}

		if cmd.DryRun {
			result.PlannedSQL = append(result.PlannedSQL, planSQL...)
			continue
		}

		if err := s.engine.Transaction(func(tx *sql.Tx) error {
			for _, stmt := range planSQL {
				if _, err := tx.Exec(stmt); err != nil {
					return fmt.Errorf("SQL error in %s: %w", f.Name, err)
				}
			}
			return s.history.Record(tx, f.Name, f.Checksum, batch, time.Since(migStart), cmd.Operator, cmd.Source)
		}); err != nil {
			result.Errors = append(result.Errors, err.Error())
			s.audit.MigrationFailed(f.Name, cmd.Operator, cmd.Source, err)
			continue
		}

		record := MigrationRecord{
			Name:       f.Name,
			Batch:      batch,
			Checksum:   f.Checksum,
			AppliedAt:  time.Now(),
			DurationMS: time.Since(migStart).Milliseconds(),
			Success:    true,
			Operator:   cmd.Operator,
			Source:     cmd.Source,
		}
		result.Applied = append(result.Applied, record)
		s.audit.MigrationApplied(record)
	}

	result.Duration = time.Since(start)
	return result, nil
}

func (s *Service) Rollback(ctx context.Context, cmd RollbackCommand) (*Result, error) {
	if err := s.locker.Acquire(ctx); err != nil {
		return nil, err
	}
	defer s.locker.Release(ctx)

	start := time.Now()
	result := &Result{}

	var toRollback []MigrationRecord
	if cmd.Name != "" {
		ran, err := s.history.GetRan()
		if err != nil {
			return nil, err
		}
		if r, ok := ran[cmd.Name]; ok {
			toRollback = append(toRollback, r)
		}
	} else {
		lastBatch, _ := s.history.GetLastBatch()
		if lastBatch == 0 {
			return result, nil
		}

		step := cmd.Step
		if step <= 0 {
			step = 1
		}

		for b := lastBatch; b > lastBatch-step && b > 0; b-- {
			recs, err := s.history.GetByBatch(b)
			if err != nil {
				return nil, err
			}
			toRollback = append(toRollback, recs...)
		}
	}

	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}
	fileMap := make(map[string]MigrationFile)
	for _, f := range files {
		fileMap[f.Name] = f
	}

	var names []string
	for _, rec := range toRollback {
		f, ok := fileMap[rec.Name]
		if !ok {
			result.Errors = append(result.Errors, fmt.Sprintf("migration file not found: %s", rec.Name))
			continue
		}

		loaded, err := s.registry.Load(f)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			continue
		}

		if loaded.Down == nil {
			result.Errors = append(result.Errors, fmt.Sprintf("migration %s has no down function", f.Name))
			continue
		}

		sb := dsl.NewSchemaBuilder()
		loaded.Down(sb)

		planSQL, err := s.planner.BuildSQL(sb)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			continue
		}

		if cmd.DryRun {
			result.PlannedSQL = append(result.PlannedSQL, planSQL...)
			continue
		}

		if err := s.engine.Transaction(func(tx *sql.Tx) error {
			for _, stmt := range planSQL {
				if _, err := tx.Exec(stmt); err != nil {
					return fmt.Errorf("SQL error in rollback %s: %w", f.Name, err)
				}
			}
			return s.history.MarkRolledBack(tx, []string{f.Name})
		}); err != nil {
			result.Errors = append(result.Errors, err.Error())
			s.audit.MigrationFailed(f.Name, cmd.Operator, cmd.Source, err)
			continue
		}

		names = append(names, f.Name)
		record := MigrationRecord{
			Name:       f.Name,
			Batch:      rec.Batch,
			Operator:   cmd.Operator,
			Source:     cmd.Source,
			RolledBack: true,
		}
		result.Reverted = append(result.Reverted, record)
		s.audit.MigrationRolledBack(record)
	}

	result.Duration = time.Since(start)
	return result, nil
}

func (s *Service) Preview(ctx context.Context, cmd PreviewCommand) (*PreviewResult, error) {
	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}

	preview := &PreviewResult{}

	for _, f := range files {
		if len(cmd.Names) > 0 {
			found := false
			for _, n := range cmd.Names {
				if f.Name == n {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}

		loaded, err := s.registry.Load(f)
		if err != nil {
			continue
		}

		sb := dsl.NewSchemaBuilder()
		loaded.Up(sb)

		planSQL, err := s.planner.BuildSQL(sb)
		if err != nil {
			continue
		}

		preview.Migrations = append(preview.Migrations, MigrationPreview{
			Name: f.Name,
			SQL:  planSQL,
		})
	}

	return preview, nil
}

func (s *Service) Status(ctx context.Context) ([]StatusEntry, error) {
	ran, err := s.history.GetAll()
	if err != nil {
		return nil, err
	}

	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}

	ranMap := make(map[string]bool)
	for _, r := range ran {
		ranMap[r.Name] = true
	}

	for _, f := range files {
		if !ranMap[f.Name] {
			ran = append(ran, StatusEntry{
				Name:   f.Name,
				Status: "Pending",
			})
		}
	}

	return ran, nil
}

func (s *Service) List(ctx context.Context) ([]FileEntry, error) {
	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}
	entries := make([]FileEntry, len(files))
	for i, f := range files {
		entries[i] = FileEntry{
			Name:      f.Name,
			Timestamp: f.Timestamp,
		}
	}
	return entries, nil
}

func (s *Service) Fresh(ctx context.Context, operator, source string) (*Result, error) {
	if err := s.locker.Acquire(ctx); err != nil {
		return nil, err
	}
	defer s.locker.Release(ctx)

	tables, err := s.engine.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT IN ('schema_migrations', 'migration_locks')")
	if err != nil {
		return nil, err
	}
	defer tables.Close()

	var tableNames []string
	for tables.Next() {
		var name string
		tables.Scan(&name)
		tableNames = append(tableNames, name)
	}

	for _, name := range tableNames {
		s.engine.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", name))
	}

	s.history.DropAll()

	return s.Run(ctx, RunCommand{Operator: operator, Source: source})
}
```

- [ ] **Step 2: Build and verify**

```bash
go build ./turbine/migration/...
```

---

## Phase 4: CLI & API Integration

### Task 14: Rewrite CLI commands

**Files:**
- Modify: `turbine/cli/migrate.go`

- [ ] **Step 1: Rewrite entire migrate.go**

```go
// turbine/cli/migrate.go
package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/memran/go-consolekit/console"
	"github.com/memran/turbine/turbine"
	"github.com/memran/turbine/turbine/database"
	"github.com/memran/turbine/turbine/logging"
	"github.com/memran/turbine/turbine/migration"
)

func RegisterMigrateCommands(app *console.App, cfg *turbine.Config) {
	logger := logging.New(&logging.Config{
		Lvl: cfg.Logging.Level,
		Fmt: cfg.Logging.Format,
		Out: cfg.Logging.Output,
		Svc: cfg.Logging.Service,
	})

	svcCache := (*migration.Service)(nil)

	getService := func() (*migration.Service, error) {
		if svcCache != nil {
			return svcCache, nil
		}
		if cfg.Database.DSN == "" {
			return nil, fmt.Errorf("no database configured (set database.dsn in turbine.yml)")
		}

		db := database.New(database.Config{
			Driver:     cfg.Database.Driver,
			DSN:        cfg.Database.DSN,
			MaxOpen:    cfg.Database.MaxOpen,
			MaxIdle:    cfg.Database.MaxIdle,
			Lifetime:   cfg.Database.Lifetime,
			LogQueries: cfg.Database.LogQueries,
			PoolSize:   cfg.Database.PoolSize,
		}, logger)

		wd, _ := os.Getwd()
		migDir := cfg.Database.MigrationsDir
		if migDir == "" {
			migDir = wd + "/database/migrations"
		}

		var err error
		svcCache, err = migration.NewService(db, migDir, nil, logger)
		if err != nil {
			return nil, err
		}
		return svcCache, nil
	}

	app.Command("migrate").
		Description("Run pending migrations").
		Option("step").
			Shortcut("s").
			Default("0").
			Description("Number of migrations to run (0 = all)").
		Option("preview").
			Default("false").
			Description("Preview SQL without executing").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			step := 0
			fmt.Sscanf(ctx.Option("step"), "%d", &step)
			isPreview := ctx.Option("preview") == "true"

			result, err := svc.Run(ctx.Context(), migration.RunCommand{
				Step:     step,
				DryRun:   isPreview,
				Operator: "cli",
				Source:   "console",
			})
			if err != nil {
				return err
			}

			if isPreview {
				for _, sql := range result.PlannedSQL {
					ctx.Info(sql)
				}
				return nil
			}

			if len(result.Applied) == 0 && len(result.Errors) == 0 {
				ctx.Info("Nothing to migrate")
				return nil
			}

			for _, r := range result.Applied {
				ctx.Success(fmt.Sprintf("Migrated: %s (batch %d)", r.Name, r.Batch))
			}
			for _, e := range result.Errors {
				ctx.Error(e)
			}
			return nil
		})

	app.Command("migrate:rollback").
		Description("Rollback the last migration batch").
		Option("step").
			Shortcut("s").
			Default("0").
			Description("Number of batches to roll back").
		Option("name").
			Shortcut("n").
			Default("").
			Description("Specific migration name to rollback").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}
			step := 0
			fmt.Sscanf(ctx.Option("step"), "%d", &step)

			result, err := svc.Rollback(ctx.Context(), migration.RollbackCommand{
				Step:     step,
				Name:     ctx.Option("name"),
				Operator: "cli",
				Source:   "console",
			})
			if err != nil {
				return err
			}

			if len(result.Reverted) == 0 && len(result.Errors) == 0 {
				ctx.Info("Nothing to roll back")
				return nil
			}

			for _, r := range result.Reverted {
				ctx.Success(fmt.Sprintf("Rolled back: %s (batch %d)", r.Name, r.Batch))
			}
			for _, e := range result.Errors {
				ctx.Error(e)
			}
			return nil
		})

	app.Command("migrate:status").
		Description("Show the status of all migrations").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			entries, err := svc.Status(ctx.Context())
			if err != nil {
				return err
			}

			headers := []string{"MIGRATION", "BATCH", "STATUS"}
			rows := make([][]string, len(entries))
			for i, e := range entries {
				batch := ""
				if e.Batch > 0 {
					batch = fmt.Sprintf("%d", e.Batch)
				}
				rows[i] = []string{e.Name, batch, e.Status}
			}
			ctx.Table(headers, rows)
			return nil
		})

	app.Command("migrate:list").
		Description("List all migration files").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			files, err := svc.List(ctx.Context())
			if err != nil {
				return err
			}

			data, _ := json.MarshalIndent(files, "", "  ")
			ctx.Info(string(data))
			return nil
		})

	app.Command("migrate:fresh").
		Description("Drop all tables and re-run all migrations").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			result, err := svc.Fresh(ctx.Context(), "cli", "console")
			if err != nil {
				return err
			}

			for _, r := range result.Applied {
				ctx.Success(fmt.Sprintf("Migrated: %s (batch %d)", r.Name, r.Batch))
			}
			return nil
		})

}
```

Wait — the `make:migration` is currently defined in `serve.go`. I need to update it there and leave it in the same place. Let me simplify the CLI approach — I'll keep `make:migration` in `serve.go` and just rewrite `migrate.go` for the migration commands.

- [ ] **Step 2: Build**

```bash
go build ./turbine/cli/... ./cmd/turbine/...
```

Expected: needs `MigrationsDir` on Config. We'll add that.

---

### Task 15: Add MigrationsDir to Config

**Files:**
- Modify: `turbine/config.go`

- [ ] **Step 1: Add MigrationsDir to DatabaseConfig**

Find `type DatabaseConfig struct` and add:

```go
MigrationsDir string `yaml:"migrations_dir" json:"migrations_dir"`
```

- [ ] **Step 2: Build**

```bash
go build ./turbine/... ./cmd/turbine/...
```

---

### Task 16: Fix make:migration in serve.go (remove --lua, use Lua DSL template)

**Files:**
- Modify: `turbine/cli/serve.go` (lines 223-278)

- [ ] **Step 1: Replace make:migration handler**

Replace the existing `make:migration` command definition. Remove the `--lua` option (all migrations are Lua now). Use the new Lua DSL template format:

```go
app.Command("make:migration").
    Description("Create a new migration file").
    Argument("name").
        Required().
        Description("Migration name (e.g. create_users_table)").
    Handle(func(ctx *console.Context) error {
        name := console.NewStr(ctx.Arg("name")).Lower().String()

        dir := "database/migrations"
        os.MkdirAll(dir, 0755)

        timestamp := time.Now().Format("20060102150405")
        path := filepath.Join(dir, timestamp+"_"+name+".lua")

        content := fmt.Sprintf(`-- Migration: %s

return {
    name = "%s",

    up = function(schema)
        --
    end,

    down = function(schema)
        --
    end
}
`, name, name)

        if err := console.File(path).Write(content); err != nil {
            return fmt.Errorf("failed to create migration: %w", err)
        }

        ctx.Success(fmt.Sprintf("Migration created: %s", path))
        return nil
    })
```

- [ ] **Step 2: Also remove the `--lua` Option and the old `.sql` fallback** — the entire old block from `make:migration` in serve.go should be replaced.

- [ ] **Step 3: Build**

```bash
go build ./turbine/cli/... ./cmd/turbine/...
```

---

### Task 17: REST API endpoints

**Files:**
- Create: `turbine/http/admin_api.go`

- [ ] **Step 1: Create admin API registration**

File: `turbine/http/admin_api.go`

```go
// turbine/http/admin_api.go
package http

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/memran/turbine/turbine/migration"
)

type MigrationAPI struct {
	service *migration.Service
}

func NewMigrationAPI(service *migration.Service) *MigrationAPI {
	return &MigrationAPI{service: service}
}

func (api *MigrationAPI) RegisterRoutes(r *Router) {
	r.Get("/api/migrations/status", func(c *Context) error {
		entries, err := api.service.Status(context.Background())
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, entries)
		return nil
	})
	r.Get("/api/migrations/list", func(c *Context) error {
		files, err := api.service.List(context.Background())
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, files)
		return nil
	})
	r.Post("/api/migrations/run", func(c *Context) error {
		var req struct {
			Step   int  `json:"step"`
			DryRun bool `json:"dry_run"`
		}
		if c.Request.Body != nil {
			json.NewDecoder(c.Request.Body).Decode(&req)
		}
		result, err := api.service.Run(context.Background(), migration.RunCommand{
			Step: req.Step, DryRun: req.DryRun, Operator: "web", Source: "api",
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, result)
		return nil
	})
	r.Post("/api/migrations/rollback", func(c *Context) error {
		var req struct {
			Step   int    `json:"step"`
			Name   string `json:"name"`
			DryRun bool   `json:"dry_run"`
		}
		if c.Request.Body != nil {
			json.NewDecoder(c.Request.Body).Decode(&req)
		}
		result, err := api.service.Rollback(context.Background(), migration.RollbackCommand{
			Step: req.Step, Name: req.Name, DryRun: req.DryRun, Operator: "web", Source: "api",
		})
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, result)
		return nil
	})
	r.Post("/api/migrations/preview", func(c *Context) error {
		var req struct {
			Names []string `json:"names"`
		}
		if c.Request.Body != nil {
			json.NewDecoder(c.Request.Body).Decode(&req)
		}
		result, err := api.service.Preview(context.Background(), migration.PreviewCommand{Names: req.Names})
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, result)
		return nil
	})
	r.Post("/api/migrations/fresh", func(c *Context) error {
		result, err := api.service.Fresh(context.Background(), "web", "api")
		if err != nil {
			c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return nil
		}
		c.JSON(http.StatusOK, result)
		return nil
	})
}

- [ ] **Step 2: Build**

```bash
go build ./turbine/http/...
```

Verify the `http.Context` has `JSON(status, data)` and `Request()` methods — these exist in the codebase.

---

## Phase 5: Seeder Architecture

### Task 18: Seeder service

**Files:**
- Create: `turbine/migration/seeder.go`

- [ ] **Step 1: Create SeederService**

```go
// turbine/migration/seeder.go
package migration

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	lua "github.com/yuin/gopher-lua"
	"github.com/memran/turbine/turbine/database"
)

type SeederService struct {
	engine *database.Engine
	dir    string
	logger *slog.Logger
}

func NewSeederService(engine *database.Engine, dir string, logger *slog.Logger) *SeederService {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &SeederService{
		engine: engine,
		dir:    dir,
		logger: logger,
	}
}

func (s *SeederService) Run(ctx context.Context, name string) error {
	ls := lua.NewState()
	defer ls.Close()

	files, err := filepath.Glob(filepath.Join(s.dir, "*.lua"))
	if err != nil {
		return err
	}

	for _, f := range files {
		base := strings.TrimSuffix(filepath.Base(f), ".lua")
		if !strings.EqualFold(base, name) {
			continue
		}

		if err := ls.DoFile(f); err != nil {
			return fmt.Errorf("failed to run seeder %s: %w", f, err)
		}

		tbl := ls.Get(-1)
		if tbl.Type() != lua.LTTable {
			return fmt.Errorf("seeder %s must return a table", f)
		}

		lt := tbl.(*lua.LTable)
		runFn := lt.RawGetString("run")
		if runFn.Type() != lua.LTFunction {
			return fmt.Errorf("seeder %s has no run function", f)
		}

		ls.Push(runFn)
		ls.Call(0, 0)
		return nil
	}

	return fmt.Errorf("seeder %s not found", name)
}

func (s *SeederService) RunAll(ctx context.Context) error {
	ls := lua.NewState()
	defer ls.Close()

	files, err := filepath.Glob(filepath.Join(s.dir, "*.lua"))
	if err != nil {
		return err
	}

	for _, f := range files {
		if err := ls.DoFile(f); err != nil {
			return fmt.Errorf("failed to run seeder %s: %w", f, err)
		}

		tbl := ls.Get(-1)
		if tbl.Type() != lua.LTTable {
			continue
		}

		lt := tbl.(*lua.LTable)
		runFn := lt.RawGetString("run")
		if runFn.Type() != lua.LTFunction {
			continue
		}

		ls.Push(runFn)
		ls.Call(0, 0)
	}
	return nil
}
```

- [ ] **Step 2: Build**

```bash
go build ./turbine/migration/...
```

---

### Task 19: Seeder CLI commands

**Files:**
- Modify: `turbine/cli/migrate.go` (append at bottom)

- [ ] **Step 1: Add seed command in migrate.go**

Append `seed` and `seed:all` commands to `RegisterMigrateCommands`:

```go
	app.Command("seed").
		Description("Run a specific seeder").
		Argument("name").
			Required().
			Description("Seeder name").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			seederDir := wd + "/database/seeders"
			seeder := migration.NewSeederService(svc.Engine(), seederDir, logger)
			if err := seeder.Run(ctx.Context(), ctx.Arg("name")); err != nil {
				return err
			}
			ctx.Success(fmt.Sprintf("Seeder %s ran successfully", ctx.Arg("name")))
			return nil
		})

	app.Command("seed:all").
		Description("Run all seeders").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			seederDir := wd + "/database/seeders"
			seeder := migration.NewSeederService(svc.Engine(), seederDir, logger)
			if err := seeder.RunAll(ctx.Context()); err != nil {
				return err
			}
			ctx.Success("All seeders ran successfully")
			return nil
		})
```

Note: The `getService()` closure needs access to `wd`. Refactor to capture it at call time.

- [ ] **Step 2: Build**

```bash
go build ./turbine/cli/... ./cmd/turbine/...
```

---

## Phase 6: Database (Engine) Enhancements

### Task 20: Add GetTables to Engine

**Files:**
- Modify: `turbine/database/engine.go`

- [ ] **Step 1: Add GetTables method**

```go
func (e *Engine) GetTables() ([]string, error) {
	var query string
	switch e.driver {
	case "postgres":
		query = "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public'"
	case "mysql":
		query = "SHOW TABLES"
	default:
		query = "SELECT name FROM sqlite_master WHERE type = 'table'"
	}

	rows, err := e.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}
```

- [ ] **Step 2: Update Fresh to use GetTables**

In `turbine/migration/service.go`, update `Fresh`:

```go
func (s *Service) Fresh(ctx context.Context, operator, source string) (*Result, error) {
	if err := s.locker.Acquire(ctx); err != nil {
		return nil, err
	}
	defer s.locker.Release(ctx)

	tables, err := s.engine.GetTables()
	if err != nil {
		return nil, err
	}

	for _, name := range tables {
		if name == "schema_migrations" || name == "migration_locks" {
			continue
		}
		s.engine.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", name))
	}

	s.history.DropAll()

	return s.Run(ctx, RunCommand{Operator: operator, Source: source})
}
```

- [ ] **Step 3: Build**

```bash
go build ./turbine/... ./cmd/turbine/...
```

---

## Phase 7: Wiring & Build Verification

### Task 21: Wire service into App

**Files:**
- Modify: `turbine/app.go`

- [ ] **Step 1: Add MigrationService field to App**

```go
type App struct {
	// ... existing fields ...
	migration *migration.Service
}
```

Add to imports:
```go
import "github.com/memran/turbine/turbine/migration"
```

- [ ] **Step 2: Add Migration method and wiring in Init**

```go
func (a *App) Migration() *migration.Service { return a.migration }

// In Init(), after DB setup and events creation:
if a.db != nil && a.events != nil {
    wd, _ := os.Getwd()
    migDir := a.config.Database.MigrationsDir
    if migDir == "" {
        migDir = filepath.Join(wd, "database", "migrations")
    }
    var err error
    a.migration, err = migration.NewService(a.db, migDir, a.events, a.logger)
    if err != nil {
        return fmt.Errorf("failed to init migration service: %w", err)
    }
}
```

- [ ] **Step 3: Build**

```bash
go build ./turbine/... ./cmd/turbine/...
```

---

### Task 22: Full build with new architecture

- [ ] **Step 1: Build entire project with new packages**

```bash
go build ./...
```

Expected: compiles without errors. Fix any remaining compilation issues.

- [ ] **Step 2: Run existing tests**

```bash
go test ./...
```

Expected: all existing tests pass.

---

### Task 23: Create test migration file and integration test

- [ ] **Step 1: Create test project structure**

```bash
mkdir -p F:\turbine-framework\testapp\database\migrations
```

- [ ] **Step 2: Create test migration**

File: `F:\turbine-framework\testapp\database\migrations\20260523000001_create_users_table.lua`

```lua
-- Migration: create_users_table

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

- [ ] **Step 3: Write Go integration test**

File: `turbine/migration/service_test.go`

```go
package migration_test

import (
	"context"
	"testing"

	"github.com/memran/turbine/turbine/database"
	"github.com/memran/turbine/turbine/migration"
)

func TestMigrationRun(t *testing.T) {
	db := database.New(database.Config{
		Driver: "sqlite",
		DSN:    ":memory:",
	}, nil)
	db.Connect()
	defer db.Close()

	svc, err := migration.NewService(db, "../testapp/database/migrations", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	result, err := svc.Run(context.Background(), migration.RunCommand{})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Applied) == 0 {
		t.Fatal("expected at least one migration to be applied")
	}

	entries, _ := svc.Status(context.Background())
	for _, e := range entries {
		t.Logf("%s: %s (batch %d)", e.Name, e.Status, e.Batch)
	}
}

func TestMigrationRollback(t *testing.T) {
	db := database.New(database.Config{
		Driver: "sqlite",
		DSN:    ":memory:",
	}, nil)
	db.Connect()
	defer db.Close()

	svc, _ := migration.NewService(db, "../testapp/database/migrations", nil, nil)

	svc.Run(context.Background(), migration.RunCommand{})
	result, err := svc.Rollback(context.Background(), migration.RollbackCommand{
		Step: 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Reverted) == 0 {
		t.Fatal("expected at least one migration to be rolled back")
	}
}

func TestMigrationPreview(t *testing.T) {
	db := database.New(database.Config{
		Driver: "sqlite",
		DSN:    ":memory:",
	}, nil)
	db.Connect()
	defer db.Close()

	svc, _ := migration.NewService(db, "../testapp/database/migrations", nil, nil)

	preview, err := svc.Preview(context.Background(), migration.PreviewCommand{})
	if err != nil {
		t.Fatal(err)
	}

	if len(preview.Migrations) == 0 {
		t.Fatal("expected at least one migration in preview")
	}

	for _, m := range preview.Migrations {
		t.Logf("%s: %d SQL statements", m.Name, len(m.SQL))
		for _, s := range m.SQL {
			t.Logf("  %s", s)
		}
	}
}
```

- [ ] **Step 4: Run integration tests**

```bash
go test ./turbine/migration/ -v
```

Expected: tests pass, showing SQL output and migration status.

---

## Phase 8: Cleanup

### Task 24: Remove old migrator.go

- [ ] **Step 1: Delete old migration system**

```bash
Remove-Item F:\turbine-framework\turbine\database\migrator.go
```

- [ ] **Step 2: Verify build still works**

```bash
go build ./...
```

Expected: compiles without errors (no references to old migrator.go remain).

---

## Summary

| Phase | Files | Description |
|-------|-------|-------------|
| 1 | 3 new | DSL types (ColumnDef, TableBuilder, SchemaBuilder, commands) |
| 2 | 4 new | SQL generators (interface + SQLite, Postgres, MySQL) |
| 3 | 5 new | Service layer (history, lock, registry, audit, plan, service) |
| 4 | 3 modify | CLI rewrite, Config update, make:migration fix |
| 5 | 2 new | REST API endpoints, admin_api.go |
| 6 | 1 new + modify | Seeder service + CLI commands |
| 7 | 2 modify | Engine.GetTables, App.MigrationService wiring |
| 8 | 1 delete | Remove old migrator.go |

**Total: ~15 new files, ~6 modified files, 1 deleted file**
