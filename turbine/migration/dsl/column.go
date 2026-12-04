package dsl

import "fmt"

type ColumnType int

const (
	ColumnString ColumnType = iota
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
