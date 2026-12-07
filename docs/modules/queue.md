# Queue

The queue module moves work out of the request path. Lua job files describe how to handle a job; `turbine queue work` runs the worker.

## Lua API

| Method | Returns | Description |
|---|---|---|
| `Queue.push(jobType, payload)` | boolean | Enqueue a registered job type. |
| `Queue.later(delaySeconds, jobType, payload)` | — | Enqueue a job; the delay is accepted but currently not deferred. |

The job type is the registered name, usually the job file name without `.lua`. The queue name comes from the job's `queue()` method.

```lua
Queue.push("send_email", {
    to = "user@example.com",
    subject = "Welcome",
})
```

If no handler is registered for the job type, `Queue.push` raises an error. Start the app or worker after the job files exist so discovery can register them.

When a database is configured, the Lua queue uses database-backed storage. Create the queue table once before the first push:

```sh
turbine queue migrate
```

## Job files

```lua
-- jobs/send_email.lua
local SendEmail = {}

function SendEmail.queue()
    return "emails"
end

function SendEmail.maxAttempts()
    return 3
end

function SendEmail.handle(payload)
    Log.info("sending email", {
        to = payload.to,
        subject = payload.subject,
    })
end

return SendEmail
```

| Method | Default | Purpose |
|---|---|---|
| `queue()` | `"default"` | Target queue. |
| `maxAttempts()` | `3` | Retry limit. |
| `handle(payload)` | — | Process the JSON-decoded payload. |

## Worker

```sh
turbine queue work
turbine queue work --queue emails
turbine queue work --once true
```

The worker uses the configured queue storage. For the database driver, create the queue table first:

```sh
turbine queue migrate
```

Use `database` for durable local jobs and `nats` for distributed jobs. The Go `queue.MemoryQueue` is available for embedding and tests, but it is not a CLI worker driver.

## Configuration

```yaml
queue:
  driver: database   # database or nats
  concurrency: 5
  retry: 3
  nats_url: nats://localhost:4222
  nats_stream: jobs
```

## Go API

```go
type Queue interface {
    Push(Job) error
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
```

```go
q := queue.NewMemory(logger)
q.RegisterHandler("send_email", func(ctx context.Context, job queue.Job) error {
    var payload SendEmailPayload
    if err := json.Unmarshal(job.Payload, &payload); err != nil {
        return err
    }
    return sendEmail(payload)
})

queue.PushJSON(q, "emails", "send_email", SendEmailPayload{
    To:      "user@example.com",
    Subject: "Welcome",
})

go q.Process(ctx)
```

## Storage drivers

| Driver | Durable | Notes |
|---|---|---|
| `database` | yes | Uses the application database. Run `queue migrate`. |
| `nats` | yes | JetStream; auto-provisions the configured stream. |

The in-process `queue.MemoryQueue` implementation is useful in Go tests and embedded applications, but the CLI worker accepts `database` or `nats`.

## Related pages

- [Jobs & Queue guide](../user-guide/jobs.md)
- [Scheduler](scheduler.md)
- [Queue deep dive](../developer-guide/queue.md)
