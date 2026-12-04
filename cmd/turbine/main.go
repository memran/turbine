package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/memran/go-consolekit/console"
	"github.com/memran/turbine/turbine"
	"github.com/memran/turbine/turbine/ai"
	"github.com/memran/turbine/turbine/auth"
	"github.com/memran/turbine/turbine/cache"
	turbinecli "github.com/memran/turbine/turbine/cli"
	"github.com/memran/turbine/turbine/database"
	"github.com/memran/turbine/turbine/email"
	"github.com/memran/turbine/turbine/events"
	"github.com/memran/turbine/turbine/http"
	"github.com/memran/turbine/turbine/logging"
	turbinelua "github.com/memran/turbine/turbine/lua"

	_ "github.com/go-sql-driver/mysql" // register mysql driver
	_ "github.com/jackc/pgx/v5/stdlib" // register postgres driver
	_ "modernc.org/sqlite"             // register sqlite driver
)

// buildVersion is set by release builds via -ldflags "-X main.buildVersion=...".
// When installed with `go install module@version`, the module version is used.
var buildVersion = "dev"

func versionString() string {
	if buildVersion != "" && buildVersion != "dev" {
		return buildVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
	}
	return buildVersion
}

var routeSource func() []http.Route

func getRoutes() []http.Route {
	if routeSource != nil {
		return routeSource()
	}
	return nil
}

func main() {
	// Keep version checks fast and side-effect free: the full app setup below
	// wires the database, Lua runtime, and command registry.
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "version":
			fmt.Printf("Turbine Framework\n\nVersion: %s\n", versionString())
			return
		case "--version", "-v":
			fmt.Println(versionString())
			return
		}
	}

	cfg, err := turbine.LoadConfig("turbine.yml")
	if err != nil {
		cfg = turbine.DefaultConfig()
	}
	if v := versionString(); v != "dev" {
		cfg.App.Version = v
	}

	app := console.New("turbine").
		Version(cfg.App.Version).
		Description("Turbine Framework - Go-powered AI-native backend framework with Lua business scripting")

	turbinecli.RegisterServe(app, cfg, func(fn func() []http.Route) {
		routeSource = fn
	})
	turbinecli.RegisterMakeCommands(app)
	turbinecli.RegisterMigrateCommands(app, cfg)
	turbinecli.RegisterRouteList(app, getRoutes)

	cmdLogger := logging.New(&logging.Config{
		Lvl: cfg.Logging.Level,
		Fmt: cfg.Logging.Format,
		Out: cfg.Logging.Output,
		Svc: cfg.Logging.Service,
	})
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
	}

	var cmdDB *database.Engine
	if cfg.Database.DSN != "" {
		cmdDB = database.New(database.Config{
			Driver:     cfg.Database.Driver,
			DSN:        cfg.Database.DSN,
			MaxOpen:    cfg.Database.MaxOpen,
			MaxIdle:    cfg.Database.MaxIdle,
			Lifetime:   cfg.Database.Lifetime,
			LogQueries: cfg.Database.LogQueries,
			PoolSize:   cfg.Database.PoolSize,
		}, cmdLogger)
		if err := cmdDB.Connect(); err != nil {
			cmdLogger.Error("database connect", "error", err)
			cmdDB = nil
		}
	}

	cmdEngine := turbinelua.New(cfg.Lua.ScriptDir(), cfg.Lua.PreloadDir(), 0,
		turbinelua.WithLogger(cmdLogger),
		turbinelua.WithGlobalDeps(turbinelua.GlobalDeps{
			Logger:          cmdLogger,
			ConfigData:      cfg.Map(),
			AI:              aiGw,
			Cache:           cacheClient,
			Mail:            mailClient,
			EventDispatcher: evDispatcher,
			Auth:            authMgr,
			DB:              cmdDB,
		}),
	)
	cmdEngine.RegisterModule("command", turbinelua.NewCommandModule())
	if cmdDB != nil {
		cmdEngine.RegisterModule("db", turbinelua.NewDBModule(cmdDB))
		cmdEngine.RegisterModule("Model", turbinelua.NewModelGlobal(cmdDB))
		cmdLogger.Info("database connected for CLI engine", "driver", cfg.Database.Driver)
	}
	if err := cmdEngine.Init(); err != nil {
		cmdLogger.Warn("command engine init", "error", err)
	}
	if cmdDB != nil {
		if pool := cmdDB.Pool(); pool != nil {
			cmdEngine.SetDBPool(pool)
		}
	}
	cmdDir := cfg.Lua.CommandsDir
	if cmdDir == "" {
		cmdDir = "commands"
	}
	if err := turbinelua.DiscoverCommands(cmdEngine, cmdDir); err != nil {
		cmdLogger.Warn("command discovery", "error", err)
	}
	if err := turbinelua.DiscoverListeners(cmdEngine, "events"); err != nil {
		cmdLogger.Warn("event listener discovery", "error", err)
	}
	turbinecli.RegisterKeyGenCommand(app)
	turbinecli.RegisterCommandCommands(app, cfg, cmdEngine)
	turbinecli.RegisterQueueCommands(app, cfg)

	app.Command("version").
		Description("Show Turbine version").
		Handle(func(ctx *console.Context) error {
			ctx.Title("Turbine Framework")
			ctx.Info("Version: " + cfg.App.Version)
			return nil
		})

	app.Command("init").
		Description("Initialize a new Turbine project").
		Argument("name").
		Required().
		Description("Project name (e.g. blog)").
		Handle(func(ctx *console.Context) error {
			name := ctx.Arg("name")
			return scaffoldProject(ctx, name)
		})

	app.Run()
}

func scaffoldProject(ctx *console.Context, name string) error {
	root := name

	if console.File(root).Exists() {
		ctx.Warning(fmt.Sprintf("Directory '%s' already exists", root))
		return nil
	}

	dirs := []string{
		root,
		filepath.Join(root, "controllers"),
		filepath.Join(root, "models"),
		filepath.Join(root, "middleware"),
		filepath.Join(root, "views"),
		filepath.Join(root, "views", "layouts"),
		filepath.Join(root, "views", "errors"),
		filepath.Join(root, "database", "migrations"),
		filepath.Join(root, "database", "seeders"),
		filepath.Join(root, "jobs"),
		filepath.Join(root, "events"),
		filepath.Join(root, "listeners"),
		filepath.Join(root, "commands"),
		filepath.Join(root, "config"),
		filepath.Join(root, "scripts"),
		filepath.Join(root, "scripts", "preload"),
		filepath.Join(root, "public"),
		filepath.Join(root, "storage"),
		filepath.Join(root, "storage", "app"),
		filepath.Join(root, "storage", "logs"),
		filepath.Join(root, "storage", "cache"),
	}

	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			return fmt.Errorf("failed to create %s: %w", d, err)
		}
	}

	files := []initFile{
		{filepath.Join(root, "controllers", "HomeController.lua"), homeController(name)},
		{filepath.Join(root, "controllers", "bench_direct.lua"), benchDirect()},
		{filepath.Join(root, "controllers", "BenchController.lua"), benchController()},
		{filepath.Join(root, "models", "User.lua"), userModel()},
		{filepath.Join(root, "middleware", "Auth.lua"), authMiddleware()},
		{filepath.Join(root, "views", "layouts", "app.html"), layoutTemplate(name)},
		{filepath.Join(root, "views", "home.html"), homeTemplate()},
		{filepath.Join(root, "views", "errors", "error.html"), errorTemplate()},
		{filepath.Join(root, "config", "app.lua"), appConfig()},
		{filepath.Join(root, "config", "database.lua"), dbConfig()},
		{filepath.Join(root, "scripts", "routes.lua"), routesFile()},
		{filepath.Join(root, "turbine.yml"), turbineYAML(name)},
	}

	for _, f := range files {
		if err := console.File(f.path).Write(f.content); err != nil {
			return fmt.Errorf("failed to write %s: %w", f.path, err)
		}
	}

	ts := time.Now().Format("20060102150405")
	_ = console.File(filepath.Join(root, "database", "migrations", ts+"_create_users_table.lua")).Write(createUsersMigration())

	ctx.Title("Turbine Framework")
	ctx.Success(fmt.Sprintf("Project '%s' created successfully!", name))
	ctx.Output().Table().
		Headers("Directory", "Purpose").
		Row("controllers/", "Lua route handlers (HomeController.lua)").
		Row("models/", "Lua data models (User.lua)").
		Row("middleware/", "Lua HTTP middleware (Auth.lua)").
		Row("views/", "Template files (layouts/, home.html)").
		Row("database/migrations/", "Lua schema migrations").
		Row("database/seeders/", "Lua data seeders").
		Row("jobs/", "Queue job handlers").
		Row("events/", "Event definitions").
		Row("listeners/", "Event listeners").
		Row("commands/", "CLI command scripts").
		Row("config/", "Lua configuration files").
		Row("scripts/", "Route definitions & preload scripts").
		Row("public/", "Static assets (CSS, JS, images)").
		Row("storage/", "File storage (app/, logs/, cache/)").
		Row("turbine.yml", "Framework configuration").
		Render()

	ctx.Info("")
	ctx.Info("Next steps:")
	ctx.Info(fmt.Sprintf("  cd %s", name))
	ctx.Info("  turbine serve")
	return nil
}

type initFile struct {
	path    string
	content string
}

func homeController(name string) string {
	return fmt.Sprintf(`-- HomeController
-- Generated by Turbine CLI

local HomeController = {}

function HomeController.index()
    local appName = Config.App and Config.App.Name or "%s"
    return Response:json({
        name = appName,
        message = "Welcome to Turbine!",
        version = "0.1.0",
    })
end

-- Export actions as globals so the engine can resolve them
_G.index = HomeController.index

return HomeController
`, name)
}

func benchDirect() string {
	return `-- BenchDirect — Lua route benchmark
function handle()
    return Response:json({
        status = "ok",
        engine = "lua"
    })
end
`
}

func benchController() string {
	return `-- BenchController — Lua controller benchmark
local BenchController = {}

function BenchController.index()
    return Response:json({
        status = "ok",
        engine = "lua"
    })
end

_G.index = BenchController.index

return BenchController
`
}

func userModel() string {
	return `-- User Model
-- Table: users

local User = {}

function User.table()
    return "users"
end

function User.fillable()
    return { "name", "email", "password" }
end

function User.hidden()
    return { "password" }
end

function User.rules()
    return {
        name = "required",
        email = "required|email|unique:users",
        password = "required|min:8",
    }
end

return User
`
}

func authMiddleware() string {
	return `-- Auth Middleware
-- Usage: Route.get("/dashboard", "Dashboard.index", "Auth")

local Auth = {}

function Auth.handle()
    local token = Request.headers["authorization"] or Request.headers["Authorization"]
    if not token then
        return Response:status(401):json({ error = "Unauthorized" })
    end
end

return Auth
`
}

func layoutTemplate(name string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>%s</title>
    <style>
        body { font-family: system-ui, sans-serif; max-width: 800px; margin: 0 auto; padding: 2rem; }
        .card { border: 1px solid #e2e8f0; border-radius: 8px; padding: 1.5rem; margin: 1rem 0; }
    </style>
</head>
<body>
    {{ content }}
</body>
</html>
`, name)
}

func homeTemplate() string {
	return `<div class="card">
    <h1>Turbine Framework</h1>
    <p>Your application is running. Start building something great!</p>
</div>
`
}

func errorTemplate() string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Error — {{ name }}</title>
<style>
*{margin:0;padding:0;box-sizing:border-box}
body{font-family:system-ui,sans-serif;background:#1a1a2e;color:#e0e0e0;display:flex;align-items:center;justify-content:center;min-height:100vh}
.card{background:#16213e;border:1px solid #0f3460;border-radius:8px;padding:2rem;max-width:640px;width:100%}
h1{color:#e94560;font-size:1.5rem;margin-bottom:.5rem}
.error-message{color:#ff6b81;font-size:1.1rem;margin-bottom:1.5rem;word-break:break-all}
.file{color:#a0a0b0;font-size:.9rem}
.file code{color:#e0e0e0;background:#0f3460;padding:2px 6px;border-radius:3px}
.source{background:#1a1a2e;border-radius:4px;padding:1rem;margin:1rem 0;font-family:monospace;font-size:.85rem;overflow-x:auto}
.source .error-line{color:#e94560;background:rgba(233,69,96,0.1);padding:2px 0}
.source .normal-line{padding:2px 0;color:#a0a0b0}
.stack-title{color:#7c83ff;font-weight:600;margin-top:1.5rem;margin-bottom:.5rem}
.stack-frame{font-family:monospace;font-size:.8rem;color:#a0a0b0;padding:2px 0;display:flex;gap:1rem}
.stack-file{color:#7c83ff;min-width:200px}
.stack-func{color:#e0e0e0}
</style>
</head>
<body>
<div class="card">
<h1>Lua Runtime Error</h1>
<div class="error-message">{{ message }}</div>
<div class="file"><code>{{ file }}:{{ line }}</code></div>
{{ context }}
{{ stack }}
</div>
</body>
</html>
`
}

func appConfig() string {
	return `-- App Configuration

return {
    name = Config.App and Config.App.Name or "turbine",
    env = Config.App and Config.App.Env or "development",
    debug = Config.App and Config.App.Debug or true,
    url = "http://localhost:" .. (Config.App and Config.App.Port or 8080),
    timezone = "UTC",
}
`
}

func dbConfig() string {
	return `-- Database Configuration

return {
    default = Config.Database and Config.Database.Driver or "sqlite",
    connections = {
        sqlite = {
            driver = "sqlite",
            database = "turbine.db",
        },
    },
}
`
}

func routesFile() string {
	return `-- Route Definitions

Route.get("/", "HomeController.index")
Route.get("/bench/lua", "bench_direct.handle")
Route.get("/bench/lua-controller", "BenchController.index")

-- Resource routes (maps to RESTful controller actions):
-- Route.resource("/users", "UserController")

-- API routes:
-- Route.get("/api/v1/status", "api.v1.StatusController.index")
`
}

func turbineYAML(name string) string {
	return fmt.Sprintf(`app:
  name: %s
  env: development
  port: 8080

database:
  driver: sqlite
  dsn: %s.db
  pool_size: 0
  migrations_dir: database/migrations

lua:
  pool_size: 0

queue:
  driver: memory
  concurrency: 5
  retry: 3

session:
  driver: cookie
`, name, name)
}

func createUsersMigration() string {
	return `-- Lua schema migration, executed by ` + "`turbine migrate`" + `.
return {
    name = "create_users_table",
    up = function(schema)
        schema:create("users", function(t)
            t:id()
            t:string("name")
            t:string("email"):unique()
            t:string("password")
            t:timestamp("email_verified_at"):nullable()
            t:timestamps()
        end)
    end,
    down = function(schema)
        schema:drop("users")
    end,
}
`
}
