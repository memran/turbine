package queue

import (
	"path/filepath"
	"testing"

	"github.com/memran/turbine/turbine/database"
	_ "modernc.org/sqlite"
)

func TestMigrateDB(t *testing.T) {
	eng := database.New(database.Config{
		Driver: "sqlite",
		DSN:    filepath.Join(t.TempDir(), "queue.db"),
	}, nil)
	if err := eng.Connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer eng.Close()

	if err := MigrateDB(eng); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	has, err := eng.HasTable("job_queue")
	if err != nil {
		t.Fatalf("has table: %v", err)
	}
	if !has {
		t.Fatal("job_queue table was not created")
	}

	// Running it twice must be idempotent.
	if err := MigrateDB(eng); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}
