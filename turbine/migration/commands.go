package migration

import "time"

type MigrationProgress struct {
	Name   string
	Index  int
	Total  int
	Action string // "migrating", "rolling_back", "error"
	Error  error
}

type RunCommand struct {
	Step     int
	DryRun   bool
	Operator string
	Source   string
}

type RollbackCommand struct {
	Step     int
	Name     string
	DryRun   bool
	Operator string
	Source   string
}

type PreviewCommand struct {
	Names []string
}

type MigrationRecord struct {
	Name       string    `json:"name"`
	Batch      int       `json:"batch"`
	Checksum   string    `json:"checksum"`
	AppliedAt  time.Time `json:"applied_at"`
	DurationMS int64     `json:"duration_ms"`
	Success    bool      `json:"success"`
	RolledBack bool      `json:"rolled_back"`
	Operator   string    `json:"operator,omitempty"`
	Source     string    `json:"source,omitempty"`
}

type Result struct {
	Applied    []MigrationRecord `json:"applied"`
	Reverted   []MigrationRecord `json:"reverted"`
	PlannedSQL []string          `json:"planned_sql,omitempty"`
	Errors     []string          `json:"errors,omitempty"`
	Duration   time.Duration     `json:"duration"`
}

type StatusEntry struct {
	Name   string `json:"name"`
	Batch  int    `json:"batch"`
	Status string `json:"status"`
}

type FileEntry struct {
	Name      string `json:"name"`
	Timestamp string `json:"timestamp"`
}

type PreviewResult struct {
	Migrations []MigrationPreview `json:"migrations"`
}

type MigrationPreview struct {
	Name string   `json:"name"`
	SQL  []string `json:"sql"`
}
