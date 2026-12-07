# Jobs & Queue

Jobs handle deferred work such as email delivery, report generation, and cleanup. Job scripts live in `jobs/` and are discovered at startup.

## Create a job

```sh
turbine make job SendEmail
```

This creates `jobs/send_email.lua`. The filename stem is the job type registered with the queue, so the examples use `send_email`. Rename the file and the `Queue.push` type together if you prefer another name.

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
    -- Send the email here.
end

return SendEmail
```

| Method | Returns | Purpose |
|---|---|---|
| `queue()` | string | Queue name. Default `"default"`. |
| `maxAttempts()` | number | Maximum attempts. Default `3`. |
| `handle(payload)` | — | Job logic. `payload` is the JSON-decoded Lua table. |

## Dispatch a job

Use the `Queue` global. The first argument is the registered job type, not the queue name:

```lua
Queue.push("send_email", {
    to = "user@example.com",
    subject = "Welcome",
})
```

`Queue.push` returns `true`. It raises an error when no job handler is registered for that type.

The queue name comes from the job file's `queue()` method. To send to a different queue, return a different value from `queue()`.

When a database is configured, the Lua queue uses database-backed storage. Create the queue table once before the first push:

```sh
turbine queue migrate
```

`Queue.later(delaySeconds, jobType, payload)` is also available. In the current release the delay argument is accepted but the job is enqueued immediately.

## Run the worker

The web process does not process jobs. Run a worker next to it:

```sh
turbine queue work
```

Useful options:

```sh
turbine queue work --queue emails   # only the emails queue
turbine queue work --once true           # process one job and exit
```

The database driver needs its queue table first:

```sh
turbine queue migrate
turbine queue work
```

## Queue drivers

```yaml
queue:
  driver: database   # database or nats
  concurrency: 5
  retry: 3
  nats_url: nats://localhost:4222
  nats_stream: jobs
```

| Driver | Behavior |
|---|---|
| `database` | Durable queue stored in the application database. Run `queue migrate` first. |
| `nats` | NATS JetStream; the stream is auto-provisioned. |

The Go `queue.MemoryQueue` is available for tests and embedded applications; it is not a CLI worker driver.

## Job payload

The payload is serialized to JSON when pushed and decoded into a Lua table when handled. Keep payloads small and JSON-safe:

```lua
Queue.push("send_email", {
    to = user.email,
    template = "welcome",
    user_id = user.id,
    tags = { "onboarding", "transactional" },
})
```

## Go API

```go
import "github.com/memran/turbine/turbine/queue"

q := queue.NewMemory(logger)
q.RegisterHandler("send_email", func(ctx context.Context, job queue.Job) error {
    var payload struct {
        To      string `json:"to"`
        Subject string `json:"subject"`
    }
    if err := json.Unmarshal(job.Payload, &payload); err != nil {
        return err
    }
    return sendEmail(payload)
})

queue.PushJSON(q, "emails", "send_email", map[string]any{
    "to":      "user@example.com",
    "subject": "Welcome",
})

go q.Process(ctx)
```

The `queue.Queue` interface:

```go
type Queue interface {
    Push(Job) error
    Pop(queue string) (Job, error)
    Len(queue string) int
}
```

## Related pages

- [Queue module](../modules/queue.md)
- [Scheduler](../modules/scheduler.md)
- [Events](../modules/events.md)
