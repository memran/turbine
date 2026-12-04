package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/memran/go-consolekit/console"
	"github.com/memran/turbine/turbine"
	"github.com/memran/turbine/turbine/database"
	"github.com/memran/turbine/turbine/logging"
	"github.com/memran/turbine/turbine/migration"
)

func RegisterMigrateCommands(app *console.App, cfg *turbine.Config) {
	logger := logging.New(&logging.Config{
		Lvl: cfg.Logging.Level,
		Fmt: cfg.Logging.Format,
		Out: cfg.Logging.Output,
		Svc: cfg.Logging.Service,
	})

	svcCache := (*migration.Service)(nil)

	getService := func() (*migration.Service, error) {
		if svcCache != nil {
			return svcCache, nil
		}
		if cfg.Database.DSN == "" {
			return nil, fmt.Errorf("no database configured (set database.dsn in turbine.yml)")
		}

		db := database.New(database.Config{
			Driver:     cfg.Database.Driver,
			DSN:        cfg.Database.DSN,
			MaxOpen:    cfg.Database.MaxOpen,
			MaxIdle:    cfg.Database.MaxIdle,
			Lifetime:   cfg.Database.Lifetime,
			LogQueries: cfg.Database.LogQueries,
			PoolSize:   cfg.Database.PoolSize,
		}, logger)

		migDir := cfg.Database.MigrationsDir
		if migDir == "" {
			migDir = "database/migrations"
		}

		svc, err := migration.NewService(db, migDir, nil, logger)
		if err != nil {
			return nil, err
		}
		svcCache = svc
		return svc, nil
	}

	app.Command("migrate").
		Description("Run pending migrations").
		Option("step").
		Shortcut("s").
		Default("0").
		Description("Number of migrations to run (0 = all)").
		Option("preview").
		Default("false").
		Description("Preview SQL without executing").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			step := 0
			fmt.Sscanf(ctx.Option("step"), "%d", &step)
			isPreview := ctx.Option("preview") == "true"

			spinner := ctx.Output().Spinner("Migrating...")
			spinner.Start()
			svc.SetOnProgress(func(p migration.MigrationProgress) {
				switch p.Action {
				case "migrating":
					spinner.UpdateText(fmt.Sprintf("[%d/%d] %s", p.Index+1, p.Total, p.Name))
				case "error":
					// error details shown in final output
				}
			})

			result, err := svc.Run(context.Background(), migration.RunCommand{
				Step:     step,
				DryRun:   isPreview,
				Operator: "cli",
				Source:   "console",
			})
			if err != nil {
				return err
			}

			if isPreview {
				for _, sql := range result.PlannedSQL {
					ctx.Info(sql)
				}
				return nil
			}

			if len(result.Applied) == 0 && len(result.Errors) == 0 {
				spinner.Success("Nothing to migrate")
				return nil
			}

			for _, r := range result.Applied {
				ctx.Success(fmt.Sprintf("Migrated: %s (batch %d)", r.Name, r.Batch))
			}
			for _, e := range result.Errors {
				ctx.Error(e)
			}
			if len(result.Errors) == 0 {
				spinner.Success(fmt.Sprintf("Migrated %d migration(s)", len(result.Applied)))
			} else {
				spinner.Error(fmt.Sprintf("%d migration(s) failed", len(result.Errors)))
			}
			return nil
		})

	app.Command("migrate:rollback").
		Description("Rollback migration batches").
		Option("step").
		Shortcut("s").
		Default("0").
		Description("Number of batches to roll back (0 = last batch)").
		Option("name").
		Shortcut("n").
		Default("").
		Description("Specific migration name to roll back").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}
			step := 0
			fmt.Sscanf(ctx.Option("step"), "%d", &step)

			spinner := ctx.Output().Spinner("Rolling back...")
			spinner.Start()
			svc.SetOnProgress(func(p migration.MigrationProgress) {
				switch p.Action {
				case "rolling_back":
					spinner.UpdateText(fmt.Sprintf("[%d/%d] %s", p.Index+1, p.Total, p.Name))
				case "error":
				}
			})

			result, err := svc.Rollback(context.Background(), migration.RollbackCommand{
				Step:     step,
				Name:     ctx.Option("name"),
				Operator: "cli",
				Source:   "console",
			})
			if err != nil {
				return err
			}

			if len(result.Reverted) == 0 && len(result.Errors) == 0 {
				spinner.Success("Nothing to roll back")
				return nil
			}

			for _, r := range result.Reverted {
				ctx.Success(fmt.Sprintf("Rolled back: %s (batch %d)", r.Name, r.Batch))
			}
			for _, e := range result.Errors {
				ctx.Error(e)
			}
			if len(result.Errors) == 0 {
				spinner.Success(fmt.Sprintf("Rolled back %d migration(s)", len(result.Reverted)))
			} else {
				spinner.Error(fmt.Sprintf("%d rollback(s) failed", len(result.Errors)))
			}
			return nil
		})

	app.Command("migrate:status").
		Description("Show the status of all migrations").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			entries, err := svc.Status(context.Background())
			if err != nil {
				return err
			}

			table := ctx.Output().Table().Headers("MIGRATION", "BATCH", "STATUS")
			for _, e := range entries {
				batch := ""
				if e.Batch > 0 {
					batch = fmt.Sprintf("%d", e.Batch)
				}
				table.Row(e.Name, batch, e.Status)
			}
			table.Render()
			return nil
		})

	app.Command("migrate:list").
		Description("List all migration files").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			files, err := svc.List(context.Background())
			if err != nil {
				return err
			}

			table := ctx.Output().Table().Headers("MIGRATION", "TIMESTAMP")
			for _, f := range files {
				table.Row(f.Name, f.Timestamp)
			}
			table.Render()
			return nil
		})

	app.Command("migrate:fresh").
		Description("Drop all tables and re-run all migrations").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			spinner := ctx.Output().Spinner("Refreshing...")
			spinner.Start()
			svc.SetOnProgress(func(p migration.MigrationProgress) {
				switch p.Action {
				case "migrating":
					spinner.UpdateText(fmt.Sprintf("[%d/%d] %s", p.Index+1, p.Total, p.Name))
				case "error":
				}
			})

			result, err := svc.Fresh(context.Background(), "cli", "console")
			if err != nil {
				return err
			}

			for _, r := range result.Applied {
				ctx.Success(fmt.Sprintf("Migrated: %s (batch %d)", r.Name, r.Batch))
			}
			if len(result.Errors) == 0 {
				spinner.Success(fmt.Sprintf("Fresh migration complete (%d migration(s))", len(result.Applied)))
			} else {
				spinner.Error(fmt.Sprintf("%d migration(s) failed", len(result.Errors)))
			}
			return nil
		})

	app.Command("seed").
		Description("Run a seeder").
		Argument("name").
		Required().
		Description("Seeder name (e.g. UserSeeder)").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			wd, _ := os.Getwd()
			seeder := migration.NewSeederService(svc.Engine(), wd+"/database/seeders", logger)
			if err := seeder.Run(context.Background(), ctx.Arg("name")); err != nil {
				return err
			}
			ctx.Success(fmt.Sprintf("Seeder %s ran successfully", ctx.Arg("name")))
			return nil
		})

	app.Command("seed:all").
		Description("Run all seeders").
		Handle(func(ctx *console.Context) error {
			svc, err := getService()
			if err != nil {
				return err
			}

			wd, _ := os.Getwd()
			seeder := migration.NewSeederService(svc.Engine(), wd+"/database/seeders", logger)
			failed := 0
			seeder.OnProgress = func(p migration.SeederProgress) {
				if p.Error != nil {
					failed++
					ctx.Error(fmt.Sprintf("[%d/%d] %s FAILED — %v", p.Index+1, p.Total, p.Name, p.Error))
				} else {
					ctx.Success(fmt.Sprintf("[%d/%d] %s seeded", p.Index+1, p.Total, p.Name))
				}
			}

			spinner := ctx.Output().Spinner("Seeding...")
			spinner.Start()
			if err := seeder.RunAll(context.Background()); err != nil {
				return err
			}
			if failed == 0 {
				spinner.Success("All seeders ran successfully")
			} else {
				spinner.Error(fmt.Sprintf("%d seeder(s) failed", failed))
			}
			return nil
		})
}
