# Events & Listeners

The event system allows decoupled communication between components.

## Creating an Event

```sh
turbine make:event OrderShipped
```

```lua
-- events/OrderShipped.lua

local OrderShipped = {}

function OrderShipped.name()
    return "order_shipped"
end

function OrderShipped.broadcastOn()
    return {}  -- channels (future)
end

return OrderShipped
```

## Creating a Listener

```sh
turbine make:listener SendShipNotification
```

```lua
-- listeners/SendShipNotification.lua

local SendShipNotification = {}

function SendShipNotification.handle(event)
    Log.info("Handling order shipped event", {
        order_id = event.data.order_id,
    })
    -- Send email notification...
end

return SendShipNotification
```

## Event Structure

Events carry a `name` and a `data` table:

```lua
{
    name = "order_shipped",
    data = {
        order_id = 42,
        tracking_number = "1Z999AA10123456784",
    }
}
```

## Dispatching Events

From a controller or any Lua script:

```lua
event.dispatch("order_shipped", {
    order_id = order.id,
    tracking_number = order.tracking,
})
```

## Registering Listeners

```lua
event.listen("order_shipped", function(event)
    Log.info("Order shipped!", { id = event.data.order_id })
end)
```

## Common Patterns

### Audit Logging

```lua
-- Listener that logs all user actions
event.listen("user.registered", function(e)
    Log.info("Audit: user registered", { email = e.data.email })
end)
event.listen("user.updated", function(e)
    Log.info("Audit: user updated", { id = e.data.id })
end)
event.listen("user.deleted", function(e)
    Log.info("Audit: user deleted", { id = e.data.id })
end)
```
