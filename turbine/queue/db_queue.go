package queue

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/memran/turbine/turbine/database"
)

// DBExecutor is the database surface used by the queue. Driver is required so
// placeholders and boolean literals can match the backend.
type DBExecutor interface {
	Driver() string
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (database.Rows, error)
	QueryRow(string, ...any) database.RowScanner
}

type DBStorage struct {
	db     DBExecutor
	logger *slog.Logger
	poll   time.Duration
}

func NewDBStorage(db DBExecutor, logger *slog.Logger) *DBStorage {
	return &DBStorage{db: db, logger: logger, poll: 1 * time.Second}
}

func (s *DBStorage) placeholder(n int) string {
	if s.db.Driver() == "postgres" {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

func (s *DBStorage) Push(job Job) error {
	if job.Queue == "" {
		job.Queue = "default"
	}
	if job.MaxAttempts == 0 {
		job.MaxAttempts = 3
	}
	query := fmt.Sprintf(
		`INSERT INTO job_queue (type, queue, payload, attempts, max_attempts, status, created_at)
		 VALUES (%s, %s, %s, 0, %s, 'pending', CURRENT_TIMESTAMP)`,
		s.placeholder(1), s.placeholder(2), s.placeholder(3), s.placeholder(4),
	)
	_, err := s.db.Exec(query, job.Type, job.Queue, string(job.Payload), job.MaxAttempts)
	if err != nil {
		return fmt.Errorf("queue push: %w", err)
	}
	return nil
}

func (s *DBStorage) PushDelayed(job Job, delay time.Duration) error {
	if job.Queue == "" {
		job.Queue = "default"
	}
	if job.MaxAttempts == 0 {
		job.MaxAttempts = 3
	}
	// Bind the timestamp instead of using SQLite-only DATETIME('now', ...).
	scheduledAt := time.Now().UTC().Add(delay).Format("2006-01-02 15:04:05")
	query := fmt.Sprintf(
		`INSERT INTO job_queue (type, queue, payload, attempts, max_attempts, status, created_at, scheduled_at)
		 VALUES (%s, %s, %s, 0, %s, 'pending', CURRENT_TIMESTAMP, %s)`,
		s.placeholder(1), s.placeholder(2), s.placeholder(3), s.placeholder(4), s.placeholder(5),
	)
	_, err := s.db.Exec(query, job.Type, job.Queue, string(job.Payload), job.MaxAttempts, scheduledAt)
	if err != nil {
		return fmt.Errorf("queue push delayed: %w", err)
	}
	return nil
}

func (s *DBStorage) Poll(ctx context.Context, queueFilter string, handler func(Job) error) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		job, err := s.claimNext(queueFilter)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(s.poll):
			}
			continue
		}

		s.runJob(job, handler)
	}
}

func (s *DBStorage) runJob(job Job, handler func(Job) error) {
	defer func() {
		if r := recover(); r != nil {
			if s.logger != nil {
				s.logger.Error("queue handler panic", "id", job.ID, "panic", r)
			}
			s.fail(job.ID)
		}
	}()

	if err := handler(job); err != nil {
		s.fail(job.ID)
		return
	}
	s.complete(job.ID)
}

func (s *DBStorage) claimNext(queueFilter string) (Job, error) {
	q := `SELECT id, type, queue, payload, attempts, max_attempts
		FROM job_queue
		WHERE status = 'pending'
		AND (scheduled_at IS NULL OR scheduled_at <= CURRENT_TIMESTAMP)`
	args := make([]any, 0)
	if queueFilter != "" {
		q += ` AND queue = ` + s.placeholder(1)
		args = append(args, queueFilter)
	}
	q += ` ORDER BY created_at ASC LIMIT 1`

	row := s.db.QueryRow(q, args...)
	var job Job
	var idInt int64
	var payloadStr string
	if err := row.Scan(&idInt, &job.Type, &job.Queue, &payloadStr, &job.Attempts, &job.MaxAttempts); err != nil {
		if err == sql.ErrNoRows {
			return job, fmt.Errorf("no pending jobs")
		}
		return job, err
	}
	job.ID = strconv.FormatInt(idInt, 10)
	job.Payload = []byte(payloadStr)

	res, err := s.db.Exec(
		`UPDATE job_queue SET status = 'running', attempts = attempts + 1, claimed_at = CURRENT_TIMESTAMP
		 WHERE id = `+s.placeholder(1)+` AND status = 'pending'`, idInt)
	if err != nil {
		return job, fmt.Errorf("claim job %d: %w", idInt, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return job, fmt.Errorf("job %d already claimed", idInt)
	}
	return job, nil
}

func (s *DBStorage) complete(id string) {
	idInt, _ := strconv.ParseInt(id, 10, 64)
	_, err := s.db.Exec(`UPDATE job_queue SET status = 'completed' WHERE id = `+s.placeholder(1), idInt)
	if err != nil && s.logger != nil {
		s.logger.Error("queue ack", "id", id, "error", err)
	}
}

// fail retries the job while attempts remain, otherwise marks it failed.
func (s *DBStorage) fail(id string) {
	idInt, _ := strconv.ParseInt(id, 10, 64)
	retryAt := time.Now().UTC().Add(5 * time.Second).Format("2006-01-02 15:04:05")
	query := fmt.Sprintf(
		`UPDATE job_queue SET
			status = CASE WHEN attempts < max_attempts THEN 'pending' ELSE 'failed' END,
			scheduled_at = CASE WHEN attempts < max_attempts THEN %s ELSE scheduled_at END
		 WHERE id = %s`,
		s.placeholder(1), s.placeholder(2),
	)
	_, err := s.db.Exec(query, retryAt, idInt)
	if err != nil && s.logger != nil {
		s.logger.Error("queue fail", "id", id, "error", err)
	}
}

func (s *DBStorage) Len(queue string) (int, error) {
	q := `SELECT COUNT(*) FROM job_queue WHERE status = 'pending'`
	args := make([]any, 0)
	if queue != "" {
		q += ` AND queue = ` + s.placeholder(1)
		args = append(args, queue)
	}
	var n int
	err := s.db.QueryRow(q, args...).Scan(&n)
	return n, err
}
