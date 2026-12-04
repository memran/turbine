package scheduler

import (
	"database/sql"
	"fmt"
)

// MigrateDB creates the scheduled_tasks table with driver-appropriate types.
func MigrateDB(db interface {
	Driver() string
	Exec(string, ...any) (sql.Result, error)
}) error {
	idType := "INTEGER PRIMARY KEY AUTOINCREMENT"
	tsType := "DATETIME"
	enabledType, enabledDefault := "INTEGER", "1"
	switch db.Driver() {
	case "postgres":
		idType = "SERIAL PRIMARY KEY"
		tsType = "TIMESTAMP"
		enabledType, enabledDefault = "BOOLEAN", "true"
	case "mysql":
		idType = "INTEGER PRIMARY KEY AUTO_INCREMENT"
	}

	query := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS scheduled_tasks (
			id %s,
			name VARCHAR(191) NOT NULL UNIQUE,
			job_type VARCHAR(191) NOT NULL,
			payload TEXT NOT NULL,
			schedule VARCHAR(191) NOT NULL,
			enabled %s DEFAULT %s,
			last_run_at %s,
			created_at %s DEFAULT CURRENT_TIMESTAMP
		)
	`, idType, enabledType, enabledDefault, tsType, tsType)
	_, err := db.Exec(query)
	return err
}
