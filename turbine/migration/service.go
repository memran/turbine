package migration

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/memran/turbine/turbine/database"
	"github.com/memran/turbine/turbine/events"
	"github.com/memran/turbine/turbine/migration/dsl"
	"github.com/memran/turbine/turbine/migration/sqlgen"
)

type Service struct {
	engine     *database.Engine
	registry   *Registry
	history    *HistoryStore
	locker     *LockManager
	audit      *AuditPublisher
	planner    *Planner
	logger     *slog.Logger
	onProgress func(MigrationProgress)
}

func NewService(engine *database.Engine, dir string, dispatcher *events.Dispatcher, logger *slog.Logger) (*Service, error) {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	gen := newGenerator(engine.Driver())

	if err := engine.Connect(); err != nil {
		return nil, fmt.Errorf("failed to connect database: %w", err)
	}

	svc := &Service{
		engine:   engine,
		registry: NewRegistry(dir),
		history:  NewHistoryStore(engine),
		locker:   NewLockManager(engine),
		audit:    NewAuditPublisher(dispatcher),
		planner:  NewPlanner(gen),
		logger:   logger,
	}

	if err := svc.history.EnsureTable(); err != nil {
		return nil, fmt.Errorf("failed to create history table: %w", err)
	}
	if err := svc.locker.EnsureTable(); err != nil {
		return nil, fmt.Errorf("failed to create lock table: %w", err)
	}

	return svc, nil
}

func newGenerator(driver string) sqlgen.SQLGenerator {
	switch driver {
	case "postgres":
		return sqlgen.NewPostgresGenerator()
	case "mysql":
		return sqlgen.NewMySQLGenerator()
	default:
		return sqlgen.NewSQLiteGenerator()
	}
}

func (s *Service) Engine() *database.Engine { return s.engine }

func (s *Service) SetOnProgress(fn func(MigrationProgress)) {
	s.onProgress = fn
}

func (s *Service) Run(ctx context.Context, cmd RunCommand) (*Result, error) {
	if err := s.locker.Acquire(ctx); err != nil {
		return nil, err
	}
	defer s.locker.Release(ctx)

	start := time.Now()
	result := &Result{}

	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}

	ran, err := s.history.GetRan()
	if err != nil {
		return nil, err
	}

	var pending []MigrationFile
	for _, f := range files {
		if _, ok := ran[f.Name]; !ok {
			pending = append(pending, f)
		}
	}

	if len(pending) == 0 {
		return result, nil
	}

	if cmd.Step > 0 && cmd.Step < len(pending) {
		pending = pending[:cmd.Step]
	}

	batch, _ := s.history.GetLastBatch()
	batch++

	for i, f := range pending {
		if s.onProgress != nil {
			s.onProgress(MigrationProgress{Name: f.Name, Index: i, Total: len(pending), Action: "migrating"})
		}
		migStart := time.Now()

		loaded, err := s.registry.Load(f)
		if err != nil {
			if s.onProgress != nil {
				s.onProgress(MigrationProgress{Name: f.Name, Index: i, Total: len(pending), Action: "error", Error: err})
			}
			result.Errors = append(result.Errors, err.Error())
			s.audit.MigrationFailed(f.Name, cmd.Operator, cmd.Source, err)
			continue
		}

		sb := dsl.NewSchemaBuilder()
		if err := loaded.Up(sb); err != nil {
			if s.onProgress != nil {
				s.onProgress(MigrationProgress{Name: f.Name, Index: i, Total: len(pending), Action: "error", Error: err})
			}
			result.Errors = append(result.Errors, err.Error())
			s.audit.MigrationFailed(f.Name, cmd.Operator, cmd.Source, err)
			continue
		}

		planSQL, err := s.planner.BuildSQL(sb)
		if err != nil {
			if s.onProgress != nil {
				s.onProgress(MigrationProgress{Name: f.Name, Index: i, Total: len(pending), Action: "error", Error: err})
			}
			result.Errors = append(result.Errors, err.Error())
			s.audit.MigrationFailed(f.Name, cmd.Operator, cmd.Source, err)
			continue
		}

		if cmd.DryRun {
			result.PlannedSQL = append(result.PlannedSQL, planSQL...)
			continue
		}

		if err := s.engine.Transaction(func(tx *sql.Tx) error {
			for _, stmt := range planSQL {
				if _, err := tx.Exec(stmt); err != nil {
					return fmt.Errorf("SQL error in %s: %w", f.Name, err)
				}
			}
			return s.history.Record(tx, f.Name, f.Checksum, batch, time.Since(migStart), cmd.Operator, cmd.Source)
		}); err != nil {
			if s.onProgress != nil {
				s.onProgress(MigrationProgress{Name: f.Name, Index: i, Total: len(pending), Action: "error", Error: err})
			}
			result.Errors = append(result.Errors, err.Error())
			s.audit.MigrationFailed(f.Name, cmd.Operator, cmd.Source, err)
			continue
		}

		record := MigrationRecord{
			Name:       f.Name,
			Batch:      batch,
			Checksum:   f.Checksum,
			AppliedAt:  time.Now(),
			DurationMS: time.Since(migStart).Milliseconds(),
			Success:    true,
			Operator:   cmd.Operator,
			Source:     cmd.Source,
		}
		result.Applied = append(result.Applied, record)
		s.audit.MigrationApplied(record)
	}

	result.Duration = time.Since(start)
	return result, nil
}

func (s *Service) Rollback(ctx context.Context, cmd RollbackCommand) (*Result, error) {
	if err := s.locker.Acquire(ctx); err != nil {
		return nil, err
	}
	defer s.locker.Release(ctx)

	start := time.Now()
	result := &Result{}

	var toRollback []MigrationRecord
	if cmd.Name != "" {
		ran, err := s.history.GetRan()
		if err != nil {
			return nil, err
		}
		if r, ok := ran[cmd.Name]; ok {
			toRollback = append(toRollback, r)
		}
	} else {
		lastBatch, _ := s.history.GetLastBatch()
		if lastBatch == 0 {
			return result, nil
		}

		step := cmd.Step
		if step <= 0 {
			step = 1
		}

		for b := lastBatch; b > lastBatch-step && b > 0; b-- {
			recs, err := s.history.GetByBatch(b)
			if err != nil {
				return nil, err
			}
			toRollback = append(toRollback, recs...)
		}
	}

	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}
	fileMap := make(map[string]MigrationFile)
	for _, f := range files {
		fileMap[f.Name] = f
	}

	for i, rec := range toRollback {
		if s.onProgress != nil {
			s.onProgress(MigrationProgress{Name: rec.Name, Index: i, Total: len(toRollback), Action: "rolling_back"})
		}
		f, ok := fileMap[rec.Name]
		if !ok {
			result.Errors = append(result.Errors, fmt.Sprintf("migration file not found: %s", rec.Name))
			continue
		}

		loaded, err := s.registry.Load(f)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			continue
		}

		if loaded.Down == nil {
			result.Errors = append(result.Errors, fmt.Sprintf("migration %s has no down function", f.Name))
			continue
		}

		sb := dsl.NewSchemaBuilder()
		if err := loaded.Down(sb); err != nil {
			result.Errors = append(result.Errors, err.Error())
			continue
		}

		planSQL, err := s.planner.BuildSQL(sb)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			continue
		}

		if cmd.DryRun {
			result.PlannedSQL = append(result.PlannedSQL, planSQL...)
			continue
		}

		if err := s.engine.Transaction(func(tx *sql.Tx) error {
			for _, stmt := range planSQL {
				if _, err := tx.Exec(stmt); err != nil {
					return fmt.Errorf("SQL error in rollback %s: %w", f.Name, err)
				}
			}
			return s.history.MarkRolledBack(tx, []string{f.Name})
		}); err != nil {
			result.Errors = append(result.Errors, err.Error())
			s.audit.MigrationFailed(f.Name, cmd.Operator, cmd.Source, err)
			continue
		}

		record := MigrationRecord{
			Name:       f.Name,
			Batch:      rec.Batch,
			Operator:   cmd.Operator,
			Source:     cmd.Source,
			RolledBack: true,
		}
		result.Reverted = append(result.Reverted, record)
		s.audit.MigrationRolledBack(record)
	}

	result.Duration = time.Since(start)
	return result, nil
}

func (s *Service) Preview(ctx context.Context, cmd PreviewCommand) (*PreviewResult, error) {
	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}

	preview := &PreviewResult{}

	for _, f := range files {
		if len(cmd.Names) > 0 {
			found := false
			for _, n := range cmd.Names {
				if f.Name == n {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}

		loaded, err := s.registry.Load(f)
		if err != nil {
			continue
		}

		sb := dsl.NewSchemaBuilder()
		if err := loaded.Up(sb); err != nil {
			continue
		}

		planSQL, err := s.planner.BuildSQL(sb)
		if err != nil {
			continue
		}

		preview.Migrations = append(preview.Migrations, MigrationPreview{
			Name: f.Name,
			SQL:  planSQL,
		})
	}

	return preview, nil
}

func (s *Service) Status(ctx context.Context) ([]StatusEntry, error) {
	ran, err := s.history.GetAll()
	if err != nil {
		return nil, err
	}

	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}

	ranMap := make(map[string]bool)
	for _, r := range ran {
		ranMap[r.Name] = true
	}

	for _, f := range files {
		if !ranMap[f.Name] {
			ran = append(ran, StatusEntry{
				Name:   f.Name,
				Status: "Pending",
			})
		}
	}

	return ran, nil
}

func (s *Service) List(ctx context.Context) ([]FileEntry, error) {
	files, err := s.registry.Scan()
	if err != nil {
		return nil, err
	}
	entries := make([]FileEntry, len(files))
	for i, f := range files {
		entries[i] = FileEntry{
			Name:      f.Name,
			Timestamp: f.Timestamp,
		}
	}
	return entries, nil
}

func (s *Service) Fresh(ctx context.Context, operator, source string) (*Result, error) {
	if err := s.locker.Acquire(ctx); err != nil {
		return nil, err
	}
	defer s.locker.Release(ctx)

	tables, err := s.engine.GetTables()
	if err != nil {
		return nil, err
	}

	for _, name := range tables {
		if name == "schema_migrations" || name == "migration_locks" {
			continue
		}
		s.engine.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", name))
	}

	s.history.DropAll()

	return s.Run(ctx, RunCommand{Operator: operator, Source: source})
}
