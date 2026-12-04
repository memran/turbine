package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func newPoolTestEngine(t *testing.T) *Engine {
	t.Helper()
	eng := New(Config{
		Driver:   "sqlite",
		DSN:      filepath.Join(t.TempDir(), "pool.db"),
		PoolSize: 2,
	}, nil)
	if err := eng.Connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { eng.Close() })
	return eng
}

func TestConnPoolLifecycle(t *testing.T) {
	eng := newPoolTestEngine(t)
	pool := eng.Pool()
	if pool == nil {
		t.Fatal("expected a connection pool")
	}

	conn := pool.Get()
	if conn == nil {
		t.Fatal("expected a connection")
	}
	pool.Put(conn)

	conn = pool.Get()
	if conn == nil {
		t.Fatal("expected a reusable connection")
	}
	pool.Put(conn)

	// Put after Close must not panic (it used to send on a closed channel).
	pool.Close()
	pool.Put(conn)
	pool.Close()
}

func TestConnPoolInitFailureReturnsConnections(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "closed.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	pool := NewConnPool(db, 2)
	if pool == nil {
		t.Fatal("expected pool")
	}
	if err := pool.Init(); err == nil {
		t.Fatal("expected Init to fail on a closed database")
	}
}
