package lua

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"testing"

	"github.com/memran/turbine/turbine/database"
	lua "github.com/yuin/gopher-lua"
	_ "modernc.org/sqlite"
)

func initBenchDB10() *database.Engine {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	eng := database.New(database.Config{
		Driver:  "sqlite",
		DSN:     ":memory:",
		MaxOpen: 1,
		MaxIdle: 1,
	}, logger)
	eng.Connect()
	eng.Exec(`DROP TABLE IF EXISTS users`)
	eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT, active INTEGER DEFAULT 1, created_at TEXT, updated_at TEXT)`)
	for i := 1; i <= 10; i++ {
		eng.Exec(fmt.Sprintf(`INSERT INTO users (name, email, active, created_at, updated_at) VALUES ('User%d', 'user%d@test.com', 1, datetime('now'), datetime('now'))`, i, i))
	}
	return eng
}

func prepState(eng *database.Engine) *lua.LState {
	ls := lua.NewState()
	ls.PreloadModule("db", NewDBModule(eng))
	ls.DoString(`db = require("db")`)
	setStaticGlobals(ls, GlobalDeps{})
	return ls
}

func getModelFunc(ls *lua.LState, model, method string) lua.LValue {
	val := ls.GetTable(ls.GetGlobal("db"), lua.LString(model))
	if val.Type() != lua.LTTable {
		return lua.LNil
	}
	return val.(*lua.LTable).RawGetString(method)
}

// Full end-to-end: DB query → Lua tables → JSON
func BenchmarkDbAll_ToJSON(b *testing.B) {
	eng := initBenchDB10()
	defer eng.Close()

	ls := prepState(eng)
	defer ls.Close()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		allFn := getModelFunc(ls, "User", "all")
		ls.Push(allFn)
		ls.Call(0, 1)
		users := ls.Get(-1)
		ls.Pop(1)

		respTbl := ls.NewTable()
		respTbl.RawSetString("data", users)
		goVal := tblToGoFast(respTbl)
		_, err := json.Marshal(goVal)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// Go direct: skip Lua entirely
func BenchmarkGoDirect_ToJSON(b *testing.B) {
	eng := initBenchDB10()
	defer eng.Close()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		result, err := eng.Table("users").Get()
		if err != nil {
			b.Fatal(err)
		}
		m := map[string]any{"data": result.Rows}
		_, err = json.Marshal(m)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// rowsToTable only
func BenchmarkRowsToTable_10rows(b *testing.B) {
	eng := initBenchDB10()
	defer eng.Close()

	ls := lua.NewState()
	defer ls.Close()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		rows, err := eng.Table("users").Rows()
		if err != nil {
			b.Fatal(err)
		}
		if _, err := rowsToTable(ls, rows); err != nil {
			rows.Close()
			b.Fatal(err)
		}
		rows.Close()
	}
}

// tblToGoFast only
func BenchmarkTblToGoFast_10users(b *testing.B) {
	eng := initBenchDB10()
	defer eng.Close()

	rows, err := eng.Table("users").Rows()
	if err != nil {
		b.Fatal(err)
	}
	ls := lua.NewState()
	defer ls.Close()

	users, err := rowsToTable(ls, rows)
	rows.Close()
	if err != nil {
		b.Fatal(err)
	}
	respTbl := ls.NewTable()
	respTbl.RawSetString("data", users)
	respTbl.RawSetString("count", lua.LNumber(10))

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		tblToGoFast(respTbl)
	}
}

// QueryBuilder.Get() only
func BenchmarkQueryBuilderGet_10rows(b *testing.B) {
	eng := initBenchDB10()
	defer eng.Close()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		result, err := eng.Table("users").Get()
		if err != nil {
			b.Fatal(err)
		}
		_ = result
	}
}

// raw SQL only
func BenchmarkRawQuery_10rows(b *testing.B) {
	eng := initBenchDB10()
	defer eng.Close()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		rows, err := eng.Query("SELECT id, name, email, active, created_at, updated_at FROM users")
		if err != nil {
			b.Fatal(err)
		}
		result, err := database.NewResultFromRows(rows)
		rows.Close()
		if err != nil {
			b.Fatal(err)
		}
		_ = result
	}
}
