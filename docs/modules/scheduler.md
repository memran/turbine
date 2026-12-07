# Scheduler

Turbine has two scheduling paths:

1. **In-process scheduler** — `scheduler.Scheduler` runs Go tasks inside the app process using cron expressions with second precision.
2. **Database-backed tasks** — `turbine scheduler run` reads `scheduled_tasks`, compares each schedule, and enqueues a job for the queue worker.

## In-process scheduler (Go)

```go
import "github.com/memran/turbine/turbine/scheduler"

s := scheduler.New(logger)

s.AddJob(scheduler.Job{
    Name:     "cleanup-sessions",
    Schedule: "@every 1h",
    Task: func() {
        cleanupExpiredSessions()
    },
})

s.AddJob(scheduler.Job{
    Name:     "daily-report",
    Schedule: "0 0 8 * * *", // 08:00:00 every day (six fields)
    Task:     generateDailyReport,
})

s.Start()
defer s.Stop()

s.RemoveJob("cleanup-sessions")
jobs := s.Jobs()
running := s.IsRunning()
```

The in-process scheduler uses `cron.WithSeconds()`, so expressions have **six fields**:

```text
sec min hour day-of-month month day-of-week
```

Examples:

| Expression | Meaning |
|---|---|
| `@every 30s` | Every 30 seconds. |
| `0 */5 * * * *` | Every five minutes at second 0. |
| `0 0 8 * * *` | Every day at 08:00:00. |
| `0 30 2 * * 1` | Mondays at 02:30:00. |

Job panics are recovered and logged.

## Database-backed tasks

Create the table and start the worker:

```sh
turbine schedule migrate
turbine scheduler run
```

The worker checks every 10 seconds for enabled tasks whose next run is due, then inserts a job into `job_queue`. The job must have a registered handler and a running `turbine queue work` process.

### `scheduled_tasks` table

| Column | Type | Description |
|---|---|---|
| `id` | integer | Primary key. |
| `name` | string | Unique task name. |
| `job_type` | string | Registered job type, for example `send_email`. |
| `payload` | text | JSON payload passed to the job. |
| `schedule` | string | Standard five-field cron expression or descriptor. |
| `enabled` | boolean/int | Whether the task runs. |
| `last_run_at` | timestamp | Last execution time. |
| `created_at` | timestamp | Creation time. |

Unlike the in-process scheduler, the database worker uses `cron.ParseStandard`, so use **five-field** expressions:

```text
min hour day-of-month month day-of-week
```

Examples: `*/15 * * * *`, `0 8 * * *`, `@daily`.

### Add a task

There is no Lua scheduling global in this release; insert the row with SQL or a seeder:

```lua
execute(
    "INSERT INTO scheduled_tasks (name, job_type, payload, schedule, enabled) VALUES (?, ?, ?, ?, ?)",
    "daily-report",
    "GenerateReport",
    '{"day":"today"}',
    "0 8 * * *",
    1
)
```

Then run both workers:

```sh
turbine scheduler run
turbine queue work
```

## Choosing a path

| Use case | Path |
|---|---|
| A task that only exists in Go and should run in-process | `scheduler.Scheduler` |
| A task that should enqueue durable Lua jobs | `scheduled_tasks` + `scheduler run` |
| A one-off command from cron/systemd | `turbine command run` |

## Related pages

- [Queue](queue.md)
- [Events](events.md)
- [Commands](../user-guide/commands.md)
