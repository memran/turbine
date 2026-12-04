# Jobs & Queue

Jobs handle deferred processing like email sending, report generation, or data processing. Job scripts live in `jobs/`.

## Creating a Job

```sh
turbine make:job SendEmail
```

```lua
-- jobs/SendEmail.lua

local SendEmail = {}

function SendEmail.queue()
    return "emails"
end

function SendEmail.maxAttempts()
    return 3
end

function SendEmail.handle(payload)
    Log.info("Sending email", { to = payload.to })
    -- Send the email...
end

return SendEmail
```

## Job Structure

| Method | Returns | Purpose |
|---|---|---|
| `queue()` | string | Queue name (default: "default") |
| `maxAttempts()` | number | Max retry attempts (default: 3) |
| `handle(payload)` | — | Job processing logic |

## Dispatching from a Controller

```lua
function UserController.store()
    local user = -- create user...

    -- Dispatch welcome email job
    queue.push("emails", "send_email", {
        to = user.email,
        subject = "Welcome!",
        user_id = user.id,
    })

    return Response:status(201):json(user)
end
```

## Queue Operations

```lua
-- Push a job
queue.push("emails", "send_email", payload)

-- Check queue length
local count = queue.len("emails")
```

## Multiple Queues

```lua
queue.push("emails", "send_welcome", payload)
queue.push("reports", "generate_daily", payload)
queue.push("default", "cleanup", payload)
```
