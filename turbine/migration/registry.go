package migration

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/memran/turbine/turbine/migration/dsl"
	lua "github.com/yuin/gopher-lua"
)

type MigrationFile struct {
	Path      string
	Name      string
	Timestamp string
	Checksum  string
}

type LoadedMigration struct {
	File MigrationFile
	Up   func(sb *dsl.SchemaBuilder) error
	Down func(sb *dsl.SchemaBuilder) error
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

	migrationSource := file.Path

	lm := &LoadedMigration{
		File: file,
		Up: func(sb *dsl.SchemaBuilder) error {
			return runLuaSchemaDSL(migrationSource, "up", sb)
		},
	}

	if downFn.Type() == lua.LTFunction {
		lm.Down = func(sb *dsl.SchemaBuilder) error {
			return runLuaSchemaDSL(migrationSource, "down", sb)
		}
	}

	return lm, nil
}

func runLuaSchemaDSL(source, fnName string, sb *dsl.SchemaBuilder) error {
	ls := lua.NewState()
	defer ls.Close()

	if err := ls.DoFile(source); err != nil {
		return fmt.Errorf("failed to re-execute migration %s: %w", source, err)
	}

	tbl := ls.Get(-1)
	if tbl.Type() != lua.LTTable {
		return fmt.Errorf("migration %s must return a table", source)
	}
	lt := tbl.(*lua.LTable)

	fn := lt.RawGetString(fnName)
	if fn.Type() != lua.LTFunction {
		return nil
	}

	schemaUD := newSchemaProxy(ls, sb)
	ls.Push(fn)
	ls.Push(schemaUD)
	if err := ls.PCall(1, 0, nil); err != nil {
		return fmt.Errorf("migration %s.%s: %w", source, fnName, err)
	}
	return nil
}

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
				name := ls.CheckString(2)
				fn := ls.CheckFunction(3)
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
				name := ls.CheckString(2)
				fn := ls.CheckFunction(3)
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
				from := ls.CheckString(2)
				to := ls.CheckString(3)
				sb.RenameTables = append(sb.RenameTables, &dsl.RenameTableOp{From: from, To: to})
				return 0
			}))
		case "drop":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				name := ls.CheckString(2)
				sb.DropTables = append(sb.DropTables, &dsl.DropTableOp{Name: name})
				return 0
			}))
		case "dropIfExists":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				name := ls.CheckString(2)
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
				tb.String(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "text":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Text(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "integer":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Integer(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "bigInteger":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.BigInteger(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "boolean":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Boolean(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "float":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Float(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "decimal":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Decimal(ls.CheckString(2), ls.CheckInt(3), ls.CheckInt(4))
				ls.Push(ud)
				return 1
			}))
		case "json":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.JSON(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "datetime":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.DateTime(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "timestamp":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.Timestamp(ls.CheckString(2))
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
				val := toGoValue(ls.Get(2))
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
				tb.Foreign(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "references":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.References(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "onDelete":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.OnDelete(ls.CheckString(2))
				ls.Push(ud)
				return 1
			}))
		case "onUpdate":
			ls.Push(ls.NewFunction(func(ls *lua.LState) int {
				tb.OnUpdate(ls.CheckString(2))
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
