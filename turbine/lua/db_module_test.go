package lua

import (
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/memran/turbine/turbine/database"
	lua "github.com/yuin/gopher-lua"
	_ "modernc.org/sqlite"
)

func testDB(t *testing.T) *database.Engine {
	t.Helper()
	dir := t.TempDir()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	eng := database.New(database.Config{
		Driver: "sqlite",
		DSN:    "file:" + dir + "/test.db?_pragma=journal_mode(WAL)",
	}, logger)
	if err := eng.Connect(); err != nil {
		t.Fatalf("failed to connect: %v", err)
	}
	t.Cleanup(func() { eng.Close() })
	return eng
}

func TestModelAllRespectsMaxResults(t *testing.T) {
	eng := testDB(t)
	if _, err := eng.Exec(`CREATE TABLE widgets (id INTEGER PRIMARY KEY, name TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := eng.Exec(`INSERT INTO widgets (name) VALUES (?)`, "w"); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng, WithMaxResults(2)))

	err := ls.DoString(`
		local db = require("db")
		assert(#db.Widget.all() == 2, "default all() must be capped")
		assert(#db.Widget.all(1) == 1, "explicit limit must apply")
		assert(#db.Widget.all(10) == 2, "explicit limit must not raise the cap")
	`)
	if err != nil {
		t.Fatalf("max results test failed: %v", err)
	}
}

func TestRawSQLCanBeDisabled(t *testing.T) {
	eng := testDB(t)
	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng, WithRawSQLDisabled(true)))

	err := ls.DoString(`
		local db = require("db")
		db.raw("SELECT 1")
	`)
	if err == nil || !strings.Contains(err.Error(), "raw SQL is disabled") {
		t.Fatalf("expected raw SQL disabled error, got %v", err)
	}

	err = ls.DoString(`
		local db = require("db")
		db.sql.raw("SELECT 1")
	`)
	if err == nil || !strings.Contains(err.Error(), "raw SQL is disabled") {
		t.Fatalf("expected db.sql.raw disabled error, got %v", err)
	}
}

func TestDBModule_ModelProxy(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		local users = db.User
		assert(users ~= nil, "db.User should exist")
		assert(users._table == "users", "expected table name 'users', got " .. users._table)
	`)
	if err != nil {
		t.Fatalf("model proxy test failed: %v", err)
	}
}

func TestDBModule_CreateAndFind(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		local user = db.User.create({name = "Alice", email = "alice@test.com"})
		assert(user ~= nil, "create should return a value")
		assert(user.name == "Alice", "expected name Alice, got " .. tostring(user.name))
		assert(user.email == "alice@test.com", "expected email alice@test.com, got " .. tostring(user.email))

		local found = db.User.find(user.id)
		assert(found ~= nil, "find should return a value")
		assert(found.name == "Alice", "expected name Alice via find, got " .. tostring(found.name))
	`)
	if err != nil {
		t.Fatalf("create/find test failed: %v", err)
	}
}

func TestDBModule_All(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		db.User.create({name = "Alice", email = "alice@test.com"})
		db.User.create({name = "Bob", email = "bob@test.com"})

		local all = db.User.all()
		assert(#all == 2, "expected 2 users, got " .. #all)
	`)
	if err != nil {
		t.Fatalf("all test failed: %v", err)
	}
}

func TestDBModule_Update(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		local user = db.User.create({name = "Alice", email = "alice@test.com"})
		local affected = db.User.update(user.id, {name = "Alicia"})
		assert(affected == 1, "expected 1 affected row, got " .. affected)

		local updated = db.User.find(user.id)
		assert(updated.name == "Alicia", "expected name Alicia, got " .. tostring(updated.name))
	`)
	if err != nil {
		t.Fatalf("update test failed: %v", err)
	}
}

func TestDBModule_Delete(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		local user = db.User.create({name = "Alice", email = "alice@test.com"})
		local affected = db.User.delete(user.id)
		assert(affected == 1, "expected 1 affected row, got " .. affected)
		assert(#db.User.all() == 0, "expected 0 users after delete")
	`)
	if err != nil {
		t.Fatalf("delete test failed: %v", err)
	}
}

func TestDBModule_Where(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		db.User.create({name = "Alice", email = "alice@test.com"})
		db.User.create({name = "Bob", email = "bob@test.com"})

		local results = db.User.where("name", "Alice")
		assert(#results == 1, "expected 1 result, got " .. #results)
		assert(results[1].name == "Alice", "expected name Alice, got " .. tostring(results[1].name))
	`)
	if err != nil {
		t.Fatalf("where test failed: %v", err)
	}
}

func TestDBModule_First(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		db.User.create({name = "Alice", email = "alice@test.com"})
		local first = db.User.first()
		assert(first ~= nil, "first() should return a value")
		assert(first.name == "Alice", "expected name Alice, got " .. tostring(first.name))
	`)
	if err != nil {
		t.Fatalf("first test failed: %v", err)
	}
}

func TestDBModule_CountAndExists(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		assert(db.User.count() == 0, "expected count 0")
		assert(db.User.exists() == false, "expected exists false")

		db.User.create({name = "Alice", email = "alice@test.com"})
		assert(db.User.count() == 1, "expected count 1")
		assert(db.User.exists() == true, "expected exists true")
	`)
	if err != nil {
		t.Fatalf("count/exists test failed: %v", err)
	}
}

func TestDBModule_OrderByAndLimit(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		db.User.create({name = "Charlie"})
		db.User.create({name = "Alice"})
		db.User.create({name = "Bob"})

		local ordered = db.User.order_by("name", "ASC")
		assert(#ordered == 3, "expected 3 ordered results")
		assert(ordered[1].name == "Alice", "expected first Alice, got " .. tostring(ordered[1].name))

		local limited = db.User.limit(2)
		assert(#limited == 2, "expected 2 limited results")
	`)
	if err != nil {
		t.Fatalf("order_by/limit test failed: %v", err)
	}
}

func TestDBModule_PascalToSnake(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE blog_posts (id INTEGER PRIMARY KEY, title TEXT, body TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		local posts = db.BlogPost
		assert(posts ~= nil, "db.BlogPost should exist")
		assert(posts._table == "blog_posts", "expected blog_posts, got " .. posts._table)
	`)
	if err != nil {
		t.Fatalf("pascal to snake test failed: %v", err)
	}
}

func TestDBModule_RawSQL(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")

		local affected = db.raw("INSERT INTO users (name, email) VALUES (?, ?)", "Raw", "raw@test.com")
		assert(affected == 1, "expected 1 affected row from insert, got " .. tostring(affected))

		local rows = db.raw("SELECT * FROM users WHERE name = ?", "Raw")
		assert(#rows == 1, "expected 1 row, got " .. #rows)
		assert(rows[1].email == "raw@test.com", "expected raw@test.com, got " .. tostring(rows[1].email))

		local count = db.raw("SELECT COUNT(*) as cnt FROM users")
		assert(#count == 1, "expected 1 row from count query")
	`)
	if err != nil {
		t.Fatalf("raw sql test failed: %v", err)
	}
}

func TestDBModule_SqlRaw(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")

		local affected = db.sql.raw("INSERT INTO users (name, email) VALUES (?, ?)", "SQL", "sql@test.com")
		assert(affected == 1, "expected 1 affected row, got " .. tostring(affected))

		local rows = db.sql.raw("SELECT * FROM users WHERE name = ?", "SQL")
		assert(#rows == 1, "expected 1 row, got " .. #rows)
		assert(rows[1].email == "sql@test.com", "expected sql@test.com, got " .. tostring(rows[1].email))
	`)
	if err != nil {
		t.Fatalf("sql.raw test failed: %v", err)
	}
}

func TestDBModule_Transaction(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")

		db:transaction(function(tx)
			db.User.create({name = "TxUser", email = "tx@test.com"})
		end)

		assert(db.User.count() == 1, "expected 1 user after transaction")
		assert(db.User.first().name == "TxUser", "expected TxUser, got " .. tostring(db.User.first().name))
	`)
	if err != nil {
		t.Fatalf("transaction test failed: %v", err)
	}
}

func TestDBModule_TransactionRollback(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")

		local ok, err = pcall(function()
			db:transaction(function(tx)
				error("force rollback")
			end)
		end)
		assert(not ok, "transaction should have failed")
		assert(db.User.count() == 0, "expected 0 users after rollback of empty tx")
	`)
	if err != nil {
		t.Fatalf("transaction rollback test failed: %v", err)
	}
}

func TestDBModule_TransactionManualCommit(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")

		local tx = db:begin()
		local affected = db.raw("INSERT INTO users (name, email) VALUES (?, ?)", "Manual", "manual@test.com")
		assert(affected == 1, "expected 1 affected row, got " .. tostring(affected))
		tx:commit()

		assert(db.User.count() == 1, "expected 1 user after manual commit")
	`)
	if err != nil {
		t.Fatalf("manual commit test failed: %v", err)
	}
}

func TestDBModule_Truncate(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls := lua.NewState()
	defer ls.Close()
	ls.PreloadModule("db", NewDBModule(eng))

	err = ls.DoString(`
		local db = require("db")
		db.User.create({name = "Alice"})
		db.User.create({name = "Bob"})
		assert(db.User.count() == 2, "expected 2 users before truncate")

		db.User.truncate()
		assert(db.User.count() == 0, "expected 0 users after truncate")
	`)
	if err != nil {
		t.Fatalf("truncate test failed: %v", err)
	}
}

func TestDBModule_MultipleStates(t *testing.T) {
	eng := testDB(t)
	_, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	ls1 := lua.NewState()
	defer ls1.Close()
	ls1.PreloadModule("db", NewDBModule(eng))

	ls2 := lua.NewState()
	defer ls2.Close()
	ls2.PreloadModule("db", NewDBModule(eng))

	err = ls1.DoString(`
		local db = require("db")
		db.User.create({name = "Alice", email = "alice@test.com"})
		assert(db.User.count() == 1, "state1 expected 1 user")
	`)
	if err != nil {
		t.Fatalf("state1 test failed: %v", err)
	}

	err = ls2.DoString(`
		local db = require("db")
		assert(db.User.count() == 1, "state2 expected 1 user (shared db)")
	`)
	if err != nil {
		t.Fatalf("state2 test failed: %v", err)
	}
}

func TestDBModule_ModelCacheIsolation(t *testing.T) {
	eng := testDB(t)

	ls1 := lua.NewState()
	defer ls1.Close()
	ls1.PreloadModule("db", NewDBModule(eng))

	ls2 := lua.NewState()
	defer ls2.Close()
	ls2.PreloadModule("db", NewDBModule(eng))

	customModel1 := ls1.NewTable()
	customModel1.RawSetString("foo", lua.LString("bar"))
	ls1.SetGlobal("injected", customModel1)

	customModel2 := ls2.NewTable()
	customModel2.RawSetString("foo", lua.LString("baz"))
	ls2.SetGlobal("injected", customModel2)

	err := ls1.DoString(`
		local db = require("db")
		assert(db.User ~= nil, "db.User should exist")
	`)
	if err != nil {
		t.Fatalf("state1 model cache test failed: %v", err)
	}

	err = ls2.DoString(`
		local db = require("db")
		assert(db.User ~= nil, "db.User should exist in state2")
	`)
	if err != nil {
		t.Fatalf("state2 model cache test failed: %v", err)
	}
}
