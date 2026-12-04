package scheduler

import (
	"database/sql"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/memran/turbine/turbine/database"
	"github.com/robfig/cron/v3"
)

// DBExecutor is the database surface used by the scheduler. Driver is required
// so placeholders and boolean literals can match the backend.
type DBExecutor interface {
	Driver() string
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (database.Rows, error)
	QueryRow(string, ...any) database.RowScanner
}

type ScheduledTask struct {
	ID        int64
	Name      string
	JobType   string
	Payload   string
	Schedule  string
	Enabled   bool
	LastRunAt *time.Time
	CreatedAt time.Time
}

type Worker struct {
	db       DBExecutor
	logger   *slog.Logger
	interval time.Duration
	stopCh   chan struct{}
	stopOnce sync.Once
}

func NewWorker(db DBExecutor, logger *slog.Logger) *Worker {
	return &Worker{
		db:       db,
		logger:   logger,
		interval: 10 * time.Second,
		stopCh:   make(chan struct{}),
	}
}

func (w *Worker) Start() {
	if w.logger != nil {
		w.logger.Info("scheduler started", "interval", w.interval)
	}

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			w.tick()
		case <-w.stopCh:
			if w.logger != nil {
				w.logger.Info("scheduler stopped")
			}
			return
		}
	}
}

func (w *Worker) Stop() {
	w.stopOnce.Do(func() { close(w.stopCh) })
}

func (w *Worker) placeholder(n int) string {
	if w.db.Driver() == "postgres" {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

func (w *Worker) tick() {
	tasks, err := w.listEnabled()
	if err != nil {
		if w.logger != nil {
			w.logger.Error("list scheduled tasks", "error", err)
		}
		return
	}

	now := time.Now()
	for _, t := range tasks {
		sched, err := cron.ParseStandard(t.Schedule)
		if err != nil {
			if w.logger != nil {
				w.logger.Error("parse schedule", "name", t.Name, "schedule", t.Schedule, "error", err)
			}
			continue
		}

		lastRun := t.CreatedAt
		if t.LastRunAt != nil {
			lastRun = *t.LastRunAt
		}

		nextRun := sched.Next(lastRun)
		if !nextRun.After(now) {
			w.executeTask(t)
		}
	}
}

func (w *Worker) listEnabled() ([]ScheduledTask, error) {
	enabledLiteral := "1"
	if w.db.Driver() == "postgres" {
		enabledLiteral = "true"
	}
	query := `
		SELECT id, name, job_type, payload, schedule, enabled, last_run_at, created_at
		FROM scheduled_tasks WHERE enabled = ` + enabledLiteral + ` ORDER BY name`
	rows, err := w.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("list scheduled tasks: %w", err)
	}
	defer rows.Close()

	var tasks []ScheduledTask
	for rows.Next() {
		var t ScheduledTask
		var enabledVal, lastRunVal, createdVal any
		if err := rows.Scan(&t.ID, &t.Name, &t.JobType, &t.Payload, &t.Schedule, &enabledVal, &lastRunVal, &createdVal); err != nil {
			return nil, fmt.Errorf("scan scheduled task: %w", err)
		}
		t.Enabled = toBool(enabledVal)
		if ts, ok := parseTimeValue(lastRunVal); ok {
			t.LastRunAt = &ts
		}
		if ts, ok := parseTimeValue(createdVal); ok {
			t.CreatedAt = ts
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (w *Worker) executeTask(t ScheduledTask) {
	if w.logger != nil {
		w.logger.Info("executing scheduled task", "name", t.Name, "job", t.JobType)
	}

	insert := fmt.Sprintf(`
		INSERT INTO job_queue (type, queue, payload, attempts, max_attempts, status, created_at)
		VALUES (%s, 'default', %s, 0, 3, 'pending', CURRENT_TIMESTAMP)`,
		w.placeholder(1), w.placeholder(2))
	if _, err := w.db.Exec(insert, t.JobType, t.Payload); err != nil {
		if w.logger != nil {
			w.logger.Error("push job for task", "name", t.Name, "error", err)
		}
		return
	}

	update := `UPDATE scheduled_tasks SET last_run_at = CURRENT_TIMESTAMP WHERE id = ` + w.placeholder(1)
	if _, err := w.db.Exec(update, t.ID); err != nil && w.logger != nil {
		w.logger.Error("update last_run_at", "id", t.ID, "error", err)
	}
}

// toBool normalises boolean columns across drivers (Postgres bool, SQLite/MySQL
// integers or byte slices).
func toBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int64:
		return x != 0
	case int:
		return x != 0
	case []byte:
		return string(x) == "1" || string(x) == "true" || string(x) == "t"
	case string:
		return x == "1" || x == "true" || x == "t"
	}
	return false
}

// parseTimeValue accepts the shapes different drivers return for timestamps.
func parseTimeValue(v any) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		return x, true
	case string:
		return parseTimeString(x)
	case []byte:
		return parseTimeString(string(x))
	}
	return time.Time{}, false
}

func parseTimeString(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
