package migration

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/memran/turbine/turbine/database"
)

type HistoryStore struct {
	engine    *database.Engine
	tableName string
}

func NewHistoryStore(engine *database.Engine) *HistoryStore {
	return &HistoryStore{
		engine:    engine,
		tableName: "schema_migrations",
	}
}

func (h *HistoryStore) EnsureTable() error {
	var query string
	switch h.engine.Driver() {
	case "postgres":
		query = `CREATE TABLE IF NOT EXISTS schema_migrations (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			batch INTEGER NOT NULL DEFAULT 1,
			checksum VARCHAR(64) NOT NULL,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			duration_ms BIGINT NOT NULL DEFAULT 0,
			success BOOLEAN NOT NULL DEFAULT true,
			rolled_back BOOLEAN NOT NULL DEFAULT false,
			operator VARCHAR(255),
			source VARCHAR(255)
		)`
	case "mysql":
		query = `CREATE TABLE IF NOT EXISTS schema_migrations (
			id INTEGER AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			batch INTEGER NOT NULL DEFAULT 1,
			checksum VARCHAR(64) NOT NULL,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			duration_ms BIGINT NOT NULL DEFAULT 0,
			success TINYINT(1) NOT NULL DEFAULT 1,
			rolled_back TINYINT(1) NOT NULL DEFAULT 0,
			operator VARCHAR(255),
			source VARCHAR(255)
		)`
	default:
		query = `CREATE TABLE IF NOT EXISTS schema_migrations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name VARCHAR(255) NOT NULL,
			batch INTEGER NOT NULL DEFAULT 1,
			checksum VARCHAR(64) NOT NULL,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			duration_ms INTEGER NOT NULL DEFAULT 0,
			success INTEGER NOT NULL DEFAULT 1,
			rolled_back INTEGER NOT NULL DEFAULT 0,
			operator VARCHAR(255),
			source VARCHAR(255)
		)`
	}

	_, err := h.engine.Exec(query)
	return err
}

func (h *HistoryStore) Record(tx *sql.Tx, name, checksum string, batch int, duration time.Duration, operator, source string) error {
	var query string
	switch h.engine.Driver() {
	case "postgres":
		query = `INSERT INTO schema_migrations (name, batch, checksum, applied_at, duration_ms, success, rolled_back, operator, source)
			VALUES ($1, $2, $3, $4, $5, true, false, $6, $7)`
	default:
		query = `INSERT INTO schema_migrations (name, batch, checksum, applied_at, duration_ms, success, rolled_back, operator, source)
			VALUES (?, ?, ?, ?, ?, 1, 0, ?, ?)`
	}
	_, err := tx.Exec(query, name, batch, checksum, time.Now(), duration.Milliseconds(), operator, source)
	return err
}

func (h *HistoryStore) GetRan() (map[string]MigrationRecord, error) {
	falseLiteral := "0"
	if h.engine.Driver() == "postgres" {
		falseLiteral = "false"
	}
	query := `SELECT name, batch, checksum, applied_at, duration_ms, success, rolled_back, COALESCE(operator,''), COALESCE(source,'')
		FROM schema_migrations
		WHERE rolled_back = ` + falseLiteral + `
		ORDER BY id ASC`

	rows, err := h.engine.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]MigrationRecord)
	for rows.Next() {
		var r MigrationRecord
		var successVal, rolledBackVal any
		if err := rows.Scan(&r.Name, &r.Batch, &r.Checksum, &r.AppliedAt, &r.DurationMS, &successVal, &rolledBackVal, &r.Operator, &r.Source); err != nil {
			return nil, err
		}
		r.Success = toBool(successVal)
		r.RolledBack = toBool(rolledBackVal)
		result[r.Name] = r
	}
	return result, rows.Err()
}

func (h *HistoryStore) GetLastBatch() (int, error) {
	var batch int
	_ = h.engine.QueryRow("SELECT COALESCE(MAX(batch), 0) FROM schema_migrations").Scan(&batch)
	return batch, nil
}

func (h *HistoryStore) GetByBatch(batch int) ([]MigrationRecord, error) {
	batchPlaceholder := "?"
	falseLiteral := "0"
	if h.engine.Driver() == "postgres" {
		batchPlaceholder = "$1"
		falseLiteral = "false"
	}
	query := `SELECT name, batch, checksum, applied_at, duration_ms, success, rolled_back, COALESCE(operator,''), COALESCE(source,'')
		FROM schema_migrations
		WHERE batch = ` + batchPlaceholder + ` AND rolled_back = ` + falseLiteral + `
		ORDER BY id DESC`

	rows, err := h.engine.Query(query, batch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []MigrationRecord
	for rows.Next() {
		var r MigrationRecord
		var successVal, rolledBackVal any
		if err := rows.Scan(&r.Name, &r.Batch, &r.Checksum, &r.AppliedAt, &r.DurationMS, &successVal, &rolledBackVal, &r.Operator, &r.Source); err != nil {
			return nil, err
		}
		r.Success = toBool(successVal)
		r.RolledBack = toBool(rolledBackVal)
		records = append(records, r)
	}
	return records, rows.Err()
}

func (h *HistoryStore) MarkRolledBack(tx *sql.Tx, names []string) error {
	for _, name := range names {
		query := `UPDATE schema_migrations SET rolled_back = 1 WHERE name = ?`
		if h.engine.Driver() == "postgres" {
			query = `UPDATE schema_migrations SET rolled_back = true WHERE name = $1`
		}
		if _, err := tx.Exec(query, name); err != nil {
			return fmt.Errorf("failed to mark %s as rolled back: %w", name, err)
		}
	}
	return nil
}

func (h *HistoryStore) GetAll() ([]StatusEntry, error) {
	falseLiteral := "0"
	if h.engine.Driver() == "postgres" {
		falseLiteral = "false"
	}
	query := `SELECT name, batch FROM schema_migrations WHERE rolled_back = ` + falseLiteral + ` ORDER BY id ASC`
	rows, err := h.engine.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []StatusEntry
	for rows.Next() {
		var e StatusEntry
		if err := rows.Scan(&e.Name, &e.Batch); err != nil {
			return nil, err
		}
		e.Status = "Ran"
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func (h *HistoryStore) DropAll() error {
	query := `DELETE FROM schema_migrations`
	_, err := h.engine.Exec(query)
	return err
}

// toBool normalises a boolean column across drivers: Postgres returns bool,
// SQLite/MySQL return an integer or byte slice.
func toBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int64:
		return x != 0
	case int:
		return x != 0
	case []byte:
		return parseBoolString(string(x))
	case string:
		return parseBoolString(x)
	}
	return false
}

func parseBoolString(s string) bool {
	return s == "1" || strings.EqualFold(s, "true") || strings.EqualFold(s, "t")
}
