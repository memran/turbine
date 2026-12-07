# Events & Listeners

Events decouple the code that produces a change from the code that reacts to it. Turbine dispatches events synchronously to Go listeners and to Lua listener modules.

## Fire an event

```lua
Event.fire("order.placed", {
    order_id = order.id,
    total = order.total,
})
```

## Listen inline

```lua
Event.listen("order.placed", function(payload)
    Log.info("order placed", {
        order_id = payload.order_id,
        total = payload.total,
    })
end)
```

The callback receives the payload table directly.

## Listener modules

Create a file in `events/` that returns a table with `event` and `handle`:

```lua
-- events/SendOrderConfirmation.lua
local SendOrderConfirmation = {}

SendOrderConfirmation.event = "order.placed"
SendOrderConfirmation.description = "Send the order confirmation"

function SendOrderConfirmation.handle(payload)
    Log.info("sending confirmation", {
        order_id = payload.order_id,
    })
end

return SendOrderConfirmation
```

Listener modules are discovered from `events/` when the application starts. `Event.fire` dispatches to every matching listener, including inline listeners registered with `Event.listen`.

> The `turbine make listener` generator creates a starter under `listeners/`. The core discovery path in this release is `events/`; move the finished listener there or load it explicitly.

## Event files vs listener files

A practical convention is:

- `events/` contains listener modules that subscribe to an event name.
- The event name is a plain string such as `user.registered`, `order.placed`, or `task.created`.
- The payload is any JSON-safe Lua table. Keep it small and stable.

There is no separate event class requirement; the event name and payload are the contract.

## Go listeners

Go code can subscribe through the dispatcher:

```go
dispatcher := events.New(logger)

dispatcher.Listen("order.placed", func(event events.Event) error {
    orderID := event.Payload["order_id"]
    return enqueueConfirmation(orderID)
})

dispatcher.Dispatch(events.Event{
    Name: "order.placed",
    Payload: map[string]any{
        "order_id": 42,
        "total":    129.90,
    },
})
```

`Event.fire` calls both Go listeners and Lua listeners.

## Behavior notes

- Dispatch is synchronous. A slow listener delays the request; move expensive work to a [queue job](jobs.md).
- Listener panics are recovered and logged; other listeners still run.
- Listener errors are logged and do not stop the dispatcher.
- `Event.listen` registers a listener for the lifetime of the Lua state/process. Register long-lived listeners in a preload script or application startup, not inside a controller that runs on every request.

## Related pages

- [Events module](../modules/events.md)
- [Jobs & Queue](jobs.md)
- [Scheduler](../modules/scheduler.md)
