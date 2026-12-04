Command.define({
    name = "cache:clear",
    description = "Clear all cached items",
    handle = function(payload)
        local force = payload.force == "true"
        return "Cache cleared" .. (force and " (forced)" or "")
    end
})
