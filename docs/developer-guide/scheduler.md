# Scheduler

Cron job scheduler built on `robfig/cron`.

## Job Structure

```go
type Job struct {
    Name     string
    Schedule string   // cron expression
    Task     func()
}
```

## Usage

```go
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
    Schedule: "0 0 8 * * *",  // every day at 08:00:00 (six fields)
    Task:     generateDailyReport,
})

s.Start()
defer s.Stop()

// Manage jobs
s.RemoveJob("cleanup-sessions")
s.IsRunning()  // bool
jobs := s.Jobs()
```

## Cron Expressions

Supports standard cron expressions and `@every` shorthand:

The in-process scheduler uses `cron.WithSeconds()`, so use six fields:

- `@every 5m` — Every 5 minutes
- `@hourly` — Every hour
- `@daily` / `@midnight` — Once per day
- `0 0 8 * * *` — Every day at 8:00 AM
- `0 */15 * * * *` — Every 15 minutes

The database-backed `scheduled_tasks` worker uses `cron.ParseStandard` with five fields instead.

## Features

- **Second-precision**: `cron.New(cron.WithSeconds())`
- **Panic recovery**: Job panics are caught and logged
- **Named jobs**: Remove by name, check existence
