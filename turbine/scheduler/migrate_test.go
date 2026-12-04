package scheduler

import (
	"path/filepath"
	"testing"

	"github.com/memran/turbine/turbine/database"
	_ "modernc.org/sqlite"
)

func TestMigrateDB(t *testing.T) {
	eng := database.New(database.Config{
		Driver: "sqlite",
		DSN:    filepath.Join(t.TempDir(), "scheduler.db"),
	}, nil)
	if err := eng.Connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer eng.Close()

	if err := MigrateDB(eng); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	has, err := eng.HasTable("scheduled_tasks")
	if err != nil {
		t.Fatalf("has table: %v", err)
	}
	if !has {
		t.Fatal("scheduled_tasks table was not created")
	}

	if err := MigrateDB(eng); err != nil {
		t.Fatalf("second migrate: %v", err)
	}

	// The worker must be able to read the table it just created.
	w := NewWorker(eng, nil)
	tasks, err := w.listEnabled()
	if err != nil {
		t.Fatalf("list enabled: %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("expected no tasks, got %d", len(tasks))
	}
}
