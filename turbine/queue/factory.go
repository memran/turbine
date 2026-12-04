package queue

import (
	"fmt"
	"log/slog"
)

type Config struct {
	Driver     string
	NATSURL    string
	NATSStream string
}

func NewStorage(cfg Config, db DBExecutor, logger *slog.Logger) (Storage, error) {
	switch cfg.Driver {
	case "database", "":
		return NewDBStorage(db, logger), nil
	case "nats":
		streamName := cfg.NATSStream
		if streamName == "" {
			streamName = "jobs"
		}
		natsURL := cfg.NATSURL
		if natsURL == "" {
			natsURL = "nats://localhost:4222"
		}
		return NewNATSStorage(natsURL, streamName, logger)
	default:
		return nil, fmt.Errorf("unknown queue driver: %s", cfg.Driver)
	}
}
