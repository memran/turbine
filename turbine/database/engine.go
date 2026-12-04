package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"
)

type Engine struct {
	driver       string
	dsn          string
	db           *sql.DB
	connPool     *ConnPool
	logger       *slog.Logger
	logQueries   bool
	maxOpen      int
	maxIdle      int
	lifetime     int
	poolSize     int
	queryTimeout time.Duration
	stmtCache    *StmtCache
}

type Config struct {
	Driver       string
	DSN          string
	MaxOpen      int
	MaxIdle      int
	Lifetime     int
	LogQueries   bool
	PoolSize     int
	QueryTimeout int
}

func New(cfg Config, logger *slog.Logger) *Engine {
	return &Engine{
		driver:       cfg.Driver,
		dsn:          cfg.DSN,
		logger:       logger,
		logQueries:   cfg.LogQueries,
		maxOpen:      cfg.MaxOpen,
		maxIdle:      cfg.MaxIdle,
		lifetime:     cfg.Lifetime,
		poolSize:     cfg.PoolSize,
		queryTimeout: time.Duration(cfg.QueryTimeout) * time.Second,
	}
}

func normalizeDriver(driver string) string {
	switch driver {
	case "mariadb":
		return "mysql"
	case "postgresql":
		return "postgres"
	case "postgres", "pgx":
		return "postgres"
	case "sqlite3":
		return "sqlite"
	default:
		return driver
	}
}

func (e *Engine) Connect() error {
	e.driver = normalizeDriver(e.driver)
	db, err := sql.Open(e.driver, e.dsn)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	db.SetMaxOpenConns(e.maxOpen)
	db.SetMaxIdleConns(e.maxIdle)
	db.SetConnMaxLifetime(time.Duration(e.lifetime) * time.Second)

	if err := db.Ping(); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	e.db = db
	e.stmtCache = NewStmtCache(db)

	e.connPool = NewConnPool(db, e.poolSize)
	if e.connPool != nil {
		if err := e.connPool.Init(); err != nil {
			if e.logger != nil {
				e.logger.Warn("failed to init db conn pool, continuing without dedicated connections", "error", err)
			}
			e.connPool = nil
		}
	}

	return nil
}

func (e *Engine) Close() error {
	if e.connPool != nil {
		e.connPool.Close()
	}
	if e.stmtCache != nil {
		e.stmtCache.Close()
	}
	if e.db != nil {
		return e.db.Close()
	}
	return nil
}

func (e *Engine) Pool() *ConnPool {
	return e.connPool
}

func (e *Engine) CheckoutConn() *sql.Conn {
	if e.connPool != nil {
		return e.connPool.Get()
	}
	return nil
}

func (e *Engine) ReturnConn(conn *sql.Conn) {
	if e.connPool != nil {
		e.connPool.Put(conn)
	}
}

func (e *Engine) DB() *sql.DB {
	return e.db
}

func (e *Engine) Raw() *sql.DB {
	return e.db
}

func (e *Engine) Exec(query string, args ...any) (sql.Result, error) {
	if e.logQueries {
		e.logger.Debug("exec", "query", query, "args", args)
	}
	ctx, cancel := e.queryContext()
	defer cancel()
	return e.db.ExecContext(ctx, query, args...)
}

func (e *Engine) Query(query string, args ...any) (Rows, error) {
	if e.logQueries {
		e.logger.Debug("query", "query", query, "args", args)
	}
	ctx, cancel := e.queryContext()
	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		cancel()
		return nil, err
	}
	return &timedRows{Rows: rows, cancel: cancel}, nil
}

func (e *Engine) QueryRow(query string, args ...any) RowScanner {
	if e.logQueries {
		e.logger.Debug("queryrow", "query", query, "args", args)
	}
	ctx, cancel := e.queryContext()
	return &timedRow{row: e.db.QueryRowContext(ctx, query, args...), cancel: cancel}
}

// queryContext returns a bounded context for a single database operation.
// A zero QueryTimeout disables the bound.
func (e *Engine) queryContext() (context.Context, context.CancelFunc) {
	if e.queryTimeout > 0 {
		return context.WithTimeout(context.Background(), e.queryTimeout)
	}
	return context.Background(), func() {}
}

// QueryTimeout exposes the configured per-query timeout.
func (e *Engine) QueryTimeout() time.Duration { return e.queryTimeout }

func (e *Engine) Begin() (*sql.Tx, error) {
	return e.db.Begin()
}

func (e *Engine) Transaction(fn func(*sql.Tx) error) error {
	tx, err := e.db.Begin()
	if err != nil {
		return err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit()
}

func (e *Engine) Table(name string) *QueryBuilder {
	return NewQueryBuilder(e, name)
}

func (e *Engine) Driver() string {
	return e.driver
}

func (e *Engine) HasTable(name string) (bool, error) {
	var query string
	switch e.driver {
	case "postgres":
		query = "SELECT COUNT(*) FROM information_schema.tables WHERE table_name = $1"
	case "sqlite":
		query = "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?"
	case "mysql":
		query = "SELECT COUNT(*) FROM information_schema.tables WHERE table_name = ?"
	default:
		query = "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?"
	}

	var count int
	err := e.QueryRow(query, name).Scan(&count)
	return count > 0, err
}

func (e *Engine) GetTables() ([]string, error) {
	var query string
	switch e.driver {
	case "postgres":
		query = "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public'"
	case "mysql":
		query = "SHOW TABLES"
	default:
		query = "SELECT name FROM sqlite_master WHERE type = 'table'"
	}

	rows, err := e.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}
