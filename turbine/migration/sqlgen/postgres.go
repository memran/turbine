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
			return strings.Join(parts, " ")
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
