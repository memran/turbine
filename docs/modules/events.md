# Events

The event dispatcher decouples producers from listeners. It supports inline Lua listeners, Lua listener files, and Go listeners.

## Lua API

| Method | Description |
|---|---|
| `Event.fire(name, payload)` | Dispatch an event with a Lua table payload. |
| `Event.listen(name, fn)` | Register an inline listener. The callback receives the payload. |

```lua
Event.fire("user.registered", {
    user_id = user.id,
    email = user.email,
})

Event.listen("user.registered", function(payload)
    Log.info("welcome", { email = payload.email })
end)
```

## Listener files

A listener module lives in `events/` and returns a table with `event` and `handle`:

```lua
-- events/SendWelcomeEmail.lua
local SendWelcomeEmail = {}

SendWelcomeEmail.event = "user.registered"
SendWelcomeEmail.description = "Send the welcome email"

function SendWelcomeEmail.handle(payload)
    Log.info("welcome", {
        user_id = payload.user_id,
        email = payload.email,
    })
end

return SendWelcomeEmail
```

Listener modules are discovered from `events/` when the app starts. The handler receives the payload table directly, not a wrapper with `.data`.

> The `turbine make listener` generator creates a starter under `listeners/`. Core discovery in this release reads `events/`; move the finished listener there or load it explicitly.

## Go API

```go
dispatcher := events.New(logger)

dispatcher.Listen("user.registered", func(event events.Event) error {
    email, _ := event.Payload["email"].(string)
    return sendWelcome(email)
})

dispatcher.Dispatch(events.Event{
    Name: "user.registered",
    Payload: map[string]any{
        "user_id": 42,
        "email":   "alice@example.com",
    },
})
```

`Event.fire` dispatches to both Go listeners and Lua listeners.

## Behavior

- Dispatch is synchronous. Move slow work to a [queue job](queue.md).
- Listener panics are recovered and logged.
- A listener error is logged and does not stop other listeners.
- Inline listeners registered with `Event.listen` are process-wide; register them in a preload script or startup path rather than per request.
- The Lua payload is converted to a Go map for Go listeners; keep it JSON-safe.

## Related pages

- [Events & listeners guide](../user-guide/events.md)
- [Events deep dive](../developer-guide/events.md)
- [Queue](queue.md)
