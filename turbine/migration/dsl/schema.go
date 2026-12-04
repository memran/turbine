package dsl

type DropTableOp struct {
	Name     string
	IfExists bool
}

type RenameTableOp struct {
	From string
	To   string
}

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
