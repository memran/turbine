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

type TableBuilder struct {
	Create  *CreateTableOp
	Alter   *AlterTableOp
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
		Name:       "created_at",
		Type:       ColumnDateTime,
		Default:    "CURRENT_TIMESTAMP",
		DefaultSet: true,
	})
	tb.addColumn(&ColumnDef{
		Name:       "updated_at",
		Type:       ColumnDateTime,
		Default:    "CURRENT_TIMESTAMP",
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
