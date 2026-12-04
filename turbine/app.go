package turbine

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/memran/go-consolekit/console"
	"github.com/memran/turbine/turbine/ai"
	"github.com/memran/turbine/turbine/auth"
	"github.com/memran/turbine/turbine/cache"
	"github.com/memran/turbine/turbine/database"
	"github.com/memran/turbine/turbine/email"
	"github.com/memran/turbine/turbine/events"
	turbinehttp "github.com/memran/turbine/turbine/http"
	"github.com/memran/turbine/turbine/logging"
	"github.com/memran/turbine/turbine/lua"
	"github.com/memran/turbine/turbine/metrics"
	"github.com/memran/turbine/turbine/migration"
	"github.com/memran/turbine/turbine/pkgbridge"
	"github.com/memran/turbine/turbine/queue"
	"github.com/memran/turbine/turbine/scheduler"
	"github.com/memran/turbine/turbine/template"
)

type App struct {
	config    *Config
	logger    *slog.Logger
	server    *turbinehttp.Server
	db        *database.Engine
	lua       *lua.Engine
	cache     cache.Cache
	queue     queue.Queue
	ai        *ai.Gateway
	mail      *email.Client
	auth      *auth.Manager
	events    *events.Dispatcher
	scheduler *scheduler.Scheduler
	template  template.Renderer
	pkgBridge *pkgbridge.Manager
	migration *migration.Service
	metrics   *metrics.Registry
	ctx       context.Context
	cancel    context.CancelFunc
	reloadMu  sync.Mutex

	queueStorage queue.Storage
}

func New(cfg *Config) *App {
	logger := logging.New(cfg.Logging)

	return &App{
		config: cfg,
		logger: logger,
	}
}

func (a *App) Config() *Config { return a.config }

func (a *App) Logger() *slog.Logger { return a.logger }

func (a *App) Server() *turbinehttp.Server { return a.server }

func (a *App) Router() *turbinehttp.Router {
	if a.server == nil {
		return nil
	}
	return a.server.Router()
}

func (a *App) DB() *database.Engine { return a.db }

func (a *App) Lua() *lua.Engine { return a.lua }

func (a *App) Cache() cache.Cache { return a.cache }

func (a *App) AI() *ai.Gateway { return a.ai }

func (a *App) Email() *email.Client { return a.mail }

func (a *App) Queue() queue.Queue { return a.queue }

func (a *App) Auth() *auth.Manager { return a.auth }

func (a *App) Events() *events.Dispatcher { return a.events }

func (a *App) Scheduler() *scheduler.Scheduler { return a.scheduler }

func (a *App) PkgBridge() *pkgbridge.Manager { return a.pkgBridge }

func (a *App) Migration() *migration.Service { return a.migration }

func (a *App) Metrics() *metrics.Registry { return a.metrics }

func (a *App) WithDatabase(db *database.Engine) *App {
	a.db = db
	return a
}

func (a *App) WithLua(l *lua.Engine) *App {
	a.lua = l
	return a
}

func (a *App) WithCache(c cache.Cache) *App {
	a.cache = c
	return a
}

func (a *App) WithQueue(q queue.Queue) *App {
	a.queue = q
	return a
}

func (a *App) WithAuth(am *auth.Manager) *App {
	a.auth = am
	return a
}

func (a *App) WithEvents(d *events.Dispatcher) *App {
	a.events = d
	return a
}

func (a *App) WithScheduler(s *scheduler.Scheduler) *App {
	a.scheduler = s
	return a
}

func (a *App) WithTemplate(t template.Renderer) *App {
	a.template = t
	return a
}

func (a *App) WithPkgBridge(m *pkgbridge.Manager) *App {
	a.pkgBridge = m
	return a
}

func (a *App) Get(pattern string, handler turbinehttp.Handler) {
	a.ensureServer().Router().Get(pattern, handler)
}

func (a *App) Post(pattern string, handler turbinehttp.Handler) {
	a.ensureServer().Router().Post(pattern, handler)
}

func (a *App) Put(pattern string, handler turbinehttp.Handler) {
	a.ensureServer().Router().Put(pattern, handler)
}

func (a *App) Patch(pattern string, handler turbinehttp.Handler) {
	a.ensureServer().Router().Patch(pattern, handler)
}

func (a *App) Delete(pattern string, handler turbinehttp.Handler) {
	a.ensureServer().Router().Delete(pattern, handler)
}

func (a *App) Any(pattern string, handler turbinehttp.Handler) {
	a.ensureServer().Router().Any(pattern, handler)
}

func (a *App) Static(prefix, root string) {
	a.ensureServer().Static(prefix, root)
}

func (a *App) ensureServer() *turbinehttp.Server {
	if a.server == nil {
		addr := a.config.HTTP.Addr
		if addr == "" {
			addr = fmt.Sprintf(":%d", a.config.App.Port)
		}
		a.server = turbinehttp.NewServer(addr, a.logger)
		a.server.SetEnv(a.config.App.Env)
		a.server.SetBodyLimit(a.config.HTTP.BodyLimit)
		a.server.SetMaxHeaderBytes(a.config.HTTP.MaxHeaderBytes)
		a.server.SetTrustProxy(a.config.HTTP.TrustProxy)
		a.server.SetTimeouts(
			time.Duration(a.config.HTTP.ReadTimeout)*time.Second,
			time.Duration(a.config.HTTP.WriteTimeout)*time.Second,
			0,
		)
	}
	return a.server
}

type ServeOptions struct {
	Addr        string
	Profile     bool
	BenchMode   bool
	LogRequests bool
}

func (a *App) Init() error {
	cfg := a.config

	if a.pkgBridge == nil {
		a.pkgBridge = pkgbridge.New(a.logger)
	}

	if cfg.Database.DSN != "" {
		a.db = database.New(database.Config{
			Driver:       cfg.Database.Driver,
			DSN:          cfg.Database.DSN,
			MaxOpen:      cfg.Database.MaxOpen,
			MaxIdle:      cfg.Database.MaxIdle,
			Lifetime:     cfg.Database.Lifetime,
			LogQueries:   cfg.Database.LogQueries,
			PoolSize:     cfg.Database.PoolSize,
			QueryTimeout: cfg.Database.QueryTimeout,
		}, a.logger)
	}

	if a.events == nil {
		a.events = events.New(a.logger)
	}

	if a.db != nil {
		wd, _ := os.Getwd()
		migDir := cfg.Database.MigrationsDir
		if migDir == "" {
			migDir = filepath.Join(wd, "database", "migrations")
		}
		var migErr error
		a.migration, migErr = migration.NewService(a.db, migDir, a.events, a.logger)
		if migErr != nil {
			return fmt.Errorf("failed to init migration service: %w", migErr)
		}
	}

	{
		var sessionRepo auth.SessionRepository
		switch cfg.Session.Driver {
		case "memory", "":
			sessionRepo = auth.NewMemorySessionStore()
		case "cookie":
			sessionRepo = nil
		}
		secret := cfg.Session.JWTSecret
		if secret == "" {
			secret = cfg.Auth.JWTSecret
		}
		if secret == "" {
			secret = "change-me-in-production"
		}
		lifetime := time.Duration(cfg.Session.SessionLifetime) * time.Second
		if lifetime <= 0 {
			lifetime = 24 * time.Hour
		}
		a.auth = auth.New(secret, lifetime, sessionRepo)
		a.auth.SetTokenIdentity(cfg.Session.JWTIssuer, cfg.Session.JWTAudience)
		if a.config.App.Env == "production" && secret == "change-me-in-production" {
			a.logger.Warn("JWT secret is the built-in default; set JWT_SECRET before running in production")
		}
	}

	{
		if cfg.Lua.ScriptDir() == "" {
			cfg.Lua.Path = "scripts"
		}

		luaOpts := []lua.Option{
			lua.WithLogger(a.logger),
			lua.WithExecutionTimeout(time.Duration(cfg.Lua.Timeout) * time.Second),
			lua.WithGlobalDeps(lua.GlobalDeps{
				Logger:               a.logger,
				ConfigData:           cfg.Map(),
				ViewDir:              "views",
				SessionHandler:       lua.NewSessionHandler(cfg.Session.Driver, a.auth, cfg.Session.Secure, lua.ParseSameSite(cfg.Session.SameSite)),
				Auth:                 a.auth,
				DB:                   a.db,
				HTTPTimeout:          time.Duration(cfg.Lua.HTTPTimeout) * time.Second,
				HTTPMaxResponseBytes: cfg.Lua.HTTPMaxResponseBytes,
			}),
		}

		a.lua = lua.New(cfg.Lua.ScriptDir(), cfg.Lua.PreloadDir(), cfg.Lua.PoolSize, luaOpts...)

		if a.pkgBridge != nil {
			a.pkgBridge.ApplyToEngine(a.lua)
		}
	}

	if cfg.Cache.Driver == "memory" || cfg.Cache.Driver == "" {
		a.cache = cache.NewMemory(cfg.Cache.Prefix)
	} else if cfg.Cache.Driver == "redis" {
		rc, err := cache.NewRedisFromURL(cfg.Cache.RedisURL)
		if err != nil {
			return fmt.Errorf("cache: failed to connect to %s: %w", cfg.Cache.Driver, err)
		}
		rc.WithPrefix(cfg.Cache.Prefix)
		a.cache = rc
	}

	{
		switch cfg.View.Engine {
		case "go":
			a.template = template.New("views")
		default:
			a.template = template.NewPongo2("views")
		}
	}

	addr := cfg.HTTP.Addr
	if addr == "" {
		addr = fmt.Sprintf(":%d", cfg.App.Port)
	}

	a.server = turbinehttp.NewServer(addr, a.logger)
	a.server.SetEnv(cfg.App.Env)
	a.server.SetBodyLimit(cfg.HTTP.BodyLimit)
	a.server.SetMaxHeaderBytes(cfg.HTTP.MaxHeaderBytes)
	a.server.SetTrustProxy(cfg.HTTP.TrustProxy)
	a.server.SetTimeouts(
		time.Duration(cfg.HTTP.ReadTimeout)*time.Second,
		time.Duration(cfg.HTTP.WriteTimeout)*time.Second,
		0,
	)

	return nil
}

func (a *App) Start(serveOpts *ServeOptions) error {
	if a.config == nil {
		a.config = DefaultConfig()
	}

	if err := a.Init(); err != nil {
		return err
	}

	a.ctx, a.cancel = context.WithCancel(context.Background())
	defer a.cancel()

	if serveOpts == nil {
		serveOpts = &ServeOptions{LogRequests: true}
	}
	addr := serveOpts.Addr
	if addr == "" {
		addr = a.config.HTTP.Addr
	}
	if addr == "" {
		addr = fmt.Sprintf(":%d", a.config.App.Port)
	}
	a.server.SetAddr(addr)

	if a.db != nil {
		if err := a.db.Connect(); err != nil {
			a.logger.Warn("database connection failed, continuing without database", "error", err)
			a.db = nil
		} else {
			defer a.db.Close()
			a.logger.Info("database connected", "driver", a.config.Database.Driver)
		}
	}

	if a.config.AI.Provider != "" {
		a.ai = ai.New(a.config.AI.Provider, a.config.AI.APIKey, a.config.AI.BaseURL, a.config.AI.Model)
	}

	if a.config.Email.Host != "" {
		a.mail = email.New(email.Config{
			Host:     a.config.Email.Host,
			Port:     a.config.Email.Port,
			Username: a.config.Email.Username,
			Password: a.config.Email.Password,
			From:     a.config.Email.From,
		})
	}

	if a.lua != nil {
		routeModule := lua.NewRouteModule(
			lua.MakeRouteRegistrar(a.server, a.config.Lua.ScriptDir(), a.lua.Cache()),
			a.config.Lua.ScriptDir(),
		)
		a.lua.RegisterModule("route", routeModule)

		if a.db != nil {
			dbOpts := []lua.DBModuleOption{
				lua.WithMaxResults(a.config.Lua.MaxResults),
				lua.WithRawSQLDisabled(a.config.Database.DisableRawSQL),
			}
			a.lua.RegisterModule("db", lua.NewDBModule(a.db, dbOpts...))
			a.lua.RegisterModule("Model", lua.NewModelGlobal(a.db, dbOpts...))
			a.logger.Debug("lua db module registered")
		}

		var qp lua.QueueProvider
		if a.config.Queue.Driver == "nats" {
			qCfg := a.config.Queue.ToQueueConfig()
			s, err := queue.NewStorage(qCfg, nil, a.logger)
			if err == nil {
				a.queueStorage = s
				qp = lua.NewStorageQueueProvider(s)
			}
		} else if a.db != nil {
			a.queueStorage = queue.NewDBStorage(a.db, a.logger)
			qp = lua.NewStorageQueueProvider(a.queueStorage)
		}

		a.lua.SetGlobalDeps(lua.GlobalDeps{
			RouteRegistrar:       lua.MakeRouteRegistrar(a.server, a.config.Lua.ScriptDir(), a.lua.Cache()),
			Logger:               a.logger,
			ConfigData:           a.config.Map(),
			ViewDir:              viewDirFor(a.config),
			Renderer:             a.template,
			SessionHandler:       lua.NewSessionHandler(a.config.Session.Driver, a.auth, a.config.Session.Secure, lua.ParseSameSite(a.config.Session.SameSite)),
			EventDispatcher:      a.events,
			AI:                   a.ai,
			Cache:                a.cache,
			Mail:                 a.mail,
			QueueProvider:        qp,
			Auth:                 a.auth,
			DB:                   a.db,
			HTTPTimeout:          time.Duration(a.config.Lua.HTTPTimeout) * time.Second,
			HTTPMaxResponseBytes: a.config.Lua.HTTPMaxResponseBytes,
		})

		if err := a.lua.Init(); err != nil {
			a.logger.Error("lua engine init failed", "error", err)
			return err
		}
		defer a.lua.Close()

		if err := lua.DiscoverListeners(a.lua, "events"); err != nil {
			a.logger.Warn("event listener discovery", "error", err)
		}

		jobsDir := filepath.Join(a.config.Lua.ScriptDir(), "..", "jobs")
		if err := lua.DiscoverJobs(a.lua, jobsDir); err != nil {
			a.logger.Warn("job discovery", "error", err)
		}

		if a.db != nil && a.db.Pool() != nil {
			a.lua.SetDBPool(a.db.Pool())
			a.logger.Debug("lua db connection pool attached", "size", a.db.Pool().Size())
		}

		a.logger.Info("lua engine initialized", "path", a.config.Lua.Path)
	}

	a.server.Use(turbinehttp.Recovery(a.logger))
	if a.config.HTTP.BodyLimit > 0 {
		a.server.Use(turbinehttp.RequestSize(a.config.HTTP.BodyLimit))
	}
	logRequests := a.config.App.Env == "development"
	if serveOpts != nil {
		logRequests = serveOpts.LogRequests
	}
	a.server.Use(turbinehttp.Logger(a.logger, logRequests))
	a.server.Use(turbinehttp.CORS(a.config.CORS))
	a.server.Use(turbinehttp.SecureHeaders(a.config.App.Env == "production"))

	if a.config.Metrics.Enabled {
		a.initMetrics()
	}

	if serveOpts != nil && serveOpts.BenchMode {
		a.config.App.Env = "bench"
		if a.logger != nil {
			a.logger.Info("bench mode enabled — debug logs, hot reload, template reload disabled")
		}
	}

	if serveOpts != nil && serveOpts.Profile {
		a.server.MountDebugPprof()
		if a.logger != nil {
			a.logger.Info("pprof endpoints mounted at /debug/pprof/*")
			if a.config.App.Env == "production" {
				a.logger.Warn("pprof endpoints are exposed without authentication in production")
			}
		}
	}

	if serveOpts != nil && serveOpts.BenchMode {
		if a.template != nil {
			a.template.SetDevMode(false)
		}
	}

	a.server.RawGet("/bench/go", `{"status":"ok","engine":"go"}`)

	if info, err := os.Stat("public"); err == nil && info.IsDir() {
		a.server.Static("/", "public")
	}

	if a.template != nil {
		a.server.SetTemplateEngine(a.template)
		if err := a.template.Load("*.html"); err != nil {
			a.logger.Warn("template preload failed", "error", err)
		}
	}

	if a.lua != nil {
		a.server.SetLuaEngine(a.lua)

		a.server.BeginLuaRouteUpdate()
		routeErr := a.loadLuaRoutes(a.lua)
		// Keep whatever was registered before a routes.lua error, matching the
		// old startup behavior; reloads abort instead so the old table survives.
		a.server.CommitLuaRouteUpdate()
		if routeErr != nil {
			a.logger.Error("failed to load route definitions", "error", routeErr)
		}

		if err := a.lua.PreloadScriptCache(); err != nil {
			a.logger.Warn("script cache preload failed", "error", err)
		}

		if a.config.App.Env == "development" {
			watcher := lua.NewWatcher(a.logger)
			go watcher.Watch(a.config.Lua.ScriptDir(), ".lua", func(path string) {
				a.logger.Info("lua script changed, reloading", "path", path)
				lua.ClearProtoCache(path)

				a.reloadMu.Lock()
				defer a.reloadMu.Unlock()

				oldEng := a.lua
				newEng, err := oldEng.Fork()
				if err != nil {
					a.logger.Warn("hot reload build failed", "error", err)
					return
				}

				// Rebuild the Lua route table from the new engine, but keep the
				// old table serving until the new one is fully loaded.
				a.server.BeginLuaRouteUpdate()
				if err := a.loadLuaRoutes(newEng); err != nil {
					a.server.AbortLuaRouteUpdate()
					newEng.Close()
					a.logger.Warn("hot reload route load failed", "error", err)
					return
				}
				if err := newEng.PreloadScriptCache(); err != nil {
					a.server.AbortLuaRouteUpdate()
					newEng.Close()
					a.logger.Warn("hot reload script cache failed", "error", err)
					return
				}
				// Swap first: the new engine retains the old route targets in
				// its cloned cache, so the old table stays serviceable until the
				// new table is committed.
				a.server.SwapLuaEngine(newEng)
				a.server.CommitLuaRouteUpdate()

				go func(eng *lua.Engine) {
					time.Sleep(5 * time.Second)
					eng.Close()
				}(oldEng)

				a.lua = newEng
			})
		}
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		a.logger.Info("server starting",
			"addr", addr,
			"env", a.config.App.Env,
		)
		if err := a.server.ListenAndServe(); err != nil {
			a.logger.Error("server error", "error", err)
		}
	}()

	<-sigChan
	a.logger.Info("shutting down...")

	shutdownTimeout := time.Duration(a.config.HTTP.ShutdownTimeout) * time.Second
	if shutdownTimeout <= 0 {
		shutdownTimeout = 10 * time.Second
	}
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer shutdownCancel()

	if err := a.server.Shutdown(shutdownCtx); err != nil {
		a.logger.Error("server shutdown error", "error", err)
	}

	if ns, ok := a.queueStorage.(interface{ Close() }); ok {
		ns.Close()
	}

	a.logger.Info("server stopped")
	return nil
}

// loadLuaRoutes registers the auto-discovered routes/<name>.lua routes and
// executes routes.lua against eng. It is used both at startup and when a hot
// reload builds a replacement engine.
func (a *App) loadLuaRoutes(eng *lua.Engine) error {
	autoRouteDir := filepath.Join(eng.ScriptDir(), "routes")
	if entries, err := os.ReadDir(autoRouteDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || console.File(entry.Name()).Extension() != ".lua" {
				continue
			}
			name := console.File(entry.Name()).NameWithoutExtension()
			scriptPath := filepath.Join(autoRouteDir, entry.Name())
			a.server.LuaGet("/"+name, scriptPath)
			a.server.LuaPost("/"+name, scriptPath)
			eng.Cache().Collect(name + ".handle")
			a.logger.Debug("auto-registered lua route", "name", name, "path", scriptPath)
		}
	}

	routeFile := filepath.Join(eng.ScriptDir(), "routes.lua")
	if console.File(routeFile).Exists() {
		a.logger.Info("loading route definitions", "file", routeFile)
		if err := eng.DoFile(routeFile); err != nil {
			return fmt.Errorf("load %s: %w", routeFile, err)
		}
	}
	return nil
}

func (a *App) initMetrics() {
	a.metrics = metrics.NewRegistry()
	a.metrics.SetStartupInfo("build_info",
		"version="+a.config.App.Version+",env="+a.config.App.Env)

	mw := metrics.NewMiddleware(a.metrics)
	a.server.Use(mw.Handler)

	metricsPath := a.config.Metrics.Path
	metricsHandler := metrics.Handler(a.metrics, a.collectAppMetrics)
	if a.config.Metrics.Token != "" {
		metricsHandler = metrics.RequireToken(a.config.Metrics.Token, metricsHandler)
	} else if a.config.App.Env == "production" && !a.config.Metrics.AllowUnauthenticated {
		// Fail closed: an exposed production metrics endpoint reveals route
		// names, traffic volume and runtime internals. Operators must either
		// set a token or explicitly opt into unauthenticated access.
		a.logger.Error("metrics endpoint not mounted: production requires metrics.token or metrics.allow_unauthenticated")
		return
	} else if a.config.App.Env == "production" {
		a.logger.Warn("metrics endpoint is unauthenticated by explicit configuration")
	}
	a.server.Get(metricsPath, metricsHandler)

	a.logger.Info("metrics endpoint mounted",
		"path", metricsPath,
		"authenticated", a.config.Metrics.Token != "")
}

func (a *App) collectAppMetrics() map[string]any {
	m := make(map[string]any)

	if a.db != nil {
		dbStats := a.db.DB().Stats()
		dbMetrics := map[string]any{
			"max_open":             float64(dbStats.MaxOpenConnections),
			"open":                 float64(dbStats.OpenConnections),
			"in_use":               float64(dbStats.InUse),
			"idle":                 float64(dbStats.Idle),
			"wait_count":           float64(dbStats.WaitCount),
			"wait_duration_sec":    dbStats.WaitDuration.Seconds(),
			"max_idle_closed":      float64(dbStats.MaxIdleClosed),
			"max_idle_time_closed": float64(dbStats.MaxIdleTimeClosed),
			"max_lifetime_closed":  float64(dbStats.MaxLifetimeClosed),
		}
		m["db"] = dbMetrics
	}

	if a.lua != nil {
		pool := a.lua.Pool()
		luaMetrics := map[string]any{
			"pool_size": float64(pool.Size()),
			"pool_idle": float64(pool.IdleCount()),
		}
		m["lua"] = luaMetrics
	}

	if a.cache != nil {
		if ms, ok := a.cache.(interface{ Stats() map[string]int64 }); ok {
			stats := ms.Stats()
			cacheMetrics := make(map[string]any)
			for k, v := range stats {
				cacheMetrics[k] = float64(v)
			}
			hits := float64(stats["hits"])
			misses := float64(stats["misses"])
			if hits+misses > 0 {
				cacheMetrics["hit_ratio"] = hits / (hits + misses)
			}
			m["cache"] = cacheMetrics
		}
	}

	httpMetrics := map[string]any{
		"requests_total": float64(a.metrics.CounterByName("http_requests_total").Total()),
	}
	m["http"] = httpMetrics

	if a.server != nil {
		if router := a.Router(); router != nil {
			routes := router.Routes()
			routeList := make([]map[string]any, len(routes))
			for i, r := range routes {
				routeList[i] = map[string]any{
					"method":  r.Method,
					"pattern": r.Pattern,
					"handler": r.Handler,
					"type":    r.Type,
				}
			}
			m["routes"] = routeList
		}
	}

	return m
}

func viewDirFor(cfg *Config) string {
	return "views"
}
