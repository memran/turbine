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
