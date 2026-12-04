package queue

import (
	"database/sql"
	"fmt"
)

// MigrateDB creates the queue table with driver-appropriate types.
func MigrateDB(db interface {
	Driver() string
	Exec(string, ...any) (sql.Result, error)
}) error {
	idType := "INTEGER PRIMARY KEY AUTOINCREMENT"
	tsType := "DATETIME"
	switch db.Driver() {
	case "postgres":
		idType = "SERIAL PRIMARY KEY"
		tsType = "TIMESTAMP"
	case "mysql":
		idType = "INTEGER PRIMARY KEY AUTO_INCREMENT"
	}

	query := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS job_queue (
			id %s,
			type VARCHAR(191) NOT NULL,
			queue VARCHAR(64) NOT NULL DEFAULT 'default',
			payload TEXT NOT NULL,
			attempts INTEGER DEFAULT 0,
			max_attempts INTEGER DEFAULT 3,
			status VARCHAR(32) DEFAULT 'pending',
			created_at %s DEFAULT CURRENT_TIMESTAMP,
			scheduled_at %s,
			claimed_at %s
		)
	`, idType, tsType, tsType, tsType)
	if _, err := db.Exec(query); err != nil {
		return err
	}

	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_job_queue_status ON job_queue(status)`); err != nil {
		return err
	}
	_, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_job_queue_queue ON job_queue(queue)`)
	return err
}
