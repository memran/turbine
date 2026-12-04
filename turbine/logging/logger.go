package logging

import (
	"io"
	"log/slog"
	"os"

	"github.com/memran/go-consolekit/console"
)

func New(cfg interface {
	GetLevel() string
	GetFormat() string
	GetOutput() string
	GetService() string
}) *slog.Logger {
	var level slog.Level
	switch console.NewStr(cfg.GetLevel()).Lower().String() {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	var output io.Writer = os.Stdout
	switch cfg.GetOutput() {
	case "stderr":
		output = os.Stderr
	case "discard":
		output = io.Discard
	}

	handlerOpts := &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey && cfg.GetFormat() != "json" {
				return slog.Attr{}
			}
			return a
		},
	}

	var handler slog.Handler
	switch console.NewStr(cfg.GetFormat()).Lower().String() {
	case "json":
		handler = slog.NewJSONHandler(output, handlerOpts)
	default:
		handler = slog.NewTextHandler(output, handlerOpts)
	}

	logger := slog.New(handler)
	slog.SetDefault(logger)

	return logger
}

type Config struct {
	Lvl string
	Fmt string
	Out string
	Svc string
}

func (c *Config) GetLevel() string   { return c.Lvl }
func (c *Config) GetFormat() string  { return c.Fmt }
func (c *Config) GetOutput() string  { return c.Out }
func (c *Config) GetService() string { return c.Svc }
