return {
    event = "order.placed",
    description = "Process inventory and send order confirmation",
    handle = function(payload)
        Log.info("Processing order", {
            order_id = payload.order_id,
            total = payload.total,
            items = payload.items
        })
    end
}
