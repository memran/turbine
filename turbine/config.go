package turbine

import (
	"encoding/json"

	"github.com/memran/turbine/turbine/queue"
)

type Config struct {
	App      AppConfig      `yaml:"app"`
	Lua      LuaConfig      `yaml:"lua"`
	Database DatabaseConfig `yaml:"database"`
	AI       AIConfig       `yaml:"ai"`
	Email    EmailConfig    `yaml:"email"`
	Queue    QueueConfig    `yaml:"queue"`
	Session  SessionConfig  `yaml:"session"`
	View     ViewConfig     `yaml:"view"`
	Metrics  MetricsConfig  `yaml:"metrics"`
	Packages []string       `yaml:"packages"`

	HTTP    HTTPConfig    `yaml:"-"`
	Auth    AuthConfig    `yaml:"-"`
	Cache   CacheConfig   `yaml:"-"`
	Logging LoggingConfig `yaml:"-"`
	CORS    CORSConfig    `yaml:"-"`
}

type AppConfig struct {
	Name    string `yaml:"name"`
	Env     string `yaml:"env"`
	Port    int    `yaml:"port"`
	Version string `yaml:"-"`
	Debug   bool   `yaml:"-"`
}

type HTTPConfig struct {
	Addr            string `yaml:"-"`
	ReadTimeout     int    `yaml:"read_timeout"`
	WriteTimeout    int    `yaml:"write_timeout"`
	ShutdownTimeout int    `yaml:"shutdown_timeout"`
	MaxHeaderBytes  int    `yaml:"max_header_bytes"`
	BodyLimit       int64  `yaml:"body_limit"`
	TrustProxy      bool   `yaml:"trust_proxy"`
}

type DatabaseConfig struct {
	Driver        string `yaml:"driver"`
	DSN           string `yaml:"dsn" json:"-"`
	MigrationsDir string `yaml:"migrations_dir"`
	PoolSize      int    `yaml:"pool_size"`
	MaxOpen       int    `yaml:"max_open"`
	MaxIdle       int    `yaml:"max_idle"`
	Lifetime      int    `yaml:"lifetime"`
	LogQueries    bool   `yaml:"log_queries"`
	QueryTimeout  int    `yaml:"query_timeout"`
	DisableRawSQL bool   `yaml:"disable_raw_sql"`
}

type LuaConfig struct {
	Path                 string `yaml:"path"`
	PoolSize             int    `yaml:"pool_size"`
	CommandsDir          string `yaml:"commands_dir"`
	Timeout              int    `yaml:"timeout"`
	MaxResults           int    `yaml:"max_results"`
	HTTPTimeout          int    `yaml:"http_timeout"`
	HTTPMaxResponseBytes int64  `yaml:"http_max_response_bytes"`
}

func (l *LuaConfig) ScriptDir() string {
	return l.Path
}

func (l *LuaConfig) PreloadDir() string {
	if l.Path == "" {
		return ""
	}
	return l.Path + "/preload"
}

type AuthConfig struct {
	JWTSecret       string `yaml:"jwt_secret" json:"-"`
	JWTIssuer       string `yaml:"jwt_issuer"`
	JWTAudience     string `yaml:"jwt_audience"`
	JWTExpiration   int    `yaml:"-"`
	SessionDriver   string `yaml:"-"`
	SessionLifetime int    `yaml:"-"`
}

type CacheConfig struct {
	Driver     string `yaml:"-"`
	Prefix     string `yaml:"-"`
	DefaultTTL int    `yaml:"-"`
	RedisURL   string `yaml:"-" json:"-"`
}

type LoggingConfig struct {
	Level   string `yaml:"-"`
	Format  string `yaml:"-"`
	Output  string `yaml:"-"`
	Service string `yaml:"-"`
}

func (l LoggingConfig) GetLevel() string   { return l.Level }
func (l LoggingConfig) GetFormat() string  { return l.Format }
func (l LoggingConfig) GetOutput() string  { return l.Output }
func (l LoggingConfig) GetService() string { return l.Service }

type CORSConfig struct {
	Origins     []string `yaml:"origins"`
	Methods     []string `yaml:"methods"`
	Headers     []string `yaml:"headers"`
	Credentials bool     `yaml:"credentials"`
	MaxAgeSec   int      `yaml:"max_age"`
}

func (c CORSConfig) AllowedOrigins() []string { return c.Origins }
func (c CORSConfig) AllowedMethods() []string { return c.Methods }
func (c CORSConfig) AllowedHeaders() []string { return c.Headers }
func (c CORSConfig) AllowCredentials() bool   { return c.Credentials }
func (c CORSConfig) MaxAge() int              { return c.MaxAgeSec }

type EmailConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	Username string `yaml:"username"`
	Password string `yaml:"password" json:"-"`
	From     string `yaml:"from"`
}

type AIConfig struct {
	Provider string `yaml:"provider"`
	APIKey   string `yaml:"api_key" json:"-"`
	BaseURL  string `yaml:"base_url"`
	Model    string `yaml:"model"`
}

type QueueConfig struct {
	Driver      string `yaml:"driver"`
	Concurrency int    `yaml:"concurrency"`
	Retry       int    `yaml:"retry"`
	NATSURL     string `yaml:"nats_url" json:"-"`
	NATSStream  string `yaml:"nats_stream"`
}

func (q QueueConfig) ToQueueConfig() queue.Config {
	return queue.Config{
		Driver:     q.Driver,
		NATSURL:    q.NATSURL,
		NATSStream: q.NATSStream,
	}
}

type SessionConfig struct {
	Driver          string `yaml:"driver"`
	Secure          bool   `yaml:"secure"`
	SameSite        string `yaml:"same_site"`
	JWTSecret       string `yaml:"jwt_secret" json:"-"`
	JWTIssuer       string `yaml:"jwt_issuer"`
	JWTAudience     string `yaml:"jwt_audience"`
	JWTExpiration   int    `yaml:"-"`
	SessionLifetime int    `yaml:"-"`
}

type ViewConfig struct {
	Engine string `yaml:"engine"`
}

type MetricsConfig struct {
	Enabled              bool   `yaml:"enabled"`
	Path                 string `yaml:"path"`
	Token                string `yaml:"token" json:"-"`
	AllowUnauthenticated bool   `yaml:"allow_unauthenticated"`
}

func (c *Config) Map() map[string]any {
	data, _ := json.Marshal(c)
	var result map[string]any
	json.Unmarshal(data, &result)
	return result
}

func DefaultConfig() *Config {
	return &Config{
		App: AppConfig{
			Name:    "turbine",
			Version: "0.1.0",
			Env:     "development",
			Port:    8080,
			Debug:   true,
		},
		HTTP: HTTPConfig{
			Addr:            ":8080",
			ReadTimeout:     30,
			WriteTimeout:    30,
			ShutdownTimeout: 10,
			MaxHeaderBytes:  1 << 20,
			BodyLimit:       10 << 20,
		},
		Database: DatabaseConfig{
			Driver:       "sqlite",
			DSN:          "turbine.db",
			PoolSize:     0,
			MaxOpen:      25,
			MaxIdle:      5,
			Lifetime:     300,
			LogQueries:   false,
			QueryTimeout: 30,
		},
		Lua: LuaConfig{
			Path:                 "scripts",
			PoolSize:             0,
			CommandsDir:          "commands",
			Timeout:              30,
			MaxResults:           1000,
			HTTPTimeout:          30,
			HTTPMaxResponseBytes: 10 << 20,
		},
		Auth: AuthConfig{
			JWTSecret:       "",
			JWTExpiration:   86400,
			SessionDriver:   "memory",
			SessionLifetime: 86400,
		},
		Cache: CacheConfig{
			Driver:     "memory",
			Prefix:     "turbine:",
			DefaultTTL: 3600,
		},
		Logging: LoggingConfig{
			Level:   "info",
			Format:  "text",
			Output:  "stdout",
			Service: "turbine",
		},
		CORS: CORSConfig{
			Origins:     []string{"*"},
			Methods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			Headers:     []string{"Content-Type", "Authorization"},
			Credentials: false,
			MaxAgeSec:   86400,
		},
		AI: AIConfig{
			Provider: "",
			APIKey:   "",
			BaseURL:  "",
			Model:    "gpt-4",
		},
		Email: EmailConfig{
			Host:     "",
			Port:     587,
			Username: "",
			Password: "",
			From:     "",
		},
		Queue: QueueConfig{
			Driver:      "database",
			Concurrency: 5,
			Retry:       3,
		},
		Session: SessionConfig{
			Driver:          "cookie",
			SameSite:        "lax",
			JWTSecret:       "",
			JWTExpiration:   86400,
			SessionLifetime: 86400,
		},
		View: ViewConfig{
			Engine: "html",
		},
		Metrics: MetricsConfig{
			Enabled: false,
			Path:    "/_metrics",
		},
		Packages: []string{},
	}
}
