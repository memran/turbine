package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/memran/go-consolekit/console"
	"github.com/memran/turbine/turbine"
	"github.com/memran/turbine/turbine/ai"
	"github.com/memran/turbine/turbine/auth"
	"github.com/memran/turbine/turbine/cache"
	"github.com/memran/turbine/turbine/database"
	"github.com/memran/turbine/turbine/email"
	"github.com/memran/turbine/turbine/events"
	"github.com/memran/turbine/turbine/logging"
	turbinelua "github.com/memran/turbine/turbine/lua"
	"github.com/memran/turbine/turbine/queue"
	"github.com/memran/turbine/turbine/scheduler"
)

func RegisterQueueCommands(app *console.App, cfg *turbine.Config) {
	cmdLogger := logging.New(&logging.Config{
		Lvl: cfg.Logging.Level,
		Fmt: cfg.Logging.Format,
		Out: cfg.Logging.Output,
		Svc: cfg.Logging.Service,
	})

	getDB := func() (*database.Engine, error) {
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
		}, cmdLogger)
		if err := db.Connect(); err != nil {
			return nil, fmt.Errorf("database connect: %w", err)
		}
		return db, nil
	}

	getLuaEngine := func() (*turbinelua.Engine, error) {
		var aiGw *ai.Gateway
		if cfg.AI.Provider != "" {
			aiGw = ai.New(cfg.AI.Provider, cfg.AI.APIKey, cfg.AI.BaseURL, cfg.AI.Model)
		}
		var mailClient *email.Client
		if cfg.Email.Host != "" {
			mailClient = email.New(email.Config{
				Host:     cfg.Email.Host,
				Port:     cfg.Email.Port,
				Username: cfg.Email.Username,
				Password: cfg.Email.Password,
				From:     cfg.Email.From,
			})
		}
		var cacheClient cache.Cache
		if cfg.Cache.Driver == "" || cfg.Cache.Driver == "memory" {
			cacheClient = cache.NewMemory(cfg.Cache.Prefix)
		} else if cfg.Cache.Driver == "redis" {
			if rc, err := cache.NewRedisFromURL(cfg.Cache.RedisURL); err == nil {
				rc.WithPrefix(cfg.Cache.Prefix)
				cacheClient = rc
			}
		}

		evDispatcher := events.New(cmdLogger)

		var authMgr *auth.Manager
		{
			secret := cfg.Auth.JWTSecret
			if secret == "" {
				secret = "change-me-in-production"
			}
			lifetime := time.Duration(cfg.Session.SessionLifetime) * time.Second
			if lifetime <= 0 {
				lifetime = 24 * time.Hour
			}
			authMgr = auth.New(secret, lifetime, nil)
			authMgr.SetTokenIdentity(cfg.Session.JWTIssuer, cfg.Session.JWTAudience)
		}

		var workDB *database.Engine
		if cfg.Database.DSN != "" {
			if db, err := getDB(); err == nil {
				workDB = db
			}
		}

		engine := turbinelua.New(cfg.Lua.ScriptDir(), cfg.Lua.PreloadDir(), 0,
			turbinelua.WithLogger(cmdLogger),
			turbinelua.WithExecutionTimeout(time.Duration(cfg.Lua.Timeout)*time.Second),
			turbinelua.WithGlobalDeps(turbinelua.GlobalDeps{
				Logger:               cmdLogger,
				ConfigData:           cfg.Map(),
				AI:                   aiGw,
				Cache:                cacheClient,
				Mail:                 mailClient,
				EventDispatcher:      evDispatcher,
				Auth:                 authMgr,
				DB:                   workDB,
				HTTPTimeout:          time.Duration(cfg.Lua.HTTPTimeout) * time.Second,
				HTTPMaxResponseBytes: cfg.Lua.HTTPMaxResponseBytes,
			}),
		)
		if workDB != nil {
			dbOpts := []turbinelua.DBModuleOption{
				turbinelua.WithMaxResults(cfg.Lua.MaxResults),
				turbinelua.WithRawSQLDisabled(cfg.Database.DisableRawSQL),
			}
			engine.RegisterModule("db", turbinelua.NewDBModule(workDB, dbOpts...))
			engine.RegisterModule("Model", turbinelua.NewModelGlobal(workDB, dbOpts...))
			cmdLogger.Info("database connected for queue worker", "driver", cfg.Database.Driver)
		}
		if err := engine.Init(); err != nil {
			return nil, fmt.Errorf("lua engine init: %w", err)
		}
		if workDB != nil {
			if pool := workDB.Pool(); pool != nil {
				engine.SetDBPool(pool)
			}
		}
		jobsDir := cfg.Lua.Path + "/../jobs"
		if _, err := os.Stat(jobsDir); err == nil {
			if err := turbinelua.DiscoverJobs(engine, jobsDir); err != nil {
				cmdLogger.Warn("job discovery", "error", err)
			}
		}
		if err := turbinelua.DiscoverListeners(engine, "events"); err != nil {
			cmdLogger.Warn("event listener discovery", "error", err)
		}
		return engine, nil
	}

	app.Command("queue:migrate").
		Description("Create the job queue table").
		Handle(func(ctx *console.Context) error {
			if cfg.Queue.Driver == "nats" {
				ctx.Success("NATS queue driver does not require migration (stream auto-provisioned)")
				return nil
			}
			db, err := getDB()
			if err != nil {
				return err
			}
			defer db.Close()

			spinner := ctx.Output().Spinner("Creating queue tables...")
			spinner.Start()

			if err := queue.MigrateDB(db); err != nil {
				spinner.Error(fmt.Sprintf("Migration failed: %v", err))
				return err
			}

			spinner.Success("Queue tables created")
			return nil
		})

	app.Command("schedule:migrate").
		Description("Create the scheduled tasks table").
		Handle(func(ctx *console.Context) error {
			db, err := getDB()
			if err != nil {
				return err
			}
			defer db.Close()

			spinner := ctx.Output().Spinner("Creating scheduler tables...")
			spinner.Start()

			if err := scheduler.MigrateDB(db); err != nil {
				spinner.Error(fmt.Sprintf("Migration failed: %v", err))
				return err
			}

			spinner.Success("Scheduler tables created")
			return nil
		})

	app.Command("queue:work").
		Description("Start processing jobs from the queue").
		Option("queue").
		Shortcut("q").
		Default("").
		Description("Only process jobs from a specific queue").
		Option("once").
		Default("false").
		Description("Process a single job and exit").
		Handle(func(ctx *console.Context) error {
			queueFilter := ctx.Option("queue")
			once := ctx.Option("once") == "true"

			var storage queue.Storage
			isNATS := cfg.Queue.Driver == "nats"

			if isNATS {
				qCfg := cfg.Queue.ToQueueConfig()
				s, err := queue.NewStorage(qCfg, nil, cmdLogger)
				if err != nil {
					return fmt.Errorf("queue storage init: %w", err)
				}
				storage = s
				if ns, ok := s.(*queue.NATSStorage); ok {
					defer ns.Close()
				}
			} else {
				db, err := getDB()
				if err != nil {
					return err
				}
				defer db.Close()

				qCfg := cfg.Queue.ToQueueConfig()
				s, err := queue.NewStorage(qCfg, db, cmdLogger)
				if err != nil {
					return fmt.Errorf("queue storage init: %w", err)
				}
				storage = s
			}

			engine, err := getLuaEngine()
			if err != nil {
				return err
			}

			ctx.Output().Title("Queue Worker")
			ctx.Success("Worker started")
			if queueFilter != "" {
				ctx.Info(fmt.Sprintf("Watching queue: %s", queueFilter))
			} else {
				ctx.Info("Watching all queues")
			}

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
			workCtx, cancel := context.WithCancel(context.Background())
			defer cancel()

			processJob := func(job queue.Job) error {
				cmdLogger.Info("processing job", "type", job.Type, "id", job.ID)
				ls := engine.Pool().Get()
				defer engine.Pool().Put(ls)
				return turbinelua.RunJobHandler(ls, job.Type, job.Payload)
			}

			if once {
				onceCtx, onceCancel := context.WithCancel(workCtx)
				storage.Poll(onceCtx, queueFilter, func(job queue.Job) error {
					defer onceCancel()
					return processJob(job)
				})
				ctx.Info("Processed one job, exiting")
				return nil
			}

			go storage.Poll(workCtx, queueFilter, processJob)

			<-sigCh
			cmdLogger.Info("shutting down queue worker")
			cancel()
			return nil
		})

	app.Command("scheduler:run").
		Description("Start the scheduler to run scheduled tasks").
		Handle(func(ctx *console.Context) error {
			db, err := getDB()
			if err != nil {
				return err
			}
			defer db.Close()

			if err := scheduler.MigrateDB(db); err != nil {
				return fmt.Errorf("migrate scheduler tables: %w", err)
			}

			worker := scheduler.NewWorker(db, cmdLogger)

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

			cmdLogger.Info("scheduler running", "interval", "10s")
			worker.Start()
			<-sigCh
			cmdLogger.Info("shutting down scheduler")
			worker.Stop()
			return nil
		})
}
