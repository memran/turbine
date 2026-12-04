package queue

import (
	"context"
	"time"
)

type Storage interface {
	Push(job Job) error
	PushDelayed(job Job, delay time.Duration) error
	Poll(ctx context.Context, queueFilter string, handler func(Job) error)
	Len(queue string) (int, error)
}
