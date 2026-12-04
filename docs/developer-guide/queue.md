# Queue

In-memory job queue with retry logic.

## Interface

```go
type Queue interface {
    Push(job Job) error
    Pop(queue string) (Job, error)
    Len(queue string) int
}
```

## Job Structure

```go
type Job struct {
    ID          string
    Queue       string    // queue name, default "default"
    Type        string    // job type for handler lookup
    Payload     []byte    // JSON payload
    Attempts    int
    MaxAttempts int       // default 3
}

type Handler func(ctx context.Context, job Job) error
```

## Memory Queue

```go
q := queue.NewMemory(logger)
q.RegisterHandler("send_email", func(ctx context.Context, job Job) error {
    var payload EmailPayload
    json.Unmarshal(job.Payload, &payload)
    return sendEmail(payload)
})

// Dispatch
queue.PushJSON(q, "emails", "send_email", EmailPayload{
    To: "user@example.com",
    Subject: "Welcome",
})

// Process (blocking)
go q.Process(ctx)
```

## Features

- **Typed handlers**: `RegisterHandler(jobType, handler)` for type-based dispatch
- **Auto-retry**: Jobs retried up to `MaxAttempts` times on failure
- **Concurrent processing**: `Process()` iterates all queues in a loop
- **JSON payload**: `PushJSON[T]` helper for typed payloads
