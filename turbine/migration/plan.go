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
