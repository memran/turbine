package sqlgen

import "github.com/memran/turbine/turbine/migration/dsl"

type SQLGenerator interface {
	CreateTable(op *dsl.CreateTableOp) ([]string, error)
	AlterTable(op *dsl.AlterTableOp) ([]string, error)
	DropTable(op *dsl.DropTableOp) ([]string, error)
	RenameTable(op *dsl.RenameTableOp) ([]string, error)
}
