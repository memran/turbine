# Events

The event system provides pub/sub dispatch with panic recovery.

## Dispatcher

```go
dispatcher := events.New(logger)

// Register listener
dispatcher.Listen("order.created", func(event events.Event) error {
    order := event.Payload["order"]
    // handle event
    return nil
})

// Dispatch event
dispatcher.Dispatch(events.Event{
    Name: "order.created",
    Payload: map[string]any{
        "order_id": 42,
    },
})

// Check listeners
if dispatcher.HasListeners("order.created") { ... }

// Remove all listeners for event
dispatcher.Flush("order.created")
```

## Event Structure

```go
type Event struct {
    Name    string
    Payload map[string]any
}

type Listener func(event Event) error
```

## Features

- **Panic recovery**: Listener panics are caught and logged, don't crash the dispatcher
- **Error logging**: Listener errors are logged but don't stop other listeners
- **Thread-safe**: Mutex-protected listener map
- **Remove listeners**: Remove individual listeners or flush all for an event

## Integration with App

```go
app := turbine.New(cfg)
app.WithEvents(dispatcher)

// In Lua (via the Event global):
// Event.fire("order.created", { order_id = 42 })
// Event.listen("order.created", callback_fn)
```
