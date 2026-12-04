package lua

import (
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func newTxTestState(t *testing.T) (*lua.LState, func()) {
	t.Helper()
	eng := testDB(t)
	if _, err := eng.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, email TEXT)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	ls := lua.NewState()
	ls.PreloadModule("db", NewDBModule(eng))
	return ls, func() {
		ls.Close()
		eng.Close()
	}
}

// Writes and reads inside db:transaction must use the transaction, not the
// engine's pool, and tx.Model must be available.
func TestTransactionRoutesThroughTx(t *testing.T) {
	ls, cleanup := newTxTestState(t)
	defer cleanup()

	err := ls.DoString(`
		local db = require("db")
		db:transaction(function(tx)
			tx.User.create({name = "Alice", email = "alice@test.com"})
			assert(tx.User.count() == 1, "read-your-writes failed: " .. tostring(tx.User.count()))
		end)
		assert(db.User.count() == 1, "commit failed: " .. tostring(db.User.count()))
	`)
	if err != nil {
		t.Fatalf("transaction test failed: %v", err)
	}
}

func TestTransactionRollsBackWritesOnError(t *testing.T) {
	ls, cleanup := newTxTestState(t)
	defer cleanup()

	err := ls.DoString(`
		local db = require("db")
		local ok = pcall(function()
			db:transaction(function(tx)
				tx.User.create({name = "Bob", email = "bob@test.com"})
				error("boom")
			end)
		end)
		assert(not ok, "expected transaction to fail")
		assert(db.User.count() == 0, "rollback failed: " .. tostring(db.User.count()))
	`)
	if err != nil {
		t.Fatalf("rollback test failed: %v", err)
	}
}

func TestTransactionManualCommit(t *testing.T) {
	ls, cleanup := newTxTestState(t)
	defer cleanup()

	err := ls.DoString(`
		local db = require("db")
		db:transaction(function(tx)
			tx.User.create({name = "Carol", email = "carol@test.com"})
			tx:commit()
		end)
		assert(db.User.count() == 1, "manual commit failed")
	`)
	if err != nil {
		t.Fatalf("manual commit test failed: %v", err)
	}
}
