package lua

import (
	"log/slog"
	"net/http"
	"os"
	"testing"

	"github.com/memran/turbine/turbine/database"
	lua "github.com/yuin/gopher-lua"
	_ "modernc.org/sqlite"
)

func initBenchDB() *database.Engine {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	eng := database.New(database.Config{
		Driver:  "sqlite",
		DSN:     ":memory:?_pragma=journal_mode(WAL)",
		MaxOpen: 1,
		MaxIdle: 1,
	}, logger)
	eng.Connect()
	eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	eng.Exec(`INSERT INTO users (name, email) VALUES ('Alice', 'alice@test.com')`)
	eng.Exec(`INSERT INTO users (name, email) VALUES ('Bob', 'bob@test.com')`)
	eng.Exec(`INSERT INTO users (name, email) VALUES ('Charlie', 'charlie@test.com')`)
	return eng
}

func BenchmarkPool_GetPut(b *testing.B) {
	pool := NewLuaStatePool("", "", 4)
	pool.Init()
	defer pool.Close()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ls := pool.Get()
		pool.Put(ls)
	}
}

func BenchmarkVM_Create(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ls := lua.NewState()
		ls.Close()
	}
}

func BenchmarkRoute_ContextSetup(b *testing.B) {
	r, _ := http.NewRequest("GET", "/users/1?page=1", nil)
	r.Header.Set("Authorization", "Bearer xyz")
	rd := &RequestData{
		Request:   r,
		Body:      "",
		ChiParams: map[string]string{"id": "1"},
	}
	ls := lua.NewState()
	defer ls.Close()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		storeRequestData(ls, rd.Request, rd.Body, rd.ChiParams)
		setRequestGlobals(ls)
	}
}

func BenchmarkTable_GoToLua(b *testing.B) {
	data := map[string]any{"id": 1, "name": "Alice", "email": "alice@test.com"}
	ls := lua.NewState()
	defer ls.Close()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = goToLuaValue(ls, data)
	}
}

func BenchmarkTable_LuaToGo(b *testing.B) {
	ls := lua.NewState()
	defer ls.Close()
	tbl := ls.NewTable()
	tbl.RawSetString("id", lua.LNumber(1))
	tbl.RawSetString("name", lua.LString("Alice"))

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = tableToGoMap(tbl)
	}
}

// No-cache: DoString every iteration (simulates file load + execution)
func BenchmarkRequest_DoString(b *testing.B) {
	eng := initBenchDB()
	defer eng.Close()

	pool := NewLuaStatePool("", "", 4)
	pool.Init()
	for i := 0; i < 4; i++ {
		ls := pool.Get()
		ls.PreloadModule("db", NewDBModule(eng))
		ls.DoString(`local db = require("db"); return db`)
		pool.Put(ls)
	}
	defer pool.Close()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ls := pool.Get()
		ls.DoString(`local db = require("db"); db.User.where("name", "Alice")`)
		pool.Put(ls)
	}
}

// Cached: function preloaded, called directly (simulates script cache)
func BenchmarkRequest_Cached(b *testing.B) {
	eng := initBenchDB()
	defer eng.Close()

	pool := NewLuaStatePool("", "", 4)
	pool.Init()
	cache := NewScriptCache("")
	cache.Collect("HomeController.index")

	handlerScript := `
		local db = require("db")
		function _G.index()
			local users = db.User.where("name", "Alice")
			return {data = users}
		end
	`

	for i := 0; i < 4; i++ {
		ls := pool.Get()
		ls.PreloadModule("db", NewDBModule(eng))
		ls.DoString(`local db = require("db"); return db`)
		ls.DoString(handlerScript)
		cache.PreloadForState(ls)
		pool.Put(ls)
	}
	defer pool.Close()

	r, _ := http.NewRequest("GET", "/", nil)
	rd := &RequestData{
		Request:   r,
		Body:      "",
		ChiParams: map[string]string{},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ls := pool.Get()
		storeRequestData(ls, rd.Request, rd.Body, rd.ChiParams)
		setRequestGlobals(ls)
		fn := cache.GetCachedFunction(ls, "HomeController.index")
		if fn != nil && fn.Type() == lua.LTFunction {
			ls.Push(fn)
			ls.PCall(0, 0, nil)
		}
		pool.Put(ls)
	}
}
