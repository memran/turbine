package migration

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/memran/turbine/turbine/database"
)

type LockManager struct {
	engine *database.Engine
}

func NewLockManager(engine *database.Engine) *LockManager {
	return &LockManager{engine: engine}
}

func (lm *LockManager) EnsureTable() error {
	var query string
	switch lm.engine.Driver() {
	case "postgres":
		query = `CREATE TABLE IF NOT EXISTS migration_locks (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			locked BOOLEAN NOT NULL DEFAULT false,
			locked_at TIMESTAMP,
			locked_by VARCHAR(255),
			owner VARCHAR(255)
		)`
	case "mysql":
		query = `CREATE TABLE IF NOT EXISTS migration_locks (
			id INTEGER PRIMARY KEY,
			locked TINYINT(1) NOT NULL DEFAULT 0,
			locked_at DATETIME,
			locked_by VARCHAR(255),
			owner VARCHAR(255)
		)`
	default:
		query = `CREATE TABLE IF NOT EXISTS migration_locks (
			id INTEGER PRIMARY KEY,
			locked INTEGER NOT NULL DEFAULT 0,
			locked_at DATETIME,
			locked_by VARCHAR(255),
			owner VARCHAR(255)
		)`
	}

	_, err := lm.engine.Exec(query)
	if err != nil {
		return err
	}

	var count int
	if err := lm.engine.QueryRow("SELECT COUNT(*) FROM migration_locks").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		_, err = lm.engine.Exec("INSERT INTO migration_locks (id, locked) VALUES (1, 0)")
	}
	return err
}

func (lm *LockManager) Acquire(ctx context.Context) error {
	hostname, _ := os.Hostname()

	var query string
	switch lm.engine.Driver() {
	case "postgres":
		query = `UPDATE migration_locks SET locked = true, locked_at = $1, locked_by = $2 WHERE id = 1 AND locked = false`
	default:
		query = `UPDATE migration_locks SET locked = 1, locked_at = ?, locked_by = ? WHERE id = 1 AND locked = 0`
	}

	result, err := lm.engine.Exec(query, time.Now(), hostname)
	if err != nil {
		return fmt.Errorf("failed to acquire migration lock: %w", err)
	}

	affected, _ := result.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("migration lock is held by another process")
	}
	return nil
}

func (lm *LockManager) Release(ctx context.Context) error {
	var query string
	switch lm.engine.Driver() {
	case "postgres":
		query = `UPDATE migration_locks SET locked = false, locked_at = NULL, locked_by = NULL WHERE id = 1`
	default:
		query = `UPDATE migration_locks SET locked = 0, locked_at = NULL, locked_by = NULL WHERE id = 1`
	}

	_, err := lm.engine.Exec(query)
	return err
}

func (lm *LockManager) IsLocked(ctx context.Context) (bool, string, error) {
	query := `SELECT locked, COALESCE(locked_by,'') FROM migration_locks WHERE id = 1`
	var locked int
	var lockedBy string
	err := lm.engine.QueryRow(query).Scan(&locked, &lockedBy)
	if err != nil {
		return false, "", err
	}
	return locked != 0, lockedBy, nil
}
