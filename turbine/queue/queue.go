package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
)

type Queue interface {
	Push(job Job) error
	Pop(queue string) (Job, error)
	Len(queue string) int
}

type Job struct {
	ID          string
	Queue       string
	Type        string
	Payload     []byte
	Attempts    int
	MaxAttempts int
}

type Handler func(ctx context.Context, job Job) error

type MemoryQueue struct {
	mu       sync.Mutex
	queues   map[string][]Job
	logger   *slog.Logger
	handlers map[string]Handler
}

func NewMemory(logger *slog.Logger) *MemoryQueue {
	return &MemoryQueue{
		queues:   make(map[string][]Job),
		logger:   logger,
		handlers: make(map[string]Handler),
	}
}

func (q *MemoryQueue) RegisterHandler(jobType string, handler Handler) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.handlers[jobType] = handler
}

func (q *MemoryQueue) Push(job Job) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if job.Queue == "" {
		job.Queue = "default"
	}
	if job.MaxAttempts == 0 {
		job.MaxAttempts = 3
	}

	q.queues[job.Queue] = append(q.queues[job.Queue], job)
	return nil
}

func (q *MemoryQueue) Pop(queue string) (Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	items, ok := q.queues[queue]
	if !ok || len(items) == 0 {
		return Job{}, fmt.Errorf("queue %s is empty", queue)
	}

	job := items[0]
	q.queues[queue] = items[1:]
	return job, nil
}

func (q *MemoryQueue) Len(queue string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.queues[queue])
}

func (q *MemoryQueue) Process(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			q.mu.Lock()
			for queueName := range q.queues {
				if len(q.queues[queueName]) == 0 {
					continue
				}
				job := q.queues[queueName][0]
				q.queues[queueName] = q.queues[queueName][1:]
				q.mu.Unlock()

				q.processJob(ctx, job)
				q.mu.Lock()
			}
			q.mu.Unlock()
		}
	}
}

func (q *MemoryQueue) processJob(ctx context.Context, job Job) {
	q.mu.Lock()
	handler, ok := q.handlers[job.Type]
	q.mu.Unlock()

	if !ok {
		q.logger.Error("no handler for job type", "type", job.Type)
		return
	}

	for attempt := 0; attempt < job.MaxAttempts; attempt++ {
		if err := handler(ctx, job); err != nil {
			q.logger.Error("job failed",
				"type", job.Type,
				"id", job.ID,
				"attempt", attempt+1,
				"error", err,
			)
			continue
		}
		q.logger.Info("job completed",
			"type", job.Type,
			"id", job.ID,
			"attempt", attempt+1,
		)
		return
	}

	q.logger.Error("job exceeded max attempts",
		"type", job.Type,
		"id", job.ID,
		"max_attempts", job.MaxAttempts,
	)
}

func PushJSON[T any](q Queue, queueName, jobType string, payload T) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	return q.Push(Job{
		Queue:   queueName,
		Type:    jobType,
		Payload: data,
	})
}
