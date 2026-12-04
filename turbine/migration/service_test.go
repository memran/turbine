package migration

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/memran/turbine/turbine/database"
	_ "modernc.org/sqlite"
)

func setupTestDB(t *testing.T) *database.Engine {
	t.Helper()
	dir := t.TempDir()
	db := database.New(database.Config{
		Driver:   "sqlite",
		DSN:      filepath.Join(dir, "test.db"),
		MaxOpen:  4,
		PoolSize: 2,
	}, nil)
	t.Cleanup(func() { db.Close() })
	return db
}

func TestRunAndRollback(t *testing.T) {
	db := setupTestDB(t)

	svc, err := NewService(db, "testdata/migrations", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	result, err := svc.Run(context.Background(), RunCommand{})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Applied) == 0 {
		t.Fatal("expected at least one migration to be applied")
	}

	t.Logf("Applied %d migrations:", len(result.Applied))
	for _, r := range result.Applied {
		t.Logf("  %s (batch %d)", r.Name, r.Batch)
	}

	entries, err := svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	found := false
	for _, e := range entries {
		if e.Status == "Ran" && e.Batch > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("expected at least one ran migration in status")
	}

	rollback, err := svc.Rollback(context.Background(), RollbackCommand{Step: 1})
	if err != nil {
		t.Fatal(err)
	}

	if len(rollback.Reverted) == 0 {
		t.Fatal("expected at least one migration to be rolled back")
	}

	t.Logf("Rolled back %d migrations:", len(rollback.Reverted))
	for _, r := range rollback.Reverted {
		t.Logf("  %s (batch %d)", r.Name, r.Batch)
	}
}

func TestPreview(t *testing.T) {
	db := setupTestDB(t)

	svc, err := NewService(db, "testdata/migrations", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	preview, err := svc.Preview(context.Background(), PreviewCommand{})
	if err != nil {
		t.Fatal(err)
	}

	if len(preview.Migrations) == 0 {
		t.Fatal("expected at least one migration in preview")
	}

	for _, m := range preview.Migrations {
		t.Logf("%s: %d SQL statements", m.Name, len(m.SQL))
		for _, s := range m.SQL {
			t.Logf("  %s", s)
		}
	}
}

func TestList(t *testing.T) {
	r := NewRegistry("testdata/migrations")
	files, err := r.Scan()
	if err != nil {
		t.Fatal(err)
	}

	if len(files) == 0 {
		t.Fatal("expected at least one migration file")
	}

	for _, f := range files {
		t.Logf("File: %s (timestamp: %s, checksum: %s)", f.Name, f.Timestamp, f.Checksum[:8])
	}
}
